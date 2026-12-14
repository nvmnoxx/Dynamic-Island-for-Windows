package widget

// Strona „Kalendarz”: najbliższe wydarzenia z kalendarza podanego jako link ICS (tylko odczyt, bez logowania).
// Link bywa tajny, więc nigdzie się nie wyświetla ani nie trafia do dziennika; w ustawieniach widać tylko serwer.
// Dziesięć minut przed wydarzeniem wyspa pokazuje baner z przypomnieniem.

import (
	"fmt"
	"strings"
	"time"

	"wyspa/internal/calendar"
	"wyspa/internal/gfx"
	"wyspa/internal/version"
)

const (
	calW      = 520 // szerokość strony
	calRows   = 5   // tyle wierszy widać naraz
	calRowH   = 34
	calGap    = 4
	calX      = 190 // początek listy
	calEvery  = 15 * 60000
	calRetry  = 2 * 60000 // po błędzie sieci
	calRemind = 10        // minut przed wydarzeniem
	calNotif  = -8        // numer banera przypomnienia
	calDays   = 7         // na tyle dni naprzód pokazujemy wydarzenia
)

func (is *Island) calOn() bool { return is.Cfg.Cal.On && is.Cfg.Cal.URL != "" }

// tickCalendar odświeża kalendarz co kilkanaście minut i przypomina o wydarzeniach.
func (is *Island) tickCalendar() {
	if !is.calOn() {
		return
	}
	if !is.calBusy && is.Now-is.calAsked >= calEvery {
		is.askCalendar()
	}
	is.remindCalendar()
}

func (is *Island) askCalendar() {
	if !is.calOn() || is.calBusy {
		return
	}
	is.calBusy, is.calAsked = true, is.Now
	is.p.Calendar(is.Cfg.Cal.URL)
}

// CalendarResult przyjmuje odpowiedź z sieci; przy błędzie zostają poprzednie wydarzenia.
func (is *Island) CalendarResult(ev []calendar.Event, err error) {
	is.calBusy = false
	if err != nil {
		is.calErr = true
		is.calAsked = is.Now - calEvery + calRetry
		return
	}
	is.calErr, is.calAt, is.cal = false, is.Now, ev
}

// calUpcoming: wydarzenia, które jeszcze trwają albo dopiero będą.
func (is *Island) calUpcoming() []calendar.Event {
	var out []calendar.Event
	for _, e := range is.cal {
		if e.End.UnixMilli() > is.Now || e.Start.UnixMilli() > is.Now {
			out = append(out, e)
		}
	}
	return out
}

func calKey(e calendar.Event) string { return fmt.Sprintf("%d|%s", e.Start.Unix(), e.Title) }

// remindCalendar pokazuje baner na kilka minut przed wydarzeniem (raz na wydarzenie, bez całodniowych).
func (is *Island) remindCalendar() {
	for _, e := range is.calUpcoming() {
		in := e.Start.UnixMilli() - is.Now
		if e.AllDay || in <= 0 || in > calRemind*60000 {
			continue
		}
		k := calKey(e)
		if is.calDone[k] {
			continue
		}
		if is.calDone == nil || len(is.calDone) > 200 {
			is.calDone = map[string]bool{}
		}
		is.calDone[k] = true
		title := e.Title
		if title == "" {
			title = Tr("Event")
		}
		is.AddNotif(&Notif{ID: calNotif, Own: true, Kind: "cal", Glyph: "calendar", AppName: version.Name, At: is.Now,
			Title: title, Body: fmt.Sprintf(Tr("Starts in %d min, at %s."), max(1, int((in+59999)/60000)), e.Start.In(is.t.Location()).Format("15:04"))}, true)
		return
	}
}

