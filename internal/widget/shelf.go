package widget

// Strona „Pliki” (półka): pliki upuszczone na wyspę. Program zapamiętuje tylko ich lokalizację (i dla wyglądu
// odczytuje z systemu rozmiar pliku), pliki zostają tam, gdzie są, a ich zawartość nie jest czytana.
// Z półki można plik otworzyć, pokazać w Eksploratorze albo skopiować do schowka (potem Ctrl+V w folderze,
// mailu lub komunikatorze). Pliki, które zniknęły z dysku, same schodzą z listy.
//
// Wygląd: pusta półka to pole „Upuść pliki tutaj” z przerywaną ramką; pliki to kafelki z ikoną typu,
// nazwą i rozmiarem, przewijane strzałkami. Nowo upuszczone pliki spadają z góry na swoje miejsce.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"wyspa/internal/gfx"
)

// shelfItem: jeden plik na półce.
type shelfItem struct {
	Path string `json:"sciezka"`
}

// fileMeta: rozmiar i rodzaj pliku z systemu (tylko w pamięci, do podpisu pod ikoną).
type fileMeta struct {
	Size int64
	Dir  bool
}

const (
	shelfW     = 520 // szerokość strony
	shelfMax   = 20
	shelfEvery = 3000 // co ile ms sprawdzamy, czy pliki jeszcze są
	shelfBoxY  = 48   // pole z plikami
	shelfBoxH  = 128
	shelfTileW = 104 // kafelek pliku
	shelfArrow = 34  // miejsce na strzałkę z każdej strony
	shelfFall  = 420 // ms: spadanie jednego pliku
	shelfStep  = 80  // ms: odstęp między kolejnymi spadającymi plikami
)

// baseName: ostatni element ścieżki, z ukośnikiem zwykłym albo odwrotnym.
func baseName(p string) string {
	p = strings.TrimRight(p, `\/`)
	return p[strings.LastIndexAny(p, `\/`)+1:]
}

// dirName: nazwa folderu, w którym leży plik.
func dirName(p string) string {
	p = strings.TrimRight(p, `\/`)
	i := strings.LastIndexAny(p, `\/`)
	if i <= 0 {
		return ""
	}
	return baseName(p[:i])
}

func samePath(a, b string) bool { return strings.EqualFold(a, b) }

// ShelfDrop dokłada upuszczone pliki na początek półki i pokazuje stronę.
func (is *Island) ShelfDrop(paths []string) {
	if is.Cfg.ShelfOff {
		return
	}
	var added []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out := make([]shelfItem, 0, shelfMax)
		out = append(out, shelfItem{p})
		for _, it := range is.Cfg.Shelf {
			if !samePath(it.Path, p) && len(out) < shelfMax {
				out = append(out, it)
			}
		}
		is.Cfg.Shelf = out
		added = append(added, p)
	}
	if len(added) == 0 {
		return
	}
	// animacja: pliki spadają z góry jeden po drugim, od lewej (najnowszy jest pierwszy)
	if is.shelfIn == nil {
		is.shelfIn = map[string]int64{}
	}
	clear(is.shelfIn)
	for k, it := range is.Cfg.Shelf[:len(added)] {
		is.shelfIn[strings.ToLower(it.Path)] = is.Now + int64(k)*shelfStep
		is.shelfMeta(it.Path, true)
	}
	is.shelfAnim = is.Now + int64(len(added))*shelfStep + shelfFall
	is.sscroll, is.shelfPos.v, is.shelfPos.To = 0, 0, 0
	is.setTabOn(pgShelf, true)
	is.p.Save()
	is.stay = is.Now + 3000
	is.openPage(pgShelf)
}

// shelfMeta: rozmiar pliku z pamięci; fresh: zapytaj system od nowa.
func (is *Island) shelfMeta(path string, fresh bool) (fileMeta, bool) {
	if is.fileMeta == nil {
		is.fileMeta = map[string]fileMeta{}
	}
	k := strings.ToLower(path)
	if m, ok := is.fileMeta[k]; ok && !fresh {
		return m, true
	}
	size, dir, ok := is.p.ShelfInfo(path)
	if !ok {
		delete(is.fileMeta, k)
		return fileMeta{}, false
	}
	m := fileMeta{size, dir}
	is.fileMeta[k] = m
	return m, true
}

