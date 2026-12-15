//go:build !windows

package widget

import (
	"testing"
	"time"
)

// Przypomnienie o wodzie: baner co ustawiony czas (tylko 8–22, tylko włączone), „Wypij” i „Za 15 min”.
func TestWater(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5) // 14:05
	w := &is.Cfg.Water
	if w.On || w.Goal != 1500 || w.Glass != 250 || w.Every != 60 {
		t.Fatal("domyślnie", *w)
	}
	at = run(is, at.Add(3*time.Hour), .2)
	if len(is.queue) != 0 || is.banner != nil {
		t.Fatal("wyłączone przypomnienia")
	}
	is.Mouse(0, 20)
	is.openPage(pgWater)
	at = run(is, at, 1)
	if is.W.v != waterW {
		t.Fatal("szerokość", is.W.v)
	}
	frame(is, 1.5)
	for _, z := range is.zones { // przełącznik przypomnień jest tylko w ustawieniach strony
		if z.id == "won" {
			t.Fatal("przełącznik na stronie")
		}
	}
	at = hit(t, is, at, "wset", 0)
	at = hit(t, is, at, "won", 0) // włączenie: pierwsze przypomnienie za godzinę
	if d := is.waterNext() - is.Now; !w.On || d < 3599000 || d > 3600000 {
		t.Fatal("włączenie", w.On, is.waterNext()-is.Now)
	}
	at = hit(t, is, at, "wset", 0)
	at = hit(t, is, at, "wdrink", 0)
	at = hit(t, is, at, "wdrink", 0)
	if w.total() != 500 || len(is.Cfg.Water.Drinks) != 2 {
		t.Fatal("wypite", w.total())
	}
	is.Mouse(3000, 900)
	at = run(is, at.Add(61*time.Minute), .5)
	if b := is.banner; b == nil || b.Kind != "water" {
		t.Fatal("przypomnienie", is.banner, is.queue)
	}
	is.Mouse(0, 20)
	at = hit(t, is, at, "wsnooze", 0) // „Za 15 min”
	if d := is.waterNext() - is.Now; is.banner != nil || d < waterSnz*60000-1000 || d > waterSnz*60000 {
		t.Fatal("odłożenie", is.waterNext()-is.Now)
	}
	is.Mouse(3000, 900)
	at = run(is, at.Add(16*time.Minute), .5)
	if b := is.banner; b == nil || b.Kind != "water" {
		t.Fatal("drugie przypomnienie")
	}
	is.Mouse(0, 20)
	at = hit(t, is, at, "wdrink", 1) // „Wypij” z banera
	if w.total() != 750 || is.banner != nil {
		t.Fatal("wypite z banera", w.total())
	}
	// ustawienia na stronie
	is.openPage(pgWater)
	at = run(is, at, .8)
	at = hit(t, is, at, "wset", 0)
	at = hit(t, is, at, "wgoal", 1)
	at = hit(t, is, at, "wglass", -1)
	at = hit(t, is, at, "wevery", 1)
	at = hit(t, is, at, "wundo", 0)
	if w.Goal != 1750 || w.Glass != 200 || w.Every != 75 || w.total() != 500 {
		t.Fatal("ustawienia", *w)
	}
	// późnym wieczorem cisza, a następnego dnia szklanki od zera
	late := time.Date(2026, 12, 8, 22, 30, 0, 0, time.Local)
	is.queue, is.banner = nil, nil
	run(is, late, .2)
	if is.waterNext() != 0 || len(is.queue) != 0 {
		t.Fatal("po 22:00 bez przypomnień")
	}
	run(is, late.Add(12*time.Hour), .2)
	if w.total() != 0 || w.Day != "2026-12-09" {
		t.Fatal("nowy dzień", w.total(), w.Day)
	}
	if fmtLiters(1100) != "1.1" || logCount(p, "save") != 0 {
		t.Fatal(fmtLiters(1100))
	}
}
