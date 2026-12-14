package widget

// Strona „Przypomnienie o wodzie”: ile wypito dziś, cel, następne przypomnienie, przycisk „Wypij”,
// wykres ostatnich godzin i ustawienia (cel, wielkość szklanki, co ile przypominać).
// Przypomnienia przychodzą na banerze tylko między 8:00 a 22:00 i tylko, gdy są włączone.

import (
	"fmt"
	"strings"
	"time"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
)

// water: ustawienia i dzisiejsze szklanki.
type water struct {
	Goal   int     `json:"cel_ml"`
	Glass  int     `json:"szklanka_ml"`
	Every  int     `json:"co_ile_min"`
	On     bool    `json:"przypominaj"`
	Day    string  `json:"dzien"` // dzień, którego dotyczą szklanki (RRRR-MM-DD)
	Drinks []drink `json:"wypite"`
	Asked  int64   `json:"przypomniano"` // ostatnie przypomnienie albo odłożenie (ms)
}

type drink struct {
	At int64 `json:"o"`
	Ml int   `json:"ml"`
}

const (
	waterW     = 560
	waterFrom  = 8  // przypomnienia od tej godziny
	waterTo    = 22 // do tej
	waterBars  = 8  // godzin na wykresie
	waterSnz   = 15 // „Za 15 min”
	waterNotif = -7 // numer banera przypomnienia
)

// fix: wartości domyślne i dozwolone zakresy.
func (w *water) fix() {
	if w.Goal <= 0 {
		w.Goal = 1500
	}
	if w.Glass <= 0 {
		w.Glass = 250
	}
	if w.Every <= 0 {
		w.Every = 60
	}
	w.Goal = min(max(w.Goal, 500), 5000)
	w.Glass = min(max(w.Glass, 100), 1000)
	w.Every = min(max(w.Every, 15), 240)
}

func (is *Island) dayKey() string { return is.t.Format("2006-01-02") }

// waterToday: szklanki z poprzedniego dnia się nie liczą.
func (is *Island) waterToday() *water {
	w := &is.Cfg.Water
	if k := is.dayKey(); w.Day != k {
		w.Day, w.Drinks = k, nil
	}
	return w
}

func (w *water) total() int {
	n := 0
	for _, d := range w.Drinks {
		n += d.Ml
	}
	return n
}

// at: godzina dzisiejszego dnia jako czas w ms.
func (is *Island) at(h int) int64 {
	y, m, d := is.t.Date()
	return time.Date(y, m, d, h, 0, 0, 0, is.t.Location()).UnixMilli()
}

// waterNext: kiedy następne przypomnienie (0 = dziś już nie: wyłączone, cel osiągnięty albo za późno).
func (is *Island) waterNext() int64 {
	w := is.waterToday()
	if !w.On || w.total() >= w.Goal {
		return 0
	}
	last := w.Asked
	if n := len(w.Drinks); n > 0 {
		last = max(last, w.Drinks[n-1].At)
	}
	next := max(last+int64(w.Every)*60000, is.at(waterFrom))
	if end := is.at(waterTo); next >= end || is.Now >= end { // wieczorem cisza, także zaległe przypomnienie
		return 0
	}
	return next
}

// tickWater przypomina na banerze, gdy przyszła pora.
func (is *Island) tickWater() {
	w := is.waterToday()
	if next := is.waterNext(); next > 0 && is.Now >= next {
		w.Asked = is.Now
		is.AddNotif(&Notif{ID: waterNotif, Own: true, Kind: "water", Glyph: "drop", AppName: version.Name, At: is.Now,
			Title: Tr("Time for some water"),
			Body:  fmt.Sprintf(Tr("You've had %s of %s L today."), fmtLiters(w.total()), fmtLiters(w.Goal))}, true)
		is.p.Save()
	}
}

func (is *Island) drink() {
	w := is.waterToday()
	w.Drinks = append(w.Drinks, drink{At: is.Now, Ml: w.Glass})
	is.p.Save()
}

