package windows

// Połączenie z Windows: muzyka, powiadomienia, przyciski dymków, poziom dźwięku.

import (
	"bytes"
	"hash/fnv"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

// worker uruchamia wątek z własnym COM/WinRT.
func worker(name string, f func()) {
	go func() {
		runtime.LockOSThread()
		defer func() {
			if e := recover(); e != nil {
				winapi.Logf("%s: internal error: %v", name, e)
				time.Sleep(3 * time.Second)
				worker(name, f) // nie zostawiaj wyspy bez powiadomień
			}
		}()
		if r, _, _ := winapi.PRoInitialize.Call(1); !winapi.HR(r).Ok() {
			winapi.Logf("%s: RoInitialize %v", name, winapi.HR(r))
		}
		f()
	}()
}

func decodePic(b []byte) *gfx.Pic {
	if len(b) == 0 {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Width > 6000 || cfg.Height > 6000 {
		return nil
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return gfx.NewPic(m)
}

func winTime(v int64) int64 { return v/10000 - 11644473600000 } // FILETIME → ms UNIX

// --- muzyka ---

type mediaCmd struct {
	cmd string
	arg int64
}

var (
	mediaCh      = make(chan mediaCmd, 16)
	mediaPlaying atomic.Bool
)

func mediaWorker(post func(func(*widget.Island))) {
	var mgr uintptr
	for try := 0; mgr == 0; try++ {
		f, h := winapi.Factory("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager", &winapi.IID_GSMTCSessionManagerStatics)
		if h.Ok() {
			mgr, h = winapi.AwaitObj(winapi.Get(f, winapi.GSMTCSessionManagerStatics_RequestAsync), 5*time.Second)
			winapi.Release(f)
		}
		if mgr == 0 {
			winapi.Logf("music: no access %v", h)
			if try > 10 {
				return
			}
			time.Sleep(3 * time.Second)
		}
	}
	winapi.Logf("music: connected")
	var cur uintptr
	var curApp, key string
	var art *gfx.Pic
	var artHash uint64
	artTry := 0
	had := false
	var last *widget.Media
	for {
		// wybór: gra ostatnio wybrana → gra dowolna → bieżąca wg Windows
		var best uintptr
		bestScore := 0
		if l := winapi.Get(mgr, winapi.GSMTCSessionManager_GetSessions); l != 0 {
			n := winapi.GetInt32(l, 7)
			for i := int32(0); i < n && i < 20; i++ {
				var s uintptr
				if !winapi.Com(l, 6, uintptr(i), uintptr(unsafe.Pointer(&s))).Ok() || s == 0 {
					continue
				}
				sc := 1
				if pi := winapi.Get(s, winapi.GSMTCSession_GetPlaybackInfo); pi != 0 {
					if winapi.GetInt32(pi, winapi.GSMTCSessionPlaybackInfo_PlaybackStatus) == 4 {
						sc = 10
					}
					winapi.Release(pi)
				}
				if winapi.GetHS(s, winapi.GSMTCSession_SourceAppUserModelId) == curApp {
					sc += 3
				}
				if sc > bestScore {
					winapi.Release(best)
					best, bestScore = s, sc
				} else {
					winapi.Release(s)
				}
			}
			winapi.Release(l)
		}
		winapi.Release(cur)
		cur = best
		if cur == 0 {
			curApp, key, art, last = "", "", nil, nil
			mediaPlaying.Store(false)
			mediaApp.Store("")
			if had {
				post(func(is *widget.Island) { is.SetMedia(nil) })
				had = false
			}
		} else if m, ref := readSession(cur); m != nil {
			curApp = m.App
			if k := m.App + "\x00" + m.Title + "\x00" + m.Artist; k != key {
				key, artTry = k, 0
			}
			// okładka bywa podmieniana chwilę po tytule, więc sprawdzamy kilka razy
			if artTry < 8 {
				if artTry < 3 || artTry == 5 || artTry == 7 {
					b := winapi.ReadStream(ref)
					hs := fnv.New64a()
					hs.Write(b)
					if v := hs.Sum64(); v != artHash || (art == nil && len(b) > 0) {
						if len(b) > 0 || artTry >= 2 {
							art, artHash = decodePic(b), v
						}
					}
				}
				artTry++
			}
			winapi.Release(ref)
			m.Art = art
			fillFromSlider(m)
			last = m
			mediaPlaying.Store(m.Playing)
			mediaApp.Store(m.App)
			post(func(is *widget.Island) { is.SetMedia(m) })
			had = true
		} else {
			winapi.Release(ref)
		}
		wait := 700 * time.Millisecond
		if cur == 0 {
			wait = 1200 * time.Millisecond
		}
		select {
		case c := <-mediaCh:
			if cur != 0 {
				var op uintptr
				switch c.cmd {
				case "toggle":
					op = winapi.Get(cur, winapi.GSMTCSession_TryTogglePlayPauseAsync)
				case "next":
					op = winapi.Get(cur, winapi.GSMTCSession_TrySkipNextAsync)
				case "prev":
					op = winapi.Get(cur, winapi.GSMTCSession_TrySkipPreviousAsync)
				case "seek":
					if last != nil && last.Dur > 0 && !seekTo(cur, last, c.arg) {
						post(func(is *widget.Island) { is.Say(widget.Tr("This player doesn't allow seeking")) })
					}
				}
				if op != 0 {
					if h := winapi.Await(op, 2*time.Second); !h.Ok() {
						winapi.Logf("music: command %s %v", c.cmd, h)
					}
					winapi.Release(op)
				}
				time.Sleep(160 * time.Millisecond)
			}
		case <-time.After(wait):
		}
	}
}

func readSession(s uintptr) (*widget.Media, uintptr) {
	props, h := winapi.AwaitObj(winapi.Get(s, winapi.GSMTCSession_TryGetMediaPropertiesAsync), 2*time.Second)
	if !h.Ok() || props == 0 {
		return nil, 0
	}
	defer winapi.Release(props)
	m := &widget.Media{App: winapi.GetHS(s, winapi.GSMTCSession_SourceAppUserModelId)}
	m.AppName = friendly(m.App)
	m.Title = winapi.GetHS(props, winapi.GSMTCSessionMediaProperties_Title)
	m.Artist = winapi.GetHS(props, winapi.GSMTCSessionMediaProperties_Artist)
	m.Album = winapi.GetHS(props, winapi.GSMTCSessionMediaProperties_AlbumTitle)
	if m.Title == "" {
		m.Title = m.AppName
	}
	if pi := winapi.Get(s, winapi.GSMTCSession_GetPlaybackInfo); pi != 0 {
		m.Playing = winapi.GetInt32(pi, winapi.GSMTCSessionPlaybackInfo_PlaybackStatus) == 4
		if c := winapi.Get(pi, winapi.GSMTCSessionPlaybackInfo_Controls); c != 0 {
			m.CanNext = winapi.GetBool(c, winapi.GSMTCSessionPlaybackControls_IsNextEnabled)
			m.CanPrev = winapi.GetBool(c, winapi.GSMTCSessionPlaybackControls_IsPreviousEnabled)
			if !winapi.GetBool(c, winapi.GSMTCSessionPlaybackControls_IsPlaybackPositionEnabled) {
				winapi.Logf("music: %s does not report seeking", widget.AppToken(m.App))
			}
			winapi.Release(c)
		}
		winapi.Release(pi)
	}
	now := time.Now().UnixMilli()
	if t := winapi.Get(s, winapi.GSMTCSession_GetTimelineProperties); t != 0 {
		st := winapi.GetInt64(t, winapi.GSMTCSessionTimelineProperties_StartTime)
		m.Start = st
		m.Dur = (winapi.GetInt64(t, winapi.GSMTCSessionTimelineProperties_EndTime) - st) / 10000
		m.Pos = (winapi.GetInt64(t, winapi.GSMTCSessionTimelineProperties_Position) - st) / 10000
		if up := winTime(winapi.GetInt64(t, winapi.GSMTCSessionTimelineProperties_LastUpdatedTime)); m.Playing && up > now-24*3600000 && up <= now {
			m.Pos += now - up
		}
		winapi.Release(t)
	}
	if m.Dur < 0 || m.Dur > 48*3600000 {
		m.Dur = 0
	}
	m.Pos, m.PosAt = min(max(m.Pos, 0), m.Dur), now
	m.CanSeek = m.Dur > 0 // próbujemy zawsze; wiele odtwarzaczy źle zgłasza tę funkcję
	return m, winapi.Get(props, winapi.GSMTCSessionMediaProperties_Thumbnail)
}

var knownApps = map[string]string{
	"spotify": "Spotify", "msedge": "Microsoft Edge", "chrome": "Google Chrome", "308046b0af4a39cb": "Firefox",
	"firefox": "Firefox", "brave": "Brave", "opera": "Opera", "zunemusic": "Media Player", "vlc": "VLC", "discord": "Discord",
}

func friendly(id string) string {
	t := widget.AppToken(id)
	if n := knownApps[t]; n != "" {
		return widget.Tr(n)
	}
	if t == "" {
		return widget.Tr("App")
	}
	r := []rune(t)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// --- poziom dźwięku dla słupków ---

var peakBits atomic.Uint32

func meterWorker() {
	clsid := winapi.GUID{A: 0xBCDE0395, B: 0xE52F, C: 0x467C, D: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	var en uintptr
	if r, _, _ := winapi.PCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&winapi.IID_IMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en))); !winapi.HR(r).Ok() {
		winapi.Logf("audio: %v", winapi.HR(r))
		return
	}
	var meter uintptr
	var since time.Time
	for {
		if !mediaPlaying.Load() {
			peakBits.Store(0)
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if meter == 0 || time.Since(since) > 5*time.Second {
			winapi.Release(meter)
			meter, since = 0, time.Now()
			var dev uintptr
			if winapi.Com(en, winapi.IMMDeviceEnumerator_GetDefaultAudioEndpoint, 0, 1, uintptr(unsafe.Pointer(&dev))).Ok() && dev != 0 {
				winapi.Com(dev, winapi.IMMDevice_Activate, uintptr(unsafe.Pointer(&winapi.IID_IAudioMeterInformation)), 1, 0, uintptr(unsafe.Pointer(&meter)))
				winapi.Release(dev)
			}
			if meter == 0 {
				time.Sleep(time.Second)
				continue
			}
		}
		var v float32
		winapi.Com(meter, winapi.IAudioMeterInformation_GetPeakValue, uintptr(unsafe.Pointer(&v)))
		peakBits.Store(math.Float32bits(v))
		time.Sleep(33 * time.Millisecond)
	}
}

// --- powiadomienia ---

var (
	dismissCh  = make(chan int64, 64)
	notifsOff  atomic.Bool
	listenerOK atomic.Bool
	noteTitles atomic.Value // []string: tytuły powiadomień znanych z listy Windows
	appIDs     sync.Map     // nazwa aplikacji → identyfikator
)

func notifWorker(post func(func(*widget.Island))) {
	var ls uintptr
	f, h := winapi.Factory("Windows.UI.Notifications.Management.UserNotificationListener", &winapi.IID_IUserNotificationListenerStatics)
	if h.Ok() {
		ls = winapi.Get(f, winapi.IUserNotificationListenerStatics_Current)
		winapi.Release(f)
	}
	if ls == 0 {
		winapi.Logf("notifications: interface missing %v", h)
		post(func(is *widget.Island) { is.AccessBad = true })
		return
	}
	winapi.Logf("notifications: access state %d", winapi.GetInt32(ls, winapi.IUserNotificationListener_GetAccessStatus))
	if winapi.GetInt32(ls, winapi.IUserNotificationListener_GetAccessStatus) != 1 {
		op := winapi.Get(ls, winapi.IUserNotificationListener_RequestAccessAsync)
		h := winapi.Await(op, 60*time.Second)
		winapi.Release(op)
		winapi.Logf("notifications: access request %v, state %d", h, winapi.GetInt32(ls, winapi.IUserNotificationListener_GetAccessStatus))
	}
	known := map[int64]string{}      // numer → czas i treść; ten sam numer z inną treścią to nowa wiadomość
	titles := map[int64]string{}     // obecne na liście Windows
	recent := map[string]time.Time{} // zniknęły przed chwilą
	var blocks string
	var blockAt time.Time
	iconsBy := map[string]*gfx.Pic{}
	first, told := true, false
	bad := 0
	for {
		if time.Since(blockAt) > 4*time.Second {
			blockAt = time.Now()
			l := windowsBlocks()
			if k := strings.Join(l, "|"); k != blocks {
				blocks = k
				winapi.Logf("notifications: turned off in Windows: %q", k)
				post(func(is *widget.Island) { is.SetBlocked(l) })
			}
		}
		if notifsOff.Load() {
			first = true
			time.Sleep(time.Second)
			continue
		}
		var op, list uintptr
		h := winapi.Com(ls, winapi.IUserNotificationListener_GetNotificationsAsync, 1, uintptr(unsafe.Pointer(&op)))
		if h.Ok() {
			list, h = winapi.AwaitObj(op, 5*time.Second)
		}
		if !h.Ok() || list == 0 {
			bad++
			winapi.Logf("notifications: read %v", h)
			if bad >= 3 {
				first = true
				listenerOK.Store(false)
				if !told {
					told = true
					post(func(is *widget.Island) {
						is.AccessBad = true
						is.AddNotif(&widget.Notif{ID: -2, Own: true, Glyph: "bell", AppName: version.Name, Title: widget.Tr("Notification access needed"), Body: widget.Tr("Let apps access your notifications in Windows Settings."), At: is.Now, URI: "ms-settings:privacy-notifications"}, true)
					})
				}
				time.Sleep(4 * time.Second)
			}
			time.Sleep(time.Second)
			continue
		}
		if bad >= 3 || first {
			winapi.Logf("notifications: working")
			post(func(is *widget.Island) { is.AccessBad = false })
		}
		bad, told = 0, false
		listenerOK.Store(true)
		seen := map[int64]bool{}
		var fresh []*widget.Notif
		n := winapi.GetInt32(list, 7)
		for i := int32(0); i < n && i < 2000; i++ {
			var un uintptr
			if !winapi.Com(list, 6, uintptr(i), uintptr(unsafe.Pointer(&un))).Ok() || un == 0 {
				continue
			}
			id := int64(uint32(winapi.GetInt32(un, winapi.IUserNotification_Id)))
			seen[id] = true
			tt, bb := noteText(un)
			made := strconv.FormatInt(winapi.GetInt64(un, winapi.IUserNotification_CreationTime), 36) + "\x00" + tt + "\x00" + bb
			if old, ok := known[id]; !ok || old != made {
				if ok {
					winapi.Logf("notifications: content replaced under the same number")
					post(func(is *widget.Island) { is.Replaced(id) })
				}
				known[id] = made
				if x := readNotif(un, iconsBy); x != nil {
					x.ID = id
					fresh = append(fresh, x)
				}
			}
			winapi.Release(un)
		}
		winapi.Release(list)
		for id := range known {
			if !seen[id] {
				delete(known, id)
				recent[titles[id]] = time.Now()
				delete(titles, id)
				post(func(is *widget.Island) { is.Dropped(id) })
			}
		}
		sort.Slice(fresh, func(a, b int) bool { return fresh[a].At < fresh[b].At })
		now := time.Now().UnixMilli()
		for _, x := range fresh {
			pop := !first // nie ufamy czasowi z powiadomienia, aplikacje podają go różnie
			if pop && (now-x.At > 60000 || x.At > now) {
				x.At = now
			}
			x.Seen = !pop
			post(func(is *widget.Island) {
				if pop {
					winapi.Logf("notifications: new from %s, muted=%v, full screen=%v", widget.AppToken(x.App), is.IsMuted(x), is.Hush())
				}
				is.AddNotif(x, pop)
			})
			if pop {
				select {
				case toastCh <- toastReq{kind: "capture", id: x.ID, title: x.Title, body: x.Body}:
				default:
				}
			}
		}
		first = false
		for _, x := range fresh {
			titles[x.ID] = x.Title
			appIDs.Store(strings.ToLower(x.AppName), x.App)
		}
		l := make([]string, 0, len(titles)+len(recent))
		for _, t := range titles {
			l = append(l, t)
		}
		for t, at := range recent {
			if time.Since(at) > time.Minute {
				delete(recent, t)
			} else {
				l = append(l, t)
			}
		}
		noteTitles.Store(l)
		t := time.After(350 * time.Millisecond)
	wait:
		for {
			select {
			case id := <-dismissCh:
				if id >= 0 {
					if h := winapi.Com(ls, winapi.IUserNotificationListener_RemoveNotification, uintptr(uint32(id))); !h.Ok() {
						winapi.Logf("notifications: remove %v", h)
					}
				}
			case <-t:
				break wait
			}
		}
	}
}

func readNotif(un uintptr, icons map[string]*gfx.Pic) *widget.Notif {
	x := &widget.Notif{At: winTime(winapi.GetInt64(un, winapi.IUserNotification_CreationTime))}
	if ai := winapi.Get(un, winapi.IUserNotification_AppInfo); ai != 0 {
		x.App = winapi.GetHS(ai, winapi.IAppInfo_AppUserModelId)
		if di := winapi.Get(ai, winapi.IAppInfo_DisplayInfo); di != 0 {
			x.AppName = winapi.GetHS(di, winapi.IAppDisplayInfo_DisplayName)
			ic, ok := icons[x.App]
			if !ok {
				// Size{64,64} przekazywany jest przez wartość w jednym rejestrze
				f := uint64(math.Float32bits(64))
				var ref uintptr
				winapi.Com(di, winapi.IAppDisplayInfo_GetLogo, uintptr(f|f<<32), uintptr(unsafe.Pointer(&ref)))
				ic = decodePic(winapi.ReadStream(ref))
				winapi.Release(ref)
				icons[x.App] = ic
			}
			x.Icon = ic
			winapi.Release(di)
		}
		winapi.Release(ai)
	}
	if x.AppName == "" {
		x.AppName = friendly(x.App)
	}
	x.Sticky = strings.HasPrefix(x.App, "Microsoft.WindowsAlarms_")
	defer func() { x.Chat = !x.Sticky && widget.IsChat(widget.AppToken(x.App), x.Body) }()
	x.Title, x.Body = noteText(un)
	if x.Title == "" && x.Body == "" {
		x.Title = widget.Tr("New notification")
	}
	return x
}

// noteText odczytuje tytuł i treść powiadomienia.
func noteText(un uintptr) (title, text string) {
	no := winapi.Get(un, winapi.IUserNotification_Notification)
	vi := winapi.Get(no, winapi.INotification_Visual)
	var bi uintptr
	if vi != 0 {
		hs := winapi.NewHS("ToastGeneric")
		winapi.Com(vi, winapi.INotificationVisual_GetBinding, hs, uintptr(unsafe.Pointer(&bi)))
		winapi.PDeleteStr.Call(hs)
		if bi == 0 {
			if bs := winapi.Get(vi, winapi.INotificationVisual_Bindings); bs != 0 { // IVector: GetAt 6, Size 7
				if winapi.GetInt32(bs, 7) > 0 {
					winapi.Com(bs, 6, 0, uintptr(unsafe.Pointer(&bi)))
				}
				winapi.Release(bs)
			}
		}
	}
	if bi != 0 {
		if ts := winapi.Get(bi, winapi.INotificationBinding_GetTextElements); ts != 0 {
			var body []string
			n := winapi.GetInt32(ts, 7)
			for i := int32(0); i < n && i < 6; i++ {
				var te uintptr
				winapi.Com(ts, 6, uintptr(i), uintptr(unsafe.Pointer(&te)))
				s := strings.TrimSpace(winapi.GetHS(te, winapi.IAdaptiveNotificationText_Text))
				winapi.Release(te)
				if s == "" {
					continue
				}
				if title == "" {
					title = s
				} else {
					body = append(body, s)
				}
			}
			text = strings.Join(body, " ")
			winapi.Release(ts)
		}
	}
	winapi.Release(bi)
	winapi.Release(vi)
	winapi.Release(no)
	return
}

// --- oryginalne przyciski dymków (przez automatyzację interfejsu Windows) ---

type toastReq struct {
	kind        string // capture, act, open, rstart, rsend, rcancel
	id          int64
	i           int
	title, body string
	app, text   string
	channel     string // dokładny kanał Discorda, jeśli znany
	fallback    func()
}

var toastCh = make(chan toastReq, 32)

type toastView struct {
	el    uintptr
	btns  []uintptr
	names []string
	text  string
	edit  uintptr // pole odpowiedzi w dymku
}

func (t *toastView) free() {
	winapi.Release(t.el)
	winapi.Release(t.edit)
	for _, b := range t.btns {
		winapi.Release(b)
	}
}

func invoke(el uintptr) bool {
	var p uintptr
	if !winapi.Com(el, winapi.IUIAutomationElement_GetCurrentPatternAs, 10000, uintptr(unsafe.Pointer(&winapi.IID_IUIAutomationInvokePattern)), uintptr(unsafe.Pointer(&p))).Ok() || p == 0 {
		return false
	}
	defer winapi.Release(p)
	return winapi.Com(p, winapi.IUIAutomationInvokePattern_Invoke).Ok()
}

func toastWorker(post func(func(*widget.Island))) {
	clsid := winapi.GUID{A: 0xFF48DBA4, B: 0x60EF, C: 0x4201, D: [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	var ui, all uintptr
	r, _, _ := winapi.PCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&winapi.IID_IUIAutomation)), uintptr(unsafe.Pointer(&ui)))
	if winapi.HR(r).Ok() {
		all = winapi.Get(ui, winapi.IUIAutomation_CreateTrueCondition)
	}
	if all == 0 {
		winapi.Logf("toasts: automation unavailable %v", winapi.HR(r))
	}
	held := map[int64]*toastView{}
	var order []int64
	talks := map[int64]*talk{}
	keep := func(id int64, v *toastView) {
		if o := held[id]; o != nil {
			o.free()
		} else {
			order = append(order, id)
		}
		held[id] = v
		for len(order) > 6 {
			if o := held[order[0]]; o != nil {
				o.free()
			}
			delete(held, order[0])
			order = order[1:]
		}
	}
	shown := map[string]int64{} // tryb zapasowy: dymki pokazane bez dostępu do listy
	waiting := map[string]time.Time{}
	nextID := int64(-100)
	start := time.Now()
	for {
		select {
		case q := <-toastCh:
			switch q.kind {
			case "capture":
				for try := 0; try < 8 && all != 0 && (try < 2 || len(toastCh) == 0); try++ {
					if v := matchToast(scanToasts(ui, all), q.title, q.body); v != nil {
						keep(q.id, v)
						id, names := q.id, v.names
						if v.edit != 0 {
							post(func(is *widget.Island) { is.SetChat(id) })
						} else if len(v.btns) > 0 {
							post(func(is *widget.Island) { is.SetActions(id, names) })
						}
						break
					}
					time.Sleep(180 * time.Millisecond)
				}
			case "act":
				f := matchToast(scanToasts(ui, all), q.title, q.body)
				if f == nil || q.i >= len(f.btns) || !invoke(f.btns[q.i]) {
					winapi.Logf("toasts: button no longer active")
					q.fallback()
				}
				if f != nil {
					f.free()
				}
			case "open":
				if q.channel != "" && selectChannel(q.channel) != nil {
					openApp(q.app)
					break
				}
				f := matchToast(scanToasts(ui, all), q.title, q.body)
				if f == nil || !activateToast(f) {
					q.fallback()
				}
				if f != nil {
					f.free()
				}
			case "rstart":
				v := held[q.id]
				discord := isDiscord(q.app)
				switch {
				case q.channel != "": // kanał znany od Discorda, dymek niepotrzebny
				case v != nil && v.edit != 0:
				case q.app != "" && all != 0 && (v != nil || discord):
					// klikamy tylko dymek, który w tej chwili naprawdę pokazuje tę wiadomość
					if f := matchToast(scanToasts(ui, all), q.title, q.body); f != nil {
						if t := openTalk(q.app, q.title, func() bool { return activateToast(f) }); t != nil {
							talks[q.id] = t
							t.putBack()
							time.Sleep(90 * time.Millisecond)
						}
						f.free()
					}
				}
				id := q.id
				if v == nil || v.edit == 0 {
					if t := talks[q.id]; discord && q.channel == "" && widget.OnServer(q.title) && (t == nil || !t.exact) {
						// powiedz od razu, zanim użytkownik zacznie pisać
						msg := widget.Tr("Discord doesn't say which server this came from, so it can't be sent safely from here. Turn on Exact replies in Settings.")
						if dlinkOn.Load() {
							msg = widget.Tr("This message couldn't be matched to a channel, so it can't be sent safely from here.")
						}
						post(func(is *widget.Island) { is.ReplyDone(id, false, msg) })
						break
					}
				}
				post(func(is *widget.Island) { is.ReplyReady(id) })
			case "rsend":
				ok, msg := sendReply(ui, all, held[q.id], talks[q.id], q)
				delete(talks, q.id)
				id := q.id
				winapi.Logf("reply: %s sent=%v", widget.AppToken(q.app), ok)
				post(func(is *widget.Island) { is.ReplyDone(id, ok, msg) })
			case "rcancel":
				delete(talks, q.id)
			}
		case <-time.After(600 * time.Millisecond):
			if all == 0 || notifsOff.Load() || time.Since(start) < 8*time.Second {
				continue
			}
			live := map[string]bool{}
			for _, v := range scanToasts(ui, all) {
				live[v.text] = true
				if v.text == "" || shown[v.text] != 0 {
					v.free()
					continue
				}
				if listenerOK.Load() {
					// dymek widać, ale na liście Windows go nie ma: odczekaj chwilę i pokaż go sami
					l, _ := noteTitles.Load().([]string)
					if widget.ToastKnown(v.text, l) || !strings.Contains(v.text, "\n") {
						shown[v.text] = 1
						v.free()
						continue
					}
					if at, ok := waiting[v.text]; !ok || time.Since(at) < 1300*time.Millisecond {
						if !ok {
							waiting[v.text] = time.Now()
						}
						v.free()
						continue
					}
					winapi.Logf("toasts: shown from the screen, missing on the Windows list")
				}
				nextID--
				id := nextID
				shown[v.text] = id
				keep(id, v)
				p := strings.SplitN(v.text, "\n", 3)
				x := &widget.Notif{ID: id, AppName: p[0], At: time.Now().UnixMilli()}
				if len(p) > 1 {
					x.Title = p[1]
				}
				if len(p) > 2 {
					x.Body = strings.ReplaceAll(p[2], "\n", " ")
				}
				if a, ok := appIDs.Load(strings.ToLower(x.AppName)); ok {
					x.App = a.(string)
				} else if strings.EqualFold(x.AppName, "Discord") {
					x.App = "com.squirrel.Discord.Discord"
				}
				x.Chat = v.edit != 0 || widget.IsChat(widget.AppToken(x.App), x.Body)
				if v.edit == 0 {
					x.Actions = v.names
				}
				post(func(is *widget.Island) { is.AddNotif(x, true) })
			}
			for t := range shown {
				if !live[t] {
					delete(shown, t)
				}
			}
			for t := range waiting {
				if !live[t] {
					delete(waiting, t)
				}
			}
		}
	}
}

// matchToast wymaga zgodności tytułu i treści: ta sama osoba może pisać w kilku miejscach.
func matchToast(vs []*toastView, title, body string) *toastView {
	var hit *toastView
	for _, v := range vs {
		if hit == nil && widget.ToastIs(v.text, title, body) {
			hit = v
		} else {
			v.free()
		}
	}
	return hit
}

// scanToasts czyta widoczne w tej chwili dymki powiadomień.
func scanToasts(ui, all uintptr) []*toastView {
	var out []*toastView
	cls := winapi.U16("Windows.UI.Core.CoreWindow")
	var w uintptr
	for k := 0; k < 80; k++ {
		w, _, _ = winapi.PFindWindowEx.Call(0, w, uintptr(unsafe.Pointer(cls)), 0)
		if w == 0 {
			break
		}
		if v, _, _ := winapi.PIsWindowVisible.Call(w); v == 0 || winapi.Cloaked(w) || winapi.ExeOf(w) != "shellexperiencehost.exe" {
			continue
		}
		var root, arr uintptr
		if !winapi.Com(ui, winapi.IUIAutomation_ElementFromHandle, w, uintptr(unsafe.Pointer(&root))).Ok() || root == 0 {
			continue
		}
		winapi.Com(root, winapi.IUIAutomationElement_FindAll, 4, all, uintptr(unsafe.Pointer(&arr)))
		winapi.Release(root)
		if arr == 0 {
			continue
		}
		n := winapi.GetInt32(arr, winapi.IUIAutomationElementArray_Length)
		var cur *toastView
		for i := int32(0); i < n && i < 250; i++ {
			var el uintptr
			if !winapi.Com(arr, winapi.IUIAutomationElementArray_GetElement, uintptr(i), uintptr(unsafe.Pointer(&el))).Ok() || el == 0 {
				continue
			}
			aid := winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentAutomationId)
			if strings.HasSuffix(aid, "ToastView") || winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentClassName) == "FlexibleToastView" {
				cur = &toastView{el: el}
				out = append(out, cur)
				continue
			}
			if cur != nil {
				name := strings.TrimSpace(winapi.GetBSTR(el, winapi.IUIAutomationElement_CurrentName))
				switch winapi.GetInt32(el, winapi.IUIAutomationElement_CurrentControlType) {
				case 50020: // tekst
					if name != "" {
						if cur.text != "" {
							cur.text += "\n"
						}
						cur.text += name
					}
				case 50004: // pole tekstowe
					if cur.edit == 0 {
						cur.edit = el
						continue
					}
				case 50000: // przycisk
					if name != "" && aid != "DismissButton" && aid != "SettingsButton" && aid != "ExpandCollapseButton" && len(cur.btns) < 3 &&
						winapi.GetInt32(el, winapi.IUIAutomationElement_CurrentIsEnabled) != 0 {
						cur.btns = append(cur.btns, el)
						cur.names = append(cur.names, name)
						continue
					}
				}
			}
			winapi.Release(el)
		}
		winapi.Release(arr)
	}
	return out
}

