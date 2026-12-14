//go:build !windows

package widget

import (
	"encoding/json"
	"math"
	"testing"

	"wyspa/internal/gfx"
)

func TestLookSettings(t *testing.T) {
	is, _ := mk()
	is.Hover = true
	is.openPage(PgSettings)
	at := run(is, base, .6)
	at = hit(t, is, at, "stab", 1)
	for i := range sliders { // kliknięcie w środek każdego suwaka
		at = hit(t, is, at, "slider", i)
		s := &sliders[i]
		v := *s.at(&is.Cfg.Look)
		if m := (s.lo + s.hi) / 2; v < m-s.step*1.5 || v > m+s.step*1.5 {
			t.Errorf("%s: %v", s.name, v)
		}
	}
	at = hit(t, is, at, "cover", 1)
	at = hit(t, is, at, "color", 5)
	if !is.Cfg.Look.Round || is.Cfg.Look.Bg != "F2F2F7" {
		t.Fatal(is.Cfg.Look)
	}
	at = hit(t, is, at, "hex", 1)
	is.Typed("#1a2B3c")
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	if is.Key.Kind != VPage {
		t.Fatal("zamknęła się w trakcie wpisywania koloru")
	}
	is.Keydown(0x0D, false)
	if is.Cfg.Look.Accent != "1A2B3C" || is.Focused {
		t.Fatal(is.Cfg.Look.Accent)
	}
	is.Click("hex", 0)
	is.Typed("12")
	is.Keydown(0x0D, false) // niepełny kolor nic nie zmienia
	if is.Cfg.Look.Bg != "F2F2F7" {
		t.Fatal(is.Cfg.Look.Bg)
	}
	is.Mouse(0, 100)
	at = run(is, at, .5)
	is.setSlider(3, 1.6) // wyspa odjeżdża spod kursora: ustawienia zostają otwarte
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	if is.Key.Kind != VPage {
		t.Fatal("ustawienia zamknęły się za szybko")
	}
	at = run(is, at, 3)
	if is.Key.Kind == VPage {
		t.Fatal("ustawienia nie zamknęły się")
	}
	is.Click("lookreset", 0)
	if is.Cfg.Look != defaultLook() {
		t.Fatal("reset")
	}
}

func TestPlacement(t *testing.T) {
	is, _ := mk()
	is.SetMedia(sampleMedia())
	at := run(is, base, 5)
	is.Cfg.Timer.start(is.Now)
	const W = 1280
	for _, p := range []float32{-1, -.5, 0, .5, 1} {
		for _, gap := range []float32{0, 8, 80} {
			is.Cfg.Look.Pos, is.Cfg.Look.Gap = p, gap
			for _, open := range []bool{false, true} {
				is.open, is.Hover = open, open
				at = run(is, at, 2)
				c := W/2 + is.Shift(W)
				l, r := c-is.W.v/2, c+is.W.v/2
				if is.bub.v > 50 {
					r += 8 + is.bubH()
				}
				if l < gap-.5 || r > W-gap+.5 {
					t.Errorf("poz %v odstęp %v: %v..%v", p, gap, l, r)
				}
				if p == 0 && c != W/2 {
					t.Errorf("środek %v", c)
				}
				if is.Y.v != gap {
					t.Errorf("góra %v zamiast %v", is.Y.v, gap)
				}
			}
		}
	}
	is.zoom.v = 160
	if z := is.ZoomFor(614); z*(maxFullH+80) > 614 {
		t.Error("za duża na mały ekran", z)
	}
	is.zoom.v = 100 // „100%” to naprawdę 105%
	if z := is.ZoomFor(2000); z != sizeBoost || pct(defaultLook().Size) != "100%" {
		t.Error("domyślna wielkość", z)
	}
}

