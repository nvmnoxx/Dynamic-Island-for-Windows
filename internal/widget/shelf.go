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
	shelfMax   = 96
	shelfEvery = 3000 // co ile ms sprawdzamy, czy pliki jeszcze są
	shelfM     = 16   // margines pola z plikami od krawędzi wyspy, paska na górze i dołu: wszędzie taki sam
	shelfArrow = 34   // miejsce na strzałkę z każdej strony
	shelfFall  = 420  // ms: spadanie jednego pliku
	shelfStep  = 80   // ms: odstęp między kolejnymi spadającymi plikami
	maxRows    = 6    // siatka plików: najwięcej wierszy
	maxCols    = 8    // i kolumn
)

// thumb: podgląd pliku zrobiony przez Windows (jak w Eksploratorze), tylko w pamięci.
type thumb struct {
	pic   *gfx.Picture
	state int // mediaWait, mediaOK, mediaFail
}

// shelfGrid: wiersze i kolumny siatki plików (Ustawienia → Pliki), domyślnie 1×5.
func (is *Island) shelfGrid() (rows, cols int) {
	rows, cols = is.Cfg.ShelfRows, is.Cfg.ShelfCols
	if rows < 1 || rows > maxRows {
		rows = 1
	}
	if cols < 1 || cols > maxCols {
		cols = 5
	}
	return
}

// setShelfGrid zmienia siatkę plików (wiersze 1–6, kolumny 1–8) i wraca na początek półki.
func (is *Island) setShelfGrid(rows, cols int) {
	is.Cfg.ShelfRows, is.Cfg.ShelfCols = min(max(rows, 1), maxRows), min(max(cols, 1), maxCols)
	is.sscroll, is.shelfPos.v = 0, 0
	is.p.Save()
}

// shelfCell: wielkość kafelka i podglądu; przy gęstszej siatce kafelki są mniejsze.
func (is *Island) shelfCell() (w, h, thumb float32) {
	rows, cols := is.shelfGrid()
	w = 104
	if cols > 4 {
		w = 92
	}
	switch {
	case rows == 1:
		thumb = 60
	case rows == 2:
		thumb = 54
	case rows <= 4:
		thumb = 46
	default:
		thumb = 38
	}
	return w, thumb + 46, thumb // podgląd, nazwa i rozmiar bez pustego miejsca pod spodem
}

// shelfWidth: szerokość strony: marginesy, strzałki i kolumny kafelków.
func (is *Island) shelfWidth() float32 {
	_, cols := is.shelfGrid()
	cw, _, _ := is.shelfCell()
	return 2*shelfM + 2*shelfArrow + float32(cols)*cw
}

// shelfBox: pole z plikami we współrzędnych treści strony. Tytuł „Pliki” i „Usuń wszystko” stoją w linii
// z datą i godziną, a pole zaczyna się shelfM pod nią; po bokach i nad paskiem stron też shelfM.
func (is *Island) shelfBox() (x, y, w, h float32) {
	rows, _ := is.shelfGrid()
	_, ch, _ := is.shelfCell()
	return shelfM, is.shelfLine() + 6 + shelfM, is.shelfWidth() - 2*shelfM, float32(rows) * ch
}

// shelfLine: linia bazowa tytułu we współrzędnych treści (ta sama co daty i godziny na górze).
func (is *Island) shelfLine() float32 {
	h, base := is.head()
	if h == 0 {
		return 26
	}
	return base - is.bodyY(pgShelf)
}

// shelfPer: tyle plików mieści się na jednym ekranie siatki.
func (is *Island) shelfPer() int {
	rows, cols := is.shelfGrid()
	return rows * cols
}

// shelfUnit: o ile przewija kółko: w jednym wierszu o jeden plik, w siatce o cały ekran.
func (is *Island) shelfUnit() int {
	if rows, _ := is.shelfGrid(); rows == 1 {
		return 1
	}
	return is.shelfPer()
}

// shelfMaxScroll: ostatnie możliwe przewinięcie.
func (is *Island) shelfMaxScroll() int {
	n, per := len(is.Cfg.Shelf), is.shelfPer()
	if n <= per {
		return 0
	}
	if is.shelfUnit() == 1 {
		return n - per
	}
	return (n - 1) / per * per
}

// shelfTo: cel sprężyny przewijania: w jednym wierszu w plikach, w siatce w ekranach (×100).
func (is *Island) shelfTo() float32 {
	if is.shelfUnit() == 1 {
		return float32(is.sscroll) * 100
	}
	return float32(is.sscroll/is.shelfPer()) * 100
}

