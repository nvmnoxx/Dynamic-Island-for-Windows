package widget

// Rysowanie wyspy i jej widoków.

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"wyspa/internal/gfx"
)

var (
	White  = gfx.RGB{R: 255, G: 255, B: 255}
	gray   = gfx.RGB{R: 152, G: 152, B: 160}
	orange = gfx.RGB{R: 255, G: 159, B: 10}
	green  = gfx.RGB{R: 48, G: 209, B: 88}
	red    = gfx.RGB{R: 255, G: 69, B: 58}
)

const (
	seekX = 60
	seekW = pageW - 120
)

// bounds zwraca prostokąt klatki w pikselach; x względem środka ekranu.
func (is *Island) Bounds(s float32) (x, y, w, h int) {
	m := float32(2)
	if is.glow.v > .5 {
		m = 31 // miejsce na cień
	}
	m = max(m, is.ear()+2) // „uszy” wycięcia wystają w bok
	l := -is.W.v/2 - m
	r := is.W.v/2 + m
	if is.bub.v > 1 {
		r += is.bubGap() + 2 + is.bubH()
	}
	t := max(is.Y.v-m, 0)
	if is.nt.v > 0 { // wycięcie sięga górnej krawędzi
		t = 0
	}
	b := max(is.Y.v+is.H.v+m, 1)
	x = int(math.Floor(float64(l * s)))
	y = int(math.Floor(float64(t * s)))
	w = int(math.Ceil(float64(r*s))) - x
	h = int(math.Ceil(float64(b*s))) - y
	return x, y, max(w, 1), max(h, 1)
}

// bubH to wysokość osobnego kółka; nie rośnie razem z rozwijaną wyspą.
func (is *Island) bubH() float32 { return min(is.H.v, 38) }

func smin(a, b, k float32) float32 {
	h := max(k-abs(a-b), 0) / k
	return min(a, b) - h*h*k/4
}

func (is *Island) Draw(c *gfx.Canvas, px, py int) {
	s := c.S
	W, H := is.W.v*s, is.H.v*s
	cx, cy := -float32(px), is.Y.v*s+H/2-float32(py)
	R := min(is.r.v*s, W/2, H/2)
	b := is.bub.v / 100
	BH := is.bubH() * s
	br := BH / 2 * (.55 + .45*b) * gfx.Clamp01(b*4)
	if is.bub.To == 0 {
		br *= gfx.Clamp01(b * 1.4)
	}
	bcx := cx + W/2 - BH/2 + (is.bubGap()*s+BH)*b
	bcy := is.Y.v*s + BH/2 - float32(py)
	bhy := br                         // połowa wysokości kółka
	ear, eb := float32(0), float32(0) // „uszy” wycięcia i kółka
	if n := gfx.Clamp01(is.nt.v / 100); n > 0 {
		// wycięcie zaczyna się ponad ekranem, więc widać tylko zaokrąglone dolne rogi;
		// przy zmianie stylu górna krawędź płynnie odjeżdża w górę albo wraca
		Y := is.Y.v * s
		top := Y + (min(Y, 0)-R-2-Y)*n
		H = Y + H - top
		cy = top + H/2 - float32(py)
		// kółko drugiej czynności też zwisa z krawędzi
		it, ib := Y+BH/2-br, Y+BH/2+br
		btop, bbot := it+(min(Y, 0)-br-2-it)*n, ib+(Y+2*br-ib)*n
		bhy = (bbot - btop) / 2
		bcy = btop + bhy - float32(py)
		// „uszy” rosną dopiero, gdy wycięcie wysunie się zza krawędzi, i tylko wtedy, gdy jej dotyka
		ear = min(is.ear()*s, max(Y+is.H.v*s, 0)/2, max(-top, 0))
		eb = min(ear, br/2, max(-btop, 0))
	}
	k := (20*(1-gfx.Clamp01(b))*gfx.Clamp01(b*4)*(1-gfx.Clamp01(is.glow.v/40)) + 3) * s
	gl := gfx.Clamp01(is.glow.v / 100)
	is.Cfg.Look.Apply()
	gfx.AnimNow = is.Now
	op := is.Cfg.Look.Opacity
	br2, bg, bb := float32(bgCol.R)/255, float32(bgCol.G)/255, float32(bgCol.B)/255
	gx0, gy0 := cx-W/2, cy-H/2 // gradient liczony względem bieżącego kształtu wyspy
	sh := 24 * s
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			i := y*c.W + x
			fx, fy := float32(x)+.5, float32(y)+.5
			d := gfx.SDRound(fx-cx, fy-cy, W/2, H/2, R)
			if b > .01 {
				d = smin(d, gfx.SDRound(fx-bcx, fy-bcy, br, bhy, br), k)
			}
			if ear > 0 {
				d = min(d, earDist(abs(fx-cx)-W/2-ear, fy+float32(py)-ear, ear))
			}
			if b > .01 && eb > .5 {
				d = min(d, earDist(abs(fx-bcx)-br-eb, fy+float32(py)-eb, eb))
			}
			cov := gfx.Clamp01(.5 - d)
			c.Mask[i] = uint8(cov*255 + .5)
			if gradDir != gfx.GradOff && cov > 0 {
				g := gfx.Mix(grad0, grad1, gfx.GradAt(gradDir, (fx-gx0)/W, (fy-gy0)/H))
				br2, bg, bb = float32(g.R)/255, float32(g.G)/255, float32(g.B)/255
			}
			o := i * 4
			a := cov * op
			if gl > 0 && cov < 1 {
				if dd := gfx.SDRound(fx-cx, fy-cy-5*s, W/2, H/2, R); dd < sh {
					q := 1 - max(dd, 0)/sh
					a += (1 - cov) * q * q * .34 * gl
				}
			}
			if c.Back != nil && cov > 0 && op < 1 {
				B, G, R := c.Back.At(c.Sx+x, c.Sy+y)
				k, q := cov*op*255, cov*(1-op)
				c.Pix[o], c.Pix[o+1], c.Pix[o+2], c.Pix[o+3] = uint8(bb*k+B*q+.5), uint8(bg*k+G*q+.5), uint8(br2*k+R*q+.5), uint8(min(a+q, 1)*255+.5)
				continue
			}
			k := cov * op * 255
			c.Pix[o], c.Pix[o+1], c.Pix[o+2], c.Pix[o+3] = uint8(bb*k+.5), uint8(bg*k+.5), uint8(br2*k+.5), uint8(a*255+.5)
		}
	}

	is.zones = is.zones[:0]
	is.drawArtGlow(c, px, py)
	// zmiana strony na stronę: zamiast przenikania strony przesuwają się w bok (drawBodies)
	slide := is.oldKey.Kind == VPage && is.Key.Kind == VPage
	if is.fade < .1 && is.oldKey != is.Key && !slide {
		is.addZones = false
		c.Alpha = 1 - is.fade/.1
		is.view(c, is.oldKey, px, py)
	}
	is.addZones = true
	c.Alpha = gfx.Clamp01((is.fade - .07) / .17)
	if !(is.Key.Kind == VPage || is.oldKey.Kind < VPage) {
		c.Alpha = gfx.Clamp01((is.fade - .12) / .16)
	}
	if slide {
		c.Alpha = 1
	}
	is.view(c, is.Key, px, py)
}

// earDist: odległość od wklęsłego „ucha” o promieniu e; x, y liczone od środka jego łuku,
// który leży o e w bok od wycięcia i o e poniżej krawędzi ekranu.
func earDist(x, y, e float32) float32 {
	if x > 1 || y > 1 {
		return max(x, y)
	}
	return max(max(x, y), e-float32(math.Hypot(float64(x), float64(y))))
}

func (is *Island) origin(c *gfx.Canvas, x, y float32, px, py int) {
	is.bx, is.by = x, y
	c.Ox = x*c.S - float32(px)
	c.Oy = y*c.S - float32(py)
}

func (is *Island) zone(x, y, w, h float32, id string, arg int) bool {
	if !is.addZones {
		return false
	}
	z := zone{x + is.bx, y + is.by, w, h, id, arg}
	is.zones = append(is.zones, z)
	return is.Hover && is.mx >= z.x && is.mx < z.x+z.w && is.my >= z.y && is.my < z.y+z.h
}

