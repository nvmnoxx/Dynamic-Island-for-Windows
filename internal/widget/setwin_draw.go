package widget

// Rysowanie okna ustawień: pasek tytułu (tytuł, wyszukiwarka, zamknięcie), pasek boczny kategorii
// z jednokolorowymi ikonami, stopka z wersją, karty z cienkim obramowaniem.

import (
	"fmt"
	"strings"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
)

func SwLight() bool { return lum(bgCol) > .55 }

// SwBg: tło okna; ciemne motywy prawie czarne z lekkim chłodnym odcieniem, jasne prawie białe.
func SwBg() gfx.RGB {
	if SwLight() {
		return blend(bgCol, White, .03)
	}
	return blend(bgCol, gfx.RGB{R: 225, G: 228, B: 255}, .05)
}

// card: tło grupy wierszy z cienkim obramowaniem.
func (sw *setWin) card(c *gfx.Canvas, x, y, w, h float32) {
	if SwLight() {
		c.Rect(x-1, y-1, w+2, h+2, 13, White, .09)
		c.Rect(x, y, w, h, 12, pure, 1)
		return
	}
	c.Rect(x-1, y-1, w+2, h+2, 13, White, .075)
	c.Rect(x, y, w, h, 12, SwBg(), 1)
	c.Rect(x, y, w, h, 12, White, .035)
}

func (sw *setWin) Draw(c *gfx.Canvas) {
	is := sw.is
	is.Cfg.Look.Apply()
	fam := gfx.Family // okno ustawień zawsze czcionką systemową; wyspa wraca do swojej
	gfx.Family = gfx.FamSystem
	defer func() { gfx.Family = fam }()
	W, H := float32(c.W)/c.S, float32(c.H)/c.S
	sw.h = H
	sw.zones, sw.rows = sw.zones[:0], sw.rows[:0]
	secs := sw.sections()
	sw.sec = min(max(sw.sec, 0), secAbout)
	c.Fill(SwBg())
	sw.content(c, secs, W, H)
	sw.side(c, secs, H)
	sw.chrome(c, W)
	sw.dragTile(c)
}

func (sw *setWin) query() string { return findKey(strings.TrimSpace(sw.q.String())) }

// chrome: pasek tytułu na górze okna: „Ustawienia”, wyszukiwarka i zamknięcie.
func (sw *setWin) chrome(c *gfx.Canvas, W float32) {
	c.Rect(0, 0, W, swHead, 0, SwBg(), 1)
	c.Text(24, 36, Tr("Settings"), 17, gfx.Bold, 0, White, 1)
	c.Rect(20, swHead-1, W-40, 1, 0, White, .08)
	// zamknięcie
	cx, cy := W-34, float32(29)
	if sw.zone(cx-16, cy-16, 32, 32, "swclose", 0) {
		c.Circle(cx, cy, 15, White, .1)
	}
	c.Icon("x", cx, cy, 13, White, .8)
	// wyszukiwarka
	fw := float32(230)
	fx, fy := cx-26-fw, cy-15
	f := sw.focus == &sw.q
	hot := sw.zone(fx, fy, fw, 30, "swq", 0)
	if f {
		c.Rect(fx-1.5, fy-1.5, fw+3, 33, 16.5, blue, .85)
		c.Rect(fx, fy, fw, 30, 15, SwBg(), 1)
	}
	c.Rect(fx, fy, fw, 30, 15, White, map[bool]float32{true: .1, false: .065}[hot || f])
	c.Icon("search", fx+18, cy, 14, gray, 1)
	tw := fw - 44
	if len(sw.q.txt) > 0 {
		tw -= 22
		if sw.zone(fx+fw-28, fy+3, 24, 24, "swqx", 0) {
			c.Circle(fx+fw-16, cy, 9, White, .12)
		}
		c.Icon("x", fx+fw-16, cy, 10, gray, 1)
	}
	sw.textField(c, &sw.q, fx+34, cy, tw, Tr("Search"), f)
}

// side: kategorie na pasku bocznym (jednokolorowe ikony, zaznaczenie jasnym tłem) i stopka z wersją.
// sideGroups: kategorie na pasku bocznym w dwóch grupach: ustawienia programu i ustawienia katalogów (stron wyspy).
var sideGroups = []struct {
	title string
	secs  []int
}{
	{"App", []int{secThemes, secGeneral, secLook, secPages, secKeys, secUpdates}},
	{"Tabs", []int{secMusic, secNotif, secDiscord, secWater, secWeather, secClipboard, secCalendar, secShelf, secWorld, secHabit, secFood, secPerf}},
}

