package main

// Połączenia na Discordzie. Discord nie mówi innym programom o przychodzących połączeniach, ale pokazuje
// małe okienko połączenia z przyciskami odebrania i odrzucenia. Windows (callWorker) wykrywa to okienko
// przez UI Automation, a wyspa pokazuje baner z przyciskami Odbierz, Odrzuć i Ignoruj; dwa pierwsze
// klikają przyciski w okienku Discorda.

import "strings"

const callNotif = -8 // numer banera połączenia

var (
	callAccept  = []string{"accept", "answer", "join call", "pick up", "odbierz", "akceptuj", "przyjmij", "dołącz"}
	callDecline = []string{"decline", "reject", "deny", "hang up", "odrzuć", "odrzuc", "rozłącz"}
	callVideo   = []string{"video", "wideo", "camera", "kamer"}
)

func hasAny(s string, ws []string) bool {
	for _, w := range ws {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// callButtons wybiera z nazw przycisków okienka połączenia przycisk odebrania (bez kamery, jeśli są oba)
// i odrzucenia; -1, gdy go nie ma.
func callButtons(names []string) (acc, dec int) {
	acc, dec = -1, -1
	for i, n := range names {
		l := strings.ToLower(strings.TrimSpace(n))
		switch {
		case l == "":
		case hasAny(l, callDecline):
			if dec < 0 {
				dec = i
			}
		case hasAny(l, callAccept):
			if acc < 0 || hasAny(strings.ToLower(names[acc]), callVideo) && !hasAny(l, callVideo) {
				acc = i
			}
		}
	}
	return
}

// callState: okienko połączenia Discorda pojawiło się (on) albo zniknęło; who to nazwa rozmówcy, jeśli znana.
func (is *island) callState(on bool, who string) {
	if !on {
		is.callIgnored = false
		is.removeNotif(callNotif)
		return
	}
	if is.callIgnored {
		return
	}
	if who == "" {
		who = "Discord"
	}
	if b := is.banner; b != nil && b.ID == callNotif {
		b.Body = who
		return
	}
	for _, n := range is.queue {
		if n.ID == callNotif {
			n.Body = who
			return
		}
	}
	is.addNotif(&notif{ID: callNotif, Own: true, Sticky: true, Kind: "call", App: is.dcApp, AppName: "Discord", Icon: is.dcIcon,
		Glyph: "phone", Title: tr("Incoming call"), Body: who, At: is.now}, true)
}

func (is *island) clickCall(id string) {
	switch id {
	case "caccept":
		is.p.Call("accept")
	case "cdecline":
		is.p.Call("decline")
	}
	// Ignoruj: Discord dzwoni dalej, ale baner nie wraca, dopóki to połączenie nie zniknie
	is.callIgnored = true
	if b := is.banner; b != nil && b.ID == callNotif {
		is.closeBanner()
	}
}

// drawCallButtons: Odbierz (zielony), Odrzuć (czerwony), Ignoruj.
func (is *island) drawCallButtons(c *canvas, y float32) {
	w := (pageW - 36 - 16) / float32(3)
	is.pill(c, 18, y, w, 34, tr("Accept"), green, onGreen, .9, "caccept", 0)
	is.pill(c, 18+w+8, y, w, 34, tr("Decline"), red, white, .85, "cdecline", 0)
	is.pill(c, 18+2*(w+8), y, w, 34, tr("Ignore"), white, white, .14, "cignore", 0)
}
