package main

// Połączenia na Discordzie. Discord nie mówi innym programom o przychodzących połączeniach i na Windows
// nie otwiera osobnego okienka: dzwonienie widać w głównym oknie Discorda i w jego dymku powiadomienia
// („Ola dzwoni”, „Incoming call”). Taki dymek wyspa zamienia w baner z przyciskami Odbierz, Odrzuć
// i Ignoruj (callRing) i od razu pokazuje go zamiast zwykłego powiadomienia. Windows (callWorker) szuka
// wtedy przez UI Automation przycisków połączenia w oknie Discorda i klika je; gdy ich nie znajdzie,
// Odbierz i Odrzuć otwierają tę rozmowę w Discordzie. Małe okienko połączenia (jeśli jakaś wersja Discorda
// je pokaże) też wywołuje baner (callState).

import (
	"regexp"
	"strings"
)

const (
	callNotif  = -8    // numer banera połączenia
	callRingMS = 40000 // tak długo baner z dymka czeka, gdy nie widać przycisków w Discordzie
)

var (
	callAccept  = []string{"accept", "answer", "join call", "pick up", "odbierz", "akceptuj", "przyjmij", "dołącz"}
	callDecline = []string{"decline", "reject", "deny", "hang up", "odrzuć", "odrzuc", "rozłącz"}
	callVideo   = []string{"video", "wideo", "camera", "kamer"}
	// w głównym oknie Discorda ostrożniej: „Accept” bywa też przy zaproszeniach do znajomych,
	// a „Rozłącz” rozłącza bieżący kanał głosowy
	mainAccept  = []string{"join call", "accept call", "answer", "pick up", "odbierz", "dołącz do połączenia", "dołącz do rozmowy"}
	mainDecline = []string{"decline", "reject", "odrzuć", "odrzuc"}
	callWords   = []string{"call", "połącz", "rozmow"}
)

// callPhrases: dymek Discorda o połączeniu, po angielsku i po polsku.
const callPhrases = `incoming (video |voice )?call|is calling you|started a call|` +
	`połączenie (przychodzące|głosowe|wideo)|przychodzące połączenie|(przychodząca )?rozmowa (przychodząca|głosowa|wideo)|` +
	`dzwoni do ciebie|rozpoczął(\(a\)|a)? połączenie|rozpoczyna połączenie`

var callRe = regexp.MustCompile(`(?i)(` + callPhrases + `)`)

// callTail: krótki tekst kończący się słowem „dzwoni” („Ola dzwoni…”); dłuższa wiadomość z tym słowem to nie połączenie.
var callTail = regexp.MustCompile(`(?i)^(\S+(\s+\S+){0,3}\s+)?(dzwoni|is calling|calling)[\s.!…]*$`)

// callText: czy tytuł albo treść dymka mówi o połączeniu.
func callText(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && (callRe.MatchString(s) || callTail.MatchString(s))
}

// isCallNote: dymek Discorda o przychodzącym połączeniu (tekst albo przyciski odebrania i odrzucenia).
func isCallNote(n *notif) bool {
	if n.Own || !isDiscordApp(n.App) {
		return false
	}
	a, d := callButtons(n.Actions)
	return callText(n.Title) || callText(n.Body) || a >= 0 && d >= 0
}

// callStrip usuwa z tekstu słowa o połączeniu; zostaje imię dzwoniącego.
var callStrip = regexp.MustCompile(`(?i)\s*(` + callPhrases + `|dzwoni)[\s.!…:]*`)

// callWho: kto dzwoni. Zwykle to tytuł dymka; gdy tytuł sam mówi o połączeniu, imię jest w treści
// („Połączenie przychodzące” / „Ola dzwoni”).
func callWho(title, body string) string {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if title != "" && !callText(title) && !strings.EqualFold(title, "discord") {
		return title
	}
	for _, s := range []string{body, title} {
		if w := strings.Trim(callStrip.ReplaceAllString(s, " "), " .!…:-–"); w != "" && !strings.EqualFold(w, "discord") && len([]rune(w)) <= 40 {
			return w
		}
	}
	return ""
}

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
	return pickCall(names, callAccept, callDecline, false)
}

