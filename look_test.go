//go:build !windows

package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestLookSettings(t *testing.T) {
	is, _ := mk()
	is.hover = true
	is.openPage(pgSettings)
	at := run(is, base, .6)
	at = hit(t, is, at, "stab", 1)
	for i := range sliders { // kliknięcie w środek każdego suwaka
		at = hit(t, is, at, "slider", i)
		s := &sliders[i]
		v := *s.at(&is.cfg.Look)
		if m := (s.lo + s.hi) / 2; v < m-s.step*1.5 || v > m+s.step*1.5 {
			t.Errorf("%s: %v", s.name, v)
		}
	}
	at = hit(t, is, at, "cover", 1)
	at = hit(t, is, at, "color", 5)
	if !is.cfg.Look.Round || is.cfg.Look.Bg != "F2F2F7" {
		t.Fatal(is.cfg.Look)
	}
	at = hit(t, is, at, "hex", 1)
	is.typed("#1a2B3c")
	is.mouse(3000, 900)
	at = run(is, at, 2)
	if is.key.kind != vPage {
		t.Fatal("zamknęła się w trakcie wpisywania koloru")
	}
	is.keydown(0x0D, false)
	if is.cfg.Look.Accent != "1A2B3C" || is.focused {
		t.Fatal(is.cfg.Look.Accent)
	}
	is.click("hex", 0)
	is.typed("12")
	is.keydown(0x0D, false) // niepełny kolor nic nie zmienia
	if is.cfg.Look.Bg != "F2F2F7" {
		t.Fatal(is.cfg.Look.Bg)
	}
	is.mouse(0, 100)
	at = run(is, at, .5)
	is.setSlider(3, 1.6) // wyspa odjeżdża spod kursora: ustawienia zostają otwarte
	is.mouse(3000, 900)
	at = run(is, at, 2)
	if is.key.kind != vPage {
		t.Fatal("ustawienia zamknęły się za szybko")
	}
	at = run(is, at, 3)
	if is.key.kind == vPage {
		t.Fatal("ustawienia nie zamknęły się")
	}
	is.click("lookreset", 0)
	if is.cfg.Look != defaultLook() {
		t.Fatal("reset")
	}
}

func TestPlacement(t *testing.T) {
	is, _ := mk()
	is.setMedia(sampleMedia())
	at := run(is, base, 5)
	is.cfg.Timer.start(is.now)
	const W = 1280
	for _, p := range []float32{-1, -.5, 0, .5, 1} {
		for _, gap := range []float32{0, 8, 80} {
			is.cfg.Look.Pos, is.cfg.Look.Gap = p, gap
			for _, open := range []bool{false, true} {
				is.open, is.hover = open, open
				at = run(is, at, 2)
				c := W/2 + is.shift(W)
				l, r := c-is.w.v/2, c+is.w.v/2
				if is.bub.v > 50 {
					r += 8 + is.bubH()
				}
				if l < gap-.5 || r > W-gap+.5 {
					t.Errorf("poz %v odstęp %v: %v..%v", p, gap, l, r)
				}
				if p == 0 && c != W/2 {
					t.Errorf("środek %v", c)
				}
				if is.y.v != gap {
					t.Errorf("góra %v zamiast %v", is.y.v, gap)
				}
			}
		}
	}
	is.zoom.v = 160
	if z := is.zoomFor(614); z*(maxFullH+80) > 614 {
		t.Error("za duża na mały ekran", z)
	}
	is.zoom.v = 100 // „100%” to naprawdę 105%
	if z := is.zoomFor(2000); z != sizeBoost || pct(defaultLook().Size) != "100%" {
		t.Error("domyślna wielkość", z)
	}
}

