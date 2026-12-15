//go:build !windows

package widget

import (
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wyspa/internal/gfx"
	"wyspa/internal/lyrics"
)

func TestParseLRC(t *testing.T) {
	l := lyrics.ParseLRC("[ar:Test Band]\r\n[ti:Sample]\r\n[offset:+500]\r\n[00:12.30]First\n[00:05.00][01:00.5]Twice\n\n[00:20.00]\n[00:25.10] Last  \n[bad]x\n[99:99.00]y\n[00:30.00]")
	want := []lyrics.Line{{At: 4500, Text: "Twice"}, {At: 11800, Text: "First"}, {At: 19500, Text: "♪"}, {At: 24600, Text: "Last"}, {At: 29500, Text: "♪"}, {At: 60000, Text: "Twice"}}
	if fmt.Sprint(l) != fmt.Sprint(want) {
		t.Fatalf("%v", l)
	}
	if lyricsCur(l, 0) != -1 || lyricsCur(l, 4400) != 0 || lyricsCur(l, 12000) != 1 || lyricsCur(l, 99000) != 5 {
		t.Fatal("bieżąca linijka")
	}
	if v, ok := lyrics.LrcTime("01:02:50"); !ok || v != 62500 {
		t.Fatal("mm:ss:xx", v)
	}
	for in, want := range map[string]string{
		"Song - Remastered 2011": "Song", "Song (feat. Ola) [Live]": "Song", "Plain": "Plain", "(Intro)": "",
	} {
		if lyrics.CleanTitle(in) != want {
			t.Errorf("cleanTitle(%q) = %q", in, lyrics.CleanTitle(in))
		}
	}
	for in, want := range map[string]string{"A, B": "A", "A & B": "A", "A feat. B": "A", "Solo": "Solo", "Kuba x Ola": "Kuba"} {
		if lyrics.FirstArtist(in) != want {
			t.Errorf("firstArtist(%q) = %q", in, lyrics.FirstArtist(in))
		}
	}
}

// fakeLRCLIB udaje wyszukiwarkę LRCLIB: zwraca wyniki dla podanych tytułów.
func fakeLRCLIB(t *testing.T, hits map[string]string) (*lyrics.Client, *[]string, *int) {
	var asked []string
	status := 200
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search" || !strings.Contains(r.Header.Get("User-Agent"), "Dynamic-Island-for-Windows/") {
			t.Error("zapytanie", r.URL.Path, r.Header.Get("User-Agent"))
		}
		q := r.URL.Query().Get("track_name") + "|" + r.URL.Query().Get("artist_name")
		asked = append(asked, q)
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		if js, ok := hits[q]; ok {
			fmt.Fprint(w, js)
			return
		}
		fmt.Fprint(w, "[]")
	}))
	t.Cleanup(srv.Close)
	lc := &lyrics.Client{Api: srv.URL + "/api", Web: srv.Client()}
	return lc, &asked, &status
}

