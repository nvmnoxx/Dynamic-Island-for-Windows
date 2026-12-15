package windows

// Kalendarz po stronie Windows: pobranie pliku ICS w tle. Do dziennika trafia tylko błąd, nigdy adres,
// bo link do kalendarza bywa tajny.

import (
	"time"

	"wyspa/internal/calendar"
	"wyspa/internal/widget"
	"wyspa/internal/winapi"
)

var calClient = calendar.NewClient()

func (a *app) Calendar(url string) {
	go func() {
		now := time.Now()
		// od początku bieżącego miesiąca (siatka miesiąca i tydzień) do sześciu tygodni naprzód
		y, m, _ := now.Date()
		from := time.Date(y, m, 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, -7)
		ev, err := calClient.Fetch(url, time.Local, from, now.AddDate(0, 0, 42))
		if err != nil {
			winapi.Logf("calendar: %v", err)
		}
		a.post(func(is *widget.Island) { is.CalendarResult(ev, err) })
	}()
}
