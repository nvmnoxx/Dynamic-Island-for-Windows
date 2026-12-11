package main

// Personalizacja wyglądu: kolory, krycie, rogi, wielkość, odstęp od krawędzi, położenie, okładka.

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type look struct {
	Bg      string  `json:"tlo"`
	Accent  string  `json:"akcent"`
	Opacity float32 `json:"krycie"`
	Corner  float32 `json:"rogi"`
	Size    float32 `json:"wielkosc"`
	Gap     float32 `json:"odstep"`
	Pos     float32 `json:"polozenie"` // -1 lewo, 0 środek, 1 prawo
	Round   bool    `json:"okragla_okladka"`
	BlurOn  bool    `json:"rozmyj_tlo"`
	Blur    float32 `json:"rozmycie"`
	Notch   bool    `json:"wciecie"`          // wycięcie przyklejone do górnej krawędzi zamiast pływającej wyspy
	Nav     int     `json:"nawigacja"`        // na dole: navIconsStyle, navDotsStyle albo navNone
	Dots    bool    `json:"kropki,omitempty"` // dawne ustawienie (1.3): kropki zamiast ikon, przenoszone do Nav
}

// style nawigacji na dole rozwiniętej wyspy
const (
	navIconsStyle = iota // ikony stron
	navDotsStyle         // kreska i kropki
	navNone              // bez nawigacji: strony zmienia Ctrl + kółko
)

func defaultLook() look {
	return look{Bg: "000000", Accent: "FF9F0A", Opacity: 1, Corner: 1, Size: 1, Gap: 8, Blur: .5}
}

var bgColors = []string{"000000", "1C1C1E", "14213D", "2B1B3D", "12302A", "F2F2F7"}
var accentColors = []string{"FF9F0A", "0A84FF", "30D158", "FF375F", "BF5AF2", "FFD60A"}

// kolory motywu, wyliczane z tła przed każdą klatką
var (
	pure                        = rgb{255, 255, 255}
	blue, onGreen, onBlue, knob rgb
	themed                      bool // wybrano inny akcent niż domyślny
	bgCol                       = rgb{}
	soft                        = rgb{205, 205, 212}
	onAcc                       = rgb{}
	placeH                      = rgb{58, 58, 64}
)

func parseHex(s string) (rgb, bool) {
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	var v uint32
	if len(s) != 6 {
		return rgb{}, false
	}
	for _, r := range strings.ToUpper(s) {
		switch {
		case r >= '0' && r <= '9':
			v = v<<4 | uint32(r-'0')
		case r >= 'A' && r <= 'F':
			v = v<<4 | uint32(r-'A'+10)
		default:
			return rgb{}, false
		}
	}
	return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

func hexOf(c rgb) string { return fmt.Sprintf("%02X%02X%02X", c.r, c.g, c.b) }

func lum(c rgb) float32 {
	return (.299*float32(c.r) + .587*float32(c.g) + .114*float32(c.b)) / 255
}

func blend(a, b rgb, t float32) rgb {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t + .5) }
	return rgb{f(a.r, b.r), f(a.g, b.g), f(a.b, b.b)}
}

func (l *look) fix() {
	d := defaultLook()
	if l.Dots { // ustawienie z 1.3
		if l.Nav == navIconsStyle {
			l.Nav = navDotsStyle
		}
		l.Dots = false
	}
	if l.Nav < navIconsStyle || l.Nav > navNone {
		l.Nav = navIconsStyle
	}
	if _, ok := parseHex(l.Bg); !ok {
		l.Bg = d.Bg
	}
	if _, ok := parseHex(l.Accent); !ok {
		l.Accent = d.Accent
	}
	for i := range sliders {
		s := &sliders[i]
		p := s.at(l)
		if !(*p >= s.lo && *p <= s.hi) {
			*p = *s.at(&d)
		}
	}
}

