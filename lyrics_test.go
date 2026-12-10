//go:build !windows

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseLRC(t *testing.T) {
	l := parseLRC("[ar:Test Band]\r\n[ti:Sample]\r\n[offset:+500]\r\n[00:12.30]First\n[00:05.00][01:00.5]Twice\n\n[00:20.00]\n[00:25.10] Last  \n[bad]x\n[99:99.00]y\n[00:30.00]")
	want := []lyricLine{{4500, "Twice"}, {11800, "First"}, {19500, "♪"}, {24600, "Last"}, {29500, "♪"}, {60000, "Twice"}}
	if fmt.Sprint(l) != fmt.Sprint(want) {
		t.Fatalf("%v", l)
	}
	if lyricsCur(l, 0) != -1 || lyricsCur(l, 4400) != 0 || lyricsCur(l, 12000) != 1 || lyricsCur(l, 99000) != 5 {
		t.Fatal("bieżąca linijka")
	}
	if v, ok := lrcTime("01:02:50"); !ok || v != 62500 {
		t.Fatal("mm:ss:xx", v)
	}
	for in, want := range map[string]string{
		"Song - Remastered 2011": "Song", "Song (feat. Ola) [Live]": "Song", "Plain": "Plain", "(Intro)": "",
	} {
		if cleanTitle(in) != want {
			t.Errorf("cleanTitle(%q) = %q", in, cleanTitle(in))
		}
	}
	for in, want := range map[string]string{"A, B": "A", "A & B": "A", "A feat. B": "A", "Solo": "Solo", "Kuba x Ola": "Kuba"} {
		if firstArtist(in) != want {
			t.Errorf("firstArtist(%q) = %q", in, firstArtist(in))
		}
	}
}

// fakeLRCLIB udaje wyszukiwarkę LRCLIB: zwraca wyniki dla podanych tytułów.
func fakeLRCLIB(t *testing.T, hits map[string]string) (*lyricsClient, *[]string, *int) {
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
	lc := &lyricsClient{api: srv.URL + "/api", web: srv.Client()}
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
	r, err := lc.find(lyricsQuery{Title: "Sample Track", Artist: "Test Band", Dur: 214000})
	if err != nil || r == nil || !r.Synced || len(r.Lines) != 2 || r.Lines[1].Text != "two" {
		t.Fatal("tekst z czasami o właściwej długości", r, err)
	}
	// dopisek wydania i drugi wykonawca: drugie zapytanie z uproszczonymi danymi
	*asked = nil
	r, err = lc.find(lyricsQuery{Title: "Song - Remastered 2011", Artist: "Kuba, Ola", Dur: 181000})
	if err != nil || r == nil || r.Synced || len(r.Lines) != 1 || fmt.Sprint(*asked) != "[Song - Remastered 2011|Kuba, Ola Song|Kuba]" {
		t.Fatal("uproszczone zapytanie", r, err, *asked)
	}
	if r, err := lc.find(lyricsQuery{Title: "Quiet", Artist: "Ola", Dur: 100000}); err != nil || r == nil || !r.Instrumental {
		t.Fatal("utwór instrumentalny", r, err)
	}
	if r, err := lc.find(lyricsQuery{Title: "Sample Track", Artist: "Test Band", Dur: 120000}); r != nil || err != nil {
		t.Fatal("inna długość utworu to inne nagranie", r, err)
	}
	if r, err := lc.find(lyricsQuery{Title: "Nothing", Artist: "Nobody"}); r != nil || err != nil {
		t.Fatal("brak tekstu", r, err)
	}
	*status = 500
	if _, err := lc.find(lyricsQuery{Title: "Secret Title", Artist: "X"}); err == nil || strings.Contains(err.Error(), "Secret") {
		t.Fatal("błąd serwera bez tytułu w treści", err)
	}
	*status = 404
	if r, err := lc.find(lyricsQuery{Title: "Gone", Artist: "X"}); r != nil || err != nil {
		t.Fatal("404", r, err)
	}
	lc.api = "https://127.0.0.1:1/api" // nikt nie słucha: błąd sieci bez adresu z tytułem
	if _, err := lc.find(lyricsQuery{Title: "Secret Title", Artist: "X"}); err == nil || strings.Contains(err.Error(), "Secret") {
		t.Fatal("błąd sieci", err)
	}
}

