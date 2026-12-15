package windows

// Skróty z przyciskiem myszy (środkowy z modyfikatorem, boczne 4 i 5). RegisterHotKey nie obsługuje myszy,
// więc gdy taki skrót jest ustawiony, osobny wątek z niewidocznym oknem (tylko na wiadomości) prosi
// Windows o surowe dane myszy (raw input, RIDEV_INPUTSINK). Czytamy z nich wyłącznie flagi przycisków:
// ruch myszy ani klawiatura nie są odczytywane ani zapisywane. Bez skrótu z myszą rejestracji nie ma,
// a wątek śpi na GetMessage. Zdarzenia z tego wątku nie budzą pętli wyspy (osobna kolejka wiadomości).

import (
	"runtime"
	"sync"
	"unsafe"

	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	pRegisterRawInput = winapi.User32.NewProc("RegisterRawInputDevices")
	pGetRawInputData  = winapi.User32.NewProc("GetRawInputData")
	pGetMessage       = winapi.User32.NewProc("GetMessageW")

	mouseMu   sync.Mutex
	mouseHot  [widget.HkN]widget.Hotkey // skróty z przyciskiem myszy (reszta pusta)
	mouseWnd  uintptr
	mouseOnce sync.Once
)

const (
	wmInput   = 0xFF
	wmRawSet  = 0x8000 + 0x51 // WM_APP: włącz (wParam 1) albo wyłącz raw input myszy
	ridInput  = 0x10000003
	rawHeader = 24 // sizeof(RAWINPUTHEADER) w 64 bitach
)

// setMouseHotkeys przekazuje skróty z przyciskiem myszy wątkowi raw input (przy zmianie ustawień).
func (a *app) setMouseHotkeys(h [widget.HkN]widget.Hotkey) {
	var want [widget.HkN]widget.Hotkey
	has := false
	for i, k := range h {
		if widget.MouseKey(k.VK) {
			want[i], has = k, true
		}
	}
	if has {
		mouseOnce.Do(func() { go mouseWorker(a.post) })
	}
	mouseMu.Lock()
	mouseHot = want
	w := mouseWnd
	mouseMu.Unlock()
	if w != 0 {
		on := uintptr(0)
		if has {
			on = 1
		}
		winapi.PPostMessage.Call(w, wmRawSet, on, 0)
	}
}

// mouseWorker: wątek z oknem na wiadomości, który dostaje surowe dane myszy.
func mouseWorker(post func(func(*widget.Island))) {
	runtime.LockOSThread()
	defer func() {
		if e := recover(); e != nil {
			winapi.Logf("mouse shortcuts: internal error: %v", e)
		}
	}()
	inst, _, _ := winapi.PGetModuleHandle.Call(0)
	cls := winapi.U16("DynamicIslandMysz")
	wc := struct {
		cb, style   uint32
		proc        uintptr
		cx, wx      int32
		inst, icon  uintptr
		cursor, bg  uintptr
		menu, class uintptr
		small       uintptr
	}{proc: winapi.PDefWindowProc.Addr(), inst: inst, class: uintptr(unsafe.Pointer(cls))}
	wc.cb = uint32(unsafe.Sizeof(wc))
	winapi.PRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwndMessage := ^uintptr(2) // HWND_MESSAGE (-3): okno bez wyglądu, tylko na wiadomości
	w, _, e := winapi.PCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, inst, 0)
	runtime.KeepAlive(cls)
	if w == 0 {
		winapi.Logf("mouse shortcuts: window: %v", e)
		return
	}
	mouseMu.Lock()
	mouseWnd = w
	has := false
	for _, k := range mouseHot {
		has = has || k.VK != 0
	}
	mouseMu.Unlock()
	rawMouse(w, has)
	var msg struct {
		hwnd   uintptr
		msg    uint32
		wp, lp uintptr
		time   uint32
		pt     winapi.Point
		priv   uint32
	}
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch msg.msg {
		case wmRawSet:
			rawMouse(w, msg.wp != 0)
		case wmInput:
			if i := mouseHit(msg.lp); i >= 0 {
				post(func(is *widget.Island) { is.Hotkey(i) })
			}
		}
		winapi.PDispatchMessage.Call(uintptr(unsafe.Pointer(&msg))) // DefWindowProc sprząta po WM_INPUT
	}
}

// rawMouse włącza albo wyłącza surowe dane myszy dla okna w (także gdy program jest w tle).
func rawMouse(w uintptr, on bool) {
	dev := struct {
		page, usage uint16
		flags       uint32
		target      uintptr
	}{page: 1, usage: 2, flags: 0x100, target: w} // mysz, RIDEV_INPUTSINK
	if !on {
		dev.flags, dev.target = 1, 0 // RIDEV_REMOVE
	}
	if r, _, e := pRegisterRawInput.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)); r == 0 && on {
		winapi.Logf("mouse shortcuts: RegisterRawInputDevices: %v", e)
	}
}

// mouseHit: numer skrótu, którego przycisk właśnie wciśnięto (z dokładnie tymi modyfikatorami), albo −1.
func mouseHit(h uintptr) int {
	var buf [64]byte // RAWINPUT myszy ma 48 bajtów
	n := uint32(len(buf))
	if r, _, _ := pGetRawInputData.Call(h, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), rawHeader); int32(r) <= 0 {
		return -1
	}
	if *(*uint32)(unsafe.Pointer(&buf[0])) != 0 { // RIM_TYPEMOUSE
		return -1
	}
	flags := *(*uint16)(unsafe.Pointer(&buf[rawHeader+4])) // usButtonFlags
	vk := 0
	switch {
	case flags&0x10 != 0: // RI_MOUSE_MIDDLE_BUTTON_DOWN
		vk = widget.VkMiddle
	case flags&0x40 != 0: // RI_MOUSE_BUTTON_4_DOWN
		vk = widget.VkX1
	case flags&0x100 != 0: // RI_MOUSE_BUTTON_5_DOWN
		vk = widget.VkX2
	default:
		return -1
	}
	m := mods()
	mouseMu.Lock()
	defer mouseMu.Unlock()
	for i, k := range mouseHot {
		if k.VK == vk && k.Mods == m {
			return i
		}
	}
	return -1
}
