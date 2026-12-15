package widget

// Personalizacja wyglądu: kolory, krycie, rogi, wielkość, odstęp od krawędzi, położenie, okładka.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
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
	Font    int     `json:"czcionka"`         // gfx.FamSystem, gfx.FamNothing albo gfx.FamMono
	Grad    int     `json:"gradient"`         // tło jako gradient: gfx.GradOff, GradVertical, GradHorizontal, GradDiagonal
	Bg2     string  `json:"tlo2"`             // drugi kolor gradientu
}

// style nawigacji na dole rozwiniętej wyspy
const (
	navIconsStyle = iota // ikony stron
	navDotsStyle         // kreska i kropki
	navNone              // bez nawigacji: strony zmienia Ctrl + kółko
)

func defaultLook() look {
	return look{Bg: "000000", Accent: "FF9F0A", Opacity: 1, Corner: 1, Size: 1, Gap: 8, Blur: .5, Bg2: bg2Colors[0]}
}

var bgColors = []string{"000000", "1C1C1E", "14213D", "2B1B3D", "12302A", "F2F2F7"}
var accentColors = []string{"FF9F0A", "0A84FF", "30D158", "FF375F", "BF5AF2", "FFD60A"}

// bg2Colors: drugi kolor gradientu tła (ciemne do ciemnych motywów, dwa jasne do jasnych).
var bg2Colors = []string{"2D1B69", "0F3443", "5B247A", "1A3A2E", "4A1C1C", "1C2B4A", "FFE1EA", "DCEBFF"}

// kolory motywu, wyliczane z tła przed każdą klatką
var (
	pure                        = gfx.RGB{R: 255, G: 255, B: 255}
	blue, onGreen, onBlue, knob gfx.RGB
	habitPalette                []gfx.RGB // kolory nawyków (habitColors albo sam akcent)
	themed                      bool      // wybrano inny akcent niż domyślny
	bgCol                       = gfx.RGB{}
	grad0, grad1                gfx.RGB // tło wyspy: gradient od grad0 do grad1 (bez gradientu oba równe bgCol)
	gradDir                     int
	soft                        = gfx.RGB{R: 205, G: 205, B: 212}
	onAcc                       = gfx.RGB{}
	placeH                      = gfx.RGB{R: 58, G: 58, B: 64}
)

func parseHex(s string) (gfx.RGB, bool) {
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	var v uint32
	if len(s) != 6 {
		return gfx.RGB{}, false
	}
	for _, r := range strings.ToUpper(s) {
		switch {
		case r >= '0' && r <= '9':
			v = v<<4 | uint32(r-'0')
		case r >= 'A' && r <= 'F':
			v = v<<4 | uint32(r-'A'+10)
		default:
			return gfx.RGB{}, false
		}
	}
	return gfx.RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}, true
}

func hexOf(c gfx.RGB) string { return fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B) }

func lum(c gfx.RGB) float32 {
	return (.299*float32(c.R) + .587*float32(c.G) + .114*float32(c.B)) / 255
}