func TestLyricsClient(t *testing.T) {
	lc, asked, status := fakeLRCLIB(t, map[string]string{
		"Sample Track|Test Band": `[{"trackName":"Sample Track","artistName":"Test Band","duration":300,"syncedLyrics":"[00:01.00]too long"},
			{"trackName":"Sample Track","artistName":"Test Band","duration":214.4,"plainLyrics":"plain one\nplain two"},
			{"trackName":"Sample Track","artistName":"Test Band","albumName":"Album","duration":213.2,"syncedLyrics":"[00:01.00]one\n[00:02.00]two"}]`,
		"Song|Kuba": `[{"trackName":"Song","artistName":"Kuba","duration":180,"plainLyrics":"la la"}]`,
		"Quiet|Ola": `[{"trackName":"Quiet","artistName":"Ola","duration":100,"instrumental":true}]`,
	})
	r, err := lc.Find(lyrics.Query{Title: "Sample Track", Artist: "Test Band", Dur: 214000})
	if err != nil || r == nil || !r.Synced || len(r.Lines) != 2 || r.Lines[1].Text != "two" {
		t.Fatal("tekst z czasami o właściwej długości", r, err)
	}
	// dopisek wydania i drugi wykonawca: drugie zapytanie z uproszczonymi danymi
	*asked = nil
	r, err = lc.Find(lyrics.Query{Title: "Song - Remastered 2011", Artist: "Kuba, Ola", Dur: 181000})
	if err != nil || r == nil || r.Synced || len(r.Lines) != 1 || fmt.Sprint(*asked) != "[Song - Remastered 2011|Kuba, Ola Song|Kuba]" {
		t.Fatal("uproszczone zapytanie", r, err, *asked)
	}
	if r, err := lc.Find(lyrics.Query{Title: "Quiet", Artist: "Ola", Dur: 100000}); err != nil || r == nil || !r.Instrumental {
		t.Fatal("utwór instrumentalny", r, err)
	}
	if r, err := lc.Find(lyrics.Query{Title: "Sample Track", Artist: "Test Band", Dur: 120000}); r != nil || err != nil {
		t.Fatal("inna długość utworu to inne nagranie", r, err)
	}
	if r, err := lc.Find(lyrics.Query{Title: "Nothing", Artist: "Nobody"}); r != nil || err != nil {
		t.Fatal("brak tekstu", r, err)
	}
	*status = 500
	if _, err := lc.Find(lyrics.Query{Title: "Secret Title", Artist: "X"}); err == nil || strings.Contains(err.Error(), "Secret") {
		t.Fatal("błąd serwera bez tytułu w treści", err)
	}
	*status = 404
	if r, err := lc.Find(lyrics.Query{Title: "Gone", Artist: "X"}); r != nil || err != nil {
		t.Fatal("404", r, err)
	}
	lc.Api = "https://127.0.0.1:1/api" // nikt nie słucha: błąd sieci bez adresu z tytułem
	if _, err := lc.Find(lyrics.Query{Title: "Secret Title", Artist: "X"}); err == nil || strings.Contains(err.Error(), "Secret") {
		t.Fatal("błąd sieci", err)
	}
}

// Przycisk napisów poszerza stronę muzyki; tekst przychodzi raz na utwór i podąża za muzyką.
func TestLyricsOnIsland(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	m := sampleMedia()
	m.Album, m.PosAt = "Album", is.Now
	is.SetMedia(m)
	is.openPage(PgMedia)
	at = run(is, at, 1)
	if logCount(p, "lyrics:Sample Track") != 0 || is.W.v != pageW {
		t.Fatal("napisy wyłączone: bez zapytań i bez kolumny", p.log)
	}
	at = hit(t, is, at, "lyrics", 0)
	at = run(is, at, 1)
	if !is.Cfg.Lyrics || is.W.v < pageW+lyrW-1 || logCount(p, "lyrics:Sample Track") != 1 || is.lyr.state != "load" {
		t.Fatal("włączone napisy", is.Cfg.Lyrics, is.W.v, p.log, is.lyr.state)
	}
	is.LyricsResult("inny utwór", nil, nil) // spóźniona odpowiedź o poprzedni utwór
	if is.lyr.state != "load" {
		t.Fatal("cudza odpowiedź", is.lyr.state)
	}
	is.LyricsResult(lyricsKey(m), sampleLyrics(), nil)
	at = run(is, at, 1.5)
	if is.lyr.state != "ok" {
		t.Fatal(is.lyr.state)
	}
	frame(is, 1.5)
	var line *zone
	for i := range is.zones {
		if z := &is.zones[i]; z.id == "lyric" && z.arg == 6 {
			line = z
		}
		if z := is.zones[i]; z.id != "page" && (z.x < -is.W.v/2 || z.x+z.w > is.W.v/2+1) {
			t.Errorf("strefa %s poza wyspą", z.id)
		}
	}
	if line == nil {
		t.Fatal("brak klikalnej linijki")
	}
	at = hit(t, is, at, "lyric", 6) // kliknięta linijka przewija utwór
	if p.log[len(p.log)-1] != "media:seek" || is.media.Pos != sampleLyrics().Lines[6].At {
		t.Fatal("przewijanie do linijki", p.log, is.media.Pos)
	}
	// kolumna podąża za muzyką
	y0 := is.lyr.y.v
	is.media.Pos, is.media.PosAt = 105000, is.Now
	at = run(is, at, 2)
	if is.lyr.y.v <= y0+20 {
		t.Fatal("tekst nie przewinął się dalej", y0, is.lyr.y.v)
	}

	// następny utwór: nowe zapytanie, a po powrocie do poprzedniego tekst z pamięci
	n := *m
	n.Title = "Other Song"
	is.SetMedia(&n)
	at = run(is, at, .2)
	if logCount(p, "lyrics:Other Song") != 0 {
		t.Fatal("pyta, zanim wykonawca nadąży za tytułem")
	}
	at = run(is, at, 1)
	if logCount(p, "lyrics:Other Song") != 1 || is.lyr.state != "load" {
		t.Fatal("nowy utwór", p.log, is.lyr.state)
	}
	is.LyricsResult(lyricsKey(&n), nil, nil)
	at = run(is, at, .1)
	if is.lyr.state != "none" {
		t.Fatal("brak tekstu", is.lyr.state)
	}
	is.SetMedia(m)
	at = run(is, at, 1)
	if logCount(p, "lyrics:Sample Track") != 1 || is.lyr.state != "ok" {
		t.Fatal("tekst z pamięci", p.log, is.lyr.state)
	}

	// błąd sieci: komunikat i ponowna próba po minucie, tylko na stronie muzyki
	is.SetMedia(&n)
	is.lyr.cache = nil
	at = run(is, at, 1)
	is.LyricsResult(lyricsKey(&n), nil, fmt.Errorf("offline"))
	if is.lyr.state != "error" {
		t.Fatal(is.lyr.state)
	}
	asks := logCount(p, "lyrics:Other Song")
	at = run(is, at, 2)
	is.Now += lyrRetry
	at = run(is, at.Add(lyrRetry*1e6), .2)
	if logCount(p, "lyrics:Other Song") != asks+1 {
		t.Fatal("ponowna próba", p.log)
	}

	// wyłączenie: strona wraca do zwykłej szerokości
	at = hit(t, is, at, "lyrics", 0)
	run(is, at, 1.5)
	if is.Cfg.Lyrics || is.W.v != pageW {
		t.Fatal("wyłączone napisy", is.W.v)
	}
}