// fmtLiters: 1100 → „1,1” (po polsku) albo „1.1”.
func fmtLiters(ml int) string {
	s := fmt.Sprintf("%.1f", float64(ml)/1000)
	if Polish.Load() {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func (is *Island) clickWater(id string, arg int) {
	w := is.waterToday()
	switch id {
	case "wdrink":
		is.drink()
		if arg == 1 { // z banera przypomnienia
			is.closeBanner()
		}
	case "wsnooze": // przypomnij za 15 minut
		w.Asked = is.Now - int64(w.Every-waterSnz)*60000
		is.p.Save()
		is.closeBanner()
	case "won":
		w.On = !w.On
		w.Asked = is.Now // pierwsze przypomnienie po pełnym odstępie, nie od razu
		is.p.Save()
	case "wset":
		is.wSet = !is.wSet
	case "wgoal":
		w.Goal += arg * 250
	case "wglass":
		w.Glass += arg * 50
	case "wevery":
		w.Every += arg * 15
	case "wundo":
		if n := len(w.Drinks); n > 0 {
			w.Drinks = w.Drinks[:n-1]
		}
	}
	w.fix()
	is.p.Save()
}

func (is *Island) waterPageH() float32 { return 186 + 50 }

func (is *Island) pageWater(c *gfx.Canvas) {
	w := is.waterToday()
	tot := w.total()
	const lw = 280 // lewa kolumna
	c.Icon("drop", 31, 29, 18, blue, 1)
	c.Text(46, 34, gfx.Ellipsis(Tr("Water reminder"), 14, gfx.Semi, lw-46), 14, gfx.Semi, 0, White, 1)
	x := 22 + c.Text(22, 94, fmtLiters(tot), 44, gfx.Semi, 0, White, 1)
	c.Text(x+6, 94, "/ "+fmtLiters(w.Goal)+" L", 14, gfx.Reg, 0, gray, 1)
	pc := float32(tot) / float32(w.Goal)
	x = 22 + c.Text(22, 118, Tr("Today")+" ", 12.5, gfx.Reg, 0, gray, 1)
	x += c.Text(x, 118, fmt.Sprintf("%d%%", int(pc*100+.5)), 12.5, gfx.Semi, 0, blue, 1)
	switch next := is.waterNext(); {
	case tot >= w.Goal:
		c.Text(x, 118, " · "+Tr("Goal reached!"), 12.5, gfx.Reg, 0, gray, 1)
	case !w.On:
		c.Text(x, 118, " · "+Tr("Reminders are off"), 12.5, gfx.Reg, 0, gray, 1)
	case next > 0:
		c.Text(x, 118, " · "+fmt.Sprintf(Tr("next %s"), time.UnixMilli(next).Format("15:04")), 12.5, gfx.Reg, 0, gray, 1)
	}
	c.Rect(22, 128, lw-22, 6, 3, White, .14)
	if pc > 0 {
		c.Rect(22, 128, max(6, (lw-22)*min(pc, 1)), 6, 3, blue, 1)
	}
	// przyciski: Wypij i Ustawienia, tej samej szerokości, ikona z napisem na środku
	const bw = (lw - 22 - 8) / 2
	ba := float32(.22)
	if is.zone(22, 146, bw, 32, "wdrink", 0) {
		ba = .32
	}
	c.Rect(22, 146, bw, 32, 16, blue, ba)
	iconText(c, 22, 146, bw, "drop", Tr("Drink"), .1)
	sb := float32(.1)
	if is.zone(22+bw+8, 146, bw, 32, "wset", 0) || is.wSet {
		sb = .16
	}
	c.Rect(22+bw+8, 146, bw, 32, 16, White, sb)
	iconText(c, 22+bw+8, 146, bw, "gear", Tr("Settings"), 0)

	c.Rect(lw+20, 22, 1, 156, 0, White, .14)
	if is.wSet {
		is.waterSettings(c, lw+40)
		return
	}
	is.waterChart(c, lw+40, waterW-58)
}

// iconText: ikona i napis wyśrodkowane razem w przycisku o wysokości 32.
func iconText(c *gfx.Canvas, x, y, w float32, ic, t string, dim float32) {
	t = gfx.Ellipsis(t, 13, gfx.Semi, w-44)
	tw := 15 + 7 + gfx.Measure(t, 13, gfx.Semi)
	sx := x + (w-tw)/2
	c.Icon(ic, sx+7.5, y+16, 15, White, 1-dim)
	c.Text(sx+22, y+20.6, t, 13, gfx.Semi, 0, White, 1)
}

// waterChart: wypite w ostatnich godzinach (słupki co godzinę), skala po prawej.
func (is *Island) waterChart(c *gfx.Canvas, x0, x1 float32) {
	w := is.waterToday()
	cur := is.t.Hour()
	var ml [waterBars]int
	top := 0
	for _, d := range w.Drinks {
		h := time.UnixMilli(d.At).In(is.t.Location()).Hour()
		if k := h - (cur - waterBars + 1); k >= 0 && k < waterBars {
			ml[k] += d.Ml
			top = max(top, ml[k])
		}
	}
	scale := max(400, (top+199)/200*200)
	const y0, y1 = 24, 150 // wykres: od góry do linii 0 ml
	for i, v := range []int{scale, scale / 2, 0} {
		y := y0 + float32(i)*(y1-y0)/2
		c.Rect(x0, y, x1-x0, 1, 0, White, .08)
		lbl := fmt.Sprint(v)
		if v == 0 {
			lbl = "0 ml"
		}
		c.Text(x1+8, y+4.5, lbl, 11.5, gfx.Reg, 0, gray, 1)
	}
	step := (x1 - x0) / waterBars
	bw := step * .55
	for k := 0; k < waterBars; k++ {
		cx := x0 + step*(float32(k)+.5)
		h := (y1 - y0) * float32(ml[k]) / float32(scale)
		al := float32(.8)
		if k == waterBars-1 {
			al = 1
		}
		c.Rect(cx-bw/2, y1-max(h, 3), bw, max(h, 3), min(bw/2, 6), blue, map[bool]float32{true: al, false: .18}[ml[k] > 0])
		if hr := cur - waterBars + 1 + k; hr >= 0 && (hr%3 == 0 || k == waterBars-1) {
			c.Text(cx, y1+18, fmt.Sprintf("%02d", hr), 11.5, gfx.Reg, .5, gray, 1)
		}
	}
}

// waterSettings: przypomnienia (włącz/wyłącz), cel dzienny, szklanka, co ile przypominać
// i cofnięcie ostatniej szklanki.
func (is *Island) waterSettings(c *gfx.Canvas, x0 float32) {
	w := is.waterToday()
	x1 := float32(waterW - 18)
	y := float32(16)
	if is.zone(x0-8, y, x1-x0+16, 30, "won", 0) {
		c.Rect(x0-8, y, x1-x0+16, 30, 12, White, .06)
	}
	c.Text(x0, y+19.6, Tr("Reminders"), 13, gfx.Reg, 0, White, 1)
	is.toggleAt(c, x1-18, y+15, w.On)
	y += 32
	rows := []struct {
		t, v, id string
		al       float32
	}{
		{Tr("Daily goal"), fmtLiters(w.Goal) + " L", "wgoal", 1},
		{Tr("Glass"), fmt.Sprintf("%d ml", w.Glass), "wglass", 1},
		{Tr("Remind every"), fmt.Sprintf(Tr("%d min"), w.Every), "wevery", map[bool]float32{true: 1, false: .45}[w.On]},
	}
	for _, r := range rows {
		c.Text(x0, y+19.6, r.t, 13, gfx.Reg, 0, White, r.al)
		is.round(c, x1-96, y+15, 13, "minus", 14, White, White, .1, r.id, -1)
		c.Text(x1-53, y+19.6, r.v, 13, gfx.Semi, .5, White, r.al)
		is.round(c, x1-12, y+15, 13, "plus", 14, White, White, .1, r.id, 1)
		y += 32
	}
	if len(w.Drinks) > 0 {
		is.pill(c, x0, y+4, x1-x0, 30, Tr("Remove last glass"), White, White, .08, "wundo", 0)
	}
}
