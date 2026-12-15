package windows

// Okno wyspy, zasobnik, menu i główna pętla programu.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"wyspa/internal/audio"
	"wyspa/internal/gfx"
	"wyspa/internal/version"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

const wmTray = 0x8001

type app struct {
	is    *widget.Island
	hwnd  uintptr
	inst  uintptr
	event uintptr
	mu    sync.Mutex
	inbox []func(*widget.Island)

	mon      uintptr
	mrc, wrc winapi.Rect
	scale    float32

	dc, bmp   uintptr
	dib       []byte
	dw, dh    int
	cv        gfx.Canvas
	visible   bool
	wantMenu  bool
	inMenu    bool
	dirty     bool
	wheelAcc  int
	hwheelAcc int
	arrow     uintptr // kursor „Wybór normalny”
	hand      uintptr // kursor „Wybór linku”
	isHand    bool
	high      uint16
	tbMsg     uint32
	ding      []byte
	hidden    bool // okno pominięte przy przechwytywaniu ekranu
	back      *gfx.Backdrop
	chime     []byte
	wins      []*pwin // okna ustawień i powitania
	panelProc uintptr
	hot       [widget.HkN]widget.Hotkey // zarejestrowane globalne skróty
	hotSet    bool
	thumbOnce sync.Once // wątek podglądów plików
	through   bool      // okno przepuszcza mysz (tryb „tylko skrót”)
}

var A app

func (a *app) post(f func(*widget.Island)) {
	a.mu.Lock()
	a.inbox = append(a.inbox, f)
	a.mu.Unlock()
	winapi.PSetEvent.Call(a.event)
}

// --- akcje wyspy ---

func (a *app) Media(cmd string, arg int64) {
	select {
	case mediaCh <- mediaCmd{cmd, arg}:
	default:
	}
}
func (a *app) OpenApp(id string) { go openApp(id) }
func (a *app) OpenNotif(n *widget.Notif) {
	id, aumid := n.ID, n.App
	if n.WinID != 0 {
		id = n.WinID
	}
	open := func() {
		if openApp(aumid) {
			a.Dismiss(id)
		}
	}
	select {
	case toastCh <- toastReq{kind: "open", id: n.ID, title: n.Title, body: n.Body, app: n.App, channel: n.Channel, fallback: func() { go open() }}:
	default:
		go open()
	}
}
func (a *app) ToastAction(id int64, i int) {
	aumid, title, body := "", "", ""
	for _, n := range a.is.Notifs {
		if n.ID == id {
			aumid, title, body = n.App, n.Title, n.Body
		}
	}
	select {
	case toastCh <- toastReq{kind: "act", id: id, i: i, title: title, body: body, fallback: func() { go openApp(aumid) }}:
	default:
	}
}
func (a *app) Dismiss(id int64) {
	select {
	case dismissCh <- id:
	default:
	}
}
func (a *app) Ring(on bool) {
	if !on {
		winapi.PPlaySound.Call(0, 0, 0)
		return
	}
	if a.chime == nil {
		a.chime = audio.MakeChime()
	}
	winapi.PPlaySound.Call(uintptr(unsafe.Pointer(&a.chime[0])), 0, 4|1|8|2)
}
func (a *app) Ding() {
	if a.ding == nil {
		a.ding = audio.MakeDing()
	}
	winapi.PPlaySound.Call(uintptr(unsafe.Pointer(&a.ding[0])), 0, 4|1|2)
}
func (a *app) Save() {
	a.dirty = true
	notifsOff.Store(a.is.Cfg.NoNotifs)
}
func (a *app) Menu() { a.wantMenu = true }
func (a *app) OpenURI(u string) {
	if u == widget.UriLogs {
		u = winapi.DataDir()
	}
	go shellOpen(u)
}

func (a *app) Volume(seq int, delta, abs float32) {
	if delta == 0 && abs < 0 {
		abs = -1
	}
	select {
	case volCh <- volCmd{delta, abs, a.is.Cfg.SysVol, seq}:
	default:
	}
}

