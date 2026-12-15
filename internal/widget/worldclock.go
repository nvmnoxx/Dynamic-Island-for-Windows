package widget

// Strona „Strefa czasowa”: zegary wybranych miast (np. Warszawa, Tokio) cyfrowe albo z tarczą.
// Miasto wyszukuje Open-Meteo (to samo wyszukiwanie co w pogodzie), które podaje jego strefę czasową;
// godzinę liczy już sam program (strefy są wbudowane, time/tzdata).

import (
	"fmt"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // strefy wbudowane w program: Windows nie ma ich w formie plików

	"wyspa/internal/gfx"
	"wyspa/internal/weather"
)

type worldClock struct {
	Name   string `json:"miasto"`
	Region string `json:"region"`
	TZ     string `json:"strefa"`
}

const (
	worldW     = 600
	maxClocks  = 8
	clockDigit = 0 // styl: cyfrowy
	clockDial  = 1 // styl: tarcza
)

// zones: strefy czasowe miast (wczytane raz).
var zones = map[string]*time.Location{}

func zoneOf(tz string) *time.Location {
	if l, ok := zones[tz]; ok {
		return l
	}
	l, err := time.LoadLocation(tz)
	if err != nil {
		l = nil
	}
	zones[tz] = l
	return l
}

// clockTime: czas w mieście; ok == false, gdy strefy nie ma.
func (is *Island) clockTime(z worldClock) (time.Time, bool) {
	l := zoneOf(z.TZ)
	if l == nil {
		return time.Time{}, false
	}
	return is.t.In(l), true
}

// clockNote: dzień względem naszego („Dziś”, „Jutro”, „Wczoraj”) i różnica godzin, np. „Jutro, +8 h”.
func (is *Island) clockNote(t time.Time) string {
	ld, rd := dayKey(is.t), dayKey(t)
	day := Tr("Today")
	switch {
	case rd > ld:
		day = Tr("Tomorrow")
	case rd < ld:
		day = Tr("Yesterday")
	}
	_, a := is.t.Zone()
	_, b := t.Zone()
	d := float64(b-a) / 3600
	switch {
	case d == 0:
		return day
	case d == math.Trunc(d):
		return fmt.Sprintf("%s, %+d h", day, int(d))
	}
	return fmt.Sprintf("%s, %+.1f h", day, d)
}

// addClock dodaje miasto z wyników wyszukiwania (bez powtórzeń, najwyżej maxClocks).
func (is *Island) addClock(c weather.City) {
	if c.TZ == "" || len(is.Cfg.Clocks) >= maxClocks {
		return
	}
	for _, z := range is.Cfg.Clocks {
		if z.Name == c.Name && z.TZ == c.TZ {
			return
		}
	}
	is.Cfg.Clocks = append(is.Cfg.Clocks, worldClock{c.Name, c.Region, c.TZ})
	is.setTabOn(pgWorld, true)
	is.p.Save()
}

func (is *Island) removeClock(i int) {
	if i >= 0 && i < len(is.Cfg.Clocks) {
		is.Cfg.Clocks = append(is.Cfg.Clocks[:i:i], is.Cfg.Clocks[i+1:]...)
		is.p.Save()
	}
}

// clockCell: wymiary jednego zegara w siatce (4 w rzędzie).
func (is *Island) clockCell() (w, h float32) {
	w = (worldW - 36 - 3*10) / 4
	if is.Cfg.ClockStyle == clockDial {
		return w, 150
	}
	return w, 96
}

func (is *Island) worldPageH() float32 {
	n := len(is.Cfg.Clocks)
	if n == 0 {
		return 150 + 50
	}
	_, h := is.clockCell()
	rows := (n + 3) / 4
	return 18 + float32(rows)*(h+10) - 10 + 16 + 50
}

