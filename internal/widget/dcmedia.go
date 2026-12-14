package widget

// Obrazki, GIF-y, naklejki i własne emotki z wiadomości Discorda w powiadomieniach. Discord podaje je przez
// lokalne RPC (NOTIFICATION_CREATE). Pobieramy je wyłącznie z serwerów Discorda, tylko dla wiadomości pokazanych
// na wyspie i tylko do pamięci (nic nie trafia na dysk). Adresy zawierają nazwy plików, więc nie trafiają do
// dziennika. Ustawienia → Discord → Obrazki, GIF-y i emotki wyłącza pobieranie.

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"wyspa/internal/gfx"
)

// MediaRef: obrazek z wiadomości.
type MediaRef struct {
	URL  string
	Kind string // mImage, mGIF, mGIFV, mSticker, mEmoji
	Name string // emotka: nazwa
	ID   string // emotka: numer
}

const (
	mImage   = "image"   // zdjęcie albo obrazek
	mGIF     = "gif"     // plik .gif (animowany)
	mGIFV    = "gifv"    // GIF z wyszukiwarki Discorda: Discord podaje go jako wideo, więc widać pierwszą klatkę
	mSticker = "sticker" // naklejka
	mEmoji   = "emoji"   // własna emotka serwera (w tekście)
)

const (
	mediaWait = iota
	mediaOK
	mediaFail
)

// dcMedia: obrazek z wiadomości razem ze stanem pobierania.
type dcMedia struct {
	ref   MediaRef
	pic   *gfx.Picture
	state int
	r     rune // emotka: znak, który zastępuje ją w tekście
}

const (
	maxMediaPerMsg = 4
	maxEmojiPerMsg = 24
	mediaSide      = 400 // dłuższy bok pobieranego obrazka (Discord sam go zmniejsza)
	maxMediaCache  = 160 // tyle obrazków trzymamy w pamięci
)

// DcMediaURL: czy adres prowadzi do serwerów Discorda (tylko https, bez portu i danych logowania).
func DcMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "cdn.discordapp.com" || h == "media.discordapp.net" || strings.HasSuffix(h, ".discordapp.net")
}

