package main

// Flagi stopera: przewijany w poziomie pasek, najnowsza po lewej.

import (
	"math"
	"strconv"
)

const (
	lapY    = 84
	lapGap  = 8
	lapView = pageW - 40 // szerokość widocznej części paska
)

func (s *stopwatch) lapTime(i int) int64 {
	if i > 0 {
		return s.Laps[i] - s.Laps[i-1]
	}
	return s.Laps[i]
}

// lapStep: szerokość jednej flagi z odstępem; trzy mieszczą się dokładnie, o ile czasy nie są bardzo długie.
func (is *island) lapStep() float32 {
	s := &is.cfg.Stop
	var top int64
	for i := range s.Laps {
		top = max(top, s.lapTime(i))
	}
	w := 24 + 7 + measure(strconv.Itoa(len(s.Laps))+".", 12.5, reg) + measure(fmtStop(top), 12.5, semi)
	return max(w, float32(lapView-2*lapGap)/3) + lapGap
}

// lapEnd: o ile najdalej można przesunąć pasek.
func (is *island) lapEnd(step float32) float32 {
	return max(0, float32(len(is.cfg.Stop.Laps))*step-lapGap-lapView)
}

// rollLaps przesuwa pasek o d flag; dodatnie d to starsze flagi.
func (is *island) rollLaps(d int) {
	st := is.lapStep()
	last := int(math.Ceil(float64(is.lapEnd(st)/st) - .01))
	is.lapAt = max(0, min(is.lapAt+d, last))
}

// addLap zapisuje flagę i wraca na początek paska; nowa flaga wsuwa się z lewej.
func (is *island) addLap() {
	is.cfg.Stop.lap(is.now)
	is.lapAt = 0
	is.laps.v = min(is.laps.v, 2*lapView) + is.lapStep()
}

// fadeEdges rysuje f z miękko wygaszonymi bokami, dalej niż x0..x1.
func (c *canvas) fadeEdges(y, h, x0, x1, band float32, f func()) {
	a := max(0, int(y*c.s+c.oy)-1) * c.w
	b := min(c.h, int((y+h)*c.s+c.oy)+2) * c.w
	if a >= b {
		return
	}
	old := append([]uint8(nil), c.mask[a:b]...)
	for x := 0; x < c.w; x++ {
		u := (float32(x) + .5 - c.ox) / c.s
		k := clamp01(1 - max(x0-u, u-x1)/band)
		if k == 1 {
			continue
		}
		for i := a + x; i < b; i += c.w {
			c.mask[i] = uint8(float32(c.mask[i]) * k)
		}
	}
	f()
	copy(c.mask[a:b], old)
}

func (is *island) drawLaps(c *canvas) {
	s := &is.cfg.Stop
	n, st := len(s.Laps), is.lapStep()
	w := st - lapGap
	c.fadeEdges(lapY, 28, 20, pageW-20, 18, func() {
		for k := max(0, int((is.laps.v-20)/st)); k < n; k++ {
			x := 20 + float32(k)*st - is.laps.v
			if x > pageW {
				break
			}
			i := n - 1 - k
			c.rect(x, lapY, w, 28, 14, white, .08)
			c.text(x+12, lapY+18.5, strconv.Itoa(i+1)+".", 12.5, reg, 0, gray, 1)
			c.text(x+w-12, lapY+18.5, fmtStop(s.lapTime(i)), 12.5, semi, 1, white, 1)
		}
	})
	if end := is.lapEnd(st); end > 0 {
		tw := max(26, lapView*lapView/(lapView+end))
		c.rect(20+(lapView-tw)*clamp01(is.laps.v/end), lapY+34, tw, 3, 1.5, white, .3)
	}
}
