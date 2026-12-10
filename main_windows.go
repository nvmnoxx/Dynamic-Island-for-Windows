package main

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
)

const wmTray = 0x8001

type app struct {
	is    *island
	hwnd  uintptr
	inst  uintptr
	event uintptr
	mu    sync.Mutex
	inbox []func(*island)

	mon      uintptr
	mrc, wrc rect
	scale    float32

	dc, bmp   uintptr
	dib       []byte
	dw, dh    int
	cv        canvas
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
	back      *backdrop
	chime     []byte
	wins      []*pwin // okna ustawień i powitania
	panelProc uintptr
}

var A app

func (a *app) post(f func(*island)) {
	a.mu.Lock()
	a.inbox = append(a.inbox, f)
	a.mu.Unlock()
	pSetEvent.Call(a.event)
}

// --- akcje wyspy ---

func (a *app) Media(cmd string, arg int64) {
	select {
	case mediaCh <- mediaCmd{cmd, arg}:
	default:
	}
}
func (a *app) OpenApp(id string) { go openApp(id) }
func (a *app) OpenNotif(n *notif) {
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
	for _, n := range a.is.notifs {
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
		pPlaySound.Call(0, 0, 0)
		return
	}
	if a.chime == nil {
		a.chime = makeChime()
	}
	pPlaySound.Call(uintptr(unsafe.Pointer(&a.chime[0])), 0, 4|1|8|2)
}
func (a *app) Ding() {
	if a.ding == nil {
		a.ding = makeDing()
	}
	pPlaySound.Call(uintptr(unsafe.Pointer(&a.ding[0])), 0, 4|1|2)
}
func (a *app) Save() {
	a.dirty = true
	notifsOff.Store(a.is.cfg.NoNotifs)
}
func (a *app) Menu() { a.wantMenu = true }
func (a *app) OpenURI(u string) {
	if u == uriLogs {
		u = dataDir()
	}
	go shellOpen(u)
}

func (a *app) Volume(seq int, delta, abs float32) {
	if delta == 0 && abs < 0 {
		abs = -1
	}
	select {
	case volCh <- volCmd{delta, abs, a.is.cfg.SysVol, seq}:
	default:
	}
}

// Focus daje wyspie klawiaturę na czas pisania, a potem oddaje ją poprzedniemu oknu.
func (a *app) Focus(on bool) {
	exStyle := int32(-20)
	st := uintptr(0x80000 | 8 | 0x80)
	if !on {
		st |= 0x08000000
	}
	pSetWindowLongPtr.Call(a.hwnd, uintptr(exStyle), st)
	fg, _, _ := pGetForeground.Call()
	if on {
		if fg != 0 && fg != a.hwnd {
			lastFg.Store(fg)
		}
		pSetForeground.Call(a.hwnd)
		pSetFocus.Call(a.hwnd)
	} else if p := lastFg.Load(); fg == a.hwnd && p != 0 {
		pSetForeground.Call(p)
	}
}
func (a *app) Clipboard() string { return clipGet() }

func (a *app) toast(q toastReq) {
	select {
	case toastCh <- q:
	default:
		logf("toasts: queue full")
	}
}
func (a *app) ReplyStart(n *notif) {
	a.toast(toastReq{kind: "rstart", id: n.ID, title: n.Title, body: n.Body, app: n.App, channel: n.Channel})
}
func (a *app) ReplySend(n *notif, text string) {
	a.toast(toastReq{kind: "rsend", id: n.ID, title: n.Title, body: n.Body, app: n.App, channel: n.Channel, text: text})
}
func (a *app) ReplyCancel(n *notif) { a.toast(toastReq{kind: "rcancel", id: n.ID}) }
func (a *app) DiscordConnect(id, secret string) {
	select {
	case dlink.connect <- discordCreds{ID: id, Secret: secret}:
	default:
	}
}
func (a *app) Autostart(set, on bool) bool {
	if set {
		setAutostart(on)
	}
	return autostart()
}

func (a *app) cfgPath() string { return filepath.Join(dataDir(), "ustawienia.json") }