func (l *look) apply() {
	bgCol, _ = parseHex(l.Bg)
	orange, _ = parseHex(l.Accent)
	white = rgb{255, 255, 255}
	if lum(bgCol) > .55 {
		white = rgb{18, 18, 20}
	}
	// im bardziej przezroczysta wyspa, tym jaśniejszy szary tekst, żeby nie ginął w tle
	gray, soft, placeH = blend(white, bgCol, .41*(.3+.7*l.Opacity)), blend(white, bgCol, .19), blend(white, bgCol, .77)
	onAcc = rgb{}
	if lum(orange) < .42 {
		onAcc = pure
	}
	// pierwszy akcent to dotychczasowe kolory; każdy inny barwi wszystkie kolorowe elementy
	themed = !strings.EqualFold(l.Accent, accentColors[0])
	green, red, blue = rgb{48, 209, 88}, rgb{255, 69, 58}, rgb{10, 132, 255}
	onGreen, onBlue, knob = rgb{}, pure, pure
	if themed {
		green, red, blue = orange, orange, orange
		onGreen, onBlue = onAcc, onAcc
		if lum(orange) > .85 {
			knob = rgb{44, 44, 48} // biała gałka zniknęłaby na jasnym akcencie
		}
	}
}

// --- suwaki ustawień ---

type slider struct {
	name         string
	lo, hi, step float32
	late         bool // zastosuj dopiero po puszczeniu, bo wyspa rusza się pod kursorem
	at           func(l *look) *float32
	show         func(v float32) string
}

func pct(v float32) string { return fmt.Sprintf("%d%%", int(v*100+.5)) }

var sliders = []slider{
	{"Opacity", .4, 1, .05, false, func(l *look) *float32 { return &l.Opacity }, pct},
	{"Blur", .05, 1, .05, false, func(l *look) *float32 { return &l.Blur }, pct},
	{"Corners", 0, 1, .05, false, func(l *look) *float32 { return &l.Corner }, pct},
	{"Size", .7, 1.6, .05, true, func(l *look) *float32 { return &l.Size }, pct},
	{"Edge gap", 0, 80, 1, false, func(l *look) *float32 { return &l.Gap }, func(v float32) string { return fmt.Sprintf("%d px", int(v+.5)) }},
	{"Position", -1, 1, .05, true, func(l *look) *float32 { return &l.Pos }, func(v float32) string {
		switch n := int(math.Round(math.Abs(float64(v)) * 100)); {
		case n == 0:
			return tr("Center")
		case v < 0:
			return fmt.Sprintf(tr("Left %d"), n)
		default:
			return fmt.Sprintf(tr("Right %d"), n)
		}
	}},
}

const (
	slX    = 104
	slW    = 186
	blurSl = 1 // numer suwaka rozmycia; przed nim jest przełącznik
)

func sliderPos(i int) (x, w float32) {
	if i == blurSl {
		return slX + 54, slW - 54
	}
	return slX, slW
}

func (s *slider) snap(v float32) float32 {
	v = float32(math.Round(float64((v-s.lo)/s.step)))*s.step + s.lo
	if abs(v) < s.step/3 {
		v = 0
	}
	return min(max(v, s.lo), s.hi)
}

// setSlider ustawia wartość; stay trzyma ustawienia otwarte, gdy wyspa odjedzie spod kursora.
func (is *island) setSlider(i int, v float32) {
	s := &sliders[i]
	*s.at(&is.cfg.Look) = s.snap(v)
	if i == blurSl && !is.cfg.Look.BlurOn {
		is.setBlur(true)
	}
	is.stay = is.now + 3000
	is.p.Save()
}

// notchEar: promień wklęsłych „uszu”, którymi wycięcie przechodzi w górną krawędź ekranu.
const notchEar = 8

// top: odstęp od górnej krawędzi; wycięcie zawsze jej dotyka.
func (is *island) top() float32 {
	if is.cfg.Look.Notch {
		return 0
	}
	return is.cfg.Look.Gap
}

// ear: promień „uszu” wycięcia (0 dla wyspy); maleją razem z rogami i rosną przy zmianie stylu.
func (is *island) ear() float32 {
	return notchEar * is.cfg.Look.Corner * clamp01(is.nt.v/100)
}

// bubGap: odstęp kółka drugiej czynności od wyspy; przy wycięciu mieszczą się między nimi „uszy” obu kształtów.
func (is *island) bubGap() float32 { return max(8, 4+2*is.ear()) }

// shift to przesunięcie środka wyspy względem środka ekranu o szerokości W.
func (is *island) shift(W float32) float32 {
	al := (is.pos.v/100 + 1) / 2
	if al == .5 {
		return 0
	}
	g, w := is.cfg.Look.Gap+is.ear(), is.w.v
	c := g + al*(W-2*g-w) + w/2
	if is.bub.v > 1 {
		c = min(c, W-g-w/2-is.bub.v/100*(is.bubGap()+is.bubH()))
	}
	return c - W/2
}