// setCalURL zapisuje link po sprawdzeniu, że jest bezpieczny (https), i od razu pobiera kalendarz.
func (is *Island) setCalURL(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	u, err := calendar.Normalize(raw)
	if err != nil {
		is.calMsg = err.Error()
		return
	}
	is.calMsg = ""
	is.Cfg.Cal.URL = u
	is.setCalOn(true)
}

// setCalOn włącza albo wyłącza kalendarz; włączenie pokazuje stronę i pobiera wydarzenia.
func (is *Island) setCalOn(on bool) {
	is.Cfg.Cal.On = on
	is.cal, is.calErr, is.calBusy, is.calAsked = nil, false, false, 0
	if on {
		is.setTabOn(pgCal, true)
	}
	is.p.Save()
	if on {
		is.askCalendar()
	}
}

func (is *Island) clickCalendar(id string, arg int) {
	switch id {
	case "calrefresh":
		is.askCalendar()
	case "calsettings":
		is.swOpen = secCalendar
		is.p.Window("settings")
	}
}

func (is *Island) calPageH() float32 {
	return 16 + float32(calRows)*(calRowH+calGap) + 50
}

// calRow: wiersz listy, nagłówek dnia albo wydarzenie.
type calRow struct {
	head string
	ev   calendar.Event
}

func calDayLabel(t, now time.Time) string {
	d := func(x time.Time) int { y, m, dd := x.In(now.Location()).Date(); return y*10000 + int(m)*100 + dd }
	switch {
	case d(t) == d(now):
		return Tr("Today")
	case d(t) == d(now.AddDate(0, 0, 1)):
		return Tr("Tomorrow")
	}
	m := months[t.Month()-1]
	if Polish.Load() {
		m = monthsPL[t.Month()-1]
	}
	return fmt.Sprintf("%s %d %s", dayName(t), t.Day(), m)
}

// calList składa listę: nagłówek przy każdym nowym dniu, pod nim wydarzenia.
func (is *Island) calList() []calRow {
	var rows []calRow
	last := ""
	loc := is.t.Location()
	for _, e := range is.calUpcoming() {
		lbl := calDayLabel(e.Start.In(loc), is.t)
		if e.Start.UnixMilli() <= is.Now { // trwa teraz: zostaje pod dzisiejszym dniem
			lbl = calDayLabel(is.t, is.t)
		}
		if lbl != last {
			rows = append(rows, calRow{head: lbl})
			last = lbl
		}
		rows = append(rows, calRow{ev: e})
	}
	return rows
}

