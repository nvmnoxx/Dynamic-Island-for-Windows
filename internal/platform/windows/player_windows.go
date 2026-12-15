package windows

// Głośność odtwarzacza i przewijanie tam, gdzie odtwarzacz nie współpracuje z Windows.

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"wyspa/internal/gfx"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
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

func volWorker(post func(func(*widget.Island))) {
	clsid := winapi.GUID{A: 0xBCDE0395, B: 0xE52F, C: 0x467C, D: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	var en uintptr
	if r, _, _ := winapi.PCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&winapi.IID_IMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en))); !winapi.HR(r).Ok() {
		winapi.Logf("volume: %v", winapi.HR(r))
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
						c.abs = gfx.Clamp01(c.abs + n.delta)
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
			post(func(is *widget.Island) { is.Volume(v, seq) })
		}
	}
}

// setVolume zmienia głośność i zwraca bieżącą (albo -1).
func setVolume(en uintptr, app string, c volCmd) float32 {
	var dev uintptr
	if !winapi.Com(en, winapi.IMMDeviceEnumerator_GetDefaultAudioEndpoint, 0, 1, uintptr(unsafe.Pointer(&dev))).Ok() || dev == 0 {
		return -1
	}
	defer winapi.Release(dev)
	var vols []uintptr
	if !c.sys && app != "" {
		vols = appVolumes(dev, app)
	}
	getI, setI, muteI := winapi.ISimpleAudioVolume_GetMasterVolume, winapi.ISimpleAudioVolume_SetMasterVolume, winapi.ISimpleAudioVolume_SetMute
	if len(vols) == 0 {
		var ep uintptr
		winapi.Com(dev, winapi.IMMDevice_Activate, uintptr(unsafe.Pointer(&winapi.IID_IAudioEndpointVolume)), 1, 0, uintptr(unsafe.Pointer(&ep)))
		if ep == 0 {
			return -1
		}
		vols = []uintptr{ep}
		getI, setI, muteI = winapi.IAudioEndpointVolume_GetMasterVolumeLevelScalar, winapi.IAudioEndpointVolume_SetMasterVolumeLevelScalar, winapi.IAudioEndpointVolume_SetMute
	}
	out := float32(-1)
	for i, v := range vols {
		var cur float32
		winapi.Com(v, getI, uintptr(unsafe.Pointer(&cur)))
		if i == 0 {
			out = cur
			if c.delta != 0 {
				out = gfx.Clamp01(cur + c.delta)
			} else if c.abs >= 0 {
				out = gfx.Clamp01(c.abs)
			}
		}
		if out != cur {
			if h := winapi.Com(v, setI, uintptr(math.Float32bits(out)), 0); !h.Ok() {
				winapi.Logf("volume: %v", h)
			}
			if out > cur {
				winapi.Com(v, muteI, 0, 0)
			}
		}
		winapi.Release(v)
	}
	return out
}

// appVolumes znajduje regulatory głośności aplikacji w mikserze Windows.
func appVolumes(dev uintptr, app string) []uintptr {
	var mgr, enum uintptr
	winapi.Com(dev, winapi.IMMDevice_Activate, uintptr(unsafe.Pointer(&winapi.IID_IAudioSessionManager2)), 1, 0, uintptr(unsafe.Pointer(&mgr)))
	if mgr == 0 {
		return nil
	}
	defer winapi.Release(mgr)
	winapi.Com(mgr, winapi.IAudioSessionManager2_GetSessionEnumerator, uintptr(unsafe.Pointer(&enum)))
	if enum == 0 {
		return nil
	}
	defer winapi.Release(enum)
	var hit, active []uintptr
	for i, n := int32(0), winapi.GetInt32(enum, winapi.IAudioSessionEnumerator_GetCount); i < n && i < 100; i++ {
		var s uintptr
		winapi.Com(enum, winapi.IAudioSessionEnumerator_GetSession, uintptr(i), uintptr(unsafe.Pointer(&s)))
		if s == 0 {
			continue
		}
		c2, _ := winapi.Query(s, &winapi.IID_IAudioSessionControl2)
		state := winapi.GetInt32(s, 3)
		winapi.Release(s)
		if c2 == 0 {
			continue
		}
		pid := uint32(winapi.GetInt32(c2, winapi.IAudioSessionControl2_GetProcessId))
		system := winapi.Com(c2, winapi.IAudioSessionControl2_IsSystemSoundsSession) == 0
		if !system && state != 2 {
			if v, _ := winapi.Query(c2, &winapi.IID_ISimpleAudioVolume); v != 0 {
				switch {
				case sameApp(pid, app) && state == 1: // grająca sesja na początek: od niej bierzemy głośność
					hit = append([]uintptr{v}, hit...)
				case sameApp(pid, app):
					hit = append(hit, v)
				case state == 1:
					active = append(active, v)
				default:
					winapi.Release(v)
				}
			}
		}
		winapi.Release(c2)
	}
	if len(hit) == 0 && len(active) == 1 { // jedyny program, który teraz gra
		return active
	}
	for _, v := range active {
		winapi.Release(v)
	}
	return hit
}