func (is *Island) view(c *gfx.Canvas, k ViewKey, px, py int) {
	switch k.Kind {
	case vIdle:
		is.origin(c, -is.W.v/2, is.Y.v, px, py)
		is.drawIdle(c)
	case vCompact:
		is.origin(c, -is.W.v/2, is.Y.v, px, py)
		is.drawCompact(c, int(k.Sub))
	case vMini:
		is.origin(c, -is.W.v/2, is.Y.v, px, py)
		is.drawMini(c, int(k.Sub))
	case VPage:
		is.drawPage(c, int(k.Sub), px, py)
	case vBanner:
		is.origin(c, -pageW/2, is.Y.v, px, py)
		if n := is.bannerOf(k.Sub); n != nil {
			is.drawBanner(c, n)
		}
	case vRing:
		is.origin(c, -pageW/2, is.Y.v, px, py)
		is.drawRing(c)
	case vHud:
		is.origin(c, -is.W.v/2, is.Y.v, px, py)
		is.drawHud(c)
	}
}

func (is *Island) drawIdle(c *gfx.Canvas) {
	w, cy := is.W.v, is.bubH()/2
	is.zone(0, 0, w, is.H.v, "expand", 0)
	p := gfx.Clamp01(is.peek.v / 100)
	n := is.badge()
	if is.Cfg.NoClock { // zegar ukryty w ustawieniach
		p = 0
	}
	if n > 0 {
		c.Icon("bell", w-34, cy, 14, White, .85)
		c.Text(w-23, cy+4.4, strconv.Itoa(min(n, 99)), 12, gfx.Semi, 0, White, .85)
		if p > 0 {
			c.Text(18, cy+5, is.clock(), 14, gfx.Semi, 0, White, p)
		}
	} else if p > 0 {
		c.Text(w/2, cy+5, is.clock(), 14, gfx.Semi, .5, White, p)
	}
}

func (is *Island) drawBars(c *gfx.Canvas, x, cy, h float32, col gfx.RGB, alpha float32) {
	for i, v := range is.bars {
		bh := max(3, h*v)
		c.Rect(x+float32(i)*4.4, cy-bh/2, 2.8, bh, 1.4, col, alpha)
	}
}

func (is *Island) drawArt(c *gfx.Canvas, x, y, sz, r float32) {
	m := is.media
	if is.Cfg.Look.Round {
		r = sz / 2
	}
	if m != nil && m.Art != nil {
		c.Image(m.Art, x, y, sz, r, 1)
		return
	}
	c.Rect(x, y, sz, sz, r, placeH, 1)
	c.Icon("note", x+sz/2, y+sz/2, sz*.56, White, .8)
}

func (is *Island) drawVolIcon(c *gfx.Canvas, cx, cy, sz float32) {
	if is.vol == 0 {
		c.Icon("mute", cx, cy, sz, White, .9)
	} else {
		c.Icon("vol", cx, cy, sz, White, .9)
	}
}

func (is *Island) accent() gfx.RGB {
	if themed {
		return orange
	}
	if is.media != nil && is.media.Art != nil {
		return is.media.Art.Accent
	}
	return gfx.RGB{R: 235, G: 235, B: 245}
}

func (is *Island) drawCompact(c *gfx.Canvas, act int) {
	w, h := is.W.v, is.bubH()
	cy := h / 2
	is.zone(0, 0, w, h, "expand", 0)
	switch act {
	case actMedia:
		// napisy: zamiast okładki i tytułu bieżąca linijka tekstu (tło w kolorze okładki: drawArtGlow)
		if t, ok := is.lyricNow(); ok && is.Now >= is.volUntil {
			tw := w - 18 - 44
			al := gfx.Clamp01(float32(is.Now-is.lyr.lineAt) / 220)
			c.Text(18+tw/2, cy+4.8, gfx.Ellipsis(t, 13.5, gfx.Bold, tw), 13.5, gfx.Bold, .5, White, al)
			is.drawBars(c, w-34, cy, 17, is.accent(), 1)
			break
		}
		sz := h - 12
		is.drawArt(c, 7, 6, sz, 6)
		if is.Now < is.volUntil {
			v := max(is.vol, 0)
			is.drawVolIcon(c, sz+25, cy, 16)
			x, bw := sz+41, w-sz-41-52
			if bw > 8 {
				c.Rect(x, cy-3, bw, 6, 3, White, .22)
				if v > 0 {
					c.Rect(x, cy-3, max(6, bw*v), 6, 3, White, 1)
				}
				c.Text(w-15, cy+4.6, fmt.Sprintf("%d%%", int(v*100+.5)), 12.5, gfx.Semi, 1, White, 1)
			}
			break
		}
		is.drawBars(c, w-34, cy, 17, is.accent(), 1)
		if p := gfx.Clamp01(is.peek.v/100*1.6 - .6); p > 0 {
			c.Text(sz+17, cy+4.6, gfx.Ellipsis(is.mediaLine(), 13, gfx.Semi, w-sz-17-44), 13, gfx.Semi, 0, White, p)
		}
	case actTimer:
		is.drawTimerDot(c, 8+(h-14)/2, cy, (h-14)/2-1)
		col := orange
		if !is.Cfg.Timer.running() {
			col = gray
		}
		c.Text(w-15, cy+5, fmtLeft(is.Cfg.Timer.left(is.Now)), 14, gfx.Semi, 1, col, 1)
	case actStop:
		c.Icon("stoper", 20, cy, 18, orange, 1)
		c.Text(w-15, cy+5, fmtClock(is.Cfg.Stop.total(is.Now)/1000), 14, gfx.Semi, 1, orange, 1)
	}
	if _, b := is.activities(); is.bub.v > 30 && b != actNone {
		bx := w + is.bubGap() + h/2
		if is.zone(w+is.bubGap(), 0, h, h, "bubble", b) {
			c.Circle(bx, cy, h/2, White, .12)
		}
		a := c.Alpha
		c.Alpha *= gfx.Clamp01(is.bub.v/60 - .5)
		if b == actTimer {
			is.drawTimerDot(c, bx, cy, h/2-7)
		} else {
			c.Icon("stoper", bx, cy, 19, orange, 1)
		}
		c.Alpha = a
	}
}

func (is *Island) timerFrac() float32 {
	t := &is.Cfg.Timer
	if t.Total <= 0 {
		return 0
	}
	return gfx.Clamp01(float32(t.left(is.Now)) / float32(t.Total))
}

func (is *Island) drawTimerDot(c *gfx.Canvas, cx, cy, r float32) {
	col := orange
	if !is.Cfg.Timer.running() {
		col = gray
	}
	c.Ring(cx, cy, r, 2.6, 1, col, .28)
	c.Ring(cx, cy, r, 2.6, is.timerFrac(), col, 1)
	if is.Cfg.Timer.running() {
		c.Circle(cx, cy, 1.7, col, 1)
	} else {
		c.Icon("pause", cx, cy, r*1.1, col, 1)
	}
}

// --- przyciski ---

func (is *Island) round(c *gfx.Canvas, cx, cy, r float32, ic string, isz float32, bg, fg gfx.RGB, ba float32, id string, arg int) {
	if is.zone(cx-r, cy-r, 2*r, 2*r, id, arg) {
		ba = min(1, ba+.12)
		if is.down == id && is.downArg == arg {
			r *= .93
		}
	}
	if ba > 0 {
		c.Circle(cx, cy, r, bg, ba)
	}
	c.Icon(ic, cx, cy, isz, fg, 1)
}

func (is *Island) pill(c *gfx.Canvas, x, y, w, h float32, t string, bg, fg gfx.RGB, ba float32, id string, arg int) {
	if is.zone(x, y, w, h, id, arg) {
		ba = min(1, ba+.1)
	}
	c.Rect(x, y, w, h, h/2, bg, ba)
	c.Text(x+w/2, y+h/2+4.6, gfx.Ellipsis(t, 13, gfx.Semi, w-14), 13, gfx.Semi, .5, fg, 1)
}

// --- strony ---