const swGroupH = 28 // nagłówek grupy na pasku bocznym

func (sw *setWin) side(c *gfx.Canvas, secs []ssec, H float32) {
	c.Rect(swSide, swHead+14, 1, H-swHead-28, 0, White, .07)
	q := sw.query()
	top, bot := float32(swHead+8), H-swFoot-6
	list := float32(0)
	for _, g := range sideGroups {
		list += swGroupH + float32(len(g.secs))*(swItemH+2)
	}
	sw.sideMax = max(0, list-(bot-top))
	if sw.sideFor != sw.sec { // otwarta kategoria zawsze widoczna, np. po przycisku ustawień na stronie wyspy
		sw.sideFor = sw.sec
		yy := float32(0)
		for _, g := range sideGroups {
			yy += swGroupH
			for _, i := range g.secs {
				if i == sw.sec {
					if yy+swItemH-sw.sideScr > bot-top {
						sw.sideScr = yy + swItemH - (bot - top)
					} else if yy-sw.sideScr < 0 {
						sw.sideScr = yy - swGroupH
					}
				}
				yy += swItemH + 2
			}
		}
	}
	sw.sideScr = max(0, min(sw.sideScr, sw.sideMax))
	y := top - sw.sideScr
	vis := func(y, h float32) bool { return y+h > top-1 && y < bot }
	for _, g := range sideGroups {
		if vis(y, swGroupH) && y >= top-4 {
			c.Text(24, y+swGroupH-9, strings.ToUpper(Tr(g.title)), 11, gfx.Semi, 0, gray, .9)
		}
		y += swGroupH
		for _, i := range g.secs {
			s := secs[i]
			if vis(y, swItemH) {
				on := i == sw.sec && q == ""
				hot := sw.zone(14, max(y, top), swSide-28, min(y+swItemH, bot)-max(y, top), "swsec", i)
				if on {
					c.Rect(14, y, swSide-28, swItemH, 10, White, map[bool]float32{true: .1, false: .075}[!SwLight()])
				} else if hot {
					c.Rect(14, y, swSide-28, swItemH, 10, White, .04)
				}
				al := float32(.62)
				if on || hot {
					al = 1
				}
				c.Icon(s.icon, 34, y+swItemH/2, 16, White, al)
				c.Text(54, y+swItemH/2+4.8, gfx.Ellipsis(s.name, 13.5, gfx.Reg, swSide-90), 13.5, map[bool]int{true: gfx.Semi, false: gfx.Reg}[on], 0, White, al)
				if i == secUpdates && sw.is.upd.state == "new" {
					c.Circle(swSide-30, y+swItemH/2, 4, red, 1)
				}
			}
			y += swItemH + 2
		}
	}
	// lista dalej niż widać: krawędź zanika
	if sw.sideScr < sw.sideMax {
		c.Vgrad(0, bot-28, swSide-1, 28, SwBg(), 0, 1)
	}
	if sw.sideScr > 0 {
		c.Vgrad(0, top, swSide-1, 20, SwBg(), 1, 0)
	}
	// zasłona przewiniętej listy nad i pod paskiem: nagłówek okna i stopka są rysowane na niej
	c.Rect(0, swHead, swSide-1, top-swHead, 0, SwBg(), 1)
	c.Rect(0, bot, swSide-1, H-bot, 0, SwBg(), 1)
	// stopka: nazwa, wersja i autor; otwiera „O programie”
	fy := H - swFoot
	on := sw.sec == secAbout && q == ""
	if hot := sw.zone(14, fy+6, swSide-28, swFoot-14, "swsec", secAbout); on {
		c.Rect(14, fy+6, swSide-28, swFoot-14, 10, White, .075)
	} else if hot {
		c.Rect(14, fy+6, swSide-28, swFoot-14, 10, White, .04)
	}
	c.Text(26, fy+30, version.Name+" "+version.App, 13, gfx.Semi, 0, White, 1)
	c.Text(26, fy+48, "Created by "+version.Author, 11.5, gfx.Reg, 0, gray, 1)
}