// Focus daje wyspie klawiaturę na czas pisania, a potem oddaje ją poprzedniemu oknu. Zmienia tylko
// WS_EX_NOACTIVATE: nadpisanie całego stylu gubiło WS_EX_ACCEPTFILES z DragAcceptFiles i po pierwszym
// pisaniu na wyspie Windows przestawał przyjmować upuszczane pliki aż do ponownego uruchomienia.
func (a *app) Focus(on bool) {
	a.setExStyle(0x08000000, !on)
	fg, _, _ := winapi.PGetForeground.Call()
	if on {
		if fg != 0 && fg != a.hwnd {
			lastFg.Store(fg)
		}
		winapi.PSetForeground.Call(a.hwnd)
		winapi.PSetFocus.Call(a.hwnd)
	} else if p := lastFg.Load(); fg == a.hwnd && p != 0 {
		winapi.PSetForeground.Call(p)
	}
}

// setExStyle włącza albo wyłącza bity rozszerzonego stylu okna wyspy, a resztę zostawia;
// WS_EX_ACCEPTFILES (upuszczanie plików) jest zawsze włączony.
func (a *app) setExStyle(bits uintptr, on bool) {
	exStyle := int32(-20)
	st, _, _ := winapi.PGetWindowLong.Call(a.hwnd, uintptr(exStyle))
	st = st&0xFFFFFFFF | 0x80000 | 8 | 0x80 | 0x10 // warstwowe, zawsze na wierzchu, bez paska zadań, pliki
	if on {
		st |= bits
	} else {
		st &^= bits
	}
	winapi.PSetWindowLongPtr.Call(a.hwnd, uintptr(exStyle), st)
}

func (a *app) Clipboard() string { return clipGet() }

func (a *app) toast(q toastReq) {
	select {
	case toastCh <- q:
	default:
		winapi.Logf("toasts: queue full")
	}
}
func (a *app) ReplyStart(n *widget.Notif) {
	a.toast(toastReq{kind: "rstart", id: n.ID, title: n.Title, body: n.Body, app: n.App, channel: n.Channel})
}
func (a *app) ReplySend(n *widget.Notif, text string) {
	a.toast(toastReq{kind: "rsend", id: n.ID, title: n.Title, body: n.Body, app: n.App, channel: n.Channel, text: text})
}
func (a *app) ReplyCancel(n *widget.Notif) { a.toast(toastReq{kind: "rcancel", id: n.ID}) }
func (a *app) DiscordConnect(id, secret string) {
	select {
	case dlink.Connect <- widget.DiscordCreds{ID: id, Secret: secret}:
	default:
	}
}
func (a *app) Autostart(set, on bool) bool {
	if set {
		setAutostart(on)
	}
	return autostart()
}

func (a *app) cfgPath() string { return filepath.Join(winapi.DataDir(), "ustawienia.json") }

func (a *app) saveNow() {
	a.dirty = false
	b, err := json.MarshalIndent(&a.is.Cfg, "", "  ")
	if err != nil {
		return
	}
	tmp := a.cfgPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, a.cfgPath())
	}
}

// --- autostart ---

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const hkcu = 0x80000001

func autostart() bool {
	r, _, _ := winapi.PRegGet.Call(hkcu, uintptr(unsafe.Pointer(winapi.U16(runKey))), uintptr(unsafe.Pointer(winapi.U16(version.Name))), 2, 0, 0, 0)
	return r == 0
}

func setAutostart(on bool) {
	if !on {
		winapi.PRegDel.Call(hkcu, uintptr(unsafe.Pointer(winapi.U16(runKey))), uintptr(unsafe.Pointer(winapi.U16(version.Name))))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	w, err := syscall.UTF16FromString(`"` + exe + `"`)
	if err != nil {
		return
	}
	winapi.PRegSet.Call(hkcu, uintptr(unsafe.Pointer(winapi.U16(runKey))), uintptr(unsafe.Pointer(winapi.U16(version.Name))), 1, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2))
}

// --- ekran ---