// tickShelf zdejmuje z półki pliki, które zniknęły z dysku, i odświeża rozmiary (tylko gdy strona jest otwarta).
func (is *Island) tickShelf() {
	if len(is.Cfg.Shelf) == 0 || !is.open || is.Cfg.Page != pgShelf || is.Now-is.shelfChk < shelfEvery {
		return
	}
	is.shelfChk = is.Now
	out := is.Cfg.Shelf[:0:0]
	for _, it := range is.Cfg.Shelf {
		if _, ok := is.shelfMeta(it.Path, true); ok {
			out = append(out, it)
		}
	}
	if len(out) != len(is.Cfg.Shelf) {
		is.Cfg.Shelf = out
		is.sscroll = min(is.sscroll, max(0, len(out)-shelfVisible()))
		is.p.Save()
	}
}

func (is *Island) clickShelf(id string, arg int) {
	l := is.Cfg.Shelf
	switch id {
	case "shelfclear":
		is.Cfg.Shelf, is.sscroll = nil, 0
		is.p.Save()
		return
	case "shelfprev", "shelfnext":
		d := map[string]int{"shelfprev": -1, "shelfnext": 1}[id] * shelfVisible()
		is.sscroll = max(0, min(is.sscroll+d, len(l)-shelfVisible()))
		return
	}
	if arg < 0 || arg >= len(l) {
		return
	}
	switch id {
	case "shelfopen":
		is.p.ShelfOpen(l[arg].Path)
	case "shelfreveal":
		is.p.ShelfReveal(l[arg].Path)
	case "shelfcopy":
		is.p.ShelfCopy(l[arg].Path)
		is.shelfFlash, is.shelfFlashAt = l[arg].Path, is.Now+1400
	case "shelfdel":
		is.Cfg.Shelf = append(l[:arg:arg], l[arg+1:]...)
		is.sscroll = max(0, min(is.sscroll, len(is.Cfg.Shelf)-shelfVisible()))
		is.p.Save()
	}
}

// shelfVisible: tyle kafelków mieści się między strzałkami.
func shelfVisible() int { return int((shelfW - 36 - 2*shelfArrow) / shelfTileW) }

func (is *Island) shelfPageH() float32 { return shelfBoxY + shelfBoxH + 10 + 50 }

// fmtSize: rozmiar pliku po ludzku.
func fmtSize(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000*1000:
		return fmt.Sprintf("%d KB", (n+500)/1000)
	case n < 1000*1000*1000:
		return strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64) + " MB"
	}
	return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
}

// fileKind: kolor i znak ikony według rozszerzenia (bez czytania pliku).
func fileKind(path string, dir bool) (col gfx.RGB, glyph, label string) {
	col = gfx.RGB{R: 120, G: 126, B: 140}
	ext := ""
	if i := strings.LastIndexByte(baseName(path), '.'); i > 0 {
		ext = strings.ToLower(baseName(path)[i+1:])
	}
	label = strings.ToUpper(ext)
	if len(label) > 4 {
		label = label[:4]
	}
	switch {
	case dir:
		col, glyph, label = gfx.RGB{R: 255, G: 204, B: 0}, "folder", ""
	case strings.Contains(" jpg jpeg png gif bmp webp heic svg ico tif tiff ", " "+ext+" "):
		col, glyph, label = gfx.RGB{R: 90, G: 200, B: 250}, "image", ""
	case ext == "pdf":
		col = gfx.RGB{R: 255, G: 69, B: 58}
	case strings.Contains(" doc docx odt rtf ", " "+ext+" "):
		col, label = gfx.RGB{R: 10, G: 132, B: 255}, "DOC"
	case strings.Contains(" xls xlsx csv ods ", " "+ext+" "):
		col, label = gfx.RGB{R: 48, G: 176, B: 80}, "XLS"
	case strings.Contains(" ppt pptx odp key ", " "+ext+" "):
		col, label = gfx.RGB{R: 255, G: 149, B: 0}, "PPT"
	case strings.Contains(" zip rar 7z tar gz ", " "+ext+" "):
		col, label = gfx.RGB{R: 172, G: 142, B: 104}, "ZIP"
	case strings.Contains(" mp3 wav flac m4a ogg m3u aac wma ", " "+ext+" "):
		col, glyph, label = gfx.RGB{R: 255, G: 55, B: 95}, "note", ""
	case strings.Contains(" mp4 mov mkv avi webm wmv ", " "+ext+" "):
		col, glyph, label = gfx.RGB{R: 191, G: 90, B: 242}, "play", ""
	case label == "":
		glyph = "file"
	}
	if themed { // inny akcent barwi wszystko
		col = blend(orange, bgCol, map[bool]float32{true: 0, false: .3}[dir])
	}
	return col, glyph, label
}