// content: tytuł kategorii z przyciskami i grupy; przewija się pod paskiem tytułu.
func (sw *setWin) content(c *gfx.Canvas, secs []ssec, W, H float32) {
	cw := min(W-swSide-56, swCardMax)
	x0 := float32(swSide + 28)
	sw.dy, c.Oy, sw.top = -sw.scroll, -sw.scroll*c.S, swHead
	defer func() { sw.dy, c.Oy, sw.top = 0, 0, 0 }()
	s := secs[sw.sec]
	title, groups := s.name, s.groups
	q := sw.query()
	if q != "" {
		title, groups = Tr("Search"), sw.search(secs, q)
	}
	y := float32(swHead + 20)
	if q == "" && sw.sec == secAbout {
		y = sw.aboutHead(c, x0, y, cw)
	} else {
		c.Text(x0+2, y+22, title, 17, gfx.Semi, 0, White, 1)
		if q == "" {
			bx := x0 + cw
			for i := len(s.head) - 1; i >= 0; i-- {
				b := s.head[i]
				bw := btnW(b.label)
				bx -= bw
				hot := sw.zone(bx, y+2, bw, 30, b.id, 0)
				c.Rect(bx, y+2, bw, 30, 15, White, map[bool]float32{true: .14, false: .08}[hot])
				c.Text(bx+bw/2, y+21.4, b.label, 12.5, gfx.Semi, .5, White, 1)
				bx -= 8
			}
		}
		y += 46
	}
	if q != "" && len(groups) == 0 {
		c.Text(x0+cw/2, y+60, gfx.Ellipsis(fmt.Sprintf(Tr("No results for “%s”"), strings.TrimSpace(sw.q.String())), 14, gfx.Semi, cw), 14, gfx.Semi, .5, gray, 1)
	}
	for _, g := range groups {
		if g.hidden && q == "" {
			continue
		}
		y = sw.group(c, g, x0, y, cw)
	}
	sw.maxScr = max(0, y+8-H)
	sw.scroll = min(sw.scroll, sw.maxScr)
}

// aboutHead: duża ikona, nazwa, wersja i autor na górze strony „O programie”.
func (sw *setWin) aboutHead(c *gfx.Canvas, x, y, w float32) float32 {
	appIcon(c, x+w/2-40, y+16, 80)
	c.Text(x+w/2, y+128, version.Name, 22, gfx.Bold, .5, White, 1)
	c.Text(x+w/2, y+150, fmt.Sprintf(Tr("Version %s"), version.App), 13, gfx.Reg, .5, gray, 1)
	c.Text(x+w/2, y+170, "Created by "+version.Author, 13, gfx.Reg, .5, gray, 1)
	return y + 196
}

// appIcon: ikona programu (czarna pigułka i kółko na jasnym kafelku), jak w pliku .ico.
func appIcon(c *gfx.Canvas, x, y, sz float32) {
	if SwLight() {
		c.Rect(x-1, y-1, sz+2, sz+2, sz*.23+1, gfx.RGB{}, .1)
	}
	c.Rect(x, y, sz, sz, sz*.23, pure, 1)
	k := sz / 256
	c.Rect(x+38*k, y+97*k, 122*k, 62*k, 31*k, gfx.RGB{}, 1)
	c.Circle(x+194*k, y+128*k, 31*k, gfx.RGB{}, 1)
}

func rowH(r *srow) float32 {
	switch {
	case r.kind == rField:
		return 50
	case r.desc != "":
		return 56
	}
	return 46
}

func (sw *setWin) group(c *gfx.Canvas, g sgroup, x, y, w float32) float32 {
	if g.custom != nil {
		y = g.custom(sw, c, x, y, w)
	} else {
		if g.title != "" {
			c.Text(x+4, y+13, g.title, 12.5, gfx.Semi, 0, gray, 1)
			y += 22
		}
		if len(g.rows) > 0 {
			h := float32(0)
			for i := range g.rows {
				h += rowH(&g.rows[i])
			}
			sw.card(c, x, y, w, h)
			for i := range g.rows {
				r := &g.rows[i]
				if i > 0 {
					sx := x + 16
					if r.icon != "" {
						sx = x + 48
					}
					c.Rect(sx, y, x+w-16-sx, 1, 0, White, .07)
				}
				sw.row(c, r, x, y, w, rowH(r))
				y += rowH(r)
			}
		}
	}
	if g.note != "" {
		lines := gfx.Wrap(g.note, 11.5, gfx.Reg, w-12, 4)
		for i, l := range lines {
			c.Text(x+4, y+20+float32(i)*15, l, 11.5, gfx.Reg, 0, gray, 1)
		}
		y += 8 + 15*float32(len(lines))
	}
	return y + 24
}