func (a *app) refreshMonitor() {
	a.mon, _, _ = winapi.PMonitorFromPoint.Call(0, 1)
	mi := struct {
		cb       uint32
		mon, wrk winapi.Rect
		fl       uint32
	}{cb: 40}
	winapi.PGetMonitorInfo.Call(a.mon, uintptr(unsafe.Pointer(&mi)))
	a.mrc, a.wrc = mi.mon, mi.wrk
	dx, dy := uint32(96), uint32(96)
	winapi.PGetDpiForMon.Call(a.mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	if dx < 48 || dx > 960 {
		dx = 96
	}
	a.scale = float32(dx) / 96
}

// watchForeground sprawdza, czy na wierzchu jest okno zmaksymalizowane lub pełnoekranowe.
func (a *app) watchForeground() {
	w, _, _ := winapi.PGetForeground.Call()
	if w == 0 || w == a.hwnd {
		return
	}
	switch winapi.ClassName(w) {
	case "Shell_TrayWnd", "Windows.UI.Core.CoreWindow", "XamlExplorerHostIslandWindow", "MultitaskingViewFrame", "ForegroundStaging", "#32768", "TopLevelWindowForOverflowXamlIsland":
		return // menu Start, pasek zadań itp. nie zmieniają stanu
	}
	lastFg.Store(w)
	a.is.Maximized, a.is.Fullscreen = false, false
	switch winapi.ClassName(w) {
	case "Progman", "WorkerW":
		return
	}
	if m, _, _ := winapi.PMonitorFromWindow.Call(w, 2); m != a.mon {
		return
	}
	var r winapi.Rect
	winapi.PGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
	z, _, _ := winapi.PIsZoomed.Call(w)
	gwlStyle := int32(-16)
	st, _, _ := winapi.PGetWindowLong.Call(w, uintptr(gwlStyle))
	caption := st&0xC00000 == 0xC00000
	a.is.Maximized = z != 0
	if r.L <= a.mrc.L && r.T <= a.mrc.T && r.R >= a.mrc.R && r.B >= a.mrc.B && !(z != 0 && caption) {
		a.is.Fullscreen = true
	}
}

func (a *app) cursor() (float32, float32) {
	var p winapi.Point
	winapi.PGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	cx := (a.mrc.L + a.mrc.R) / 2
	z, sh := a.geometry()
	return float32(p.X-cx)/z - sh, float32(p.Y-a.wrc.T) / z
}

// geometry zwraca skalę rysowania (DPI x wielkość z ustawień) i przesunięcie wyspy od środka.
func (a *app) geometry() (z, shift float32) {
	z = a.scale * a.is.ZoomFor(float32(a.wrc.B-a.wrc.T)/a.scale)
	return z, a.is.Shift(float32(a.wrc.R-a.wrc.L) / z)
}

func (a *app) render() {
	is := a.is
	if is.Key.Kind == widget.VHidden && is.Y.Still() {
		if a.visible {
			winapi.PShowWindow.Call(a.hwnd, 0)
			a.visible = false
		}
		wantBlur(nil)
		return
	}
	z, sh := a.geometry()
	x, y, w, h := is.Bounds(z)
	if n := w * h; cap(a.cv.Pix) < n*4 {
		a.cv.Pix, a.cv.Mask = make([]byte, n*4*5/4), make([]uint8, n*5/4)
	}
	c := &a.cv
	c.W, c.H, c.S, c.Alpha = w, h, z, 1
	c.Pix, c.Mask = c.Pix[:w*h*4], c.Mask[:w*h]
	mid := (a.mrc.L+a.mrc.R)/2 + int32(math.Round(float64(sh*z)))
	dst := winapi.Point{X: mid + int32(x), Y: a.wrc.T + int32(y)}
	a.prepareBlur(int(mid), int(a.wrc.T), z)
	c.Back, c.Sx, c.Sy = a.back, int(dst.X), int(dst.Y)
	is.Draw(c, x, y)
	if w > a.dw || h > a.dh {
		nw, nh := max(a.dw, w+w/4), max(a.dh, h+h/4)
		bi := struct {
			size          uint32
			w, h          int32
			planes, bits  uint16
			comp, img     uint32
			xp, yp        int32
			used, imp, cl uint32
		}{size: 40, w: int32(nw), h: -int32(nh), planes: 1, bits: 32}
		var bits uintptr
		b, _, _ := winapi.PCreateDIBSection.Call(a.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if b == 0 || bits == 0 {
			winapi.Logf("screen: cannot create buffer %dx%d", nw, nh)
			return
		}
		winapi.PSelectObject.Call(a.dc, b)
		if a.bmp != 0 {
			winapi.PDeleteObject.Call(a.bmp)
		}
		a.bmp, a.dw, a.dh = b, nw, nh
		a.dib = unsafe.Slice((*byte)(winapi.Ptr(bits)), nw*nh*4)
	}
	for r := 0; r < h; r++ {
		copy(a.dib[r*a.dw*4:r*a.dw*4+w*4], c.Pix[r*w*4:(r+1)*w*4])
	}
	sz := winapi.Point{X: int32(w), Y: int32(h)}
	var src winapi.Point
	bf := uint32(255<<16 | 1<<24) // AC_SRC_OVER, pełne krycie, AC_SRC_ALPHA
	if r, _, e := winapi.PUpdateLayered.Call(a.hwnd, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)), a.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), 2); r == 0 {
		winapi.Logf("screen: UpdateLayeredWindow %v", e)
		if a.hidden { // okno wyłączone z przechwytywania nie daje się rysować: wróć do zwykłej przezroczystości
			pSetAffinity.Call(a.hwnd, 0)
			a.hidden, is.NoBlur = false, true
		}
	}
	if !a.visible {
		winapi.PShowWindow.Call(a.hwnd, 4)
		a.visible = true
	}
}

