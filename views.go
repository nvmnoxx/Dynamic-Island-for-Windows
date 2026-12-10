package main

// Rysowanie wyspy i jej widoków.

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

var (
	white  = rgb{255, 255, 255}
	gray   = rgb{152, 152, 160}
	orange = rgb{255, 159, 10}
	green  = rgb{48, 209, 88}
	red    = rgb{255, 69, 58}
)

const (
	seekX = 60
	seekW = pageW - 120
)

// bounds zwraca prostokąt klatki w pikselach; x względem środka ekranu.
func (is *island) bounds(s float32) (x, y, w, h int) {
	m := float32(2)
	if is.glow.v > .5 {
		m = 31 // miejsce na cień
	}
	m = max(m, is.ear()+2) // „uszy” wycięcia wystają w bok
	l := -is.w.v/2 - m
	r := is.w.v/2 + m
	if is.bub.v > 1 {
		r += is.bubGap() + 2 + is.bubH()
	}
	t := max(is.y.v-m, 0)
	if is.nt.v > 0 { // wycięcie sięga górnej krawędzi
		t = 0
	}
	b := max(is.y.v+is.h.v+m, 1)
	x = int(math.Floor(float64(l * s)))
	y = int(math.Floor(float64(t * s)))
	w = int(math.Ceil(float64(r*s))) - x
	h = int(math.Ceil(float64(b*s))) - y
	return x, y, max(w, 1), max(h, 1)
}

// bubH to wysokość osobnego kółka; nie rośnie razem z rozwijaną wyspą.
func (is *island) bubH() float32 { return min(is.h.v, 38) }

func smin(a, b, k float32) float32 {
	h := max(k-abs(a-b), 0) / k
	return min(a, b) - h*h*k/4
}

func (is *island) draw(c *canvas, px, py int) {
	s := c.s
	W, H := is.w.v*s, is.h.v*s
	cx, cy := -float32(px), is.y.v*s+H/2-float32(py)
	R := min(is.r.v*s, W/2, H/2)
	b := is.bub.v / 100
	BH := is.bubH() * s
	br := BH / 2 * (.55 + .45*b) * clamp01(b*4)
	if is.bub.to == 0 {
		br *= clamp01(b * 1.4)
	}
	bcx := cx + W/2 - BH/2 + (is.bubGap()*s+BH)*b
	bcy := is.y.v*s + BH/2 - float32(py)
	bhy := br                         // połowa wysokości kółka
	ear, eb := float32(0), float32(0) // „uszy” wycięcia i kółka
	if n := clamp01(is.nt.v / 100); n > 0 {
		// wycięcie zaczyna się ponad ekranem, więc widać tylko zaokrąglone dolne rogi;
		// przy zmianie stylu górna krawędź płynnie odjeżdża w górę albo wraca
		Y := is.y.v * s
		top := Y + (min(Y, 0)-R-2-Y)*n
		H = Y + H - top
		cy = top + H/2 - float32(py)
		// kółko drugiej czynności też zwisa z krawędzi
		it, ib := Y+BH/2-br, Y+BH/2+br
		btop, bbot := it+(min(Y, 0)-br-2-it)*n, ib+(Y+2*br-ib)*n
		bhy = (bbot - btop) / 2
		bcy = btop + bhy - float32(py)
		// „uszy” rosną dopiero, gdy wycięcie wysunie się zza krawędzi, i tylko wtedy, gdy jej dotyka
		ear = min(is.ear()*s, max(Y+is.h.v*s, 0)/2, max(-top, 0))
		eb = min(ear, br/2, max(-btop, 0))
	}
	k := (20*(1-clamp01(b))*clamp01(b*4)*(1-clamp01(is.glow.v/40)) + 3) * s
	gl := clamp01(is.glow.v / 100)
	is.cfg.Look.apply()
	op := is.cfg.Look.Opacity
	br2, bg, bb := float32(bgCol.r)/255, float32(bgCol.g)/255, float32(bgCol.b)/255
	sh := 24 * s
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			i := y*c.w + x
			fx, fy := float32(x)+.5, float32(y)+.5
			d := sdRound(fx-cx, fy-cy, W/2, H/2, R)
			if b > .01 {
				d = smin(d, sdRound(fx-bcx, fy-bcy, br, bhy, br), k)
			}
			if ear > 0 {
				d = min(d, earDist(abs(fx-cx)-W/2-ear, fy+float32(py)-ear, ear))
			}
			if b > .01 && eb > .5 {
				d = min(d, earDist(abs(fx-bcx)-br-eb, fy+float32(py)-eb, eb))
			}
			cov := clamp01(.5 - d)
			c.mask[i] = uint8(cov*255 + .5)
			o := i * 4
			a := cov * op
			if gl > 0 && cov < 1 {
				if dd := sdRound(fx-cx, fy-cy-5*s, W/2, H/2, R); dd < sh {
					q := 1 - max(dd, 0)/sh
					a += (1 - cov) * q * q * .34 * gl
				}
			}
			if c.back != nil && cov > 0 && op < 1 {
				B, G, R := c.back.at(c.sx+x, c.sy+y)
				k, q := cov*op*255, cov*(1-op)
				c.pix[o], c.pix[o+1], c.pix[o+2], c.pix[o+3] = uint8(bb*k+B*q+.5), uint8(bg*k+G*q+.5), uint8(br2*k+R*q+.5), uint8(min(a+q, 1)*255+.5)
				continue
			}
			k := cov * op * 255
			c.pix[o], c.pix[o+1], c.pix[o+2], c.pix[o+3] = uint8(bb*k+.5), uint8(bg*k+.5), uint8(br2*k+.5), uint8(a*255+.5)
		}
	}

	is.zones = is.zones[:0]
	is.drawArtGlow(c, px, py)
	// zmiana strony na stronę: zamiast przenikania strony przesuwają się w bok (drawBodies)
	slide := is.oldKey.kind == vPage && is.key.kind == vPage
	if is.fade < .1 && is.oldKey != is.key && !slide {
		is.addZones = false
		c.alpha = 1 - is.fade/.1
		is.view(c, is.oldKey, px, py)
	}
	is.addZones = true
	c.alpha = clamp01((is.fade - .07) / .17)
	if !(is.key.kind == vPage || is.oldKey.kind < vPage) {
		c.alpha = clamp01((is.fade - .12) / .16)
	}
	if slide {
		c.alpha = 1
	}
	is.view(c, is.key, px, py)
}

// earDist: odległość od wklęsłego „ucha” o promieniu e; x, y liczone od środka jego łuku,
// który leży o e w bok od wycięcia i o e poniżej krawędzi ekranu.
func earDist(x, y, e float32) float32 {
	if x > 1 || y > 1 {
		return max(x, y)
	}
	return max(max(x, y), e-float32(math.Hypot(float64(x), float64(y))))
}

func (is *island) origin(c *canvas, x, y float32, px, py int) {
	is.bx, is.by = x, y
	c.ox = x*c.s - float32(px)
	c.oy = y*c.s - float32(py)
}

