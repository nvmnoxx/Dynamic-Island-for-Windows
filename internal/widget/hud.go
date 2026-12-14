package widget

// Krótkie komunikaty na wyspie (HUD), np. podłączenie ładowarki do laptopa.

import "fmt"
import "wyspa/internal/gfx"

const (
	hudW    = 300
	hudH    = 52
	hudShow = 4000 // ms
)

// setBattery: Windows podaje stan baterii co 30 s i od razu po zmianie zasilania.
// Podłączenie ładowarki do komputera z baterią pokazuje na chwilę komunikat „Ładowanie”.
func (is *Island) SetBattery(b Battery) {
	old := is.batt
	is.batt = b
	if is.battSeen && b.Ok && b.Charging && old.Ok && !old.Charging {
		is.hud, is.hudUntil = "charge", is.Now+hudShow
	}
	is.battSeen = true
}

// hudOn: komunikat jest na ekranie (nie przy rozwiniętej wyspie: tam bateria jest na górze).
func (is *Island) hudOn() bool { return is.hud != "" && is.Now < is.hudUntil && !is.open }

func (is *Island) drawHud(c *gfx.Canvas) {
	w, h, b := is.W.v, is.H.v, is.batt
	cy := h / 2
	is.zone(0, 0, w, h, "hud", 0) // kliknięcie chowa komunikat
	if is.hud == "dnd" {          // skrót „nie przeszkadzać”
		on := is.Quiet()
		ic, t, col := "bell", Tr("Notifications on"), White
		if on {
			ic, t, col = "belloff", Tr("Do not disturb"), orange
		}
		c.Circle(30, cy, 15, col, .16)
		c.Icon(ic, 30, cy, 16, col, 1)
		c.Text(54, cy-2, t, 14, gfx.Semi, 0, White, 1)
		c.Text(54, cy+15, map[bool]string{true: Tr("Notifications stay in the list, silently"), false: Tr("Banners and sound are back")}[on], 12, gfx.Reg, 0, gray, 1)
		return
	}
	c.Ring(30, cy, 12, 3, 1, White, .16)
	c.Ring(30, cy, 12, 3, max(b.Pct, .02), green, 1)
	c.Icon("bolt", 30, cy, 13, green, 1)
	c.Text(54, cy-2, Tr("Charging"), 14, gfx.Semi, 0, White, 1)
	c.Text(54, cy+15, Tr("Charger connected"), 12, gfx.Reg, 0, gray, 1)
	c.Text(w-20, cy+8, fmt.Sprintf("%d%%", int(b.Pct*100+.5)), 22, gfx.Reg, 1, White, 1)
}