// Wycięcie (notch) wisi na górnej krawędzi i łączy się z nią wklęsłymi „uszami”.
func TestNotch(t *testing.T) {
	is, _ := mk()
	is.setMedia(sampleMedia())
	is.cfg.Timer.start(is.now)
	at := run(is, base, 2)
	if is.cfg.Look.Notch || is.y.v != is.cfg.Look.Gap {
		t.Fatal("domyślnie wyspa", is.y.v)
	}
	is.mouse(0, 20)
	is.openPage(pgSettings)
	at = run(is, at, .6)
	at = hit(t, is, at, "stab", 1)
	at = hit(t, is, at, "style", 1)
	if !is.cfg.Look.Notch || is.key.kind != vPage {
		t.Fatal("styl", is.cfg.Look.Notch, is.key)
	}
	if h := is.fullH(pgSettings); h > maxFullH {
		t.Fatal("wysokość", h)
	}
	is.mouse(3000, 900)
	at = run(is, at, 6)
	if is.key != (viewKey{vCompact, actMedia}) || is.y.v != 0 || is.bub.v < 99 {
		t.Fatal("zwinięte wycięcie", is.key, is.y.v, is.bub.v)
	}
	c, x, y := frame(is, 1)
	if y != 0 {
		t.Fatal("klatka nie zaczyna się przy krawędzi", y)
	}
	alpha := func(X, Y float32) uint8 {
		i, j := int(math.Floor(float64(X)))-x, int(Y)-y
		if i < 0 || j < 0 || i >= c.w || j >= c.h {
			return 0 // poza klatką nic nie widać
		}
		return c.pix[(j*c.w+i)*4+3]
	}
	l := -is.w.v / 2
	if alpha(l-2, 0) < 200 || alpha(l-notchEar-3, 0) != 0 || alpha(l-2, notchEar+2) != 0 || alpha(l+is.w.v/2, 0) != 255 {
		t.Error("brak „uszu” przy krawędzi")
	}
	at = hit(t, is, at, "bubble", actTimer)
	if is.key != (viewKey{vPage, pgTimer}) || is.y.v != 0 {
		t.Fatal("kółko minutnika", is.key)
	}
	// po bokach ekranu „uszy” i kółko zostają na ekranie
	is.open, is.hover = false, false
	const W = 1280
	for _, p := range []float32{-1, 1} {
		is.cfg.Look.Pos, is.cfg.Look.Gap = p, 0
		at = run(is, at, 3)
		c := W/2 + is.shift(W)
		l, r := c-is.w.v/2-is.ear(), c+is.w.v/2+is.ear()
		if is.bub.v > 50 {
			r += is.bubGap() + is.bubH()
		}
		if l < -.5 || r > W+.5 {
			t.Errorf("poz %v: %v..%v", p, l, r)
		}
	}
	if z := is.zoomFor(614); z*(maxFullH+12) > 614.01 {
		t.Error("za duże na mały ekran", z)
	}
	is.click("lookreset", 0)
	if is.cfg.Look.Notch {
		t.Fatal("reset")
	}
}

// Brak obrysu: zamknięta czarna wyspa ma wyłącznie czarne piksele.
func TestNoOutline(t *testing.T) {
	is, _ := mk()
	run(is, base, 2)
	c, _, _ := frame(is, 1.5)
	for i := 0; i < len(c.pix); i += 4 {
		if c.pix[i]|c.pix[i+1]|c.pix[i+2] != 0 {
			t.Fatal("jasny piksel na krawędzi")
		}
	}
}