// navZones: ile stref „nav” (ikon albo kropek stron) jest na rozwiniętej wyspie.
func navZones(is *Island) int {
	frame(is, 1.5)
	n := 0
	for _, z := range is.zones {
		if z.id == "nav" {
			n++
		}
	}
	return n
}

// Kreska z kropkami stron jest zawsze widoczna, także gdy kursor jest wysoko na wyspie albo poza nią;
// bez nawigacji na dole nie ma nic, a strony zmienia Ctrl + kółko.
func TestNavDots(t *testing.T) {
	is, _ := mk()
	is.Cfg.Look.Nav = navDotsStyle
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgTimer)
	at = run(is, at, 1)
	if is.H.v != is.fullH(PgTimer) || is.fullH(PgTimer) != is.bodyY(PgTimer)+is.pageH(PgTimer)-50+navH || navZones(is) != len(is.navPages()) {
		t.Fatal("kropki widać od razu", is.H.v, navZones(is))
	}
	at = hit(t, is, at, "nav", pgAlarm)
	if is.Cfg.Page != pgAlarm {
		t.Fatal("kliknięta kropka", is.Cfg.Page)
	}
	is.Mouse(0, is.Y.v+is.hdr()+40)
	at = run(is, at, .8)
	if is.H.v != is.fullH(pgAlarm) || navZones(is) != len(is.navPages()) {
		t.Fatal("kropki schowały się po odjechaniu", is.H.v)
	}
	// bez nawigacji: mały margines na dole, żadnych ikon ani kropek; Ctrl + kółko dalej działa
	is.Cfg.Look.Nav = navNone
	at = run(is, at, .8)
	if is.H.v != is.bodyY(pgAlarm)+is.pageH(pgAlarm)-50+navPad || navZones(is) != 0 {
		t.Fatal("bez nawigacji", is.H.v, navZones(is))
	}
	is.WheelCtrl(-1)
	run(is, at, .8)
	if is.Cfg.Page == pgAlarm {
		t.Fatal("Ctrl + kółko bez nawigacji")
	}
	// ustawienie z wersji 1.3 („kropki”) przechodzi na nowy wybór
	l := look{Dots: true}
	l.fix()
	if l.Nav != navDotsStyle || l.Dots {
		t.Fatal("stare kropki", l)
	}
	l = look{Nav: 7}
	if l.fix(); l.Nav != navIconsStyle {
		t.Fatal("zły styl", l.Nav)
	}
}

