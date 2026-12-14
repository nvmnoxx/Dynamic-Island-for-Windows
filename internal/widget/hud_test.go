//go:build !windows

package widget

import "testing"

// Podłączenie ładowarki do laptopa: krótki komunikat „Ładowanie”. Start programu z podłączoną
// ładowarką i komputer bez baterii niczego nie pokazują.
func TestChargeHud(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true}) // pierwszy odczyt
	at = run(is, at, .5)
	if is.Key.Kind == vHud {
		t.Fatal("start z ładowarką")
	}
	is.SetBattery(Battery{Ok: true, Pct: .7})
	is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true})
	at = run(is, at, 1)
	if is.Key != (ViewKey{vHud, 0}) || is.W.v != hudW {
		t.Fatal("komunikat o ładowaniu", is.Key, is.W.v)
	}
	frame(is, 1.5)
	at = run(is, at, 3.5)
	if is.Key.Kind == vHud {
		t.Fatal("komunikat nie znika")
	}
	is.SetBattery(Battery{Ok: true, Pct: .7})
	is.SetBattery(Battery{Ok: true, Pct: .7, Charging: true})
	at = run(is, at, .5)
	at = hit(t, is, at, "hud", 0) // kliknięcie chowa komunikat
	if is.Key.Kind == vHud {
		t.Fatal("kliknięcie")
	}
	d, _ := mk() // komputer stacjonarny
	d.SetBattery(Battery{})
	d.SetBattery(Battery{})
	run(d, base, 1)
	if d.Key.Kind == vHud {
		t.Fatal("bez baterii")
	}
}
