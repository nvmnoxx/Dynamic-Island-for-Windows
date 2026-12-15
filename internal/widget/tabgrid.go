package widget

// Zakładki w oknie ustawień: kafelki z małym podglądem każdej strony wyspy. Górny rząd to strony włączone,
// w kolejności, w jakiej są na wyspie; dolny to dostępne. Kafelek przeciąga się między nimi i w obrębie
// górnego rzędu (zmiana kolejności). Przycisk na kafelku robi to samo jednym kliknięciem.

import (
	"slices"

	"wyspa/internal/gfx"
)

const (
	tileW, tileH = 116, 74 // podgląd strony
	tileCap      = 26      // podpis pod podglądem
	tileGap      = 14
)

// tileRect: kafelek narysowany w ostatniej klatce (do upuszczania).
type tileRect struct {
	id         int
	on         bool
	x, y, w, h float32
}

// tabDrag: przeciągany kafelek.
type tabDrag struct {
	id       int
	on       bool
	x0, y0   float32 // miejsce wciśnięcia
	dx, dy   float32 // przesunięcie kursora względem rogu kafelka
	active   bool    // kursor odjechał dość daleko: to przeciąganie, nie kliknięcie
	insertAt int     // miejsce wstawienia wśród włączonych (-1: do dostępnych)
}

// moveTab przenosi stronę id: na pozycję at wśród włączonych albo (at < 0) do dostępnych.
func (is *Island) moveTab(id, at int) {
	var on, off []tabItem
	for _, t := range is.Cfg.Tabs {
		if t.ID == id {
			continue
		}
		if t.On {
			on = append(on, t)
		} else {
			off = append(off, t)
		}
	}
	if at < 0 {
		off = append([]tabItem{{id, false}}, off...)
	} else {
		on = slices.Insert(on, min(at, len(on)), tabItem{id, true})
	}
	is.Cfg.Tabs = append(on, off...)
	if !is.tabOn(is.Cfg.Page) && is.Cfg.Page != PgSettings {
		is.Cfg.Page = is.homeTab()
	}
	is.p.Save()
}

// tabsGrid rysuje oba rzędy kafelków i zwraca y pod nimi. W trakcie przeciągania kafelek znika ze swojego
// miejsca w górnym rzędzie, a w miejscu, gdzie wpadnie, jest puste, podświetlone pole.
func (sw *setWin) tabsGrid(c *gfx.Canvas, x, y, w float32) float32 {
	is := sw.is
	sw.tiles = sw.tiles[:0]
	d := &sw.tdrag
	dragging := d.active && d.id >= 0
	var on, off []int
	for _, t := range is.Cfg.Tabs {
		switch {
		case dragging && t.ID == d.id && t.On:
		case t.On:
			on = append(on, t.ID)
		default:
			off = append(off, t.ID)
		}
	}
	cols := max(1, int((w-28+tileGap)/(tileW+tileGap)))
	sw.cols = cols
	grid := func(title string, list []int, enabled bool, empty string) {
		c.Text(x+4, y+13, title, 12.5, gfx.Semi, 0, gray, 1)
		y += 22
		n := len(list)
		slot := -1
		if dragging && enabled && d.insertAt >= 0 {
			slot = min(d.insertAt, n)
			n++
		}
		rows := max(1, (n+cols-1)/cols)
		h := float32(rows)*(tileH+tileCap+tileGap) - tileGap + 28
		sw.card(c, x, y, w, h)
		area := tileRect{-1, enabled, x, y + sw.dy, w, h}
		if enabled {
			sw.onArea = area
		} else {
			sw.offArea = area
		}
		if dragging && (enabled && d.insertAt >= 0 || !enabled && d.insertAt == -1) {
			c.Rect(x, y, w, h, 12, blue, .07)
		}
		if n == 0 {
			c.Text(x+w/2, y+h/2+4.5, empty, 12.5, gfx.Reg, .5, gray, 1)
		}
		k := 0
		for _, id := range list {
			if k == slot {
				sw.slotMark(c, x, y, cols, k)
				k++
			}
			tx, ty := tilePos(x, y, cols, k)
			sw.tile(c, id, enabled, tx, ty, dragging && d.id == id)
			k++
		}
		if slot >= 0 && k == slot {
			sw.slotMark(c, x, y, cols, k)
		}
		y += h + 10
	}
	grid(Tr("On, in this order"), on, true, Tr("Drag tabs here to show them on the island"))
	grid(Tr("Available"), off, false, Tr("All tabs are on. Drag a tab here to hide it."))
	return y
}

