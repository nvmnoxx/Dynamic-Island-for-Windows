package windows

// Nasłuch dźwięku z głośników (WASAPI loopback) do pulsowania gradientu w rytm basu.
// Działa tylko wtedy, gdy widać stronę muzyki z napisami i gra muzyka; próbki zostają w pamięci
// tylko na czas liczenia poziomu basu, nic nie jest zapisywane ani wysyłane.

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"time"
	"unsafe"

	"wyspa/internal/audio"
	"wyspa/internal/winapi"
)

var (
	bassBits atomic.Uint32 // poziom basu 0..1 (float32) dla wyspy
	bassWant atomic.Bool   // strona muzyki z napisami jest otwarta
)

// waveFormat: WAVEFORMATEXTENSIBLE (WAVEFORMATEX z rozszerzeniem, gdy tag = 0xFFFE).
type waveFormat struct {
	tag, channels   uint16
	rate, avgBytes  uint32
	align, bits     uint16
	size, validBits uint16
	channelMask     uint32
	sub             winapi.GUID
}

var subFloat = winapi.GUID{A: 0x00000003, B: 0x0000, C: 0x0010, D: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}

func bassWorker() {
	clsid := winapi.GUID{A: 0xBCDE0395, B: 0xE52F, C: 0x467C, D: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	var en uintptr
	if r, _, _ := winapi.PCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&winapi.IID_IMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en))); !winapi.HR(r).Ok() {
		winapi.Logf("bass: %v", winapi.HR(r))
		return
	}
	var m *audio.BassMeter
	for {
		if !bassWant.Load() || !mediaPlaying.Load() {
			bassBits.Store(0)
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if err := bassListen(en, &m); err != nil {
			winapi.Logf("bass: %v", err)
			bassBits.Store(0)
			time.Sleep(3 * time.Second)
		}
	}
}

// bassListen słucha domyślnego wyjścia przez kilka sekund; potem wraca, żeby nadążyć za zmianą głośników.
func bassListen(en uintptr, m **audio.BassMeter) error {
	var dev, ac, cc uintptr
	if h := winapi.Com(en, winapi.IMMDeviceEnumerator_GetDefaultAudioEndpoint, 0, 1, uintptr(unsafe.Pointer(&dev))); !h.Ok() || dev == 0 {
		return fmt.Errorf("endpoint %v", h)
	}
	defer winapi.Release(dev)
	if h := winapi.Com(dev, winapi.IMMDevice_Activate, uintptr(unsafe.Pointer(&winapi.IID_IAudioClient)), 1, 0, uintptr(unsafe.Pointer(&ac))); !h.Ok() || ac == 0 {
		return fmt.Errorf("activate %v", h)
	}
	defer winapi.Release(ac)
	var wf *waveFormat
	if h := winapi.Com(ac, winapi.IAudioClient_GetMixFormat, uintptr(unsafe.Pointer(&wf))); !h.Ok() || wf == nil {
		return fmt.Errorf("format %v", h)
	}
	defer winapi.PCoTaskMemFree.Call(uintptr(unsafe.Pointer(wf)))
	isFloat := wf.tag == 3 || wf.tag == 0xFFFE && wf.size >= 22 && wf.sub == subFloat
	ch, bits := int(wf.channels), int(wf.bits)
	if ch < 1 || wf.rate < 8000 || !(isFloat && bits == 32 || !isFloat && (bits == 16 || bits == 32)) {
		return fmt.Errorf("unsupported format %d/%d bit", wf.tag, bits)
	}
	// AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_LOOPBACK, bufor 200 ms (w 100 ns)
	if h := winapi.Com(ac, winapi.IAudioClient_Initialize, 0, 0x00020000, 2000000, 0, uintptr(unsafe.Pointer(wf)), 0); !h.Ok() {
		return fmt.Errorf("initialize %v", h)
	}
	if h := winapi.Com(ac, winapi.IAudioClient_GetService, uintptr(unsafe.Pointer(&winapi.IID_IAudioCaptureClient)), uintptr(unsafe.Pointer(&cc))); !h.Ok() || cc == 0 {
		return fmt.Errorf("capture %v", h)
	}
	defer winapi.Release(cc)
	if h := winapi.Com(ac, winapi.IAudioClient_Start); !h.Ok() {
		return fmt.Errorf("start %v", h)
	}
	defer winapi.Com(ac, winapi.IAudioClient_Stop)
	if *m == nil || (*m).Rate != float64(wf.rate) {
		*m = audio.NewBassMeter(float64(wf.rate))
	}
	mono := make([]float32, 0, 4096)
	start := time.Now()
	for bassWant.Load() && mediaPlaying.Load() && time.Since(start) < 8*time.Second {
		time.Sleep(10 * time.Millisecond)
		for {
			var n uint32
			if h := winapi.Com(cc, winapi.IAudioCaptureClient_GetNextPacketSize, uintptr(unsafe.Pointer(&n))); !h.Ok() {
				return errors.New("device changed") // np. odłączone słuchawki: otwieramy od nowa
			}
			if n == 0 {
				break
			}
			var data unsafe.Pointer
			var frames, flags uint32
			if h := winapi.Com(cc, winapi.IAudioCaptureClient_GetBuffer, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), 0, 0); !h.Ok() {
				return fmt.Errorf("buffer %v", h)
			}
			mono = mono[:0]
			for i := 0; i < int(frames); i++ {
				var s float32
				if flags&2 == 0 && data != nil { // AUDCLNT_BUFFERFLAGS_SILENT: same zera
					for c := 0; c < ch; c++ {
						k := i*ch + c
						switch {
						case isFloat:
							s += *(*float32)(unsafe.Add(data, k*4))
						case bits == 16:
							s += float32(*(*int16)(unsafe.Add(data, k*2))) / 32768
						default:
							s += float32(*(*int32)(unsafe.Add(data, k*4))) / 2147483648
						}
					}
				}
				mono = append(mono, s/float32(ch))
			}
			winapi.Com(cc, winapi.IAudioCaptureClient_ReleaseBuffer, uintptr(frames))
			(*m).Feed(mono)
		}
		bassBits.Store(math.Float32bits((*m).Level()))
	}
	return nil
}
