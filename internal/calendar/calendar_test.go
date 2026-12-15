package calendar

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var utc = time.UTC

func day(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, utc) }

// ics składa kalendarz z samych wierszy wydarzeń, każde w osobnym VEVENT.
func ics(events ...string) []byte {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n")
	for _, e := range events {
		b.WriteString("BEGIN:VEVENT\r\n" + strings.ReplaceAll(e, "\n", "\r\n") + "\r\nEND:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return []byte(b.String())
}

func starts(evs []Event) string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Start.UTC().Format("01-02T15:04"))
	}
	return strings.Join(out, " ")
}

var jan, year = day(2026, 1, 1, 0, 0), day(2027, 1, 1, 0, 0)

func TestParseBasics(t *testing.T) {
	data := ics(
		"UID:a\nSUMMARY:Standup\nLOCATION:Room 4\\, second floor\nDTSTART:20260105T090000Z\nDTEND:20260105T093000Z",
		"UID:b\nSUMMARY:Holiday\nDTSTART;VALUE=DATE:20260106",
		"UID:c\nSUMMARY:Warsaw call\nDTSTART;TZID=Europe/Warsaw:20260107T100000",
		"UID:d\nSUMMARY:Outlook call\nDTSTART;TZID=\"W. Europe Standard Time\":20260108T100000",
		"UID:e\nSUMMARY:Cancelled\nSTATUS:CANCELLED\nDTSTART:20260109T090000Z",
		"UID:f\nSUMMARY:Far away\nDTSTART:20260301T090000Z",
		"UID:g\nSUMMARY:Very long\n  title\nDTSTART:20260110T090000Z\nBEGIN:VALARM\nSUMMARY:alarm text\nEND:VALARM",
	)
	evs := Parse(data, utc, jan, jan.AddDate(0, 1, 0))
	if got := starts(evs); got != "01-05T09:00 01-06T00:00 01-07T09:00 01-08T09:00 01-10T09:00" {
		t.Fatal("wydarzenia", got)
	}
	if evs[0].Title != "Standup" || evs[0].Location != "Room 4, second floor" || evs[0].End != day(2026, 1, 5, 9, 30) {
		t.Fatal("pola", evs[0])
	}
	if !evs[1].AllDay || evs[1].End != day(2026, 1, 7, 0, 0) {
		t.Fatal("całodniowe trwa dobę", evs[1])
	}
	if evs[4].Title != "Very long title" {
		t.Fatal("złożona linia i alarm wewnątrz wydarzenia", evs[4].Title)
	}
}

func TestParseDurationAndOngoing(t *testing.T) {
	data := ics(
		"UID:a\nSUMMARY:Short\nDTSTART:20260105T080000Z\nDURATION:PT90M",
		"UID:b\nSUMMARY:Over\nDTSTART:20260105T060000Z\nDTEND:20260105T070000Z",
		"UID:c\nSUMMARY:Trip\nDTSTART;VALUE=DATE:20260110\nDTEND;VALUE=DATE:20260113",
	)
	evs := Parse(data, utc, day(2026, 1, 5, 9, 0), day(2026, 1, 20, 0, 0))
	if got := starts(evs); got != "01-05T08:00 01-10T00:00" {
		t.Fatal("trwające wydarzenie zostaje, zakończone znika", got)
	}
	if evs[0].End != day(2026, 1, 5, 9, 30) || evs[1].End != day(2026, 1, 13, 0, 0) {
		t.Fatal("czas trwania", evs[0].End, evs[1].End)
	}
}

// Godzina cyklu zostaje ta sama na zegarze Warszawy, także po zmianie czasu 29 marca 2026.
func TestRecurringKeepsLocalTimeAcrossDST(t *testing.T) {
	data := ics("UID:w\nSUMMARY:Sync\nDTSTART;TZID=Europe/Warsaw:20260323T090000\nDTEND;TZID=Europe/Warsaw:20260323T094500\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=6")
	evs := Parse(data, utc, jan, year)
	if got := starts(evs); got != "03-23T08:00 03-25T08:00 03-30T07:00 04-01T07:00 04-06T07:00 04-08T07:00" {
		t.Fatal("cykl przez zmianę czasu", got)
	}
	if evs[2].End.Sub(evs[2].Start) != 45*time.Minute {
		t.Fatal("długość", evs[2].End.Sub(evs[2].Start))
	}
}

func TestRecurringExceptions(t *testing.T) {
	data := ics(
		"UID:d\nSUMMARY:Daily\nDTSTART:20260105T090000Z\nRRULE:FREQ=DAILY;COUNT=5\nEXDATE:20260106T090000Z",
		"UID:d\nSUMMARY:Moved\nRECURRENCE-ID:20260107T090000Z\nDTSTART:20260107T140000Z",
	)
	evs := Parse(data, utc, jan, year)
	if got := starts(evs); got != "01-05T09:00 01-07T14:00 01-08T09:00 01-09T09:00" {
		t.Fatal("wyjątki cyklu", got)
	}
	if evs[1].Title != "Moved" {
		t.Fatal("przeniesione wystąpienie", evs[1].Title)
	}
}

