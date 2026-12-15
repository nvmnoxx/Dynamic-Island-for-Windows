//go:build !windows

package widget

import (
	"strings"
	"testing"
)

// Tryb Aktywny otwiera najpierw to, co się dzieje (muzyka), a Statyczny zawsze ostatnio otwartą stronę.
func TestPageMode(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(PgStop)
	at = run(is, at, .5)
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	m := sampleMedia()
	m.PosAt = is.Now
	is.SetMedia(m)
	at = run(is, at, 1)
	at = hit(t, is, at, "expand", 0)
	if is.Key != (ViewKey{VPage, PgMedia}) {
		t.Fatal("aktywny: najpierw muzyka", is.Key)
	}
	at = hit(t, is, at, "nav", PgStop)
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	is.Cfg.PageMode = pageStatic
	at = hit(t, is, at, "expand", 0)
	if is.Key != (ViewKey{VPage, PgStop}) {
		t.Fatal("statyczny: ostatnia strona", is.Key)
	}
	// ukryta strona: statyczny wraca do pierwszej widocznej
	is.setTabOn(PgStop, false)
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	hit(t, is, at, "expand", 0)
	if is.Key.Kind != VPage || is.Cfg.Page == PgStop {
		t.Fatal("ukryta strona", is.Key)
	}
}

// Mini wyspa jest malutka, nie rozwija się po najechaniu, a kliknięta bez skrótu tylko się trzęsie.
func TestMini(t *testing.T) {
	is, _ := mk()
	is.Cfg.Mini, is.Cfg.HoverOpen = true, true
	at := run(is, base, 1)
	if is.Key != (ViewKey{vMini, 0}) || is.W.v > miniW+.5 || is.H.v > miniH+.5 {
		t.Fatal("mini", is.Key, is.W.v, is.H.v)
	}
	at = hit(t, is, at, "mini", 0)
	at = run(is, at, 1.5)
	if is.open || is.Key.Kind != vMini || is.miniNudge == 0 {
		t.Fatal("samo kliknięcie i najechanie nie rozwijają", is.Key)
	}
	is.Mods = ModCtrl | ModShift
	at = hit(t, is, at, "mini", 0)
	if is.open {
		t.Fatal("Ctrl + Shift to nie ten skrót")
	}
	is.Mods = ModCtrl
	at = hit(t, is, at, "mini", 0)
	if !is.open || is.Key.Kind != VPage {
		t.Fatal("Ctrl + kliknięcie rozwija", is.Key)
	}
	is.Mods = 0
	is.Mouse(3000, 900)
	at = run(is, at, 3)
	if is.Key.Kind != vMini {
		t.Fatal("po odjechaniu znów mini", is.Key)
	}
	// muzyka: dalej mini, z słupkami
	m := sampleMedia()
	m.PosAt = is.Now
	is.SetMedia(m)
	at = run(is, at, 1)
	if is.Key != (ViewKey{vMini, actMedia}) || is.W.v > miniActW+.5 {
		t.Fatal("mini z muzyką", is.Key, is.W.v)
	}
	// inny klawisz w ustawieniach
	is.Cfg.Keys.MiniMod = ModAlt
	is.Mods = ModCtrl
	at = hit(t, is, at, "mini", 0)
	if is.open {
		t.Fatal("Ctrl już nie działa")
	}
	is.Mods = ModAlt
	hit(t, is, at, "mini", 0)
	if !is.open {
		t.Fatal("Alt + kliknięcie")
	}
}

func TestHotkeys(t *testing.T) {
	for _, c := range []struct {
		h  Hotkey
		ok bool
	}{
		{Hotkey{ModCtrl | ModAlt, 'I'}, true},
		{Hotkey{0, 'I'}, false},        // sama litera zabrałaby pisanie
		{Hotkey{ModShift, 'I'}, false}, // Shift + litera to wielka litera
		{Hotkey{0, 0x71}, true},        // F2
		{Hotkey{ModCtrl, 0x11}, false}, // sam Ctrl
		{Hotkey{ModWin, 'K'}, true},
		{Hotkey{64, 'K'}, false},
	} {
		if ValidHotkey(c.h) != c.ok {
			t.Fatal(c.h, c.ok)
		}
	}
	if s := HotkeyName(Hotkey{ModCtrl | ModAlt, 'I'}); s != "Ctrl + Alt + I" {
		t.Fatal(s)
	}
	if s := HotkeyName(Hotkey{ModShift, 0x75}); s != "Shift + F6" {
		t.Fatal(s)
	}
	k := keys{PageMod: 99, Hot: [HkN]Hotkey{{0, 'A'}, {ModCtrl, 'P'}}}
	k.fix()
	if k.PageMod != ModCtrl || k.MiniMod != ModCtrl || k.Hot[0].VK != 0 || k.Hot[1].VK != 'P' {
		t.Fatal(k)
	}

	is, p := mk()
	at := run(is, base, .5)
	is.Hotkey(HkToggle)
	at = run(is, at, 1)
	if !is.open || is.Key.Kind != VPage {
		t.Fatal("skrót rozwija wyspę", is.Key)
	}
	is.Hotkey(HkToggle)
	at = run(is, at, 1)
	if is.open {
		t.Fatal("drugi raz zwija")
	}
	is.Hotkey(HkMute)
	at = run(is, at, .3)
	if !is.Quiet() || is.Key.Kind != vHud {
		t.Fatal("nie przeszkadzać", is.Key)
	}
	frame(is, 1.5)
	is.Hotkey(HkMute)
	run(is, at, .3)
	if is.Quiet() {
		t.Fatal("drugi raz wyłącza")
	}
	is.Hotkey(HkSettings)
	if !strings.Contains(strings.Join(p.log, " "), "win:settings") {
		t.Fatal(p.log)
	}
	// strony zmienia kółko z ustawionym klawiszem
	is.Cfg.Keys.PageMod = ModAlt
	is.Mouse(0, 20)
	is.openPage(PgTimer)
	at = run(is, at, 1)
	is.Mods = ModCtrl
	is.WheelMod(-1)
	if is.Cfg.Page != PgTimer {
		t.Fatal("Ctrl już nie zmienia stron")
	}
	is.Mods = ModAlt
	is.WheelMod(-1)
	if is.Cfg.Page == PgTimer {
		t.Fatal("Alt + kółko zmienia stronę")
	}
}