// drawFileIcon: kolorowy kafelek z ikoną albo skrótem typu; folder ma kształt teczki.
func drawFileIcon(c *gfx.Canvas, path string, dir bool, cx, y, sz float32) {
	col, glyph, label := fileKind(path, dir)
	x := cx - sz/2
	fg := pure
	if lum(col) > .7 {
		fg = gfx.RGB{R: 40, G: 40, B: 44}
	}
	if dir {
		c.Rect(x+2, y+4, sz*.45, sz*.3, 5, blend(col, gfx.RGB{}, .18), 1)
		c.Rect(x, y+sz*.14, sz, sz*.86, sz*.2, col, 1)
		return
	}
	c.Rect(x, y, sz, sz, sz*.24, col, 1)
	if glyph != "" {
		c.Icon(glyph, cx, y+sz/2, sz*.5, fg, 1)
		return
	}
	c.Text(cx, y+sz/2+5, label, map[bool]float32{true: 13, false: 11.5}[len(label) <= 3], gfx.Bold, .5, fg, 1)
}

// dashedRect: zaokrąglona ramka z kresek (pole „Upuść pliki tutaj”).
func dashedRect(c *gfx.Canvas, x, y, w, h, r float32, col gfx.RGB, a float32) {
	const dash, gap, th = 7, 5, 1.6
	line := func(x0, y0, l float32, horiz bool) {
		n := int((l + gap) / (dash + gap))
		if n < 1 {
			return
		}
		g := (l - float32(n)*dash) / float32(max(n-1, 1))
		for i := 0; i < n; i++ {
			o := float32(i) * (dash + g)
			if horiz {
				c.Rect(x0+o, y0-th/2, dash, th, th/2, col, a)
			} else {
				c.Rect(x0-th/2, y0+o, th, dash, th/2, col, a)
			}
		}
	}
	line(x+r, y, w-2*r, true)
	line(x+r, y+h, w-2*r, true)
	line(x, y+r, h-2*r, false)
	line(x+w, y+r, h-2*r, false)
	// łuki w rogach z krótkich kresek (kąty jak na ekranie: y w dół)
	for _, cc := range [][3]float32{{x + r, y + r, math.Pi}, {x + w - r, y + r, 1.5 * math.Pi}, {x + w - r, y + h - r, 0}, {x + r, y + h - r, .5 * math.Pi}} {
		for j := 0; j < 8; j++ {
			if j == 3 || j == 4 { // przerwa w środku łuku, jak między kreskami
				continue
			}
			ang := float64(cc[2]) + (float64(j)+.5)*math.Pi/16
			c.Circle(cc[0]+r*float32(math.Cos(ang)), cc[1]+r*float32(math.Sin(ang)), th*.55, col, a)
		}
	}
}

