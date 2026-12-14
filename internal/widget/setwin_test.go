//go:build !windows

package widget

import (
	"strings"
	"testing"

	"wyspa/internal/gfx"
	"wyspa/internal/weather"
)

// tap klika strefę okna o danym id i argumencie (po narysowaniu).
func tap(t *testing.T, p Panel, u *ui, id string, arg int) {
	t.Helper()
	panelImage(p, 1)
	for _, z := range u.zones {
		if z.id == id && z.arg == arg {
			p.Mouse(z.x+z.w/2, z.y+z.h/2, true)
			p.Down()
			p.Up()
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
	sw := NewSetWin(is)
	panelImage(sw, 1)
	if sw.sec != secThemes {
		t.Fatal("okno otwiera się na motywach")
	}
	tap(t, sw, &sw.ui, "swsec", secGeneral)

	// przełącznik działa tak samo jak na wyspie
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Expand on hover")<<4)
	if !is.Cfg.HoverOpen {
		t.Fatal("rozwijanie po najechaniu")
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Language")<<4|1)
	if is.Cfg.Lang != "pl" {
		t.Fatal("język")
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Język")<<4)
	if is.Cfg.Lang != "" {
		t.Fatal("język z powrotem")
	}

	// kategorie i suwak: kliknięcie na początku toru ustawia najmniejszą wartość
	tap(t, sw, &sw.ui, "swsec", secLook)
	i := rowOf(t, sw, "Opacity")
	r := sw.rows[i]
	sw.Mouse(r.tx-5, 0, true)
	sw.drag = i + 1
	sw.slide()
	sw.Up()
	if is.Cfg.Look.Opacity != sliders[0].lo || sw.drag != 0 {
		t.Fatal("suwak", is.Cfg.Look.Opacity)
	}
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Accent")<<4|2)
	if !strings.EqualFold(is.Cfg.Look.Accent, accentColors[2]) {
		t.Fatal("akcent", is.Cfg.Look.Accent)
	}

	// woda: kroki celu
	tap(t, sw, &sw.ui, "swsec", secWater)
	g := is.waterToday().Goal
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Daily goal")<<4|2)
	if is.waterToday().Goal != g+250 {
		t.Fatal("cel", is.waterToday().Goal)
	}

	// strony: przycisk na kafelku chowa stronę, przeciągnięcie z dostępnych wstawia ją na wybrane miejsce
	tap(t, sw, &sw.ui, "swsec", secPages)
	if len(sw.tiles) != len(is.Cfg.Tabs) {
		t.Fatal("kafelki", len(sw.tiles))
	}
	first := is.Cfg.Tabs[0].ID
	for _, tl := range sw.tiles {
		if tl.id == first {
			sw.Mouse(tl.x+20, tl.y+20, true)
		}
	}
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swtilebtn", first)
	if is.tabOn(first) || is.visibleTabs()[0] == first {
		t.Fatal("ukrycie strony przyciskiem", is.Cfg.Tabs)
	}
	var from tileRect
	for _, tl := range sw.tiles {
		if tl.id == pgClip {
			from = tl
		}
	}
	sw.Mouse(from.x+30, from.y+30, true)
	sw.Down()
	panelImage(sw, 1)
	on := sw.onArea
	tx, ty := tilePos(on.x, on.y, sw.cols, 1) // na drugie miejsce
	sw.Mouse(tx+30, ty+30, true)
	panelImage(sw, 1)
	if !sw.tdrag.active || sw.tdrag.insertAt != 1 {
		t.Fatal("przeciąganie", sw.tdrag)
	}
	sw.Up()
	if v := is.visibleTabs(); !is.tabOn(pgClip) || v[1] != pgClip || sw.tdrag.id != -1 {
		t.Fatal("upuszczenie", v)
	}
	// i z powrotem do dostępnych
	panelImage(sw, 1)
	for _, tl := range sw.tiles {
		if tl.id == pgClip {
			from = tl
		}
	}
	sw.Mouse(from.x+30, from.y+30, true)
	sw.Down()
	sw.Mouse(sw.offArea.x+40, sw.offArea.y+40, true)
	sw.Up()
	if is.tabOn(pgClip) {
		t.Fatal("ukrycie przeciągnięciem")
	}

	// pogoda: prognoza na dni, pole miasta i Enter
	tap(t, sw, &sw.ui, "swsec", secWeather)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Forecast")<<4|1)
	if !is.Cfg.Weather.Days {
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
	sw.Typed("Krak")
	sw.Key(0x0D, false)
	if logCount(p, "city:Krak") != 1 || !is.cityBusy {
		t.Fatal("szukanie miasta", p.log)
	}
	is.CityResult([]weather.City{{Name: "Kraków", Region: "Polska", Lat: 50, Lon: 19}}, nil)
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Kraków")<<4)
	if is.Cfg.Weather.City != "Kraków" || logCount(p, "weather") != 1 {
		t.Fatal("wybór miasta", is.Cfg.Weather, p.log)
	}

	// wyszukiwarka, także bez polskich znaków
	sw.Key('F', true)
	sw.Typed("dzwiek")
	Polish.Store(true)
	panelImage(sw, 1)
	Polish.Store(false)
	if len(sw.rows) != 1 || sw.rows[0].title != "Dźwięk powiadomień" {
		t.Fatal("wyszukiwanie", len(sw.rows))
	}
	sw.Key(0x1B, false) // Esc czyści pole
	if len(sw.q.txt) != 0 || sw.Key(0x1B, false) || !sw.Key(0x1B, false) {
		t.Fatal("Esc")
	}

	tap(t, sw, &sw.ui, "swsec", secAbout)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Quit Dynamic Island")<<4)
	if logCount(p, "quit") != 1 {
		t.Fatal("zamykanie", p.log)
	}
	// kursor: łapka nad przyciskiem, strzałka obok
	sw.Mouse(swSide/2, sw.h-30, true)
	if !sw.Clickable() {
		t.Fatal("łapka")
	}
	sw.Mouse(swSide+5, sw.h-5, true)
	if sw.Clickable() {
		t.Fatal("strzałka")
	}
}

// TestSetWinPages: każda kategoria rysuje się i mieści w oknie o najmniejszym rozmiarze.
func TestSetWinPages(t *testing.T) {
	for _, lang := range []string{"", "pl"} {
		is, _ := mk()
		is.Cfg.Lang = lang
		Polish.Store(lang == "pl")
		is.Cfg.Muted = []mutedApp{{"a", "Discord"}}
		is.Cfg.MuteUntil = is.Now + 3600000
		sw := NewSetWin(is)
		for sec := 0; sec <= secAbout; sec++ {
			sw.sec = sec
			panelImage(sw, 1)
			switch {
			case sec == secThemes:
				n := 0
				for _, z := range sw.zones {
					if z.id == "swtheme" {
						n++
					}
				}
				if n != len(builtinThemes)+1 {
					t.Errorf("%s: motywy %d", lang, n)
				}
			case sec == secPages:
				if len(sw.tiles) != len(is.Cfg.Tabs) {
					t.Errorf("%s: kafelki %d", lang, len(sw.tiles))
				}
			case len(sw.rows) == 0:
				t.Errorf("%s %d: pusto", lang, sec)
			}
			for _, r := range sw.rows {
				if r.kind != rField && r.title == "" {
					t.Errorf("%d: wiersz bez tytułu", sec)
				}
				// tytuł i kontrolka mieszczą się obok siebie w najwęższym oknie
				w := float32(swMinW - swSide - 56)
				if tw := gfx.Measure(r.title, 13.5, gfx.Reg); r.kind != rInfo && r.kind != rField && tw+ctrlW(&r, w)+40 > w {
					t.Errorf("%s: %q za długie", lang, r.title)
				}
			}
		}
	}
	Polish.Store(false)
}

func TestWelcome(t *testing.T) {
	is, _ := mk()
	w := NewWelcome(is)
	tap(t, w, &w.ui, "wnext", 0)
	if w.page != 1 || w.Done() {
		t.Fatal("dalej")
	}
	tap(t, w, &w.ui, "wpage", 0)
	if w.page != 0 {
		t.Fatal("kropka")
	}
	w.Key(0x27, false)
	tap(t, w, &w.ui, "wnext", 0)
	if !w.Done() {
		t.Fatal("zaczynamy")
	}
	if !NewWelcome(is).Key(0x1B, false) {
		t.Fatal("Esc")
	}
}

// TestPanelsAccent: inny akcent barwi wszystko w oknach, tak jak na wyspie.
func TestPanelsAccent(t *testing.T) {
	odd := func(p Panel) int {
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
			if (k == secLook || k == secThemes) && acc == "FF00FF" {
				continue // próbki kolorów i motywów są zawsze w swoich kolorach
			}
			is, _ := mk()
			is.Cfg.Look.Accent = acc
			is.upd.state, is.upd.rel = "new", newRel("9.9")
			var p Panel
			if k > secAbout {
				w := NewWelcome(is)
				w.page = k - secAbout - 1
				p = w
			} else {
				sw := NewSetWin(is)
				sw.sec = k
				sw.Mouse(swSide+100, 150, true)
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

// TestThemes: zapis bieżącego wyglądu z nazwą, zastosowanie, usunięcie, eksport i import.
func TestThemes(t *testing.T) {
	is, p := mk()
	sw := NewSetWin(is)
	tap(t, sw, &sw.ui, "swtheme", 3) // Nothing
	if l := is.Cfg.Look; l.Font != gfx.FamNothing || l.Accent != "D71921" {
		t.Fatal("gotowy motyw", l)
	}
	tap(t, sw, &sw.ui, "swtheme", themeSave)
	if len(is.Cfg.Themes) != 1 || sw.focus != &sw.tname || sw.naming != 0 {
		t.Fatal("zapis bieżącego", is.Cfg.Themes)
	}
	sw.Typed("Czerwony")
	sw.Key(0x0D, false)
	if is.Cfg.Themes[0].Name != "Czerwony" || sw.naming != -1 || !is.Cfg.Themes[0].sameLook(&is.Cfg.Look) {
		t.Fatal("nazwa", is.Cfg.Themes)
	}
	tap(t, sw, &sw.ui, "swtheme", 0) // domyślny
	if is.Cfg.Look.Font != gfx.FamSystem {
		t.Fatal("domyślny")
	}
	tap(t, sw, &sw.ui, "swtheme", themeOwn)
	if is.Cfg.Look.Font != gfx.FamNothing {
		t.Fatal("własny motyw")
	}
	tap(t, sw, &sw.ui, "swexport", 0)
	if logCount(p, "save:Dynamic Island themes.json") != 1 || !strings.Contains(string(p.saved), `"Czerwony"`) {
		t.Fatal("eksport", p.log, string(p.saved))
	}
	tap(t, sw, &sw.ui, "swtheme", themeOwn) // najechanie pokazuje usuwanie
	tap(t, sw, &sw.ui, "swthemedel", 0)
	if len(is.Cfg.Themes) != 0 {
		t.Fatal("usunięcie")
	}
	tap(t, sw, &sw.ui, "swimport", 0)
	is.FileOpened(p.saved, nil)
	if len(is.Cfg.Themes) != 1 || is.Cfg.Themes[0].Name != "Czerwony" || is.themeMsg == "" {
		t.Fatal("import", is.Cfg.Themes)
	}
	is.FileOpened(p.saved, nil)
	if len(is.Cfg.Themes) != 1 {
		t.Fatal("ten sam motyw drugi raz")
	}
	// zły plik i podejrzane wartości
	if n, err := is.importThemes([]byte(`{"motywy":[{"nazwa":"x","tlo":"zzz","akcent":"FFFFFF"}]}`)); n != 0 || err == nil {
		t.Fatal("zły kolor", n, err)
	}
	if n, _ := is.importThemes([]byte(`[{"nazwa":"  Bardzo długa nazwa motywu, która się nie zmieści","tlo":"101010","akcent":"00FF00","czcionka":9}]`)); n != 0 {
		t.Fatal("zła czcionka")
	}
	if n, _ := is.importThemes([]byte(`{"nazwa":"Czerwony","tlo":"101010","akcent":"00FF00"}`)); n != 1 || is.Cfg.Themes[1].Name != "Czerwony 2" {
		t.Fatal("ta sama nazwa, inny wygląd", is.Cfg.Themes)
	}
	// wyszukiwarka znajduje motywy po nazwie
	sw.Key('F', true)
	sw.Typed("lime")
	panelImage(sw, 1)
	if len(sw.rows) != 1 || sw.rows[0].title != "Lime Night" {
		t.Fatal("szukanie motywu", len(sw.rows))
	}
}

// TestKeyRecord: nagrywanie skrótu w oknie ustawień.
func TestKeyRecord(t *testing.T) {
	is, _ := mk()
	sw := NewSetWin(is)
	sw.sec = secKeys
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Do not disturb")<<4)
	if !sw.Recording() || !is.KeyRec {
		t.Fatal("nagrywanie")
	}
	sw.RecordKey(0x11, ModCtrl) // sam Ctrl: czekamy dalej
	sw.RecordKey('Q', 0)        // sama litera: nie wolno
	if !sw.Recording() || sw.recMsg == "" {
		t.Fatal("sama litera")
	}
	sw.RecordKey('Q', ModCtrl|ModAlt)
	if sw.Recording() || is.KeyRec || is.Cfg.Keys.Hot[HkMute] != (Hotkey{ModCtrl | ModAlt, 'Q'}) {
		t.Fatal("zapis skrótu", is.Cfg.Keys.Hot)
	}
	// ta sama kombinacja przy innej czynności przechodzi na nią
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Open settings")<<4)
	sw.RecordKey('Q', ModCtrl|ModAlt)
	if is.Cfg.Keys.Hot[HkMute].VK != 0 || is.Cfg.Keys.Hot[HkSettings].VK != 'Q' {
		t.Fatal("przeniesienie", is.Cfg.Keys.Hot)
	}
	// Backspace usuwa, zamknięcie okna kończy nagrywanie
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Open settings")<<4)
	sw.RecordKey(0x08, 0)
	if is.Cfg.Keys.Hot[HkSettings].VK != 0 {
		t.Fatal("usunięcie")
	}
	panelImage(sw, 1)
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Open settings")<<4)
	sw.Closed()
	if is.KeyRec || sw.Recording() {
		t.Fatal("zamknięcie okna")
	}
	// modyfikator kółka
	tap(t, sw, &sw.ui, "swrow", rowOf(t, sw, "Switch pages")<<4|1)
	if is.Cfg.Keys.PageMod != ModAlt {
		t.Fatal("Alt + kółko")
	}
	// zamknięcie krzyżykiem, chwytanie okna za pasek
	if !sw.Caption(300, 20) || sw.Caption(300, 200) {
		t.Fatal("pasek tytułu")
	}
	tap(t, sw, &sw.ui, "swclose", 0)
	if !sw.Done() {
		t.Fatal("zamykanie")
	}
}

func TestSettingsButton(t *testing.T) {
	is, p := mk()
	is.openPage(PgSettings)
	run(is, base, .5)
	is.Click("swopen", 0)
	if logCount(p, "win:settings") != 1 {
		t.Fatal(p.log)
	}
}
