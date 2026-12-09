package main

// Głośność odtwarzacza i przewijanie tam, gdzie odtwarzacz nie współpracuje z Windows.

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var (
	mediaApp  atomic.Value // string
	mediaPage atomic.Bool  // otwarta strona muzyki
)

func currentApp() string {
	s, _ := mediaApp.Load().(string)
	return s
}

// --- głośność ---

type volCmd struct {
	delta, abs float32
	sys        bool
	seq        int // numer polecenia z wyspy
}

var volCh = make(chan volCmd, 64)

func volWorker(post func(func(*island))) {
	clsid := guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	var en uintptr
	if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid_IMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en))); !hr(r).ok() {
		logf("volume: %v", hr(r))
		return
	}
	sys, done, last := false, 0, float32(-2)
	for {
		// głośność odczytujemy też bez poleceń, bo można ją zmienić w mikserze Windows
		c := volCmd{abs: -1, sys: sys, seq: done}
		wait := 1200 * time.Millisecond
		if mediaPage.Load() {
			wait = 500 * time.Millisecond
		}
		select {
		case c = <-volCh:
		more:
			for { // szybkie kręcenie kółkiem: sumujemy ruchy
				select {
				case n := <-volCh:
					if n.delta == 0 && n.abs >= 0 {
						c = n
					} else if c.delta == 0 && c.abs >= 0 {
						c.abs = clamp01(c.abs + n.delta)
					} else {
						c.delta += n.delta
					}
					c.sys, c.seq = n.sys, n.seq
				default:
					break more
				}
			}
		case <-time.After(wait):
			if currentApp() == "" && !mediaPage.Load() {
				continue
			}
		}
		sys = c.sys
		v := setVolume(en, currentApp(), c)
		if c.seq != done || v >= 0 && v != last { // nic się nie zmieniło: nie budź wyspy
			seq := c.seq
			done = seq
			if v >= 0 {
				last = v
			}
			post(func(is *island) { is.volume(v, seq) })
		}
	}
}

// setVolume zmienia głośność i zwraca bieżącą (albo -1).
func setVolume(en uintptr, app string, c volCmd) float32 {
	var dev uintptr
	if !com(en, IMMDeviceEnumerator_GetDefaultAudioEndpoint, 0, 1, uintptr(unsafe.Pointer(&dev))).ok() || dev == 0 {
		return -1
	}
	defer release(dev)
	var vols []uintptr
	if !c.sys && app != "" {
		vols = appVolumes(dev, app)
	}
	getI, setI, muteI := ISimpleAudioVolume_GetMasterVolume, ISimpleAudioVolume_SetMasterVolume, ISimpleAudioVolume_SetMute
	if len(vols) == 0 {
		var ep uintptr
		com(dev, IMMDevice_Activate, uintptr(unsafe.Pointer(&iid_IAudioEndpointVolume)), 1, 0, uintptr(unsafe.Pointer(&ep)))
		if ep == 0 {
			return -1
		}
		vols = []uintptr{ep}
		getI, setI, muteI = IAudioEndpointVolume_GetMasterVolumeLevelScalar, IAudioEndpointVolume_SetMasterVolumeLevelScalar, IAudioEndpointVolume_SetMute
	}
	out := float32(-1)
	for i, v := range vols {
		var cur float32
		com(v, getI, uintptr(unsafe.Pointer(&cur)))
		if i == 0 {
			out = cur
			if c.delta != 0 {
				out = clamp01(cur + c.delta)
			} else if c.abs >= 0 {
				out = clamp01(c.abs)
			}
		}
		if out != cur {
			if h := com(v, setI, uintptr(math.Float32bits(out)), 0); !h.ok() {
				logf("volume: %v", h)
			}
			if out > cur {
				com(v, muteI, 0, 0)
			}
		}
		release(v)
	}
	return out
}

