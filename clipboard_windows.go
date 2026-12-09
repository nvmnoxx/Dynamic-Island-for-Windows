package main

// Schowek i symulowane klawisze, używane przy odpisywaniu w komunikatorach.

import (
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type clipItem struct {
	fmt  uintptr
	data []byte
}

func openClip() bool {
	for i := 0; i < 25; i++ {
		if r, _, _ := pOpenClipboard.Call(A.hwnd); r != 0 {
			return true
		}
		time.Sleep(12 * time.Millisecond)
	}
	return false
}

func globalBytes(h uintptr) []byte {
	if h == 0 {
		return nil
	}
	n, _, _ := pGlobalSize.Call(h)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 || n == 0 {
		return nil
	}
	b := append([]byte(nil), unsafe.Slice((*byte)(ptr(p)), int(n))...)
	pGlobalUnlock.Call(h)
	return b
}

func putClip(f uintptr, b []byte) bool {
	if len(b) == 0 {
		return false
	}
	h, _, _ := pGlobalAlloc.Call(2, uintptr(len(b)))
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return false
	}
	copy(unsafe.Slice((*byte)(ptr(p)), len(b)), b)
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipData.Call(f, h); r == 0 {
		pGlobalFree.Call(h)
		return false
	}
	return true
}

// clipSave zapamiętuje zawartość schowka (tekst, obrazy, pliki), żeby ją potem oddać.
func clipSave() []clipItem {
	if !openClip() {
		return nil
	}
	defer pCloseClipboard.Call()
	var out []clipItem
	total := 0
	for f, _, _ := pEnumClipFormats.Call(0); f != 0; f, _, _ = pEnumClipFormats.Call(f) {
		if f == 2 || f == 3 || f == 9 || f == 14 || (f >= 0x80 && f < 0x400) {
			continue // uchwyty graficzne; Windows odtworzy je z pozostałych formatów
		}
		if f >= 0xC000 {
			buf := make([]uint16, 80)
			n, _, _ := pClipFormatName.Call(f, uintptr(unsafe.Pointer(&buf[0])), 80)
			switch syscall.UTF16ToString(buf[:n]) {
			case "DataObject", "Ole Private Data", "OleClipboardPersistOnFlush":
				continue
			}
		}
		h, _, _ := pGetClipData.Call(f)
		if b := globalBytes(h); b != nil && total+len(b) < 96<<20 {
			total += len(b)
			out = append(out, clipItem{f, b})
		}
	}
	return out
}

func clipRestore(items []clipItem) {
	if !openClip() {
		return
	}
	pEmptyClipboard.Call()
	for _, it := range items {
		putClip(it.fmt, it.data)
	}
	pCloseClipboard.Call()
}

func clipSet(s string) bool {
	w := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
	if !openClip() {
		return false
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	return putClip(13, unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), len(w)*2))
}

func clipGet() string {
	if !openClip() {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipData.Call(13)
	b := globalBytes(h)
	if len(b) < 2 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
}

type keyInput struct {
	typ      uint32
	_        uint32
	vk, scan uint16
	flags    uint32
	time     uint32
	_        uint32
	extra    uintptr
	_        [8]byte
}

var _ [40]byte = [unsafe.Sizeof(keyInput{})]byte{}

// press naciska klawisz, opcjonalnie z Ctrl. Kody sprzętowe są potrzebne programom
// opartym na Chromium (Discord, Slack), które rozpoznają po nich skróty.
func press(vk uint16, ctrl bool) {
	key := func(vk uint16, fl uint32) keyInput {
		sc, _, _ := pMapKey.Call(uintptr(vk), 0)
		if vk == 0x27 {
			fl |= 1
		}
		return keyInput{typ: 1, vk: vk, scan: uint16(sc), flags: fl}
	}
	send := func(in ...keyInput) {
		pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), 40)
	}
	if ctrl {
		send(key(0x11, 0))
		time.Sleep(15 * time.Millisecond)
	}
	send(key(vk, 0))
	time.Sleep(15 * time.Millisecond)
	send(key(vk, 2))
	if ctrl {
		time.Sleep(10 * time.Millisecond)
		send(key(0x11, 2))
	}
}

// clickAt klika w punkt ekranu i odstawia kursor na miejsce.
func clickAt(x, y int32) {
	type mouseInput struct {
		typ         uint32
		_           uint32
		dx, dy      int32
		data, flags uint32
		time        uint32
		_           uint32
		extra       uintptr
	}
	var old point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&old)))
	pSetCursorPos.Call(uintptr(x), uintptr(y))
	time.Sleep(30 * time.Millisecond)
	for _, f := range []uint32{2, 4} {
		in := mouseInput{flags: f}
		pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		time.Sleep(20 * time.Millisecond)
	}
	pSetCursorPos.Call(uintptr(old.x), uintptr(old.y))
}

const clipMark = "\u2063wyspa\u2063"

// readField zaznacza i kopiuje zawartość aktywnego pola; pusty tekst = nic nie skopiowano.
func readField() string {
	if !clipSet(clipMark) {
		return ""
	}
	press('A', true)
	time.Sleep(50 * time.Millisecond)
	press('C', true)
	for i := 0; i < 16; i++ {
		time.Sleep(25 * time.Millisecond)
		if got := clipGet(); got != clipMark && got != "" {
			return got
		}
	}
	return ""
}

// keysUp czeka, aż użytkownik puści Enter i klawisze modyfikujące.
func keysUp() bool {
	for i := 0; i < 80; i++ {
		down := false
		for _, k := range []uintptr{0x0D, 0x10, 0x11, 0x12, 0x5B, 0x5C} {
			if r, _, _ := pGetAsyncKey.Call(k); r&0x8000 != 0 {
				down = true
			}
		}
		if !down {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
