//go:build !windows

package main

import (
	"math"
	"testing"
)

// Filtr przepuszcza bas (125 Hz), a tłumi wysokie i bardzo niskie tony; uderzenia stopy dają pulsowanie.
func TestBassMeter(t *testing.T) {
	const rate = 48000
	tone := func(hz float64, sec float64, amp float32) []float32 {
		out := make([]float32, int(sec*rate))
		for i := range out {
			out[i] = amp * float32(math.Sin(2*math.Pi*hz*float64(i)/rate))
		}
		return out
	}
	gain := func(hz float64) float64 {
		m := newBassMeter(rate)
		m.feed(tone(hz, .5, 1))
		return m.env
	}
	if g := gain(125); g < .55 {
		t.Fatal("125 Hz za słabo", g)
	}
	for _, hz := range []float64{30, 1000, 5000} {
		if g := gain(hz); g > gain(125)/3 {
			t.Errorf("%v Hz przechodzi przez filtr: %.3f", hz, g)
		}
	}
	// stopa co pół sekundy: tuż po uderzeniu poziom wysoki, przed następnym niski
	m := newBassMeter(rate)
	var hi, lo float32
	for beat := 0; beat < 6; beat++ {
		m.feed(tone(125, .08, .8))
		hi = m.level()
		m.feed(make([]float32, int(.42*rate)))
		lo = m.level()
	}
	if hi < .9 || lo > .1 {
		t.Fatal("pulsowanie", hi, lo)
	}
	// ciszej grana muzyka pulsuje tak samo (odniesienie do ostatnich uderzeń)
	for beat := 0; beat < 12; beat++ {
		m.feed(tone(125, .08, .1))
		hi = m.level()
		m.feed(make([]float32, int(.42*rate)))
	}
	if hi < .8 {
		t.Fatal("ciche uderzenia", hi)
	}
	if newBassMeter(rate).level() != 0 {
		t.Fatal("cisza")
	}
}