// appVolumes znajduje regulatory głośności aplikacji w mikserze Windows.
func appVolumes(dev uintptr, app string) []uintptr {
	var mgr, enum uintptr
	com(dev, IMMDevice_Activate, uintptr(unsafe.Pointer(&iid_IAudioSessionManager2)), 1, 0, uintptr(unsafe.Pointer(&mgr)))
	if mgr == 0 {
		return nil
	}
	defer release(mgr)
	com(mgr, IAudioSessionManager2_GetSessionEnumerator, uintptr(unsafe.Pointer(&enum)))
	if enum == 0 {
		return nil
	}
	defer release(enum)
	var hit, active []uintptr
	for i, n := int32(0), getInt32(enum, IAudioSessionEnumerator_GetCount); i < n && i < 100; i++ {
		var s uintptr
		com(enum, IAudioSessionEnumerator_GetSession, uintptr(i), uintptr(unsafe.Pointer(&s)))
		if s == 0 {
			continue
		}
		c2, _ := query(s, &iid_IAudioSessionControl2)
		state := getInt32(s, 3)
		release(s)
		if c2 == 0 {
			continue
		}
		pid := uint32(getInt32(c2, IAudioSessionControl2_GetProcessId))
		system := com(c2, IAudioSessionControl2_IsSystemSoundsSession) == 0
		if !system && state != 2 {
			if v, _ := query(c2, &iid_ISimpleAudioVolume); v != 0 {
				switch {
				case sameApp(pid, app) && state == 1: // grająca sesja na początek: od niej bierzemy głośność
					hit = append([]uintptr{v}, hit...)
				case sameApp(pid, app):
					hit = append(hit, v)
				case state == 1:
					active = append(active, v)
				default:
					release(v)
				}
			}
		}
		release(c2)
	}
	if len(hit) == 0 && len(active) == 1 { // jedyny program, który teraz gra
		return active
	}
	for _, v := range active {
		release(v)
	}
	return hit
}

// --- przewijanie ---

// seekTo przewija utwór; ms liczone od początku utworu.
func seekTo(s uintptr, m *media, ms int64) bool {
	if !m.NoTime {
		var op uintptr
		com(s, GSMTCSession_TryChangePlaybackPositionAsync, uintptr(m.Start+ms*10000), uintptr(unsafe.Pointer(&op)))
		if op != 0 {
			h := await(op, 2*time.Second)
			done := h.ok() && getBool(op, 8)
			release(op)
			if done {
				return true
			}
			logf("music: %s rejected seeking %v", appToken(m.App), h)
		}
	}
	if browsers[appToken(m.App)] {
		return false
	}
	r := sliderReq{app: m.App, frac: float64(ms) / float64(m.Dur), done: make(chan bool, 1)}
	select {
	case sliderCh <- r:
	default:
		return false
	}
	select {
	case ok := <-r.done:
		return ok
	case <-time.After(3 * time.Second):
		return false
	}
}

type sliderReq struct {
	app  string
	frac float64 // <0 = tylko odczyt
	done chan bool
}

type sliderInfo struct {
	app  string
	frac float64
	dur  int64
	at   int64
}

var (
	sliderCh  = make(chan sliderReq, 4)
	sliderMu  sync.Mutex
	sliderNow sliderInfo
)

// fillFromSlider uzupełnia oś czasu, gdy odtwarzacz nie podaje jej systemowi.
func fillFromSlider(m *media) {
	if m.Dur > 0 || browsers[appToken(m.App)] {
		return
	}
	if mediaPage.Load() {
		select {
		case sliderCh <- sliderReq{app: m.App, frac: -1}:
		default:
		}
	}
	sliderMu.Lock()
	i := sliderNow
	sliderMu.Unlock()
	if i.app != m.App || m.PosAt-i.at > 6000 {
		return
	}
	m.CanSeek = true
	if m.Dur = i.dur; i.dur == 0 {
		m.NoTime, m.Dur = true, 1000000
	}
	m.Pos, m.PosAt = int64(i.frac*float64(m.Dur)), i.at
}

func sliderWorker() {
	clsid := guid{0xFF48DBA4, 0x60EF, 0x4201, [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	var ui uintptr
	pCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid_IUIAutomation)), uintptr(unsafe.Pointer(&ui)))
	sliders, texts := typeCond(ui, 50015), typeCond(ui, 50020)
	for q := range sliderCh {
		ok := false
		if sliders != 0 && texts != 0 {
			ok = useSlider(ui, sliders, texts, q)
		}
		if q.done != nil {
			q.done <- ok
		}
	}
}

