package lyrics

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

	"wyspa/internal/httpx"
	"wyspa/internal/textutil"
	"wyspa/internal/version"
)

// lyricLine: linijka tekstu; At to czas od początku utworu w ms.
type Line struct {
	At   int64
	Text string
}

// lyricsResult: znaleziony tekst. Synced = linijki mają czasy; Instrumental = utwór bez słów.
type Result struct {
	Lines        []Line
	Synced       bool
	Instrumental bool
}

// lyricsQuery: o jaki utwór pytamy.
type Query struct {
	Key, Title, Artist, Album string
	Dur                       int64 // ms; 0 = nieznana
}

// --- LRCLIB ---

type Client struct {
	Api string // adres API, np. https://lrclib.net/api
	Web *http.Client
}

func NewClient() *Client {
	return &Client{Api: "https://lrclib.net/api", Web: &http.Client{Timeout: 15 * time.Second, CheckRedirect: httpx.HttpsOnly}}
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
func (lc *Client) Find(q Query) (*Result, error) {
	tried := map[string]bool{}
	for _, v := range [][2]string{{q.Title, q.Artist}, {CleanTitle(q.Title), FirstArtist(q.Artist)}, {CleanTitle(q.Title), ""}} {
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

func (lc *Client) search(title, artist string) ([]lrcHit, error) {
	v := url.Values{"track_name": {title}}
	if artist != "" {
		v.Set("artist_name", artist)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", lc.Api+"/search?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// LRCLIB prosi, żeby program przedstawiał się nazwą i adresem projektu
	req.Header.Set("User-Agent", "Dynamic-Island-for-Windows/"+version.App+" (https://github.com/"+version.Repo+")")
	r, err := lc.Web.Do(req)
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
func bestHit(hits []lrcHit, q Query, loose bool) *lrcHit {
	var best *lrcHit
	bestScore := 0
	for i := range hits {
		h := &hits[i]
		if q.Dur > 0 && h.Dur > 0 && math.Abs(h.Dur-float64(q.Dur)/1000) > 3 {
			continue
		}
		if loose && q.Artist != "" && !strings.Contains(textutil.Fold(h.Artist), textutil.Fold(FirstArtist(q.Artist))) {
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
		if textutil.Fold(h.Track) == textutil.Fold(q.Title) {
			score += 4
		}
		if textutil.Fold(h.Artist) == textutil.Fold(q.Artist) {
			score += 2
		}
		if q.Album != "" && textutil.Fold(h.Album) == textutil.Fold(q.Album) {
			score++
		}
		if score > bestScore {
			best, bestScore = h, score
		}
	}
	return best
}

func (h *lrcHit) result() *Result {
	if s := strings.TrimSpace(h.Synced); s != "" {
		if l := ParseLRC(s); len(l) > 0 {
			return &Result{Lines: l, Synced: true}
		}
	}
	if s := strings.TrimSpace(h.Plain); s != "" {
		var l []Line
		for _, t := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
			if t = strings.TrimSpace(t); t != "" {
				l = append(l, Line{Text: t})
			}
		}
		return &Result{Lines: l}
	}
	return &Result{Instrumental: true}
}

// parseLRC czyta tekst w formacie LRC: „[01:23.45] słowa”, także kilka czasów przed jedną linijką.
// Pusta linijka to przerwa w śpiewie (♪).
func ParseLRC(s string) []Line {
	var out []Line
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
			if t, ok := LrcTime(tag); ok {
				times = append(times, t)
			}
		}
		if row == "" {
			row = "♪"
		}
		for _, t := range times {
			out = append(out, Line{At: max(t-offset, 0), Text: row})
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
func LrcTime(tag string) (int64, bool) {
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
func CleanTitle(s string) string {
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
func FirstArtist(s string) string {
	l := strings.ToLower(s)
	cut := len(s)
	for _, sep := range []string{", ", " & ", " feat. ", " feat ", " ft. ", " x ", "; ", " / "} {
		if i := strings.Index(l, sep); i > 0 && i < cut {
			cut = i
		}
	}
	return strings.TrimSpace(s[:cut])
}
