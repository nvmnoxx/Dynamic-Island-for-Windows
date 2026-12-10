//go:build !windows

package main

import "testing"

// Podłączenie ładowarki do laptopa: krótki komunikat „Ładowanie”. Start programu z podłączoną
// ładowarką i komputer bez baterii niczego nie pokazują.
func TestChargeHud(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.setBattery(battery{ok: true, pct: .7, charging: true}) // pierwszy odczyt
	at = run(is, at, .5)
	if is.key.kind == vHud {
		t.Fatal("start z ładowarką")
	}
	is.setBattery(battery{ok: true, pct: .7})
	is.setBattery(battery{ok: true, pct: .7, charging: true})
	at = run(is, at, 1)
	if is.key != (viewKey{vHud, 0}) || is.w.v != hudW {
		t.Fatal("komunikat o ładowaniu", is.key, is.w.v)
	}
	frame(is, 1.5)
	at = run(is, at, 3.5)
	if is.key.kind == vHud {
		t.Fatal("komunikat nie znika")
	}
	is.setBattery(battery{ok: true, pct: .7})
	is.setBattery(battery{ok: true, pct: .7, charging: true})
	at = run(is, at, .5)
	at = hit(t, is, at, "hud", 0) // kliknięcie chowa komunikat
	if is.key.kind == vHud {
		t.Fatal("kliknięcie")
	}
	d, _ := mk() // komputer stacjonarny
	d.setBattery(battery{})
	d.setBattery(battery{})
	run(d, base, 1)
	if d.key.kind == vHud {
		t.Fatal("bez baterii")
	}
}