func TestOldConfig(t *testing.T) {
	cfg := defaultConfig()
	if err := json.Unmarshal([]byte(`{"widocznosc":3,"minutnik":{"set":90}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	is := newIsland(&nop{}, cfg)
	if is.cfg.Look != defaultLook() || is.cfg.Vis != 3 || is.cfg.Timer.Set != 90 {
		t.Fatal(is.cfg)
	}
	bad := config{Look: look{Bg: "zzz", Size: 99}}
	is = newIsland(&nop{}, bad)
	if is.cfg.Look.Size != 1 || is.cfg.Look.Bg != "000000" {
		t.Fatal(is.cfg.Look)
	}
}

func TestHandCursor(t *testing.T) {
	is, _ := mk()
	at := run(is, base, 1)
	at0 := func(x, y float32) bool { is.mouse(x, y); frame(is, 1.5); return is.clickable() }
	if at0(3000, 900) {
		t.Fatal("rączka poza wyspą")
	}
	if !at0(0, 20) {
		t.Fatal("zwinięta wyspa jest klikalna")
	}
	is.openPage(pgTimer)
	at = run(is, at, 1)
	openNav(t, is, at) // z kropkami stron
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
	if n < 8 || at0(15, is.y.v+is.hdr()-3) || at0(-pageW/2+12, is.y.v+is.h.v-navH/2) {
		t.Fatal("rączka nad pustym tłem", n)
	}
}

// Po zmianie akcentu na ekranie nie może zostać żaden inny kolor.
func TestAccentEverywhere(t *testing.T) {
	setup := map[string]func(is *island){
		"idle":     func(is *island) { is.addNotif(&notif{ID: 1, AppName: "A", Title: "T"}, false) },
		"media":    func(is *island) { m := sampleMedia(); is.setMedia(m); is.openPage(pgMedia) },
		"compact":  func(is *island) { is.setMedia(sampleMedia()); is.cfg.Timer.start(is.now) },
		"timer":    func(is *island) { is.openPage(pgTimer) },
		"timerrun": func(is *island) { is.cfg.Timer.start(is.now); is.openPage(pgTimer) },
		"stop":     func(is *island) { is.cfg.Stop.Acc = 5; is.openPage(pgStop) },
		"stoprun":  func(is *island) { is.cfg.Stop.toggle(is.now); is.openPage(pgStop) },
		"alarms":   func(is *island) { is.cfg.Alarms[0].On = true; is.openPage(pgAlarm) },
		"aedit":    func(is *island) { is.openPage(pgAlarm); is.editAlarm(0) },
		"notif": func(is *island) {
			for i, a := range []string{"Discord", "Steam", "Outlook"} {
				is.addNotif(&notif{ID: int64(i), AppName: a, Title: "T", At: is.now}, false)
			}
			is.cfg.MuteUntil = -1
			is.openPage(pgNotif)
		},
		"navdot": func(is *island) { is.openPage(pgTimer); is.addNotif(&notif{ID: 1, AppName: "A", Title: "T"}, false) },
		"charge": func(is *island) {
			is.setBattery(battery{ok: true, pct: .7})
			is.setBattery(battery{ok: true, pct: .7, charging: true})
		},
		"water":   func(is *island) { sampleWater(is); is.openPage(pgWater) },
		"todo":    func(is *island) { is.cfg.Todo = sampleTasks(is.now); is.openPage(pgTodo) },
		"weather": func(is *island) { is.cfg.Weather.City = "X"; is.wx = sampleWeather(is.now); is.openPage(pgWeather) },
		"wxdays": func(is *island) {
			is.cfg.Weather.City, is.cfg.Weather.Days = "X", true
			is.wx = sampleWeather(is.now)
			is.openPage(pgWeather)
		},
		"call":    func(is *island) { is.callState(true, "Ola") },
		"battery": func(is *island) { is.setBattery(battery{ok: true, pct: .5, charging: true}); is.openPage(pgTimer) },
		"battlow": func(is *island) {
			is.setBattery(battery{ok: true, pct: .1})
			is.cfg.Timer.start(is.now)
			is.openPage(pgStop)
		},
		"lyrics": func(is *island) {
			m := sampleMedia()
			m.PosAt = is.now
			is.setMedia(m)
			is.cfg.Lyrics = true
			is.lyricsResult(lyricsKey(m), sampleLyrics(), nil)
			is.openPage(pgMedia)
		},
		"general": func(is *island) { is.openPage(pgSettings) },
		"display": func(is *island) { is.setTab = 0; is.openPage(pgSettings) },
		"discord": func(is *island) { is.setTab = 2; is.dc.state = "on"; is.openPage(pgSettings) },
		"discon":  func(is *island) { is.setTab = 2; is.dc.state, is.dc.info = "error", "x"; is.openPage(pgSettings) },
		"reply": func(is *island) {
			n := &notif{ID: 5, AppName: "Discord", Title: "T", Chat: true}
			is.showBanner(n)
			is.startReply(n)
			is.replyReady(5)
			is.typed("abc")
			is.keydown('A', true)
		},
		"sent": func(is *island) {
			n := &notif{ID: 5, AppName: "Discord", Title: "T", Chat: true}
			is.showBanner(n)
			is.startReply(n)
			is.replyDone(5, true, "")
			is.rep.until = is.now + 99999
		},
		"ring": func(is *island) { is.startRing("timer", 0) },
		"updates": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel = "new", newRel("9.9")
			is.openPage(pgSettings)
		},
		"updget": func(is *island) {
			is.setTab = tabUpdates
			is.upd.state, is.upd.rel, is.upd.pct = "get", newRel("9.9"), .5
			is.openPage(pgSettings)
		},
		"updask": func(is *island) { is.updateResult(newRel("9.9"), nil) },
		"updbar": func(is *island) { is.updateResult(newRel("9.9"), nil); is.installUpdate(true); is.upd.pct = .5 },
	}
	odd := func(is *island) int {
		c, _, _ := frame(is, 1.5)
		n := 0
		for i := 0; i < len(c.pix); i += 4 {
			b, g, r := int(c.pix[i]), int(c.pix[i+1]), int(c.pix[i+2])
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
			is.cfg.Look.Accent = acc
			is.hover = true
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
	d.apply()
	if themed || green != (rgb{48, 209, 88}) || red != (rgb{255, 69, 58}) || blue != (rgb{10, 132, 255}) || orange != (rgb{255, 159, 10}) {
		t.Fatal("domyślny akcent zmienił dotychczasowe kolory")
	}
}

func TestBlurSettings(t *testing.T) {
	is, _ := mk()
	is.hover = true
	is.setTab = 1
	is.openPage(pgSettings)
	at := run(is, base, .6)
	if is.blurOn() {
		t.Fatal("domyślnie wyłączone")
	}
	at = hit(t, is, at, "blur", 0)
	if l := is.cfg.Look; !is.blurOn() || l.Opacity != .6 || l.Blur != .5 {
		t.Fatal(l)
	}
	at = hit(t, is, at, "blur", 0)
	if is.blurOn() || is.cfg.Look.Opacity != .6 {
		t.Fatal("wyłączenie")
	}
	at = hit(t, is, at, "slider", blurSl) // ruszenie suwaka włącza rozmycie
	if !is.blurOn() {
		t.Fatal("suwak")
	}
	a := is.blurSigma(1)
	is.setSlider(blurSl, 1)
	if b := is.blurSigma(1); b < a*2 || b > 30 {
		t.Fatal("siła", a, b)
	}
	is.setSlider(0, 1)
	if is.blurOn() {
		t.Fatal("pełne krycie: nie ma czego rozmywać")
	}
	is.setSlider(0, .5)
	is.noBlur = true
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
		f := blurCell(sg)
		p, cw, ch := shrink(src, w*4, w, h, f)
		b := &backdrop{16, 8, f, cw, ch, blurCells(p, cw, ch, sg/float32(f))}
		prev := float32(-1)
		var slope float32
		for x := 0; x < w; x++ {
			v, g, r := b.at(16+x, 8+50)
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
		b.at(-500, -500)
		b.at(9999, 9999)
	}
}

// Z rozmytym tłem środek wyspy jest nieprzezroczysty, a kolor to tło wyspy zmieszane z rozmyciem.
func TestBlurDraw(t *testing.T) {
	is, _ := mk()
	blurred(is, .5, .6)
	run(is, base, 1)
	x, y, _, _ := is.bounds(1.5)
	c, _, _ := frame(is, 1.5)
	c.back = &backdrop{0, 0, 8, 1, 1, []float32{200, 100, 50}}
	is.draw(c, x, y)
	o := ((c.h/2)*c.w + 30) * 4
	if p := c.pix[o : o+4]; p[0] != 80 || p[1] != 40 || p[2] != 20 || p[3] != 255 {
		t.Fatal(p)
	}
	if c.pix[3] != 0 {
		t.Fatal("poza wyspą ma być pusto")
	}
}