// shelfScroll przewija półkę o d jednostek (plików albo ekranów).
func (is *Island) shelfScroll(d int) {
	is.sscroll = max(0, min(is.sscroll+d*is.shelfUnit(), is.shelfMaxScroll()))
}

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
		is.sscroll = min(is.sscroll, is.shelfMaxScroll())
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
		d := map[string]int{"shelfprev": -1, "shelfnext": 1}[id]
		if is.shelfUnit() == 1 {
			d *= is.shelfPer()
		}
		is.shelfScroll(d)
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
		is.sscroll = min(is.sscroll, is.shelfMaxScroll())
		is.p.Save()
	}
}

func (is *Island) shelfPageH() float32 {
	_, y, _, h := is.shelfBox()
	return y + h + shelfM + 50
}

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
	W := is.shelfWidth()
	ly := is.shelfLine()
	// w linii z datą i godziną: „Pliki” po lewej, „Usuń wszystko” po prawej
	c.Text(shelfM+6, ly, Tr("Files"), 14, gfx.Semi, 0, White, 1)
	if len(l) > 0 {
		t := Tr("Clear all")
		bw := gfx.Measure(t, 12, gfx.Semi) + 24
		bx := W - shelfM - bw
		hot := is.zone(bx, ly-16.5, bw, 24, "shelfclear", 0)
		c.Rect(bx, ly-16.5, bw, 24, 12, red, map[bool]float32{true: .32, false: .2}[hot])
		c.Text(bx+bw/2, ly-.3, t, 12, gfx.Semi, .5, red, 1)
	}
	bx, by, bw, bh := is.shelfBox()
	if len(l) == 0 {
		dashedRect(c, bx, by, bw, bh, 18, White, .28)
		cx, cy := bx+bw/2, by+bh/2
		c.Icon("tray", cx, cy-28, 26, White, .8)
		c.Text(cx, cy+14, Tr("Drop files here"), 15, gfx.Semi, .5, White, 1)
		sub := Tr("They stay where they are. Click a file to open it")
		if is.Cfg.ShelfOff {
			sub = Tr("Dropping files is turned off in Settings.")
		}
		c.Text(cx, cy+34, gfx.Ellipsis(sub, 12, gfx.Reg, bw-30), 12, gfx.Reg, .5, gray, 1)
		return
	}
	rows, cols := is.shelfGrid()
	cw, ch, _ := is.shelfCell()
	per := rows * cols
	is.sscroll = max(0, min(is.sscroll, is.shelfMaxScroll()))
	is.shelfPos.To = is.shelfTo()
	pos := is.shelfPos.v / 100
	cy := by + bh/2
	// strzałki po obu stronach (miejsce na nie jest zawsze, więc marginesy są równe)
	if len(l) > per {
		for k, a := range []struct {
			id, ic string
			x      float32
			ok     bool
		}{{"shelfprev", "back", bx + shelfArrow/2, is.sscroll > 0}, {"shelfnext", "fwd", bx + bw - shelfArrow/2, is.sscroll < is.shelfMaxScroll()}} {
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
	}
	x0 := bx + shelfArrow
	gw := float32(cols) * cw
	c.FadeEdges(by-8, bh+16, x0, x0+gw, 12, func() {
		for i, it := range l {
			var tx, ty float32
			if rows == 1 {
				off := float32(i) - pos
				if off <= -1 || off >= float32(cols) {
					continue
				}
				tx, ty = x0+off*cw, by
			} else {
				pg, k := i/per, i%per
				off := float32(pg) - pos
				if off <= -1 || off >= 1 {
					continue
				}
				tx, ty = x0+off*gw+float32(k%cols)*cw, by+float32(k/cols)*ch
			}
			is.shelfTile(c, i, it.Path, tx, ty)
		}
	})
}

