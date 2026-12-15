package windows

// Osobne okna z panelem (ustawienia, powitanie): zwykłe okno Windows z paskiem tytułu,
// a treść rysowana tym samym rendererem co wyspa i kopiowana na ekran w WM_PAINT.

import (
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	pBeginPaint      = winapi.User32.NewProc("BeginPaint")
	pEndPaint        = winapi.User32.NewProc("EndPaint")
	pGetClientRect   = winapi.User32.NewProc("GetClientRect")
	pInvalidateRect  = winapi.User32.NewProc("InvalidateRect")
	pDestroyWindow   = winapi.User32.NewProc("DestroyWindow")
	pTrackMouseEvent = winapi.User32.NewProc("TrackMouseEvent")
	pGetDpiForWindow = winapi.User32.NewProc("GetDpiForWindow")
	pAdjustRectDpi   = winapi.User32.NewProc("AdjustWindowRectExForDpi")
	pSetDIBits       = winapi.Gdi32.NewProc("SetDIBitsToDevice")
	pDwmSetAttr      = winapi.Dwmapi.NewProc("DwmSetWindowAttribute")
)

const panelClass = "DynamicIslandPanel"

// pwin: jedno okno z panelem.
type pwin struct {
	name    string
	hwnd    uintptr
	p       widget.Panel
	cv      gfx.Canvas
	scale   float32
	style   uintptr
	high    uint16
	wheel   int
	track   bool
	drawn   time.Time
	caption uint32           // kolor paska tytułu ustawiony ostatnio (+1, 0 = jeszcze nie)
	frame   widget.Frameless // okno z własnym paskiem tytułu (ustawienia); nil: zwykły pasek Windows
	sizeSt  uintptr          // styl do liczenia rozmiaru okna z treści
}

// Window otwiera okno ustawień albo powitania; gdy już jest otwarte, wyciąga je na wierzch.
func (a *app) Window(name string) {
	for _, w := range a.wins {
		if w.name == name {
			winapi.PShowWindow.Call(w.hwnd, 9) // SW_RESTORE
			winapi.PSetForeground.Call(w.hwnd)
			return
		}
	}
	var p widget.Panel
	switch name {
	case "settings":
		p = widget.NewSetWin(a.is)
	case "welcome":
		p = widget.NewWelcome(a.is)
	default:
		return
	}
	a.openWin(name, p)
}

func (a *app) Quit() { winapi.PPostQuit.Call(0) }

func (a *app) openWin(name string, p widget.Panel) {
	if a.panelProc == 0 {
		a.panelProc = syscall.NewCallback(a.winProc)
		cls := winapi.U16(panelClass)
		big, _, _ := winapi.PLoadImage.Call(a.inst, 1, 1, 32, 32, 0x8000)
		small, _, _ := winapi.PLoadImage.Call(a.inst, 1, 1, 16, 16, 0x8000)
		wc := struct {
			cb, style   uint32
			proc        uintptr
			cx, wx      int32
			inst, icon  uintptr
			cursor, bg  uintptr
			menu, class uintptr
			small       uintptr
		}{style: 3, proc: a.panelProc, inst: a.inst, icon: big, cursor: a.arrow, class: uintptr(unsafe.Pointer(cls)), small: small}
		wc.cb = uint32(unsafe.Sizeof(wc))
		winapi.PRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		runtime.KeepAlive(cls)
	}
	w, h, minW, _ := p.Size()
	style := uintptr(0x00CF0000) // WS_OVERLAPPEDWINDOW
	if minW == 0 {
		style = 0x00C00000 | 0x00080000 | 0x00020000 // pasek tytułu, menu okna, minimalizacja: stały rozmiar
	}
	frame, _ := p.(widget.Frameless)
	sizeSt := style
	if frame != nil {
		sizeSt = 0x00040000 // własny pasek tytułu: treść zaczyna się przy górnej krawędzi, zostają tylko ramki
	}
	sc := max(a.scale, 1)
	ww, wh := a.outer(sizeSt, uint32(sc*96), w*sc, h*sc)
	// na środku obszaru roboczego ekranu z wyspą, ale nie większe od niego
	ww, wh = min(ww, a.wrc.R-a.wrc.L), min(wh, a.wrc.B-a.wrc.T)
	x, y := a.wrc.L+(a.wrc.R-a.wrc.L-ww)/2, a.wrc.T+(a.wrc.B-a.wrc.T-wh)/2
	title := winapi.U16(version.Name)
	hwnd, _, e := winapi.PCreateWindowEx.Call(0, uintptr(unsafe.Pointer(winapi.U16(panelClass))), uintptr(unsafe.Pointer(title)), style,
		uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, a.inst, 0)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		winapi.Logf("window %s: %v", name, e)
		return
	}
	pw := &pwin{name: name, hwnd: hwnd, p: p, scale: sc, style: style, frame: frame, sizeSt: sizeSt}
	if d, _, _ := pGetDpiForWindow.Call(hwnd); d >= 48 && d <= 960 {
		pw.scale = float32(d) / 96
	}
	a.wins = append(a.wins, pw)
	a.is.Cfg.Look.Apply()
	pw.titleBar()
	if frame != nil {
		round := int32(2) // DWMWCP_ROUND: zaokrąglone rogi jak w Windows 11
		pDwmSetAttr.Call(hwnd, 33, uintptr(unsafe.Pointer(&round)), 4)
		// przelicz ramkę od nowa (WM_NCCALCSIZE), teraz już z wiedzą, że pasek tytułu rysujemy sami
		winapi.PSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, 0x1|0x2|0x4|0x20)
	}
	winapi.PShowWindow.Call(hwnd, 5) // SW_SHOW
	winapi.PSetForeground.Call(hwnd)
	winapi.Logf("window: %s", name)
}

