package widget

// Strona „Kalendarz”: najbliższe wydarzenia z kalendarza podanego jako link ICS (tylko odczyt, bez logowania).
// Link bywa tajny, więc nigdzie się nie wyświetla ani nie trafia do dziennika; w ustawieniach widać tylko serwer.
// Dziesięć minut przed wydarzeniem wyspa pokazuje baner z przypomnieniem.

import (
	"fmt"
	"sort"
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
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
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
	case "calday":
		is.calSelect(arg)
	}
}

// Wygląd strony kalendarza (Ustawienia → Kalendarz → Układ).
const (
	calFull    = iota // dzień tygodnia, duża data i wydarzenia; obok cały miesiąc
	calCompact        // miesiąc i rok, pasek tygodnia, lista wydarzeń wybranego dnia
)

const (
	calCompactW = pageW // szerokość kompaktowego kalendarza
	calCell     = 30    // dzień w siatce miesiąca
	calLine     = 25    // wiersz siatki miesiąca
)

func (is *Island) calWidth() float32 {
	if is.Cfg.CalView == calCompact {
		return calCompactW
	}
	return calW
}

func (is *Island) calPageH() float32 {
	if is.Cfg.CalView == calCompact {
		return 286 + 50
	}
	// pełny: dół strony 16 pod najniższą treścią (siatka miesiąca albo wydarzenia), jak odstęp u góry
	day := is.calDay()
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	n := first.AddDate(0, 1, -1).Day()
	rows := ((int(first.Weekday())-int(weekStart())+7)%7 + n + 6) / 7
	bottom := float32(78+(rows-1)*calLine) + 12
	left := float32(146)
	switch {
	case !is.calOn():
		left = 180
	default:
		if k := min(len(is.calEventsOn(day)), 3); k > 0 {
			left = 118 + float32(k-1)*38 + 38
			if len(is.calEventsOn(day)) > 3 {
				left += 16
			}
		}
	}
	return max(bottom, left) + 16 + 50
}

var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
var monthNamesPL = []string{"styczeń", "luty", "marzec", "kwiecień", "maj", "czerwiec", "lipiec", "sierpień", "wrzesień", "październik", "listopad", "grudzień"}
var dayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
var dayNamesPL = []string{"niedziela", "poniedziałek", "wtorek", "środa", "czwartek", "piątek", "sobota"}

// weekStart: pierwszy dzień tygodnia: po polsku poniedziałek, po angielsku niedziela.
func weekStart() time.Weekday {
	if Polish.Load() {
		return time.Monday
	}
	return time.Sunday
}

// dayLetter: litera (albo dwie) dnia tygodnia w nagłówku siatki.
func dayLetter(d time.Weekday, two bool) string {
	if Polish.Load() {
		if two {
			return []string{"Nd", "Pn", "Wt", "Śr", "Cz", "Pt", "So"}[d]
		}
		return []string{"N", "P", "W", "Ś", "C", "P", "S"}[d]
	}
	if two {
		return []string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}[d]
	}
	return []string{"S", "M", "T", "W", "T", "F", "S"}[d]
}

func monthName(m time.Month) string {
	if Polish.Load() {
		return monthNamesPL[m-1]
	}
	return monthNames[m-1]
}