// maxPageH: najwyższa treść strony (pageH zakładki Wygląd w ustawieniach); razem z paskami to maxFullH.
// Wyspa nigdy nie rośnie tak, żeby ustawienia wyszły poza ekran.
const maxPageH = 522

// sizeBoost: „100%” wielkości w ustawieniach to naprawdę 105%; suwak dalej pokazuje 100%.
const sizeBoost = 1.05

func (is *island) zoomFor(screenH float32) float32 {
	z := is.zoom.v / 100 * sizeBoost
	return max(min(z, screenH/(maxFullH+is.top()+12)), .5)
}

// --- wpisywanie koloru ---

func (is *island) endHexEdit(keep bool) {
	if is.hexed == nil {
		return
	}
	if c, ok := parseHex(is.hexed.String()); keep && ok {
		is.setColor(is.hexFor, hexOf(c))
	}
	is.hexed = nil
	is.leftAt = is.now
	is.setFocus(false)
}

func (is *island) setColor(which int, hex string) {
	if which == 0 {
		is.cfg.Look.Bg = hex
	} else {
		is.cfg.Look.Accent = hex
	}
	is.p.Save()
}

// --- zakładka Appearance ---

// zakładki ustawień w kolejności na pasku
var setTabs = []struct {
	name string
	id   int
}{{"General", tabGeneral}, {"Display", 0}, {"Appearance", 1}, {"Discord", 2}, {"Updates", tabUpdates}}

func (is *island) tabs(c *canvas) {
	const bw = pageW - 36 - 38 // zakładki; po prawej przycisk okna ustawień
	c.rect(18, 14, bw, 32, 16, white, .08)
	is.round(c, pageW-34, 30, 16, "window", 16, white, white, .08, "swopen", 0)
	// szerokość według napisu, żeby zmieściło się pięć zakładek
	tw := make([]float32, len(setTabs))
	sum := float32(0)
	for k, t := range setTabs {
		tw[k] = measure(tr(t.name), 12, semi)
		sum += tw[k]
	}
	pad := (bw - sum) / float32(len(setTabs))
	x := float32(18)
	for k, t := range setTabs {
		w := tw[k] + pad
		if pad < 8 {
			w = float32(bw) / float32(len(setTabs))
		}
		hot := is.zone(x, 14, w, 32, "stab", t.id)
		al := float32(.6)
		if is.setTab == t.id {
			c.rect(x+2, 16, w-4, 28, 14, white, .16)
			al = 1
		} else if hot {
			al = .85
		}
		c.text(x+w/2, 34.4, ellipsis(tr(t.name), 12, semi, w-6), 12, semi, .5, white, al)
		if t.id == tabUpdates && is.upd.state == "new" && is.setTab != t.id { // czeka nowa wersja
			c.circle(x+w/2+min(tw[k], w-6)/2+4, 24, 3, orange, 1)
		}
		x += w
	}
}

// choice rysuje wiersz z kilkoma przyciskami, z których wybrany jest jeden.
func (is *island) choice(c *canvas, y float32, label, id string, opts, icons []string, sel int) {
	c.text(22, y+21, label, 13, reg, 0, white, 1)
	n := float32(len(opts))
	w := (pageW - 18 - 104 - 6*(n-1)) / n
	for i, t := range opts {
		x := 104 + float32(i)*(w+6)
		on := i == sel
		ba := float32(.07)
		if is.zone(x, y, w, 32, id, i) {
			ba = .12
		}
		if on {
			ba = .2
		}
		c.rect(x, y, w, 32, 16, white, ba)
		al := map[bool]float32{true: 1, false: .6}[on]
		// ikona z napisem na środku przycisku
		t = ellipsis(t, 13, semi, w-30)
		sx := x + (w-26-measure(t, 13, semi))/2
		c.icon(icons[i], sx+10, y+16, 20, white, al*.9)
		c.text(sx+26, y+20.6, t, 13, semi, 0, white, al)
	}
}

