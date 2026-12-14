package widget

// Strona „Pliki” (półka): pliki upuszczone na wyspę. Program zapamiętuje tylko ich lokalizację,
// pliki zostają tam, gdzie są. Z półki można plik otworzyć, pokazać w Eksploratorze albo skopiować do schowka
// (potem Ctrl+V w folderze, mailu lub komunikatorze). Pliki, które zniknęły z dysku, same schodzą z listy.

import (
	"strconv"
	"strings"

	"wyspa/internal/gfx"
)

// shelfItem: jeden plik na półce.
type shelfItem struct {
	Path string `json:"sciezka"`
}

const (
	shelfW     = 520 // szerokość strony
	shelfRows  = 5   // tyle plików widać naraz
	shelfRowH  = 34
	shelfGap   = 4
	shelfX     = 190 // początek listy
	shelfMax   = 20
	shelfEvery = 3000 // co ile ms sprawdzamy, czy pliki jeszcze są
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
	added := false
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
		is.Cfg.Shelf, added = out, true
	}
	if !added {
		return
	}
	is.sscroll = 0
	is.setTabOn(pgShelf, true)
	is.p.Save()
	is.stay = is.Now + 3000
	is.openPage(pgShelf)
}

// tickShelf zdejmuje z półki pliki, które zniknęły z dysku (tylko gdy strona jest otwarta).
func (is *Island) tickShelf() {
	if len(is.Cfg.Shelf) == 0 || !is.open || is.Cfg.Page != pgShelf || is.Now-is.shelfChk < shelfEvery {
		return
	}
	is.shelfChk = is.Now
	out := is.Cfg.Shelf[:0:0]
	for _, it := range is.Cfg.Shelf {
		if is.p.ShelfExists(it.Path) {
			out = append(out, it)
		}
	}
	if len(out) != len(is.Cfg.Shelf) {
		is.Cfg.Shelf = out
		is.p.Save()
	}
}

func (is *Island) clickShelf(id string, arg int) {
	l := is.Cfg.Shelf
	if id == "shelfclear" {
		is.Cfg.Shelf, is.sscroll = nil, 0
		is.p.Save()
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
		is.sscroll = max(0, min(is.sscroll, len(is.Cfg.Shelf)-shelfRows))
		is.p.Save()
	}
}

func (is *Island) shelfPageH() float32 {
	return 16 + float32(shelfRows)*(shelfRowH+shelfGap) + 50
}

func (is *Island) pageShelf(c *gfx.Canvas) {
	l := is.Cfg.Shelf
	w := float32(shelfW - shelfX - 18)
	c.Text(22, 34, Tr("Files"), 14, gfx.Semi, 0, White, 1)
	c.Text(22, 96, strconv.Itoa(len(l)), 44, gfx.Semi, 0, White, 1)
	c.Text(22, 120, Tr("On the shelf"), 12.5, gfx.Reg, 0, gray, 1)
	if len(l) > 0 {
		a := float32(.5)
		if is.zone(22, 134, 80, 24, "shelfclear", 0) {
			a = .9
		}
		c.Text(22, 150, Tr("Clear all"), 12.5, gfx.Reg, 0, White, a)
	}
	if len(l) == 0 {
		cx := float32(shelfX) + w/2
		c.Icon("tray", cx, 70, 30, White, .45)
		for i, s := range gfx.Wrap(Tr("Drop files on the island. They stay where they are; the shelf only remembers where."), 13, gfx.Reg, w-40, 3) {
			c.Text(cx, 112+float32(i)*19, s, 13, gfx.Reg, .5, gray, 1)
		}
		if is.Cfg.ShelfOff {
			c.Text(cx, 180, Tr("Dropping files is turned off in Settings."), 12, gfx.Reg, .5, gray, 1)
		}
		return
	}
	is.sscroll = max(0, min(is.sscroll, len(l)-shelfRows))
	y := float32(16)
	for i := is.sscroll; i < len(l) && i < is.sscroll+shelfRows; i++ {
		p := l[i].Path
		hot := is.zone(shelfX, y, w-92, shelfRowH, "shelfopen", i)
		ba := float32(.06)
		if hot {
			ba = .1
		}
		cy := y + shelfRowH/2
		bright := func(on bool) float32 { return map[bool]float32{true: .9, false: .4}[on] }
		if p == is.shelfFlash && is.Now < is.shelfFlashAt {
			c.Rect(shelfX, y, w, shelfRowH, 12, green, .16)
			c.Icon("check", shelfX+18, cy, 12, green, 1)
			c.Text(shelfX+36, cy+4.6, Tr("Copied. Paste it with Ctrl+V."), 13, gfx.Reg, 0, White, 1)
		} else {
			c.Rect(shelfX, y, w, shelfRowH, 12, White, ba)
			c.Icon("file", shelfX+18, cy, 13, White, .55)
			c.Text(shelfX+36, cy+4.6, gfx.Ellipsis(baseName(p), 13, gfx.Reg, w-36-96), 13, gfx.Reg, 0, White, 1)
		}
		for k, b := range []struct{ id, icon string }{{"shelfcopy", "copy"}, {"shelfreveal", "folder"}, {"shelfdel", "x"}} {
			bx := shelfX + w - 18 - float32(2-k)*28
			over := is.zone(bx-13, y+3, 26, shelfRowH-6, b.id, i)
			if over {
				c.Circle(bx, cy, 12, White, .12)
			}
			c.Icon(b.icon, bx, cy, 12, White, bright(over || hot))
		}
		y += shelfRowH + shelfGap
	}
	if n := len(l); n > shelfRows { // pasek przewijania
		h := float32(shelfRows*(shelfRowH+shelfGap)) - shelfGap
		c.Rect(shelfW-10, 16, 3, h, 1.5, White, .1)
		c.Rect(shelfW-10, 16+h*float32(is.sscroll)/float32(n), 3, h*shelfRows/float32(n), 1.5, White, .4)
	}
}