func (is *island) zone(x, y, w, h float32, id string, arg int) bool {
	if !is.addZones {
		return false
	}
	z := zone{x + is.bx, y + is.by, w, h, id, arg}
	is.zones = append(is.zones, z)
	return is.hover && is.mx >= z.x && is.mx < z.x+z.w && is.my >= z.y && is.my < z.y+z.h
}

func (is *island) view(c *canvas, k viewKey, px, py int) {
	switch k.kind {
	case vIdle:
		is.origin(c, -is.w.v/2, is.y.v, px, py)
		is.drawIdle(c)
	case vCompact:
		is.origin(c, -is.w.v/2, is.y.v, px, py)
		is.drawCompact(c, int(k.sub))
	case vPage:
		is.drawPage(c, int(k.sub), px, py)
	case vBanner:
		is.origin(c, -pageW/2, is.y.v, px, py)
		if is.oldBanner != nil {
			is.drawBanner(c, is.oldBanner)
		}
	case vRing:
		is.origin(c, -pageW/2, is.y.v, px, py)
		is.drawRing(c)
	case vHud:
		is.origin(c, -is.w.v/2, is.y.v, px, py)
		is.drawHud(c)
	}
}

func (is *island) drawIdle(c *canvas) {
	w, cy := is.w.v, is.bubH()/2
	is.zone(0, 0, w, is.h.v, "expand", 0)
	p := clamp01(is.peek.v / 100)
	n := is.badge()
	if is.cfg.NoClock { // zegar ukryty w ustawieniach
		p = 0
	}
	if n > 0 {
		c.icon("bell", w-34, cy, 14, white, .85)
		c.text(w-23, cy+4.4, strconv.Itoa(min(n, 99)), 12, semi, 0, white, .85)
		if p > 0 {
			c.text(18, cy+5, is.clock(), 14, semi, 0, white, p)
		}
	} else if p > 0 {
		c.text(w/2, cy+5, is.clock(), 14, semi, .5, white, p)
	}
}

func (is *island) drawBars(c *canvas, x, cy, h float32, col rgb, alpha float32) {
	for i, v := range is.bars {
		bh := max(3, h*v)
		c.rect(x+float32(i)*4.4, cy-bh/2, 2.8, bh, 1.4, col, alpha)
	}
}

func (is *island) drawArt(c *canvas, x, y, sz, r float32) {
	m := is.media
	if is.cfg.Look.Round {
		r = sz / 2
	}
	if m != nil && m.Art != nil {
		c.image(m.Art, x, y, sz, r, 1)
		return
	}
	c.rect(x, y, sz, sz, r, placeH, 1)
	c.icon("note", x+sz/2, y+sz/2, sz*.56, white, .8)
}

func (is *island) drawVolIcon(c *canvas, cx, cy, sz float32) {
	if is.vol == 0 {
		c.icon("mute", cx, cy, sz, white, .9)
	} else {
		c.icon("vol", cx, cy, sz, white, .9)
	}
}

func (is *island) accent() rgb {
	if themed {
		return orange
	}
	if is.media != nil && is.media.Art != nil {
		return is.media.Art.accent
	}
	return rgb{235, 235, 245}
}

func (is *island) drawCompact(c *canvas, act int) {
	w, h := is.w.v, is.bubH()
	cy := h / 2
	is.zone(0, 0, w, h, "expand", 0)
	switch act {
	case actMedia:
		// napisy: zamiast okładki i tytułu bieżąca linijka tekstu (tło w kolorze okładki: drawArtGlow)
		if t, ok := is.lyricNow(); ok && is.now >= is.volUntil {
			tw := w - 18 - 44
			al := clamp01(float32(is.now-is.lyr.lineAt) / 220)
			c.text(18+tw/2, cy+4.8, ellipsis(t, 13.5, bold, tw), 13.5, bold, .5, white, al)
			is.drawBars(c, w-34, cy, 17, is.accent(), 1)
			break
		}
		sz := h - 12
		is.drawArt(c, 7, 6, sz, 6)
		if is.now < is.volUntil {
			v := max(is.vol, 0)
			is.drawVolIcon(c, sz+25, cy, 16)
			x, bw := sz+41, w-sz-41-52
			if bw > 8 {
				c.rect(x, cy-3, bw, 6, 3, white, .22)
				if v > 0 {
					c.rect(x, cy-3, max(6, bw*v), 6, 3, white, 1)
				}
				c.text(w-15, cy+4.6, fmt.Sprintf("%d%%", int(v*100+.5)), 12.5, semi, 1, white, 1)
			}
			break
		}
		is.drawBars(c, w-34, cy, 17, is.accent(), 1)
		if p := clamp01(is.peek.v/100*1.6 - .6); p > 0 {
			c.text(sz+17, cy+4.6, ellipsis(is.mediaLine(), 13, semi, w-sz-17-44), 13, semi, 0, white, p)
		}
	case actTimer:
		is.drawTimerDot(c, 8+(h-14)/2, cy, (h-14)/2-1)
		col := orange
		if !is.cfg.Timer.running() {
			col = gray
		}
		c.text(w-15, cy+5, fmtLeft(is.cfg.Timer.left(is.now)), 14, semi, 1, col, 1)
	case actStop:
		c.icon("stoper", 20, cy, 18, orange, 1)
		c.text(w-15, cy+5, fmtClock(is.cfg.Stop.total(is.now)/1000), 14, semi, 1, orange, 1)
	}
	if _, b := is.activities(); is.bub.v > 30 && b != actNone {
		bx := w + is.bubGap() + h/2
		if is.zone(w+is.bubGap(), 0, h, h, "bubble", b) {
			c.circle(bx, cy, h/2, white, .12)
		}
		a := c.alpha
		c.alpha *= clamp01(is.bub.v/60 - .5)
		if b == actTimer {
			is.drawTimerDot(c, bx, cy, h/2-7)
		} else {
			c.icon("stoper", bx, cy, 19, orange, 1)
		}
		c.alpha = a
	}
}

func (is *island) timerFrac() float32 {
	t := &is.cfg.Timer
	if t.Total <= 0 {
		return 0
	}
	return clamp01(float32(t.left(is.now)) / float32(t.Total))
}

func (is *island) drawTimerDot(c *canvas, cx, cy, r float32) {
	col := orange
	if !is.cfg.Timer.running() {
		col = gray
	}
	c.ring(cx, cy, r, 2.6, 1, col, .28)
	c.ring(cx, cy, r, 2.6, is.timerFrac(), col, 1)
	if is.cfg.Timer.running() {
		c.circle(cx, cy, 1.7, col, 1)
	} else {
		c.icon("pause", cx, cy, r*1.1, col, 1)
	}
}

// --- przyciski ---

