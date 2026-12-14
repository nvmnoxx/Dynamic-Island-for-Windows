package windows

// Podgląd ekranu pod wyspą dla rozmytego tła. Okno wyspy jest na ten czas wyłączone
// z przechwytywania ekranu, inaczej rozmywałaby samą siebie.

import (
	"runtime"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"wyspa/internal/gfx"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var (
	pSetAffinity = winapi.User32.NewProc("SetWindowDisplayAffinity")
	pBitBlt      = winapi.Gdi32.NewProc("BitBlt")
	pGdiFlush    = winapi.Gdi32.NewProc("GdiFlush")
)

type blurReq struct {
	x, y, w, h int
	sigma      float32
	fast       bool // wyspa się rusza
}

var (
	blurWant atomic.Pointer[blurReq]
	blurKick = make(chan struct{}, 1)
)

func wantBlur(r *blurReq) {
	old := blurWant.Load()
	if old == r || (old != nil && r != nil && *old == *r) {
		return
	}
	blurWant.Store(r)
	if r != nil && (old == nil || r.fast && !old.fast || r.sigma != old.sigma) {
		select {
		case blurKick <- struct{}{}:
		default:
		}
	}
}

// prepareBlur zleca podgląd tła dla klatki; x, y to pozycja środka wyspy na ekranie.
func (a *app) prepareBlur(x, y int, z float32) {
	is := a.is
	on := is.BlurOn()
	if on != a.hidden && a.visible {
		v := uintptr(0)
		if on {
			v = 0x11 // WDA_EXCLUDEFROMCAPTURE
		}
		r, _, e := pSetAffinity.Call(a.hwnd, v)
		winapi.Logf("blur: capture exclusion %v: ok=%v %v", on, r != 0, e)
		if on && r == 0 {
			is.NoBlur, on = true, false
		} else {
			a.hidden = on
			winapi.PDwmFlush.Call()
			winapi.PDwmFlush.Call()
		}
	}
	if !on || !a.hidden {
		wantBlur(nil)
		a.back = nil
		return
	}
	bx, by, bw, bh := is.BlurArea(z)
	l, t := max(x+bx, int(a.mrc.L)), max(y+by, int(a.mrc.T))
	r, b := min(x+bx+bw, int(a.mrc.R)), min(y+by+bh, int(a.mrc.B))
	// siatka kratek stoi w miejscu na ekranie, żeby tło nie migotało przy zmianie wielkości
	l, t = max(l&^7, int(a.mrc.L)), max(t&^7, int(a.mrc.T))
	r, b = min((r+7)&^7, int(a.mrc.R)), min((b+7)&^7, int(a.mrc.B))
	if r <= l || b <= t {
		wantBlur(nil)
		return
	}
	wantBlur(&blurReq{l, t, r - l, b - t, is.BlurSigma(z), !is.W.Still() || !is.H.Still() || !is.Y.Still()})
}

func blurWorker() {
	runtime.LockOSThread()
	dc, _, _ := winapi.PCreateCompatibleDC.Call(0)
	var bmp uintptr
	var bits []byte
	var dw, dh int
	var last blurReq
	var lastP []float32
	var moved time.Time
	for {
		rq := blurWant.Load()
		if rq == nil {
			lastP = nil
			<-blurKick
			continue
		}
		if rq.w > dw || rq.h > dh {
			nw, nh := max(dw, rq.w), max(dh, rq.h)
			bi := struct {
				size          uint32
				w, h          int32
				planes, bits  uint16
				comp, img     uint32
				xp, yp        int32
				used, imp, cl uint32
			}{size: 40, w: int32(nw), h: -int32(nh), planes: 1, bits: 32}
			var p uintptr
			b, _, _ := winapi.PCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&p)), 0, 0)
			if b == 0 || p == 0 {
				winapi.Logf("blur: cannot create buffer %dx%d", nw, nh)
				time.Sleep(2 * time.Second)
				continue
			}
			winapi.PSelectObject.Call(dc, b)
			if bmp != 0 {
				winapi.PDeleteObject.Call(bmp)
			}
			bmp, dw, dh = b, nw, nh
			bits = unsafe.Slice((*byte)(winapi.Ptr(p)), nw*nh*4)
		}
		scr, _, _ := winapi.PGetDC.Call(0)
		ok, _, _ := pBitBlt.Call(dc, 0, 0, uintptr(rq.w), uintptr(rq.h), scr, uintptr(rq.x), uintptr(rq.y), 0xCC0020)
		winapi.PReleaseDC.Call(0, scr)
		if scr == 0 || ok == 0 { // np. ekran blokady
			time.Sleep(400 * time.Millisecond)
			continue
		}
		pGdiFlush.Call()
		f := gfx.BlurCell(rq.sigma)
		p, cw, ch := gfx.Shrink(bits, dw*4, rq.w, rq.h, f)
		now, same := time.Now(), *rq
		same.fast = last.fast
		if same != last || !slices.Equal(p, lastP) {
			if !slices.Equal(p, lastP) {
				moved = now
			}
			last, lastP = *rq, p
			b := &gfx.Backdrop{X0: rq.x, Y0: rq.y, F: f, W: cw, H: ch, P: gfx.BlurCells(slices.Clone(p), cw, ch, rq.sigma/float32(f))}
			A.post(func(*widget.Island) {
				if A.hidden {
					A.back = b
				}
			})
		}
		nap := 90 * time.Millisecond // nic się nie dzieje: rzadziej
		if rq.fast {
			nap = 10 * time.Millisecond
		} else if now.Sub(moved) < 700*time.Millisecond {
			nap = 24 * time.Millisecond
		}
		select {
		case <-blurKick:
		case <-time.After(nap):
		}
	}
}