// sized: adres z serwera obrazków Discorda w formacie PNG i zmniejszony po stronie Discorda.
func sized(raw string, w, h int) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set("format", "png")
	if w > 0 && h > 0 {
		k := min(1, float64(mediaSide)/float64(max(w, h)))
		q.Set("width", strconv.Itoa(max(1, int(float64(w)*k))))
		q.Set("height", strconv.Itoa(max(1, int(float64(h)*k))))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

var emojiRe = regexp.MustCompile(`<(a?):([A-Za-z0-9_~]{1,32}):(\d{5,25})>`)

// parseDcMedia wyciąga z wiadomości (pole message zdarzenia NOTIFICATION_CREATE) obrazki i własne emotki.
func parseDcMedia(raw json.RawMessage) (media, emoji []MediaRef) {
	if len(raw) == 0 {
		return nil, nil
	}
	type pic struct {
		URL      string `json:"url"`
		ProxyURL string `json:"proxy_url"`
		Width    int    `json:"width"`
		Height   int    `json:"height"`
	}
	var m struct {
		Content     string `json:"content"`
		Attachments []struct {
			pic
			Filename    string `json:"filename"`
			ContentType string `json:"content_type"`
		} `json:"attachments"`
		Embeds []struct {
			Type      string `json:"type"`
			Thumbnail *pic   `json:"thumbnail"`
			Image     *pic   `json:"image"`
		} `json:"embeds"`
		Stickers []struct {
			ID     string `json:"id"`
			Format int    `json:"format_type"`
		} `json:"sticker_items"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return nil, nil
	}
	add := func(r MediaRef) {
		if len(media) < maxMediaPerMsg && DcMediaURL(r.URL) {
			media = append(media, r)
		}
	}
	for _, a := range m.Attachments {
		name := strings.ToLower(a.Filename)
		ext := name[strings.LastIndexByte(name, '.')+1:]
		img := strings.HasPrefix(a.ContentType, "image/") || strings.Contains(" png jpg jpeg gif webp ", " "+ext+" ")
		switch {
		case !img:
		case ext == "gif" || a.ContentType == "image/gif":
			add(MediaRef{URL: a.URL, Kind: mGIF})
		case a.ProxyURL != "":
			add(MediaRef{URL: sized(a.ProxyURL, a.Width, a.Height), Kind: mImage})
		default:
			add(MediaRef{URL: a.URL, Kind: mImage})
		}
	}
	for _, e := range m.Embeds {
		p := e.Image
		if p == nil {
			p = e.Thumbnail
		}
		if p == nil || p.ProxyURL == "" || (e.Type != "image" && e.Type != "gifv") {
			continue
		}
		k := mImage
		if e.Type == "gifv" {
			k = mGIFV
		}
		add(MediaRef{URL: sized(p.ProxyURL, p.Width, p.Height), Kind: k})
	}
	for _, s := range m.Stickers {
		if _, err := strconv.ParseUint(s.ID, 10, 64); err != nil || s.Format == 3 { // 3: Lottie, nie obrazek
			continue
		}
		ext := "png"
		if s.Format == 4 {
			ext = "gif"
		}
		add(MediaRef{URL: "https://media.discordapp.net/stickers/" + s.ID + "." + ext + "?size=160", Kind: mSticker})
	}
	seen := map[string]bool{}
	for _, e := range emojiRe.FindAllStringSubmatch(m.Content, -1) {
		if seen[e[3]] || len(emoji) >= maxEmojiPerMsg {
			continue
		}
		seen[e[3]] = true
		ext := "png"
		if e[1] == "a" {
			ext = "gif"
		}
		emoji = append(emoji, MediaRef{URL: "https://cdn.discordapp.com/emojis/" + e[3] + "." + ext + "?size=48&quality=lossless", Kind: mEmoji, Name: e[2], ID: e[3]})
	}
	return media, emoji
}

// mediaFor: wspólny obiekt dla adresu (ta sama emotka w wielu wiadomościach pobiera się raz).
func (is *Island) mediaFor(r MediaRef) *dcMedia {
	if is.dcPics == nil || len(is.dcPics) > maxMediaCache {
		is.dcPics = map[string]*dcMedia{}
		is.dcRunes = map[rune]*dcMedia{}
	}
	if m := is.dcPics[r.URL]; m != nil {
		return m
	}
	m := &dcMedia{ref: r}
	if r.Kind == mEmoji {
		is.dcRune++
		m.r = gfx.InlineBase + rune(is.dcRune%0x1000)
		is.dcRunes[m.r] = m
	}
	is.dcPics[r.URL] = m
	is.p.FetchMedia(r.URL)
	return m
}

// attachMedia dopina do powiadomienia obrazki i emotki z wiadomości Discorda i zaczyna je pobierać.
// Emotki w treści zastępują znaki, w których miejscu tekst rysuje obrazek (Rich).
func (is *Island) attachMedia(n *Notif, media, emoji []MediaRef) {
	if is.Cfg.NoDcMedia || len(media)+len(emoji) == 0 {
		return
	}
	n.Media = n.Media[:0]
	for _, r := range media {
		n.Media = append(n.Media, is.mediaFor(r))
	}
	rich := n.Body
	for _, r := range emoji {
		m := is.mediaFor(r)
		if t := ":" + r.Name + ":"; strings.Contains(rich, t) {
			rich = strings.ReplaceAll(rich, t, string(m.r))
		}
	}
	if rich != n.Body {
		n.Rich = rich
	}
}

// MediaDone: obrazek pobrany i zdekodowany (albo błąd).
func (is *Island) MediaDone(u string, p *gfx.Picture, err error) {
	m := is.dcPics[u]
	if m == nil {
		return
	}
	if err != nil || p == nil {
		m.state = mediaFail
		return
	}
	m.pic, m.state = p, mediaOK
}

// inlinePic: obrazek emotki dla znaku w tekście (dla gfx.Inline).
func (is *Island) inlinePic(r rune) *gfx.Picture {
	if m := is.dcRunes[r]; m != nil && m.state == mediaOK {
		return m.pic
	}
	return nil
}

// text: treść powiadomienia do wyświetlenia (z emotkami, gdy są).
func (n *Notif) text() string {
	if n.Rich != "" {
		return n.Rich
	}
	return n.Body
}

// shownMedia: obrazki, które da się pokazać (pobrane albo jeszcze w drodze).
func (n *Notif) shownMedia() []*dcMedia {
	var out []*dcMedia
	for _, m := range n.Media {
		if m.state != mediaFail {
			out = append(out, m)
		}
	}
	return out
}

// animated: na banerze jest coś ruchomego (GIF albo animowana emotka), więc wyspa rysuje częściej.
func (n *Notif) animated(is *Island) bool {
	for _, m := range n.Media {
		if m.pic.Animated() {
			return true
		}
	}
	for _, r := range n.Rich {
		if m := is.dcRunes[r]; m != nil && m.pic.Animated() {
			return true
		}
	}
	return false
}

const (
	mediaBoxW, mediaBoxH = 150, 88 // największy obrazek na banerze
	mediaGap             = 8
)

// mediaH: wysokość paska z obrazkami pod treścią banera.
func mediaH(n *Notif) float32 {
	if len(n.shownMedia()) == 0 {
		return 0
	}
	return mediaBoxH + 10
}

// drawMedia: obrazki z wiadomości obok siebie, z zachowaniem proporcji; w trakcie pobierania szare pole.
func (is *Island) drawMedia(c *gfx.Canvas, n *Notif, x, y, maxW float32) {
	for _, m := range n.shownMedia() {
		w, h := float32(mediaBoxH), float32(mediaBoxH)
		if m.pic != nil {
			w, h = m.pic.Fit(mediaBoxW, mediaBoxH)
			if m.ref.Kind == mSticker {
				w, h = m.pic.Fit(mediaBoxH, mediaBoxH)
			}
		}
		if x+w > maxW {
			break
		}
		if m.pic == nil {
			c.Rect(x, y, w, h, 10, White, .08+.04*float32(math.Sin(is.anim*5)))
		} else {
			r := float32(10)
			if m.ref.Kind == mSticker {
				r = 0
			}
			c.Picture(m.pic, is.Now, x, y, w, h, r, 1)
			if m.ref.Kind == mGIF || m.ref.Kind == mGIFV {
				c.Rect(x+6, y+h-22, 30, 16, 5, gfx.RGB{}, .55)
				c.Text(x+21, y+h-10, "GIF", 10, gfx.Bold, .5, pure, 1)
			}
		}
		x += w + mediaGap
	}
}