func (a *app) saveNow() {
	a.dirty = false
	b, err := json.MarshalIndent(&a.is.cfg, "", "  ")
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
	r, _, _ := pRegGet.Call(hkcu, uintptr(unsafe.Pointer(u16(runKey))), uintptr(unsafe.Pointer(u16(appName))), 2, 0, 0, 0)
	return r == 0
}

func setAutostart(on bool) {
	if !on {
		pRegDel.Call(hkcu, uintptr(unsafe.Pointer(u16(runKey))), uintptr(unsafe.Pointer(u16(appName))))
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
	pRegSet.Call(hkcu, uintptr(unsafe.Pointer(u16(runKey))), uintptr(unsafe.Pointer(u16(appName))), 1, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2))
}

// --- ekran ---

func (a *app) refreshMonitor() {
	a.mon, _, _ = pMonitorFromPoint.Call(0, 1)
	mi := struct {
		cb       uint32
		mon, wrk rect
		fl       uint32
	}{cb: 40}
	pGetMonitorInfo.Call(a.mon, uintptr(unsafe.Pointer(&mi)))
	a.mrc, a.wrc = mi.mon, mi.wrk
	dx, dy := uint32(96), uint32(96)
	pGetDpiForMon.Call(a.mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	if dx < 48 || dx > 960 {
		dx = 96
	}
	a.scale = float32(dx) / 96
}

// watchForeground sprawdza, czy na wierzchu jest okno zmaksymalizowane lub pełnoekranowe.
func (a *app) watchForeground() {
	w, _, _ := pGetForeground.Call()
	if w == 0 || w == a.hwnd {
		return
	}
	switch className(w) {
	case "Shell_TrayWnd", "Windows.UI.Core.CoreWindow", "XamlExplorerHostIslandWindow", "MultitaskingViewFrame", "ForegroundStaging", "#32768", "TopLevelWindowForOverflowXamlIsland":
		return // menu Start, pasek zadań itp. nie zmieniają stanu
	}
	lastFg.Store(w)
	a.is.maximized, a.is.fullscreen = false, false
	switch className(w) {
	case "Progman", "WorkerW":
		return
	}
	if m, _, _ := pMonitorFromWindow.Call(w, 2); m != a.mon {
		return
	}
	var r rect
	pGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
	z, _, _ := pIsZoomed.Call(w)
	gwlStyle := int32(-16)
	st, _, _ := pGetWindowLong.Call(w, uintptr(gwlStyle))
	caption := st&0xC00000 == 0xC00000
	a.is.maximized = z != 0
	if r.l <= a.mrc.l && r.t <= a.mrc.t && r.r >= a.mrc.r && r.b >= a.mrc.b && !(z != 0 && caption) {
		a.is.fullscreen = true
	}
}

func (a *app) cursor() (float32, float32) {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	cx := (a.mrc.l + a.mrc.r) / 2
	z, sh := a.geometry()
	return float32(p.x-cx)/z - sh, float32(p.y-a.wrc.t) / z
}

// geometry zwraca skalę rysowania (DPI x wielkość z ustawień) i przesunięcie wyspy od środka.
func (a *app) geometry() (z, shift float32) {
	z = a.scale * a.is.zoomFor(float32(a.wrc.b-a.wrc.t)/a.scale)
	return z, a.is.shift(float32(a.wrc.r-a.wrc.l) / z)
}

func (a *app) render() {
	is := a.is
	if is.key.kind == vHidden && is.y.still() {
		if a.visible {
			pShowWindow.Call(a.hwnd, 0)
			a.visible = false
		}
		wantBlur(nil)
		return
	}
	z, sh := a.geometry()
	x, y, w, h := is.bounds(z)
	if n := w * h; cap(a.cv.pix) < n*4 {
		a.cv.pix, a.cv.mask = make([]byte, n*4*5/4), make([]uint8, n*5/4)
	}
	c := &a.cv
	c.w, c.h, c.s, c.alpha = w, h, z, 1
	c.pix, c.mask = c.pix[:w*h*4], c.mask[:w*h]
	mid := (a.mrc.l+a.mrc.r)/2 + int32(math.Round(float64(sh*z)))
	dst := point{mid + int32(x), a.wrc.t + int32(y)}
	a.prepareBlur(int(mid), int(a.wrc.t), z)
	c.back, c.sx, c.sy = a.back, int(dst.x), int(dst.y)
	is.draw(c, x, y)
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
		b, _, _ := pCreateDIBSection.Call(a.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if b == 0 || bits == 0 {
			logf("screen: cannot create buffer %dx%d", nw, nh)
			return
		}
		pSelectObject.Call(a.dc, b)
		if a.bmp != 0 {
			pDeleteObject.Call(a.bmp)
		}
		a.bmp, a.dw, a.dh = b, nw, nh
		a.dib = unsafe.Slice((*byte)(ptr(bits)), nw*nh*4)
	}
	for r := 0; r < h; r++ {
		copy(a.dib[r*a.dw*4:r*a.dw*4+w*4], c.pix[r*w*4:(r+1)*w*4])
	}
	sz := point{int32(w), int32(h)}
	var src point
	bf := uint32(255<<16 | 1<<24) // AC_SRC_OVER, pełne krycie, AC_SRC_ALPHA
	if r, _, e := pUpdateLayered.Call(a.hwnd, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)), a.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), 2); r == 0 {
		logf("screen: UpdateLayeredWindow %v", e)
		if a.hidden { // okno wyłączone z przechwytywania nie daje się rysować: wróć do zwykłej przezroczystości
			pSetAffinity.Call(a.hwnd, 0)
			a.hidden, is.noBlur = false, true
		}
	}
	if !a.visible {
		pShowWindow.Call(a.hwnd, 4)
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
	item    guid
	balloon uintptr
}

