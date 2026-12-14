package widget

// Napisy do muzyki: zsynchronizowany tekst piosenki z LRCLIB (lrclib.net) w kolumnie obok sterowania.
// Po włączeniu napisów program wysyła do LRCLIB tylko tytuł, wykonawcę i długość utworu.

import (
	"sort"
	"strings"

	"wyspa/internal/gfx"
	"wyspa/internal/lyrics"
)

const (
	lyrW      = 280 // szerokość kolumny z tekstem
	lyrTop    = 14  // górna i dolna krawędź kolumny w układzie strony muzyki: środek na wysokości
	lyrBottom = 164 // środka okładki i sterowania (89)
	lyrX      = pageW + 18
	lyrTextW  = lyrW - 18 - 28
	lyrSize   = 15  // wielkość liter
	lyrLineH  = 20  // odstęp wierszy w jednej linijce tekstu
	lyrGap    = 10  // odstęp między linijkami tekstu
	lyrLead   = 250 // linijka zapala się odrobinę przed czasem (ms)
	lyrDelay  = 600 // tytuł i wykonawca zmieniają się osobno: czekamy, aż oba będą nowe (ms)
	lyrRetry  = 60000
	lyrCached = 40
)

// lyricsState: napisy bieżącego utworu na wyspie.
type lyricsState struct {
	key    string // utwór, którego dotyczą
	want   string // ostatni utwór z odtwarzacza i od kiedy gra (setMedia)
	wantAt int64
	state  string // load, ok, none, error
	res    *lyrics.Result
	wrap   [][]string // linijki podzielone na wiersze kolumny
	retry  int64
	cache  map[string]*lyrics.Result // nil = tekstu nie ma
	y      spring                    // przewinięcie kolumny (px)
	snap   bool                      // nowy tekst: ustaw kolumnę od razu, bez przewijania
	line   string                    // linijka na zwiniętej wyspie i od kiedy ją widać
	lineAt int64
}

// lyricsShown: strona muzyki ma kolumnę z napisami.
func (is *Island) lyricsShown() bool { return is.Cfg.Lyrics && is.media != nil }

func lyricsKey(m *Media) string {
	if m == nil || strings.TrimSpace(m.Title) == "" || m.Title == m.AppName {
		return ""
	}
	return strings.TrimSpace(m.Title) + "\x00" + strings.TrimSpace(m.Artist)
}

// tickLyrics pyta o tekst, gdy przy włączonych napisach zmienił się utwór. Tekst jest potrzebny
// i na stronie muzyki, i na zwiniętej wyspie, która przy napisach pokazuje bieżącą linijkę.
func (is *Island) tickLyrics() {
	l := &is.lyr
	if !is.lyricsShown() {
		return
	}
	k := lyricsKey(is.media)
	if k == l.key {
		if l.state == "error" && is.Now >= l.retry {
			is.askLyrics()
		}
		return
	}
	if k == "" {
		l.key, l.state, l.res, l.wrap = "", "none", nil, nil
		return
	}
	if r, ok := l.cache[k]; ok {
		l.key = k
		is.setLyrics(r)
		return
	}
	if l.state != "load" {
		l.state, l.res, l.wrap = "load", nil, nil // stary tekst znika od razu
	}
	if k != l.want || is.Now-l.wantAt >= lyrDelay {
		l.key = k
		is.askLyrics()
	}
}

func (is *Island) askLyrics() {
	m, l := is.media, &is.lyr
	l.state, l.res, l.wrap, l.retry = "load", nil, nil, is.Now+lyrRetry
	is.p.Lyrics(lyrics.Query{Key: l.key, Title: strings.TrimSpace(m.Title), Artist: strings.TrimSpace(m.Artist), Album: strings.TrimSpace(m.Album), Dur: m.Dur})
}

// lyricsResult: odpowiedź LRCLIB; r == nil bez błędu = tekstu nie ma.
func (is *Island) LyricsResult(key string, r *lyrics.Result, err error) {
	l := &is.lyr
	if err == nil {
		if l.cache == nil || len(l.cache) >= lyrCached {
			l.cache = map[string]*lyrics.Result{}
		}
		l.cache[key] = r
	}
	if key != l.key {
		return
	}
	if err != nil {
		l.state, l.retry = "error", is.Now+lyrRetry
		return
	}
	is.setLyrics(r)
}

func (is *Island) setLyrics(r *lyrics.Result) {
	l := &is.lyr
	l.res, l.wrap, l.snap = r, nil, true
	l.state = "ok"
	if r == nil || len(r.Lines) == 0 && !r.Instrumental {
		l.state, l.res = "none", nil
	}
}

// lyricsWrap dzieli linijki na wiersze kolumny (raz na utwór).
func (is *Island) lyricsWrap() [][]string {
	l := &is.lyr
	if l.wrap == nil && l.res != nil {
		l.wrap = make([][]string, len(l.res.Lines))
		for i, ln := range l.res.Lines {
			l.wrap[i] = gfx.Wrap(ln.Text, lyrSize, gfx.Heavy, lyrTextW, 4)
			if len(l.wrap[i]) == 0 {
				l.wrap[i] = []string{""}
			}
		}
	}
	return l.wrap
}

