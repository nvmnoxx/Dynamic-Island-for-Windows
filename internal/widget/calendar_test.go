//go:build !windows

package widget

import (
	"errors"
	"strings"
	"testing"
	"time"

	"wyspa/internal/calendar"
)

func calEvents(at time.Time) []calendar.Event {
	ev := func(title string, from, to time.Duration) calendar.Event {
		return calendar.Event{Title: title, Start: at.Add(from), End: at.Add(to)}
	}
	return []calendar.Event{
		ev("Planning", -20*time.Minute, 25*time.Minute), // trwa
		ev("Standup", 8*time.Minute, 38*time.Minute),    // zaraz
		ev("Done earlier", -3*time.Hour, -2*time.Hour),  // już po
		ev("Dentist", 22*time.Hour, 23*time.Hour),       // jutro
		{Title: "Holiday", Start: at.Add(48 * time.Hour), End: at.Add(72 * time.Hour), AllDay: true},
	}
}

func fetches(p *nop) int {
	n := 0
	for _, l := range p.log {
		if l == "cal:fetch" {
			n++
		}
	}
	return n
}

func TestCalendarSetup(t *testing.T) {
	is, p := mk()
	run(is, base, .5)
	if is.Cfg.Cal.On || is.tabOn(pgCal) || fetches(p) != 0 {
		t.Fatal("domyślnie wyłączony i ukryty")
	}
	is.setCalURL("http://calendar.example.com/secret/a.ics")
	if is.Cfg.Cal.URL != "" || is.Cfg.Cal.On || is.calMsg == "" || fetches(p) != 0 {
		t.Fatal("http jest odrzucony", is.calMsg)
	}
	is.setCalURL("webcal://calendar.example.com/secret/a.ics")
	if is.calMsg != "" || is.Cfg.Cal.URL != "https://calendar.example.com/secret/a.ics" || !is.Cfg.Cal.On || !is.tabOn(pgCal) {
		t.Fatal("poprawny link włącza kalendarz i pokazuje stronę", is.Cfg.Cal, is.calMsg)
	}
	if fetches(p) != 1 || p.calURL != is.Cfg.Cal.URL || !is.calBusy {
		t.Fatal("pobranie od razu", fetches(p), is.calBusy)
	}
	is.setCalOn(false)
	if is.calOn() || len(is.cal) != 0 {
		t.Fatal("wyłączenie czyści wydarzenia")
	}
}

func TestCalendarPage(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(pgCal)
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.W.v != calW {
		t.Fatal("szerokość", is.W.v)
	}
	at = hit(t, is, at, "calsettings", 0)
	if is.swOpen != secCalendar || p.log[len(p.log)-1] != "win:settings" {
		t.Fatal("przycisk otwiera ustawienia kalendarza", is.swOpen, p.log)
	}
	if sw := NewSetWin(is); sw.sec != secCalendar || is.swOpen != 0 {
		t.Fatal("okno ustawień otwiera się na kalendarzu")
	}
	is.setCalURL("https://calendar.example.com/a.ics")
	is.CalendarResult(calEvents(at), nil)
	is.Mouse(0, 20)
	is.openPage(pgCal)
	at = run(is, at, 1)
	frame(is, 1.5)
	titles := func(ev []calendar.Event) string {
		var out []string
		for _, e := range ev {
			out = append(out, e.Title)
		}
		return strings.Join(out, ",")
	}
	if s := titles(is.calEventsOn(is.calDay())); s != "Done earlier,Planning,Standup" {
		t.Fatal("dzisiaj", s)
	}
	at = hit(t, is, at, "calday", dayKey(at.Add(24*time.Hour)))
	if s := titles(is.calEventsOn(is.calDay())); s != "Dentist" {
		t.Fatal("kliknięty jutrzejszy dzień", s)
	}
	at = hit(t, is, at, "calday", dayKey(at))
	if !is.calSel.IsZero() {
		t.Fatal("powrót na dzisiaj")
	}
	// kompaktowy: węższy, ten sam wybór dnia w pasku tygodnia
	is.Cfg.CalView = calCompact
	at = run(is, at, 1)
	frame(is, 1.5)
	if is.W.v != calCompactW {
		t.Fatal("szerokość kompaktowego", is.W.v)
	}
	at = hit(t, is, at, "calday", dayKey(at.Add(48*time.Hour)))
	if s := titles(is.calEventsOn(is.calDay())); s != "Holiday" {
		t.Fatal("całodniowe", s)
	}
	// po ponownym otwarciu znów dzisiaj
	is.Mouse(3000, 900)
	at = run(is, at, 2)
	is.Mouse(0, 20)
	is.closeBanner() // przypomnienie o zbliżającym się wydarzeniu
	is.queue = nil
	is.openPage(pgCal)
	at = run(is, at, 1)
	if !is.calSel.IsZero() {
		t.Fatal("otwarcie na dzisiaj")
	}
	n := fetches(p)
	at = hit(t, is, at, "calrefresh", 0)
	if fetches(p) != n+1 || !is.calBusy {
		t.Fatal("odśwież pobiera ponownie")
	}
	hit(t, is, at, "calrefresh", 0)
	if fetches(p) != n+1 {
		t.Fatal("trwające pobieranie nie startuje drugi raz")
	}
}