func (a *app) tray(op uintptr) {
	n := notifyIcon{hwnd: a.hwnd, id: 1, flags: 7, msg: wmTray}
	n.cb = uint32(unsafe.Sizeof(n))
	sz, _, _ := pGetSystemMetrics.Call(49)
	n.icon, _, _ = pLoadImage.Call(a.inst, 1, 1, sz, sz, 0x8000)
	copy(n.tip[:], syscall.StringToUTF16(appName))
	pShellNotify.Call(op, uintptr(unsafe.Pointer(&n)))
}

func (a *app) showMenu() {
	if a.inMenu {
		return
	}
	a.inMenu = true
	defer func() { a.inMenu = false }()
	cfg := &a.is.cfg
	m, _, _ := pCreatePopupMenu.Call()
	add := func(h uintptr, id int, t string, on bool) {
		f := uintptr(0)
		if on {
			f = 8
		}
		pAppendMenu.Call(h, f, uintptr(id), uintptr(unsafe.Pointer(u16(t))))
	}
	sep := func() { pAppendMenu.Call(m, 0x800, 0, 0) }
	add(m, 1, tr("Settings…"), false)
	add(m, 2, tr("Mute notifications"), a.is.quiet())
	add(m, 3, tr("Receive notifications"), !cfg.NoNotifs)
	sep()
	add(m, 5, tr("Notification access…"), false)
	add(m, 6, tr("Open log folder"), false)
	sep()
	add(m, 9, tr("Quit ")+appName, false)

	prev, _, _ := pGetForeground.Call()
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pSetForeground.Call(a.hwnd)
	r, _, _ := pTrackPopupMenu.Call(m, 0x100|0x80|2, uintptr(p.x), uintptr(p.y), 0, a.hwnd, 0)
	pPostMessage.Call(a.hwnd, 0, 0, 0)
	pDestroyMenu.Call(m)
	// oddaj fokus poprzedniemu oknu, chyba że kliknięto już gdzie indziej
	if fg, _, _ := pGetForeground.Call(); prev != 0 && prev != a.hwnd && (fg == a.hwnd || fg == 0) {
		pSetForeground.Call(prev)
	}
	switch r {
	case 1:
		a.Window("settings")
	case 2:
		if a.is.quiet() {
			a.is.click("mute", 3)
		} else {
			a.is.click("mute", 2)
		}
	case 3:
		cfg.NoNotifs = !cfg.NoNotifs
		notifsOff.Store(cfg.NoNotifs)
	case 5:
		a.OpenURI("ms-settings:privacy-notifications")
	case 6:
		a.OpenURI(dataDir())
	case 9:
		a.Quit()
	}
	a.saveNow()
}

