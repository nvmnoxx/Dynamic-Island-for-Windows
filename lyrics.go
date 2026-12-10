package main

// Napisy do muzyki: zsynchronizowany tekst piosenki z LRCLIB (lrclib.net) w kolumnie obok sterowania.
// Po włączeniu napisów program wysyła do LRCLIB tylko tytuł, wykonawcę i długość utworu.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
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

// lyricLine: linijka tekstu; At to czas od początku utworu w ms.
type lyricLine struct {
	At   int64
	Text string
}

// lyricsResult: znaleziony tekst. Synced = linijki mają czasy; Instrumental = utwór bez słów.
type lyricsResult struct {
	Lines        []lyricLine
	Synced       bool
	Instrumental bool
}

// lyricsQuery: o jaki utwór pytamy.
type lyricsQuery struct {
	Key, Title, Artist, Album string
	Dur                       int64 // ms; 0 = nieznana
}

// lyricsState: napisy bieżącego utworu na wyspie.
type lyricsState struct {
	key    string // utwór, którego dotyczą
	want   string // ostatni utwór z odtwarzacza i od kiedy gra (setMedia)
	wantAt int64
	state  string // load, ok, none, error
	res    *lyricsResult
	wrap   [][]string // linijki podzielone na wiersze kolumny
	retry  int64
	cache  map[string]*lyricsResult // nil = tekstu nie ma
	y      spring                   // przewinięcie kolumny (px)
	snap   bool                     // nowy tekst: ustaw kolumnę od razu, bez przewijania
	line   string                   // linijka na zwiniętej wyspie i od kiedy ją widać
	lineAt int64
}

// lyricsShown: strona muzyki ma kolumnę z napisami.
func (is *island) lyricsShown() bool { return is.cfg.Lyrics && is.media != nil }

func lyricsKey(m *media) string {
	if m == nil || strings.TrimSpace(m.Title) == "" || m.Title == m.AppName {
		return ""
	}
	return strings.TrimSpace(m.Title) + "\x00" + strings.TrimSpace(m.Artist)
}