// Ctrl + kółko zmienia stronę wszędzie na wyspie; samo kółko działa tylko na elementach, które go używają.
func TestWheelPages(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	m := sampleMedia()
	m.PosAt = is.Now
	is.SetMedia(m)
	is.Volume(.5, 0)
	is.openPage(PgMedia)
	at = run(is, at, 1)
	over(t, is, "tlarea", 0) // oś czasu muzyki: głośność
	is.Wheel(-1)
	if is.Cfg.Page != PgMedia || p.log[len(p.log)-1] != "vol" {
		t.Fatal("kółko nad osią czasu", is.Cfg.Page, p.log)
	}
	at = run(is, at, 2)
	over(t, is, "app", 0) // okładka: samo kółko nic nie robi
	n := len(p.log)
	is.Wheel(-1)
	if is.Cfg.Page != PgMedia || len(p.log) != n {
		t.Fatal("samo kółko nad okładką", is.Cfg.Page, p.log[n:])
	}
	nav := is.navPages()
	is.WheelCtrl(-1) // Ctrl + kółko: następna strona
	if is.Cfg.Page != nav[1] {
		t.Fatal("Ctrl + kółko", is.Cfg.Page)
	}
	is.WheelCtrl(-1) // kolejne zdarzenie od razu przełącza dalej, animacja nadąża
	if is.Cfg.Page != nav[2] {
		t.Fatal("szybkie kręcenie", is.Cfg.Page)
	}
	at = run(is, at, .5)
	is.openPage(PgTimer)
	at = run(is, at, .8)
	set := is.Cfg.Timer.Set
	over(t, is, "truler", 0)
	is.Wheel(1)
	over(t, is, "tedit", 0)
	is.Wheel(1)
	if is.Cfg.Page != PgTimer || is.Cfg.Timer.Set <= set {
		t.Fatal("kółko nad podziałką i czasem minutnika", is.Cfg.Page, is.Cfg.Timer.Set)
	}
	set = is.Cfg.Timer.Set
	is.WheelCtrl(1) // Ctrl + kółko nad podziałką: poprzednia strona, minutnik bez zmian
	if is.Cfg.Page == PgTimer || is.Cfg.Timer.Set != set {
		t.Fatal("Ctrl + kółko nad podziałką", is.Cfg.Page, is.Cfg.Timer.Set)
	}
	is.WheelCtrl(99) // na początku listy stron zostaje pierwsza
	if is.Cfg.Page != nav[0] {
		t.Fatal("pierwsza strona", is.Cfg.Page)
	}
	is.Cfg.Page = PgTimer // zwinięta wyspa: Ctrl + kółko nic nie zmienia
	is.open = false
	run(is, at, .5)
	is.WheelCtrl(-1)
	if is.Cfg.Page != PgTimer {
		t.Fatal("zwinięta wyspa", is.Cfg.Page)
	}
}

// Na dole domyślnie ikony stron, zawsze widoczne; w ustawieniach wyglądu można je zamienić na kropki.
func TestNavIcons(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgTimer)
	at = run(is, at, 1)
	frame(is, 1.5)
	n := 0
	for _, z := range is.zones {
		if z.id == "nav" {
			n++
		}
	}
	if is.Cfg.Look.Nav != navIconsStyle || n != len(is.navPages()) || is.H.v != is.fullH(PgTimer) {
		t.Fatal("ikony stron bez najechania", n)
	}
	at = hit(t, is, at, "nav", PgStop)
	if is.Cfg.Page != PgStop {
		t.Fatal("kliknięta ikona", is.Cfg.Page)
	}
	is.setTab = 1
	is.openPage(PgSettings)
	at = run(is, at, .8)
	at = hit(t, is, at, "navstyle", 1)
	if is.Cfg.Look.Nav != navDotsStyle {
		t.Fatal("kropki w ustawieniach wyglądu")
	}
	at = hit(t, is, at, "navstyle", 2)
	if is.Cfg.Look.Nav != navNone {
		t.Fatal("bez nawigacji w ustawieniach wyglądu")
	}
	at = hit(t, is, at, "lookreset", 0)
	if is.Cfg.Look.Nav != navIconsStyle || p == nil {
		t.Fatal("przywrócenie domyślnego wyglądu: ikony")
	}
	_ = at
}

