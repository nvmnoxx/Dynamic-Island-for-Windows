//go:build !windows

package widget

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// copyText udaje, że użytkownik skopiował tekst, i daje wyspie czas na odczyt schowka.
func copyText(is *Island, p *nop, at time.Time, s string) time.Time {
	p.clipS = s
	p.clipN++
	return run(is, at, .5)
}

func clipTexts(is *Island) string {
	var out []string
	for _, c := range is.clips {
		out = append(out, c.Text)
	}
	return strings.Join(out, "|")
}

// Historia schowka: domyślnie wyłączona i ukryta, po włączeniu pomija to, co już leżało w schowku.
func TestClipboardOffByDefault(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	if is.Cfg.ClipOn || is.tabOn(pgClip) {
		t.Fatal("domyślnie wyłączone i ukryte", is.Cfg.ClipOn, is.tabOn(pgClip))
	}
	at = copyText(is, p, at, "secret")
	if len(is.clips) != 0 {
		t.Fatal("wyłączona historia nie zapisuje", clipTexts(is))
	}
	p.clipS, p.clipN = "before", p.clipN+1
	is.setClipOn(true)
	if !is.Cfg.ClipOn || !is.tabOn(pgClip) {
		t.Fatal("włączenie pokazuje stronę")
	}
	at = run(is, at, .5)
	if len(is.clips) != 0 {
		t.Fatal("to, co było w schowku przed włączeniem, nie trafia do historii", clipTexts(is))
	}
	copyText(is, p, at, "after")
	if clipTexts(is) != "after" {
		t.Fatal("nowa kopia", clipTexts(is))
	}
}

// Powtórzony tekst przesuwa się na początek, puste teksty są pomijane, historia ma limit.
func TestClipboardHistory(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.setClipOn(true)
	at = run(is, at, .5)
	for _, s := range []string{"a", "b", "  \n\t", "a"} {
		at = copyText(is, p, at, s)
	}
	if got := clipTexts(is); got != "a|b" {
		t.Fatal("kolejność", got)
	}
	p.clipHide = true // tajna zawartość z menedżera haseł
	at = copyText(is, p, at, "password")
	p.clipHide = false
	if got := clipTexts(is); got != "a|b" {
		t.Fatal("tajne teksty są pomijane", got)
	}
	for i := 0; i < clipMaxN+5; i++ {
		at = copyText(is, p, at, strings.Repeat("x", i+1))
	}
	if len(is.clips) != clipMaxN || is.clips[0].Text != strings.Repeat("x", clipMaxN+5) {
		t.Fatal("limit", len(is.clips))
	}
	copyText(is, p, at, strings.Repeat("y", clipMaxB+1))
	if len(is.clips) != clipMaxN || strings.HasPrefix(is.clips[0].Text, "y") {
		t.Fatal("za długi tekst pominięty")
	}
	is.setClipOn(false)
	if len(is.clips) != 0 || is.Cfg.ClipOn {
		t.Fatal("wyłączenie czyści historię")
	}
}

// Strona schowka: kliknięcie wpisu wkłada tekst z powrotem do schowka (bez dopisywania go drugi raz),
// krzyżyk usuwa wpis, „Wyczyść” czyści listę.
func TestClipboardPage(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(pgClip)
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.W.v != clipW {
		t.Fatal("szerokość", is.W.v)
	}
	var on bool
	for _, z := range is.zones {
		on = on || z.id == "clipon"
	}
	if !on {
		t.Fatal("wyłączona historia ma przycisk włączenia")
	}
	at = hit(t, is, at, "clipon", 0)
	if !is.Cfg.ClipOn {
		t.Fatal("przycisk włącza historię")
	}
	is.Mouse(3000, 900)
	at = run(is, at, .5)
	for _, s := range []string{"one", "two", "three"} {
		at = copyText(is, p, at, s)
	}
	is.Mouse(0, 20)
	is.openPage(pgClip)
	at = run(is, at, 1)
	frame(is, 1.5)
	if clipTexts(is) != "three|two|one" {
		t.Fatal("lista", clipTexts(is))
	}
	at = hit(t, is, at, "clipuse", 1)
	if p.clipS != "two" || is.clips[0].Text != "three" {
		t.Fatal("wpis wraca do schowka bez zmiany kolejności", p.clipS, clipTexts(is))
	}
	is.Mouse(3000, 900)
	at = run(is, at, .5)
	if clipTexts(is) != "three|two|one" {
		t.Fatal("własne ustawienie schowka nie trafia drugi raz do historii", clipTexts(is))
	}
	is.Mouse(0, 20)
	at = hit(t, is, at, "clipdel", 0)
	if clipTexts(is) != "two|one" {
		t.Fatal("usuwanie", clipTexts(is))
	}
	hit(t, is, at, "clipclear", 0)
	if len(is.clips) != 0 {
		t.Fatal("czyszczenie")
	}
	frame(is, 1.5)
}

// Historia nie jest zapisywana w ustawieniach: tylko flaga włączenia.
func TestClipboardNotSaved(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.setClipOn(true)
	at = run(is, at, .5)
	copyText(is, p, at, "private text")
	b, err := json.Marshal(is.Cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "private text") || !strings.Contains(string(b), "historia_schowka") {
		t.Fatal("zapis ustawień", string(b))
	}
}