// tickLyrics pyta o tekst, gdy przy włączonych napisach zmienił się utwór. Tekst jest potrzebny
// i na stronie muzyki, i na zwiniętej wyspie, która przy napisach pokazuje bieżącą linijkę.
func (is *island) tickLyrics() {
	l := &is.lyr
	if !is.lyricsShown() {
		return
	}
	k := lyricsKey(is.media)
	if k == l.key {
		if l.state == "error" && is.now >= l.retry {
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
	if k != l.want || is.now-l.wantAt >= lyrDelay {
		l.key = k
		is.askLyrics()
	}
}

func (is *island) askLyrics() {
	m, l := is.media, &is.lyr
	l.state, l.res, l.wrap, l.retry = "load", nil, nil, is.now+lyrRetry
	is.p.Lyrics(lyricsQuery{Key: l.key, Title: strings.TrimSpace(m.Title), Artist: strings.TrimSpace(m.Artist), Album: strings.TrimSpace(m.Album), Dur: m.Dur})
}

// lyricsResult: odpowiedź LRCLIB; r == nil bez błędu = tekstu nie ma.
func (is *island) lyricsResult(key string, r *lyricsResult, err error) {
	l := &is.lyr
	if err == nil {
		if l.cache == nil || len(l.cache) >= lyrCached {
			l.cache = map[string]*lyricsResult{}
		}
		l.cache[key] = r
	}
	if key != l.key {
		return
	}
	if err != nil {
		l.state, l.retry = "error", is.now+lyrRetry
		return
	}
	is.setLyrics(r)
}

func (is *island) setLyrics(r *lyricsResult) {
	l := &is.lyr
	l.res, l.wrap, l.snap = r, nil, true
	l.state = "ok"
	if r == nil || len(r.Lines) == 0 && !r.Instrumental {
		l.state, l.res = "none", nil
	}
}

// lyricsCur: numer linijki, którą właśnie słychać (-1 = jeszcze przed pierwszą).
func lyricsCur(lines []lyricLine, pos int64) int {
	return sort.Search(len(lines), func(i int) bool { return lines[i].At > pos+lyrLead }) - 1
}

// lyricsWrap dzieli linijki na wiersze kolumny (raz na utwór).
func (is *island) lyricsWrap() [][]string {
	l := &is.lyr
	if l.wrap == nil && l.res != nil {
		l.wrap = make([][]string, len(l.res.Lines))
		for i, ln := range l.res.Lines {
			l.wrap[i] = wrap(ln.Text, lyrSize, heavy, lyrTextW, 4)
			if len(l.wrap[i]) == 0 {
				l.wrap[i] = []string{""}
			}
		}
	}
	return l.wrap
}

// lyricsTarget: przewinięcie, przy którym bieżąca linijka stoi trochę powyżej środka kolumny.
func (is *island) lyricsTarget() float32 {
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
		return (total - colH + 40) * clamp01(float32(m.pos(is.now))/float32(m.Dur))
	}
	cur := 0
	if timed {
		cur = max(lyricsCur(l.res.Lines, m.pos(is.now)), 0)
	}
	return tops[cur] + float32(len(w[cur]))*lyrLineH/2 - colH*.42
}

// lyricNow: bieżąca linijka tekstu z czasami dla zwiniętej wyspy. ok = false przed pierwszą linijką
// i gdy nie ma tekstu z czasami: wtedy zwinięta wyspa wygląda tak jak bez napisów.
func (is *island) lyricNow() (string, bool) {
	l, m := &is.lyr, is.media
	if !is.cfg.Lyrics || m == nil || l.state != "ok" || l.res == nil || !l.res.Synced || l.key != lyricsKey(m) || m.Dur <= 0 || m.NoTime {
		return "", false
	}
	i := lyricsCur(l.res.Lines, m.pos(is.now))
	if i < 0 {
		return "", false
	}
	return l.res.Lines[i].Text, true
}

func (is *island) stepLyrics(dt float32) {
	l := &is.lyr
	if t, ok := is.lyricNow(); ok && t != l.line { // nowa linijka na zwiniętej wyspie wjeżdża łagodnie
		l.line, l.lineAt = t, is.now
	}
	if !is.lyricsShown() || is.key != (viewKey{vPage, pgMedia}) {
		return
	}
	l.y.to = is.lyricsTarget()
	if l.snap {
		l.y.v, l.y.vel, l.snap = l.y.to, 0, false
	}
	l.y.step(dt, 120, 22)
}

// drawLyrics rysuje kolumnę z tekstem po prawej stronie strony muzyki.
func (is *island) drawLyrics(c *canvas) {
	l, m := &is.lyr, is.media
	c.rect(pageW, 30, 1, 118, 0, white, .2) // delikatna kreska między muzyką a tekstem, na środku wysokości
	cx, cy := float32(pageW+lyrW/2-5), float32(lyrTop+lyrBottom)/2
	msg := ""
	switch {
	case l.state == "load" || l.state == "" && lyricsKey(m) != "":
		msg = tr("Looking for lyrics…")
	case l.state == "error":
		msg = tr("Couldn't load lyrics. Check your internet connection.")
	case l.state == "none" || l.res == nil:
		msg = tr("No lyrics for this song")
	case l.res.Instrumental && len(l.res.Lines) == 0:
		msg = tr("Instrumental, no lyrics")
	}
	if msg != "" {
		ls := wrap(msg, 13, reg, lyrTextW, 3)
		for i, s := range ls {
			c.text(cx, cy+4-float32(len(ls)-1)*9+float32(i)*18, s, 13, reg, .5, gray, 1)
		}
		return
	}
	w := is.lyricsWrap()
	cur, timed := -2, m.Dur > 0 && !m.NoTime
	if l.res.Synced && timed {
		cur = lyricsCur(l.res.Lines, m.pos(is.now))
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
				f := clamp01((b-lyrTop-4)/22) * clamp01((lyrBottom-b+2)/22)
				if f > 0 {
					c.text(lyrX, b, s, lyrSize, heavy, 0, white, al*f)
				}
			}
		}
		y += h + lyrGap
	}
}

// --- LRCLIB ---

type lyricsClient struct {
	api string // adres API, np. https://lrclib.net/api
	web *http.Client
}

func newLyricsClient() *lyricsClient {
	return &lyricsClient{api: "https://lrclib.net/api", web: &http.Client{Timeout: 15 * time.Second, CheckRedirect: httpsOnly}}
}

// lrcHit: jeden wynik wyszukiwania LRCLIB.
type lrcHit struct {
	Track        string  `json:"trackName"`
	Artist       string  `json:"artistName"`
	Album        string  `json:"albumName"`
	Dur          float64 `json:"duration"` // sekundy
	Instrumental bool    `json:"instrumental"`
	Plain        string  `json:"plainLyrics"`
	Synced       string  `json:"syncedLyrics"`
}

// find szuka tekstu utworu; nil bez błędu = LRCLIB go nie ma.
// Najpierw dokładny tytuł i wykonawca, potem uproszczone (bez „- Remastered”, „(feat. …)”, drugiego wykonawcy).
func (lc *lyricsClient) find(q lyricsQuery) (*lyricsResult, error) {
	tried := map[string]bool{}
	for _, v := range [][2]string{{q.Title, q.Artist}, {cleanTitle(q.Title), firstArtist(q.Artist)}, {cleanTitle(q.Title), ""}} {
		if v[0] == "" || tried[v[0]+"\x00"+v[1]] {
			continue
		}
		tried[v[0]+"\x00"+v[1]] = true
		hits, err := lc.search(v[0], v[1])
		if err != nil {
			return nil, err
		}
		if h := bestHit(hits, q, v[1] == ""); h != nil {
			return h.result(), nil
		}
	}
	return nil, nil
}

