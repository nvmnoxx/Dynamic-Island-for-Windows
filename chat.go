package main

// Rozpoznawanie komunikatorów i sprawdzanie, czy otwarta jest właściwa rozmowa.

import (
	"strings"
	"unicode"
)

var chatApps = []string{"discord", "discordptb", "discordcanary", "whatsapp", "whatsappdesktop", "telegram", "telegramdesktop", "unigram",
	"signal", "slack", "msteams", "teams", "messenger", "viber", "skype", "skypeapp", "element", "instagram", "yourphone", "line", "wechat", "zoom", "guilded"}

var chatSites = []string{"messenger.com", "facebook.com", "instagram.com", "web.whatsapp.com", "web.telegram.org", "discord.com", "slack.com", "teams.microsoft.com", "chat.google.com", "mail.google.com/chat"}

var browsers = map[string]bool{"chrome": true, "msedge": true, "firefox": true, "brave": true, "opera": true, "vivaldi": true, "arc": true}

func isChat(token, body string) bool {
	for _, c := range chatApps {
		if token == c || strings.HasPrefix(token, c) && len(c) > 5 {
			return true
		}
	}
	if browsers[token] {
		b := strings.ToLower(body)
		for _, s := range chatSites {
			if strings.Contains(b, s) {
				return true
			}
		}
	}
	return false
}

// splitNote rozkłada tytuł powiadomienia: „Kuba”, „Kuba (#kanał, Kategoria)”, „Kuba (Grupa)”.
func splitNote(note string) (name, inner string) {
	note = strings.TrimSpace(note)
	if i := strings.LastIndex(note, " ("); i > 0 && strings.HasSuffix(note, ")") {
		return strings.TrimSpace(note[:i]), strings.TrimSpace(note[i+2 : len(note)-1])
	}
	return note, ""
}

func channelOf(inner string) string {
	if !strings.HasPrefix(inner, "#") {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(inner, ",", 2)[0])
}

// titleParts dzieli tytuł okna, np. „(2) Discord | @Kuba” albo „#ogólny | Serwer - Discord”.
func titleParts(w string) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(w, " - ", " | "), " | ") {
		p = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p), "•● "))
		if strings.HasPrefix(p, "(") { // licznik nieprzeczytanych
			if i := strings.IndexByte(p, ')'); i > 0 && i < 6 {
				p = strings.TrimSpace(p[i+1:])
			}
		}
		if l := strings.ToLower(p); p != "" && l != "discord" && l != "discord ptb" && l != "discord canary" {
			out = append(out, p)
		}
	}
	return out
}

// fold zostawia same litery i cyfry, żeby ozdobniki i emoji w nicku nie przeszkadzały.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func sameName(a, b string) bool {
	if fa := fold(a); fa != "" {
		return fa == fold(b)
	}
	return strings.TrimSpace(a) != "" && strings.TrimSpace(a) == strings.TrimSpace(b)
}

// sameTalk sprawdza, czy tytuł okna komunikatora wskazuje rozmowę z powiadomienia.
// Bez tej pewności wiadomość nigdy nie jest wysyłana automatycznie.
// exact = rozmowę otworzył sam dymek, więc kanał serwera też można uznać.
func sameTalk(note, window string, exact bool) bool {
	note = strings.TrimSpace(note)
	low := strings.ToLower(window)
	name, inner := splitNote(note)
	if name == "" {
		return false
	}
	parts := titleParts(window)
	if ch := channelOf(inner); ch != "" {
		return exact && len([]rune(ch)) > 1 && hasWord(low, strings.ToLower(ch))
	}
	if hasWord(low, "@"+strings.ToLower(note)) {
		return true
	}
	channel := false
	for _, p := range parts {
		if strings.HasPrefix(p, "#") {
			channel = true
		}
		if strings.HasPrefix(p, "@") && sameName(p[1:], note) {
			return true
		}
	}
	if channel {
		return false
	}
	if inner != "" { // rozmowa grupowa: w tytule jest sama jej nazwa
		for _, p := range parts {
			if sameName(p, inner) {
				return true
			}
		}
		return false
	}
	if exact && len([]rune(name)) > 2 {
		for _, p := range parts {
			if sameName(p, name) {
				return true
			}
		}
	}
	return false
}

// talkQueries podaje, co wpisać w szybki przełącznik Discorda (Ctrl+K).
func talkQueries(note string) []string {
	name, inner := splitNote(note)
	switch {
	case name == "":
		return nil
	case channelOf(inner) != "":
		return []string{channelOf(inner)}
	case inner != "":
		return []string{inner, "@" + strings.TrimSpace(note)}
	}
	return []string{"@" + name}
}

// shape ukrywa nazwy w tytule okna, zostawiając jego budowę (do dziennika).
func shape(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return 'x'
		}
		return r
	}, strings.ReplaceAll(strings.ReplaceAll(s, "Discord", "§"), "discord", "§"))
}