func fullDayName(d time.Weekday) string {
	if Polish.Load() {
		return dayNamesPL[d]
	}
	return dayNames[d]
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// calDay: wybrany dzień (domyślnie dzisiaj).
func (is *Island) calDay() time.Time {
	today := dayStart(is.t)
	if is.calSel.IsZero() {
		return today
	}
	return is.calSel
}

// calEventsOn: wydarzenia danego dnia (także całodniowe i trwające od wczoraj), po kolei.
func (is *Island) calEventsOn(day time.Time) []calendar.Event {
	from, to := day.UnixMilli(), day.AddDate(0, 0, 1).UnixMilli()
	var out []calendar.Event
	for _, e := range is.cal {
		if e.Start.UnixMilli() < to && max(e.End.UnixMilli(), e.Start.UnixMilli()+1) > from {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

// calHas: czy tego dnia jest jakieś wydarzenie (kropka pod datą).
func (is *Island) calHas(day time.Time) bool { return len(is.calEventsOn(day)) > 0 }

// calSelect: kliknięty dzień (numer dnia jako rrrrmmdd).
func (is *Island) calSelect(key int) {
	d := time.Date(key/10000, time.Month(key/100%100), key%100, 0, 0, 0, 0, is.t.Location())
	if d.Equal(dayStart(is.t)) {
		is.calSel = time.Time{}
		return
	}
	is.calSel = d
}

func dayKey(t time.Time) int { y, m, d := t.Date(); return y*10000 + int(m)*100 + d }

// calTime: godzina wydarzenia („10:00 – 11:00” albo „Cały dzień”).
func (is *Island) calTime(e calendar.Event, rng bool) string {
	if e.AllDay {
		return Tr("All day")
	}
	loc := is.t.Location()
	if rng && e.End.After(e.Start) {
		return e.Start.In(loc).Format("15:04") + " – " + e.End.In(loc).Format("15:04")
	}
	return e.Start.In(loc).Format("15:04")
}

func evTitle(e calendar.Event) string {
	if e.Title == "" {
		return Tr("Event")
	}
	return e.Title
}

// calNotSet: kalendarz nie jest ustawiony: podpowiedź i przycisk do ustawień.
func (is *Island) calNotSet(c *gfx.Canvas, x, w, y float32) {
	cx := x + w/2
	c.Icon("calendar", cx, y+20, 26, White, .6)
	for i, s := range gfx.Wrap(Tr("Add the link to your calendar in Settings. Only events are read, nothing is changed."), 13, gfx.Reg, w-30, 3) {
		c.Text(cx, y+62+float32(i)*19, s, 13, gfx.Reg, .5, gray, 1)
	}
	by := y + 112
	a := float32(.9)
	if is.zone(cx-70, by, 140, 34, "calsettings", 0) {
		a = 1
	}
	c.Rect(cx-70, by, 140, 34, 17, blue, a)
	c.Text(cx, by+22, Tr("Open Settings"), 13, gfx.Semi, .5, onBlue, 1)
}

// calRefresh: mały przycisk odświeżania (w trakcie pobierania kręci się, po błędzie jest czerwony).
func (is *Island) calRefresh(c *gfx.Canvas, cx, cy float32) {
	a := float32(.55)
	if is.zone(cx-13, cy-13, 26, 26, "calrefresh", 0) {
		c.Circle(cx, cy, 12, White, .12)
		a = 1
	}
	col := White
	if is.calErr {
		col, a = red, 1
	}
	if is.calBusy {
		c.Ring(cx, cy, 6, 1.8, .7, White, .7)
		return
	}
	c.Icon("reset", cx, cy, 13, col, a)
}

func (is *Island) pageCalendar(c *gfx.Canvas) {
	if is.Cfg.CalView == calCompact {
		is.calendarCompact(c)
		return
	}
	W := float32(calW)
	day := is.calDay()
	today := dayStart(is.t)
	// po lewej: dzień tygodnia, duża data i wydarzenia wybranego dnia
	lx, lw := float32(24), float32(214)
	c.Text(lx, 34, strings.ToUpper(fullDayName(day.Weekday())), 13, gfx.Semi, 0, red, 1)
	c.Text(lx-2, 96, fmt.Sprint(day.Day()), 58, gfx.Reg, 0, White, 1)
	if !is.calOn() {
		c.Text(lx, 140, Tr("Not set up"), 15, gfx.Reg, 0, gray, 1)
	} else {
		ev := is.calEventsOn(day)
		switch {
		case len(ev) == 0 && is.calErr:
			c.Text(lx, 140, gfx.Ellipsis(Tr("Couldn't load the calendar"), 14, gfx.Reg, lw), 14, gfx.Reg, 0, gray, 1)
		case len(ev) == 0 && (is.calBusy || is.calAt == 0):
			c.Text(lx, 140, Tr("Loading…"), 15, gfx.Reg, 0, gray, 1)
		case len(ev) == 0 && day.Equal(today):
			c.Text(lx, 140, Tr("No events today"), 15, gfx.Reg, 0, gray, 1)
		case len(ev) == 0:
			c.Text(lx, 140, Tr("No events"), 15, gfx.Reg, 0, gray, 1)
		}
		y := float32(118)
		for i, e := range ev {
			if i == 3 {
				c.Text(lx+12, y+14, fmt.Sprintf(Tr("+%d more"), len(ev)-3), 12, gfx.Reg, 0, gray, 1)
				break
			}
			now := e.Start.UnixMilli() <= is.Now && e.End.UnixMilli() > is.Now
			bar := red
			if now {
				bar = green
			}
			c.Rect(lx, y+3, 3.5, 30, 1.75, bar, 1)
			c.Text(lx+12, y+16, gfx.Ellipsis(evTitle(e), 13.5, gfx.Semi, lw-12), 13.5, gfx.Semi, 0, White, 1)
			c.Text(lx+12, y+32, gfx.Ellipsis(is.calTime(e, true), 12, gfx.Reg, lw-12), 12, gfx.Reg, 0, gray, 1)
			y += 38
		}
	}
	// po prawej: miesiąc
	gx := W - 24 - 7*calCell
	c.Text(gx+6, 34, strings.ToUpper(monthName(day.Month())), 13, gfx.Semi, 0, red, 1)
	is.calRefresh(c, W-32, 29)
	ws := weekStart()
	for i := 0; i < 7; i++ {
		d := time.Weekday((int(ws) + i) % 7)
		c.Text(gx+float32(i)*calCell+calCell/2, 58, dayLetter(d, false), 12, gfx.Semi, .5, gray, 1)
	}
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	col := (int(first.Weekday()) - int(ws) + 7) % 7
	row := 0
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		cx := gx + float32(col)*calCell + calCell/2
		cy := 78 + float32(row)*calLine
		weekend := d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
		hot := is.zone(cx-calCell/2, cy-calLine/2, calCell, calLine, "calday", dayKey(d))
		tc, ta := White, float32(1)
		if weekend {
			tc, ta = gray, 1
		}
		switch {
		case d.Equal(today):
			c.Circle(cx, cy, 11.5, red, 1)
			tc, ta = pure, 1
			if lum(red) > .7 {
				tc = gfx.RGB{R: 20, G: 20, B: 22}
			}
		case d.Equal(day):
			c.Ring(cx, cy, 11, 1.6, 1, White, .8)
		case hot:
			c.Circle(cx, cy, 11.5, White, .1)
		}
		c.Text(cx, cy+4.6, fmt.Sprint(d.Day()), 13, gfx.Semi, .5, tc, ta)
		if is.calOn() && !d.Equal(today) && is.calHas(d) {
			c.Circle(cx, cy+10.5, 1.6, red, .9)
		}
		if col++; col == 7 {
			col, row = 0, row+1
		}
	}
	if !is.calOn() {
		a := float32(.85)
		if is.zone(lx, 152, 120, 28, "calsettings", 0) {
			a = 1
		}
		c.Rect(lx, 152, 120, 28, 14, blue, a)
		c.Text(lx+60, 170.6, Tr("Set up"), 12.5, gfx.Semi, .5, onBlue, 1)
	}
}

// calendarCompact: miesiąc i rok, pasek tygodnia z kropkami pod dniami z wydarzeniami i lista
// wydarzeń wybranego dnia na jaśniejszej karcie.
func (is *Island) calendarCompact(c *gfx.Canvas) {
	W := float32(calCompactW)
	day := is.calDay()
	today := dayStart(is.t)
	r := []rune(monthName(day.Month())) // po polsku nazwy miesięcy są małą literą
	title := strings.ToUpper(string(r[0])) + string(r[1:])
	c.Text(22, 34, fmt.Sprintf("%s %d", title, day.Year()), 16, gfx.Bold, 0, White, 1)
	is.calRefresh(c, W-30, 29)
	if !is.calOn() {
		is.calNotSet(c, 18, W-36, 60)
		return
	}
	// tydzień z wybranym dniem
	ws := weekStart()
	st := day.AddDate(0, 0, -((int(day.Weekday()) - int(ws) + 7) % 7))
	cw := (W - 36) / 7
	for i := 0; i < 7; i++ {
		d := st.AddDate(0, 0, i)
		cx := 18 + cw*float32(i) + cw/2
		c.Text(cx, 66, dayLetter(d.Weekday(), true), 12.5, gfx.Semi, .5, White, .9)
		hot := is.zone(cx-cw/2, 74, cw, 50, "calday", dayKey(d))
		tc := White
		switch {
		case d.Equal(day):
			c.Circle(cx, 96, 17, White, .92)
			tc = bgCol
			if lum(bgCol) > .55 {
				tc = gfx.RGB{R: 250, G: 250, B: 252}
				c.Circle(cx, 96, 17, gfx.RGB{R: 30, G: 30, B: 34}, 1)
			}
		case hot:
			c.Circle(cx, 96, 17, White, .1)
		}
		ta := float32(1)
		if d.Equal(today) && !d.Equal(day) {
			tc = red
		}
		c.Text(cx, 101, fmt.Sprint(d.Day()), 15, map[bool]int{true: gfx.Bold, false: gfx.Reg}[d.Equal(day)], .5, tc, ta)
		if is.calHas(d) {
			c.Circle(cx, 120, 2.2, White, .45)
		}
	}
	// wydarzenia wybranego dnia
	ky, kh := float32(132), float32(3*48+6)
	c.Rect(14, ky, W-28, kh, 20, White, .07)
	ev := is.calEventsOn(day)
	switch {
	case len(ev) == 0 && is.calErr:
		c.Text(W/2, ky+kh/2+5, Tr("Couldn't load the calendar"), 13, gfx.Reg, .5, gray, 1)
	case len(ev) == 0 && (is.calBusy || is.calAt == 0):
		c.Text(W/2, ky+kh/2+5, Tr("Loading…"), 13, gfx.Reg, .5, gray, 1)
	case len(ev) == 0:
		c.Text(W/2, ky+kh/2+5, Tr("No events"), 13, gfx.Reg, .5, gray, 1)
	}
	y := ky + 4
	for i, e := range ev {
		if i == 3 {
			break
		}
		if i > 0 {
			c.Rect(30, y, W-60, 1, 0, White, .08)
		}
		c.Text(32, y+21, gfx.Ellipsis(evTitle(e), 14, gfx.Bold, W-100), 14, gfx.Bold, 0, White, 1)
		c.Text(32, y+38, is.calTime(e, true), 12, gfx.Reg, 0, gray, 1)
		c.Icon("fwd", W-42, y+24, 11, White, .45)
		y += 48
	}
	if len(ev) > 3 {
		c.Text(W-32, ky+kh-8, fmt.Sprintf(Tr("+%d more"), len(ev)-3), 11, gfx.Reg, 1, gray, 1)
	}
}
