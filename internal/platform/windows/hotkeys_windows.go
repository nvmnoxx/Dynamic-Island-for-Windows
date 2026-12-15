package windows

// Globalne skróty klawiszy (RegisterHotKey) i stan klawiszy modyfikujących przy zdarzeniach myszy.
// System zgłasza tylko ustawione kombinacje (WM_HOTKEY); program nie podsłuchuje klawiatury.

import (
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	pRegisterHotKey   = winapi.User32.NewProc("RegisterHotKey")
	pUnregisterHotKey = winapi.User32.NewProc("UnregisterHotKey")
)

const (
	wmHotkey = 0x312
	hotBase  = 0xB000 // numery skrótów tego programu
)

// mods: wciśnięte teraz Ctrl, Alt, Shift i Win (jak w RegisterHotKey). Okno wyspy nie ma fokusu
// klawiatury, więc liczy się stan fizyczny klawiszy, nie kolejka wiadomości.
func mods() int {
	down := func(vk uintptr) bool { r, _, _ := winapi.PGetAsyncKey.Call(vk); return r&0x8000 != 0 }
	m := 0
	if down(0x11) {
		m |= widget.ModCtrl
	}
	if down(0x12) {
		m |= widget.ModAlt
	}
	if down(0x10) {
		m |= widget.ModShift
	}
	if down(0x5B) || down(0x5C) {
		m |= widget.ModWin
	}
	return m
}

// focusMods: modyfikatory w oknie z fokusem (okno ustawień), według kolejki wiadomości.
func focusMods() int {
	down := func(vk uintptr) bool { r, _, _ := winapi.PGetKeyState.Call(vk); return r&0x8000 != 0 }
	m := 0
	if down(0x11) {
		m |= widget.ModCtrl
	}
	if down(0x12) {
		m |= widget.ModAlt
	}
	if down(0x10) {
		m |= widget.ModShift
	}
	if down(0x5B) || down(0x5C) {
		m |= widget.ModWin
	}
	return m
}

// syncHotkeys rejestruje skróty od nowa, gdy zmieniły się w ustawieniach. Podczas nagrywania
// nowego skrótu w oknie ustawień wszystkie są wyłączone, żeby system nie przejął naciśniętej kombinacji.
func (a *app) syncHotkeys() {
	var want [widget.HkN]widget.Hotkey
	if !a.is.KeyRec {
		want = a.is.Cfg.Keys.Hot
	}
	if a.hotSet && want == a.hot {
		return
	}
	for i := range a.hot {
		pUnregisterHotKey.Call(a.hwnd, uintptr(hotBase+i))
	}
	a.hot, a.hotSet = want, true
	a.setMouseHotkeys(want) // przyciski myszy idą przez raw input, nie przez RegisterHotKey
	for i, h := range want {
		busy := false
		if h.VK != 0 && !widget.MouseKey(h.VK) {
			if r, _, _ := pRegisterHotKey.Call(a.hwnd, uintptr(hotBase+i), uintptr(h.Mods|0x4000), uintptr(h.VK)); r == 0 { // MOD_NOREPEAT
				busy = true
				winapi.Logf("hotkey %d: taken by another program", i)
			}
		}
		if !a.is.KeyRec {
			a.is.HotBusy[i] = busy
		}
	}
}
