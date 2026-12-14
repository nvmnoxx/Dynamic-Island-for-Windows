//go:build !windows

package widget

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"

	"wyspa/internal/gfx"
)

const sampleMsg = `{
	"content": "hej <:kot:123456789012345678> i <a:taniec:223456789012345678> <:kot:123456789012345678>",
	"attachments": [
		{"filename": "zdjecie.webp", "content_type": "image/webp", "url": "https://cdn.discordapp.com/attachments/1/2/zdjecie.webp?ex=1&hm=2",
		 "proxy_url": "https://media.discordapp.net/attachments/1/2/zdjecie.webp?ex=1&hm=2", "width": 1600, "height": 800},
		{"filename": "smieszne.gif", "content_type": "image/gif", "url": "https://cdn.discordapp.com/attachments/1/3/smieszne.gif"},
		{"filename": "notatki.pdf", "content_type": "application/pdf", "url": "https://cdn.discordapp.com/attachments/1/4/notatki.pdf"},
		{"filename": "zly.png", "url": "https://example.com/zly.png"}
	],
	"embeds": [
		{"type": "gifv", "thumbnail": {"url": "https://media.tenor.com/x.png", "proxy_url": "https://images-ext-1.discordapp.net/external/abc/https/media.tenor.com/x.png", "width": 498, "height": 280}},
		{"type": "article", "thumbnail": {"proxy_url": "https://images-ext-1.discordapp.net/external/def/a.png"}}
	],
	"sticker_items": [{"id": "999", "format_type": 4}, {"id": "998", "format_type": 3}]
}`

func TestParseDcMedia(t *testing.T) {
	media, emoji := parseDcMedia([]byte(sampleMsg))
	if len(media) != 4 {
		t.Fatal("obrazki", media)
	}
	if media[0].Kind != mImage || !strings.HasPrefix(media[0].URL, "https://media.discordapp.net/") ||
		!strings.Contains(media[0].URL, "format=png") || !strings.Contains(media[0].URL, "width=400") || !strings.Contains(media[0].URL, "hm=2") {
		t.Fatal("zdjęcie przez serwer obrazków Discorda, jako PNG i zmniejszone", media[0].URL)
	}
	if media[1].Kind != mGIF || media[1].URL != "https://cdn.discordapp.com/attachments/1/3/smieszne.gif" {
		t.Fatal("gif bez zmian", media[1])
	}
	if media[2].Kind != mGIFV || !strings.HasPrefix(media[2].URL, "https://images-ext-1.discordapp.net/") {
		t.Fatal("GIF z wyszukiwarki tylko przez Discorda", media[2])
	}
	if media[3].Kind != mSticker || media[3].URL != "https://media.discordapp.net/stickers/999.gif?size=160" {
		t.Fatal("naklejka", media[3])
	}
	if len(emoji) != 2 || emoji[0].Name != "kot" || !strings.HasSuffix(emoji[0].URL, ".png?size=48&quality=lossless") || !strings.Contains(emoji[1].URL, "223456789012345678.gif") {
		t.Fatal("emotki", emoji)
	}
	for _, m := range append(media, emoji...) {
		if !DcMediaURL(m.URL) {
			t.Fatal("tylko Discord", m.URL)
		}
	}
	for u, ok := range map[string]bool{
		"https://cdn.discordapp.com/a.png": true, "https://media.discordapp.net/a.png": true, "https://images-ext-2.discordapp.net/x": true,
		"http://cdn.discordapp.com/a.png": false, "https://cdn.discordapp.com.evil.example/a.png": false, "https://evil.example/discordapp.net": false,
		"https://user@cdn.discordapp.com/a": false, "https://cdn.discordapp.com:8443/a": false, "https://media.tenor.com/x.gif": false,
	} {
		if DcMediaURL(u) != ok {
			t.Error(u, ok)
		}
	}
}

func testGIF() []byte {
	g := &gif.GIF{}
	pal := color.Palette{color.Black, color.White, color.RGBA{255, 0, 0, 255}}
	for i := 0; i < 3; i++ {
		m := image.NewPaletted(image.Rect(0, 0, 40, 20), pal)
		for x := 0; x < 40; x++ {
			m.SetColorIndex(x, i*5, uint8(1+i%2))
		}
		g.Image = append(g.Image, m)
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	gif.EncodeAll(&b, g)
	return b.Bytes()
}

func TestDcMediaBanner(t *testing.T) {
	is, p := mk()
	at := run(is, base, .5)
	media, emoji := parseDcMedia([]byte(sampleMsg))
	is.DiscordEvent(DiscordNote{Title: "Ola", Body: "hej :kot: i :taniec: :kot:", Channel: "C", Where: "Direct message", At: is.Now, Media: media, Emoji: emoji})
	at = run(is, at, .5)
	n := is.banner
	if n == nil || len(n.Media) != 4 || n.Rich == "" || strings.Contains(n.Rich, ":kot:") || strings.Count(n.Rich, string(is.dcPics[emoji[0].URL].r)) != 2 {
		t.Fatal("baner z obrazkami i emotkami", n)
	}
	if len(p.fetched) != 6 { // 4 obrazki i 2 różne emotki
		t.Fatal("pobieranie", p.fetched)
	}
	h0 := is.bannerH(n)
	pic, err := gfx.DecodePicture(testGIF(), 400)
	if err != nil || !pic.Animated() || pic.W != 40 {
		t.Fatal("GIF", err)
	}
	for _, u := range p.fetched {
		is.MediaDone(u, pic, nil)
	}
	is.MediaDone(p.fetched[1], nil, errImageTest)
	at = run(is, at, 1.5)
	frame(is, 1.5)
	if !n.animated(is) || is.Wait() != 33 {
		t.Fatal("animacja na banerze", is.Wait())
	}
	if len(n.shownMedia()) != 3 || is.bannerH(n) != h0 {
		t.Fatal("nieudany obrazek znika, wysokość bez zmian", len(n.shownMedia()))
	}
	if w := gfx.Measure(n.Rich, 13, gfx.Reg); w <= gfx.Measure("hej  i  ", 13, gfx.Reg) {
		t.Fatal("emotki zajmują miejsce w tekście", w)
	}
	// wyłączone obrazki: nic się nie pobiera, treść zwykła
	is.Cfg.NoDcMedia = true
	before := len(p.fetched)
	is.DiscordEvent(DiscordNote{Title: "Kuba", Body: "zobacz :kot:", Channel: "D", At: is.Now + 5000, Media: media, Emoji: emoji})
	if len(p.fetched) != before || is.Notifs[0].Rich != "" || len(is.Notifs[0].Media) != 0 {
		t.Fatal("wyłączone", len(p.fetched)-before)
	}
	_ = at
}

var errImageTest = gifErr("bad image")

type gifErr string

func (e gifErr) Error() string { return string(e) }
