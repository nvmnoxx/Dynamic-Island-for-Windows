package calendar

// Rozwijanie reguł cyklu (RRULE): DAILY, WEEKLY, MONTHLY i YEARLY z INTERVAL, COUNT, UNTIL, BYDAY i BYMONTHDAY.
// Godzina wystąpień zostaje ta sama na zegarze strefy wydarzenia, także przy zmianie czasu.

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

type byDay struct {
	n   int // 0 = każdy taki dzień; 1..5 albo -1 = który w miesiącu
	day time.Weekday
}

type rule struct {
	freq       string
	interval   int
	count      int
	until      time.Time
	byDay      []byDay
	byMonthDay []int
}

var weekdays = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}

func parseRule(s string, loc *time.Location) (rule, bool) {
	r := rule{interval: 1}
	for _, part := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(k) {
		case "FREQ":
			r.freq = strings.ToUpper(v)
		case "INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				r.interval = n
			}
		case "COUNT":
			r.count, _ = strconv.Atoi(v)
		case "UNTIL":
			if t, _, ok := parseTime(prop{value: v}, loc); ok {
				if len(v) == 8 { // sama data: do końca tego dnia
					t = t.AddDate(0, 0, 1).Add(-time.Second)
				}
				r.until = t
			}
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				d = strings.ToUpper(strings.TrimSpace(d))
				if len(d) < 2 {
					continue
				}
				wd, ok := weekdays[d[len(d)-2:]]
				if !ok {
					continue
				}
				n := 0
				if len(d) > 2 {
					n, _ = strconv.Atoi(d[:len(d)-2])
				}
				r.byDay = append(r.byDay, byDay{n, wd})
			}
		case "BYMONTHDAY":
			for _, d := range strings.Split(v, ",") {
				if n, err := strconv.Atoi(d); err == nil && n != 0 {
					r.byMonthDay = append(r.byMonthDay, n)
				}
			}
		}
	}
	switch r.freq {
	case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
		return r, true
	}
	return r, false
}

const (
	maxPeriods = 20000 // zabezpieczenie przed regułą, która nigdy nie dojdzie do końca okresu
	maxPerRule = 5000
)

// occurrences zwraca początki wystąpień cyklu do chwili to (włącznie z tymi sprzed okresu, bo liczą się do COUNT).
func occurrences(e *vevent, to time.Time) []time.Time {
	loc := e.start.Location()
	r, ok := parseRule(e.rrule, loc)
	if !ok {
		return []time.Time{e.start}
	}
	base := e.start
	var out []time.Time
	emit := func(t time.Time) bool { // false = koniec
		switch {
		case t.Before(base):
			return true
		case !r.until.IsZero() && t.After(r.until), r.count > 0 && len(out) >= r.count, !t.Before(to), len(out) >= maxPerRule:
			return false
		}
		out = append(out, t)
		return true
	}
	at := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), loc)
	}
	for k := 0; k < maxPeriods; k++ {
		var cands []time.Time
		var first time.Time // początek okresu: gdy już po końcu, kończymy
		switch r.freq {
		case "DAILY":
			d := base.AddDate(0, 0, k*r.interval)
			cands, first = []time.Time{at(d.Year(), d.Month(), d.Day())}, d
		case "WEEKLY":
			ws := base.AddDate(0, 0, k*r.interval*7-int((base.Weekday()+6)%7)) // poniedziałek tygodnia
			days := r.byDay
			if len(days) == 0 {
				days = []byDay{{0, base.Weekday()}}
			}
			for _, bd := range days {
				d := ws.AddDate(0, 0, int((bd.day+6)%7))
				cands = append(cands, at(d.Year(), d.Month(), d.Day()))
			}
			first = at(ws.Year(), ws.Month(), ws.Day())
		case "MONTHLY":
			m := time.Date(base.Year(), base.Month()+time.Month(k*r.interval), 1, 0, 0, 0, 0, loc)
			cands, first = monthDays(m, base, r, at), m
		case "YEARLY":
			y := base.Year() + k*r.interval
			if t := at(y, base.Month(), base.Day()); t.Month() == base.Month() { // 29 lutego w roku zwykłym odpada
				cands = []time.Time{t}
			}
			first = at(y, 1, 1)
		}
		sort.Slice(cands, func(i, j int) bool { return cands[i].Before(cands[j]) })
		for _, c := range cands {
			if !emit(c) {
				return out
			}
		}
		if !first.Before(to) {
			return out
		}
	}
	return out
}

// monthDays: dni wystąpień w miesiącu m według BYMONTHDAY, BYDAY (także „drugi wtorek”) albo dnia pierwszego wystąpienia.
func monthDays(m, base time.Time, r rule, at func(int, time.Month, int) time.Time) []time.Time {
	last := time.Date(m.Year(), m.Month()+1, 0, 0, 0, 0, 0, m.Location()).Day()
	var days []int
	switch {
	case len(r.byMonthDay) > 0:
		for _, d := range r.byMonthDay {
			if d < 0 {
				d = last + 1 + d
			}
			days = append(days, d)
		}
	case len(r.byDay) > 0:
		for _, bd := range r.byDay {
			var match []int
			for d := 1; d <= last; d++ {
				if time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, m.Location()).Weekday() == bd.day {
					match = append(match, d)
				}
			}
			switch {
			case bd.n == 0:
				days = append(days, match...)
			case bd.n > 0 && bd.n <= len(match):
				days = append(days, match[bd.n-1])
			case bd.n < 0 && -bd.n <= len(match):
				days = append(days, match[len(match)+bd.n])
			}
		}
	default:
		days = []int{base.Day()}
	}
	var out []time.Time
	for _, d := range days {
		if d >= 1 && d <= last { // 31. w miesiącu z 30 dniami odpada
			out = append(out, at(m.Year(), m.Month(), d))
		}
	}
	return out
}
