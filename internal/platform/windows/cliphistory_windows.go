package windows

// Historia schowka po stronie Windows: numer zmiany, odczyt tekstu z pominięciem haseł i zapis tekstu.
// Zmiany, które program sam robi w schowku (odpisywanie w komunikatorach), nie trafiają do historii.

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"wyspa/internal/winapi"
)

var ownClip atomic.Int64 // kiedy program sam ostatnio ruszał schowek (ms)

func touchClip() { ownClip.Store(time.Now().UnixMilli()) }

// ownClipFor: tyle ms po własnej zmianie schowka nie czytamy go do historii.
const ownClipFor = 2500

// privateClip: formaty, którymi menedżery haseł i inne programy oznaczają tajną zawartość.
var privateClip = sync.OnceValue(func() []uintptr {
	var ids []uintptr
	for _, n := range []string{"ExcludeClipboardContentFromMonitorProcessing", "Clipboard Viewer Ignore", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"} {
		p, _ := syscall.UTF16PtrFromString(n)
		if id, _, _ := winapi.PClipRegister.Call(uintptr(unsafe.Pointer(p))); id != 0 {
			ids = append(ids, id)
		}
	}
	return ids
})

// openClipQuick próbuje otworzyć schowek krótko, żeby nie blokować okna, gdy trzyma go inny program.
func openClipQuick() bool {
	for i := 0; i < 4; i++ {
		if r, _, _ := winapi.POpenClipboard.Call(A.hwnd); r != 0 {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

// isPrivateClip: czy zawartość schowka jest oznaczona jako tajna. Trzy ostatnie formaty niosą liczbę:
// 0 znaczy „nie zapisuj”, 1 „można”, a obecność pierwszych dwóch wystarcza.
func isPrivateClip() bool {
	for i, id := range privateClip() {
		if r, _, _ := winapi.PClipAvailable.Call(id); r == 0 {
			continue
		}
		if i < 2 {
			return true
		}
		h, _, _ := winapi.PGetClipData.Call(id)
		if b := globalBytes(h); len(b) >= 4 && b[0]|b[1]|b[2]|b[3] == 0 {
			return true
		}
	}
	return false
}

func (a *app) ClipSeq() uint32 {
	r, _, _ := winapi.PClipSeq.Call()
	return uint32(r)
}

// ClipText zwraca tekst ze schowka; false, gdy go nie ma, jest oznaczony jako tajny albo zmianę zrobił sam program.
func (a *app) ClipText() (string, bool) {
	if time.Since(time.UnixMilli(ownClip.Load())) < ownClipFor*time.Millisecond {
		return "", false
	}
	if !openClipQuick() {
		return "", false
	}
	defer winapi.PCloseClipboard.Call()
	if isPrivateClip() {
		return "", false
	}
	h, _, _ := winapi.PGetClipData.Call(13)
	b := globalBytes(h)
	if len(b) < 2 {
		return "", false
	}
	s := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
	return s, s != "" && s != clipMark
}

func (a *app) SetClip(text string) { clipSet(text) }