// setCursor pokazuje rączkę nad elementami, które można kliknąć.
func (a *app) setCursor() {
	a.isHand = a.is.clickable()
	c := a.arrow
	if a.isHand {
		c = a.hand
	}
	pSetCursor.Call(c)
}

// refreshCursor poprawia kursor, gdy zmienił się widok, a mysz stoi w miejscu.
func (a *app) refreshCursor() {
	if !a.is.hover || a.is.clickable() == a.isHand {
		return
	}
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if w, _, _ := pWindowFromPoint.Call(uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32); w == a.hwnd {
		a.setCursor()
	}
}

func (a *app) wndProc(h, msg, wp, lp uintptr) uintptr {
	switch uint32(msg) {
	case 0x21: // WM_MOUSEACTIVATE
		return 3
	case 0x20: // WM_SETCURSOR
		if lp&0xFFFF == 1 {
			a.is.mouse(a.cursor())
			a.setCursor()
			return 1
		}
	case 0x201:
		a.is.mouse(a.cursor())
		a.is.press()
		pSetCapture.Call(h)
		return 0
	case 0x202:
		a.is.mouse(a.cursor())
		pReleaseCapture.Call()
		a.is.release()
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
			a.is.mouse(a.cursor())
			switch a.is.key {
			case viewKey{vPage, pgTimer}:
				a.is.wheel(d)
			case viewKey{vPage, pgStop}:
				a.is.wheel(-d)
			}
		}
		return 1
	case 0x20A:
		a.wheelAcc += int(int16(wp >> 16))
		if d := a.wheelAcc / 120; d != 0 {
			a.wheelAcc -= d * 120
			a.is.mouse(a.cursor())
			if wp&8 != 0 { // MK_CONTROL: Ctrl + kółko zmienia strony
				a.is.wheelCtrl(d)
			} else {
				a.is.wheel(d)
			}
		}
		return 0
	case 0x218: // WM_POWERBROADCAST: PBT_APMPOWERSTATUSCHANGE, np. podłączona ładowarka
		if wp == 0xA {
			a.is.setBattery(readBattery())
		}
		return 1
	case 0x7E, 0x2E0, 0x1A:
		a.refreshMonitor()
		return 0
	case wmTray:
		switch lp & 0xFFFF {
		case 0x202:
			a.is.expand()
			a.is.leftAt = a.is.now + 4000
		case 0x205:
			a.wantMenu = true
		}
		return 0
	case 0x08: // WM_KILLFOCUS
		if a.is.focused {
			a.is.focusLost()
		}
		return 0
	case 0x100: // WM_KEYDOWN
		if a.is.focused {
			c, _, _ := pGetKeyState.Call(0x11)
			l, _, _ := pGetKeyState.Call(0x12)
			a.is.keydown(int(wp), c&0x8000 != 0 && l&0x8000 == 0)
		}
		return 0
	case 0x102: // WM_CHAR
		u := uint16(wp)
		switch {
		case !a.is.focused || u < 32 || u == 0x7F:
		case u >= 0xD800 && u < 0xDC00:
			a.high = u
		case u >= 0xDC00 && u < 0xE000:
			a.is.typed(string(utf16.DecodeRune(rune(a.high), rune(u))))
		default:
			a.is.typed(string(rune(u)))
		}
		return 0
	case 0x16: // WM_ENDSESSION
		a.saveNow()
		return 0
	case 0x10, 0x02:
		if uint32(msg) == 0x10 && a.is.focused { // Alt+F4 w trakcie pisania
			a.is.keydown(0x1B, false)
			return 0
		}
		pPostQuit.Call(0)
		return 0
	}
	if a.tbMsg != 0 && uint32(msg) == a.tbMsg {
		a.tray(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, wp, lp)
	return r
}