// ctrlW: szerokość kontrolki po prawej stronie wiersza.
func ctrlW(r *srow, w float32) float32 {
	switch r.kind {
	case rToggle:
		return 40
	case rChoice:
		t := float32(0)
		for _, o := range r.opts {
			t += segW(o)
		}
		return t
	case rRadio, rPick:
		return 22
	case rSlider:
		return 264
	case rStep:
		return 132
	case rButton:
		return btnW(r.val)
	case rKey:
		if r.on && !r.accent {
			return btnW(r.val) + 32
		}
		return btnW(r.val)
	case rColors:
		return float32(len(r.colors)) * 28
	case rIcons:
		return float32(len(r.opts)) * 30
	case rInfo:
		return min(gfx.Measure(r.val, 13, gfx.Reg), w*.55)
	case rTab:
		return 120
	}
	return 0
}

func segW(t string) float32 { return gfx.Measure(t, 12.5, gfx.Semi) + 24 }
func btnW(t string) float32 { return gfx.Measure(t, 12.5, gfx.Semi) + 30 }

// pagesGrid: zakładki jako kafelki (tabgrid.go).
func (sw *setWin) pagesGrid(c *gfx.Canvas, x, y, w float32) float32 {
	return sw.tabsGrid(c, x, y, w) - 10
}

// builtinGrid: gotowe motywy.
func (sw *setWin) builtinGrid(c *gfx.Canvas, x, y, w float32) float32 {
	c.Text(x+4, y+13, Tr("Built-in"), 12.5, gfx.Semi, 0, gray, 1)
	y += 26
	l := &sw.is.Cfg.Look
	cols := themeCols(w)
	for i, t := range builtinThemes {
		tx, ty := themePos(x, y, cols, i)
		hot := sw.zone(tx-3, ty-3, themeW+6, themeH+themeCap, "swtheme", i)
		drawThemeCard(c, t, tx, ty, themeW, themeH, t.sameLook(l), hot)
		c.Text(tx+2, ty+themeH+19, gfx.Ellipsis(themeName(t), 12.5, gfx.Reg, themeW), 12.5, gfx.Reg, 0, White, .92)
	}
	rows := (len(builtinThemes) + cols - 1) / cols
	return y + float32(rows)*(themeH+themeCap+themeGap) - themeGap - 2
}

