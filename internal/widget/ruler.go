package widget

// Ustawianie minutnika na przewijanej podziałce: jedna kreska to minuta, najwyżej 2 godziny.

import (
	"math"
	"strconv"

	"wyspa/internal/gfx"
)

const (
	maxTimer = 2 * 3600 // sekundy
	tickGap  = 10       // odstęp kresek
)

// rollTimer przesuwa podziałkę o d kresek, zawsze do pełnej minuty.
func (is *Island) rollTimer(d int) {
	m := is.Cfg.Timer.Set / 60
	if d < 0 && is.Cfg.Timer.Set%60 != 0 {
		m++
	}
	is.setTimer(max(m+d, 1) * 60)
	is.p.Save()
}

// dragRuler: pasek idzie za kursorem; przeciągnięcie w lewo zwiększa czas.
func (is *Island) dragRuler() {
	is.rulAt = min(max(is.rulFrom-(is.mx-is.rulX)/tickGap, 1), maxTimer/60)
	if abs(is.mx-is.rulX) > 3 {
		is.rulMoved = true
	}
	if is.rulMoved {
		is.setTimer(int(is.rulAt+.5) * 60)
	}
}

func (is *Island) dropRuler() {
	if !is.rulMoved { // samo kliknięcie: przejdź do wskazanej kreski
		is.setTimer(int(max(is.rulFrom+is.mx/tickGap, 1)+.5) * 60)
	}
	is.p.Save()
}

func (is *Island) drawRuler(c *gfx.Canvas) {
	const half, fade = 166, 66
	is.zone(14, 12, pageW-28, 92, "truler", 0)
	pos := is.rul.v / tickGap // minuty pod wskaźnikiem
	base := c.Alpha
	for m := max(0, int(pos)-half/tickGap-1); m <= min(maxTimer/60, int(pos)+half/tickGap+1); m++ {
		dx := (float32(m) - pos) * tickGap
		edge := gfx.Clamp01((half - abs(dx)) / fade)
		if edge <= 0 {
			continue
		}
		// kreski do wskaźnika są jasne, dalsze przygaszone, a brzegi rozmyte
		lit := .34 + .66*gfx.Clamp01((pos-float32(m))*2+1)
		soften := (1 - edge) * 1.5
		x := float32(pageW/2) + dx
		for _, o := range []float32{-soften, 0, soften} {
			c.Alpha = base * edge * lit / 3
			if soften < .05 {
				c.Alpha *= 3
			}
			c.Rect(x-1.6+o, 46, 3.2, 34, 1.6, orange, 1)
			if m%5 == 0 {
				c.Text(x+o, 37, strconv.Itoa(m), 15.5, gfx.Semi, .5, orange, 1)
			}
			if soften < .05 {
				break
			}
		}
	}
	c.Alpha = base
	c.Icon("mark", pageW/2, 93, 14, orange, 1)
}

func (is *Island) pageTimerSet(c *gfx.Canvas) {
	is.drawRuler(c)
	ba := float32(.15)
	if is.zone(20, 108, 152, 40, "tstart", 0) {
		ba = .26
	}
	c.Rect(20, 108, 152, 40, 20, orange, ba)
	c.Text(96, 133.4, gfx.Ellipsis(Tr("Start timer"), 15, gfx.Semi, 136), 15, gfx.Semi, .5, orange, 1)

	tx, al := fmtClock(int64(is.Cfg.Timer.Set)), float32(1)
	if e := is.tedit; e != nil {
		if tx = typedClock(e.txt); len(e.txt) == 0 {
			al = .35
		}
		c.Text(pageW-26, 163, Tr("Enter to start, Esc to cancel"), 11, gfx.Reg, 1, gray, 1)
	}
	sz := float32(42)
	if w := gfx.Measure(tx, sz, gfx.Semi); w > 150 {
		sz *= 150 / w
	}
	w := gfx.Measure(tx, sz, gfx.Semi)
	hot := is.zone(pageW-26-w-8, 104, w+18, 48, "tedit", 0)
	if hot && is.tedit == nil {
		c.Rect(pageW-26-w-8, 105, w+16, 46, 14, orange, .1)
	}
	c.Text(pageW-26, 128+sz*.35, tx, sz, gfx.Semi, 1, orange, al)
	if is.tedit != nil && math.Mod(is.anim, 1) < .55 {
		c.Rect(pageW-22, 111, 2, 34, 1, orange, 1)
	}
}