// typeCond tworzy warunek „element danego typu”. VARIANT (24 B) idzie przez wskaźnik.
func typeCond(ui uintptr, t int32) uintptr {
	v := struct {
		vt  uint16
		_   [3]uint16
		val int64
		_   int64
	}{vt: 3, val: int64(t)}
	var out uintptr
	com(ui, IUIAutomation_CreatePropertyCondition, 30003, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&out)))
	return out
}

func getF64(o uintptr, i int) float64 {
	var v float64
	com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func each(root, cond uintptr, limit int32, f func(el uintptr) (keep bool)) {
	var arr uintptr
	com(root, IUIAutomationElement_FindAll, 4, cond, uintptr(unsafe.Pointer(&arr)))
	if arr == 0 {
		return
	}
	for i, n := int32(0), getInt32(arr, IUIAutomationElementArray_Length); i < n && i < limit; i++ {
		var el uintptr
		if com(arr, IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).ok() && el != 0 && !f(el) {
			release(el)
		}
	}
	release(arr)
}

// useSlider odnajduje suwak czasu w oknie odtwarzacza, odczytuje go lub przesuwa.
func useSlider(ui, sliders, texts uintptr, q sliderReq) bool {
	w := findWindow(q.app)
	var root uintptr
	if w == 0 || !com(ui, IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).ok() || root == 0 {
		return false
	}
	defer release(root)
	var best uintptr
	var bestR rect
	score := 0
	each(root, sliders, 40, func(el uintptr) bool {
		r := elemRect(el)
		s := sliderScore(getBSTR(el, IUIAutomationElement_CurrentName)+" "+getBSTR(el, IUIAutomationElement_CurrentAutomationId), int(r.r-r.l), int(r.b-r.t))
		if s <= score {
			return false
		}
		release(best)
		best, bestR, score = el, r, s
		return true
	})
	if best == 0 {
		logf("slider: not found in %s", appToken(q.app))
		return false
	}
	defer release(best)
	var p uintptr
	com(best, IUIAutomationElement_GetCurrentPatternAs, 10003, uintptr(unsafe.Pointer(&iid_IUIAutomationRangeValuePattern)), uintptr(unsafe.Pointer(&p)))
	if p == 0 {
		return false
	}
	defer release(p)
	lo, hi := getF64(p, IUIAutomationRangeValuePattern_CurrentMinimum), getF64(p, IUIAutomationRangeValuePattern_CurrentMaximum)
	if !(hi > lo) {
		return false
	}
	if q.frac >= 0 {
		if getInt32(p, IUIAutomationRangeValuePattern_CurrentIsReadOnly) != 0 {
			return false
		}
		h := com(p, IUIAutomationRangeValuePattern_SetValue, uintptr(math.Float64bits(lo+(hi-lo)*q.frac)))
		time.Sleep(150 * time.Millisecond)
		now := (getF64(p, IUIAutomationRangeValuePattern_CurrentValue) - lo) / (hi - lo)
		logf("slider: %s moved %v", appToken(q.app), h)
		return h.ok() && math.Abs(now-q.frac) < .05
	}
	i := sliderInfo{app: q.app, at: time.Now().UnixMilli()}
	i.frac = min(max((getF64(p, IUIAutomationRangeValuePattern_CurrentValue)-lo)/(hi-lo), 0), 1)
	// napisy z czasem obok suwaka, np. 1:23 i 3:45
	each(root, texts, 400, func(el uintptr) bool {
		if r := elemRect(el); r.b > bestR.t-70 && r.t < bestR.b+70 {
			for _, part := range strings.Split(getBSTR(el, IUIAutomationElement_CurrentName), "/") {
				if ms, neg, ok := parseClock(part); ok {
					if neg && i.frac < .98 {
						ms = int64(float64(ms) / (1 - i.frac))
					}
					i.dur = max(i.dur, ms)
				}
			}
		}
		return false
	})
	sliderMu.Lock()
	sliderNow = i
	sliderMu.Unlock()
	return true
}