// --- otwieranie aplikacji ---

func shellOpen(target string) bool {
	done := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		winapi.PCoInitializeEx.Call(0, 2)
		r, _, _ := winapi.PShellExecute.Call(0, uintptr(unsafe.Pointer(winapi.U16("open"))), uintptr(unsafe.Pointer(winapi.U16(target))), 0, 0, 1)
		done <- r > 32
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(4 * time.Second):
		return true
	}
}

// openApp przywraca istniejące okno programu albo go uruchamia.
func openApp(id string) bool {
	if id == "" {
		return false
	}
	tok := widget.AppToken(id)
	if !strings.Contains(id, "!") && tok != "" {
		if w := findWindow(id); w != 0 {
			bringUp(w)
			return true
		}
	}
	if tok == "spotify" && !strings.Contains(id, "!") && shellOpen("spotify:") {
		return true
	}
	if strings.HasPrefix(id, "Windows.Defender") {
		return shellOpen("windowsdefender:")
	}
	if strings.HasPrefix(id, "Windows.SystemToast") {
		return shellOpen("ms-settings:")
	}
	return shellOpen(`shell:AppsFolder\` + id)
}

var (
	enumFn    func(uintptr) bool
	enumLock  = make(chan struct{}, 1)
	pEnumWins = winapi.User32.NewProc("EnumWindows")
	enumProc  = syscall.NewCallback(func(w, _ uintptr) uintptr {
		if enumFn(w) {
			return 1
		}
		return 0
	})
)

func enumCallback(f func(uintptr) bool) func() {
	return func() {
		enumLock <- struct{}{}
		enumFn = f
		pEnumWins.Call(enumProc, 0)
		<-enumLock
	}
}

// windowsBlocks sprawdza (tylko odczyt), czy w ustawieniach Windows wyłączono powiadomienia:
// "*" = wszystkie, "Discord" = tylko Discord.
func windowsBlocks() []string {
	const base = `Software\Microsoft\Windows\CurrentVersion\`
	off := func(key, val string) bool {
		v, n := uint32(1), uint32(4)
		r, _, _ := winapi.PRegGet.Call(hkcu, uintptr(unsafe.Pointer(winapi.U16(base+key))), uintptr(unsafe.Pointer(winapi.U16(val))), 0x10, 0,
			uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n)))
		return r == 0 && v == 0
	}
	if off("PushNotifications", "ToastEnabled") {
		return []string{"*"}
	}
	var out []string
	var h uintptr
	if r, _, _ := winapi.PRegOpen.Call(hkcu, uintptr(unsafe.Pointer(winapi.U16(base+`Notifications\Settings`))), 0, 0x20019, uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil
	}
	defer winapi.PRegClose.Call(h)
	buf := make([]uint16, 260)
	for i := uintptr(0); i < 2000; i++ {
		n := uint32(len(buf))
		r, _, _ := winapi.PRegEnum.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		id := syscall.UTF16ToString(buf[:n])
		if !isDiscord(id) {
			continue
		}
		// same wyłączone dymki nie przeszkadzają; blokuje dopiero brak dymków i centrum powiadomień naraz
		if k := `Notifications\Settings\` + id; (off(k, "Enabled") || off(k, "ShowInActionCenter") && off(k, "ShowBanner")) && !widget.Has(out, friendly(id)) {
			out = append(out, friendly(id))
		}
	}
	sort.Strings(out)
	return out
}