func (is *Island) pageH(p int) float32 {
	switch p {
	case PgMedia:
		if is.media == nil {
			return 144
		}
		return 204
	case pgAlarm:
		switch n := len(is.Cfg.Alarms); {
		case is.aed > 0:
			return 250
		case n == 0:
			return 168
		default:
			return 46 + float32(min(n, alarmRows))*52 + 50
		}
	case PgTimer:
		if is.Cfg.Timer.active() {
			return 180
		}
		return 212
	case PgStop:
		return 172
	case pgTodo:
		return is.todoPageH()
	case pgClip:
		return is.clipPageH()
	case pgCal:
		return is.calPageH()
	case pgShelf:
		return is.shelfPageH()
	case pgWorld:
		return is.worldPageH()
	case pgHabit:
		return is.habitPageH()
	case pgFood:
		return is.foodPageH()
	case pgPerf:
		return is.perfPageH()
	case pgWater:
		return is.waterPageH()
	case pgWeather:
		return is.weatherPageH()
	case PgSettings:
		if is.setTab == tabGeneral {
			return 254
		}
		if is.setTab == 1 {
			return maxPageH
		}
		if is.setTab == tabUpdates {
			return is.updPageH()
		}
		if is.setTab == 2 {
			if is.discordLinked() {
				return 276
			}
			return 394
		}
		return 443
	case pgNotif:
		if n := len(is.Notifs); n > 0 {
			return 46 + is.muteH() + float32(min(n, 3))*58 + 50
		}
		return 168 + is.muteH()
	}
	return 188
}

// Rozwinięta wyspa: na górze bateria, data i godzina, pod nimi strona, na dole pasek stron: ikony
// (zawsze widoczne) albo kropki, które wysuwają się po najechaniu na dół wyspy (Ustawienia → Wygląd).
const (
	navIcons = 46 // dół strony z ikonami stron
	navH     = 34 // dół strony z kreską i kropkami stron
	navPad   = 16 // dół strony bez nawigacji
	hdrMax   = 21 // pasek na górze w stylu Wyspa (w stylu Notch niższy)
)

// head: wysokość paska na górze i linia bazowa zegara. Odstęp zegara od górnej krawędzi jest taki sam
// jak od treści pod nim (treść zaczyna się 20 pod paskiem, patrz bodyY). W stylu Notch górą wyspy jest
// krawędź ekranu, więc oba odstępy są mniejsze. Bez zegara i bez baterii pasek znika.
func (is *Island) head() (h, base float32) {
	if is.Cfg.NoClock && !is.batt.Ok {
		return 0, 0
	}
	n := gfx.Clamp01(is.nt.v / 100)
	return hdrMax - 10*n, 25 - 5*n
}

func (is *Island) hdr() float32 { h, _ := is.head(); return h }

// pageTop: gdzie bez paska na górze zaczyna się widoczna treść strony.
func (is *Island) pageTop(p int) float32 {
	switch p {
	case PgTimer:
		if !is.Cfg.Timer.active() {
			return 24 // liczby nad podziałką
		}
	case PgStop:
		return 28 // przyciski obok czasu
	case pgAlarm:
		return 18
	case PgSettings:
		return 14 // zakładki ustawień
	case pgTodo, pgClip, pgCal, pgShelf:
		return 16
	case pgWeather:
		return 14
	}
	return 20
}

// bodyY: przesunięcie treści strony pod paskiem na górze; każda strona zaczyna się 20 pod paskiem.
func (is *Island) bodyY(p int) float32 {
	h := is.hdr()
	if h == 0 {
		return 0
	}
	return h + 20 - is.pageTop(p)
}

// navBottom: wysokość dołu strony pod treścią: ikony, kreska z kropkami albo sam margines.
func (is *Island) navBottom() float32 {
	switch is.navStyle() {
	case navDotsStyle:
		return navH
	case navNone:
		return navPad
	}
	return navIcons
}

// fullH: wysokość rozwiniętej strony. pageH liczy treść razem z dawnym dolnym paskiem (50),
// więc treść kończy się na pageH-50; pod nią ikony stron, kropki albo mały margines.
func (is *Island) fullH(p int) float32 {
	return is.bodyY(p) + is.pageH(p) - 50 + is.navBottom()
}

// maxFullH: najwyższa możliwa strona (z ikonami na dole), do dopasowania wielkości do ekranu.
const maxFullH = hdrMax + 6 + maxPageH - 50 + navIcons

// pageWidth: szerokość strony; strona muzyki z napisami jest szersza o kolumnę z tekstem.
func (is *Island) pageWidth(p int) float32 {
	switch {
	case p == PgMedia && is.lyricsShown():
		return pageW + lyrW
	case p == pgShelf:
		return is.shelfWidth()
	case p == pgCal:
		return is.calWidth()
	case p == pgClip:
		return clipW
	case p == pgTodo:
		return todoW
	case p == pgWater:
		return waterW
	case p == pgWeather:
		return is.weatherWidth()
	case p == pgWorld:
		return worldW
	case p == pgHabit:
		return habitW
	case p == pgFood:
		return foodW
	case p == pgPerf:
		return perfW
	}
	return pageW
}

// pageSpan: szerokość, na której układa się treść. Strona muzyki rośnie i maleje razem z wyspą
// (włączanie napisów), więc jej lewa część przesuwa się razem z lewą krawędzią.
func (is *Island) pageSpan(p int) float32 {
	if p != PgMedia {
		return is.pageWidth(p)
	}
	return min(max(is.W.v, pageW), pageW+lyrW)
}

// pageLeft: lewa krawędź bieżącej strony (x względem środka ekranu).
func (is *Island) pageLeft() float32 { return -is.pageSpan(is.Cfg.Page) / 2 }

func (is *Island) drawPage(c *gfx.Canvas, p int, px, py int) {
	W, H := is.pageSpan(p), is.fullH(p)
	is.origin(c, -W/2, is.Y.v, px, py)
	is.zone(0, 0, W, H, "page", 0)
	is.drawHeader(c, W)
	// treść kończy się nad paskiem stron: przy zmianie wysokości i przesuwaniu stron pasek nigdy
	// nie wchodzi na przyciski (7 px zapasu, tyle wystaje podświetlenie przycisku pod koniec treści).
	// Granica idzie za animowaną wysokością wyspy (is.H.v), a nie za wysokością strony docelowej:
	// inaczej przy przejściu na niższą stronę od razu skakała w górę i ucinała odjeżdżającą stronę
	// wysoko nad paskiem, zanim wyspa zdążyła się zmniejszyć.
	if row := int((is.H.v-is.navBottom()+7)*c.S + c.Oy); row < c.H {
		c.ClipEnd = max(row, 0)*c.W + 1 // +1: zero znaczyłoby „bez przycięcia”
	}
	// za datą i godziną treść stron nie jest widoczna, a po bokach łagodnie wraca: przy przesuwaniu stron
	// napisy w linii zegara (np. „Pliki”, „Usuń wszystko”) gasną, zamiast nachodzić na godzinę
	if x0, x1, ok := is.headerSpan(W); ok {
		_, base := is.head()
		c.Hole(x0-6, base-16, x1+6, base+6, 22, func() { is.drawBodies(c, p, px, py) })
	} else {
		is.drawBodies(c, p, px, py)
	}
	c.ClipEnd = 0
	// pasek stron stoi przy dolnej krawędzi wyspy, także gdy wyspa zmienia wysokość
	is.origin(c, -W/2, is.Y.v, px, py)
	switch is.navStyle() {
	case navDotsStyle:
		is.drawNav(c, p, W, is.H.v-navH/2)
	case navIconsStyle:
		is.drawNavIcons(c, p, W, is.H.v-navIcons/2)
	}
}

// drawBodies rysuje treść strony p. W trakcie zmiany strony treści przesuwają się w bok w kolejności
// ikon: dalsza strona wjeżdża z prawej, wcześniejsza z lewej, a strony pośrednie przelatują szybko.
// Pasek na górze i ikony stron stoją w miejscu. Kliknąć można tylko stronę docelową.
func (is *Island) drawBodies(c *gfx.Canvas, p int, px, py int) {
	nav, pos := is.navPages(), is.slide.v/100
	at := -1
	for k, q := range nav {
		if q == p {
			at = k
		}
	}
	if at < 0 || abs(pos-float32(at)) < .002 {
		is.drawBody(c, p, 0, px, py)
		return
	}
	zones := is.addZones
	for _, b := range is.slideBodies(nav, pos) {
		is.addZones = zones && b.k == at
		is.drawBody(c, nav[b.k], b.off, px, py)
	}
	is.addZones = zones
}

type slideBody struct {
	k   int     // numer strony w kolejności ikon
	off float32 // przesunięcie środka strony w bok
}

