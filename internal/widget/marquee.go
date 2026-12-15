package widget

import "wyspa/internal/gfx"

// Za długi tytuł utworu przewija się na rozwiniętej karcie muzyki: do końca, chwila przerwy i z powrotem.

const (
	titleX    = 94
	titleW    = pageW - titleX - 52 // tyle miejsca ma tytuł, który się mieści
	titleRoll = titleW - 14         // widoczna część przewijanego tytułu; reszta to wygaszenie
	rollRest  = 1.6                 // przerwa na obu końcach (s)
	rollRamp  = .5                  // rozpędzanie i hamowanie (s)
	rollSpeed = 36                  // px/s; powrót jest dwa razy szybszy
)

// glide: droga po czasie t i czas całego przejazdu na odległość d, z miękkim startem i końcem.
func glide(t, d, v float32) (pos, total float32) {
	v = min(v, d/rollRamp)
	total = d/v + rollRamp
	switch {
	case t <= 0:
		return 0, total
	case t >= total:
		return d, total
	case t < rollRamp:
		return v * t * t / (2 * rollRamp), total
	case t > total-rollRamp:
		t = total - t
		return d - v*t*t/(2*rollRamp), total
	}
	return v * (t - rollRamp/2), total
}

// rollTitle liczy przesunięcie tytułu; od nowa po zmianie utworu i po każdym otwarciu karty.
func (is *Island) rollTitle(dt float32) {
	m := is.media
	if m == nil || is.Key != (ViewKey{VPage, PgMedia}) {
		is.titleMove = false
		if m == nil || is.fade >= 1 { // znikająca karta zostaje tak, jak była
			is.titleFor, is.titleOff = "", 0
		}
		return
	}
	if is.titleFor != m.Title {
		is.titleFor, is.titleT = m.Title, 0
		is.titleLen = gfx.Measure(m.Title, 15.5, gfx.Semi)
	}
	is.titleOff, is.titleMove = 0, false
	if is.titleLen <= titleW {
		return
	}
	is.titleT += dt
	d := is.titleLen - titleRoll
	t := is.titleT - rollRest
	off, there := glide(t, d, rollSpeed)
	if t > there+rollRest {
		back, took := glide(t-there-rollRest, d, 2*rollSpeed)
		off = d - back
		if t-there-rollRest >= took {
			is.titleT = 0
		}
	}
	is.titleOff, is.titleMove = off, off > 0 && off < d
}

func (is *Island) drawTitle(c *gfx.Canvas, y float32, s string) {
	if is.titleFor != s || is.titleLen <= titleW { // mieści się
		c.Text(titleX, y, gfx.Ellipsis(s, 15.5, gfx.Semi, titleW), 15.5, gfx.Semi, 0, White, 1)
		return
	}
	x0 := titleX + min(is.titleOff, 11) // w ruchu wygaszenie wchodzi w tekst, z dala od okładki
	c.FadeEdges(y-18, 26, x0, titleX+titleRoll, 14, func() {
		c.Text(titleX-is.titleOff, y, s, 15.5, gfx.Semi, 0, White, 1)
	})
}