// Wycięcie (notch) wisi na górnej krawędzi i łączy się z nią wklęsłymi „uszami”.
func TestNotch(t *testing.T) {
	is, _ := mk()
	is.SetMedia(sampleMedia())
	is.Cfg.Timer.start(is.Now)
	at := run(is, base, 2)
	if is.Cfg.Look.Notch || is.Y.v != is.Cfg.Look.Gap {
		t.Fatal("domyślnie wyspa", is.Y.v)
	}
	is.Mouse(0, 20)
	is.openPage(PgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "stab", 1)
	at = hit(t, is, at, "style", 1)
	if !is.Cfg.Look.Notch || is.Key.Kind != VPage {
		t.Fatal("styl", is.Cfg.Look.Notch, is.Key)
	}
	if h := is.fullH(PgSettings); h > maxFullH {
		t.Fatal("wysokość", h)
	}
	is.Mouse(3000, 900)
	at = run(is, at, 6)
	if is.Key != (ViewKey{vCompact, actMedia}) || is.Y.v != 0 || is.bub.v < 99 {
		t.Fatal("zwinięte wycięcie", is.Key, is.Y.v, is.bub.v)
	}
	c, x, y := frame(is, 1)
	if y != 0 {
		t.Fatal("klatka nie zaczyna się przy krawędzi", y)
	}
	alpha := func(X, Y float32) uint8 {
		i, j := int(math.Floor(float64(X)))-x, int(Y)-y
		if i < 0 || j < 0 || i >= c.W || j >= c.H {
			return 0 // poza klatką nic nie widać
		}
		return c.Pix[(j*c.W+i)*4+3]
	}
	l := -is.W.v / 2
	if alpha(l-2, 0) < 200 || alpha(l-notchEar-3, 0) != 0 || alpha(l-2, notchEar+2) != 0 || alpha(l+is.W.v/2, 0) != 255 {
		t.Error("brak „uszu” przy krawędzi")
	}
	at = hit(t, is, at, "bubble", actTimer)
	if is.Key != (ViewKey{VPage, PgTimer}) || is.Y.v != 0 {
		t.Fatal("kółko minutnika", is.Key)
	}
	// po bokach ekranu „uszy” i kółko zostają na ekranie
	is.open, is.Hover = false, false
	const W = 1280
	for _, p := range []float32{-1, 1} {
		is.Cfg.Look.Pos, is.Cfg.Look.Gap = p, 0
		at = run(is, at, 3)
		c := W/2 + is.Shift(W)
		l, r := c-is.W.v/2-is.ear(), c+is.W.v/2+is.ear()
		if is.bub.v > 50 {
			r += is.bubGap() + is.bubH()
		}
		if l < -.5 || r > W+.5 {
			t.Errorf("poz %v: %v..%v", p, l, r)
		}
	}
	if z := is.ZoomFor(614); z*(maxFullH+12) > 614.01 {
		t.Error("za duże na mały ekran", z)
	}
	is.Click("lookreset", 0)
	if is.Cfg.Look.Notch {
		t.Fatal("reset")
	}
}

// Brak obrysu: zamknięta czarna wyspa ma wyłącznie czarne piksele.
func TestNoOutline(t *testing.T) {
	is, _ := mk()
	run(is, base, 2)
	c, _, _ := frame(is, 1.5)
	for i := 0; i < len(c.Pix); i += 4 {
		if c.Pix[i]|c.Pix[i+1]|c.Pix[i+2] != 0 {
			t.Fatal("jasny piksel na krawędzi")
		}
	}
}

