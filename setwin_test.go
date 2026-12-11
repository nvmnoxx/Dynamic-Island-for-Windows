//go:build !windows

package main

import (
	"strings"
	"testing"
)

// tap klika strefę okna o danym id i argumencie (po narysowaniu).
func tap(t *testing.T, p panel, u *ui, id string, arg int) {
	t.Helper()
	panelImage(p, 1)
	for _, z := range u.zones {
		if z.id == id && z.arg == arg {
			p.mouse(z.x+z.w/2, z.y+z.h/2, true)
			p.down()
			p.up()
			panelImage(p, 1)
			return
		}
	}
	t.Fatalf("brak strefy %s %d", id, arg)
}

// rowOf: numer wiersza o danym tytule w ostatniej klatce.
func rowOf(t *testing.T, sw *setWin, title string) int {
	t.Helper()
	for i, r := range sw.rows {
		if r.title == title {
			return i
		}
	}
	t.Fatalf("brak wiersza %q", title)
	return -1
}

func TestSetWin(t *testing.T) {
	is, p := mk()
	sw := newSetWin(is)
	panelImage(sw, 1)

	// przełącznik działa tak samo jak na wyspie
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Expand on hover")<<4)
	if !is.cfg.HoverOpen {
		t.Fatal("rozwijanie po najechaniu")
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Language")<<4|1)
	if is.cfg.Lang != "pl" {
		t.Fatal("język")
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Język")<<4)
	if is.cfg.Lang != "" {
		t.Fatal("język z powrotem")
	}

	// kategorie i suwak: kliknięcie na początku toru ustawia najmniejszą wartość
	tap(t, sw, &sw.ui, "swsec", secLook)
	i := rowOf(t, sw, "Opacity")
	r := sw.rows[i]
	sw.mouse(r.tx-5, 0, true)
	sw.drag = i + 1
	sw.slide()
	sw.up()
	if is.cfg.Look.Opacity != sliders[0].lo || sw.drag != 0 {
		t.Fatal("suwak", is.cfg.Look.Opacity)
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Accent")<<4|2)
	if !strings.EqualFold(is.cfg.Look.Accent, accentColors[2]) {
		t.Fatal("akcent", is.cfg.Look.Accent)
	}

	// woda: kroki celu
	tap(t, sw, &sw.ui, "swsec", secWater)
	g := is.waterToday().Goal
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Daily goal")<<4|2)
	if is.waterToday().Goal != g+250 {
		t.Fatal("cel", is.waterToday().Goal)
	}

	// strony: wyłączenie i przesunięcie
	tap(t, sw, &sw.ui, "swsec", secPages)
	first := is.cfg.Tabs[0]
	tap(t, sw, &sw.ui, "swrow", 0<<4|3)
	tap(t, sw, &sw.ui, "swrow", 0<<4|2)
	if is.cfg.Tabs[1].ID != first.ID || is.cfg.Tabs[1].On == first.On {
		t.Fatal("strony", is.cfg.Tabs)
	}

	// pogoda: prognoza na dni, pole miasta i Enter
	tap(t, sw, &sw.ui, "swsec", secWeather)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Forecast")<<4|1)
	if !is.cfg.Weather.Days {
		t.Fatal("prognoza na dni")
	}
	field := -1
	for i, r := range sw.rows {
		if r.kind == rField {
			field = i
		}
	}
	tap(t, sw, &sw.ui, "swrow", field<<4)
	if sw.focus != &sw.city {
		t.Fatal("fokus pola miasta")
	}
	sw.typed("Krak")
	sw.key(0x0D, false)
	if logCount(p, "city:Krak") != 1 || !is.cityBusy {
		t.Fatal("szukanie miasta", p.log)
	}
	is.cityResult([]city{{"Kraków", "Polska", 50, 19}}, nil)
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Kraków")<<4)
	if is.cfg.Weather.City != "Kraków" || logCount(p, "weather") != 1 {
		t.Fatal("wybór miasta", is.cfg.Weather, p.log)
	}

	// wyszukiwarka, także bez polskich znaków
	sw.key('F', true)
	sw.typed("dzwiek")
	polish.Store(true)
	panelImage(sw, 1)
	polish.Store(false)
	if len(sw.rows) != 1 || sw.rows[0].title != "Dźwięk powiadomień" {
		t.Fatal("wyszukiwanie", len(sw.rows))
	}
	sw.key(0x1B, false) // Esc czyści pole
	if len(sw.q.txt) != 0 || sw.key(0x1B, false) || !sw.key(0x1B, false) {
		t.Fatal("Esc")
	}

	tap(t, sw, &sw.ui, "swquit", 0)
	if logCount(p, "quit") != 1 {
		t.Fatal("zamykanie", p.log)
	}
	// kursor: łapka nad przyciskiem, strzałka obok
	sw.mouse(swSide/2, sw.h-30, true)
	if !sw.clickable() {
		t.Fatal("łapka")
	}
	sw.mouse(swSide+5, sw.h-5, true)
	if sw.clickable() {
		t.Fatal("strzałka")
	}
}

// TestSetWinPages: każda kategoria rysuje się i mieści w oknie o najmniejszym rozmiarze.
func TestSetWinPages(t *testing.T) {
	for _, lang := range []string{"", "pl"} {
		is, _ := mk()
		is.cfg.Lang = lang
		polish.Store(lang == "pl")
		is.cfg.Muted = []mutedApp{{"a", "Discord"}}
		is.cfg.MuteUntil = is.now + 3600000
		sw := newSetWin(is)
		for sec := 0; sec <= secAbout; sec++ {
			sw.sec = sec
			panelImage(sw, 1)
			if len(sw.rows) == 0 {
				t.Errorf("%s %d: pusto", lang, sec)
			}
			for _, r := range sw.rows {
				if r.kind != rField && r.title == "" {
					t.Errorf("%d: wiersz bez tytułu", sec)
				}
				// tytuł i kontrolka mieszczą się obok siebie w najwęższym oknie
				w := float32(swMinW - swSide - 56)
				if tw := measure(r.title, 13.5, reg); r.kind != rInfo && r.kind != rField && tw+ctrlW(&r, w)+40 > w {
					t.Errorf("%s: %q za długie", lang, r.title)
				}
			}
		}
	}
	polish.Store(false)
}

func TestWelcome(t *testing.T) {
	is, _ := mk()
	w := newWelcome(is)
	tap(t, w, &w.ui, "wnext", 0)
	if w.page != 1 || w.done() {
		t.Fatal("dalej")
	}
	tap(t, w, &w.ui, "wpage", 0)
	if w.page != 0 {
		t.Fatal("kropka")
	}
	w.key(0x27, false)
	tap(t, w, &w.ui, "wnext", 0)
	if !w.done() {
		t.Fatal("zaczynamy")
	}
	if !newWelcome(is).key(0x1B, false) {
		t.Fatal("Esc")
	}
}

// TestPanelsAccent: inny akcent barwi wszystko w oknach, tak jak na wyspie.
func TestPanelsAccent(t *testing.T) {
	odd := func(p panel) int {
		m := panelImage(p, 1)
		n := 0
		for i := 0; i < len(m.Pix); i += 4 {
			r, g, b := int(m.Pix[i]), int(m.Pix[i+1]), int(m.Pix[i+2])
			if d := r - b; d > 3 || d < -3 || g > r+3 {
				n++
			}
		}
		return n
	}
	for _, acc := range []string{"FF00FF", accentColors[0]} {
		colored := 0
		for k := 0; k <= secAbout+2; k++ {
			if k == secLook && acc == "FF00FF" {
				continue // próbki kolorów tła i akcentu są zawsze w swoich kolorach
			}
			is, _ := mk()
			is.cfg.Look.Accent = acc
			is.upd.state, is.upd.rel = "new", newRel("9.9")
			var p panel
			if k > secAbout {
				w := newWelcome(is)
				w.page = k - secAbout - 1
				p = w
			} else {
				sw := newSetWin(is)
				sw.sec = k
				sw.mouse(swSide+100, 150, true)
				p = sw
			}
			n := odd(p)
			if acc == "FF00FF" && n > 0 {
				t.Errorf("%d: %d punktów w innym kolorze", k, n)
			}
			colored += n
		}
		if acc != "FF00FF" && colored == 0 {
			t.Error("domyślny akcent bez kolorów")
		}
	}
}

func TestSettingsButton(t *testing.T) {
	is, p := mk()
	is.openPage(pgSettings)
	run(is, base, .5)
	is.click("swopen", 0)
	if logCount(p, "win:settings") != 1 {
		t.Fatal(p.log)
	}
}