// slideBodies: strony widoczne w położeniu pos (najwyżej dwie sąsiednie) i ich przesunięcia.
// Odstęp liczony z szerokości obu stron i wyspy, więc szersza strona (np. pogoda) nie nachodzi
// na węższą (ustawienia) i na końcu przejścia cała znika za krawędzią wyspy.
func (is *Island) slideBodies(nav []int, pos float32) []slideBody {
	k0 := int(math.Floor(float64(pos)))
	w := func(k int) float32 {
		if k < 0 || k >= len(nav) {
			return 0
		}
		return is.pageSpan(nav[k])
	}
	a, b, W := w(k0), w(k0+1), is.W.v
	step := max(a+b, a+W, b+W)/2 + 40
	var out []slideBody
	for k := k0; k <= k0+1; k++ {
		d := float32(k) - pos
		if k < 0 || k >= len(nav) || abs(d) >= 1 {
			continue
		}
		out = append(out, slideBody{k, d * step})
	}
	return out
}

// drawBody: treść jednej strony przesunięta w bok o off.
func (is *Island) drawBody(c *gfx.Canvas, q int, off float32, px, py int) {
	W := is.pageSpan(q)
	is.origin(c, off-W/2, is.Y.v+is.bodyY(q), px, py)
	switch q {
	case PgMedia:
		is.pageMedia(c)
	case PgTimer:
		is.pageTimer(c)
	case PgStop:
		is.pageStop(c)
	case pgAlarm:
		is.pageAlarm(c)
	case pgNotif:
		is.pageNotif(c)
	case PgSettings:
		is.pageSettings(c)
	case pgTodo:
		is.pageTodo(c)
	case pgClip:
		is.pageClip(c)
	case pgCal:
		is.pageCalendar(c)
	case pgShelf:
		is.pageShelf(c)
	case pgWater:
		is.pageWater(c)
	case pgWeather:
		is.pageWeather(c)
	case pgWorld:
		is.pageWorld(c)
	case pgHabit:
		is.pageHabits(c)
	case pgFood:
		is.pageFood(c)
	case pgPerf:
		is.pagePerf(c)
	}
}

// near: jak bardzo strona q jest na miejscu (1 = widać tylko ją, 0 = nie widać jej wcale).
func (is *Island) near(q int) float32 {
	if is.Key.Kind != VPage {
		return 0
	}
	for k, x := range is.navPages() {
		if x == q {
			return gfx.Clamp01(1 - abs(float32(k)-is.slide.v/100))
		}
	}
	if is.Cfg.Page == q {
		return 1
	}
	return 0
}

// drawHeader: na środku u góry bateria (tylko gdy komputer ją ma), data i godzina (chyba że zegar jest ukryty).
// headerParts: wymiary bloku na górze (bateria, data, godzina).
func (is *Island) headerParts() (d, t string, bw, dw, tw float32) {
	const gap = 6
	if !is.Cfg.NoClock {
		d, t = longDate(is.t), is.clock()
		dw, tw = gfx.Measure(d, 12.5, gfx.Semi)+gap, gfx.Measure(t, 13, gfx.Bold)
	}
	if is.batt.Ok {
		bw = 15
		if t != "" {
			bw = 22
		}
	}
	return
}

// headerSpan: gdzie w poziomie stoi blok z datą i godziną (false: nie ma go).
func (is *Island) headerSpan(W float32) (x0, x1 float32, ok bool) {
	if h, _ := is.head(); h == 0 {
		return 0, 0, false
	}
	_, _, bw, dw, tw := is.headerParts()
	if bw+dw+tw == 0 {
		return 0, 0, false
	}
	return W/2 - (bw+dw+tw)/2, W/2 + (bw+dw+tw)/2, true
}

func (is *Island) drawHeader(c *gfx.Canvas, W float32) {
	h, y := is.head()
	if h == 0 {
		return
	}
	d, t, bw, dw, tw := is.headerParts()
	x := W/2 - (bw+dw+tw)/2
	if is.batt.Ok {
		is.drawBattery(c, x+7, y-4.4, 6.5)
	}
	if t != "" {
		c.Text(x+bw, y, d, 12.5, gfx.Semi, 0, White, .92)
		c.Text(x+bw+dw, y, t, 13, gfx.Bold, 0, White, 1)
	}
}

// drawBattery: pierścień naładowania baterii; przy ładowaniu z błyskawicą w środku.
func (is *Island) drawBattery(c *gfx.Canvas, cx, cy, r float32) {
	b := is.batt
	col := green
	if b.Pct <= .15 && !b.Charging {
		col = red
	}
	c.Ring(cx, cy, r, 2.3, 1, White, .16)
	c.Ring(cx, cy, r, 2.3, max(b.Pct, .02), col, 1)
	if b.Charging {
		c.Icon("bolt", cx, cy, r*1.25, col, 1)
	}
}

// navPos: położenie podświetlenia na pasku stron (numer w kolejności ikon, ułamkowy w trakcie przesuwania),
// żeby tło aktywnej ikony i długa kropka jechały razem z treścią zamiast przeskakiwać na koniec.
func (is *Island) navPos(nav []int) float32 {
	return max(0, min(is.slide.v/100, float32(len(nav)-1)))
}

// drawNav: kropki stron, zawsze widoczne. Bieżąca strona to kreska; kliknięcie kropki przełącza stronę. Kropka minutnika, stopera i alarmu świeci, gdy coś działa,
// a powiadomień, gdy są nowe. Kreska przesuwa się płynnie razem z treścią (navPos).
func (is *Island) drawNav(c *gfx.Canvas, p int, W, cy float32) {
	nav := is.navPages()
	const dot, line, gap = 6, 20, 7
	pos := is.navPos(nav)
	total := float32(len(nav)-1)*(dot+gap) + line
	x := W/2 - total/2
	for k, i := range nav {
		f := gfx.Clamp01(1 - abs(float32(k)-pos)) // jak bardzo ta kropka jest teraz kreską
		w := dot + (line-dot)*f
		on := is.zone(x-gap/2, cy-12, w+gap, 24, "nav", i)
		col, al := White, .32+.68*f
		if on {
			al = max(al, .7)
		}
		if i != p && ((i == PgTimer && is.Cfg.Timer.active()) || (i == PgStop && is.Cfg.Stop.running()) || (i == pgAlarm && is.alarmOn())) {
			col, al = orange, max(al, .9)
		}
		if i == pgNotif && i != p && is.unseen() > 0 {
			col, al = red, 1
		}
		c.Rect(x, cy-dot/2, w, dot, dot/2, col, al)
		x += w + gap
	}
}

// drawNavIcons: ikony stron na dole wyspy, zawsze widoczne. Ikona minutnika, stopera i alarmu świeci,
// gdy coś działa, a przy powiadomieniach czerwona kropka mówi o nowych. Tło bieżącej ikony jedzie
// razem z treścią (navPos).
func (is *Island) drawNavIcons(c *gfx.Canvas, p int, W, cy float32) {
	nav := is.navPages()
	const step = 32
	x0 := W/2 - float32(len(nav)-1)*step/2
	pos := is.navPos(nav)
	c.Circle(x0+pos*step, cy, 15, White, .16)
	for k, i := range nav {
		ic := tabIcons[i]
		cx := x0 + float32(k)*step
		hot := is.zone(cx-16, cy-17, step, 34, "nav", i)
		f := gfx.Clamp01(1 - abs(float32(k)-pos))
		if hot && i != p {
			c.Circle(cx, cy, 15, White, .08*(1-f))
		}
		col, al := White, .55+.45*f
		if hot {
			al = 1
		}
		if (i == PgTimer && is.Cfg.Timer.active()) || (i == PgStop && is.Cfg.Stop.running()) || (i == pgAlarm && is.alarmOn()) {
			col = orange
		}
		if i == pgNotif && is.Quiet() {
			ic = "belloff"
		}
		c.Icon(ic, cx, cy, 17, col, al)
		if i == pgNotif && i != p && is.unseen() > 0 {
			c.Circle(cx+7, cy-7, 3.4, red, 1)
		}
	}
}

// drawArtGlow: przy włączonych napisach tło strony muzyki przechodzi u dołu w kolor okładki.
// glowTarget: ile koloru okładki ma być w tle: strona muzyki z napisami (także gdy odjeżdża w bok)
// albo mała wyspa z bieżącą linijką tekstu.
func (is *Island) glowTarget() float32 {
	m := is.media
	if m == nil || m.Art == nil || !is.lyricsShown() {
		return 0
	}
	switch k := is.Key; {
	case k.Kind == VPage:
		return is.near(PgMedia)
	case k == ViewKey{vCompact, actMedia}:
		if _, ok := is.lyricNow(); ok && is.Now >= is.volUntil {
			return 1
		}
	}
	return 0
}

