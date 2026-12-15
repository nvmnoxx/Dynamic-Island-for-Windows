package windows

// Przeciąganie pliku z półki do innego programu (folder, FL Studio, Adobe, mail). Obiekt danych daje sama
// powłoka Windows (IShellItem → IDataObject), więc cel dostaje plik tak samo jak z Eksploratora; przeciąganie
// prowadzi SHDoDragDrop z domyślnym źródłem i obrazkiem. Plik jest kopiowany albo podawany jako skrót,
// nigdy przenoszony.

import (
	"syscall"
	"unsafe"

	"wyspa/internal/winapi"
)

var (
	iidShellItem   = winapi.GUID{A: 0x43826d1e, B: 0xe718, C: 0x42ee, D: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	bhidDataObject = winapi.GUID{A: 0xb8c0bd9f, B: 0xed24, C: 0x455c, D: [8]byte{0x83, 0xe6, 0xd5, 0x39, 0x0c, 0x4f, 0xe8, 0xc4}}
	iidDataObject  = winapi.GUID{A: 0x0000010e, D: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	dropCopy = 1
	dropLink = 4
)

// dragOut: przeciąganie pliku; wraca, gdy plik upuszczono albo przeciąganie anulowano.
func (a *app) dragOut(path string) {
	winapi.PReleaseCapture.Call()
	defer a.is.DragDone()
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	var item uintptr
	if r, _, _ := winapi.PSHCreateItem.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); r != 0 || item == 0 {
		winapi.Logf("drag out: the file is gone")
		return
	}
	defer winapi.Release(item)
	var obj uintptr
	if h := winapi.Com(item, 3, 0, uintptr(unsafe.Pointer(&bhidDataObject)), uintptr(unsafe.Pointer(&iidDataObject)), uintptr(unsafe.Pointer(&obj))); !h.Ok() || obj == 0 { // BindToHandler
		winapi.Logf("drag out: %v", h)
		return
	}
	defer winapi.Release(obj)
	var eff uint32
	r, _, _ := winapi.PSHDoDragDrop.Call(a.hwnd, obj, 0, dropCopy|dropLink, uintptr(unsafe.Pointer(&eff)))
	if int32(r) < 0 {
		winapi.Logf("drag out: 0x%08X", uint32(r))
	}
}