func (is *Island) pageCalendar(c *gfx.Canvas) {
	c.Text(22, 34, Tr("Calendar"), 14, gfx.Semi, 0, White, 1)
	w := float32(calW - calX - 18)
	cx := float32(calX) + w/2
	if !is.calOn() {
		c.Text(22, 96, "–", 44, gfx.Semi, 0, gray, 1)
		c.Text(22, 120, Tr("Not set up"), 12.5, gfx.Reg, 0, gray, 1)
		for i, s := range gfx.Wrap(Tr("Add the link to your calendar in Settings. Only events are read, nothing is changed."), 13, gfx.Reg, w-40, 3) {
			c.Text(cx, 80+float32(i)*19, s, 13, gfx.Reg, .5, gray, 1)
		}
		by := float32(150)
		a := float32(.9)
		if is.zone(cx-70, by, 140, 34, "calsettings", 0) {
			a = 1
		}
		c.Rect(cx-70, by, 140, 34, 17, blue, a)
		c.Text(cx, by+22, Tr("Open Settings"), 13, gfx.Semi, .5, White, 1)
		return
	}
	up := is.calUpcoming()
	loc := is.t.Location()
	switch {
	case len(up) == 0:
		c.Text(22, 96, "–", 44, gfx.Semi, 0, gray, 1)
		c.Text(22, 120, Tr("No upcoming events"), 12.5, gfx.Reg, 0, gray, 1)
	default:
		n := up[0]
		in := (n.Start.UnixMilli() - is.Now + 59999) / 60000
		switch {
		case n.Start.UnixMilli() <= is.Now:
			c.Text(22, 96, Tr("Now"), 40, gfx.Semi, 0, green, 1)
		case in < 60:
			c.Text(22, 96, fmt.Sprintf(Tr("%d min"), in), 40, gfx.Semi, 0, White, 1)
		default:
			c.Text(22, 96, n.Start.In(loc).Format("15:04"), 44, gfx.Semi, 0, White, 1)
		}
		c.Text(22, 120, gfx.Ellipsis(n.Title, 12.5, gfx.Semi, 150), 12.5, gfx.Semi, 0, White, 1)
		if n.Location != "" {
			c.Text(22, 138, gfx.Ellipsis(clipLine(n.Location), 12, gfx.Reg, 150), 12, gfx.Reg, 0, gray, 1)
		}
	}
	a := float32(.5)
	if is.zone(22, 168, 120, 24, "calrefresh", 0) {
		a = .9
	}
	switch {
	case is.calBusy:
		c.Text(22, 184, Tr("Loading…"), 12, gfx.Reg, 0, gray, 1)
	case is.calErr:
		c.Text(22, 184, Tr("Try again"), 12, gfx.Reg, 0, red, max(a, .8))
	default:
		c.Text(22, 184, Tr("Refresh"), 12, gfx.Reg, 0, White, a)
	}

	rows := is.calList()
	switch {
	case len(rows) == 0 && is.calErr:
		c.Text(cx, 90, Tr("Couldn't load the calendar."), 13, gfx.Reg, .5, gray, 1)
		c.Text(cx, 110, Tr("Check the link and your internet connection."), 12, gfx.Reg, .5, gray, 1)
	case len(rows) == 0 && (is.calBusy || is.calAt == 0):
		c.Text(cx, 100, Tr("Loading…"), 13, gfx.Reg, .5, gray, 1)
	case len(rows) == 0:
		c.Text(cx, 100, Tr("No events in the next 7 days."), 13, gfx.Reg, .5, gray, 1)
	}
	is.zone(calX, 16, w, float32(calRows*(calRowH+calGap)), "callist", 0)
	is.cscrollCal = max(0, min(is.cscrollCal, len(rows)-calRows))
	y := float32(16)
	for i := is.cscrollCal; i < len(rows) && i < is.cscrollCal+calRows; i++ {
		r := rows[i]
		if r.head != "" {
			c.Text(calX+4, y+calRowH-9, r.head, 12, gfx.Semi, 0, gray, 1)
			y += calRowH + calGap
			continue
		}
		e := r.ev
		now := e.Start.UnixMilli() <= is.Now
		if now {
			c.Rect(calX, y, w, calRowH, 12, green, .14)
		} else {
			c.Rect(calX, y, w, calRowH, 12, White, .06)
		}
		cy := y + calRowH/2
		tm := e.Start.In(loc).Format("15:04")
		if e.AllDay {
			tm = Tr("All day")
		}
		tw := gfx.Measure(tm, 12, gfx.Semi)
		col := gray
		if now {
			col = green
		}
		c.Text(calX+14, cy+4.2, tm, 12, gfx.Semi, 0, col, 1)
		title := e.Title
		if title == "" {
			title = Tr("Event")
		}
		c.Text(calX+14+max(tw, 40)+12, cy+4.6, gfx.Ellipsis(title, 13, gfx.Reg, w-14-max(tw, 40)-12-14), 13, gfx.Reg, 0, White, 1)
		y += calRowH + calGap
	}
	if n := len(rows); n > calRows { // pasek przewijania
		h := float32(calRows*(calRowH+calGap)) - calGap
		c.Rect(calW-10, 16, 3, h, 1.5, White, .1)
		c.Rect(calW-10, 16+h*float32(is.cscrollCal)/float32(n), 3, h*calRows/float32(n), 1.5, White, .4)
	}
}
