package audio

// Dźwięki syntezowane w pamięci (WAV 44,1 kHz, 16 bit, mono): dzwonek alarmu i sygnał powiadomienia.

import (
	"encoding/binary"
	"math"
)

const sr = 44100

// makeDing: krótki, miękki sygnał nowego powiadomienia (dwa tony w górę).
func MakeDing() []byte {
	n := int(sr * .62)
	s := make([]float64, n)
	for _, q := range []struct{ t, f, v float64 }{{0, 783.99, .55}, {.095, 1174.66, .6}} {
		st := int(q.t * sr)
		for i := st; i < n; i++ {
			t := float64(i-st) / sr
			e := math.Min(t/.006, 1) * math.Exp(-t*9)
			s[i] += q.v * e * (math.Sin(2*math.Pi*q.f*t) + .18*math.Exp(-t*16)*math.Sin(4*math.Pi*q.f*t))
		}
	}
	return wav(s, 26000)
}

// makeChime: dzwonek alarmu i minutnika, zapętlany bez trzasku.
func MakeChime() []byte {
	n := int(sr * 2.4)
	s := make([]float64, n)
	notes := []struct{ t, f, v float64 }{
		{0, 659.26, .8}, {.16, 830.61, .8}, {.32, 987.77, .9}, {.60, 1318.5, .8},
		{1.0, 987.77, .55}, {1.16, 1318.5, .6},
	}
	for _, q := range notes {
		st := int(q.t * sr)
		for i := st; i < n; i++ {
			t := float64(i-st) / sr
			e := math.Min(t/.004, 1) * math.Exp(-t*5.2)
			s[i] += q.v * e * (math.Sin(2*math.Pi*q.f*t) + .28*math.Exp(-t*9)*math.Sin(2*math.Pi*q.f*3.98*t))
		}
	}
	return wav(s, 27000)
}

func wav(s []float64, gain float64) []byte {
	n := len(s)
	b := make([]byte, 44+n*2)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n*2))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], sr)
	binary.LittleEndian.PutUint32(b[28:], sr*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n*2))
	for i, v := range s {
		fade := math.Min(1, float64(n-i)/(sr*.05))
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(int16(math.Tanh(v*.55)*fade*gain)))
	}
	return b
}
