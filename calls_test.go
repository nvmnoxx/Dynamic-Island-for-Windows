//go:build !windows

package main

import (
	"testing"
	"time"
)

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

// Dymek Discorda o połączeniu: tekst po angielsku i po polsku; zwykła wiadomość ze słowem „dzwoni” to nie połączenie.
func TestCallText(t *testing.T) {
	for _, c := range []struct {
		s    string
		call bool
	}{
		{"Incoming call", true}, {"Incoming Video Call", true}, {"Ola is calling you", true}, {"Kuba started a call.", true},
		{"Ola dzwoni…", true}, {"Dzwoni", true}, {"Połączenie przychodzące", true}, {"Kuba rozpoczął połączenie.", true},
		{"Ola is calling", true}, {"Rozmowa przychodząca", true}, {"Ola dzwoni do Ciebie", true},
		{"mama dzwoni do mnie wieczorem więc odpiszę później", false}, {"hej, oddzwonię za chwilę", false},
		{"I'll call you tomorrow", false}, {"", false}, {"Ola", false},
	} {
		if callText(c.s) != c.call {
			t.Errorf("%q: %v", c.s, !c.call)
		}
	}
	for _, c := range [][3]string{
		{"Ola", "Incoming call", "Ola"},
		{"Incoming call", "Kuba is calling you", "Kuba"},
		{"Połączenie przychodzące", "Ola dzwoni…", "Ola"},
		{"Discord", "Incoming call", ""},
		{"Kuba dzwoni", "", "Kuba"},
	} {
		if w := callWho(c[0], c[1]); w != c[2] {
			t.Errorf("%q / %q: %q", c[0], c[1], w)
		}
	}
	dc := "com.squirrel.Discord.Discord"
	if !isCallNote(&notif{App: dc, Title: "Ola", Body: "Incoming call"}) || isCallNote(&notif{App: "Outlook", Title: "Ola", Body: "Incoming call"}) ||
		!isCallNote(&notif{App: dc, Title: "Ola", Body: "x", Actions: []string{"Decline", "Accept"}}) || isCallNote(&notif{App: dc, Title: "Ola", Body: "hej"}) {
		t.Fatal("isCallNote")
	}
}

// W głównym oknie Discorda: „Accept” przy zaproszeniu do znajomych i „Rozłącz” kanału głosowego się nie liczą.
func TestCallButtonsMain(t *testing.T) {
	for _, c := range []struct {
		names    []string
		acc, dec int
	}{
		{[]string{"Accept", "Ignore", "Decline"}, -1, 2},
		{[]string{"Accept", "Disconnect", "Rozłącz", "Join Call", "Decline"}, 3, 4},
		{[]string{"Odrzuć", "Odbierz"}, 1, 0},
		{[]string{"Accept Call", "Accept Video Call", "Decline Call"}, 0, 2},
		{[]string{"Start Voice Call", "Decline"}, -1, 1},
	} {
		if a, d := callButtonsMain(c.names); a != c.acc || d != c.dec {
			t.Errorf("%v: %d %d", c.names, a, d)
		}
	}
}

// Dymek Discorda o połączeniu od razu daje baner połączenia, nawet gdy wisi inny baner;
// bez przycisków w Discordzie Odbierz otwiera rozmowę (albo klika przycisk z dymka).
func TestCallFromNotif(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.addNotif(&notif{ID: 10, App: "Outlook", AppName: "Outlook", Title: "Mail", Body: "Hi", At: is.now}, true)
	at = run(is, at, .3)
	if b := is.banner; b == nil || b.ID != 10 {
		t.Fatal("zwykły baner", is.banner)
	}
	is.addNotif(&notif{ID: 11, App: "com.squirrel.Discord.Discord", AppName: "Discord", Title: "Ola", Body: "Incoming call", At: is.now, Chat: true}, true)
	if b := is.banner; b != nil {
		t.Fatal("stary baner nie ustąpił", b.Title)
	}
	at = run(is, at, .3)
	if b := is.banner; b == nil || b.Kind != "call" || b.Body != "Ola" || logCount(p, "call:watch") != 1 {
		t.Fatal("baner połączenia", is.banner, p.log)
	}
	if len(is.queue) != 1 || is.queue[0].ID != 10 || is.notifs[0].ID != 11 {
		t.Fatal("kolejka", is.queue, is.notifs[0].ID)
	}
	is.mouse(0, 20)
	at = hit(t, is, at, "caccept", 0)
	if logCount(p, "call:accept") != 1 || is.banner != nil && is.banner.Kind == "call" {
		t.Fatal("odebranie", p.log)
	}
	is.callFallback("accept") // Windows nie znalazł przycisku w Discordzie
	if logCount(p, "open:Ola") != 1 {
		t.Fatal("otwarcie rozmowy", p.log)
	}
	// po czasie dzwonienia baner z samego dymka znika
	at = run(is, at.Add(callRingMS*time.Millisecond), .3)
	if is.callSrc != nil {
		t.Fatal("koniec połączenia")
	}
	// następne połączenie z przyciskami w dymku: Odrzuć klika przycisk dymka
	is.addNotif(&notif{ID: 12, App: "com.squirrel.Discord.Discord", AppName: "Discord", Title: "Kuba", Body: "x", At: is.now, Actions: []string{"Accept", "Decline"}}, true)
	at = run(is, at, .3)
	if b := is.banner; b == nil || b.Kind != "call" || b.Body != "Kuba" {
		t.Fatal("drugie połączenie", is.banner)
	}
	is.callFallback("decline")
	if logCount(p, "action") != 1 {
		t.Fatal("przycisk dymka", p.log)
	}
	// okno Discorda potwierdza połączenie: baner nie znika po czasie, dopiero gdy przyciski znikną
	is.callState(true, "")
	at = run(is, at.Add(callRingMS*time.Millisecond), .3)
	if b := is.banner; b == nil || b.Kind != "call" || b.Body != "Kuba" {
		t.Fatal("potwierdzone połączenie", is.banner)
	}
	is.callState(false, "")
	run(is, at, .3)
	if b := is.banner; b != nil && b.Kind == "call" {
		t.Fatal("po połączeniu")
	}
	// wyciszone powiadomienia: bez banera połączenia
	is.cfg.MuteUntil = -1
	is.addNotif(&notif{ID: 13, App: "com.squirrel.Discord.Discord", AppName: "Discord", Title: "Ola", Body: "Incoming call", At: is.now}, true)
	if is.callSrc != nil {
		t.Fatal("wyciszone")
	}
}