// --- zasobnik i menu ---

type notifyIcon struct {
	cb      uint32
	hwnd    uintptr
	id      uint32
	flags   uint32
	msg     uint32
	icon    uintptr
	tip     [128]uint16
	state   uint32
	mask    uint32
	info    [256]uint16
	ver     uint32
	title   [64]uint16
	iflags  uint32
	item    winapi.GUID
	balloon uintptr
}

func (a *app) tray(op uintptr) {
	n := notifyIcon{hwnd: a.hwnd, id: 1, flags: 7, msg: wmTray}
	n.cb = uint32(unsafe.Sizeof(n))
	sz, _, _ := winapi.PGetSystemMetrics.Call(49)
	n.icon, _, _ = winapi.PLoadImage.Call(a.inst, 1, 1, sz, sz, 0x8000)
	copy(n.tip[:], syscall.StringToUTF16(version.Name))
	winapi.PShellNotify.Call(op, uintptr(unsafe.Pointer(&n)))
}

func (a *app) showMenu() {
	if a.inMenu {
		return
	}
	a.inMenu = true
	defer func() { a.inMenu = false }()
	cfg := &a.is.Cfg
	m, _, _ := winapi.PCreatePopupMenu.Call()
	add := func(h uintptr, id int, t string, on bool) {
		f := uintptr(0)
		if on {
			f = 8
		}
		winapi.PAppendMenu.Call(h, f, uintptr(id), uintptr(unsafe.Pointer(winapi.U16(t))))
	}
	sep := func() { winapi.PAppendMenu.Call(m, 0x800, 0, 0) }
	add(m, 1, widget.Tr("Settings…"), false)
	add(m, 2, widget.Tr("Mute notifications"), a.is.Quiet())
	add(m, 3, widget.Tr("Receive notifications"), !cfg.NoNotifs)
	sep()
	add(m, 5, widget.Tr("Notification access…"), false)
	add(m, 6, widget.Tr("Open log folder"), false)
	sep()
	add(m, 9, widget.Tr("Quit ")+version.Name, false)

	prev, _, _ := winapi.PGetForeground.Call()
	var p winapi.Point
	winapi.PGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	winapi.PSetForeground.Call(a.hwnd)
	r, _, _ := winapi.PTrackPopupMenu.Call(m, 0x100|0x80|2, uintptr(p.X), uintptr(p.Y), 0, a.hwnd, 0)
	winapi.PPostMessage.Call(a.hwnd, 0, 0, 0)
	winapi.PDestroyMenu.Call(m)
	// oddaj fokus poprzedniemu oknu, chyba że kliknięto już gdzie indziej
	if fg, _, _ := winapi.PGetForeground.Call(); prev != 0 && prev != a.hwnd && (fg == a.hwnd || fg == 0) {
		winapi.PSetForeground.Call(prev)
	}
	switch r {
	case 1:
		a.Window("settings")
	case 2:
		if a.is.Quiet() {
			a.is.Click("mute", 3)
		} else {
			a.is.Click("mute", 2)
		}
	case 3:
		cfg.NoNotifs = !cfg.NoNotifs
		notifsOff.Store(cfg.NoNotifs)
	case 5:
		a.OpenURI("ms-settings:privacy-notifications")
	case 6:
		a.OpenURI(winapi.DataDir())
	case 9:
		a.Quit()
	}
	a.saveNow()
}

// setCursor pokazuje rączkę nad elementami, które można kliknąć.
func (a *app) setCursor() {
	a.isHand = a.is.Clickable()
	c := a.arrow
	if a.isHand {
		c = a.hand
	}
	winapi.PSetCursor.Call(c)
}