// Przycisk napisów poszerza stronę muzyki; tekst przychodzi raz na utwór i podąża za muzyką.
func TestLyricsOnIsland(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.mouse(0, 20)
	m := sampleMedia()
	m.Album, m.PosAt = "Album", is.now
	is.setMedia(m)
	is.openPage(pgMedia)
	at = run(is, at, 1)
	if logCount(p, "lyrics:Sample Track") != 0 || is.w.v != pageW {
		t.Fatal("napisy wyłączone: bez zapytań i bez kolumny", p.log)
	}
	at = hit(t, is, at, "lyrics", 0)
	at = run(is, at, 1)
	if !is.cfg.Lyrics || is.w.v < pageW+lyrW-1 || logCount(p, "lyrics:Sample Track") != 1 || is.lyr.state != "load" {
		t.Fatal("włączone napisy", is.cfg.Lyrics, is.w.v, p.log, is.lyr.state)
	}
	is.lyricsResult("inny utwór", nil, nil) // spóźniona odpowiedź o poprzedni utwór
	if is.lyr.state != "load" {
		t.Fatal("cudza odpowiedź", is.lyr.state)
	}
	is.lyricsResult(lyricsKey(m), sampleLyrics(), nil)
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
		if z := is.zones[i]; z.id != "page" && (z.x < -is.w.v/2 || z.x+z.w > is.w.v/2+1) {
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
	is.media.Pos, is.media.PosAt = 105000, is.now
	at = run(is, at, 2)
	if is.lyr.y.v <= y0+20 {
		t.Fatal("tekst nie przewinął się dalej", y0, is.lyr.y.v)
	}

	// następny utwór: nowe zapytanie, a po powrocie do poprzedniego tekst z pamięci
	n := *m
	n.Title = "Other Song"
	is.setMedia(&n)
	at = run(is, at, .2)
	if logCount(p, "lyrics:Other Song") != 0 {
		t.Fatal("pyta, zanim wykonawca nadąży za tytułem")
	}
	at = run(is, at, 1)
	if logCount(p, "lyrics:Other Song") != 1 || is.lyr.state != "load" {
		t.Fatal("nowy utwór", p.log, is.lyr.state)
	}
	is.lyricsResult(lyricsKey(&n), nil, nil)
	at = run(is, at, .1)
	if is.lyr.state != "none" {
		t.Fatal("brak tekstu", is.lyr.state)
	}
	is.setMedia(m)
	at = run(is, at, 1)
	if logCount(p, "lyrics:Sample Track") != 1 || is.lyr.state != "ok" {
		t.Fatal("tekst z pamięci", p.log, is.lyr.state)
	}

	// błąd sieci: komunikat i ponowna próba po minucie, tylko na stronie muzyki
	is.setMedia(&n)
	is.lyr.cache = nil
	at = run(is, at, 1)
	is.lyricsResult(lyricsKey(&n), nil, fmt.Errorf("offline"))
	if is.lyr.state != "error" {
		t.Fatal(is.lyr.state)
	}
	asks := logCount(p, "lyrics:Other Song")
	at = run(is, at, 2)
	is.now += lyrRetry
	at = run(is, at.Add(lyrRetry*1e6), .2)
	if logCount(p, "lyrics:Other Song") != asks+1 {
		t.Fatal("ponowna próba", p.log)
	}

	// wyłączenie: strona wraca do zwykłej szerokości
	at = hit(t, is, at, "lyrics", 0)
	run(is, at, 1.5)
	if is.cfg.Lyrics || is.w.v != pageW {
		t.Fatal("wyłączone napisy", is.w.v)
	}
}

// Kółko nad kropkami przełącza strony po kolei; na końcach się zatrzymuje.
func TestNavDots(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.mouse(0, 20)
	is.openPage(pgMedia)
	at = run(is, at, 1)
	// kursor na brzegu paska, między kropkami: strona zmienia wysokość, więc pasek szukamy za każdym razem
	overBar := func() {
		t.Helper()
		frame(is, 1.5)
		for _, z := range is.zones {
			if z.id == "navbar" {
				is.mouse(z.x+3, z.y+z.h/2)
				return
			}
		}
		t.Fatal("brak paska kropek")
	}
	nav := is.navPages()
	for k := 1; k < len(nav)+2; k++ {
		overBar()
		is.wheel(-1)
		at = run(is, at, .4)
		if want := nav[min(k, len(nav)-1)]; is.cfg.Page != want {
			t.Fatal("w dół: następna strona", k, is.cfg.Page, want)
		}
	}
	overBar()
	is.wheel(2)
	if is.cfg.Page != nav[len(nav)-3] {
		t.Fatal("w górę o dwie", is.cfg.Page)
	}
	at = run(is, at, .4)
	at = hit(t, is, at, "nav", pgAlarm)
	if is.cfg.Page != pgAlarm {
		t.Fatal("kliknięta kropka", is.cfg.Page)
	}
	// nad stroną muzyki kółko dalej zmienia głośność, a nie stronę
	is.openPage(pgMedia)
	is.setMedia(sampleMedia())
	run(is, at, .5)
	is.mouse(0, is.y.v+hdrH+60)
	is.wheel(-1)
	if is.cfg.Page != pgMedia {
		t.Fatal("kółko nad muzyką zmieniło stronę")
	}
}

func TestHeaderDate(t *testing.T) {
	if longDate(base) != "Tue 8 Dec 2026" {
		t.Fatal(longDate(base))
	}
	polish.Store(true)
	defer polish.Store(false)
	if longDate(base) != "wt. 8 gru 2026" {
		t.Fatal(longDate(base))
	}
}