// drawArtGlow: jedno tło w kolorze okładki pod wszystkimi widokami, na całą bieżącą (animowaną)
// wielkość wyspy razem z „uszami” wycięcia. Dzięki temu przy zwijaniu, rozwijaniu i przesuwaniu stron
// nie zostają czarne pasy ani krawędzie. Rozjaśnia się w rytm basu: kolor idzie w stronę żywego
// koloru okładki. Niska wyspa (mała, z linijką tekstu) jest zabarwiona mocniej także u góry.
func (is *Island) drawArtGlow(c *gfx.Canvas, px, py int) {
	g, m := gfx.Clamp01(is.ArtA.v/100), is.media
	if g <= 0 || m == nil || m.Art == nil {
		return
	}
	b := gfx.Clamp01(is.Bass)
	col := blend(artGlow(m.Art.Accent, bgCol), m.Art.Accent, .7*b)
	tall := gfx.Clamp01((is.H.v - 40) / 80) // 0 = mała wyspa, 1 = rozwinięta strona
	a0 := (.35+.1*b)*(1-tall) + .12*b*tall
	a1 := 1*(1-tall) + (.8+.2*b)*tall
	e := is.ear() + 2
	is.origin(c, -is.W.v/2, is.Y.v, px, py)
	al := c.Alpha
	c.Alpha = 1
	c.Vgrad(-e, 0, is.W.v+2*e, max(is.H.v, 1)+2, col, a0*g, a1*g)
	c.Alpha = al
}

// artGlow: kolor okładki przyciemniony (na ciemnej wyspie) albo rozjaśniony (na jasnej),
// tak żeby tekst na nim był dalej czytelny.
func artGlow(acc, bg gfx.RGB) gfx.RGB {
	if lum(bg) > .55 {
		return blend(acc, gfx.RGB{R: 255, G: 255, B: 255}, .5)
	}
	r, g, b := float32(acc.R), float32(acc.G), float32(acc.B)
	if l := lum(acc); l > .36 {
		k := .36 / l
		r, g, b = r*k, g*k, b*k
	}
	mean := (r + g + b) / 3 // trochę żywszy kolor
	sat := func(v float32) uint8 { return uint8(min(max(mean+(v-mean)*1.5, 0), 255)) }
	return gfx.RGB{R: sat(r), G: sat(g), B: sat(b)}
}

// maxNavIcons: tyle ikon stron mieści się na dole wyspy; przy większej liczbie stron ikony zamieniają się w kropki.
const maxNavIcons = 9

// navStyle: styl nawigacji, który naprawdę widać. Ikony przy więcej niż 9 stronach wychodziłyby poza wyspę,
// więc wtedy są kropki (ustawienie zostaje i wraca, gdy stron znów będzie mniej).
func (is *Island) navStyle() int {
	if s := is.Cfg.Look.Nav; s != navIconsStyle || len(is.navPages()) <= maxNavIcons {
		return s
	}
	return navDotsStyle
}

// navPages: strony w kolejności kropek (widoczne zakładki i na końcu ustawienia).
func (is *Island) navPages() []int { return append(is.visibleTabs(), PgSettings) }

// navAt: miejsce bieżącej strony w kolejności stron na dole wyspy.
func (is *Island) navAt() (int, []int) {
	nav := is.navPages()
	for k, i := range nav {
		if i == is.Cfg.Page {
			return k, nav
		}
	}
	return 0, nav
}

// navStep przechodzi na sąsiednią stronę (kółko myszy).
func (is *Island) navStep(d int) {
	at, nav := is.navAt()
	if k := min(max(at+d, 0), len(nav)-1); nav[k] != is.Cfg.Page {
		is.openPage(nav[k])
		is.p.Save()
	}
}

func (is *Island) alarmOn() bool {
	for _, a := range is.Cfg.Alarms {
		if a.On || a.Snooze > 0 {
			return true
		}
	}
	return false
}

func (is *Island) pageMedia(c *gfx.Canvas) {
	m := is.media
	if m == nil {
		c.Rect(20, 22, 56, 56, 13, White, .08)
		c.Icon("note", 48, 50, 28, White, .5)
		c.Text(92, 46, Tr("Nothing playing"), 15, gfx.Semi, 0, White, 1)
		c.Text(92, 66, Tr("Play music in any app"), 12.5, gfx.Reg, 0, gray, 1)
		return
	}
	is.drawArt(c, 20, 20, 60, 13)
	if is.zone(20, 20, 60, 60, "app", 0) {
		r := float32(13)
		if is.Cfg.Look.Round {
			r = 30
		}
		c.Rect(20, 20, 60, 60, r, pure, .14)
	}
	tw := float32(titleW)
	ty := float32(45)
	if m.Artist == "" {
		ty = 54
	}
	is.drawTitle(c, ty, m.Title)
	if is.Now < is.hintTill {
		c.Text(94, 65, gfx.Ellipsis(is.hint, 12, gfx.Reg, tw), 12, gfx.Reg, 0, orange, 1)
	} else {
		c.Text(94, 65, gfx.Ellipsis(m.Artist, 13.5, gfx.Reg, tw), 13.5, gfx.Reg, 0, gray, 1)
	}
	is.drawBars(c, pageW-42, 50, 22, is.accent(), 1)

	// oś czasu; przy kręceniu kółkiem nad nią na chwilę zastępuje ją suwak głośności
	is.zone(14, 84, pageW-28, 34, "tlarea", 0)
	mix, al := gfx.Clamp01(is.volMix.v/100), c.Alpha
	if mix < 1 {
		c.Alpha = al * gfx.Clamp01(1-mix*1.6)
		is.drawTimeline(c, m, mix < .3 && is.Now >= is.volUntil)
	}
	if mix > 0 {
		c.Alpha = al * gfx.Clamp01(mix*1.6-.6)
		th := float32(6)
		if is.Now < is.volUntil && is.zone(seekX-6, 88, seekW+12, 26, "vol", 0) || is.dragging && is.dragVol {
			th = 8
		}
		v := max(is.vol, 0)
		is.drawVolIcon(c, seekX-22, 101, 18)
		c.Rect(seekX, 101-th/2, seekW, th, th/2, White, .2)
		if v > 0 {
			c.Rect(seekX, 101-th/2, max(th, seekW*v), th, th/2, White, .95)
		}
		c.Text(seekX+seekW+10, 105.4, fmt.Sprintf("%d%%", int(v*100+.5)), 12, gfx.Semi, 0, White, 1)
	}
	c.Alpha = al
	// skąd gra muzyka: w lustrzanym miejscu przycisku napisów po drugiej stronie sterowania
	c.Text(pageW/2+128, 142.5, gfx.Ellipsis(m.AppName, 12, gfx.Reg, 76), 12, gfx.Reg, .5, gray, 1)
	// napisy: włączone mają jasne tło przycisku
	ba := float32(0)
	if is.Cfg.Lyrics {
		ba = .16
	}
	is.round(c, pageW/2-128, 138, 17, "lyrics", 21, White, White, ba, "lyrics", 0)
	btn := func(cx, r float32, ic string, sz float32, id string, on bool) {
		if !on {
			c.Icon(ic, cx, 138, sz, White, .25)
			return
		}
		is.round(c, cx, 138, r, ic, sz, White, White, 0, id, 0)
	}
	btn(pageW/2-64, 20, "prev", 27, "prev", m.CanPrev)
	if m.Playing {
		btn(pageW/2, 23, "pause", 32, "toggle", true)
	} else {
		btn(pageW/2, 23, "play", 32, "toggle", true)
	}
	btn(pageW/2+64, 20, "next", 27, "next", m.CanNext)
	// kolumna z napisami pojawia się, gdy wyspa rozsunie się na tyle, żeby ją zmieścić
	if f := gfx.Clamp01((is.pageSpan(PgMedia) - pageW - lyrW*.4) / (lyrW * .5)); is.lyricsShown() && f > 0 {
		c.Alpha = al * f
		is.drawLyrics(c)
		c.Alpha = al
	}
}