func (lc *lyricsClient) search(title, artist string) ([]lrcHit, error) {
	v := url.Values{"track_name": {title}}
	if artist != "" {
		v.Set("artist_name", artist)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", lc.api+"/search?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// LRCLIB prosi, żeby program przedstawiał się nazwą i adresem projektu
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+appVersion+" (https://github.com/"+updRepo+")")
	r, err := lc.web.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // bez adresu: w nim jest tytuł utworu, a ten nie trafia do dziennika
			err = ue.Err
		}
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, nil
	}
	if r.StatusCode != 200 {
		return nil, errors.New("lrclib: " + r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var hits []lrcHit
	if err := json.Unmarshal(b, &hits); err != nil {
		return nil, fmt.Errorf("lrclib: %v", err)
	}
	return hits, nil
}

// bestHit wybiera wynik o tej samej długości (±3 s), najlepiej z czasami linijek.
// loose: szukano bez wykonawcy, więc wykonawca musi się zgadzać choć częściowo.
func bestHit(hits []lrcHit, q lyricsQuery, loose bool) *lrcHit {
	var best *lrcHit
	bestScore := 0
	for i := range hits {
		h := &hits[i]
		if q.Dur > 0 && h.Dur > 0 && math.Abs(h.Dur-float64(q.Dur)/1000) > 3 {
			continue
		}
		if loose && q.Artist != "" && !strings.Contains(fold(h.Artist), fold(firstArtist(q.Artist))) {
			continue
		}
		score := 0
		switch {
		case strings.TrimSpace(h.Synced) != "":
			score = 30
		case strings.TrimSpace(h.Plain) != "":
			score = 20
		case h.Instrumental:
			score = 10
		default:
			continue
		}
		if fold(h.Track) == fold(q.Title) {
			score += 4
		}
		if fold(h.Artist) == fold(q.Artist) {
			score += 2
		}
		if q.Album != "" && fold(h.Album) == fold(q.Album) {
			score++
		}
		if score > bestScore {
			best, bestScore = h, score
		}
	}
	return best
}

func (h *lrcHit) result() *lyricsResult {
	if s := strings.TrimSpace(h.Synced); s != "" {
		if l := parseLRC(s); len(l) > 0 {
			return &lyricsResult{Lines: l, Synced: true}
		}
	}
	if s := strings.TrimSpace(h.Plain); s != "" {
		var l []lyricLine
		for _, t := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
			if t = strings.TrimSpace(t); t != "" {
				l = append(l, lyricLine{Text: t})
			}
		}
		return &lyricsResult{Lines: l}
	}
	return &lyricsResult{Instrumental: true}
}

// parseLRC czyta tekst w formacie LRC: „[01:23.45] słowa”, także kilka czasów przed jedną linijką.
// Pusta linijka to przerwa w śpiewie (♪).
func parseLRC(s string) []lyricLine {
	var out []lyricLine
	offset := int64(0)
	for _, row := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		row = strings.TrimSpace(row)
		var times []int64
		for strings.HasPrefix(row, "[") {
			end := strings.Index(row, "]")
			if end < 0 {
				break
			}
			tag := row[1:end]
			row = strings.TrimSpace(row[end+1:])
			if v, ok := strings.CutPrefix(tag, "offset:"); ok {
				offset, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
				continue
			}
			if t, ok := lrcTime(tag); ok {
				times = append(times, t)
			}
		}
		if row == "" {
			row = "♪"
		}
		for _, t := range times {
			out = append(out, lyricLine{At: max(t-offset, 0), Text: row})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	// „♪” na samym końcu nic nie wnosi
	for len(out) > 0 && out[len(out)-1].Text == "♪" {
		out = out[:len(out)-1]
	}
	return out
}

// lrcTime zamienia „mm:ss.xx” (albo „mm:ss”, „mm:ss:xx”) na milisekundy.
func lrcTime(tag string) (int64, bool) {
	mm, rest, ok := strings.Cut(tag, ":")
	if !ok {
		return 0, false
	}
	m, err := strconv.Atoi(mm)
	if err != nil || m < 0 {
		return 0, false
	}
	rest = strings.Replace(rest, ":", ".", 1)
	sec, err := strconv.ParseFloat(rest, 64)
	if err != nil || sec < 0 || sec >= 60 {
		return 0, false
	}
	return int64(m)*60000 + int64(math.Round(sec*1000)), true
}

// cleanTitle usuwa z tytułu dopiski wydania: „- Remastered 2011”, „(feat. X)”, „[Live]”.
func cleanTitle(s string) string {
	if i := strings.Index(s, " - "); i > 0 {
		s = s[:i]
	}
	for _, p := range [][2]string{{"(", ")"}, {"[", "]"}} {
		for {
			i := strings.Index(s, p[0])
			j := strings.Index(s, p[1])
			if i < 0 || j < i {
				break
			}
			s = s[:i] + s[j+1:]
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

// firstArtist: pierwszy wykonawca z „A, B”, „A & B”, „A feat. B”.
func firstArtist(s string) string {
	l := strings.ToLower(s)
	cut := len(s)
	for _, sep := range []string{", ", " & ", " feat. ", " feat ", " ft. ", " x ", "; ", " / "} {
		if i := strings.Index(l, sep); i > 0 && i < cut {
			cut = i
		}
	}
	return strings.TrimSpace(s[:cut])
}