func (is *island) pageLook(c *canvas) {
	l := &is.cfg.Look
	y := float32(56)
	is.choice(c, y, tr("Style"), "style", []string{tr("Island"), tr("Notch")}, []string{"island", "notch"}, map[bool]int{false: 0, true: 1}[l.Notch])
	y += 40
	for k, r := range []struct {
		t   string
		cur string
		set []string
	}{{"Background", l.Bg, bgColors}, {"Accent", l.Accent, accentColors}} {
		c.text(22, y+20, tr(r.t), 13, reg, 0, white, 1)
		for i, h := range r.set {
			cx, cy := 115+float32(i)*27, y+15.5
			col, _ := parseHex(h)
			hot := is.zone(cx-13, cy-14, 27, 28, "color", k*10+i)
			if strings.EqualFold(h, r.cur) {
				c.ring(cx, cy, 11.6, 2, 1, white, .95)
			} else if hot {
				c.ring(cx, cy, 11.6, 1.6, 1, white, .4)
			}
			c.circle(cx, cy, 8.6, white, .28)
			if k == 1 && i == 0 { // domyślny: kilka kolorów naraz
				for j, q := range []rgb{{48, 209, 88}, {10, 132, 255}, {255, 69, 58}, {255, 159, 10}} {
					c.pie(cx, cy, 8, float32(j)/4, float32(j+1)/4, q)
				}
				continue
			}
			c.circle(cx, cy, 8, col, 1)
		}
		x, w := float32(276), float32(78)
		ba, tx := float32(.1), "#"+r.cur
		if k == 1 && !themed {
			tx = tr("Default")
		}
		if is.zone(x, y+2, w, 27, "hex", k) {
			ba = .16
		}
		if e := is.hexed; e != nil && is.hexFor == k {
			ba, tx = .2, "#"+e.String()
			c.rect(x+12+measure(tx, 12.5, reg)+1, y+8, 1.5, 15, .7, white, map[bool]float32{true: 1, false: 0}[math.Mod(is.anim, 1) < .55])
		}
		c.rect(x, y+2, w, 27, 13.5, white, ba)
		c.text(x+12, y+20, tx, 12.5, reg, 0, white, 1)
		y += 33
	}
	for i := range sliders {
		s := &sliders[i]
		v := *s.at(l)
		th := float32(4)
		drag := is.dragging && is.dragSl == i+1
		if drag {
			v = is.slVal
		}
		X, W := sliderPos(i)
		c.text(22, y+19, tr(s.name), 13, reg, 0, white, 1)
		al, val := c.alpha, s.show(v)
		if i == blurSl {
			if is.noBlur {
				c.text(slX, y+19, tr("Not available on this PC"), 12.5, reg, 0, gray, 1)
				y += 29
				continue
			}
			is.zone(slX-6, y, 46, 29, "blur", 0)
			is.toggleAt(c, slX+18, y+14.5, l.BlurOn)
			if !l.BlurOn {
				val = tr("Off")
				c.alpha *= .4
			}
		}
		if is.zone(X-10, y, W+20, 29, "slider", i) || drag {
			th = 6
		}
		f := (v - s.lo) / (s.hi - s.lo)
		c.rect(X, y+14.5-th/2, W, th, th/2, white, .2)
		if s.lo < 0 { // suwak od środka
			a, b := min(f, .5), max(f, .5)
			c.rect(X+W*a, y+14.5-th/2, W*(b-a), th, th/2, white, .9)
		} else if f > 0 {
			c.rect(X, y+14.5-th/2, max(th, W*f), th, th/2, white, .9)
		}
		c.circle(X+W*f, y+14.5, 7.5, bgCol, 1)
		c.circle(X+W*f, y+14.5, 6.5, white, 1)
		c.alpha = al
		c.text(pageW-20, y+19, val, 12.5, reg, 1, gray, 1)
		y += 29
	}
	y += 4
	is.choice(c, y, tr("Cover art"), "cover", []string{tr("Square"), tr("Round")}, []string{"square", "round"}, map[bool]int{false: 0, true: 1}[l.Round])
	y += 38
	is.choice(c, y, tr("Navigation"), "navstyle", []string{tr("Icons"), tr("Dots"), tr("None")}, []string{"navi", "navd", "navn"}, l.Nav)
	y += 36
	c.text(pageW/2, y+12, ellipsis(tr("Ctrl + scroll wheel switches pages anywhere on the island"), 11.5, reg, pageW-36), 11.5, reg, .5, gray, 1)
	y += 24
	is.pill(c, 18, y, pageW-36, 30, tr("Reset to default"), white, white, .09, "lookreset", 0)
	if is.now < is.blurNote && is.blurOn() {
		c.text(pageW/2, y+50, tr("With blur on, screenshots and recordings don't show the island"), 11.5, reg, .5, orange, 1)
		return
	}
	is.credits(c, y+30)
}

