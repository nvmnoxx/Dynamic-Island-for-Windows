package windows

import "wyspa/internal/lyrics"
import "wyspa/internal/widget"
import "wyspa/internal/winapi"

// Napisy do muzyki po stronie Windows: zapytanie do LRCLIB w tle.

var lyrClient = lyrics.NewClient()

// Lyrics szuka tekstu piosenki w tle; do dziennika trafia tylko błąd, bez tytułu utworu.
func (a *app) Lyrics(q lyrics.Query) {
	go func() {
		r, err := lyrClient.Find(q)
		if err != nil {
			winapi.Logf("lyrics: %v", err)
		}
		a.post(func(is *widget.Island) { is.LyricsResult(q.Key, r, err) })
	}()
}