func TestRecurrenceRules(t *testing.T) {
	cases := []struct{ name, lines, want string }{
		{"drugi wtorek", "DTSTART:20260113T100000Z\nRRULE:FREQ=MONTHLY;BYDAY=2TU;COUNT=3", "01-13T10:00 02-10T10:00 03-10T10:00"},
		{"ostatni piątek", "DTSTART:20260130T080000Z\nRRULE:FREQ=MONTHLY;BYDAY=-1FR;COUNT=3", "01-30T08:00 02-27T08:00 03-27T08:00"},
		{"31. dnia miesiąca", "DTSTART:20260131T120000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=31;COUNT=3", "01-31T12:00 03-31T12:00 05-31T12:00"},
		{"do daty", "DTSTART:20260105T090000Z\nRRULE:FREQ=DAILY;UNTIL=20260107T090000Z", "01-05T09:00 01-06T09:00 01-07T09:00"},
		{"co dwa tygodnie", "DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=3", "01-05T09:00 01-19T09:00 02-02T09:00"},
	}
	for _, c := range cases {
		evs := Parse(ics("UID:x\nSUMMARY:x\n"+c.lines), utc, jan, year)
		if got := starts(evs); got != c.want {
			t.Errorf("%s: %s, chciano %s", c.name, got, c.want)
		}
	}
	leap := Parse(ics("UID:y\nSUMMARY:y\nDTSTART:20240229T120000Z\nRRULE:FREQ=YEARLY;COUNT=3"), utc, day(2024, 1, 1, 0, 0), day(2040, 1, 1, 0, 0))
	if len(leap) != 3 || leap[1].Start.Year() != 2028 || leap[2].Start.Year() != 2032 {
		t.Error("29 lutego tylko w latach przestępnych", starts(leap))
	}
	// wystąpienia sprzed okresu liczą się do COUNT
	evs := Parse(ics("UID:z\nSUMMARY:z\nDTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3"), utc, day(2026, 1, 3, 0, 0), year)
	if got := starts(evs); got != "01-03T09:00" {
		t.Error("COUNT liczy od początku cyklu", got)
	}
}

func TestParseIsRobust(t *testing.T) {
	for _, in := range []string{"", "not a calendar", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART:garbage\r\nEND:VEVENT\r\nEND:VCALENDAR", "BEGIN:VEVENT\r\nRRULE:FREQ=NEVER\r\nDTSTART:20260105T090000Z"} {
		Parse([]byte(in), nil, jan, year) // nie wolno się wywrócić
	}
	evs := Parse(ics("UID:x\nSUMMARY:x\nDTSTART:20260105T090000Z\nRRULE:FREQ=DAILY"), utc, jan, day(2100, 1, 1, 0, 0))
	if len(evs) > maxEvents {
		t.Error("cykl bez końca ma limit", len(evs))
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"https://calendar.example.com/a.ics":    "https://calendar.example.com/a.ics",
		"  webcal://calendar.example.com/a.ics": "https://calendar.example.com/a.ics",
		"WEBCAL://Calendar.example.com/A.ics":   "https://Calendar.example.com/A.ics",
	} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "http://example.com/a.ics", "ftp://example.com/a", "example.com/a.ics", "https://"} {
		if _, err := Normalize(in); err == nil {
			t.Errorf("%q powinno być odrzucone", in)
		}
	}
	if h := Host("webcal://calendar.example.com/private/secret/basic.ics"); h != "calendar.example.com" {
		t.Error("host", h)
	}
	if Host("nonsense") != "" {
		t.Error("host z błędnego adresu")
	}
}

func TestFetch(t *testing.T) {
	body := string(ics("UID:a\nSUMMARY:Standup\nDTSTART:20260105T090000Z"))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/ok/"):
			w.Write([]byte(body))
		case strings.HasPrefix(r.URL.Path, "/text/"):
			w.Write([]byte("hello"))
		default:
			http.Error(w, "nope", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := &Client{web: srv.Client()}
	evs, err := c.Fetch(srv.URL+"/ok/secret-token/cal.ics", utc, jan, year)
	if err != nil || len(evs) != 1 || evs[0].Title != "Standup" {
		t.Fatal("pobranie", evs, err)
	}
	for _, p := range []string{"/text/secret-token", "/missing/secret-token"} {
		if _, err := c.Fetch(srv.URL+p, utc, jan, year); err == nil || strings.Contains(err.Error(), "secret-token") {
			t.Fatal("błąd bez adresu", p, err)
		}
	}
	srv.Close()
	if _, err := c.Fetch(srv.URL+"/ok/secret-token/cal.ics", utc, jan, year); err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatal("błąd sieci nie zawiera tajnego adresu", err)
	}
	if _, err := c.Fetch("http://example.com/a.ics", utc, jan, year); err == nil {
		t.Fatal("http odrzucone")
	}
}