// --- przewijanie ---

// seekTo przewija utwór; ms liczone od początku utworu.
func seekTo(s uintptr, m *widget.Media, ms int64) bool {
	if !m.NoTime {
		var op uintptr
		winapi.Com(s, winapi.GSMTCSession_TryChangePlaybackPositionAsync, uintptr(m.Start+ms*10000), uintptr(unsafe.Pointer(&op)))
		if op != 0 {
			h := winapi.Await(op, 2*time.Second)
			done := h.Ok() && winapi.GetBool(op, 8)
			winapi.Release(op)
			if done {
				return true
			}
			winapi.Logf("music: %s rejected seeking %v", widget.AppToken(m.App), h)
		}
	}
	if widget.Browsers[widget.AppToken(m.App)] {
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
func fillFromSlider(m *widget.Media) {
	if m.Dur > 0 || widget.Browsers[widget.AppToken(m.App)] {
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
	clsid := winapi.GUID{A: 0xFF48DBA4, B: 0x60EF, C: 0x4201, D: [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	var ui uintptr
	winapi.PCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&winapi.IID_IUIAutomation)), uintptr(unsafe.Pointer(&ui)))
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
	winapi.Com(ui, winapi.IUIAutomation_CreatePropertyCondition, 30003, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&out)))
	return out
}

func getF64(o uintptr, i int) float64 {
	var v float64
	winapi.Com(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func each(root, cond uintptr, limit int32, f func(el uintptr) (keep bool)) {
	var arr uintptr
	winapi.Com(root, winapi.IUIAutomationElement_FindAll, 4, cond, uintptr(unsafe.Pointer(&arr)))
	if arr == 0 {
		return
	}
	for i, n := int32(0), winapi.GetInt32(arr, winapi.IUIAutomationElementArray_Length); i < n && i < limit; i++ {
		var el uintptr
		if winapi.Com(arr, winapi.IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).Ok() && el != 0 && !f(el) {
			winapi.Release(el)
		}
	}
	winapi.Release(arr)
}

// useSlider odnajduje suwak czasu w oknie odtwarzacza, odczytuje go lub przesuwa.
func useSlider(ui, sliders, texts uintptr, q sliderReq) bool {
	w := findWindow(q.app)
	var root uintptr
	if w == 0 || !winapi.Com(ui, winapi.IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).Ok() || root == 0 {
		return false
	}
	defer winapi.Release(root)
	var best uintptr
	var bestR winapi.Rect
	score := 0
	each(root, sliders, 40, func(el uintptr) bool {
		r := elemRect(el)
		s := widget.SliderScore(winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentName)+" "+winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentAutomationId), int(r.R-r.L), int(r.B-r.T))
		if s <= score {
			return false
		}
		winapi.Release(best)
		best, bestR, score = el, r, s
		return true
	})
	if best == 0 {
		winapi.Logf("slider: not found in %s", widget.AppToken(q.app))
		return false
	}
	defer winapi.Release(best)
	var p uintptr
	winapi.Com(best, winapi.IUIAutomationElement_GetCurrentPatternAs, 10003, uintptr(unsafe.Pointer(&winapi.IID_IUIAutomationRangeValuePattern)), uintptr(unsafe.Pointer(&p)))
	if p == 0 {
		return false
	}
	defer winapi.Release(p)
	lo, hi := getF64(p, winapi.IUIAutomationRangeValuePattern_CurrentMinimum), getF64(p, winapi.IUIAutomationRangeValuePattern_CurrentMaximum)
	if !(hi > lo) {
		return false
	}
	if q.frac >= 0 {
		if winapi.GetInt32(p, winapi.IUIAutomationRangeValuePattern_CurrentIsReadOnly) != 0 {
			return false
		}
		h := winapi.Com(p, winapi.IUIAutomationRangeValuePattern_SetValue, uintptr(math.Float64bits(lo+(hi-lo)*q.frac)))
		time.Sleep(150 * time.Millisecond)
		now := (getF64(p, winapi.IUIAutomationRangeValuePattern_CurrentValue) - lo) / (hi - lo)
		winapi.Logf("slider: %s moved %v", widget.AppToken(q.app), h)
		return h.Ok() && math.Abs(now-q.frac) < .05
	}
	i := sliderInfo{app: q.app, at: time.Now().UnixMilli()}
	i.frac = min(max((getF64(p, winapi.IUIAutomationRangeValuePattern_CurrentValue)-lo)/(hi-lo), 0), 1)
	// napisy z czasem obok suwaka, np. 1:23 i 3:45
	each(root, texts, 400, func(el uintptr) bool {
		if r := elemRect(el); r.B > bestR.T-70 && r.T < bestR.B+70 {
			for _, part := range strings.Split(winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentName), "/") {
				if ms, neg, ok := widget.ParseClock(part); ok {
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