func (is *Island) drawTimeline(c *gfx.Canvas, m *Media, live bool) {
	if m.Dur <= 0 {
		c.Text(pageW/2, 105, Tr("This player doesn't share track time"), 11.5, gfx.Reg, .5, gray, 1)
		return
	}
	pos := m.pos(is.Now)
	f := float32(pos) / float32(m.Dur)
	drag := is.dragging && !is.dragVol
	if drag {
		f = is.dragPos
		pos = int64(f * float32(m.Dur))
	}
	th := float32(5)
	if live && m.CanSeek && is.zone(seekX-6, 90, seekW+12, 22, "seek", 0) || drag {
		th = 8
	}
	progress(c, seekX, 101, seekW, th, f, White)
	if !m.NoTime {
		c.Text(seekX-10, 105, fmtClock(pos/1000), 11.5, gfx.Reg, 1, gray, 1)
		c.Text(seekX+seekW+10, 105, "-"+fmtClock((m.Dur-pos)/1000), 11.5, gfx.Reg, 0, gray, 1)
	}
}

// progress: pasek postępu. W stylu Nothing to rząd kropek: przebyta część w kolorze akcentu.
func progress(c *gfx.Canvas, x, cy, w, th, f float32, col gfx.RGB) {
	if gfx.Family == gfx.FamNothing {
		step := max(th+3, 7)
		n := int(w/step) + 1
		step = w / float32(n-1)
		r := max(th/2, 2.2)
		for i := 0; i < n; i++ {
			if float32(i)*step <= w*f+.5 {
				c.Circle(x+float32(i)*step, cy, r, orange, 1)
			} else {
				c.Circle(x+float32(i)*step, cy, r*.8, White, .22)
			}
		}
		return
	}
	c.Rect(x, cy-th/2, w, th, th/2, col, .2)
	c.Rect(x, cy-th/2, max(th, w*f), th, th/2, col, .92)
}

func (is *Island) adjustRow(c *gfx.Canvas, y float32, id string) {
	w := float32(pageW-40-3*8) / 4
	for i, q := range []struct {
		t string
		s int
	}{{"−1:00", -60}, {"−0:10", -10}, {"+0:10", 10}, {"+1:00", 60}} {
		is.pill(c, 20+float32(i)*(w+8), y, w, 28, q.t, White, White, .14, id, q.s)
	}
}

func (is *Island) pageTimer(c *gfx.Canvas) {
	t := &is.Cfg.Timer
	if !t.active() {
		is.pageTimerSet(c)
		return
	}
	col := orange
	if !t.running() {
		col = gray
	}
	left := t.left(is.Now)
	c.Ring(52, 50, 27, 5, 1, col, .25)
	c.Ring(52, 50, 27, 5, is.timerFrac(), col, 1)
	c.Icon("timer", 52, 50, 22, col, 1)
	sz := float32(38)
	if left >= 3600000 {
		sz = 31
	}
	c.Text(96, 56, fmtLeft(left), sz, gfx.Semi, 0, col, 1)
	if t.running() {
		c.Text(97, 78, Tr("ends at ")+is.t.Add(dur(left)).Format("15:04"), 12.5, gfx.Reg, 0, gray, 1)
		is.round(c, pageW-106, 50, 24, "pause", 22, orange, orange, .22, "ttoggle", 0)
	} else {
		c.Text(97, 78, Tr("paused"), 12.5, gfx.Reg, 0, gray, 1)
		is.round(c, pageW-106, 50, 24, "play", 21, orange, orange, .22, "ttoggle", 0)
	}
	is.round(c, pageW-46, 50, 24, "x", 20, White, White, .16, "tstop", 0)
	is.adjustRow(c, 98, "tadd")
}

func (is *Island) toggleAt(c *gfx.Canvas, cx, cy float32, on bool) {
	if on {
		c.Rect(cx-18, cy-10.5, 36, 21, 10.5, green, 1)
		c.Circle(cx+7.5, cy, 8.7, knob, 1)
	} else {
		c.Rect(cx-18, cy-10.5, 36, 21, 10.5, White, .2)
		c.Circle(cx-7.5, cy, 8.7, pure, .9)
	}
}

func (is *Island) pageSettings(c *gfx.Canvas) {
	is.tabs(c)
	if is.setTab == tabGeneral {
		is.pageGeneral(c)
		return
	}
	if is.setTab == 1 {
		is.pageLook(c)
		return
	}
	if is.setTab == 2 {
		is.pageDiscord(c)
		return
	}
	if is.setTab == tabUpdates {
		is.pageUpdates(c)
		return
	}
	y := float32(52)
	for _, o := range []struct {
		v    int
		t, d string
	}{
		{visAuto, Tr("Automatic"), Tr("Hides when a window is maximized")},
		{visAlways, Tr("Always visible"), Tr("Even when nothing is happening")},
		{visActive, Tr("When active"), Tr("Stays on during music, timer or stopwatch")},
		{visHidden, Tr("Fully hidden"), Tr("Slides out when you point at the top edge")},
	} {
		on := is.Cfg.Vis == o.v
		hot := is.zone(14, y, pageW-28, 40, "vis", o.v)
		if on {
			c.Rect(14, y, pageW-28, 40, 14, White, .12)
		} else if hot {
			c.Rect(14, y, pageW-28, 40, 14, White, .06)
		}
		c.Text(26, y+17, o.t, 13, gfx.Semi, 0, White, 1)
		c.Text(26, y+32, o.d, 11.5, gfx.Reg, 0, gray, 1)
		if on {
			c.Circle(pageW-34, y+20, 10, green, 1)
			c.Icon("check", pageW-34, y+20, 13, onGreen, 1)
		} else {
			c.Ring(pageW-34, y+20, 9, 1.6, 1, White, .3)
		}
		y += 42
	}
	y += 6
	for _, o := range []struct {
		arg int
		t   string
		on  bool
	}{
		{4, Tr("Notification sound"), !is.Cfg.NoSound},
		{0, Tr("Expand on hover"), is.Cfg.HoverOpen},
		{1, Tr("Show in full screen too"), is.Cfg.Full},
		{2, Tr("Scroll wheel changes system volume"), is.Cfg.SysVol},
		{3, Tr("Start with Windows"), is.autoOn},
	} {
		if is.zone(14, y, pageW-28, 29, "opt", o.arg) {
			c.Rect(14, y, pageW-28, 29, 12, White, .06)
		}
		c.Text(26, y+19, o.t, 13, gfx.Reg, 0, White, 1)
		is.toggleAt(c, pageW-40, y+14.5, o.on)
		y += 29
	}
	is.credits(c, y)
}

func (is *Island) pageStop(c *gfx.Canvas) {
	s := &is.Cfg.Stop
	tot := s.total(is.Now)
	sz := float32(42)
	if tot >= 3600000 {
		sz = 32
	}
	// stała szerokość: cyfry nie skaczą
	c.Text(22, 65, fmtStop(tot), sz, gfx.Semi, 0, White, 1)
	if s.running() {
		is.round(c, pageW-106, 50, 24, "flag", 20, White, White, .16, "slap", 0)
		is.round(c, pageW-46, 50, 24, "pause", 22, red, red, .25, "stoggle", 0)
	} else {
		if s.active() {
			is.round(c, pageW-106, 50, 24, "reset", 21, White, White, .16, "sreset", 0)
		}
		is.round(c, pageW-46, 50, 24, "play", 21, green, green, .25, "stoggle", 0)
	}
	if len(s.Laps) == 0 {
		msg := Tr("Ready to start")
		if s.running() {
			msg = Tr("Press the flag to record a lap")
		} else if s.active() {
			msg = Tr("Stopped")
		}
		c.Text(22, lapY+13, msg, 12.5, gfx.Reg, 0, gray, 1)
		return
	}
	is.zone(14, lapY-6, pageW-28, 46, "laps", 0) // kółko przewija flagi
	is.drawLaps(c)
}