// refreshCursor poprawia kursor, gdy zmienił się widok, a mysz stoi w miejscu.
func (a *app) refreshCursor() {
	if !a.is.Hover || a.is.Clickable() == a.isHand {
		return
	}
	var p winapi.Point
	winapi.PGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if w, _, _ := winapi.PWindowFromPoint.Call(uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32); w == a.hwnd {
		a.setCursor()
	}
}

func (a *app) wndProc(h, msg, wp, lp uintptr) uintptr {
	switch uint32(msg) {
	case 0x21: // WM_MOUSEACTIVATE
		return 3
	case 0x20: // WM_SETCURSOR
		if lp&0xFFFF == 1 {
			a.is.Mouse(a.cursor())
			a.setCursor()
			return 1
		}
	case 0x201:
		a.is.Mouse(a.cursor())
		a.is.Mods = mods()
		a.is.Press()
		winapi.PSetCapture.Call(h)
		return 0
	case 0x202:
		a.is.Mouse(a.cursor())
		a.is.Mods = mods()
		winapi.PReleaseCapture.Call()
		a.is.Release()
		return 0
	case 0x215: // WM_CAPTURECHANGED
		return 0
	case 0x205:
		a.wantMenu = true
		return 0
	case 0x20E: // WM_MOUSEHWHEEL: kółko lub gładzik na boki
		a.hwheelAcc += int(int16(wp >> 16))
		if d := a.hwheelAcc / 120; d != 0 {
			a.hwheelAcc -= d * 120
			a.is.Mouse(a.cursor())
			switch a.is.Key {
			case widget.ViewKey{Kind: widget.VPage, Sub: widget.PgTimer}:
				a.is.Wheel(d)
			case widget.ViewKey{Kind: widget.VPage, Sub: widget.PgStop}:
				a.is.Wheel(-d)
			}
		}
		return 1
	case 0x20A:
		a.wheelAcc += int(int16(wp >> 16))
		if d := a.wheelAcc / 120; d != 0 {
			a.wheelAcc -= d * 120
			a.is.Mouse(a.cursor())
			a.is.Mods = mods() // Ctrl (albo inny klawisz z ustawień) + kółko zmienia strony
			a.is.WheelMod(d)
		}
		return 0
	case 0x218: // WM_POWERBROADCAST: PBT_APMPOWERSTATUSCHANGE, np. podłączona ładowarka
		if wp == 0xA {
			a.is.SetBattery(readBattery())
		}
		return 1
	case 0x7E, 0x2E0, 0x1A:
		a.refreshMonitor()
		return 0
	case wmTray:
		switch lp & 0xFFFF {
		case 0x202:
			a.is.Expand()
			a.is.LeftAt = a.is.Now + 4000
		case 0x205:
			a.wantMenu = true
		}
		return 0
	case 0x08: // WM_KILLFOCUS
		if a.is.Focused {
			a.is.FocusLost()
		}
		return 0
	case 0x100: // WM_KEYDOWN
		if a.is.Focused {
			c, _, _ := winapi.PGetKeyState.Call(0x11)
			l, _, _ := winapi.PGetKeyState.Call(0x12)
			a.is.Keydown(int(wp), c&0x8000 != 0 && l&0x8000 == 0)
		}
		return 0
	case 0x102: // WM_CHAR
		u := uint16(wp)
		switch {
		case !a.is.Focused || u < 32 || u == 0x7F:
		case u >= 0xD800 && u < 0xDC00:
			a.high = u
		case u >= 0xDC00 && u < 0xE000:
			a.is.Typed(string(utf16.DecodeRune(rune(a.high), rune(u))))
		default:
			a.is.Typed(string(rune(u)))
		}
		return 0
	case wmDropFiles:
		a.onDrop(wp)
		return 0
	case wmHotkey:
		if i := int(wp) - hotBase; i >= 0 && i < widget.HkN {
			a.is.Hotkey(i)
		}
		return 0
	case 0x16: // WM_ENDSESSION
		a.saveNow()
		return 0
	case 0x10, 0x02:
		if uint32(msg) == 0x10 && a.is.Focused { // Alt+F4 w trakcie pisania
			a.is.Keydown(0x1B, false)
			return 0
		}
		winapi.PPostQuit.Call(0)
		return 0
	}
	if a.tbMsg != 0 && uint32(msg) == a.tbMsg {
		a.tray(0)
		return 0
	}
	r, _, _ := winapi.PDefWindowProc.Call(h, msg, wp, lp)
	return r
}