// callButtonsMain: to samo w głównym oknie Discorda, ostrożniej: „Accept” liczy się tylko ze słowem
// o połączeniu, a „Rozłącz” wcale.
func callButtonsMain(names []string) (acc, dec int) {
	return pickCall(names, mainAccept, mainDecline, true)
}

func pickCall(names, accW, decW []string, strict bool) (acc, dec int) {
	acc, dec = -1, -1
	for i, n := range names {
		l := strings.ToLower(strings.TrimSpace(n))
		ok := hasAny(l, accW) || strict && hasAny(l, []string{"accept", "akceptuj", "przyjmij"}) && hasAny(l, callWords)
		switch {
		case l == "":
		case hasAny(l, decW):
			if dec < 0 {
				dec = i
			}
		case ok:
			if acc < 0 || hasAny(strings.ToLower(names[acc]), callVideo) && !hasAny(l, callVideo) {
				acc = i
			}
		}
	}
	return
}

// callState: Windows widzi przyciski połączenia w Discordzie (on) albo już ich nie ma; who to nazwa rozmówcy, jeśli znana.
func (is *island) callState(on bool, who string) {
	is.callUI = on
	if !on {
		is.endCall()
		return
	}
	is.showCall(who)
}

// callRing: dymek Discorda o połączeniu. Baner połączenia pokazuje się od razu zamiast tego dymka,
// a Windows zaczyna szukać przycisków połączenia w oknie Discorda.
func (is *island) callRing(n *notif) {
	if is.callSrc == nil || is.now > is.callEnd {
		is.callIgnored = false
	}
	is.callSrc, is.callEnd = n, is.now+callRingMS
	is.p.Call("watch")
	is.showCall(callWho(n.Title, n.Body))
}

func (is *island) endCall() {
	is.callIgnored, is.callSrc, is.callUI = false, nil, false
	is.removeNotif(callNotif)
}

// tickCall: baner z samego dymka znika po callRingMS, jeśli Windows nie widzi połączenia w Discordzie.
func (is *island) tickCall() {
	if is.callSrc != nil && !is.callUI && is.now > is.callEnd {
		is.endCall()
	}
}

// showCall pokazuje baner połączenia od razu: zwykły baner, który właśnie wisi, wraca po nim.
func (is *island) showCall(who string) {
	if is.callIgnored {
		return
	}
	if b := is.banner; b != nil && b.ID == callNotif {
		if who != "" {
			b.Body = who
		}
		return
	}
	for _, n := range is.queue {
		if n.ID == callNotif {
			if who != "" {
				n.Body = who
			}
			return
		}
	}
	if who == "" {
		who = "Discord"
	}
	c := &notif{ID: callNotif, Own: true, Sticky: true, Kind: "call", App: is.dcApp, AppName: "Discord", Icon: is.dcIcon,
		Glyph: "phone", Title: tr("Incoming call"), Body: who, At: is.now}
	q := []*notif{c}
	if b := is.banner; b != nil && is.rep == nil && !b.Sticky {
		if b != is.callSrc {
			q = append(q, b)
		}
		is.closeBanner()
	}
	is.queue = append(q, is.queue...)
}

// callFallback: Windows nie znalazł przycisku w Discordzie. Przycisk z dymka, a bez niego
// otwarcie tej rozmowy w Discordzie, gdzie można odebrać albo odrzucić.
func (is *island) callFallback(act string) {
	n := is.callSrc
	if n == nil {
		return
	}
	if a, d := callButtons(n.Actions); act == "accept" && a >= 0 || act == "decline" && d >= 0 {
		i := map[bool]int{true: a, false: d}[act == "accept"]
		id := n.ID
		if n.WinID != 0 {
			id = n.WinID
		}
		is.p.ToastAction(id, i)
		return
	}
	is.p.OpenNotif(n)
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