func (is *Island) drawAppIcon(c *gfx.Canvas, n *Notif, x, y, sz float32) {
	if n.Icon != nil {
		c.Image(n.Icon, x, y, sz, sz*.22, 1)
		return
	}
	if n.Glyph != "" {
		c.Rect(x, y, sz, sz, sz*.3, White, .12)
		c.Icon(n.Glyph, x+sz/2, y+sz/2, sz*.56, White, 1)
		return
	}
	pal := []gfx.RGB{{R: 10, G: 132, B: 255}, {R: 94, G: 92, B: 230}, {R: 191, G: 90, B: 242}, {R: 255, G: 55, B: 95}, {R: 255, G: 159, B: 10}, {R: 48, G: 176, B: 80}, {R: 0, G: 150, B: 170}}
	k := 0
	for _, r := range n.AppName {
		k += int(r)
	}
	tile, ink := pal[k%len(pal)], pure
	if themed {
		tile, ink = orange, onAcc
	}
	c.Rect(x, y, sz, sz, sz*.3, tile, 1)
	for _, r := range n.AppName {
		c.Text(x+sz/2, y+sz*.68, string(r), sz*.5, gfx.Semi, .5, ink, 1)
		break
	}
}

// muteH to wysokość paska wyciszania na stronie powiadomień.
func (is *Island) muteH() float32 {
	h := float32(0)
	if t, _, _, _ := is.alert(); t != "" {
		h += 38
	}
	if is.Quiet() || is.muteOpen {
		h += 38
	}
	if is.muteOpen {
		h += float32((min(len(is.Cfg.Muted), 6)+2)/3)*34 + 24
	}
	return h
}

func (is *Island) drawMute(c *gfx.Canvas) {
	y := float32(46)
	if t, btn, id, hide := is.alert(); t != "" {
		c.Rect(14, y, pageW-28, 32, 16, orange, .16)
		w, x := gfx.Measure(btn, 13, gfx.Semi)+26, float32(pageW-18)
		if hide {
			a := float32(.6)
			if is.zone(pageW-46, y+2, 28, 28, "ahide", 0) {
				a = 1
			}
			c.Icon("x", pageW-32, y+16, 12, orange, a)
			x -= 32
		}
		is.pill(c, x-w, y+3, w, 26, btn, orange, onAcc, .9, id, 0)
		c.Text(28, y+20.8, gfx.Ellipsis(t, 13, gfx.Semi, x-w-28-8), 13, gfx.Semi, 0, orange, 1)
		y += 38
	}
	if is.Quiet() {
		t := Tr("Muted until you unmute")
		if u := is.Cfg.MuteUntil; u > 0 {
			d := time.UnixMilli(u)
			t = Tr("Muted until ") + d.Format("15:04")
			if d.Day() != is.t.Day() {
				t = Tr("Muted until tomorrow, ") + d.Format("15:04")
			}
		}
		c.Rect(14, y, pageW-28, 32, 16, orange, .16)
		c.Text(28, y+20.8, t, 13, gfx.Semi, 0, orange, 1)
		is.pill(c, pageW-92, y+3, 74, 26, Tr("Unmute"), orange, onAcc, .9, "mute", 3)
		y += 38
	} else if is.muteOpen {
		w := float32(pageW-36-2*6) / 3
		for i, t := range []string{Tr("For 1 hour"), Tr("Till tomorrow"), Tr("Always")} {
			is.pill(c, 18+float32(i)*(w+6), y, w, 30, t, White, White, .14, "mute", i)
		}
		y += 38
	}
	if !is.muteOpen {
		return
	}
	w := float32(pageW-36-2*6) / 3
	for i, m := range is.Cfg.Muted[:min(len(is.Cfg.Muted), 6)] {
		x, yy := 18+float32(i%3)*(w+6), y+float32(i/3)*34
		a := float32(.08)
		if is.zone(x, yy, w, 28, "munapp", i) {
			a = .16
		}
		c.Rect(x, yy, w, 28, 14, White, a)
		c.Icon("belloff", x+16, yy+14, 13, orange, 1)
		c.Text(x+27, yy+18.4, gfx.Ellipsis(m.Name, 12, gfx.Reg, w-27-22), 12, gfx.Reg, 0, White, 1)
		c.Icon("x", x+w-13, yy+14, 10, White, .6)
	}
	y += float32((min(len(is.Cfg.Muted), 6)+2)/3) * 34
	ga := float32(.6)
	if is.zone(18, y-2, pageW-36, 22, "mwin", 0) {
		ga = 1
	}
	c.Text(22, y+12, Tr("Hide Windows pop-ups: turn off only the banners  ›"), 11.5, gfx.Reg, 0, White, ga)
}

func (is *Island) pageNotif(c *gfx.Canvas) {
	head := Tr("Notifications")
	if is.muteOpen && !is.Quiet() {
		head = Tr("Mute notifications")
	}
	c.Text(22, 33, head, 14, gfx.Semi, 0, White, 1)
	mx := float32(pageW - 34)
	if len(is.Notifs) > 0 {
		mx = pageW - 106
	}
	ia := float32(.6)
	if is.zone(mx-14, 15, 28, 28, "mopen", 0) || is.muteOpen {
		c.Circle(mx, 29, 14, White, .14)
		ia = 1
	}
	c.Icon("belloff", mx, 29, 16, map[bool]gfx.RGB{true: orange, false: White}[is.Quiet()], ia)
	is.drawMute(c)
	mh := is.muteH()
	is.by += mh
	c.Oy += mh * c.S
	defer func() { is.by -= mh; c.Oy -= mh * c.S }()
	if len(is.Notifs) == 0 {
		if is.AccessBad {
			c.Text(22, 62, Tr("Windows isn't sharing notifications yet."), 12.5, gfx.Reg, 0, gray, 1)
			is.pill(c, 20, 78, pageW-40, 34, Tr("Allow in Settings"), White, White, .14, "naccess", 0)
		} else {
			c.Icon("bell", pageW/2, 68, 26, White, .35)
			c.Text(pageW/2, 104, Tr("No new notifications"), 12.5, gfx.Reg, .5, gray, 1)
		}
		return
	}
	if is.zone(pageW-84, 16-mh, 66, 26, "nclear", 0) {
		c.Rect(pageW-84, 16-mh, 66, 26, 13, White, .1)
	}
	c.Text(pageW-51, 33-mh, Tr("Clear"), 12.5, gfx.Reg, .5, gray, 1)
	for k := 0; k < 3 && k+is.scroll < len(is.Notifs); k++ {
		i := k + is.scroll
		n := is.Notifs[i]
		y := 46 + float32(k)*58
		if is.zone(12, y, pageW-24, 54, "nopen", i) {
			c.Rect(12, y, pageW-24, 54, 16, White, .08)
		}
		is.drawAppIcon(c, n, 22, y+10, 34)
		tt := n.Title
		if tt == "" {
			tt = n.AppName
		}
		ago := fmtAgo(is.Now - n.At)
		aw := gfx.Measure(ago, 11, gfx.Reg)
		c.Text(pageW-48, y+22, ago, 11, gfx.Reg, 1, gray, 1)
		c.Text(68, y+23, gfx.Ellipsis(tt, 13, gfx.Semi, pageW-48-68-aw-8), 13, gfx.Semi, 0, White, 1)
		bd := n.text()
		if bd == "" && len(n.shownMedia()) > 0 {
			bd = Tr("Picture")
		}
		if bd == "" {
			bd = n.AppName
		}
		bw := float32(pageW - 48 - 68)
		if n.Chat {
			bw -= 30
		}
		if l := gfx.Wrap(bd, 12.5, gfx.Reg, bw, 1); len(l) > 0 {
			c.Text(68, y+41, l[0], 12.5, gfx.Reg, 0, gray, 1)
		}
		if n.Chat {
			ra := float32(.6)
			if is.zone(pageW-74, y+25, 26, 26, "nreply", i) {
				c.Circle(pageW-61, y+38, 12, White, .16)
				ra = 1
			}
			c.Icon("reply", pageW-61, y+38, 14, White, ra)
		}
		aa := float32(.4)
		if is.zone(pageW-44, y+12, 30, 30, "ndel", i) {
			c.Circle(pageW-29, y+27, 12, White, .16)
			aa = 1
		}
		c.Icon("x", pageW-29, y+27, 13, White, aa)
	}
	if n := len(is.Notifs); n > 3 {
		h := float32(3*58 - 8)
		th := h * 3 / float32(n)
		c.Rect(pageW-8, 46+(h-th)*float32(is.scroll)/float32(n-3), 3, th, 1.5, White, .3)
	}
}

// --- baner ---

func (is *Island) bannerBody(n *Notif) []string {
	if r := is.rep; r != nil && r.n == n && r.state == "fail" {
		return gfx.Wrap(r.msg, 13, gfx.Reg, pageW-72-22, 4)
	}
	if n.Update != "" {
		return is.updBannerBody(n)
	}
	return gfx.Wrap(n.text(), 13, gfx.Reg, pageW-72-22, 3)
}