func loadFonts() {
	dir := os.Getenv("SystemRoot")
	if dir == "" {
		dir = `C:\Windows`
	}
	dir += `\Fonts\`
	gfx.Fonts = &gfx.FontSet{Cache: map[gfx.GlyphKey]*gfx.Sprite{}, Picked: map[rune]*gfx.TTF{}}
	first := func(names ...string) *gfx.TTF {
		for _, n := range names {
			if f, err := gfx.LoadTTF(dir + n); err == nil {
				return f
			}
		}
		return nil
	}
	gfx.Fonts.Main[gfx.Reg] = first("segoeui.ttf", "tahoma.ttf", "arial.ttf", "verdana.ttf")
	gfx.Fonts.Main[gfx.Semi] = first("seguisb.ttf", "segoeuib.ttf", "tahomabd.ttf", "arialbd.ttf", "segoeui.ttf", "arial.ttf")
	if gfx.Fonts.Main[gfx.Reg] == nil || gfx.Fonts.Main[gfx.Semi] == nil {
		winapi.Logf("system fonts missing")
		os.Exit(1)
	}
	// prawdziwe pogrubienie (wcześniej „bold” był tym samym plikiem co półgruby) i najgrubsze Segoe UI Black
	gfx.Fonts.Main[gfx.Bold] = first("segoeuib.ttf", "seguisb.ttf", "tahomabd.ttf", "arialbd.ttf")
	if gfx.Fonts.Main[gfx.Bold] == nil {
		gfx.Fonts.Main[gfx.Bold] = gfx.Fonts.Main[gfx.Semi]
	}
	gfx.Fonts.Main[gfx.Heavy] = first("seguibl.ttf", "segoeuib.ttf", "ariblk.ttf", "arialbd.ttf")
	if gfx.Fonts.Main[gfx.Heavy] == nil {
		gfx.Fonts.Main[gfx.Heavy] = gfx.Fonts.Main[gfx.Bold]
	}
	for _, n := range []string{"seguiemj.ttf", "seguisym.ttf", "msyh.ttc", "YuGothR.ttc", "malgun.ttf", "Nirmala.ttc", "Nirmala.ttf", "LeelawUI.ttf", "arial.ttf"} {
		gfx.Fonts.FbPaths = append(gfx.Fonts.FbPaths, dir+n)
	}
}

// replaceOld zastępuje program pod dawną nazwą „Wyspa”: zamyka go, przejmuje ustawienia i autostart.
func replaceOld() {
	old := winapi.U16("WyspaOkno")
	for i := 0; i < 25; i++ {
		w, _, _ := winapi.PFindWindowEx.Call(0, 0, uintptr(unsafe.Pointer(old)), 0)
		if w == 0 {
			break
		}
		winapi.PPostMessage.Call(w, 0x10, 0, 0)
		time.Sleep(200 * time.Millisecond)
	}
	dst := A.cfgPath()
	if _, err := os.Stat(dst); err != nil {
		if b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Wyspa", "ustawienia.json")); err == nil {
			os.WriteFile(dst, b, 0o644)
		}
	}
	key, val := winapi.U16(runKey), winapi.U16("Wyspa")
	if r, _, _ := winapi.PRegGet.Call(hkcu, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(val)), 2, 0, 0, 0); r == 0 {
		setAutostart(true)
		winapi.PRegDel.Call(hkcu, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(val)))
	}
}

// readBattery: stan baterii z Windows; komputer stacjonarny (bez baterii) daje ok = false.
func readBattery() widget.Battery {
	var s struct { // SYSTEM_POWER_STATUS
		ac, flag, pct, saver byte
		life, full           uint32
	}
	if r, _, _ := winapi.PGetPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return widget.Battery{}
	}
	if s.flag == 128 || s.flag == 255 || s.pct > 100 { // 128: brak baterii, 255: nieznany stan
		return widget.Battery{}
	}
	return widget.Battery{Ok: true, Pct: float32(s.pct) / 100, Charging: s.flag&8 != 0 || s.ac == 1}
}

// kontrola rozmiaru struktury wymaganego przez Windows x64
var _ [976]byte = [unsafe.Sizeof(notifyIcon{})]byte{}

func Run() {
	runtime.LockOSThread()
	debug.SetGCPercent(60)
	a := &A
	// pobraną wersję podmienia ten sam program uruchomiony jako administrator, gdy folder tego wymaga
	if len(os.Args) == 4 && os.Args[1] == "/install" {
		os.Exit(installAsAdmin(os.Args[2], os.Args[3]))
	}
	exePath, _ = os.Executable()
	// po aktualizacji poprzednia wersja jeszcze się zamyka: chwilę na nią czekamy
	updated := len(os.Args) > 1 && os.Args[1] == "/updated"
	var e error
	for i := 0; ; i++ {
		mx, _, err := winapi.PCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(winapi.U16("Local\\DynamicIslandDlaWindows"))))
		if mx == 0 || err != syscall.Errno(183) {
			break
		}
		winapi.PCloseHandle.Call(mx) // inaczej blokada przetrwałaby zamknięcie poprzedniej wersji
		if !updated || i >= 150 {
			return // już działa
		}
		time.Sleep(100 * time.Millisecond)
	}
	go cleanupUpdate()
	replaceOld()
	if st, err := os.Stat(filepath.Join(winapi.DataDir(), "log.txt")); err == nil && st.Size() > 256<<10 {
		os.Remove(filepath.Join(winapi.DataDir(), "log.txt"))
	}
	if f, err := os.OpenFile(filepath.Join(winapi.DataDir(), "crash.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	winapi.Logf("start, %s %s", version.Name, version.App)
	if winapi.PSetDpiCtx.Find() == nil {
		winapi.PSetDpiCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	}
	// OLE (zawiera COM w trybie STA): potrzebne do przeciągania plików z półki do innych programów
	if r, _, _ := winapi.POleInitialize.Call(0); int32(r) < 0 {
		winapi.PCoInitializeEx.Call(0, 2)
	}
	if winapi.Uxtheme.Load() == nil { // menu zgodne z ciemnym motywem
		if p, _, _ := winapi.PGetProcAddress.Call(winapi.Uxtheme.Handle(), 135); p != 0 {
			syscall.SyscallN(p, 1)
		}
	}
	loadFonts()

	cfg := widget.DefaultConfig()
	if b, err := os.ReadFile(a.cfgPath()); err == nil {
		if json.Unmarshal(b, &cfg) != nil {
			cfg = widget.DefaultConfig()
		}
	}
	if cfg.Page != widget.PgSettings && !slices.Contains(widget.TabPages, cfg.Page) {
		cfg.Page = widget.PgTimer
	}
	cfg.Alarms = cfg.Alarms[:min(len(cfg.Alarms), widget.MaxAlarms)]
	for i := range cfg.Alarms {
		al := &cfg.Alarms[i]
		al.H, al.M = widget.WrapInt(al.H, 24), widget.WrapInt(al.M, 60)
	}
	notifsOff.Store(cfg.NoNotifs)
	a.is = widget.NewIsland(a, cfg)
	a.refreshMonitor()

	a.inst, _, _ = winapi.PGetModuleHandle.Call(0)
	a.event, _, _ = winapi.PCreateEvent.Call(0, 0, 0, 0)
	a.arrow, _, _ = winapi.PLoadCursor.Call(0, 32512)
	a.hand, _, _ = winapi.PLoadCursor.Call(0, 32649)
	cls := winapi.U16("DynamicIslandOkno")
	wc := struct {
		cb, style   uint32
		proc        uintptr
		cx, wx      int32
		inst, icon  uintptr
		cursor, bg  uintptr
		menu, class uintptr
		small       uintptr
	}{proc: syscall.NewCallback(a.wndProc), inst: a.inst, cursor: a.arrow, class: uintptr(unsafe.Pointer(cls))}
	wc.cb = uint32(unsafe.Sizeof(wc))
	winapi.PRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	a.hwnd, _, e = winapi.PCreateWindowEx.Call(0x80000|8|0x80|0x08000000, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(winapi.U16(version.Name))), 0x80000000, 0, 0, 1, 1, 0, 0, a.inst, 0)
	runtime.KeepAlive(cls)
	if a.hwnd == 0 {
		winapi.Logf("window: %v", e)
		return
	}
	a.acceptDrops()
	a.dc, _, _ = winapi.PCreateCompatibleDC.Call(0)
	t, _, _ := winapi.PRegisterWinMsg.Call(uintptr(unsafe.Pointer(winapi.U16("TaskbarCreated"))))
	a.tbMsg = uint32(t)
	a.tray(0)
	a.is.Tick(time.Now(), .001)
	a.is.NoteVersion()
	if !cfg.Welcomed {
		a.is.Cfg.Welcomed = true
		a.dirty = true
		a.is.AddNotif(&widget.Notif{ID: -1, Own: true, Glyph: "check", AppName: version.Name, Title: version.Name + widget.Tr(" is running"),
			Body: widget.Tr("Click the island to expand it. Right-click to open the menu."), At: a.is.Now}, true)
	}

	worker("music", func() { mediaWorker(a.post) })
	worker("audio", meterWorker)
	worker("bass", bassWorker)
	worker("blur", blurWorker)
	worker("volume", func() { volWorker(a.post) })
	worker("slider", sliderWorker)
	worker("notifications", func() { notifWorker(a.post) })
	worker("toasts", func() { toastWorker(a.post) })
	worker("perf", func() { perfWorker(a.post) })

	startDiscordLink(a.post)

	a.loop()

	a.saveNow()
	a.Ring(false)
	a.tray(2)
}

func (a *app) loop() {
	var msg struct {
		hwnd   uintptr
		msg    uint32
		wp, lp uintptr
		time   uint32
		pt     winapi.Point
		priv   uint32
	}
	last := time.Now()
	var fgAt, topAt, battAt, appAt time.Time
	for {
		for {
			r, _, _ := winapi.PPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if r == 0 {
				break
			}
			if msg.msg == 0x12 {
				return
			}
			winapi.PTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			winapi.PDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
		if a.wantMenu {
			a.wantMenu = false
			a.showMenu()
			continue
		}
		a.mu.Lock()
		in := a.inbox
		a.inbox = nil
		a.mu.Unlock()
		for _, f := range in {
			f(a.is)
		}
		now := time.Now()
		dt := float32(math.Min(now.Sub(last).Seconds(), .05))
		last = now
		if now.Sub(fgAt) > 350*time.Millisecond {
			fgAt = now
			a.watchForeground()
		}
		if now.Sub(battAt) > 30*time.Second {
			battAt = now
			a.is.SetBattery(readBattery())
		}
		if now.Sub(appAt) > time.Second {
			appAt = now
			a.watchApp()
		}
		if a.visible && now.Sub(topAt) > 1500*time.Millisecond {
			topAt = now
			winapi.PSetWindowPos.Call(a.hwnd, ^uintptr(0), 0, 0, 0, 0, 1|2|0x10|0x200)
		}
		a.is.Peak = math.Float32frombits(peakBits.Load())
		a.is.Bass = math.Float32frombits(bassBits.Load())
		bassWant.Store(a.is.ArtA.To > 0) // tło w kolorze okładki: strona muzyki albo mała wyspa z napisami
		perfWant.Store(a.is.WantPerf())
		perfGPU.Store(a.is.PerfGPU())
		perfEvery.Store(int64(a.is.PerfEvery()))
		if off := a.is.MouseOff(); off != a.through { // tryb „tylko skrót”: kliknięcia przechodzą przez zwiniętą wyspę
			a.through = off
			a.setExStyle(0x20, off) // WS_EX_TRANSPARENT
		}
		a.is.Mouse(a.cursor())
		if p := a.is.TakeDragOut(); p != "" {
			a.dragOut(p)
		}
		a.syncHotkeys()
		a.is.Tick(now, dt)
		if on := (a.is.Key == widget.ViewKey{Kind: widget.VPage, Sub: widget.PgMedia}); on != mediaPage.Load() {
			mediaPage.Store(on)
			if on {
				a.is.SendVol(0, -1)
			}
		}
		a.render()
		a.refreshWins(now)
		a.refreshCursor()
		if a.dirty {
			a.saveNow()
		}
		w := a.is.Wait()
		if w == 0 {
			if r, _, _ := winapi.PDwmFlush.Call(); r != 0 {
				time.Sleep(8 * time.Millisecond)
			}
			continue
		}
		winapi.PMsgWait.Call(1, uintptr(unsafe.Pointer(&a.event)), uintptr(w), 0x4FF, 4)
	}
}