// outer: rozmiar okna razem z ramką i paskiem tytułu dla obszaru treści w*h pikseli.
func (a *app) outer(style uintptr, dpi uint32, w, h float32) (int32, int32) {
	rc := winapi.Rect{L: 0, T: 0, R: int32(w + .5), B: int32(h + .5)}
	if pAdjustRectDpi.Find() == nil {
		pAdjustRectDpi.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0, uintptr(dpi))
	}
	return rc.R - rc.L, rc.B - rc.T
}

// titleBar: ciemny albo jasny pasek tytułu w kolorze tła okna (Windows 11; starsze systemy pomijają).
func (w *pwin) titleBar() {
	bg := widget.SwBg()
	col := uint32(bg.R) | uint32(bg.G)<<8 | uint32(bg.B)<<16
	if w.caption == col+1 {
		return
	}
	w.caption = col + 1
	dark := int32(1)
	if widget.SwLight() {
		dark = 0
	}
	txt := uint32(widget.White.R) | uint32(widget.White.G)<<8 | uint32(widget.White.B)<<16
	pDwmSetAttr.Call(w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	pDwmSetAttr.Call(w.hwnd, 35, uintptr(unsafe.Pointer(&col)), 4)  // DWMWA_CAPTION_COLOR
	pDwmSetAttr.Call(w.hwnd, 36, uintptr(unsafe.Pointer(&txt)), 4)  // DWMWA_TEXT_COLOR
	if w.frame != nil {                                             // cienka ramka okna w kolorze tła, lekko jaśniejsza
		b := widget.Blend(bg, widget.White, .12)
		bc := uint32(b.R) | uint32(b.G)<<8 | uint32(b.B)<<16
		pDwmSetAttr.Call(w.hwnd, 34, uintptr(unsafe.Pointer(&bc)), 4) // DWMWA_BORDER_COLOR
	}
}

// frameY: grubość górnej ramki okna (zmaksymalizowane okno wystaje o nią poza ekran).
func (w *pwin) frameY() int32 {
	dpi := uintptr(w.scale*96 + .5)
	f, _, _ := winapi.PSysMetricsDpi.Call(33, dpi) // SM_CYSIZEFRAME
	p, _, _ := winapi.PSysMetricsDpi.Call(92, dpi) // SM_CXPADDEDBORDER
	return int32(f + p)
}

// osPtr: wskaźnik na pamięć systemu przekazany w lParam (MINMAXINFO, RECT).
func osPtr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func (a *app) winOf(h uintptr) *pwin {
	for _, w := range a.wins {
		if w.hwnd == h {
			return w
		}
	}
	return nil
}

// refreshWins rysuje okna od nowa co pół sekundy: ustawienia zmienione na wyspie, postęp aktualizacji.
func (a *app) refreshWins(now time.Time) {
	for _, w := range a.wins {
		if now.Sub(w.drawn) > 500*time.Millisecond {
			if ic, _, _ := winapi.PIsIconic.Call(w.hwnd); ic == 0 {
				pInvalidateRect.Call(w.hwnd, 0, 0)
			}
		}
	}
}

// changed: po każdym zdarzeniu okno rysuje się od nowa albo zamyka, gdy panel skończył.
func (w *pwin) changed() {
	if w.p.Done() {
		pDestroyWindow.Call(w.hwnd)
		return
	}
	pInvalidateRect.Call(w.hwnd, 0, 0)
}

func (w *pwin) paint() {
	var ps [72]byte
	hdc, _, _ := pBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps[0])))
	defer pEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps[0])))
	var rc winapi.Rect
	pGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.R-rc.L), int(rc.B-rc.T)
	if cw <= 0 || ch <= 0 || hdc == 0 {
		return
	}
	c := &w.cv
	n := cw * ch
	if cap(c.Mask) < n {
		c.Pix, c.Mask = make([]byte, n*4), make([]uint8, n)
		for i := range c.Mask {
			c.Mask[i] = 255 // okno bez przycinania do kształtu
		}
	}
	c.Pix, c.Mask = c.Pix[:n*4], c.Mask[:n]
	c.W, c.H, c.S, c.Alpha, c.Ox, c.Oy, c.ClipEnd, c.Back = cw, ch, w.scale, 1, 0, 0, 0, nil
	w.p.Draw(c)
	w.titleBar()
	bi := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, img     uint32
		xp, yp        int32
		used, imp, cl uint32
	}{size: 40, w: int32(cw), h: -int32(ch), planes: 1, bits: 32}
	pSetDIBits.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), 0, 0, 0, uintptr(ch), uintptr(unsafe.Pointer(&c.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	w.drawn = time.Now()
}

func (a *app) winProc(h, msg, wp, lp uintptr) uintptr {
	w := a.winOf(h)
	if w == nil {
		r, _, _ := winapi.PDefWindowProc.Call(h, msg, wp, lp)
		return r
	}
	at := func() (float32, float32) { return float32(int16(lp)) / w.scale, float32(int16(lp>>16)) / w.scale }
	switch uint32(msg) {
	case 0x0F: // WM_PAINT
		w.paint()
		return 0
	case 0x14: // WM_ERASEBKGND: całe okno i tak jest zamalowywane
		return 1
	case 0x05: // WM_SIZE
		pInvalidateRect.Call(h, 0, 0)
		return 0
	case 0x83: // WM_NCCALCSIZE: okno z własnym paskiem tytułu zajmuje treścią także miejsce paska Windows
		if w.frame != nil && wp != 0 {
			r := (*winapi.Rect)(osPtr(lp))
			top := r.T
			winapi.PDefWindowProc.Call(h, msg, wp, lp) // boki i dół: zwykłe (niewidoczne) ramki do zmiany rozmiaru
			r.T = top
			if z, _, _ := winapi.PIsZoomed.Call(h); z != 0 {
				r.T += w.frameY()
			}
			return 0
		}
	case 0x84: // WM_NCHITTEST: górna krawędź zmienia rozmiar, pasek tytułu przesuwa okno
		if w.frame != nil {
			r, _, _ := winapi.PDefWindowProc.Call(h, msg, wp, lp)
			if r != 1 { // nie HTCLIENT: ramki boczne i dolna
				return r
			}
			pt := winapi.Point{X: int32(int16(lp)), Y: int32(int16(lp >> 16))}
			winapi.PScreenToClient.Call(h, uintptr(unsafe.Pointer(&pt)))
			z, _, _ := winapi.PIsZoomed.Call(h)
			if pt.Y < int32(5*w.scale) && z == 0 {
				return 12 // HTTOP
			}
			if w.frame.Caption(float32(pt.X)/w.scale, float32(pt.Y)/w.scale) {
				return 2 // HTCAPTION
			}
			return 1
		}
	case 0x24: // WM_GETMINMAXINFO: najmniejszy rozmiar okna
		if _, _, mw, mh := w.p.Size(); mw > 0 {
			x, y := a.outer(w.sizeSt, uint32(w.scale*96), mw*w.scale, mh*w.scale)
			mm := (*[10]int32)(osPtr(lp))
			mm[6], mm[7] = x, y
		}
		return 0
	case 0x2E0: // WM_DPICHANGED: okno przeniesione na ekran o innej skali
		w.scale = float32(wp&0xFFFF) / 96
		r := (*winapi.Rect)(osPtr(lp))
		winapi.PSetWindowPos.Call(h, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 4|0x10)
		pInvalidateRect.Call(h, 0, 0)
		return 0
	case 0x200: // WM_MOUSEMOVE
		if !w.track {
			tme := struct {
				cb, flags uint32
				hwnd      uintptr
				hover     uint32
			}{cb: 24, flags: 2, hwnd: h} // TME_LEAVE
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			w.track = true
		}
		x, y := at()
		w.p.Mouse(x, y, true)
		w.changed()
		return 0
	case 0x2A3: // WM_MOUSELEAVE
		w.track = false
		w.p.Mouse(-1, -1, false)
		w.changed()
		return 0
	case 0x201, 0x203: // WM_LBUTTONDOWN, podwójne kliknięcie
		x, y := at()
		w.p.Mouse(x, y, true)
		winapi.PSetCapture.Call(h)
		w.p.Down()
		w.changed()
		return 0
	case 0x202: // WM_LBUTTONUP
		winapi.PReleaseCapture.Call()
		w.p.Up()
		w.changed()
		return 0
	case 0x20A: // WM_MOUSEWHEEL
		w.wheel += int(int16(wp >> 16))
		if d := w.wheel / 120; d != 0 {
			w.wheel -= d * 120
			w.p.Wheel(d)
			w.changed()
		}
		return 0
	case 0x20: // WM_SETCURSOR
		if lp&0xFFFF == 1 { // HTCLIENT
			c := a.arrow
			if w.p.Clickable() {
				c = a.hand
			}
			winapi.PSetCursor.Call(c)
			return 1
		}
	case 0x207, 0x20B: // WM_MBUTTONDOWN, WM_XBUTTONDOWN: przycisk myszy jako skrót (tylko w trakcie nagrywania)
		if r, ok := w.p.(widget.KeyRecorder); ok && r.Recording() {
			vk := widget.VkMiddle
			if uint32(msg) == 0x20B {
				vk = widget.VkX1
				if wp>>16&0xFFFF == 2 {
					vk = widget.VkX2
				}
			}
			r.RecordKey(vk, focusMods())
			w.changed()
			return 1
		}
	case 0x100, 0x104: // WM_KEYDOWN, WM_SYSKEYDOWN (z Alt)
		if r, ok := w.p.(widget.KeyRecorder); ok && r.Recording() { // nagrywanie skrótu: każdy klawisz z modyfikatorami
			r.RecordKey(int(wp), focusMods())
			w.changed()
			return 0
		}
		if uint32(msg) == 0x104 {
			break // Alt+F4 i menu okna działają jak zwykle
		}
		c, _, _ := winapi.PGetKeyState.Call(0x11)
		l, _, _ := winapi.PGetKeyState.Call(0x12)
		if w.p.Key(int(wp), c&0x8000 != 0 && l&0x8000 == 0) {
			pDestroyWindow.Call(h)
			return 0
		}
		w.changed()
		return 0
	case 0x102: // WM_CHAR
		u := uint16(wp)
		switch {
		case u < 32 || u == 0x7F:
			return 0
		case u >= 0xD800 && u < 0xDC00:
			w.high = u
			return 0
		case u >= 0xDC00 && u < 0xE000:
			w.p.Typed(string(utf16.DecodeRune(rune(w.high), rune(u))))
		default:
			w.p.Typed(string(rune(u)))
		}
		w.changed()
		return 0
	case 0x10: // WM_CLOSE
		pDestroyWindow.Call(h)
		return 0
	case 0x02: // WM_DESTROY: tylko to okno, program działa dalej
		if c, ok := w.p.(widget.Closer); ok {
			c.Closed()
		}
		for i, x := range a.wins {
			if x == w {
				a.wins = append(a.wins[:i:i], a.wins[i+1:]...)
				break
			}
		}
		a.dirty = true
		return 0
	}
	r, _, _ := winapi.PDefWindowProc.Call(h, msg, wp, lp)
	return r
}