// Przy więcej niż 9 stronach ikony nie mieszczą się na dole wyspy, więc zamieniają się w kropki.
func TestNavManyPages(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgTimer)
	at = run(is, at, 1)
	if len(is.navPages()) > maxNavIcons || is.navStyle() != navIconsStyle {
		t.Fatal("domyślnie ikony", len(is.navPages()))
	}
	for _, p := range []int{pgClip, pgCal, pgShelf} {
		is.setTabOn(p, true)
	}
	run(is, at, 1)
	frame(is, 1.5)
	if is.navStyle() != navDotsStyle || is.Cfg.Look.Nav != navIconsStyle {
		t.Fatal("12 stron: kropki, ustawienie bez zmian")
	}
	for _, z := range is.zones {
		if z.id == "nav" && (z.x < -is.W.v/2 || z.x+z.w > is.W.v/2) {
			t.Fatal("kropka poza wyspą", z)
		}
	}
	if is.H.v != is.fullH(PgTimer) || is.navBottom() != navH {
		t.Fatal("dół strony jak przy kropkach")
	}
}

// Przy włączonych napisach mała wyspa jest cały czas widoczna i pokazuje bieżącą linijkę zamiast tytułu.
func TestLyricsCompact(t *testing.T) {
	is, p := mk()
	is.Cfg.Vis = visHidden // bez napisów mała wyspa chowa się całkiem
	at := run(is, base, .5)
	m := sampleMedia()
	m.PosAt, m.Playing = is.Now, false
	is.SetMedia(m)
	at = run(is, at, 1)
	if is.Key.Kind != VHidden {
		t.Fatal("bez napisów schowana", is.Key)
	}
	is.Cfg.Lyrics = true
	at = run(is, at, 1)
	if logCount(p, "lyrics:Sample Track") != 1 {
		t.Fatal("tekst potrzebny też dla małej wyspy", p.log)
	}
	is.LyricsResult(lyricsKey(m), sampleLyrics(), nil)
	at = run(is, at, 1)
	line, ok := is.lyricNow()
	if !ok || line != sampleLyrics().Lines[5].Text || is.Key != (ViewKey{vCompact, actMedia}) {
		t.Fatal("mała wyspa z bieżącą linijką", line, ok, is.Key)
	}
	if want := min(max(gfx.Measure(line, 13.5, gfx.Bold)+70, 190), 470); abs(is.W.v-want) > .5 {
		t.Fatal("szerokość według linijki", is.W.v, want)
	}
	frame(is, 1.5)
	is.media.Pos, is.media.PosAt = 91000, is.Now // następna linijka
	at = run(is, at, 1)
	if l, _ := is.lyricNow(); l != sampleLyrics().Lines[6].Text || is.lyr.line != l {
		t.Fatal("następna linijka", l)
	}
	is.media.Pos = 10000 // przed pierwszą linijką: jak bez napisów (okładka i tytuł)
	if _, ok := is.lyricNow(); ok {
		t.Fatal("przed pierwszą linijką")
	}
	is.media.Pos = 91000
	is.Cfg.Lyrics = false // wyłączone napisy: wszystko jak wcześniej
	run(is, at, 1)
	if _, ok := is.lyricNow(); ok || is.Key.Kind != VHidden {
		t.Fatal("po wyłączeniu napisów", is.Key)
	}
}

// Zegar można całkiem ukryć: znika z paska na górze, a bez baterii znika cały pasek.
func TestHideClock(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.setTab = tabGeneral
	is.openPage(PgSettings)
	at = run(is, at, 1)
	h := is.fullH(PgSettings)
	at = hit(t, is, at, "opt", 6)
	if !is.Cfg.NoClock || is.hdr() != 0 || is.fullH(PgSettings) >= h {
		t.Fatal("ukryty zegar", is.Cfg.NoClock, is.hdr())
	}
	is.SetBattery(Battery{Ok: true, Pct: .5})
	if is.hdr() == 0 {
		t.Fatal("bateria zostaje na górze")
	}
	hit(t, is, at, "opt", 6)
	if is.Cfg.NoClock {
		t.Fatal("ponowne włączenie")
	}
	is.Cfg.Look.Notch = true // w stylu Notch pasek jest niższy niż w stylu Wyspa
	run(is, at, 2)
	if is.hdr() >= hdrMax {
		t.Fatal("notch", is.hdr())
	}
}

func TestHeaderDate(t *testing.T) {
	if longDate(base) != "Tue 8 Dec 2026" {
		t.Fatal(longDate(base))
	}
	Polish.Store(true)
	defer Polish.Store(false)
	if longDate(base) != "wt. 8 gru 2026" {
		t.Fatal(longDate(base))
	}
}