// pageDiscord: połączenie, dzięki któremu odpowiedź trafia dokładnie tam, skąd przyszła wiadomość.
func (is *island) pageDiscord(c *canvas) {
	c.text(22, 72, tr("Exact replies"), 14, semi, 0, white, 1)
	d := &is.dc
	if is.discordLinked() {
		t, col := tr("Waiting for Discord to start…"), gray
		if d.state == "on" {
			t, col = tr("Connected"), green
			if d.info != "" {
				t += tr(" as ") + d.info
			}
		}
		c.circle(27, 96, 4, col, 1)
		c.text(38, 100.4, ellipsis(t, 13, reg, pageW-60), 13, reg, 0, white, 1)
		y := float32(128)
		for _, l := range wrap(tr("Replies go exactly where the person wrote to you: any server, any channel or a private chat."), 12.5, reg, pageW-44, 4) {
			c.text(22, y, l, 12.5, reg, 0, gray, 1)
			y += 17
		}
		last := tr("No notifications from Discord since the start")
		if is.dcCount > 0 {
			last = tr("Last notification from Discord: ") + time.UnixMilli(is.dcLast).Format("15:04")
		}
		c.text(22, y+6, last, 12.5, reg, 0, white, 1)
		y += 22
		is.pill(c, 18, y+2, pageW-36, 32, tr("Disconnect"), white, white, .1, "doff", 0)
		return
	}
	c.text(22, 91, tr("For private chats and every server. You don't need your own."), 11.5, reg, 0, gray, 1)
	y := float32(114)
	for _, l := range []string{tr("1.  In the Developer Portal, click New Application"), tr("2.  Open OAuth2 and add the redirect http://localhost"), tr("3.  Paste the Application ID and Client Secret here")} {
		c.text(22, y, l, 12.5, reg, 0, soft, 1)
		y += 19
	}
	is.pill(c, 18, y-4, pageW-36, 30, tr("Open Developer Portal"), white, white, .12, "dportal", 0)
	y += 34
	for i, e := range []*editor{&d.id, &d.secret} {
		ba := float32(.09)
		if is.zone(18, y, pageW-36, 32, "dfield", i+1) {
			ba = .14
		}
		ed := is.dced == i+1
		if ed {
			ba = .18
		}
		c.rect(18, y, pageW-36, 32, 16, white, ba)
		t := e.String()
		if i == 1 {
			t = strings.Repeat("•", len(e.txt))
		}
		if t == "" && !ed {
			c.text(34, y+20.6, []string{"Application ID", "Client Secret"}[i], 13, reg, 0, gray, 1)
		} else {
			if ed && e.all && t != "" {
				c.rect(32, y+6, measure(t, 12.5, reg)+4, 20, 4, blue, .6)
			}
			c.text(34, y+20.6, t, 12.5, reg, 0, white, 1)
			if ed && math.Mod(is.anim, 1) < .55 {
				c.rect(35+measure(t, 12.5, reg), y+8, 1.6, 16, .8, white, 1)
			}
		}
		y += 38
	}
	switch d.state {
	case "wait", "auth":
		t := tr("Connecting…")
		if d.state == "auth" {
			t = tr("Click Authorize in the Discord window")
		}
		c.text(pageW/2, y+20.6, t, 13, semi, .5, white, .8)
	default:
		is.pill(c, 18, y, pageW-36, 32, tr("Connect"), orange, onAcc, .94, "dconnect", 0)
	}
	if d.state == "error" {
		for i, l := range wrap(tr(d.info), 12, reg, pageW-44, 2) {
			c.text(22, y+50+float32(i)*16, l, 12, reg, 0, orange, 1)
		}
	}
}

func (is *island) credits(c *canvas, y float32) {
	c.text(pageW/2, y+20, appName+" "+appVersion+" · Created by "+appAuthor, 11.5, reg, .5, gray, 1)
}