// shelfTile: kafelek pliku: podgląd (dla muzyki ikona), nazwa i rozmiar; po najechaniu kopiuj, pokaż i usuń.
func (is *Island) shelfTile(c *gfx.Canvas, i int, path string, x, y float32) {
	w, h, ts := is.shelfCell()
	al := c.Alpha
	defer func() { c.Alpha = al }()
	if at, ok := is.shelfIn[strings.ToLower(path)]; ok && is.Now < at+shelfFall { // spada z góry
		t := gfx.Clamp01(float32(is.Now-at) / shelfFall)
		e := 1 - (1-t)*(1-t)*(1-t)
		bounce := float32(math.Sin(float64(t)*math.Pi)) * 4 * t // lekkie odbicie na końcu
		y += -70*(1-e) + bounce*(1-e)
		c.Alpha *= gfx.Clamp01(t * 2.5)
	}
	hot := is.zone(x+3, y, w-6, h-4, "shelfopen", i)
	if hot {
		c.Rect(x+3, y, w-6, h-4, 14, White, .07)
	}
	m, ok := is.shelfMeta(path, false)
	is.drawPreview(c, path, m.Dir, x+w/2, y+6, ts)
	ny := y + 6 + ts + 18
	c.Text(x+w/2, ny, gfx.Ellipsis(baseName(path), 12.5, gfx.Semi, w-14), 12.5, gfx.Semi, .5, White, 1)
	sy := ny + 16
	if path == is.shelfFlash && is.Now < is.shelfFlashAt {
		c.Text(x+w/2, sy, Tr("Copied"), 11.5, gfx.Semi, .5, green, 1)
		return
	}
	// przyciski: strefy zawsze (leżą w kafelku), widać je po najechaniu
	bts := []struct{ id, ic string }{{"shelfcopy", "copy"}, {"shelfreveal", "folder"}, {"shelfdel", "x"}}
	show := hot
	for k, b := range bts {
		cx := x + w/2 + float32(k-1)*26
		if is.zone(cx-12, sy-11, 24, 22, b.id, i) {
			show = true
			c.Circle(cx, sy-4, 11, White, .2)
		}
	}
	if show {
		for k, b := range bts {
			c.Icon(b.ic, x+w/2+float32(k-1)*26, sy-4, 11, White, .9)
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
	c.Text(x+w/2, sy, gfx.Ellipsis(sub, 11, gfx.Reg, w-14), 11, gfx.Reg, .5, gray, 1)
}

// shelfGrab: wciśnięty kafelek; po przesunięciu kursora zaczyna się przeciąganie pliku poza wyspę.
type shelfGrab struct {
	i      int
	x, y   float32
	active bool
}

// grabTile: wciśnięcie na kafelku pliku (Press).
func (is *Island) grabTile(i int) { is.grab = shelfGrab{i, is.mx, is.my, true} }

// dragTile: kursor odjechał z wciśniętym przyciskiem: plik idzie do przeciągania przez Windows
// (do folderu, programu muzycznego, maila); kliknięcie już się nie liczy.
func (is *Island) dragTile() {
	g := &is.grab
	if !g.active || abs(is.mx-g.x)+abs(is.my-g.y) < 7 {
		return
	}
	g.active = false
	if g.i >= 0 && g.i < len(is.Cfg.Shelf) {
		is.dragOut = is.Cfg.Shelf[g.i].Path
		is.down = ""
	}
}

// TakeDragOut: plik do przeciągnięcia poza wyspę (platforma zaczyna przeciąganie); "" gdy nic.
func (is *Island) TakeDragOut() string {
	p := is.dragOut
	is.dragOut = ""
	return p
}

// DragDone: Windows skończył przeciąganie (plik upuszczony albo anulowany).
func (is *Island) DragDone() {
	is.grab = shelfGrab{}
	is.down = ""
	is.stay = is.Now + 1500
}

// audioFile: muzyka ma zawsze ikonę zamiast podglądu.
func audioFile(path string) bool {
	_, g, _ := fileKind(path, false)
	return g == "note"
}

// drawPreview: podgląd pliku zrobiony przez Windows (zdjęcie, strona PDF, klatka filmu, folder);
// zanim przyjdzie, a także dla muzyki, ikona typu.
func (is *Island) drawPreview(c *gfx.Canvas, path string, dir bool, cx, y, sz float32) {
	if !audioFile(path) {
		if t := is.shelfThumb(path); t != nil && t.pic != nil {
			w, h := t.pic.Fit(sz, sz)
			c.Picture(t.pic, is.Now, cx-w/2, y+(sz-h)/2, w, h, 0, 1) // podgląd bez zaokrągleń, jak w Eksploratorze
			return
		}
	}
	drawFileIcon(c, path, dir, cx, y+sz*.07, sz*.86)
}

// shelfThumb: podgląd z pamięci; za pierwszym razem prosi system o jego zrobienie.
func (is *Island) shelfThumb(path string) *thumb {
	if is.thumbs == nil {
		is.thumbs = map[string]*thumb{}
	}
	k := strings.ToLower(path)
	if t := is.thumbs[k]; t != nil {
		return t
	}
	t := &thumb{}
	is.thumbs[k] = t
	is.p.ShelfThumb(path)
	return t
}

// ThumbDone: system zrobił podgląd pliku (albo nie umiał).
func (is *Island) ThumbDone(path string, p *gfx.Picture) {
	t := is.thumbs[strings.ToLower(path)]
	if t == nil {
		return
	}
	if p == nil {
		t.state = mediaFail
		return
	}
	t.pic, t.state = p, mediaOK
}
