package main

// Krótkie komunikaty na wyspie (HUD), np. podłączenie ładowarki do laptopa.

import "fmt"

const (
	hudW    = 300
	hudH    = 52
	hudShow = 4000 // ms
)

// setBattery: Windows podaje stan baterii co 30 s i od razu po zmianie zasilania.
// Podłączenie ładowarki do komputera z baterią pokazuje na chwilę komunikat „Ładowanie”.
func (is *island) setBattery(b battery) {
	old := is.batt
	is.batt = b
	if is.battSeen && b.ok && b.charging && old.ok && !old.charging {
		is.hud, is.hudUntil = "charge", is.now+hudShow
	}
	is.battSeen = true
}

// hudOn: komunikat jest na ekranie (nie przy rozwiniętej wyspie: tam bateria jest na górze).
func (is *island) hudOn() bool { return is.hud != "" && is.now < is.hudUntil && !is.open }

func (is *island) drawHud(c *canvas) {
	w, h, b := is.w.v, is.h.v, is.batt
	cy := h / 2
	is.zone(0, 0, w, h, "hud", 0) // kliknięcie chowa komunikat
	c.ring(30, cy, 12, 3, 1, white, .16)
	c.ring(30, cy, 12, 3, max(b.pct, .02), green, 1)
	c.icon("bolt", 30, cy, 13, green, 1)
	c.text(54, cy-2, tr("Charging"), 14, semi, 0, white, 1)
	c.text(54, cy+15, tr("Charger connected"), 12, reg, 0, gray, 1)
	c.text(w-20, cy+8, fmt.Sprintf("%d%%", int(b.pct*100+.5)), 22, reg, 1, white, 1)
}
