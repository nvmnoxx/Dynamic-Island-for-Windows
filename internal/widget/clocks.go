package widget

// Logika minutnika, stopera i alarmów. Wszystkie czasy w milisekundach (zegar ścienny),
// dzięki czemu odliczanie przetrwa uśpienie komputera i ponowne uruchomienie programu.

import (
	"fmt"
	"strings"
	"time"
)

type timerState struct {
	Set     int   `json:"set"`     // ustawiony czas (s)
	Total   int64 `json:"total"`   // pełny czas bieżącego odliczania
	EndAt   int64 `json:"end"`     // >0 gdy odlicza
	Remain  int64 `json:"remain"`  // >0 gdy wstrzymany
	StartAt int64 `json:"started"` // kiedy uruchomiono
}

func (t *timerState) active() bool  { return t.EndAt > 0 || t.Remain > 0 }
func (t *timerState) running() bool { return t.EndAt > 0 }
func (t *timerState) left(now int64) int64 {
	if t.EndAt > 0 {
		return max(0, t.EndAt-now)
	}
	return t.Remain
}
func (t *timerState) start(now int64) {
	t.Total = int64(t.Set) * 1000
	t.EndAt, t.Remain, t.StartAt = now+t.Total, 0, now
}
func (t *timerState) toggle(now int64) {
	if t.EndAt > 0 {
		t.Remain, t.EndAt = max(1, t.EndAt-now), 0
	} else if t.Remain > 0 {
		t.EndAt, t.Remain = now+t.Remain, 0
	}
}
func (t *timerState) add(ms int64) {
	if t.EndAt > 0 {
		t.EndAt += ms
	} else {
		t.Remain += ms
	}
	t.Total += ms
}
func (t *timerState) stop() { t.EndAt, t.Remain = 0, 0 }

type stopwatch struct {
	Acc   int64   `json:"acc"`
	Since int64   `json:"since"` // >0 gdy działa
	Laps  []int64 `json:"laps"`  // czas całkowity w chwili okrążenia
}

func (s *stopwatch) active() bool  { return s.Since > 0 || s.Acc > 0 }
func (s *stopwatch) running() bool { return s.Since > 0 }
func (s *stopwatch) total(now int64) int64 {
	if s.Since > 0 {
		return s.Acc + max(0, now-s.Since)
	}
	return s.Acc
}
func (s *stopwatch) toggle(now int64) {
	if s.Since > 0 {
		s.Acc, s.Since = s.total(now), 0
	} else {
		s.Since = now
	}
}
func (s *stopwatch) lap(now int64) {
	s.Laps = append(s.Laps, s.total(now))
}
func (s *stopwatch) reset() { *s = stopwatch{} }

type alarm struct {
	H      int    `json:"h"`
	M      int    `json:"m"`
	On     bool   `json:"on"`
	Daily  bool   `json:"daily"`
	NextAt int64  `json:"next"`
	Snooze int64  `json:"snooze"`
	Label  string `json:"opis"`
}

const lateAlarm = 15 * 60 * 1000 // tyle spóźnienia wolno (np. po wybudzeniu komputera)

func (a *alarm) schedule(now time.Time) {
	a.Snooze = 0
	if !a.On {
		a.NextAt = 0
		return
	}
	t := time.Date(now.Year(), now.Month(), now.Day(), a.H, a.M, 0, 0, now.Location())
	if !t.After(now) {
		t = time.Date(now.Year(), now.Month(), now.Day()+1, a.H, a.M, 0, 0, now.Location())
	}
	a.NextAt = t.UnixMilli()
}

// due sprawdza, czy alarm ma teraz zadzwonić, i od razu planuje następny raz.
func (a *alarm) due(now time.Time) bool {
	n := now.UnixMilli()
	if a.Snooze > 0 && n >= a.Snooze {
		late := n-a.Snooze > lateAlarm
		a.Snooze = 0
		return !late
	}
	if !a.On || a.NextAt == 0 || n < a.NextAt {
		return false
	}
	late := n-a.NextAt > lateAlarm
	if a.Daily {
		a.schedule(now)
	} else {
		a.On, a.NextAt = false, 0
	}
	return !late
}

func fmtLeft(ms int64) string { // zaokrąglane w górę: 5:00 → 0:01 → 0:00
	return fmtClock((ms + 999) / 1000)
}

func fmtClock(s int64) string {
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func fmtStop(ms int64) string {
	s := fmtStopEN(ms)
	if Polish.Load() {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func fmtStopEN(ms int64) string {
	c := ms / 10
	if c >= 360000 {
		return fmt.Sprintf("%d:%02d:%02d.%02d", c/360000, c/6000%60, c/100%60, c%100)
	}
	return fmt.Sprintf("%02d:%02d.%02d", c/6000, c/100%60, c%100)
}

var weekDays = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
var months = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
var weekDaysPL = []string{"nd.", "pn.", "wt.", "śr.", "czw.", "pt.", "sob."}
var monthsPL = []string{"sty", "lut", "mar", "kwi", "maj", "cze", "lip", "sie", "wrz", "paź", "lis", "gru"}

// longDate: data w pasku na górze rozwiniętej wyspy, np. „Fri 20 Nov 2026”.
func longDate(t time.Time) string {
	if Polish.Load() {
		return fmt.Sprintf("%s %d %s %d", weekDaysPL[t.Weekday()], t.Day(), monthsPL[t.Month()-1], t.Year())
	}
	return fmt.Sprintf("%s %d %s %d", weekDays[t.Weekday()], t.Day(), months[t.Month()-1], t.Year())
}

func fmtAgo(ms int64) string {
	m := ms / 60000
	switch {
	case m < 1:
		return Tr("now")
	case m < 60:
		return fmt.Sprintf(Tr("%d min"), m)
	case m < 24*60:
		return fmt.Sprintf(Tr("%d h"), m/60)
	case m < 48*60:
		return Tr("yesterday")
	}
	return fmt.Sprintf(Tr("%d days"), m/1440)
}

func dur(ms int64) time.Duration { return time.Duration(ms) * time.Millisecond }
