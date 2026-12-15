//go:build !windows

package widget

import "testing"

// TestNavFollowsSlide: tło bieżącej ikony i długa kropka jadą razem z treścią, nie przeskakują od razu.
func TestNavFollowsSlide(t *testing.T) {
	for _, style := range []int{navIconsStyle, navDotsStyle} {
		is, _ := mk()
		is.Cfg.Look.Nav = style
		at := run(is, base, .5)
		is.Mouse(0, 20)
		is.openPage(PgMedia)
		at = run(is, at, 1)
		nav := is.navPages()
		if is.navPos(nav) != 0 {
			t.Fatal("na pierwszej stronie", is.navPos(nav))
		}
		is.Click("nav", pgNotif)
		at = run(is, at, .05)
		to, _ := is.navAt()
		if p := is.navPos(nav); p <= 0 || p >= float32(to) {
			t.Fatal("w trakcie przesuwania podświetlenie jest między stronami", p, to)
		}
		frame(is, 1.5)
		at = run(is, at, 1)
		if p := is.navPos(nav); p != float32(to) {
			t.Fatal("na końcu na miejscu", p)
		}
	}
}

// TestHabitCards: karty nawyków, kilka odhaczeń dziennie, cofnięcie, przewijanie strzałkami.
func TestHabitCards(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	for _, n := range []string{"Woda", "Czytanie", "Bieg", "Spacer"} {
		is.addHabit(n)
	}
	is.Cfg.Habits[0].Goal = 3
	is.Mouse(0, 20)
	is.openPage(pgHabit)
	at = run(is, at, 1)
	today := dayKey(is.t)
	for i := 1; i <= 3; i++ {
		at = hit(t, is, at, "habitdo", 0)
		if got := is.Cfg.Habits[0].countToday(today); got != i {
			t.Fatal("odhaczenie", i, got)
		}
	}
	if !is.Cfg.Habits[0].doneOn(today) {
		t.Fatal("trzy razy zalicza dzień")
	}
	at = hit(t, is, at, "habitdo", 0)
	if is.Cfg.Habits[0].doneOn(today) || is.Cfg.Habits[0].countToday(today) != 0 {
		t.Fatal("kliknięcie zaliczonego cofa")
	}
	if h := is.Cfg.Habits; h[0].color(0) == h[1].color(1) {
		t.Fatal("kolejne nawyki w różnych kolorach")
	}
	at = hit(t, is, at, "habitnext", 0)
	if is.hscroll != 1 {
		t.Fatal("strzałka w prawo", is.hscroll)
	}
	at = run(is, at, 1)
	at = hit(t, is, at, "habitdo", 3) // czwarta karta jest już widoczna
	if !is.Cfg.Habits[3].doneOn(today) {
		t.Fatal("czwarty nawyk")
	}
	is.Cfg.Look.Accent = "BF5AF2"
	is.Cfg.Look.Apply()
	if is.Cfg.Habits[0].color(0) != orange || is.Cfg.Habits[1].color(1) != orange {
		t.Fatal("inny akcent barwi wszystkie nawyki")
	}
	_ = at
}

// TestKeyOnly: przycisk myszy jako skrót i tryb „tylko skrót”: zwinięta wyspa nie reaguje na mysz,
// skrót ją rozwija, a rozwinięta działa jak zwykle.
func TestKeyOnly(t *testing.T) {
	for _, c := range []struct {
		h  Hotkey
		ok bool
	}{{Hotkey{0, VkX1}, true}, {Hotkey{0, VkX2}, true}, {Hotkey{0, VkMiddle}, false}, {Hotkey{ModCtrl, VkMiddle}, true},
		{Hotkey{ModShift, VkMiddle}, false}, {Hotkey{ModCtrl, 0x01}, false}, {Hotkey{ModCtrl, 0x02}, false}} {
		if ValidHotkey(c.h) != c.ok {
			t.Fatal("skrót", c.h, c.ok)
		}
	}
	is, _ := mk()
	sw := NewSetWin(is)
	sw.sec = secKeys
	panelImage(sw, 1)
	has := func() bool {
		for _, r := range sw.sections()[secKeys].groups[1].rows {
			if r.kind == rToggle {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("bez skrótu rozwijania nie ma trybu „tylko skrót”")
	}
	sw.keyAct(HkToggle, 0)
	sw.RecordKey(VkX2, 0)
	if is.Cfg.Keys.Hot[HkToggle] != (Hotkey{0, VkX2}) || sw.Recording() || HotkeyName(is.Cfg.Keys.Hot[HkToggle]) != Tr("Mouse button 5") {
		t.Fatal("nagranie przycisku myszy", is.Cfg.Keys.Hot[HkToggle])
	}
	if !has() {
		t.Fatal("ze skrótem jest przełącznik")
	}
	is.Cfg.Keys.OnlyKey = true
	at := run(is, base, .5)
	if !is.MouseOff() {
		t.Fatal("zwinięta wyspa przepuszcza mysz")
	}
	is.Cfg.HoverOpen = true
	is.Mouse(0, 10)
	at = run(is, at, 1)
	if is.Hover || is.open {
		t.Fatal("najechanie nic nie robi")
	}
	is.Hotkey(HkToggle)
	at = run(is, at, .3)
	if !is.open || is.MouseOff() {
		t.Fatal("skrót rozwija wyspę, a rozwinięta reaguje na mysz")
	}
	is.Mouse(0, 20)
	at = run(is, at, .5)
	if !is.Hover {
		t.Fatal("rozwinięta wyspa pod kursorem")
	}
	is.Mouse(0, 900)
	at = run(is, at, 6)
	if is.open || !is.MouseOff() {
		t.Fatal("po wyjechaniu kursora wyspa się zwija i znów przepuszcza mysz")
	}
	is.Cfg.Keys.Hot[HkToggle] = Hotkey{}
	if is.MouseOff() {
		t.Fatal("bez skrótu tryb nie działa, żeby wyspy dało się użyć")
	}
	_ = at
}

// TestHotkeyNamesTranslated: nazwy skrótów idą przez Tr ze zmiennej, więc TestTranslations ich nie widzi.
func TestHotkeyNamesTranslated(t *testing.T) {
	for _, n := range hkNames {
		if _, ok := pl[n]; !ok {
			t.Error("brak tłumaczenia", n)
		}
	}
}