func (is *Island) bannerH(n *Notif) float32 {
	if n == nil {
		return 80
	}
	h := float32(44)
	if n.Title != "" {
		h += 18
	}
	h += float32(len(is.bannerBody(n)))*17 + 12 + 34 + 14 + mediaH(n)
	return max(h, 124)
}

func (is *Island) drawBanner(c *gfx.Canvas, n *Notif) {
	H := is.bannerH(n)
	is.zone(0, 0, pageW, H, "bopen", 0)
	is.drawAppIcon(c, n, 20, 20, 40)
	when := fmtAgo(is.Now - n.At)
	src := n.AppName
	if n.Where != "" {
		src += " · " + Tr(n.Where)
	}
	c.Text(72, 33, gfx.Ellipsis(src, 12, gfx.Reg, pageW-72-88), 12, gfx.Reg, 0, gray, 1)
	tx := float32(pageW - 24)
	if !n.Own && !n.Sticky && (is.rep == nil || is.rep.n != n) {
		tx = pageW - 48
		ma := float32(.5)
		if is.zone(pageW-45, 15, 28, 28, "bmute", 0) {
			c.Circle(pageW-31, 29, 13, White, .14)
			ma = 1
		}
		c.Icon("belloff", pageW-31, 29, 15, White, ma)
	}
	c.Text(tx, 33, when, 12, gfx.Reg, 1, gray, 1)
	y := float32(52)
	if n.Title != "" {
		c.Text(72, y, gfx.Ellipsis(n.Title, 14.5, gfx.Semi, pageW-72-22), 14.5, gfx.Semi, 0, White, 1)
		y += 18
	}
	for _, l := range is.bannerBody(n) {
		c.Text(72, y, l, 13, gfx.Reg, 0, soft, 1)
		y += 17
	}
	if mediaH(n) > 0 {
		is.drawMedia(c, n, 72, y-6, pageW-20)
	}
	y = H - 14 - 34
	type b struct {
		t, id string
		arg   int
	}
	var bs []b
	if r := is.rep; r != nil && r.n == n {
		if r.state != "fail" {
			is.drawReply(c, r, y)
			return
		}
		bs = []b{{Tr("Back"), "rback", 0}, {Tr("Open app"), "ropen", 0}, {Tr("Close"), "rcancel", 0}}
	}
	switch {
	case bs != nil:
	case n.Kind == "cal":
		bs = []b{{Tr("Open"), "bopen", 0}, {Tr("Close"), "bclose", 0}}
	case n.Kind == "habit":
		bs = []b{{Tr("Done"), "habitdone", 0}, {Tr("Close"), "bclose", 0}}
	case n.Kind == "food":
		bs = []b{{Tr("Eaten"), "foodeaten", 0}, {Tr("Close"), "bclose", 0}}
	case n.Kind == "water":
		bs = []b{{Tr("Drink"), "wdrink", 1}, {Tr("In 15 min"), "wsnooze", 0}}
	case n.Update != "":
		is.updBanner(c, y)
		return
	case n.Chat:
		bs = []b{{Tr("Reply"), "breply", 0}, {Tr("Open"), "bopen", 0}, {Tr("Ignore"), "bignore", 0}}
	case n.Undo != nil:
		bs = []b{{Tr("Undo"), "bundo", 0}, {"OK", "bclose", 0}}
	case n.Own && n.URI != "":
		bs = []b{{Tr("Open Settings"), "bopen", 0}, {Tr("Not now"), "bclose", 0}}
	case n.Own:
		bs = []b{{"OK", "bclose", 0}}
	case len(n.Actions) > 0:
		for i, t := range n.Actions[:min(3, len(n.Actions))] {
			bs = append(bs, b{t, "bact", i})
		}
		if len(bs) < 3 && !n.Sticky {
			bs = append(bs, b{Tr("Dismiss"), "bclose", 0})
		}
	default:
		bs = []b{{Tr("Open"), "bopen", 0}, {Tr("Dismiss"), "bclose", 0}}
	}
	w := (pageW - 36 - 8*float32(len(bs)-1)) / float32(len(bs))
	for i, q := range bs {
		is.pill(c, 18+float32(i)*(w+8), y, w, 34, q.t, White, White, .14, q.id, q.arg)
	}
}

// drawReply rysuje pole odpowiedzi w miejscu przycisków banera.
func (is *Island) drawReply(c *gfx.Canvas, r *reply, y float32) {
	is.zone(0, 0, pageW, y+48, "page", 0)
	if r.state == "open" || r.state == "type" { // cofnij do wyboru: Reply / Open / Ignore
		is.round(c, 35, y+17, 17, "back", 17, White, White, .12, "rback", 0)
	}
	if r.state != "type" {
		t, al := Tr("Opening chat…"), float32(.7)
		switch r.state {
		case "send":
			t = Tr("Sending…")
		case "ok":
			t, al = Tr("Sent"), 1
			w := gfx.Measure(t, 13.5, gfx.Semi)
			c.Icon("check", pageW/2-w/2-14, y+17, 17, green, 1)
		}
		c.Text(pageW/2, y+21.6, t, 13.5, gfx.Semi, .5, White, al)
		return
	}
	const fx, fw = 18 + 42, pageW - 36 - 2*42
	ba := float32(.12)
	if is.zone(fx, y, fw, 34, "rfield", 0) || is.Focused {
		ba = .17
	}
	c.Rect(fx, y, fw, 34, 17, White, ba)
	e := &r.ed
	if len(e.txt) == 0 {
		who := r.n.Title
		if who == "" {
			who = r.n.AppName
		}
		c.Text(fx+16, y+21.8, gfx.Ellipsis(Tr("Reply to ")+who, 13, gfx.Reg, fw-32), 13, gfx.Reg, 0, gray, 1)
	}
	t, cx := e.visible(13, fw-34)
	if e.all && len(t) > 0 {
		c.Rect(fx+14, y+7, gfx.Measure(t, 13, gfx.Reg)+4, 20, 4, blue, .7)
	}
	c.Text(fx+16, y+21.8, t, 13, gfx.Reg, 0, White, 1)
	if is.Focused && !e.all && math.Mod(is.anim, 1) < .55 {
		c.Rect(fx+16+cx, y+8, 1.6, 18, .8, White, 1)
	}
	if len(gfx.SplitWords(e.String())) > 0 {
		is.round(c, pageW-35, y+17, 17, "send", 17, blue, onBlue, .9, "rsend", 0)
	} else {
		c.Circle(pageW-35, y+17, 17, White, .1)
		c.Icon("send", pageW-35, y+17, 17, White, .35)
	}
}

func (is *Island) drawRing(c *gfx.Canvas) {
	is.zone(0, 0, pageW, 80, "page", 0)
	p := float32(.5 + .5*math.Sin(is.anim*6))
	c.Circle(42, 40, 23+2.5*p, orange, .25)
	c.Circle(42, 40, 22, orange, 1)
	sx := float32(math.Sin(is.anim*38)) * 1.2 * p
	t1, t2, ic, b1, b2 := Tr("Timer"), Tr("Time's up"), "timer", Tr("Repeat"), Tr("Stop")
	if is.ring != "timer" {
		var a alarm
		if is.ringAlarm < len(is.Cfg.Alarms) {
			a = is.Cfg.Alarms[is.ringAlarm]
		}
		t1, t2, ic, b1, b2 = Tr("Alarm"), fmt.Sprintf("%02d:%02d", a.H, a.M), "alarm", Tr("Snooze"), Tr("Stop")
	}
	if is.ring != "timer" && is.ringAlarm < len(is.Cfg.Alarms) && is.Cfg.Alarms[is.ringAlarm].Label != "" {
		t1 = is.Cfg.Alarms[is.ringAlarm].Label
	}
	c.Icon(ic, 42+sx, 40, 24, onAcc, 1)
	c.Text(78, 36, gfx.Ellipsis(t1, 15.5, gfx.Semi, 96), 15.5, gfx.Semi, 0, White, 1)
	c.Text(78, 56, t2, 13.5, gfx.Reg, 0, gray, 1)
	is.pill(c, pageW-18-80-8-84, 22, 84, 36, b1, White, White, .16, "ringagain", 0)
	is.pill(c, pageW-18-80, 22, 80, 36, b2, orange, onAcc, .94, "ringstop", 0)
}