// Dziesięć minut przed wydarzeniem wyskakuje baner, raz na wydarzenie.
func TestCalendarReminder(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.setCalURL("https://calendar.example.com/a.ics")
	is.CalendarResult(calEvents(at), nil)
	is.Mouse(3000, 900)
	at = run(is, at, .5)
	b := is.banner
	if b == nil || b.Kind != "cal" || b.Title != "Standup" || !strings.Contains(b.Body, "8") {
		t.Fatal("przypomnienie", is.banner, is.queue)
	}
	is.Mouse(0, 20)
	at = hit(t, is, at, "bopen", 0)
	if is.Cfg.Page != pgCal {
		t.Fatal("Otwórz pokazuje stronę kalendarza")
	}
	is.Mouse(3000, 900)
	at = run(is, at.Add(3*time.Minute), .5)
	if is.banner != nil || len(is.queue) != 0 {
		t.Fatal("to samo wydarzenie nie przypomina drugi raz", is.banner)
	}
	_ = p
}

func TestCalendarRefreshAndRetry(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	is.setCalURL("https://calendar.example.com/a.ics")
	is.CalendarResult(calEvents(at), nil)
	is.Mouse(3000, 900)
	at = run(is, at.Add(14*time.Minute), .5)
	if fetches(p) != 1 {
		t.Fatal("przed 15 minutami nie pytamy ponownie", fetches(p))
	}
	at = run(is, at.Add(2*time.Minute), .5)
	if fetches(p) != 2 {
		t.Fatal("po kwadransie pytamy ponownie", fetches(p))
	}
	is.CalendarResult(nil, errors.New("network"))
	if !is.calErr || len(is.cal) == 0 {
		t.Fatal("błąd zostawia poprzednie wydarzenia", is.calErr, len(is.cal))
	}
	at = run(is, at.Add(time.Minute), .5)
	if fetches(p) != 2 {
		t.Fatal("po błędzie czekamy, nie pytamy od razu", fetches(p))
	}
	at = run(is, at.Add(2*time.Minute), .5)
	if fetches(p) != 3 {
		t.Fatal("po kilku minutach ponawiamy", fetches(p))
	}
	is.CalendarResult(calEvents(at), nil)
	if is.calErr {
		t.Fatal("sukces czyści błąd")
	}
	is.Mouse(0, 20)
	is.openPage(pgCal)
	run(is, at, 1)
	frame(is, 1.5)
}

// Link do kalendarza nie wychodzi poza ustawienia: nie ma go w komunikatach strony.
func TestCalendarLinkNotShown(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.setCalURL("https://calendar.example.com/private/secret-token/basic.ics")
	is.CalendarResult(nil, errors.New("calendar server answered 404 Not Found"))
	is.Mouse(0, 20)
	is.openPage(pgCal)
	run(is, at, 1)
	frame(is, 1.5)
	var texts []string
	for _, g := range NewSetWin(is).sections()[secCalendar].groups {
		texts = append(texts, g.title, g.note)
		for _, r := range g.rows {
			texts = append(texts, r.title, r.desc, r.val)
		}
	}
	all := strings.Join(texts, "|")
	if strings.Contains(all, "secret-token") || strings.Contains(all, "/private/") || strings.Contains(all, "https://") || !strings.Contains(all, "calendar.example.com") {
		t.Fatal("w ustawieniach widać tylko serwer", all)
	}
}