func (is *Island) pageShelf(c *gfx.Canvas) {
	l := is.Cfg.Shelf
	W := float32(shelfW)
	c.Text(22, 34, Tr("Files"), 14, gfx.Semi, 0, White, 1)
	if len(l) > 0 { // wyczyść: czerwona pigułka po prawej
		t := Tr("Clear all")
		bw := gfx.Measure(t, 12, gfx.Semi) + 24
		hot := is.zone(W-20-bw, 16, bw, 24, "shelfclear", 0)
		c.Rect(W-20-bw, 16, bw, 24, 12, red, map[bool]float32{true: .32, false: .2}[hot])
		c.Text(W-20-bw/2, 32.2, t, 12, gfx.Semi, .5, red, 1)
	}
	bx, by, bw, bh := float32(18), float32(shelfBoxY), W-36, float32(shelfBoxH)
	if len(l) == 0 {
		dashedRect(c, bx, by, bw, bh, 18, White, .28)
		cx := bx + bw/2
		c.Icon("tray", cx, by+36, 26, White, .8)
		c.Text(cx, by+78, Tr("Drop files here"), 15, gfx.Semi, .5, White, 1)
		sub := Tr("They stay where they are. Click a file to open it")
		if is.Cfg.ShelfOff {
			sub = Tr("Dropping files is turned off in Settings.")
		}
		c.Text(cx, by+98, gfx.Ellipsis(sub, 12, gfx.Reg, bw-30), 12, gfx.Reg, .5, gray, 1)
		return
	}
	vis := shelfVisible()
	is.sscroll = max(0, min(is.sscroll, len(l)-vis))
	is.shelfPos.To = float32(is.sscroll) * 100
	pos := is.shelfPos.v / 100
	cy := by + bh/2
	// strzałki, gdy plików jest więcej, niż widać
	for k, a := range []struct {
		id, ic string
		x      float32
		ok     bool
	}{{"shelfprev", "back", bx + 14, is.sscroll > 0}, {"shelfnext", "fwd", bx + bw - 14, is.sscroll+vis < len(l)}} {
		if len(l) <= vis {
			break
		}
		al := float32(.25)
		if a.ok {
			al = .8
			if is.zone(a.x-15, cy-15, 30, 30, a.id, k) {
				c.Circle(a.x, cy, 14, White, .18)
				al = 1
			} else {
				c.Circle(a.x, cy, 14, White, .09)
			}
		}
		c.Icon(a.ic, a.x, cy, 12, White, al)
	}
	x0 := bx + shelfArrow
	area := float32(vis) * shelfTileW
	x0 += (bw - 2*shelfArrow - area) / 2
	c.FadeEdges(by-4, bh+8, x0, x0+area, 14, func() {
		for i, it := range l {
			off := float32(i) - pos
			if off <= -1 || off >= float32(vis) {
				continue
			}
			tx := x0 + off*shelfTileW
			is.shelfTile(c, i, it.Path, tx, by+4)
		}
	})
}

// shelfTile: kafelek pliku: ikona, nazwa i rozmiar; po najechaniu przyciski kopiuj, pokaż i usuń.
func (is *Island) shelfTile(c *gfx.Canvas, i int, path string, x, y float32) {
	w := float32(shelfTileW)
	al := c.Alpha
	defer func() { c.Alpha = al }()
	if at, ok := is.shelfIn[strings.ToLower(path)]; ok && is.Now < at+shelfFall { // spada z góry
		t := gfx.Clamp01(float32(is.Now-at) / shelfFall)
		e := 1 - (1-t)*(1-t)*(1-t)
		bounce := float32(math.Sin(float64(t)*math.Pi)) * 4 * t // lekkie odbicie na końcu
		y += -70*(1-e) + bounce*(1-e)
		c.Alpha *= gfx.Clamp01(t * 2.5)
	}
	hot := is.zone(x+4, y, w-8, shelfBoxH-12, "shelfopen", i)
	if hot {
		c.Rect(x+4, y, w-8, shelfBoxH-12, 14, White, .07)
	}
	m, ok := is.shelfMeta(path, false)
	drawFileIcon(c, path, m.Dir, x+w/2, y+10, 52)
	c.Text(x+w/2, y+82, gfx.Ellipsis(baseName(path), 12.5, gfx.Semi, w-14), 12.5, gfx.Semi, .5, White, 1)
	if path == is.shelfFlash && is.Now < is.shelfFlashAt {
		c.Text(x+w/2, y+99, Tr("Copied"), 11.5, gfx.Semi, .5, green, 1)
		return
	}
	// przyciski: strefy zawsze (leżą w kafelku), widać je po najechaniu
	bts := []struct{ id, ic string }{{"shelfcopy", "copy"}, {"shelfreveal", "folder"}, {"shelfdel", "x"}}
	show := hot
	for k, b := range bts {
		cx := x + w/2 + float32(k-1)*26
		if is.zone(cx-12, y+88, 24, 22, b.id, i) {
			show = true
			c.Circle(cx, y+99, 11, White, .2)
		}
	}
	if show {
		for k, b := range bts {
			c.Icon(b.ic, x+w/2+float32(k-1)*26, y+99, 11, White, .9)
		}
		return
	}
	sub := ""
	switch {
	case ok && m.Dir:
		sub = Tr("Folder")
	case ok:
		sub = fmtSize(m.Size)
	default:
		sub = dirName(path)
	}
	c.Text(x+w/2, y+99, gfx.Ellipsis(sub, 11, gfx.Reg, w-14), 11, gfx.Reg, .5, gray, 1)
}