// lyricsTarget: przewinięcie, przy którym bieżąca linijka stoi trochę powyżej środka kolumny.
func (is *Island) lyricsTarget() float32 {
	l, m := &is.lyr, is.media
	w := is.lyricsWrap()
	if l.res == nil || len(w) == 0 || m == nil {
		return 0
	}
	total := float32(0)
	tops := make([]float32, len(w))
	for i, ls := range w {
		tops[i] = total
		total += float32(len(ls))*lyrLineH + lyrGap
	}
	colH := float32(lyrBottom - lyrTop)
	timed := m.Dur > 0 && !m.NoTime
	if !l.res.Synced { // tekst bez czasów: przewijamy równo z postępem utworu
		if !timed || total <= colH {
			return 0
		}
		return (total - colH + 40) * gfx.Clamp01(float32(m.pos(is.Now))/float32(m.Dur))
	}
	cur := 0
	if timed {
		cur = max(lyricsCur(l.res.Lines, m.pos(is.Now)), 0)
	}
	return tops[cur] + float32(len(w[cur]))*lyrLineH/2 - colH*.42
}

// lyricNow: bieżąca linijka tekstu z czasami dla zwiniętej wyspy. ok = false przed pierwszą linijką
// i gdy nie ma tekstu z czasami: wtedy zwinięta wyspa wygląda tak jak bez napisów.
func (is *Island) lyricNow() (string, bool) {
	l, m := &is.lyr, is.media
	if !is.Cfg.Lyrics || m == nil || l.state != "ok" || l.res == nil || !l.res.Synced || l.key != lyricsKey(m) || m.Dur <= 0 || m.NoTime {
		return "", false
	}
	i := lyricsCur(l.res.Lines, m.pos(is.Now))
	if i < 0 {
		return "", false
	}
	return l.res.Lines[i].Text, true
}

func (is *Island) stepLyrics(dt float32) {
	l := &is.lyr
	if t, ok := is.lyricNow(); ok && t != l.line { // nowa linijka na zwiniętej wyspie wjeżdża łagodnie
		l.line, l.lineAt = t, is.Now
	}
	if !is.lyricsShown() || is.Key != (ViewKey{VPage, PgMedia}) {
		return
	}
	l.y.To = is.lyricsTarget()
	if l.snap {
		l.y.v, l.y.vel, l.snap = l.y.To, 0, false
	}
	l.y.step(dt, 120, 22)
}

// drawLyrics rysuje kolumnę z tekstem po prawej stronie strony muzyki.
func (is *Island) drawLyrics(c *gfx.Canvas) {
	l, m := &is.lyr, is.media
	c.Rect(pageW, 30, 1, 118, 0, White, .2) // delikatna kreska między muzyką a tekstem, na środku wysokości
	cx, cy := float32(pageW+lyrW/2-5), float32(lyrTop+lyrBottom)/2
	msg := ""
	switch {
	case l.state == "load" || l.state == "" && lyricsKey(m) != "":
		msg = Tr("Looking for lyrics…")
	case l.state == "error":
		msg = Tr("Couldn't load lyrics. Check your internet connection.")
	case l.state == "none" || l.res == nil:
		msg = Tr("No lyrics for this song")
	case l.res.Instrumental && len(l.res.Lines) == 0:
		msg = Tr("Instrumental, no lyrics")
	}
	if msg != "" {
		ls := gfx.Wrap(msg, 13, gfx.Reg, lyrTextW, 3)
		for i, s := range ls {
			c.Text(cx, cy+4-float32(len(ls)-1)*9+float32(i)*18, s, 13, gfx.Reg, .5, gray, 1)
		}
		return
	}
	w := is.lyricsWrap()
	cur, timed := -2, m.Dur > 0 && !m.NoTime
	if l.res.Synced && timed {
		cur = lyricsCur(l.res.Lines, m.pos(is.Now))
	}
	seek := l.res.Synced && timed && m.CanSeek
	y := float32(lyrTop) - l.y.v
	for i, ls := range w {
		h := float32(len(ls)) * lyrLineH
		if y+h >= lyrTop-lyrLineH && y <= lyrBottom+lyrLineH {
			al := float32(.36)
			switch {
			case i == cur:
				al = 1
			case !l.res.Synced:
				al = .8
			case i < cur:
				al = .26
			}
			// linijkę widoczną choć w połowie można kliknąć: utwór przewija się do niej
			top, bot := max(y-2, lyrTop), min(y+h+2, lyrBottom)
			if seek && y+h/2 > lyrTop && y+h/2 < lyrBottom && is.zone(lyrX-8, top, lyrTextW+16, bot-top, "lyric", i) && i != cur {
				al = max(al, .6)
			}
			for j, s := range ls {
				b := y + float32(j)*lyrLineH + 15 // linia bazowa
				// wiersze przy brzegach kolumny gasną, żeby tekst nie urywał się ostro
				f := gfx.Clamp01((b-lyrTop-4)/22) * gfx.Clamp01((lyrBottom-b+2)/22)
				if f > 0 {
					c.Text(lyrX, b, s, lyrSize, gfx.Heavy, 0, White, al*f)
				}
			}
		}
		y += h + lyrGap
	}
}

// lyricsCur: numer linijki, którą właśnie słychać (-1 = jeszcze przed pierwszą).
func lyricsCur(lines []lyrics.Line, pos int64) int {
	return sort.Search(len(lines), func(i int) bool { return lines[i].At > pos+lyrLead }) - 1
}