func loadFonts() {
	dir := os.Getenv("SystemRoot")
	if dir == "" {
		dir = `C:\Windows`
	}
	dir += `\Fonts\`
	fonts = &fontSet{cache: map[glyphKey]*sprite{}, picked: map[rune]*ttf{}}
	first := func(names ...string) *ttf {
		for _, n := range names {
			if f, err := loadTTF(dir + n); err == nil {
				return f
			}
		}
		return nil
	}
	fonts.main[reg] = first("segoeui.ttf", "tahoma.ttf", "arial.ttf", "verdana.ttf")
	fonts.main[semi] = first("seguisb.ttf", "segoeuib.ttf", "tahomabd.ttf", "arialbd.ttf", "segoeui.ttf", "arial.ttf")
	if fonts.main[reg] == nil || fonts.main[semi] == nil {
		logf("system fonts missing")
		os.Exit(1)
	}
	// prawdziwe pogrubienie (wcześniej „bold” był tym samym plikiem co półgruby) i najgrubsze Segoe UI Black
	fonts.main[bold] = first("segoeuib.ttf", "seguisb.ttf", "tahomabd.ttf", "arialbd.ttf")
	if fonts.main[bold] == nil {
		fonts.main[bold] = fonts.main[semi]
	}
	fonts.main[heavy] = first("seguibl.ttf", "segoeuib.ttf", "ariblk.ttf", "arialbd.ttf")
	if fonts.main[heavy] == nil {
		fonts.main[heavy] = fonts.main[bold]
	}
	for _, n := range []string{"seguiemj.ttf", "seguisym.ttf", "msyh.ttc", "YuGothR.ttc", "malgun.ttf", "Nirmala.ttc", "Nirmala.ttf", "LeelawUI.ttf", "arial.ttf"} {
		fonts.fbPaths = append(fonts.fbPaths, dir+n)
	}
}

// replaceOld zastępuje program pod dawną nazwą „Wyspa”: zamyka go, przejmuje ustawienia i autostart.
func replaceOld() {
	old := u16("WyspaOkno")
	for i := 0; i < 25; i++ {
		w, _, _ := pFindWindowEx.Call(0, 0, uintptr(unsafe.Pointer(old)), 0)
		if w == 0 {
			break
		}
		pPostMessage.Call(w, 0x10, 0, 0)
		time.Sleep(200 * time.Millisecond)
	}
	dst := A.cfgPath()
	if _, err := os.Stat(dst); err != nil {
		if b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Wyspa", "ustawienia.json")); err == nil {
			os.WriteFile(dst, b, 0o644)
		}
	}
	key, val := u16(runKey), u16("Wyspa")
	if r, _, _ := pRegGet.Call(hkcu, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(val)), 2, 0, 0, 0); r == 0 {
		setAutostart(true)
		pRegDel.Call(hkcu, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(val)))
	}
}

// readBattery: stan baterii z Windows; komputer stacjonarny (bez baterii) daje ok = false.
func readBattery() battery {
	var s struct { // SYSTEM_POWER_STATUS
		ac, flag, pct, saver byte
		life, full           uint32
	}
	if r, _, _ := pGetPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return battery{}
	}
	if s.flag == 128 || s.flag == 255 || s.pct > 100 { // 128: brak baterii, 255: nieznany stan
		return battery{}
	}
	return battery{ok: true, pct: float32(s.pct) / 100, charging: s.flag&8 != 0 || s.ac == 1}
}

// kontrola rozmiaru struktury wymaganego przez Windows x64
var _ [976]byte = [unsafe.Sizeof(notifyIcon{})]byte{}

func main() {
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
		mx, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(u16("Local\\DynamicIslandDlaWindows"))))
		if mx == 0 || err != syscall.Errno(183) {
			break
		}
		pCloseHandle.Call(mx) // inaczej blokada przetrwałaby zamknięcie poprzedniej wersji
		if !updated || i >= 150 {
			return // już działa
		}
		time.Sleep(100 * time.Millisecond)
	}
	go cleanupUpdate()
	replaceOld()
	if st, err := os.Stat(filepath.Join(dataDir(), "log.txt")); err == nil && st.Size() > 256<<10 {
		os.Remove(filepath.Join(dataDir(), "log.txt"))
	}
	if f, err := os.OpenFile(filepath.Join(dataDir(), "crash.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	logf("start, %s %s", appName, appVersion)
	if pSetDpiCtx.Find() == nil {
		pSetDpiCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	}
	pCoInitializeEx.Call(0, 2)
	if uxtheme.Load() == nil { // menu zgodne z ciemnym motywem
		if p, _, _ := pGetProcAddress.Call(uxtheme.Handle(), 135); p != 0 {
			syscall.SyscallN(p, 1)
		}
	}
	loadFonts()

	cfg := defaultConfig()
	if b, err := os.ReadFile(a.cfgPath()); err == nil {
		if json.Unmarshal(b, &cfg) != nil {
			cfg = defaultConfig()
		}
	}
	if cfg.Page != pgSettings && !slices.Contains(tabPages, cfg.Page) {
		cfg.Page = pgTimer
	}
	cfg.Alarms = cfg.Alarms[:min(len(cfg.Alarms), maxAlarms)]
	for i := range cfg.Alarms {
		al := &cfg.Alarms[i]
		al.H, al.M = wrapInt(al.H, 24), wrapInt(al.M, 60)
	}
	notifsOff.Store(cfg.NoNotifs)
	a.is = newIsland(a, cfg)
	a.refreshMonitor()

	a.inst, _, _ = pGetModuleHandle.Call(0)
	a.event, _, _ = pCreateEvent.Call(0, 0, 0, 0)
	a.arrow, _, _ = pLoadCursor.Call(0, 32512)
	a.hand, _, _ = pLoadCursor.Call(0, 32649)
	cls := u16("DynamicIslandOkno")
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
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	a.hwnd, _, e = pCreateWindowEx.Call(0x80000|8|0x80|0x08000000, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appName))), 0x80000000, 0, 0, 1, 1, 0, 0, a.inst, 0)
	runtime.KeepAlive(cls)
	if a.hwnd == 0 {
		logf("window: %v", e)
		return
	}
	a.dc, _, _ = pCreateCompatibleDC.Call(0)
	t, _, _ := pRegisterWinMsg.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	a.tbMsg = uint32(t)
	a.tray(0)
	a.is.tick(time.Now(), .001)
	a.is.noteVersion()
	if !cfg.Welcomed {
		a.is.cfg.Welcomed = true
		a.dirty = true
		a.is.addNotif(&notif{ID: -1, Own: true, Glyph: "check", AppName: appName, Title: appName + tr(" is running"),
			Body: tr("Click the island to expand it. Right-click to open the menu."), At: a.is.now}, true)
	}

	worker("music", func() { mediaWorker(a.post) })
	worker("audio", meterWorker)
	worker("bass", bassWorker)
	worker("blur", blurWorker)
	worker("volume", func() { volWorker(a.post) })
	worker("slider", sliderWorker)
	worker("notifications", func() { notifWorker(a.post) })
	worker("toasts", func() { toastWorker(a.post) })
	worker("discord call", func() { callWorker(a.post) })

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
		pt     point
		priv   uint32
	}
	last := time.Now()
	var fgAt, topAt, battAt time.Time
	for {
		for {
			r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if r == 0 {
				break
			}
			if msg.msg == 0x12 {
				return
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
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
			a.is.setBattery(readBattery())
		}
		if a.visible && now.Sub(topAt) > 1500*time.Millisecond {
			topAt = now
			pSetWindowPos.Call(a.hwnd, ^uintptr(0), 0, 0, 0, 0, 1|2|0x10|0x200)
		}
		a.is.peak = math.Float32frombits(peakBits.Load())
		a.is.bass = math.Float32frombits(bassBits.Load())
		bassWant.Store(a.is.artA.to > 0) // tło w kolorze okładki: strona muzyki albo mała wyspa z napisami
		a.is.mouse(a.cursor())
		a.is.tick(now, dt)
		if on := (a.is.key == viewKey{vPage, pgMedia}); on != mediaPage.Load() {
			mediaPage.Store(on)
			if on {
				a.is.sendVol(0, -1)
			}
		}
		a.render()
		a.refreshWins(now)
		a.refreshCursor()
		if a.dirty {
			a.saveNow()
		}
		w := a.is.wait()
		if w == 0 {
			if r, _, _ := pDwmFlush.Call(); r != 0 {
				time.Sleep(8 * time.Millisecond)
			}
			continue
		}
		pMsgWait.Call(1, uintptr(unsafe.Pointer(&a.event)), uintptr(w), 0x4FF, 4)
	}
}