// tilePos: róg k-tego kafelka w rzędzie zaczynającym się w (x, y).
func tilePos(x, y float32, cols, k int) (float32, float32) {
	return x + 14 + float32(k%cols)*(tileW+tileGap), y + 14 + float32(k/cols)*(tileH+tileCap+tileGap)
}

// slotMark: puste pole tam, gdzie wpadnie upuszczany kafelek.
func (sw *setWin) slotMark(c *gfx.Canvas, x, y float32, cols, k int) {
	tx, ty := tilePos(x, y, cols, k)
	c.Rect(tx-1, ty-1, tileW+2, tileH+2, 13, blue, .9)
	c.Rect(tx+1, ty+1, tileW-2, tileH-2, 11, SwBg(), 1)
	c.Rect(tx+1, ty+1, tileW-2, tileH-2, 11, blue, .12)
}

// tile: jeden kafelek; strefa „swtile” do przeciągania, „swtilebtn” dodaje albo chowa stronę.
func (sw *setWin) tile(c *gfx.Canvas, id int, on bool, x, y float32, ghost bool) {
	sw.tiles = append(sw.tiles, tileRect{id, on, x, y + sw.dy, tileW, tileH + tileCap})
	hot := sw.zone(x, y, tileW, tileH+tileCap, "swtile", id) && !sw.tdrag.active
	al := c.Alpha
	if ghost {
		c.Alpha *= .3
	}
	if hot {
		c.Rect(x-1, y-1, tileW+2, tileH+2, 13, White, .3)
	} else {
		c.Rect(x-1, y-1, tileW+2, tileH+2, 13, White, .1)
	}
	tabPreview(c, id, x, y, tileW, tileH)
	c.Text(x+2, y+tileH+18, gfx.Ellipsis(Tr(tabNames[id]), 12.5, gfx.Reg, tileW-4), 12.5, gfx.Reg, 0, White, .92)
	if hot && !ghost {
		bx, by := x+tileW-13, y+13
		ic := map[bool]string{true: "minus", false: "plus"}[on]
		b := sw.zone(bx-11, by-11, 22, 22, "swtilebtn", id)
		c.Circle(bx, by, 10, map[bool]gfx.RGB{true: blue, false: SwBg()}[b], 1)
		c.Circle(bx, by, 10, White, map[bool]float32{true: 0, false: .2}[b])
		c.Icon(ic, bx, by, 11, map[bool]gfx.RGB{true: onBlue, false: White}[b], 1)
	}
	c.Alpha = al
}

// dragTile: kafelek pod kursorem w trakcie przeciągania (rysowany na końcu, nad wszystkim).
func (sw *setWin) dragTile(c *gfx.Canvas) {
	d := &sw.tdrag
	if !d.active || d.id < 0 {
		return
	}
	x, y := sw.mx-d.dx, sw.my-d.dy
	c.Rect(x-2, y+4, tileW+4, tileH+4, 15, gfx.RGB{}, .3)
	c.Rect(x-1, y-1, tileW+2, tileH+2, 13, blue, 1)
	tabPreview(c, d.id, x, y, tileW, tileH)
}

// dropOn: czy kursor jest nad rzędem włączonych (true) albo dostępnych (false).
func (sw *setWin) dropOn(enabled bool) bool {
	a := sw.offArea
	if enabled {
		a = sw.onArea
	}
	return sw.mx >= a.x-10 && sw.mx < a.x+a.w+10 && sw.my >= a.y-24 && sw.my < a.y+a.h+10
}

// dragMove: gdzie wpadnie kafelek. Miejsce w górnym rzędzie liczy się z położenia środka kafelka
// względem siatki, więc nie skacze, gdy pozostałe kafelki robią miejsce.
func (sw *setWin) dragMove() {
	d := &sw.tdrag
	d.insertAt = -2 // nigdzie: kafelek wraca na swoje miejsce
	switch {
	case sw.dropOn(true):
		a := sw.onArea
		cx, cy := sw.mx-d.dx+tileW/2, sw.my-d.dy+tileH/2
		col := min(max(int((cx-a.x-14+tileGap/2)/(tileW+tileGap)), 0), sw.cols-1)
		row := max(int((cy-a.y-14+tileGap/2)/(tileH+tileCap+tileGap)), 0)
		n := 0
		for _, t := range sw.is.Cfg.Tabs {
			if t.On && t.ID != d.id {
				n++
			}
		}
		d.insertAt = min(row*sw.cols+col, n)
	case sw.dropOn(false):
		d.insertAt = -1
	}
}

// dragDrop kończy przeciąganie.
func (sw *setWin) dragDrop() {
	d := &sw.tdrag
	if d.active && d.insertAt >= -1 {
		at := d.insertAt
		sw.is.moveTab(d.id, at)
	}
	sw.tdrag = tabDrag{id: -1}
}