func (is *Island) pageWorld(c *gfx.Canvas) {
	W := float32(worldW)
	if len(is.Cfg.Clocks) == 0 {
		c.Icon("globe", W/2, 46, 30, White, .55)
		c.Text(W/2, 92, Tr("Add cities in Settings to see their time"), 13, gfx.Reg, .5, gray, 1)
		a := float32(.9)
		if is.zone(W/2-70, 108, 140, 32, "worldsettings", 0) {
			a = 1
		}
		c.Rect(W/2-70, 108, 140, 32, 16, blue, a)
		c.Text(W/2, 128.6, Tr("Open Settings"), 13, gfx.Semi, .5, onBlue, 1)
		return
	}
	cw, ch := is.clockCell()
	for i, z := range is.Cfg.Clocks {
		x := 18 + float32(i%4)*(cw+10)
		y := 18 + float32(i/4)*(ch+10)
		t, ok := is.clockTime(z)
		c.Rect(x, y, cw, ch, 18, White, .06)
		name := gfx.Ellipsis(z.Name, 13, gfx.Semi, cw-24)
		if !ok {
			c.Text(x+cw/2, y+ch/2, name, 13, gfx.Semi, .5, White, 1)
			c.Text(x+cw/2, y+ch/2+18, Tr("Unknown time zone"), 11, gfx.Reg, .5, gray, 1)
			continue
		}
		night := t.Hour() < 6 || t.Hour() >= 20
		if is.Cfg.ClockStyle == clockDial {
			is.dial(c, x+cw/2, y+60, 46, t, night)
			c.Text(x+cw/2, y+124, name, 13, gfx.Semi, .5, White, 1)
			c.Text(x+cw/2, y+140, gfx.Ellipsis(is.clockNote(t), 11, gfx.Reg, cw-12), 11, gfx.Reg, .5, gray, 1)
			continue
		}
		c.Text(x+14, y+26, name, 13, gfx.Semi, 0, White, 1)
		c.Icon(map[bool]string{true: "moon", false: "sun"}[night], x+cw-20, y+21, 14, map[bool]gfx.RGB{true: White, false: orange}[night], .85)
		c.Text(x+14, y+64, t.Format("15:04"), 30, gfx.Semi, 0, White, 1)
		c.Text(x+14, y+84, gfx.Ellipsis(is.clockNote(t), 11, gfx.Reg, cw-24), 11, gfx.Reg, 0, gray, 1)
	}
}

// dial: tarcza zegara z kreskami godzin i wskazówkami; w nocy ciemna, w dzień jasna.
func (is *Island) dial(c *gfx.Canvas, cx, cy, r float32, t time.Time, night bool) {
	face, ink := pure, gfx.RGB{R: 20, G: 20, B: 24}
	if night {
		face, ink = gfx.RGB{R: 40, G: 40, B: 46}, pure
	}
	c.Circle(cx, cy, r, face, 1)
	for i := 0; i < 12; i++ {
		a := float64(i) * math.Pi / 6
		s, co := float32(math.Sin(a)), -float32(math.Cos(a))
		l := float32(4)
		if i%3 == 0 {
			l = 7
		}
		c.Line(cx+s*(r-4), cy+co*(r-4), cx+s*(r-4-l), cy+co*(r-4-l), map[bool]float32{true: 2.2, false: 1.3}[i%3 == 0], ink, .85)
	}
	hand := func(frac float64, length, w float32, col gfx.RGB) {
		a := frac * 2 * math.Pi
		c.Line(cx, cy, cx+float32(math.Sin(a))*length, cy-float32(math.Cos(a))*length, w, col, 1)
	}
	sec := float64(t.Second()) + float64(t.Nanosecond())/1e9
	min := float64(t.Minute()) + sec/60
	hour := float64(t.Hour()%12) + min/60
	hand(hour/12, r*.5, 3.4, ink)
	hand(min/60, r*.74, 2.4, ink)
	hand(sec/60, r*.82, 1.1, orange)
	c.Circle(cx, cy, 3, orange, 1)
}

// clickWorld: przyciski strony strefy czasowej.
func (is *Island) clickWorld(id string, arg int) {
	switch id {
	case "worldsettings":
		is.swOpen = secWorld
		is.p.Window("settings")
	case "wcadd":
		if arg >= 0 && arg < len(is.cities) {
			is.addClock(is.cities[arg])
			is.cities = nil
		}
	case "wcdel":
		is.removeClock(arg)
	case "wcstyle":
		is.Cfg.ClockStyle = arg
		is.p.Save()
	}
}

// worldSearch: wyszukiwanie miasta dla zegara (w oknie ustawień).
func (is *Island) worldSearch(q string) {
	if q = strings.TrimSpace(q); q == "" {
		return
	}
	is.findCityFor("clock", q)
}