// hasWord szuka całego wyrażenia, nie fragmentu słowa („ola” nie pasuje do „olaf”).
func hasWord(s, w string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return false
		}
		i += from
		a, b := []rune(s[:i]), []rune(s[i+len(w):])
		okA := len(a) == 0 || !wordRune(a[len(a)-1])
		okB := len(b) == 0 || !wordRune(b[0])
		if okA && okB {
			return true
		}
		from = i + len(w)
	}
}

func wordRune(r rune) bool {
	return r == '_' || r == '-' || r == '.' || r == '#' || r == '@' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || r >= 0xC0
}

// sameText porównuje wpisaną odpowiedź z zawartością pola (emoji mogą wrócić jako :nazwa:).
func sameText(want, got string) bool {
	return plain(want) == plain(got) && plain(want) != "" || strings.TrimSpace(want) == strings.TrimSpace(got)
}

func plain(s string) string {
	rs := []rune(s)
	var out []rune
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == ':' { // :nazwa_emoji:
			j := i + 1
			for j < len(rs) && (rs[j] == '_' || rs[j] >= '0' && rs[j] <= '9' || rs[j] >= 'a' && rs[j] <= 'z') {
				j++
			}
			if j < len(rs) && rs[j] == ':' && j > i+2 {
				i = j
				continue
			}
		}
		if r >= 0x1F000 || invisible(r) && r >= 32 || r >= 0x2600 && r < 0x27C0 || r == ' ' || r == 0xA0 || r == '\n' || r == '\r' {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// toastKnown: czy dymek widoczny na ekranie jest już na liście powiadomień z Windows.
func toastKnown(text string, titles []string) bool {
	for _, t := range titles {
		if t != "" && strings.Contains(text, t) {
			return true
		}
	}
	return false
}

// sliderScore ocenia, czy suwak w oknie odtwarzacza to oś czasu (0 = nie).
func sliderScore(name string, w, h int) int {
	n := strings.ToLower(name)
	for _, b := range []string{"volume", "głośno", "glosno", "speed", "prędkoś", "balance", "equal", "korektor", "zoom", "jasno", "bright", "scroll"} {
		if strings.Contains(n, b) {
			return 0
		}
	}
	if w < 60 || h > w {
		return 0
	}
	s := w
	for _, g := range []string{"seek", "progress", "position", "timeline", "track", "time", "pozycj", "postęp", "oś czasu", "czas", "przewi", "wyszuk"} {
		if strings.Contains(n, g) {
			return s + 10000
		}
	}
	return s
}

// parseClock czyta „3:45”, „1:02:03” albo „-0:30” i zwraca milisekundy.
func parseClock(s string) (ms int64, neg, ok bool) {
	s = strings.TrimSpace(s)
	if t := strings.TrimLeft(s, "-−"); t != s {
		s, neg = t, true
	}
	p := strings.Split(s, ":")
	if len(p) < 2 || len(p) > 3 {
		return
	}
	for i, x := range p {
		if x == "" || len(x) > 3 || (i > 0 && len(x) != 2) {
			return 0, neg, false
		}
		v := int64(0)
		for _, r := range x {
			if r < '0' || r > '9' {
				return 0, neg, false
			}
			v = v*10 + int64(r-'0')
		}
		ms = ms*60 + v
	}
	return ms * 1000, neg, true
}

// appToken wyciąga z identyfikatora aplikacji krótką nazwę, np. "spotify".
func appToken(id string) string {
	s := strings.ToLower(id)
	if i := strings.IndexByte(s, '!'); i >= 0 { // aplikacja ze Sklepu: Nazwa_skrót!Id
		s = s[:i]
		if i := strings.LastIndexByte(s, '_'); i > 0 {
			s = s[:i]
		}
	}
	s = strings.TrimSuffix(s, ".exe")
	if i := strings.LastIndexAny(s, `.\/`); i >= 0 {
		s = s[i+1:]
	}
	switch {
	case s == "308046b0af4a39cb":
		return "firefox"
	case s == "spotifymusic":
		return "spotify"
	}
	return s
}

// toastIs: czy dymek na ekranie to dokładnie ta wiadomość (tytuł i początek treści).
func toastIs(text, title, body string) bool {
	if title == "" || !strings.Contains(text, title) {
		return false
	}
	b := []rune(fold(body))
	return strings.Contains(fold(text), string(b[:min(len(b), 40)]))
}

// onServer: wiadomość z kanału lub grupy. Samo powiadomienie nie mówi, z którego serwera,
// więc bez dowodu nie wolno zgadywać miejsca odpowiedzi.
func onServer(note string) bool {
	_, inner := splitNote(note)
	return inner != ""
}

// place to miejsce z tytułu okna bez licznika nieprzeczytanych.
func place(window string) string { return strings.Join(titleParts(window), " | ") }