// tabPreview: mały, uproszczony obraz strony wyspy w jej kolorach.
func tabPreview(c *gfx.Canvas, id int, x, y, w, h float32) {
	c.GradRect(x, y, w, h, 12, grad0, grad1, gradDir, 1)
	if lum(bgCol) < .55 {
		c.Rect(x, y, w, h, 12, White, .03)
	}
	acc := orange
	line := func(lx, ly, lw float32, a float32) { c.Rect(lx, ly, lw, 4, 2, White, a) }
	switch id {
	case PgMedia:
		c.Rect(x+12, y+12, 26, 26, 6, blend(acc, pure, .3), 1)
		c.Rect(x+12, y+25, 26, 13, 0, blend(acc, gfx.RGB{}, .4), 1)
		c.Rect(x+12, y+32, 26, 6, 6, blend(acc, gfx.RGB{}, .4), 1)
		line(x+46, y+16, 42, .9)
		line(x+46, y+26, 28, .45)
		c.Rect(x+12, y+47, w-24, 3, 1.5, White, .2)
		c.Rect(x+12, y+47, (w-24)*.4, 3, 1.5, White, .9)
		c.Icon("prev", x+w/2-22, y+61, 10, White, .8)
		c.Icon("pause", x+w/2, y+61, 12, White, 1)
		c.Icon("next", x+w/2+22, y+61, 10, White, .8)
	case PgTimer:
		for i := 0; i < 11; i++ {
			a := float32(.9)
			if i > 5 {
				a = .25
			}
			c.Rect(x+12+float32(i)*5.5, y+14, 2, 16, 1, acc, a)
		}
		c.Text(x+w-12, y+56, "5:00", 22, gfx.Semi, 1, acc, 1)
		c.Rect(x+12, y+43, 38, 16, 8, acc, .25)
	case PgStop:
		c.Text(x+12, y+42, "01:06", 22, gfx.Semi, 0, White, 1)
		c.Circle(x+28, y+58, 8, White, .15)
		c.Icon("flag", x+28, y+58, 9, White, 1)
		c.Circle(x+50, y+58, 8, red, .3)
		c.Icon("pause", x+50, y+58, 8, red, 1)
	case pgAlarm:
		for i, t := range []string{"07:00", "08:30"} {
			ry := y + 14 + float32(i)*26
			c.Text(x+12, ry+15, t, 15, gfx.Semi, 0, White, map[bool]float32{true: 1, false: .5}[i == 0])
			on := i == 0
			tx := x + w - 32
			c.Rect(tx, ry+3, 20, 12, 6, map[bool]gfx.RGB{true: green, false: White}[on], map[bool]float32{true: 1, false: .2}[on])
			c.Circle(tx+map[bool]float32{true: 14, false: 6}[on], ry+9, 4.5, pure, 1)
		}
	case pgNotif:
		for i := 0; i < 2; i++ {
			ry := y + 12 + float32(i)*28
			c.Rect(x+10, ry, w-20, 23, 8, White, .08)
			c.Circle(x+21, ry+11.5, 6, []gfx.RGB{blue, green}[i], 1)
			line(x+32, ry+6, 40, .9)
			line(x+32, ry+14, 60, .4)
		}
	case pgWater:
		gx, gy := x+18, y+14
		c.Rect(gx, gy, 26, 44, 6, White, .12)
		c.Rect(gx, gy+18, 26, 26, 6, blend(acc, blue, .7), 1)
		c.Text(x+54, y+36, "1.2 L", 15, gfx.Semi, 0, White, 1)
		line(x+54, y+44, 36, .35)
	case pgTodo:
		for i := 0; i < 3; i++ {
			ry := y + 16 + float32(i)*17
			if i == 0 {
				c.Circle(x+18, ry+2, 5, green, 1)
				c.Icon("check", x+18, ry+2, 6, onGreen, 1)
				line(x+30, ry, 46, .35)
				continue
			}
			c.Ring(x+18, ry+2, 5, 1.5, 1, White, .6)
			line(x+30, ry, []float32{0, 60, 38}[i], .85)
		}
	case pgWeather:
		c.Icon("sun", x+24, y+24, 20, acc, 1)
		c.Text(x+42, y+32, "21°", 18, gfx.Semi, 0, White, 1)
		pts := []float32{.4, .55, .7, .62, .8, .66, .5}
		for i := 0; i+1 < len(pts); i++ {
			x1 := x + 12 + float32(i)*(w-24)/6
			c.Rect(x1, y+h-12-pts[i]*20, (w-24)/6, 2, 1, acc, .9)
		}
	case pgClip:
		for i := 0; i < 3; i++ {
			ry := y + 10 + float32(i)*20
			c.Rect(x+10, ry, w-20, 16, 6, White, .08)
			c.Icon("clip", x+19, ry+8, 9, White, .6)
			line(x+28, ry+6, []float32{60, 44, 52}[i], .7)
		}
	case pgCal:
		c.Text(x+12, y+30, "18 min", 15, gfx.Semi, 0, White, 1)
		for i := 0; i < 2; i++ {
			ry := y + 38 + float32(i)*16
			c.Rect(x+10, ry, w-20, 13, 5, White, .08)
			c.Rect(x+14, ry+4.5, 3, 4, 1, red, 1)
			line(x+22, ry+4.5, []float32{56, 40}[i], .7)
		}
	case pgWorld: // dwie tarcze: dzień i noc
		for i, cx := range []float32{x + 32, x + w - 32} {
			cy := y + 32
			face, ink := pure, gfx.RGB{R: 20, G: 20, B: 20} // szarości bez odcienia: inny akcent barwi resztę
			if i == 1 {
				face, ink = gfx.RGB{R: 44, G: 44, B: 44}, pure
			}
			c.Circle(cx, cy, 18, face, 1)
			for k := 0; k < 4; k++ {
				dx, dy := []float32{0, 1, 0, -1}[k], []float32{-1, 0, 1, 0}[k]
				c.Line(cx+dx*15, cy+dy*15, cx+dx*12, cy+dy*12, 1.4, ink, .8)
			}
			hx, hy := []float32{6, -5}[i], []float32{-6, 4}[i]
			c.Line(cx, cy, cx+hx, cy+hy, 2.2, ink, 1)
			c.Line(cx, cy, cx+[]float32{-3, 9}[i], cy-12, 1.6, ink, 1)
			c.Line(cx, cy, cx+[]float32{11, 2}[i], cy+[]float32{6, -12}[i], .8, acc, 1)
			c.Circle(cx, cy, 1.8, acc, 1)
			line(cx-14, y+h-12, 28, .55)
		}
	case pgHabit: // karta nawyku: siatka dni i przycisk
		col := habitPalette[1]
		c.Rect(x+8, y+8, w-16, h-16, 9, blend(col, bgCol, .78), 1)
		c.Icon("habit", x+18, y+18, 9, col, 1)
		line(x+27, y+16, 34, .8)
		for r := 0; r < 3; r++ {
			for k := 0; k < 9; k++ {
				a := float32(.22)
				if (r*9+k*5)%4 != 0 {
					a = .55 + .45*float32((r+k)%3)/2
				}
				c.Rect(x+16+float32(k)*9.4, y+27+float32(r)*8.6, 7, 7, 2, col, a)
			}
		}
		c.Rect(x+16, y+h-18, w-32, 8, 4, col, .3)
	case pgFood: // suma kalorii i dwa posiłki
		c.Text(x+12, y+28, "600", 18, gfx.Semi, 0, White, 1)
		c.Text(x+50, y+28, "kcal", 10, gfx.Semi, 0, White, .5)
		c.Rect(x+12, y+34, 46, 3, 1.5, green, .25)
		c.Rect(x+12, y+34, 20, 3, 1.5, green, 1)
		for i := 0; i < 2; i++ {
			ry := y + 44 + float32(i)*14
			c.Rect(x+10, ry, w-20, 11, 4, White, .08)
			line(x+15, ry+3.5, []float32{48, 36}[i], .7)
			if i == 0 {
				c.Circle(x+w-16, ry+5.5, 3.5, green, 1)
			} else {
				c.Ring(x+w-16, ry+5.5, 3.2, 1, 1, White, .6)
			}
		}
	case pgPerf: // obciążenie z wykresem
		c.Text(x+12, y+30, "27%", 18, gfx.Semi, 0, White, 1)
		line(x+w-44, y+18, 32, .45)
		line(x+w-36, y+26, 24, .45)
		c.Spark(x+10, y+38, w-20, 26, []float32{.3, .42, .35, .5, .44, .62, .4, .55, .7, .52, .6}, 11, blue, 1)
	case pgShelf:
		cols := []gfx.RGB{{R: 90, G: 200, B: 250}, {R: 255, G: 204, B: 0}, {R: 191, G: 90, B: 242}}
		if themed { // inny akcent barwi wszystko
			cols = []gfx.RGB{blend(acc, pure, .35), acc, blend(acc, gfx.RGB{}, .3)}
		}
		for i := 0; i < 3; i++ {
			fx := x + 14 + float32(i)*32
			c.Rect(fx, y+16, 24, 24, 6, cols[i], 1)
			line(fx, y+48, 24, .6)
		}
	}
}
