// Package calendar czyta kalendarz w formacie ICS (iCalendar) i zwraca wydarzenia z podanego okresu,
// także cykliczne. Program tylko czyta wskazany adres; nic nie wysyła ani nie zapisuje w kalendarzu.
package calendar

import (
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // strefy czasowe wbudowane w program, bo Windows nie ma ich w formie plików
)

// Event to jedno wydarzenie. Dla całodniowych Start i End to północ w strefie kalendarza.
type Event struct {
	Title, Location string
	Start, End      time.Time
	AllDay          bool
}

type prop struct {
	name   string
	params map[string]string
	value  string
}

// unfold skleja linie złożone według RFC 5545: linia zaczynająca się od spacji lub tabulatora kontynuuje poprzednią.
func unfold(data string) []string {
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, l := range strings.Split(data, "\n") {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(out) > 0 {
			out[len(out)-1] += l[1:]
			continue
		}
		out = append(out, l)
	}
	return out
}

// splitOutside dzieli s po sep, pomijając separatory w cudzysłowach.
func splitOutside(s string, sep byte) []string {
	var out []string
	q, from := false, 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			q = !q
		case s[i] == sep && !q:
			out = append(out, s[from:i])
			from = i + 1
		}
	}
	return append(out, s[from:])
}

// parseProp czyta linię „NAZWA;PARAM=wartość:wartość”.
func parseProp(line string) (prop, bool) {
	q, colon := false, -1
	for i := 0; i < len(line) && colon < 0; i++ {
		switch line[i] {
		case '"':
			q = !q
		case ':':
			if !q {
				colon = i
			}
		}
	}
	if colon <= 0 {
		return prop{}, false
	}
	head := splitOutside(line[:colon], ';')
	p := prop{name: strings.ToUpper(strings.TrimSpace(head[0])), params: map[string]string{}, value: line[colon+1:]}
	for _, h := range head[1:] {
		if k, v, ok := strings.Cut(h, "="); ok {
			p.params[strings.ToUpper(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return p, true
}

// unescape zamienia sekwencje zapisu tekstu ICS na zwykły tekst.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			if s[i] == 'n' || s[i] == 'N' {
				b.WriteByte('\n')
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// zone zamienia nazwę strefy (IANA albo ze starszego Windowsa) na lokalizację; nieznana daje def.
func zone(name string, def *time.Location) *time.Location {
	if name == "" {
		return def
	}
	if l, err := time.LoadLocation(name); err == nil {
		return l
	}
	if iana, ok := windowsZones[name]; ok {
		if l, err := time.LoadLocation(iana); err == nil {
			return l
		}
	}
	return def
}

// parseTime czyta datę lub czas: „20260105”, „20260105T090000Z” albo „20260105T090000” (strefa z TZID albo def).
func parseTime(p prop, def *time.Location) (t time.Time, allDay, ok bool) {
	v := strings.TrimSpace(p.value)
	if len(v) == 8 {
		d, err := time.ParseInLocation("20060102", v, def)
		return d, true, err == nil
	}
	if strings.HasSuffix(v, "Z") {
		d, err := time.ParseInLocation("20060102T150405Z", v, time.UTC)
		if err != nil {
			d, err = time.ParseInLocation("20060102T1504Z", v, time.UTC)
		}
		return d, false, err == nil
	}
	loc := zone(p.params["TZID"], def)
	d, err := time.ParseInLocation("20060102T150405", v, loc)
	if err != nil {
		d, err = time.ParseInLocation("20060102T1504", v, loc)
	}
	return d, false, err == nil
}

// parseDuration czyta czas trwania ISO 8601, np. „PT45M”, „P1DT2H”, „P1W”.
func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimLeft(s, "+-")
	if !strings.HasPrefix(s, "P") {
		return 0, false
	}
	var d time.Duration
	num, inTime := 0, false
	for _, r := range s[1:] {
		switch {
		case r >= '0' && r <= '9':
			num = num*10 + int(r-'0')
		case r == 'T':
			inTime = true
		default:
			unit := map[rune]time.Duration{'W': 7 * 24 * time.Hour, 'D': 24 * time.Hour, 'H': time.Hour, 'M': time.Minute, 'S': time.Second}[r]
			if r == 'M' && !inTime || unit == 0 {
				return 0, false
			}
			d += time.Duration(num) * unit
			num = 0
		}
	}
	if neg {
		d = -d
	}
	return d, true
}

type vevent struct {
	uid, title, location, status string
	start, end                   time.Time
	allDay, hasEnd               bool
	dur                          time.Duration
	rrule                        string
	exdates                      []time.Time
	recID                        time.Time
	hasRec                       bool
}

func (e *vevent) length() time.Duration {
	switch {
	case e.hasEnd && e.end.After(e.start):
		return e.end.Sub(e.start)
	case e.dur > 0:
		return e.dur
	case e.allDay:
		return 24 * time.Hour
	}
	return 0
}

const maxEvents = 500

// Parse czyta dane ICS i zwraca wydarzenia, które zaczynają się albo trwają w okresie [from, to).
// def to strefa dla czasów bez strefy; X-WR-TIMEZONE kalendarza ma pierwszeństwo.
func Parse(data []byte, def *time.Location, from, to time.Time) []Event {
	if def == nil {
		def = time.Local
	}
	lines := unfold(string(data))
	for _, l := range lines {
		if p, ok := parseProp(l); ok && p.name == "X-WR-TIMEZONE" {
			def = zone(strings.TrimSpace(p.value), def)
		}
	}
	var evs []*vevent
	var cur *vevent
	skip := 0 // zagnieżdżone bloki wewnątrz wydarzenia (np. alarmy) są pomijane
	for _, l := range lines {
		p, ok := parseProp(l)
		if !ok {
			continue
		}
		switch {
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT"):
			cur, skip = &vevent{}, 0
		case p.name == "END" && strings.EqualFold(p.value, "VEVENT"):
			if cur != nil && !cur.start.IsZero() {
				evs = append(evs, cur)
			}
			cur = nil
		case cur == nil:
		case p.name == "BEGIN":
			skip++
		case p.name == "END":
			skip--
		case skip > 0:
		default:
			cur.set(p, def)
		}
	}
	return expand(evs, from, to)
}

func (e *vevent) set(p prop, def *time.Location) {
	switch p.name {
	case "UID":
		e.uid = strings.TrimSpace(p.value)
	case "SUMMARY":
		e.title = strings.TrimSpace(unescape(p.value))
	case "LOCATION":
		e.location = strings.TrimSpace(unescape(p.value))
	case "STATUS":
		e.status = strings.ToUpper(strings.TrimSpace(p.value))
	case "DTSTART":
		e.start, e.allDay, _ = parseTime(p, def)
	case "DTEND":
		if t, _, ok := parseTime(p, def); ok {
			e.end, e.hasEnd = t, true
		}
	case "DURATION":
		e.dur, _ = parseDuration(p.value)
	case "RRULE":
		e.rrule = strings.TrimSpace(p.value)
	case "EXDATE":
		for _, v := range strings.Split(p.value, ",") {
			if t, _, ok := parseTime(prop{params: p.params, value: v}, def); ok {
				e.exdates = append(e.exdates, t)
			}
		}
	case "RECURRENCE-ID":
		if t, _, ok := parseTime(p, def); ok {
			e.recID, e.hasRec = t, true
		}
	}
}

// expand rozwija wydarzenia cykliczne, odrzuca anulowane i podmienia zmienione wystąpienia.
func expand(evs []*vevent, from, to time.Time) []Event {
	moved := map[string]bool{} // wystąpienia cyklu zastąpione osobnym wydarzeniem (RECURRENCE-ID)
	for _, e := range evs {
		if e.hasRec {
			moved[e.uid+"|"+e.recID.UTC().Format(time.RFC3339)] = true
		}
	}
	var out []Event
	add := func(e *vevent, start time.Time) {
		end := start.Add(e.length())
		if !start.Before(to) || start.Before(from) && !end.After(from) {
			return
		}
		out = append(out, Event{Title: e.title, Location: e.location, Start: start, End: end, AllDay: e.allDay})
	}
	for _, e := range evs {
		if e.status == "CANCELLED" {
			continue
		}
		if e.rrule == "" || e.hasRec {
			add(e, e.start)
			continue
		}
		for _, s := range occurrences(e, to) {
			if moved[e.uid+"|"+s.UTC().Format(time.RFC3339)] || excluded(e, s) {
				continue
			}
			add(e, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].Title < out[j].Title
	})
	if len(out) > maxEvents {
		out = out[:maxEvents]
	}
	return out
}

// excluded: czy to wystąpienie wyłączono przez EXDATE (dla całodniowych liczy się sama data).
func excluded(e *vevent, s time.Time) bool {
	for _, x := range e.exdates {
		if x.Equal(s) || e.allDay && x.Year() == s.Year() && x.YearDay() == s.YearDay() {
			return true
		}
	}
	return false
}