func blend(a, b gfx.RGB, t float32) gfx.RGB {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t + .5) }
	return gfx.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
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
	if l.Font < 0 || l.Font >= gfx.FamN {
		l.Font = gfx.FamSystem
	}
	if _, ok := parseHex(l.Bg2); !ok {
		l.Bg2 = bg2Colors[0]
	}
	if l.Grad < gfx.GradOff || l.Grad > gfx.GradDiagonal {
		l.Grad = gfx.GradOff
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

func (l *look) Apply() {
	gfx.Family = l.Font
	bgCol, _ = parseHex(l.Bg)
	grad0, grad1, gradDir = bgCol, bgCol, gfx.GradOff
	if c2, ok := parseHex(l.Bg2); ok && l.Grad != gfx.GradOff {
		// tło z gradientem; tam, gdzie potrzebny jeden kolor tła (kontrast tekstu, obwódki), środek gradientu
		grad1, gradDir = c2, l.Grad
		bgCol = blend(grad0, grad1, .5)
	}
	orange, _ = parseHex(l.Accent)
	White = gfx.RGB{R: 255, G: 255, B: 255}
	if lum(bgCol) > .55 {
		White = gfx.RGB{R: 18, G: 18, B: 20}
	}
	// im bardziej przezroczysta wyspa, tym jaśniejszy szary tekst, żeby nie ginął w tle
	gray, soft, placeH = blend(White, bgCol, .41*(.3+.7*l.Opacity)), blend(White, bgCol, .19), blend(White, bgCol, .77)
	onAcc = gfx.RGB{}
	if lum(orange) < .42 {
		onAcc = pure
	}
	// pierwszy akcent to dotychczasowe kolory; każdy inny barwi wszystkie kolorowe elementy
	themed = !strings.EqualFold(l.Accent, accentColors[0])
	green, red, blue = gfx.RGB{R: 48, G: 209, B: 88}, gfx.RGB{R: 255, G: 69, B: 58}, gfx.RGB{R: 10, G: 132, B: 255}
	onGreen, onBlue, knob = gfx.RGB{}, pure, pure
	habitPalette = habitPalette[:0]
	for _, h := range habitColors {
		c, _ := parseHex(h)
		if themed {
			c = orange
		}
		habitPalette = append(habitPalette, c)
	}
	if themed {
		green, red, blue = orange, orange, orange
		onGreen, onBlue = onAcc, onAcc
		if lum(orange) > .85 {
			knob = gfx.RGB{R: 44, G: 44, B: 48} // biała gałka zniknęłaby na jasnym akcencie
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
	{"Corners", 0, 2, .05, false, func(l *look) *float32 { return &l.Corner }, pct}, // ponad 100%: bardziej zaokrąglona
	{"Size", .7, 1.6, .05, true, func(l *look) *float32 { return &l.Size }, pct},
	{"Edge gap", 0, 80, 1, false, func(l *look) *float32 { return &l.Gap }, func(v float32) string { return fmt.Sprintf("%d px", int(v+.5)) }},
	{"Position", -1, 1, .05, true, func(l *look) *float32 { return &l.Pos }, func(v float32) string {
		switch n := int(math.Round(math.Abs(float64(v)) * 100)); {
		case n == 0:
			return Tr("Center")
		case v < 0:
			return fmt.Sprintf(Tr("Left %d"), n)
		default:
			return fmt.Sprintf(Tr("Right %d"), n)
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
func (is *Island) setSlider(i int, v float32) {
	s := &sliders[i]
	*s.at(&is.Cfg.Look) = s.snap(v)
	if i == blurSl && !is.Cfg.Look.BlurOn {
		is.setBlur(true)
	}
	is.stay = is.Now + 3000
	is.p.Save()
}

// notchEar: promień wklęsłych „uszu”, którymi wycięcie przechodzi w górną krawędź ekranu.
const notchEar = 8

// top: odstęp od górnej krawędzi; wycięcie zawsze jej dotyka.
func (is *Island) top() float32 {
	if is.Cfg.Look.Notch {
		return 0
	}
	return is.Cfg.Look.Gap
}

// ear: promień „uszu” wycięcia (0 dla wyspy); maleją razem z rogami i rosną przy zmianie stylu.
func (is *Island) ear() float32 {
	return notchEar * is.Cfg.Look.Corner * gfx.Clamp01(is.nt.v/100)
}

// bubGap: odstęp kółka drugiej czynności od wyspy; przy wycięciu mieszczą się między nimi „uszy” obu kształtów.
func (is *Island) bubGap() float32 { return max(8, 4+2*is.ear()) }

// shift to przesunięcie środka wyspy względem środka ekranu o szerokości W.
func (is *Island) Shift(W float32) float32 {
	al := (is.pos.v/100 + 1) / 2
	if al == .5 {
		return 0
	}
	g, w := is.Cfg.Look.Gap+is.ear(), is.W.v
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

func (is *Island) ZoomFor(screenH float32) float32 {
	z := is.zoom.v / 100 * sizeBoost
	need := float32(maxFullH)
	if is.tabOn(pgShelf) { // gęsta siatka plików może być wyższa niż ustawienia
		need = max(need, is.fullH(pgShelf))
	}
	return max(min(z, screenH/(need+is.top()+12)), .5)
}

// --- wpisywanie koloru ---

func (is *Island) endHexEdit(keep bool) {
	if is.hexed == nil {
		return
	}
	if c, ok := parseHex(is.hexed.String()); keep && ok {
		is.setColor(is.hexFor, hexOf(c))
	}
	is.hexed = nil
	is.LeftAt = is.Now
	is.setFocus(false)
}

func (is *Island) setColor(which int, hex string) {
	switch which {
	case 0:
		is.Cfg.Look.Bg = hex
	case 2: // drugi kolor gradientu; wybór koloru włącza gradient
		is.Cfg.Look.Bg2 = hex
		if is.Cfg.Look.Grad == gfx.GradOff {
			is.Cfg.Look.Grad = gfx.GradVertical
		}
	default:
		is.Cfg.Look.Accent = hex
	}
	is.p.Save()
}

// --- zakładka Appearance ---

// zakładki ustawień w kolejności na pasku
var setTabs = []struct {
	name string
	id   int
}{{"General", tabGeneral}, {"Display", 0}, {"Appearance", 1}, {"Discord", 2}, {"Updates", tabUpdates}}

func (is *Island) tabs(c *gfx.Canvas) {
	const bw = pageW - 36 - 38 // zakładki; po prawej przycisk okna ustawień
	c.Rect(18, 14, bw, 32, 16, White, .08)
	is.round(c, pageW-34, 30, 16, "window", 16, White, White, .08, "swopen", 0)
	// szerokość według napisu, żeby zmieściło się pięć zakładek
	tw := make([]float32, len(setTabs))
	sum := float32(0)
	for k, t := range setTabs {
		tw[k] = gfx.Measure(Tr(t.name), 12, gfx.Semi)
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
			c.Rect(x+2, 16, w-4, 28, 14, White, .16)
			al = 1
		} else if hot {
			al = .85
		}
		c.Text(x+w/2, 34.4, gfx.Ellipsis(Tr(t.name), 12, gfx.Semi, w-6), 12, gfx.Semi, .5, White, al)
		if t.id == tabUpdates && is.upd.state == "new" && is.setTab != t.id { // czeka nowa wersja
			c.Circle(x+w/2+min(tw[k], w-6)/2+4, 24, 3, orange, 1)
		}
		x += w
	}
}

// choice rysuje wiersz z kilkoma przyciskami, z których wybrany jest jeden.
func (is *Island) choice(c *gfx.Canvas, y float32, label, id string, opts, icons []string, sel int) {
	c.Text(22, y+21, label, 13, gfx.Reg, 0, White, 1)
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
		c.Rect(x, y, w, 32, 16, White, ba)
		al := map[bool]float32{true: 1, false: .6}[on]
		// ikona z napisem na środku przycisku
		t = gfx.Ellipsis(t, 13, gfx.Semi, w-30)
		sx := x + (w-26-gfx.Measure(t, 13, gfx.Semi))/2
		c.Icon(icons[i], sx+10, y+16, 20, White, al*.9)
		c.Text(sx+26, y+20.6, t, 13, gfx.Semi, 0, White, al)
	}
}

func (is *Island) pageLook(c *gfx.Canvas) {
	l := &is.Cfg.Look
	y := float32(56)
	is.choice(c, y, Tr("Style"), "style", []string{Tr("Island"), Tr("Notch")}, []string{"island", "notch"}, map[bool]int{false: 0, true: 1}[l.Notch])
	y += 40
	for k, r := range []struct {
		t   string
		cur string
		set []string
	}{{"Background", l.Bg, bgColors}, {"Accent", l.Accent, accentColors}} {
		c.Text(22, y+20, Tr(r.t), 13, gfx.Reg, 0, White, 1)
		for i, h := range r.set {
			cx, cy := 115+float32(i)*27, y+15.5
			col, _ := parseHex(h)
			hot := is.zone(cx-13, cy-14, 27, 28, "color", k*10+i)
			if strings.EqualFold(h, r.cur) {
				c.Ring(cx, cy, 11.6, 2, 1, White, .95)
			} else if hot {
				c.Ring(cx, cy, 11.6, 1.6, 1, White, .4)
			}
			c.Circle(cx, cy, 8.6, White, .28)
			if k == 1 && i == 0 { // domyślny: kilka kolorów naraz
				for j, q := range []gfx.RGB{{R: 48, G: 209, B: 88}, {R: 10, G: 132, B: 255}, {R: 255, G: 69, B: 58}, {R: 255, G: 159, B: 10}} {
					c.Pie(cx, cy, 8, float32(j)/4, float32(j+1)/4, q)
				}
				continue
			}
			c.Circle(cx, cy, 8, col, 1)
		}
		x, w := float32(276), float32(78)
		ba, tx := float32(.1), "#"+r.cur
		if k == 1 && !themed {
			tx = Tr("Default")
		}
		if is.zone(x, y+2, w, 27, "hex", k) {
			ba = .16
		}
		if e := is.hexed; e != nil && is.hexFor == k {
			ba, tx = .2, "#"+e.String()
			c.Rect(x+12+gfx.Measure(tx, 12.5, gfx.Reg)+1, y+8, 1.5, 15, .7, White, map[bool]float32{true: 1, false: 0}[math.Mod(is.anim, 1) < .55])
		}
		c.Rect(x, y+2, w, 27, 13.5, White, ba)
		c.Text(x+12, y+20, tx, 12.5, gfx.Reg, 0, White, 1)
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
		c.Text(22, y+19, Tr(s.name), 13, gfx.Reg, 0, White, 1)
		al, val := c.Alpha, s.show(v)
		if i == blurSl {
			if is.NoBlur {
				c.Text(slX, y+19, Tr("Not available on this PC"), 12.5, gfx.Reg, 0, gray, 1)
				y += 29
				continue
			}
			is.zone(slX-6, y, 46, 29, "blur", 0)
			is.toggleAt(c, slX+18, y+14.5, l.BlurOn)
			if !l.BlurOn {
				val = Tr("Off")
				c.Alpha *= .4
			}
		}
		if is.zone(X-10, y, W+20, 29, "slider", i) || drag {
			th = 6
		}
		f := (v - s.lo) / (s.hi - s.lo)
		c.Rect(X, y+14.5-th/2, W, th, th/2, White, .2)
		if s.lo < 0 { // suwak od środka
			a, b := min(f, .5), max(f, .5)
			c.Rect(X+W*a, y+14.5-th/2, W*(b-a), th, th/2, White, .9)
		} else if f > 0 {
			c.Rect(X, y+14.5-th/2, max(th, W*f), th, th/2, White, .9)
		}
		c.Circle(X+W*f, y+14.5, 7.5, bgCol, 1)
		c.Circle(X+W*f, y+14.5, 6.5, White, 1)
		c.Alpha = al
		c.Text(pageW-20, y+19, val, 12.5, gfx.Reg, 1, gray, 1)
		y += 29
	}
	y += 4
	is.choice(c, y, Tr("Cover art"), "cover", []string{Tr("Square"), Tr("Round")}, []string{"square", "round"}, map[bool]int{false: 0, true: 1}[l.Round])
	y += 38
	is.choice(c, y, Tr("Navigation"), "navstyle", []string{Tr("Icons"), Tr("Dots"), Tr("None")}, []string{"navi", "navd", "navn"}, l.Nav)
	y += 36
	c.Text(pageW/2, y+12, gfx.Ellipsis(fmt.Sprintf(Tr("%s + scroll wheel switches pages anywhere on the island"), is.pageModName()), 11.5, gfx.Reg, pageW-36), 11.5, gfx.Reg, .5, gray, 1)
	y += 24
	is.pill(c, 18, y, pageW-36, 30, Tr("Reset to default"), White, White, .09, "lookreset", 0)
	if is.Now < is.blurNote && is.BlurOn() {
		c.Text(pageW/2, y+50, Tr("With blur on, screenshots and recordings don't show the island"), 11.5, gfx.Reg, .5, orange, 1)
		return
	}
	is.credits(c, y+30)
}

// pageDiscord: połączenie, dzięki któremu odpowiedź trafia dokładnie tam, skąd przyszła wiadomość.
func (is *Island) pageDiscord(c *gfx.Canvas) {
	c.Text(22, 72, Tr("Exact replies"), 14, gfx.Semi, 0, White, 1)
	d := &is.Dc
	if is.discordLinked() {
		t, col := Tr("Waiting for Discord to start…"), gray
		if d.state == "on" {
			t, col = Tr("Connected"), green
			if d.info != "" {
				t += Tr(" as ") + d.info
			}
		}
		c.Circle(27, 96, 4, col, 1)
		c.Text(38, 100.4, gfx.Ellipsis(t, 13, gfx.Reg, pageW-60), 13, gfx.Reg, 0, White, 1)
		y := float32(128)
		for _, l := range gfx.Wrap(Tr("Replies go exactly where the person wrote to you: any server, any channel or a private chat."), 12.5, gfx.Reg, pageW-44, 4) {
			c.Text(22, y, l, 12.5, gfx.Reg, 0, gray, 1)
			y += 17
		}
		last := Tr("No notifications from Discord since the start")
		if is.DcCount > 0 {
			last = Tr("Last notification from Discord: ") + time.UnixMilli(is.dcLast).Format("15:04")
		}
		c.Text(22, y+6, last, 12.5, gfx.Reg, 0, White, 1)
		y += 22
		is.pill(c, 18, y+2, pageW-36, 32, Tr("Disconnect"), White, White, .1, "doff", 0)
		return
	}
	c.Text(22, 91, Tr("For private chats and every server. You don't need your own."), 11.5, gfx.Reg, 0, gray, 1)
	y := float32(114)
	for _, l := range []string{Tr("1.  In the Developer Portal, click New Application"), Tr("2.  Open OAuth2 and add the redirect http://localhost"), Tr("3.  Paste the Application ID and Client Secret here")} {
		c.Text(22, y, l, 12.5, gfx.Reg, 0, soft, 1)
		y += 19
	}
	is.pill(c, 18, y-4, pageW-36, 30, Tr("Open Developer Portal"), White, White, .12, "dportal", 0)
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
		c.Rect(18, y, pageW-36, 32, 16, White, ba)
		t := e.String()
		if i == 1 {
			t = strings.Repeat("•", len(e.txt))
		}
		if t == "" && !ed {
			c.Text(34, y+20.6, []string{"Application ID", "Client Secret"}[i], 13, gfx.Reg, 0, gray, 1)
		} else {
			if ed && e.all && t != "" {
				c.Rect(32, y+6, gfx.Measure(t, 12.5, gfx.Reg)+4, 20, 4, blue, .6)
			}
			c.Text(34, y+20.6, t, 12.5, gfx.Reg, 0, White, 1)
			if ed && math.Mod(is.anim, 1) < .55 {
				c.Rect(35+gfx.Measure(t, 12.5, gfx.Reg), y+8, 1.6, 16, .8, White, 1)
			}
		}
		y += 38
	}
	switch d.state {
	case "wait", "auth":
		t := Tr("Connecting…")
		if d.state == "auth" {
			t = Tr("Click Authorize in the Discord window")
		}
		c.Text(pageW/2, y+20.6, t, 13, gfx.Semi, .5, White, .8)
	default:
		is.pill(c, 18, y, pageW-36, 32, Tr("Connect"), orange, onAcc, .94, "dconnect", 0)
	}
	if d.state == "error" {
		for i, l := range gfx.Wrap(Tr(d.info), 12, gfx.Reg, pageW-44, 2) {
			c.Text(22, y+50+float32(i)*16, l, 12, gfx.Reg, 0, orange, 1)
		}
	}
}

func (is *Island) credits(c *gfx.Canvas, y float32) {
	c.Text(pageW/2, y+20, version.Name+" "+version.App+" · Created by "+version.Author, 11.5, gfx.Reg, .5, gray, 1)
}

// Blend: mieszanie kolorów dla kodu Windows (ramka okna ustawień).
func Blend(a, b gfx.RGB, t float32) gfx.RGB { return blend(a, b, t) }
