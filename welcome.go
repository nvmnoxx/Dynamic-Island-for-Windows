package main

// Ekran powitalny: osobne okno przy pierwszym uruchomieniu nowej wersji (i nowej instalacji).
// Dwie strony: nowości tej wersji i krótkie wskazówki; kropki stron i przycisk „Dalej” / „Zaczynamy”.

import "fmt"

type feature struct {
	icon, title, desc string
	col               rgb
}

// whatsNew: nowości na ekranie powitalnym; przy każdej wersji do uzupełnienia.
var whatsNew = []feature{
	{"drop", "Water reminders", "Count glasses and get a gentle reminder", rgb{48, 176, 199}},
	{"todo", "To-Do list", "Today's tasks right on the island", rgb{255, 159, 10}},
	{"cloud", "Weather", "Now, the next hours and the next 7 days", rgb{90, 200, 250}},
	{"bolt", "Charger notice", "A short message when you plug in", rgb{48, 209, 88}},
	{"pages", "Page navigation your way", "Icons, dots or none; Ctrl + scroll wheel always works", rgb{191, 90, 242}},
	{"window", "Settings window", "Every option in one place, with search", rgb{142, 142, 147}},
}

// tips: druga strona powitania.
var tips = []feature{
	{"island", "Click the island", "It expands and shows the pages", rgb{255, 159, 10}},
	{"pages", "Ctrl + scroll wheel", "Switches pages anywhere on the island", rgb{191, 90, 242}},
	{"gear", "Right-click the island", "Menu with settings, muting and quitting", rgb{142, 142, 147}},
	{"reply", "Reply from notifications", "Quick replies, also exactly on Discord", rgb{48, 209, 88}},
	{"brush", "Make it yours", "Colors, size and style in Settings", rgb{255, 55, 95}},
}

const welW, welH = 460, 620

type welcome struct {
	ui
	is    *island
	page  int
	close bool
}

func newWelcome(is *island) *welcome { return &welcome{is: is} }

func (w *welcome) size() (float32, float32, float32, float32) { return welW, welH, 0, 0 }

func (w *welcome) draw(c *canvas) {
	w.is.cfg.Look.apply()
	W, H := float32(c.w)/c.s, float32(c.h)/c.s
	w.zones = w.zones[:0]
	c.fill(swBg())
	c.vgrad(0, 0, W, 220, blue, .16, 0)
	var list []feature
	if w.page == 0 {
		appIcon(c, W/2-40, 34, 80)
		c.text(W/2, 156, fmt.Sprintf(tr("Welcome to %s"), appName), 24, bold, .5, white, 1)
		sub := fmt.Sprintf(tr("What's new in version %s"), appVersion)
		if v := w.is.prevVer; v != "" && v != appVersion {
			sub = fmt.Sprintf(tr("Updated from %s. Your settings stay."), v)
		}
		c.text(W/2, 180, sub, 13, reg, .5, gray, 1)
		list = whatsNew
	} else {
		c.circle(W/2, 74, 40, blue, 1)
		c.icon("sparkle", W/2, 74, 40, onBlue, 1)
		c.text(W/2, 156, tr("Getting started"), 24, bold, .5, white, 1)
		c.text(W/2, 180, tr("A few things worth knowing"), 13, reg, .5, gray, 1)
		list = tips
	}
	y := float32(206)
	rh := min(52, (H-110-y)/float32(len(list)))
	for _, f := range list {
		col, fg := f.col, pure
		if themed {
			col, fg = orange, onAcc
		}
		c.circle(56, y+rh/2, 18, col, 1)
		c.icon(f.icon, 56, y+rh/2, 19, fg, 1)
		c.text(88, y+rh/2-2.5, ellipsis(tr(f.title), 14, semi, W-88-36), 14, semi, 0, white, 1)
		c.text(88, y+rh/2+14.5, ellipsis(tr(f.desc), 12, reg, W-88-36), 12, reg, 0, gray, 1)
		y += rh
	}
	// kropki stron
	for i := 0; i < 2; i++ {
		cx := W/2 - 9 + float32(i)*18
		hot := w.zone(cx-9, H-94, 18, 18, "wpage", i)
		a := float32(.25)
		if i == w.page {
			a = .9
		} else if hot {
			a = .45
		}
		c.circle(cx, H-85, 4, white, a)
	}
	t := tr("Continue")
	if w.page == 1 {
		t = tr("Get started")
	}
	bw := float32(W - 72)
	hot := w.zone(36, H-66, bw, 42, "wnext", 0)
	c.rect(36, H-66, bw, 42, 12, blue, map[bool]float32{true: 1, false: .92}[hot])
	c.text(W/2, H-40, t, 14.5, semi, .5, onBlue, 1)
}

func (w *welcome) next() {
	if w.page == 1 {
		w.close = true
		return
	}
	w.page = 1
}

func (w *welcome) down() { w.pressDown() }

func (w *welcome) up() {
	z, ok := w.pressUp()
	if !ok {
		return
	}
	switch z.id {
	case "wpage":
		w.page = z.arg
	case "wnext":
		w.next()
	}
}

func (w *welcome) wheel(d int) {}

func (w *welcome) key(vk int, ctrl bool) bool {
	switch vk {
	case 0x0D, 0x27: // Enter, strzałka w prawo
		w.next()
	case 0x25: // strzałka w lewo
		w.page = 0
	case 0x1B:
		return true
	}
	return w.close
}

func (w *welcome) typed(s string) {}

func (w *welcome) done() bool { return w.close }
