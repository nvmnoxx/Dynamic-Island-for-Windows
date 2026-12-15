package windows

// Podglądy plików z półki: Windows robi je sam (IShellItemImageFactory), tak jak w Eksploratorze:
// zdjęcie, pierwsza strona PDF, klatka filmu, zawartość folderu albo ikona typu. Wszystko na jednym wątku
// z COM, po kolei; podgląd trafia do wyspy i zostaje tylko w pamięci.

import (
	"image"
	"runtime"
	"syscall"
	"unsafe"

	"wyspa/internal/gfx"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var iidImageFactory = winapi.GUID{A: 0xbcc18b79, B: 0xba16, C: 0x442f, D: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}

const thumbPx = 160 // rozmiar podglądu w pikselach (dłuższy bok)

var thumbQ = make(chan string, 256)

// ShelfThumb: prośba o podgląd pliku; robi go jeden wątek w tle.
func (a *app) ShelfThumb(path string) {
	a.thumbOnce.Do(func() { go a.thumbWorker() })
	select {
	case thumbQ <- path:
	default: // kolejka pełna: plik zostanie z ikoną
		a.post(func(is *widget.Island) { is.ThumbDone(path, nil) })
	}
}

func (a *app) thumbWorker() {
	runtime.LockOSThread() // COM na tym wątku do końca programu
	winapi.PCoInitializeEx.Call(0, 2)
	for path := range thumbQ {
		pic := shellThumb(path)
		a.post(func(is *widget.Island) { is.ThumbDone(path, pic) })
	}
}

// shellThumb: podgląd pliku od Windows jako obraz (nil: nie udało się).
func shellThumb(path string) *gfx.Picture {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var f uintptr
	if r, _, _ := winapi.PSHCreateItem.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&iidImageFactory)), uintptr(unsafe.Pointer(&f))); r != 0 || f == 0 {
		return nil
	}
	defer winapi.Release(f)
	var hbm uintptr
	size := uintptr(uint32(thumbPx)) | uintptr(uint32(thumbPx))<<32                        // SIZE przekazywany w jednym rejestrze
	if h := winapi.Com(f, 3, size, 0, uintptr(unsafe.Pointer(&hbm))); h != 0 || hbm == 0 { // GetImage, SIIGBF_RESIZETOFIT
		return nil
	}
	defer winapi.PDeleteObject.Call(hbm)
	var bm struct {
		typ, w, h, stride int32
		planes, bpp       uint16
		bits              uintptr
	}
	if r, _, _ := winapi.PGetObject.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 || bm.w <= 0 || bm.h <= 0 || bm.w > 2048 || bm.h > 2048 {
		return nil
	}
	w, h := int(bm.w), int(bm.h)
	bi := struct {
		size         uint32
		w, h         int32
		planes, bits uint16
		comp, img    uint32
		xp, yp       int32
		used, imp    uint32
		_            [4]uint32 // miejsce na kolory (nieużywane przy 32 bitach)
	}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	buf := make([]byte, w*h*4)
	dc, _, _ := winapi.PGetDC.Call(0)
	r, _, _ := winapi.PGetDIBits.Call(dc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	winapi.PReleaseDC.Call(0, dc)
	if r == 0 {
		return nil
	}
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0 {
			alpha = true
			break
		}
	}
	for i := 0; i < len(buf); i += 4 {
		b, g, rr, a := buf[i], buf[i+1], buf[i+2], buf[i+3]
		if !alpha { // zdjęcia przychodzą bez kanału przezroczystości
			a = 255
		} else if a > 0 && a < 255 { // ikony: kolory pomnożone przez przezroczystość
			b, g, rr = uint8(min(255, int(b)*255/int(a))), uint8(min(255, int(g)*255/int(a))), uint8(min(255, int(rr)*255/int(a)))
		}
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = rr, g, b, a
	}
	return gfx.NewPicture(m, thumbPx)
}