// customGrid: własne motywy: „Zapisz bieżący”, zapisane motywy (z usuwaniem), pole nazwy i komunikaty.
func (sw *setWin) customGrid(c *gfx.Canvas, x, y, w float32) float32 {
	is := sw.is
	c.Text(x+4, y+13, Tr("Your themes"), 12.5, gfx.Semi, 0, gray, 1)
	y += 26
	l := &is.Cfg.Look
	cols := themeCols(w)
	// zapisz bieżący wygląd
	hot := sw.zone(x-3, y-3, themeW+6, themeH+themeCap, "swtheme", themeSave)
	c.Rect(x-1, y-1, themeW+2, themeH+2, 13, White, map[bool]float32{true: .3, false: .14}[hot])
	c.Rect(x, y, themeW, themeH, 12, SwBg(), 1)
	c.Rect(x, y, themeW, themeH, 12, White, map[bool]float32{true: .07, false: .035}[hot])
	c.Icon("plus", x+themeW/2, y+themeH/2, 18, White, map[bool]float32{true: 1, false: .7}[hot])
	c.Text(x+2, y+themeH+19, gfx.Ellipsis(Tr("Save current"), 12.5, gfx.Reg, themeW), 12.5, gfx.Reg, 0, White, .92)
	for i, t := range is.Cfg.Themes {
		tx, ty := themePos(x, y, cols, i+1)
		hot := sw.zone(tx-3, ty-3, themeW+6, themeH+themeCap, "swtheme", themeOwn+i)
		drawThemeCard(c, t, tx, ty, themeW, themeH, t.sameLook(l), hot)
		name := t.Name
		if sw.naming == i {
			name = ""
		}
		c.Text(tx+2, ty+themeH+19, gfx.Ellipsis(name, 12.5, gfx.Reg, themeW), 12.5, gfx.Reg, 0, White, .92)
		if hot && sw.naming != i {
			bx, by := tx+themeW-2, ty+2
			b := sw.zone(bx-11, by-11, 22, 22, "swthemedel", i)
			c.Circle(bx, by, 10, map[bool]gfx.RGB{true: red, false: SwBg()}[b], 1)
			c.Circle(bx, by, 10, White, map[bool]float32{true: 0, false: .22}[b])
			c.Icon("x", bx, by, 9, map[bool]gfx.RGB{true: pure, false: White}[b], 1)
		}
	}
	rows := (len(is.Cfg.Themes) + 1 + cols - 1) / cols
	y += float32(rows)*(themeH+themeCap+themeGap) - themeGap
	if sw.naming >= 0 && sw.naming < len(is.Cfg.Themes) { // nazwa nowego motywu
		y += 12
		sw.card(c, x, y, w, 50)
		f := sw.focus == &sw.tname
		cy := y + 25
		sw.zone(x+12, cy-16, w-24, 32, "swtname", 0)
		if f {
			c.Rect(x+11, cy-17, w-22, 34, 9, blue, .8)
			c.Rect(x+12.5, cy-15.5, w-25, 31, 8, SwBg(), 1)
		}
		c.Rect(x+12, cy-16, w-24, 32, 8, White, .08)
		c.Icon("pencil", x+30, cy, 14, gray, 1)
		sw.textField(c, &sw.tname, x+46, cy, w-70, Tr("Name of the theme, then Enter"), f)
		y += 50
	}
	if m := is.themeMsg; m != "" {
		c.Text(x+4, y+22, m, 12, gfx.Reg, 0, gray, 1)
		y += 22
	}
	for _, ln := range gfx.Wrap(Tr("A theme sets the background, accent, font and cover art. Export saves your themes to a file you can import on another computer."), 11.5, gfx.Reg, w-8, 3) {
		c.Text(x+4, y+24, ln, 11.5, gfx.Reg, 0, gray, 1)
		y += 15
	}
	return y + 12
}

const (
	themeW, themeH = 118, 74
	themeCap       = 28 // podpis pod kartą
	themeGap       = 14
)

func themeCols(w float32) int { return max(1, int((w+themeGap)/(themeW+themeGap))) }

func themePos(x, y float32, cols, k int) (float32, float32) {
	return x + float32(k%cols)*(themeW+themeGap), y + float32(k/cols)*(themeH+themeCap+themeGap)
}

