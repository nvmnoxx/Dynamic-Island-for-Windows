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
		ev, err := calClient.Fetch(url, time.Local, now.Add(-24*time.Hour), now.AddDate(0, 0, 8))
		if err != nil {
			winapi.Logf("calendar: %v", err)
		}
		a.post(func(is *widget.Island) { is.CalendarResult(ev, err) })
	}()
}
