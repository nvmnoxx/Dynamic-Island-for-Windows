//go:build !windows

package main

import "testing"

func TestCallButtons(t *testing.T) {
	for _, c := range []struct {
		names    []string
		acc, dec int
	}{
		{[]string{"Mute", "Accept with Video", "Accept", "Decline"}, 2, 3},
		{[]string{"Odrzuć", "Odbierz"}, 1, 0},
		{[]string{"Accept with Video", "Decline"}, 0, 1},
		{[]string{"Join Call", "Ignore"}, 0, -1},
		{[]string{"Settings", "Close"}, -1, -1},
		{[]string{"", "Akceptuj", "Rozłącz"}, 1, 2},
	} {
		if a, d := callButtons(c.names); a != c.acc || d != c.dec {
			t.Errorf("%v: %d %d", c.names, a, d)
		}
	}
}

// Połączenie przychodzące: baner z Odbierz / Odrzuć / Ignoruj; po zniknięciu okienka Discorda baner znika.
func TestCallBanner(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.callState(true, "Ola")
	at = run(is, at, .5)
	if b := is.banner; b == nil || b.Kind != "call" || b.Body != "Ola" || !b.Sticky {
		t.Fatal("baner połączenia", is.banner)
	}
	is.mouse(0, 20)
	at = hit(t, is, at, "caccept", 0)
	if p.log[len(p.log)-1] != "call:accept" || is.banner != nil {
		t.Fatal("odebranie", p.log)
	}
	is.callState(true, "Ola") // okienko jeszcze chwilę wisi: baner nie wraca
	at = run(is, at, .5)
	if is.banner != nil {
		t.Fatal("baner po odebraniu")
	}
	is.callState(false, "")
	is.callState(true, "") // następne połączenie
	at = run(is, at, .5)
	if b := is.banner; b == nil || b.Body != "Discord" {
		t.Fatal("drugie połączenie", is.banner)
	}
	at = hit(t, is, at, "cdecline", 0)
	if p.log[len(p.log)-1] != "call:decline" {
		t.Fatal("odrzucenie", p.log)
	}
	is.callState(false, "")
	is.callState(true, "Kuba")
	at = run(is, at, .5)
	at = hit(t, is, at, "cignore", 0)
	if is.banner != nil || p.log[len(p.log)-1] == "call:ignore" {
		t.Fatal("ignorowanie", p.log)
	}
	is.callState(false, "")
	is.callState(true, "Kuba")
	is.callState(false, "") // Discord przestał dzwonić, zanim baner się pokazał
	run(is, at, .5)
	if is.banner != nil || len(is.queue) != 0 {
		t.Fatal("połączenie zniknęło", is.banner, is.queue)
	}
}