func (sw *setWin) row(c *gfx.Canvas, r *srow, x, y, w, h float32) {
	idx := len(sw.rows)
	sw.rows = append(sw.rows, *r)
	arg := idx << 4
	R, cy := x+w-14, y+h/2
	al := float32(1)
	if r.dim {
		al = .45
	}
	switch r.kind {
	case rToggle, rRadio, rPick:
		if sw.zone(x, y, w, h, "swrow", arg) {
			c.Rect(x+3, y+3, w-6, h-6, 8, White, .05)
		}
	}
	if r.kind == rField {
		f := sw.focus == r.ed
		hot := sw.zone(x+12, cy-16, w-24, 32, "swrow", arg)
		if f {
			c.Rect(x+11, cy-17, w-22, 34, 9, blue, .8)
			c.Rect(x+12.5, cy-15.5, w-25, 31, 8, SwBg(), 1)
		}
		c.Rect(x+12, cy-16, w-24, 32, 8, White, map[bool]float32{true: .1, false: .07}[hot || f])
		ic := "search"
		if r.icon != "" {
			ic = r.icon
		}
		c.Icon(ic, x+30, cy, 15, gray, 1)
		sw.textField(c, r.ed, x+46, cy, w-70, r.val, f)
		return
	}
	tx := x + 14
	if r.icon != "" {
		c.Icon(r.icon, x+27, cy, 18, White, al*.85)
		tx = x + 46
	}
	tw := R - ctrlW(r, w) - 14 - tx
	if r.title != "" {
		if r.desc != "" {
			c.Text(tx, y+23.5, gfx.Ellipsis(r.title, 13.5, gfx.Reg, tw), 13.5, gfx.Reg, 0, White, al)
			dc := gray
			if r.warn {
				dc = red
			}
			c.Text(tx, y+41, gfx.Ellipsis(r.desc, 11.5, gfx.Reg, tw), 11.5, gfx.Reg, 0, dc, al)
		} else {
			c.Text(tx, cy+4.8, gfx.Ellipsis(r.title, 13.5, gfx.Reg, tw), 13.5, gfx.Reg, 0, White, al)
		}
	}
	switch r.kind {
	case rToggle:
		ca := c.Alpha
		c.Alpha *= al
		sw.is.toggleAt(c, R-18, cy, r.on)
		c.Alpha = ca
	case rRadio, rPick:
		if r.on {
			c.Icon("check", R-9, cy, 17, blue, 1)
		} else if r.kind == rPick {
			c.Icon("fwd", R-8, cy, 13, gray, 1)
		}
	case rChoice:
		tot := ctrlW(r, w)
		sx := R - tot
		c.Rect(sx, cy-14, tot, 28, 8, White, .08)
		for i, o := range r.opts {
			ow := segW(o)
			hot := sw.zone(sx, cy-14, ow, 28, "swrow", arg|i)
			if i == r.sel {
				if SwLight() {
					c.Rect(sx+2, cy-12, ow-4, 24, 6.5, pure, 1)
				} else {
					c.Rect(sx+2, cy-12, ow-4, 24, 6.5, White, .22)
				}
			} else if hot {
				c.Rect(sx+2, cy-12, ow-4, 24, 6.5, White, .07)
			}
			c.Text(sx+ow/2, cy+4.4, o, 12.5, gfx.Semi, .5, White, map[bool]float32{true: 1, false: .7}[i == r.sel])
			sx += ow
		}
	case rSlider:
		X, W := R-64-200, float32(200)
		sw.rows[idx].tx, sw.rows[idx].tw = X, W
		th := float32(4)
		if sw.zone(X-10, y, W+20, h, "swrow", arg) || sw.drag == idx+1 {
			th = 6
		}
		ca := c.Alpha
		c.Alpha *= al
		f := gfx.Clamp01(r.f)
		c.Rect(X, cy-th/2, W, th, th/2, White, .2)
		if r.mid {
			a, b := min(f, .5), max(f, .5)
			c.Rect(X+W*a, cy-th/2, W*(b-a), th, th/2, blue, 1)
		} else if f > 0 {
			c.Rect(X, cy-th/2, max(th, W*f), th, th/2, blue, 1)
		}
		c.Circle(X+W*f, cy, 8.5, gfx.RGB{}, .25)
		c.Circle(X+W*f, cy, 7.5, knob, 1)
		c.Alpha = ca
		c.Text(R, cy+4.6, r.val, 12.5, gfx.Reg, 1, gray, al)
	case rStep:
		for k, ic := range []string{"minus", "plus"} {
			bx := R - 132 + float32(k)*104
			a := float32(.1)
			if sw.zone(bx, cy-14, 28, 28, "swrow", arg|(k+1)) {
				a = .18
			}
			c.Circle(bx+14, cy, 14, White, a)
			c.Icon(ic, bx+14, cy, 14, White, al)
		}
		c.Text(R-66, cy+4.8, r.val, 13.5, gfx.Semi, .5, White, al)
	case rButton:
		bw := btnW(r.val)
		hot := sw.zone(R-bw, cy-14, bw, 28, "swrow", arg)
		if r.accent {
			c.Rect(R-bw, cy-14, bw, 28, 14, orange, map[bool]float32{true: 1, false: .92}[hot])
			c.Text(R-bw/2, cy+4.4, r.val, 12.5, gfx.Semi, .5, onAcc, 1)
			break
		}
		c.Rect(R-bw, cy-14, bw, 28, 14, White, map[bool]float32{true: .17, false: .1}[hot])
		c.Text(R-bw/2, cy+4.4, r.val, 12.5, gfx.Semi, .5, White, 1)
	case rColors:
		for i, hx := range r.colors {
			cx := R - float32(len(r.colors)-i)*28 + 14
			hot := sw.zone(cx-14, cy-14, 28, 28, "swrow", arg|i)
			if strings.EqualFold(hx, r.val) {
				c.Ring(cx, cy, 12, 2, 1, White, .95)
			} else if hot {
				c.Ring(cx, cy, 12, 1.6, 1, White, .4)
			}
			c.Circle(cx, cy, 9, White, .28)
			if r.colors[0] == accentColors[0] && i == 0 { // domyślny akcent: kilka kolorów naraz
				for j, q := range []gfx.RGB{{R: 48, G: 209, B: 88}, {R: 10, G: 132, B: 255}, {R: 255, G: 69, B: 58}, {R: 255, G: 159, B: 10}} {
					if themed {
						q = orange
					}
					c.Pie(cx, cy, 8.4, float32(j)/4, float32(j+1)/4, q)
				}
				continue
			}
			col, _ := parseHex(hx)
			c.Circle(cx, cy, 8.4, col, 1)
		}
	case rKey:
		bw := btnW(r.val)
		bx := R - bw
		if r.on && !r.accent { // kasowanie skrótu
			bx -= 32
			hot := sw.zone(R-28, cy-14, 28, 28, "swrow", arg|1)
			c.Circle(R-14, cy, 13, White, map[bool]float32{true: .16, false: .07}[hot])
			c.Icon("x", R-14, cy, 10, White, .8)
		}
		hot := sw.zone(bx, cy-14, bw, 28, "swrow", arg)
		if r.accent { // nagrywanie
			c.Rect(bx, cy-14, bw, 28, 8, blue, 1)
			c.Text(bx+bw/2, cy+4.4, r.val, 12.5, gfx.Semi, .5, onBlue, 1)
			break
		}
		c.Rect(bx, cy-14, bw, 28, 8, White, map[bool]float32{true: .16, false: .09}[hot])
		c.Text(bx+bw/2, cy+4.4, r.val, 12.5, gfx.Semi, .5, White, map[bool]float32{true: 1, false: .55}[r.on])
	case rIcons:
		for i, ic := range r.opts {
			cx := R - float32(len(r.opts)-i)*30 + 15
			hot := sw.zone(cx-14, cy-14, 28, 28, "swrow", arg|i)
			switch {
			case i == r.sel:
				c.Circle(cx, cy, 14, White, .16)
			case hot:
				c.Circle(cx, cy, 14, White, .08)
			}
			c.Icon(ic, cx, cy, 16, White, map[bool]float32{true: 1, false: .6}[i == r.sel || hot])
		}
	case rInfo:
		c.Text(R, cy+4.6, gfx.Ellipsis(r.val, 13, gfx.Reg, w*.55), 13, gfx.Reg, 1, gray, 1)
	case rTab:
		for k, b := range []struct {
			ic string
			ok bool
		}{{"up", r.up}, {"down", r.dn}} {
			bx := R - 106 + float32(k)*30
			a := float32(.2)
			if b.ok {
				a = .75
				if sw.zone(bx-14, cy-14, 28, 28, "swrow", arg|(k+1)) {
					c.Circle(bx, cy, 14, White, .12)
					a = 1
				}
			}
			c.Icon(b.ic, bx, cy, 14, White, a)
		}
		sw.zone(R-44, y, 44, h, "swrow", arg|3)
		sw.is.toggleAt(c, R-18, cy, r.on)
	}
}