func (is *island) round(c *canvas, cx, cy, r float32, ic string, isz float32, bg, fg rgb, ba float32, id string, arg int) {
	if is.zone(cx-r, cy-r, 2*r, 2*r, id, arg) {
		ba = min(1, ba+.12)
		if is.down == id && is.downArg == arg {
			r *= .93
		}
	}
	if ba > 0 {
		c.circle(cx, cy, r, bg, ba)
	}
	c.icon(ic, cx, cy, isz, fg, 1)
}

func (is *island) pill(c *canvas, x, y, w, h float32, t string, bg, fg rgb, ba float32, id string, arg int) {
	if is.zone(x, y, w, h, id, arg) {
		ba = min(1, ba+.1)
	}
	c.rect(x, y, w, h, h/2, bg, ba)
	c.text(x+w/2, y+h/2+4.6, ellipsis(t, 13, semi, w-14), 13, semi, .5, fg, 1)
}

// --- strony ---

func (is *island) pageH(p int) float32 {
	switch p {
	case pgMedia:
		if is.media == nil {
			return 144
		}
		return 204
	case pgAlarm:
		switch n := len(is.cfg.Alarms); {
		case is.aed > 0:
			return 250
		case n == 0:
			return 168
		default:
			return 46 + float32(min(n, alarmRows))*52 + 50
		}
	case pgTimer:
		if is.cfg.Timer.active() {
			return 180
		}
		return 212
	case pgStop:
		return 172
	case pgTodo:
		return is.todoPageH()
	case pgWater:
		return is.waterPageH()
	case pgWeather:
		return is.weatherPageH()
	case pgSettings:
		if is.setTab == tabGeneral {
			return 407 + 34*float32(len(is.cfg.Tabs)-5)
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
		if n := len(is.notifs); n > 0 {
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
	navH     = 34 // dół strony z wysuniętym paskiem kropek
	navPad   = 16 // dół strony, gdy pasek kropek jest schowany
	hdrMax   = 21 // pasek na górze w stylu Wyspa (w stylu Notch niższy)
)

// head: wysokość paska na górze i linia bazowa zegara. Odstęp zegara od górnej krawędzi jest taki sam
// jak od treści pod nim (treść zaczyna się 20 pod paskiem, patrz bodyY). W stylu Notch górą wyspy jest
// krawędź ekranu, więc oba odstępy są mniejsze. Bez zegara i bez baterii pasek znika.
func (is *island) head() (h, base float32) {
	if is.cfg.NoClock && !is.batt.ok {
		return 0, 0
	}
	n := clamp01(is.nt.v / 100)
	return hdrMax - 10*n, 25 - 5*n
}

func (is *island) hdr() float32 { h, _ := is.head(); return h }

// pageTop: gdzie bez paska na górze zaczyna się widoczna treść strony.
func (is *island) pageTop(p int) float32 {
	switch p {
	case pgTimer:
		if !is.cfg.Timer.active() {
			return 24 // liczby nad podziałką
		}
	case pgStop:
		return 28 // przyciski obok czasu
	case pgAlarm:
		return 18
	case pgSettings:
		return 14 // zakładki ustawień
	case pgTodo:
		return 16
	case pgWeather:
		return 14
	}
	return 20
}

// bodyY: przesunięcie treści strony pod paskiem na górze; każda strona zaczyna się 20 pod paskiem.
func (is *island) bodyY(p int) float32 {
	h := is.hdr()
	if h == 0 {
		return 0
	}
	return h + 20 - is.pageTop(p)
}

// navOpen: pasek z kropkami jest wysunięty (albo właśnie się wysuwa).
func (is *island) navOpen() bool { return is.navA.to > 0 }

// fullH: wysokość rozwiniętej strony. pageH liczy treść razem z dawnym dolnym paskiem (50),
// więc treść kończy się na pageH-50; pod nią ikony stron albo mały margines lub wysunięty pasek kropek.
func (is *island) fullH(p int) float32 {
	b := float32(navPad)
	switch {
	case !is.cfg.Look.Dots:
		b = navIcons
	case is.navOpen():
		b = navH
	}
	return is.bodyY(p) + is.pageH(p) - 50 + b
}

// maxFullH: najwyższa możliwa strona (z ikonami na dole), do dopasowania wielkości do ekranu.
const maxFullH = hdrMax + 6 + maxPageH - 50 + navIcons

// pageWidth: szerokość strony; strona muzyki z napisami jest szersza o kolumnę z tekstem.
func (is *island) pageWidth(p int) float32 {
	switch {
	case p == pgMedia && is.lyricsShown():
		return pageW + lyrW
	case p == pgTodo:
		return todoW
	case p == pgWater:
		return waterW
	case p == pgWeather:
		return weatherW
	}
	return pageW
}

// pageSpan: szerokość, na której układa się treść. Strona muzyki rośnie i maleje razem z wyspą
// (włączanie napisów), więc jej lewa część przesuwa się razem z lewą krawędzią.
func (is *island) pageSpan(p int) float32 {
	if p != pgMedia {
		return is.pageWidth(p)
	}
	return min(max(is.w.v, pageW), pageW+lyrW)
}

// pageLeft: lewa krawędź bieżącej strony (x względem środka ekranu).
func (is *island) pageLeft() float32 { return -is.pageSpan(is.cfg.Page) / 2 }

func (is *island) drawPage(c *canvas, p int, px, py int) {
	W, H, top := is.pageSpan(p), is.fullH(p), is.bodyY(p)
	end := top + is.pageH(p) - 50 // koniec treści
	is.origin(c, -W/2, is.y.v, px, py)
	is.zone(0, 0, W, H, "page", 0)
	// dół wyspy: najechanie wysuwa pasek kropek (strefa pod treścią, więc nie zabiera jej kliknięć)
	if hot := is.zone(0, end-10, W, H-end+10, "navbar", 0); is.addZones {
		is.navHot = hot
	}
	is.drawHeader(c, W)
	// treść kończy się nad paskiem stron: przy zmianie wysokości i przesuwaniu stron pasek nigdy
	// nie wchodzi na przyciski (7 px zapasu, tyle wystaje podświetlenie przycisku pod koniec treści)
	bottom := float32(navIcons)
	if is.cfg.Look.Dots {
		bottom = map[bool]float32{true: navH, false: navPad}[is.navOpen()]
	}
	if row := int((min(is.h.v, H)-bottom+7)*c.s + c.oy); row < c.h {
		c.clipEnd = max(row, 0)*c.w + 1 // +1: zero znaczyłoby „bez przycięcia”
	}
	is.drawBodies(c, p, px, py)
	c.clipEnd = 0
	// pasek stron stoi przy dolnej krawędzi wyspy, także gdy wyspa zmienia wysokość
	is.origin(c, -W/2, is.y.v, px, py)
	if is.cfg.Look.Dots {
		is.drawNav(c, p, W, is.h.v-navH/2)
	} else {
		is.drawNavIcons(c, p, W, is.h.v-navIcons/2)
	}
}

// drawBodies rysuje treść strony p. W trakcie zmiany strony treści przesuwają się w bok w kolejności
// ikon: dalsza strona wjeżdża z prawej, wcześniejsza z lewej, a strony pośrednie przelatują szybko.
// Pasek na górze i ikony stron stoją w miejscu. Kliknąć można tylko stronę docelową.
func (is *island) drawBodies(c *canvas, p int, px, py int) {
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
func (is *island) slideBodies(nav []int, pos float32) []slideBody {
	k0 := int(math.Floor(float64(pos)))
	w := func(k int) float32 {
		if k < 0 || k >= len(nav) {
			return 0
		}
		return is.pageSpan(nav[k])
	}
	a, b, W := w(k0), w(k0+1), is.w.v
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
func (is *island) drawBody(c *canvas, q int, off float32, px, py int) {
	W := is.pageSpan(q)
	is.origin(c, off-W/2, is.y.v+is.bodyY(q), px, py)
	switch q {
	case pgMedia:
		is.pageMedia(c)
	case pgTimer:
		is.pageTimer(c)
	case pgStop:
		is.pageStop(c)
	case pgAlarm:
		is.pageAlarm(c)
	case pgNotif:
		is.pageNotif(c)
	case pgSettings:
		is.pageSettings(c)
	case pgTodo:
		is.pageTodo(c)
	case pgWater:
		is.pageWater(c)
	case pgWeather:
		is.pageWeather(c)
	}
}

// near: jak bardzo strona q jest na miejscu (1 = widać tylko ją, 0 = nie widać jej wcale).
func (is *island) near(q int) float32 {
	if is.key.kind != vPage {
		return 0
	}
	for k, x := range is.navPages() {
		if x == q {
			return clamp01(1 - abs(float32(k)-is.slide.v/100))
		}
	}
	if is.cfg.Page == q {
		return 1
	}
	return 0
}

// drawHeader: na środku u góry bateria (tylko gdy komputer ją ma), data i godzina (chyba że zegar jest ukryty).
func (is *island) drawHeader(c *canvas, W float32) {
	h, y := is.head()
	if h == 0 {
		return
	}
	const gap = 6
	d, t := "", ""
	var dw, tw float32
	if !is.cfg.NoClock {
		d, t = longDate(is.t), is.clock()
		dw, tw = measure(d, 12.5, semi)+gap, measure(t, 13, bold)
	}
	bw := float32(0)
	if is.batt.ok {
		bw = 15
		if t != "" {
			bw = 22
		}
	}
	x := W/2 - (bw+dw+tw)/2
	if is.batt.ok {
		is.drawBattery(c, x+7, y-4.4, 6.5)
	}
	if t != "" {
		c.text(x+bw, y, d, 12.5, semi, 0, white, .92)
		c.text(x+bw+dw, y, t, 13, bold, 0, white, 1)
	}
}

// drawBattery: pierścień naładowania baterii; przy ładowaniu z błyskawicą w środku.
func (is *island) drawBattery(c *canvas, cx, cy, r float32) {
	b := is.batt
	col := green
	if b.pct <= .15 && !b.charging {
		col = red
	}
	c.ring(cx, cy, r, 2.3, 1, white, .16)
	c.ring(cx, cy, r, 2.3, max(b.pct, .02), col, 1)
	if b.charging {
		c.icon("bolt", cx, cy, r*1.25, col, 1)
	}
}

// drawNav: kropki stron, widoczne dopiero po najechaniu na dół wyspy. Bieżąca strona to kreska;
// kliknięcie kropki przełącza stronę. Kropka minutnika, stopera i alarmu świeci, gdy coś działa,
// a powiadomień, gdy są nowe.
func (is *island) drawNav(c *canvas, p int, W, cy float32) {
	nav := is.navPages()
	const dot, line, gap = 6, 20, 7
	total := float32(len(nav)-1)*(dot+gap) + line
	x := W/2 - total/2
	show := clamp01(is.navA.v / 100)
	for _, i := range nav {
		w := float32(dot)
		if i == p {
			w = line
		}
		on := show > .5 && is.zone(x-gap/2, cy-12, w+gap, 24, "nav", i)
		col, al := white, float32(.32)
		switch {
		case i == p:
			al = 1
		case on:
			al = .7
		}
		if i != p && ((i == pgTimer && is.cfg.Timer.active()) || (i == pgStop && is.cfg.Stop.running()) || (i == pgAlarm && is.alarmOn())) {
			col, al = orange, max(al, .9)
		}
		if i == pgNotif && i != p && is.unseen() > 0 {
			col, al = red, 1
		}
		if show > 0 {
			c.rect(x, cy-dot/2, w, dot, dot/2, col, al*show)
		}
		x += w + gap
	}
}

// drawNavIcons: ikony stron na dole wyspy, zawsze widoczne. Ikona minutnika, stopera i alarmu świeci,
// gdy coś działa, a przy powiadomieniach czerwona kropka mówi o nowych.
func (is *island) drawNavIcons(c *canvas, p int, W, cy float32) {
	nav := is.navPages()
	const step = 32
	x0 := W/2 - float32(len(nav)-1)*step/2
	for k, i := range nav {
		ic := tabIcons[i]
		cx := x0 + float32(k)*step
		hot := is.zone(cx-16, cy-17, step, 34, "nav", i)
		on := i == p
		if on || hot {
			c.circle(cx, cy, 15, white, map[bool]float32{true: .16, false: .08}[on])
		}
		col, al := white, float32(.55)
		if on || hot {
			al = 1
		}
		if (i == pgTimer && is.cfg.Timer.active()) || (i == pgStop && is.cfg.Stop.running()) || (i == pgAlarm && is.alarmOn()) {
			col = orange
		}
		if i == pgNotif && is.quiet() {
			ic = "belloff"
		}
		c.icon(ic, cx, cy, 17, col, al)
		if i == pgNotif && !on && is.unseen() > 0 {
			c.circle(cx+7, cy-7, 3.4, red, 1)
		}
	}
}

// drawArtGlow: przy włączonych napisach tło strony muzyki przechodzi u dołu w kolor okładki.
// glowTarget: ile koloru okładki ma być w tle: strona muzyki z napisami (także gdy odjeżdża w bok)
// albo mała wyspa z bieżącą linijką tekstu.
func (is *island) glowTarget() float32 {
	m := is.media
	if m == nil || m.Art == nil || !is.lyricsShown() {
		return 0
	}
	switch k := is.key; {
	case k.kind == vPage:
		return is.near(pgMedia)
	case k == viewKey{vCompact, actMedia}:
		if _, ok := is.lyricNow(); ok && is.now >= is.volUntil {
			return 1
		}
	}
	return 0
}

// drawArtGlow: jedno tło w kolorze okładki pod wszystkimi widokami, na całą bieżącą (animowaną)
// wielkość wyspy razem z „uszami” wycięcia. Dzięki temu przy zwijaniu, rozwijaniu i przesuwaniu stron
// nie zostają czarne pasy ani krawędzie. Rozjaśnia się w rytm basu: kolor idzie w stronę żywego
// koloru okładki. Niska wyspa (mała, z linijką tekstu) jest zabarwiona mocniej także u góry.
func (is *island) drawArtGlow(c *canvas, px, py int) {
	g, m := clamp01(is.artA.v/100), is.media
	if g <= 0 || m == nil || m.Art == nil {
		return
	}
	b := clamp01(is.bass)
	col := blend(artGlow(m.Art.accent, bgCol), m.Art.accent, .7*b)
	tall := clamp01((is.h.v - 40) / 80) // 0 = mała wyspa, 1 = rozwinięta strona
	a0 := (.35+.1*b)*(1-tall) + .12*b*tall
	a1 := 1*(1-tall) + (.8+.2*b)*tall
	e := is.ear() + 2
	is.origin(c, -is.w.v/2, is.y.v, px, py)
	al := c.alpha
	c.alpha = 1
	c.vgrad(-e, 0, is.w.v+2*e, max(is.h.v, 1)+2, col, a0*g, a1*g)
	c.alpha = al
}

// artGlow: kolor okładki przyciemniony (na ciemnej wyspie) albo rozjaśniony (na jasnej),
// tak żeby tekst na nim był dalej czytelny.
func artGlow(acc, bg rgb) rgb {
	if lum(bg) > .55 {
		return blend(acc, rgb{255, 255, 255}, .5)
	}
	r, g, b := float32(acc.r), float32(acc.g), float32(acc.b)
	if l := lum(acc); l > .36 {
		k := .36 / l
		r, g, b = r*k, g*k, b*k
	}
	mean := (r + g + b) / 3 // trochę żywszy kolor
	sat := func(v float32) uint8 { return uint8(min(max(mean+(v-mean)*1.5, 0), 255)) }
	return rgb{sat(r), sat(g), sat(b)}
}

// navPages: strony w kolejności kropek (widoczne zakładki i na końcu ustawienia).
func (is *island) navPages() []int { return append(is.visibleTabs(), pgSettings) }

// navAt: miejsce bieżącej strony w kolejności stron na dole wyspy.
func (is *island) navAt() (int, []int) {
	nav := is.navPages()
	for k, i := range nav {
		if i == is.cfg.Page {
			return k, nav
		}
	}
	return 0, nav
}

// navStep przechodzi na sąsiednią stronę (kółko myszy).
func (is *island) navStep(d int) {
	at, nav := is.navAt()
	if k := min(max(at+d, 0), len(nav)-1); nav[k] != is.cfg.Page {
		is.openPage(nav[k])
		is.p.Save()
	}
}

func (is *island) alarmOn() bool {
	for _, a := range is.cfg.Alarms {
		if a.On || a.Snooze > 0 {
			return true
		}
	}
	return false
}

func (is *island) pageMedia(c *canvas) {
	m := is.media
	if m == nil {
		c.rect(20, 22, 56, 56, 13, white, .08)
		c.icon("note", 48, 50, 28, white, .5)
		c.text(92, 46, tr("Nothing playing"), 15, semi, 0, white, 1)
		c.text(92, 66, tr("Play music in any app"), 12.5, reg, 0, gray, 1)
		return
	}
	is.drawArt(c, 20, 20, 60, 13)
	if is.zone(20, 20, 60, 60, "app", 0) {
		r := float32(13)
		if is.cfg.Look.Round {
			r = 30
		}
		c.rect(20, 20, 60, 60, r, pure, .14)
	}
	tw := float32(titleW)
	ty := float32(45)
	if m.Artist == "" {
		ty = 54
	}
	is.drawTitle(c, ty, m.Title)
	if is.now < is.hintTill {
		c.text(94, 65, ellipsis(is.hint, 12, reg, tw), 12, reg, 0, orange, 1)
	} else {
		c.text(94, 65, ellipsis(m.Artist, 13.5, reg, tw), 13.5, reg, 0, gray, 1)
	}
	is.drawBars(c, pageW-42, 50, 22, is.accent(), 1)

	// oś czasu; przy kręceniu kółkiem nad nią na chwilę zastępuje ją suwak głośności
	is.zone(14, 84, pageW-28, 34, "tlarea", 0)
	mix, al := clamp01(is.volMix.v/100), c.alpha
	if mix < 1 {
		c.alpha = al * clamp01(1-mix*1.6)
		is.drawTimeline(c, m, mix < .3 && is.now >= is.volUntil)
	}
	if mix > 0 {
		c.alpha = al * clamp01(mix*1.6-.6)
		th := float32(6)
		if is.now < is.volUntil && is.zone(seekX-6, 88, seekW+12, 26, "vol", 0) || is.dragging && is.dragVol {
			th = 8
		}
		v := max(is.vol, 0)
		is.drawVolIcon(c, seekX-22, 101, 18)
		c.rect(seekX, 101-th/2, seekW, th, th/2, white, .2)
		if v > 0 {
			c.rect(seekX, 101-th/2, max(th, seekW*v), th, th/2, white, .95)
		}
		c.text(seekX+seekW+10, 105.4, fmt.Sprintf("%d%%", int(v*100+.5)), 12, semi, 0, white, 1)
	}
	c.alpha = al
	// skąd gra muzyka: w lustrzanym miejscu przycisku napisów po drugiej stronie sterowania
	c.text(pageW/2+128, 142.5, ellipsis(m.AppName, 12, reg, 76), 12, reg, .5, gray, 1)
	// napisy: włączone mają jasne tło przycisku
	ba := float32(0)
	if is.cfg.Lyrics {
		ba = .16
	}
	is.round(c, pageW/2-128, 138, 17, "lyrics", 21, white, white, ba, "lyrics", 0)
	btn := func(cx, r float32, ic string, sz float32, id string, on bool) {
		if !on {
			c.icon(ic, cx, 138, sz, white, .25)
			return
		}
		is.round(c, cx, 138, r, ic, sz, white, white, 0, id, 0)
	}
	btn(pageW/2-64, 20, "prev", 27, "prev", m.CanPrev)
	if m.Playing {
		btn(pageW/2, 23, "pause", 32, "toggle", true)
	} else {
		btn(pageW/2, 23, "play", 32, "toggle", true)
	}
	btn(pageW/2+64, 20, "next", 27, "next", m.CanNext)
	// kolumna z napisami pojawia się, gdy wyspa rozsunie się na tyle, żeby ją zmieścić
	if f := clamp01((is.pageSpan(pgMedia) - pageW - lyrW*.4) / (lyrW * .5)); is.lyricsShown() && f > 0 {
		c.alpha = al * f
		is.drawLyrics(c)
		c.alpha = al
	}
}

func (is *island) drawTimeline(c *canvas, m *media, live bool) {
	if m.Dur <= 0 {
		c.text(pageW/2, 105, tr("This player doesn't share track time"), 11.5, reg, .5, gray, 1)
		return
	}
	pos := m.pos(is.now)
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
	c.rect(seekX, 101-th/2, seekW, th, th/2, white, .2)
	c.rect(seekX, 101-th/2, max(th, seekW*f), th, th/2, white, .92)
	if !m.NoTime {
		c.text(seekX-10, 105, fmtClock(pos/1000), 11.5, reg, 1, gray, 1)
		c.text(seekX+seekW+10, 105, "-"+fmtClock((m.Dur-pos)/1000), 11.5, reg, 0, gray, 1)
	}
}

func (is *island) adjustRow(c *canvas, y float32, id string) {
	w := float32(pageW-40-3*8) / 4
	for i, q := range []struct {
		t string
		s int
	}{{"−1:00", -60}, {"−0:10", -10}, {"+0:10", 10}, {"+1:00", 60}} {
		is.pill(c, 20+float32(i)*(w+8), y, w, 28, q.t, white, white, .14, id, q.s)
	}
}

func (is *island) pageTimer(c *canvas) {
	t := &is.cfg.Timer
	if !t.active() {
		is.pageTimerSet(c)
		return
	}
	col := orange
	if !t.running() {
		col = gray
	}
	left := t.left(is.now)
	c.ring(52, 50, 27, 5, 1, col, .25)
	c.ring(52, 50, 27, 5, is.timerFrac(), col, 1)
	c.icon("timer", 52, 50, 22, col, 1)
	sz := float32(38)
	if left >= 3600000 {
		sz = 31
	}
	c.text(96, 56, fmtLeft(left), sz, semi, 0, col, 1)
	if t.running() {
		c.text(97, 78, tr("ends at ")+is.t.Add(dur(left)).Format("15:04"), 12.5, reg, 0, gray, 1)
		is.round(c, pageW-106, 50, 24, "pause", 22, orange, orange, .22, "ttoggle", 0)
	} else {
		c.text(97, 78, tr("paused"), 12.5, reg, 0, gray, 1)
		is.round(c, pageW-106, 50, 24, "play", 21, orange, orange, .22, "ttoggle", 0)
	}
	is.round(c, pageW-46, 50, 24, "x", 20, white, white, .16, "tstop", 0)
	is.adjustRow(c, 98, "tadd")
}

func (is *island) toggleAt(c *canvas, cx, cy float32, on bool) {
	if on {
		c.rect(cx-18, cy-10.5, 36, 21, 10.5, green, 1)
		c.circle(cx+7.5, cy, 8.7, knob, 1)
	} else {
		c.rect(cx-18, cy-10.5, 36, 21, 10.5, white, .2)
		c.circle(cx-7.5, cy, 8.7, pure, .9)
	}
}

func (is *island) pageSettings(c *canvas) {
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
		{visAuto, tr("Automatic"), tr("Hides when a window is maximized")},
		{visAlways, tr("Always visible"), tr("Even when nothing is happening")},
		{visActive, tr("When active"), tr("Stays on during music, timer or stopwatch")},
		{visHidden, tr("Fully hidden"), tr("Slides out when you point at the top edge")},
	} {
		on := is.cfg.Vis == o.v
		hot := is.zone(14, y, pageW-28, 40, "vis", o.v)
		if on {
			c.rect(14, y, pageW-28, 40, 14, white, .12)
		} else if hot {
			c.rect(14, y, pageW-28, 40, 14, white, .06)
		}
		c.text(26, y+17, o.t, 13, semi, 0, white, 1)
		c.text(26, y+32, o.d, 11.5, reg, 0, gray, 1)
		if on {
			c.circle(pageW-34, y+20, 10, green, 1)
			c.icon("check", pageW-34, y+20, 13, onGreen, 1)
		} else {
			c.ring(pageW-34, y+20, 9, 1.6, 1, white, .3)
		}
		y += 42
	}
	y += 6
	for _, o := range []struct {
		arg int
		t   string
		on  bool
	}{
		{4, tr("Notification sound"), !is.cfg.NoSound},
		{0, tr("Expand on hover"), is.cfg.HoverOpen},
		{1, tr("Show in full screen too"), is.cfg.Full},
		{2, tr("Scroll wheel changes system volume"), is.cfg.SysVol},
		{3, tr("Start with Windows"), is.autoOn},
	} {
		if is.zone(14, y, pageW-28, 29, "opt", o.arg) {
			c.rect(14, y, pageW-28, 29, 12, white, .06)
		}
		c.text(26, y+19, o.t, 13, reg, 0, white, 1)
		is.toggleAt(c, pageW-40, y+14.5, o.on)
		y += 29
	}
	is.credits(c, y)
}

func (is *island) pageStop(c *canvas) {
	s := &is.cfg.Stop
	tot := s.total(is.now)
	sz := float32(42)
	if tot >= 3600000 {
		sz = 32
	}
	// stała szerokość: cyfry nie skaczą
	c.text(22, 65, fmtStop(tot), sz, semi, 0, white, 1)
	if s.running() {
		is.round(c, pageW-106, 50, 24, "flag", 20, white, white, .16, "slap", 0)
		is.round(c, pageW-46, 50, 24, "pause", 22, red, red, .25, "stoggle", 0)
	} else {
		if s.active() {
			is.round(c, pageW-106, 50, 24, "reset", 21, white, white, .16, "sreset", 0)
		}
		is.round(c, pageW-46, 50, 24, "play", 21, green, green, .25, "stoggle", 0)
	}
	if len(s.Laps) == 0 {
		msg := tr("Ready to start")
		if s.running() {
			msg = tr("Press the flag to record a lap")
		} else if s.active() {
			msg = tr("Stopped")
		}
		c.text(22, lapY+13, msg, 12.5, reg, 0, gray, 1)
		return
	}
	is.zone(14, lapY-6, pageW-28, 46, "laps", 0) // kółko przewija flagi
	is.drawLaps(c)
}

func (is *island) drawAppIcon(c *canvas, n *notif, x, y, sz float32) {
	if n.Icon != nil {
		c.image(n.Icon, x, y, sz, sz*.22, 1)
		return
	}
	if n.Glyph != "" {
		c.rect(x, y, sz, sz, sz*.3, white, .12)
		c.icon(n.Glyph, x+sz/2, y+sz/2, sz*.56, white, 1)
		return
	}
	pal := []rgb{{10, 132, 255}, {94, 92, 230}, {191, 90, 242}, {255, 55, 95}, {255, 159, 10}, {48, 176, 80}, {0, 150, 170}}
	k := 0
	for _, r := range n.AppName {
		k += int(r)
	}
	tile, ink := pal[k%len(pal)], pure
	if themed {
		tile, ink = orange, onAcc
	}
	c.rect(x, y, sz, sz, sz*.3, tile, 1)
	for _, r := range n.AppName {
		c.text(x+sz/2, y+sz*.68, string(r), sz*.5, semi, .5, ink, 1)
		break
	}
}

// muteH to wysokość paska wyciszania na stronie powiadomień.
func (is *island) muteH() float32 {
	h := float32(0)
	if t, _, _, _ := is.alert(); t != "" {
		h += 38
	}
	if is.quiet() || is.muteOpen {
		h += 38
	}
	if is.muteOpen {
		h += float32((min(len(is.cfg.Muted), 6)+2)/3)*34 + 24
	}
	return h
}

func (is *island) drawMute(c *canvas) {
	y := float32(46)
	if t, btn, id, hide := is.alert(); t != "" {
		c.rect(14, y, pageW-28, 32, 16, orange, .16)
		w, x := measure(btn, 13, semi)+26, float32(pageW-18)
		if hide {
			a := float32(.6)
			if is.zone(pageW-46, y+2, 28, 28, "ahide", 0) {
				a = 1
			}
			c.icon("x", pageW-32, y+16, 12, orange, a)
			x -= 32
		}
		is.pill(c, x-w, y+3, w, 26, btn, orange, onAcc, .9, id, 0)
		c.text(28, y+20.8, ellipsis(t, 13, semi, x-w-28-8), 13, semi, 0, orange, 1)
		y += 38
	}
	if is.quiet() {
		t := tr("Muted until you unmute")
		if u := is.cfg.MuteUntil; u > 0 {
			d := time.UnixMilli(u)
			t = tr("Muted until ") + d.Format("15:04")
			if d.Day() != is.t.Day() {
				t = tr("Muted until tomorrow, ") + d.Format("15:04")
			}
		}
		c.rect(14, y, pageW-28, 32, 16, orange, .16)
		c.text(28, y+20.8, t, 13, semi, 0, orange, 1)
		is.pill(c, pageW-92, y+3, 74, 26, tr("Unmute"), orange, onAcc, .9, "mute", 3)
		y += 38
	} else if is.muteOpen {
		w := float32(pageW-36-2*6) / 3
		for i, t := range []string{tr("For 1 hour"), tr("Till tomorrow"), tr("Always")} {
			is.pill(c, 18+float32(i)*(w+6), y, w, 30, t, white, white, .14, "mute", i)
		}
		y += 38
	}
	if !is.muteOpen {
		return
	}
	w := float32(pageW-36-2*6) / 3
	for i, m := range is.cfg.Muted[:min(len(is.cfg.Muted), 6)] {
		x, yy := 18+float32(i%3)*(w+6), y+float32(i/3)*34
		a := float32(.08)
		if is.zone(x, yy, w, 28, "munapp", i) {
			a = .16
		}
		c.rect(x, yy, w, 28, 14, white, a)
		c.icon("belloff", x+16, yy+14, 13, orange, 1)
		c.text(x+27, yy+18.4, ellipsis(m.Name, 12, reg, w-27-22), 12, reg, 0, white, 1)
		c.icon("x", x+w-13, yy+14, 10, white, .6)
	}
	y += float32((min(len(is.cfg.Muted), 6)+2)/3) * 34
	ga := float32(.6)
	if is.zone(18, y-2, pageW-36, 22, "mwin", 0) {
		ga = 1
	}
	c.text(22, y+12, tr("Hide Windows pop-ups: turn off only the banners  ›"), 11.5, reg, 0, white, ga)
}

func (is *island) pageNotif(c *canvas) {
	head := tr("Notifications")
	if is.muteOpen && !is.quiet() {
		head = tr("Mute notifications")
	}
	c.text(22, 33, head, 14, semi, 0, white, 1)
	mx := float32(pageW - 34)
	if len(is.notifs) > 0 {
		mx = pageW - 106
	}
	ia := float32(.6)
	if is.zone(mx-14, 15, 28, 28, "mopen", 0) || is.muteOpen {
		c.circle(mx, 29, 14, white, .14)
		ia = 1
	}
	c.icon("belloff", mx, 29, 16, map[bool]rgb{true: orange, false: white}[is.quiet()], ia)
	is.drawMute(c)
	mh := is.muteH()
	is.by += mh
	c.oy += mh * c.s
	defer func() { is.by -= mh; c.oy -= mh * c.s }()
	if len(is.notifs) == 0 {
		if is.accessBad {
			c.text(22, 62, tr("Windows isn't sharing notifications yet."), 12.5, reg, 0, gray, 1)
			is.pill(c, 20, 78, pageW-40, 34, tr("Allow in Settings"), white, white, .14, "naccess", 0)
		} else {
			c.icon("bell", pageW/2, 68, 26, white, .35)
			c.text(pageW/2, 104, tr("No new notifications"), 12.5, reg, .5, gray, 1)
		}
		return
	}
	if is.zone(pageW-84, 16-mh, 66, 26, "nclear", 0) {
		c.rect(pageW-84, 16-mh, 66, 26, 13, white, .1)
	}
	c.text(pageW-51, 33-mh, tr("Clear"), 12.5, reg, .5, gray, 1)
	for k := 0; k < 3 && k+is.scroll < len(is.notifs); k++ {
		i := k + is.scroll
		n := is.notifs[i]
		y := 46 + float32(k)*58
		if is.zone(12, y, pageW-24, 54, "nopen", i) {
			c.rect(12, y, pageW-24, 54, 16, white, .08)
		}
		is.drawAppIcon(c, n, 22, y+10, 34)
		tt := n.Title
		if tt == "" {
			tt = n.AppName
		}
		ago := fmtAgo(is.now - n.At)
		aw := measure(ago, 11, reg)
		c.text(pageW-48, y+22, ago, 11, reg, 1, gray, 1)
		c.text(68, y+23, ellipsis(tt, 13, semi, pageW-48-68-aw-8), 13, semi, 0, white, 1)
		bd := n.Body
		if bd == "" {
			bd = n.AppName
		}
		bw := float32(pageW - 48 - 68)
		if n.Chat {
			bw -= 30
		}
		if l := wrap(bd, 12.5, reg, bw, 1); len(l) > 0 {
			c.text(68, y+41, l[0], 12.5, reg, 0, gray, 1)
		}
		if n.Chat {
			ra := float32(.6)
			if is.zone(pageW-74, y+25, 26, 26, "nreply", i) {
				c.circle(pageW-61, y+38, 12, white, .16)
				ra = 1
			}
			c.icon("reply", pageW-61, y+38, 14, white, ra)
		}
		aa := float32(.4)
		if is.zone(pageW-44, y+12, 30, 30, "ndel", i) {
			c.circle(pageW-29, y+27, 12, white, .16)
			aa = 1
		}
		c.icon("x", pageW-29, y+27, 13, white, aa)
	}
	if n := len(is.notifs); n > 3 {
		h := float32(3*58 - 8)
		th := h * 3 / float32(n)
		c.rect(pageW-8, 46+(h-th)*float32(is.scroll)/float32(n-3), 3, th, 1.5, white, .3)
	}
}

// --- baner ---

func (is *island) bannerBody(n *notif) []string {
	if r := is.rep; r != nil && r.n == n && r.state == "fail" {
		return wrap(r.msg, 13, reg, pageW-72-22, 4)
	}
	if n.Update != "" {
		return is.updBannerBody(n)
	}
	return wrap(n.Body, 13, reg, pageW-72-22, 3)
}

func (is *island) bannerH(n *notif) float32 {
	if n == nil {
		return 80
	}
	h := float32(44)
	if n.Title != "" {
		h += 18
	}
	h += float32(len(is.bannerBody(n)))*17 + 12 + 34 + 14
	return max(h, 124)
}

func (is *island) drawBanner(c *canvas, n *notif) {
	H := is.bannerH(n)
	is.zone(0, 0, pageW, H, "bopen", 0)
	is.drawAppIcon(c, n, 20, 20, 40)
	when := fmtAgo(is.now - n.At)
	src := n.AppName
	if n.Where != "" {
		src += " · " + tr(n.Where)
	}
	c.text(72, 33, ellipsis(src, 12, reg, pageW-72-88), 12, reg, 0, gray, 1)
	tx := float32(pageW - 24)
	if !n.Own && !n.Sticky && (is.rep == nil || is.rep.n != n) {
		tx = pageW - 48
		ma := float32(.5)
		if is.zone(pageW-45, 15, 28, 28, "bmute", 0) {
			c.circle(pageW-31, 29, 13, white, .14)
			ma = 1
		}
		c.icon("belloff", pageW-31, 29, 15, white, ma)
	}
	c.text(tx, 33, when, 12, reg, 1, gray, 1)
	y := float32(52)
	if n.Title != "" {
		c.text(72, y, ellipsis(n.Title, 14.5, semi, pageW-72-22), 14.5, semi, 0, white, 1)
		y += 18
	}
	for _, l := range is.bannerBody(n) {
		c.text(72, y, l, 13, reg, 0, soft, 1)
		y += 17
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
		bs = []b{{tr("Back"), "rback", 0}, {tr("Open app"), "ropen", 0}, {tr("Close"), "rcancel", 0}}
	}
	switch {
	case bs != nil:
	case n.Kind == "water":
		bs = []b{{tr("Drink"), "wdrink", 1}, {tr("In 15 min"), "wsnooze", 0}}
	case n.Kind == "call":
		is.drawCallButtons(c, y)
		return
	case n.Update != "":
		is.updBanner(c, y)
		return
	case n.Chat:
		bs = []b{{tr("Reply"), "breply", 0}, {tr("Open"), "bopen", 0}, {tr("Ignore"), "bignore", 0}}
	case n.Undo != nil:
		bs = []b{{tr("Undo"), "bundo", 0}, {"OK", "bclose", 0}}
	case n.Own && n.URI != "":
		bs = []b{{tr("Open Settings"), "bopen", 0}, {tr("Not now"), "bclose", 0}}
	case n.Own:
		bs = []b{{"OK", "bclose", 0}}
	case len(n.Actions) > 0:
		for i, t := range n.Actions[:min(3, len(n.Actions))] {
			bs = append(bs, b{t, "bact", i})
		}
		if len(bs) < 3 && !n.Sticky {
			bs = append(bs, b{tr("Dismiss"), "bclose", 0})
		}
	default:
		bs = []b{{tr("Open"), "bopen", 0}, {tr("Dismiss"), "bclose", 0}}
	}
	w := (pageW - 36 - 8*float32(len(bs)-1)) / float32(len(bs))
	for i, q := range bs {
		is.pill(c, 18+float32(i)*(w+8), y, w, 34, q.t, white, white, .14, q.id, q.arg)
	}
}

// drawReply rysuje pole odpowiedzi w miejscu przycisków banera.
func (is *island) drawReply(c *canvas, r *reply, y float32) {
	is.zone(0, 0, pageW, y+48, "page", 0)
	if r.state == "open" || r.state == "type" { // cofnij do wyboru: Reply / Open / Ignore
		is.round(c, 35, y+17, 17, "back", 17, white, white, .12, "rback", 0)
	}
	if r.state != "type" {
		t, al := tr("Opening chat…"), float32(.7)
		switch r.state {
		case "send":
			t = tr("Sending…")
		case "ok":
			t, al = tr("Sent"), 1
			w := measure(t, 13.5, semi)
			c.icon("check", pageW/2-w/2-14, y+17, 17, green, 1)
		}
		c.text(pageW/2, y+21.6, t, 13.5, semi, .5, white, al)
		return
	}
	const fx, fw = 18 + 42, pageW - 36 - 2*42
	ba := float32(.12)
	if is.zone(fx, y, fw, 34, "rfield", 0) || is.focused {
		ba = .17
	}
	c.rect(fx, y, fw, 34, 17, white, ba)
	e := &r.ed
	if len(e.txt) == 0 {
		who := r.n.Title
		if who == "" {
			who = r.n.AppName
		}
		c.text(fx+16, y+21.8, ellipsis(tr("Reply to ")+who, 13, reg, fw-32), 13, reg, 0, gray, 1)
	}
	t, cx := e.visible(13, fw-34)
	if e.all && len(t) > 0 {
		c.rect(fx+14, y+7, measure(t, 13, reg)+4, 20, 4, blue, .7)
	}
	c.text(fx+16, y+21.8, t, 13, reg, 0, white, 1)
	if is.focused && !e.all && math.Mod(is.anim, 1) < .55 {
		c.rect(fx+16+cx, y+8, 1.6, 18, .8, white, 1)
	}
	if len(splitWords(e.String())) > 0 {
		is.round(c, pageW-35, y+17, 17, "send", 17, blue, onBlue, .9, "rsend", 0)
	} else {
		c.circle(pageW-35, y+17, 17, white, .1)
		c.icon("send", pageW-35, y+17, 17, white, .35)
	}
}

func (is *island) drawRing(c *canvas) {
	is.zone(0, 0, pageW, 80, "page", 0)
	p := float32(.5 + .5*math.Sin(is.anim*6))
	c.circle(42, 40, 23+2.5*p, orange, .25)
	c.circle(42, 40, 22, orange, 1)
	sx := float32(math.Sin(is.anim*38)) * 1.2 * p
	t1, t2, ic, b1, b2 := tr("Timer"), tr("Time's up"), "timer", tr("Repeat"), tr("Stop")
	if is.ring != "timer" {
		var a alarm
		if is.ringAlarm < len(is.cfg.Alarms) {
			a = is.cfg.Alarms[is.ringAlarm]
		}
		t1, t2, ic, b1, b2 = tr("Alarm"), fmt.Sprintf("%02d:%02d", a.H, a.M), "alarm", tr("Snooze"), tr("Stop")
	}
	if is.ring != "timer" && is.ringAlarm < len(is.cfg.Alarms) && is.cfg.Alarms[is.ringAlarm].Label != "" {
		t1 = is.cfg.Alarms[is.ringAlarm].Label
	}
	c.icon(ic, 42+sx, 40, 24, onAcc, 1)
	c.text(78, 36, ellipsis(t1, 15.5, semi, 96), 15.5, semi, 0, white, 1)
	c.text(78, 56, t2, 13.5, reg, 0, gray, 1)
	is.pill(c, pageW-18-80-8-84, 22, 84, 36, b1, white, white, .16, "ringagain", 0)
	is.pill(c, pageW-18-80, 22, 80, 36, b2, orange, onAcc, .94, "ringstop", 0)
}
