package widget

// Flagi stopera: przewijany w poziomie pasek, najnowsza po lewej.

import (
	"math"
	"strconv"

	"wyspa/internal/gfx"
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
func (is *Island) lapStep() float32 {
	s := &is.Cfg.Stop
	var top int64
	for i := range s.Laps {
		top = max(top, s.lapTime(i))
	}
	w := 24 + 7 + gfx.Measure(strconv.Itoa(len(s.Laps))+".", 12.5, gfx.Reg) + gfx.Measure(fmtStop(top), 12.5, gfx.Semi)
	return max(w, float32(lapView-2*lapGap)/3) + lapGap
}

// lapEnd: o ile najdalej można przesunąć pasek.
func (is *Island) lapEnd(step float32) float32 {
	return max(0, float32(len(is.Cfg.Stop.Laps))*step-lapGap-lapView)
}

// rollLaps przesuwa pasek o d flag; dodatnie d to starsze flagi.
func (is *Island) rollLaps(d int) {
	st := is.lapStep()
	last := int(math.Ceil(float64(is.lapEnd(st)/st) - .01))
	is.lapAt = max(0, min(is.lapAt+d, last))
}

// addLap zapisuje flagę i wraca na początek paska; nowa flaga wsuwa się z lewej.
func (is *Island) addLap() {
	is.Cfg.Stop.lap(is.Now)
	is.lapAt = 0
	is.laps.v = min(is.laps.v, 2*lapView) + is.lapStep()
}

func (is *Island) drawLaps(c *gfx.Canvas) {
	s := &is.Cfg.Stop
	n, st := len(s.Laps), is.lapStep()
	w := st - lapGap
	c.FadeEdges(lapY, 28, 20, pageW-20, 18, func() {
		for k := max(0, int((is.laps.v-20)/st)); k < n; k++ {
			x := 20 + float32(k)*st - is.laps.v
			if x > pageW {
				break
			}
			i := n - 1 - k
			c.Rect(x, lapY, w, 28, 14, White, .08)
			c.Text(x+12, lapY+18.5, strconv.Itoa(i+1)+".", 12.5, gfx.Reg, 0, gray, 1)
			c.Text(x+w-12, lapY+18.5, fmtStop(s.lapTime(i)), 12.5, gfx.Semi, 1, White, 1)
		}
	})
	if end := is.lapEnd(st); end > 0 {
		tw := max(26, lapView*lapView/(lapView+end))
		c.Rect(20+(lapView-tw)*gfx.Clamp01(is.laps.v/end), lapY+34, tw, 3, 1.5, White, .3)
	}
}