// textField: tekst pola z kursorem albo podpowiedź, gdy puste.
func (sw *setWin) textField(c *gfx.Canvas, e *editor, x, cy, w float32, hint string, focus bool) {
	if len(e.txt) == 0 {
		c.Text(x, cy+4.6, gfx.Ellipsis(hint, 13, gfx.Reg, w), 13, gfx.Reg, 0, gray, 1)
		if focus {
			c.Rect(x, cy-8, 1.5, 16, .7, blue, 1)
		}
		return
	}
	// przewijamy tak, żeby kursor był widoczny
	e.from = min(e.from, e.cur)
	for e.from < e.cur && gfx.Measure(string(e.txt[e.from:e.cur]), 13, gfx.Reg) > w-4 {
		e.from++
	}
	vis := string(e.txt[e.from:])
	if e.all && focus {
		c.Rect(x-2, cy-10, min(gfx.Measure(vis, 13, gfx.Reg), w)+4, 20, 4, blue, .35)
	}
	c.Text(x, cy+4.6, gfx.Ellipsis(vis, 13, gfx.Reg, w), 13, gfx.Reg, 0, White, 1)
	if focus && !e.all {
		c.Rect(x+gfx.Measure(string(e.txt[e.from:e.cur]), 13, gfx.Reg), cy-8, 1.5, 16, .7, blue, 1)
	}
}