// Zmiana strony przesuwa treść w bok: dalsza strona wjeżdża z prawej, strony pośrednie przelatują,
// a powrót jedzie w drugą stronę. Otwarcie wyspy nie przesuwa niczego.
func TestPageSlide(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	nav := is.navPages()
	is.openPage(nav[0])
	at = run(is, at, .05)
	if is.slide.v != 0 {
		t.Fatal("otwarcie wyspy bez przesuwania", is.slide.v)
	}
	at = run(is, at, 1)
	is.openPage(nav[3]) // trzy strony dalej
	var seen []float32
	for i := 0; i < 60; i++ {
		at = run(is, at, 1.0/60)
		frame(is, 1.5)
		seen = append(seen, is.slide.v/100)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] < seen[i-1]-.001 {
			t.Fatal("cofa się", seen)
		}
	}
	mid := false
	for _, v := range seen {
		mid = mid || v > 1.2 && v < 1.8 // przelatuje przez strony pośrednie
	}
	if !mid || seen[len(seen)-1] != 3 {
		t.Fatal("przelot do strony docelowej", seen)
	}
	frame(is, 1.5)
	n := 0
	for _, z := range is.zones {
		if z.id != "page" && z.id != "navbar" && z.id != "nav" {
			n++
		}
	}
	if n == 0 {
		t.Fatal("po przesunięciu strona docelowa jest klikalna")
	}
	is.openPage(nav[1]) // powrót: w drugą stronę
	at = run(is, at, .08)
	if v := is.slide.v / 100; v >= 3 || v <= 1 {
		t.Fatal("powrót", v)
	}
	run(is, at, 1)
	if is.slide.v != 100 {
		t.Fatal("na miejscu", is.slide.v)
	}
}

// Tło w kolorze okładki jest jedno dla całej wyspy: przy zwijaniu strony z napisami do małej wyspy
// i z powrotem nie znika ani na chwilę, a dół wyspy nigdy nie robi się czarny.
func TestGlowTransitions(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	m := sampleMedia()
	m.PosAt, m.Art = is.Now, solidPic(gfx.RGB{R: 40, G: 90, B: 200})
	is.SetMedia(m)
	is.Cfg.Lyrics = true
	is.LyricsResult(lyricsKey(m), sampleLyrics(), nil)
	is.openPage(PgMedia)
	at = run(is, at, 1.5)
	check := func(why string) {
		t.Helper()
		if g := is.ArtA.v / 100; g < .95 {
			t.Fatal(why, ": tło okładki przygasło", g)
		}
		c, x, y := frame(is, 1)
		yy := int(is.Y.v+is.H.v-6) - y
		xx := int(-is.W.v/2+30) - x
		i := (yy*c.W + xx) * 4
		if c.Mask[yy*c.W+xx] == 255 && int(c.Pix[i]) < 40 { // niebieski kanał (BGRA)
			t.Fatal(why, ": czarny dół wyspy", c.Pix[i:i+3], is.H.v)
		}
	}
	check("strona")
	is.Mouse(3000, 900) // zwinięcie do małej wyspy z linijką tekstu
	for i := 0; i < 50; i++ {
		at = run(is, at, 1.0/60)
		check("zwijanie")
	}
	if is.Key != (ViewKey{vCompact, actMedia}) {
		t.Fatal(is.Key)
	}
	is.Mouse(0, 20) // i z powrotem
	is.Expand()
	for i := 0; i < 50; i++ {
		at = run(is, at, 1.0/60)
		check("rozwijanie")
	}
}

func solidPic(c gfx.RGB) *gfx.Pic {
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return gfx.NewPic(m)
}

// Przycięcie płótna od dołu: treść strony nie rysuje się na pasku stron.
func TestCanvasClip(t *testing.T) {
	c := &gfx.Canvas{W: 10, H: 10, Pix: make([]byte, 400), Mask: make([]uint8, 100), S: 1, Alpha: 1}
	for i := range c.Mask {
		c.Mask[i] = 255
	}
	c.ClipEnd = 5*c.W + 1
	c.Rect(0, 0, 10, 10, 0, gfx.RGB{R: 255, G: 255, B: 255}, 1)
	if c.Pix[(2*c.W+3)*4] == 0 || c.Pix[(7*c.W+3)*4] != 0 {
		t.Fatal("przycięcie", c.Pix[(2*c.W+3)*4], c.Pix[(7*c.W+3)*4])
	}
}
