package main

// Napisy do muzyki po stronie Windows: zapytanie do LRCLIB w tle.

var lyrClient = newLyricsClient()

// Lyrics szuka tekstu piosenki w tle; do dziennika trafia tylko błąd, bez tytułu utworu.
func (a *app) Lyrics(q lyricsQuery) {
	go func() {
		r, err := lyrClient.find(q)
		if err != nil {
			logf("lyrics: %v", err)
		}
		a.post(func(is *island) { is.lyricsResult(q.Key, r, err) })
	}()
}