func TestOldConfig(t *testing.T) {
	cfg := DefaultConfig()
	if err := json.Unmarshal([]byte(`{"widocznosc":3,"minutnik":{"set":90}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	is := NewIsland(&nop{}, cfg)
	if is.Cfg.Look != defaultLook() || is.Cfg.Vis != 3 || is.Cfg.Timer.Set != 90 {
		t.Fatal(is.Cfg)
	}
	bad := config{Look: look{Bg: "zzz", Size: 99}}
	is = NewIsland(&nop{}, bad)
	if is.Cfg.Look.Size != 1 || is.Cfg.Look.Bg != "000000" {
		t.Fatal(is.Cfg.Look)
	}
}

func TestHandCursor(t *testing.T) {
	is, _ := mk()
	at := run(is, base, 1)
	at0 := func(x, y float32) bool { is.Mouse(x, y); frame(is, 1.5); return is.Clickable() }
	if at0(3000, 900) {
		t.Fatal("rączka poza wyspą")
	}
	if !at0(0, 20) {
		t.Fatal("zwinięta wyspa jest klikalna")
	}
	is.openPage(PgTimer)
	at = run(is, at, 1)
	frame(is, 1.5)
	n := 0
	for _, z := range append([]zone(nil), is.zones...) {
		if passive(z.id) {
			continue
		}
		n++
		if !at0(z.x+z.w/2, z.y+z.h/2) {
			t.Errorf("brak rączki nad %s", z.id)
		}
	}
	if n < 8 || at0(15, is.Y.v+is.hdr()-3) || at0(-pageW/2+12, is.Y.v+is.H.v-navH/2) {
		t.Fatal("rączka nad pustym tłem", n)
	}
}

// Po zmianie akcentu na ekranie nie może zostać żaden inny kolor.
func TestAccentEverywhere(t *testing.T) {
	setup := map[string]func(is *Island){
		"idle":     func(is *Island) { is.AddNotif(&Notif{ID: 1, AppName: "A", Title: "T"}, false) },
		"media":    func(is *Island) { m := sampleMedia(); is.SetMedia(m); is.openPage(PgMedia) },
		"compact":  func(is *Island) { is.SetMedia(sampleMedia()); is.Cfg.Timer.start(is.Now) },
		"timer":    func(is *Island) { is.openPage(PgTimer) },
		"timerrun": func(is *Island) { is.Cfg.Timer.start(is.Now); is.openPage(PgTimer) },
		"stop":     func(is *Island) { is.Cfg.Stop.Acc = 5; is.openPage(PgStop) },
		"stoprun":  func(is *Island) { is.Cfg.Stop.toggle(is.Now); is.openPage(PgStop) },
		"alarms":   func(is *Island) { is.Cfg.Alarms[0].On = true; is.openPage(pgAlarm) },
		"aedit":    func(is *Island) { is.openPage(pgAlarm); is.editAlarm(0) },
		"notif": func(is *Island) {
			for i, a := range []string{"Discord", "Steam", "Outlook"} {
				is.AddNotif(&Notif{ID: int64(i), AppName: a, Title: "T", At: is.Now}, false)
			}
			is.Cfg.MuteUntil = -1
			is.openPage(pgNotif)
		},
		"navdot": func(is *Island) { is.openPage(PgTimer); is.AddNotif(&Notif{ID: 1, AppName: "A", Title: "T"}, false) },
		"charge": func(is *Island) {
			is.SetBattery(Battery{Ok: true, Pct: .7})
			is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true})
		},
		"water":   func(is *Island) { sampleWater(is); is.openPage(pgWater) },
		"todo":    func(is *Island) { is.Cfg.Todo = sampleTasks(is.Now); is.openPage(pgTodo) },
		"weather": func(is *Island) { is.Cfg.Weather.City = "X"; is.wx = sampleWeather(is.Now); is.openPage(pgWeather) },
		"wxdays": func(is *Island) {
			is.Cfg.Weather.City, is.Cfg.Weather.Days = "X", true
			is.wx = sampleWeather(is.Now)
			is.openPage(pgWeather)
		},
		"battery": func(is *Island) { is.SetBattery(Battery{Ok: true, Pct: .5, Charging: true}); is.openPage(PgTimer) },
		"battlow": func(is *Island) {
			is.SetBattery(Battery{Ok: true, Pct: .1})
			is.Cfg.Timer.start(is.Now)
			is.openPage(PgStop)
		},
		"lyrics": func(is *Island) {
			m := sampleMedia()
			m.PosAt = is.Now
			is.SetMedia(m)
			is.Cfg.Lyrics = true
			is.LyricsResult(lyricsKey(m), sampleLyrics(), nil)
			is.openPage(PgMedia)
		},
		"general": func(is *Island) { is.openPage(PgSettings) },
		"display": func(is *Island) { is.setTab = 0; is.openPage(PgSettings) },
		"discord": func(is *Island) { is.setTab = 2; is.Dc.state = "on"; is.openPage(PgSettings) },
		"discon":  func(is *Island) { is.setTab = 2; is.Dc.state, is.Dc.info = "error", "x"; is.openPage(PgSettings) },
		"reply": func(is *Island) {
			n := &Notif{ID: 5, AppName: "Discord", Title: "T", Chat: true}
			is.showBanner(n)
			is.startReply(n)
			is.ReplyReady(5)
			is.Typed("abc")
			is.Keydown('A', true)
		},
		"sent": func(is *Island) {
			n := &Notif{ID: 5, AppName: "Discord", Title: "T", Chat: true}
			is.showBanner(n)
			is.startReply(n)
			is.ReplyDone(5, true, "")
			is.rep.until = is.Now + 99999
		},
		"ring": func(is *Island) { is.startRing("timer", 0) },
		"updates": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel = "new", newRel("9.9")
			is.openPage(PgSettings)
		},
		"updget": func(is *Island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", newRel("9.9"), .5
			is.openPage(PgSettings)
		},
		"updask": func(is *Island) { is.UpdateResult(newRel("9.9"), nil) },
		"updbar": func(is *Island) { is.UpdateResult(newRel("9.9"), nil); is.installUpdate(true); is.upd.pct = .5 },
	}
	odd := func(is *Island) int {
		c, _, _ := frame(is, 1.5)
		n := 0
		for i := 0; i < len(c.Pix); i += 4 {
			b, g, r := int(c.Pix[i]), int(c.Pix[i+1]), int(c.Pix[i+2])
			// akcent FF00FF: czerwony zawsze równy niebieskiemu, zielony najwyżej im równy
			if d := r - b; d > 3 || d < -3 || g > r+3 {
				n++
			}
		}
		return n
	}
	colored := 0
	for name, f := range setup {
		for _, acc := range []string{"FF00FF", accentColors[0]} {
			is, _ := mk()
			is.Cfg.Look.Accent = acc
			is.Hover = true
			f(is)
			if is.media != nil {
				is.media.Art = nil
			}
			run(is, base, .6)
			n := odd(is)
			if acc == "FF00FF" && n > 0 {
				t.Errorf("%s: %d punktów w innym kolorze", name, n)
			}
			if acc != "FF00FF" && n > 0 {
				colored++
			}
		}
	}
	if colored < 12 {
		t.Fatal("test nie widzi kolorów domyślnych", colored)
	}
	d := defaultLook()
	d.Apply()
	if themed || green != (gfx.RGB{R: 48, G: 209, B: 88}) || red != (gfx.RGB{R: 255, G: 69, B: 58}) || blue != (gfx.RGB{R: 10, G: 132, B: 255}) || orange != (gfx.RGB{R: 255, G: 159, B: 10}) {
		t.Fatal("domyślny akcent zmienił dotychczasowe kolory")
	}
}

func TestBlurSettings(t *testing.T) {
	is, _ := mk()
	is.Hover = true
	is.setTab = 1
	is.openPage(PgSettings)
	at := run(is, base, .6)
	if is.BlurOn() {
		t.Fatal("domyślnie wyłączone")
	}
	at = hit(t, is, at, "blur", 0)
	if l := is.Cfg.Look; !is.BlurOn() || l.Opacity != .6 || l.Blur != .5 {
		t.Fatal(l)
	}
	at = hit(t, is, at, "blur", 0)
	if is.BlurOn() || is.Cfg.Look.Opacity != .6 {
		t.Fatal("wyłączenie")
	}
	at = hit(t, is, at, "slider", blurSl) // ruszenie suwaka włącza rozmycie
	if !is.BlurOn() {
		t.Fatal("suwak")
	}
	a := is.BlurSigma(1)
	is.setSlider(blurSl, 1)
	if b := is.BlurSigma(1); b < a*2 || b > 30 {
		t.Fatal("siła", a, b)
	}
	is.setSlider(0, 1)
	if is.BlurOn() {
		t.Fatal("pełne krycie: nie ma czego rozmywać")
	}
	is.setSlider(0, .5)
	is.NoBlur = true
	run(is, at, .2)
	frame(is, 1.5)
	for _, z := range is.zones {
		if z.id == "blur" || z.id == "slider" && z.arg == blurSl {
			t.Fatal("niedostępne rozmycie jest klikalne")
		}
	}
}

func TestBlurImage(t *testing.T) {
	const w, h = 203, 101
	src := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ { // lewa połowa czarna, prawa biała
		if i%w >= w/2 {
			src[i*4], src[i*4+1], src[i*4+2] = 255, 255, 255
		}
	}
	for _, sg := range []float32{1.2, 2.5, 6, 12, 30, 45} {
		f := gfx.BlurCell(sg)
		p, cw, ch := gfx.Shrink(src, w*4, w, h, f)
		b := &gfx.Backdrop{X0: 16, Y0: 8, F: f, W: cw, H: ch, P: gfx.BlurCells(p, cw, ch, sg/float32(f))}
		prev := float32(-1)
		var slope float32
		for x := 0; x < w; x++ {
			v, g, r := b.At(16+x, 8+50)
			if v < prev-.01 || v < -.01 || v > 255.01 || abs(v-g) > .01 || abs(v-r) > .01 {
				t.Fatal("nierówne przejście", sg, x, prev, v)
			}
			if prev >= 0 {
				slope = max(slope, v-prev)
			}
			prev = v
		}
		// największe nachylenie krawędzi po rozmyciu Gaussa: 255/(sigma*sqrt(2pi))
		if want := 255 / (sg * 2.5066); slope < want*.7 || slope > want*1.3 {
			t.Errorf("sigma %v: nachylenie %v, powinno być %v", sg, slope, want)
		}
		b.At(-500, -500)
		b.At(9999, 9999)
	}
}

// Z rozmytym tłem środek wyspy jest nieprzezroczysty, a kolor to tło wyspy zmieszane z rozmyciem.
func TestBlurDraw(t *testing.T) {
	is, _ := mk()
	blurred(is, .5, .6)
	run(is, base, 1)
	x, y, _, _ := is.Bounds(1.5)
	c, _, _ := frame(is, 1.5)
	c.Back = &gfx.Backdrop{X0: 0, Y0: 0, F: 8, W: 1, H: 1, P: []float32{200, 100, 50}}
	is.Draw(c, x, y)
	o := ((c.H/2)*c.W + 30) * 4
	if p := c.Pix[o : o+4]; p[0] != 80 || p[1] != 40 || p[2] != 20 || p[3] != 255 {
		t.Fatal(p)
	}
	if c.Pix[3] != 0 {
		t.Fatal("poza wyspą ma być pusto")
	}
}
