package widget

// Ekran powitalny: osobne okno przy pierwszym uruchomieniu nowej wersji (i nowej instalacji).
// Dwie strony: nowości tej wersji i krótkie wskazówki; kropki stron i przycisk „Dalej” / „Zaczynamy”.

import "fmt"
import "wyspa/internal/version"
import "wyspa/internal/gfx"

type feature struct {
	icon, title, desc string
	col               gfx.RGB
}

// whatsNew: nowości na ekranie powitalnym; przy każdej wersji do uzupełnienia.
var whatsNew = []feature{
	{"perf", "Four new pages", "Time zones, habits, calories and performance", gfx.RGB{R: 48, G: 209, B: 88}},
	{"theme", "Themes and a new settings window", "Ready themes, gradients, import and export", gfx.RGB{R: 191, G: 90, B: 242}},
	{"keys", "Mini island and shortcuts", "Keys or mouse buttons show the island", gfx.RGB{R: 10, G: 132, B: 255}},
	{"chat", "Pictures from Discord", "Images, GIFs and server emoji in notifications", gfx.RGB{R: 88, G: 101, B: 242}},
	{"calendar", "New Files, Calendar and Weather", "Drag files out of the island, compact layouts", gfx.RGB{R: 255, G: 159, B: 10}},
	{"pages", "Fonts and page mode", "Nothing or Space Mono; open the last page", gfx.RGB{R: 255, G: 55, B: 95}},
}

// tips: druga strona powitania.
var tips = []feature{
	{"island", "Click the island", "It expands and shows the pages", gfx.RGB{R: 255, G: 159, B: 10}},
	{"pages", "Ctrl + scroll wheel", "Switches pages anywhere on the island", gfx.RGB{R: 191, G: 90, B: 242}},
	{"gear", "Right-click the island", "Menu with settings, muting and quitting", gfx.RGB{R: 142, G: 142, B: 147}},
	{"reply", "Reply from notifications", "Quick replies, also exactly on Discord", gfx.RGB{R: 48, G: 209, B: 88}},
	{"brush", "Make it yours", "Colors, size and style in Settings", gfx.RGB{R: 255, G: 55, B: 95}},
}

const welW, welH = 460, 620

type welcome struct {
	ui
	is    *Island
	page  int
	close bool
}

func NewWelcome(is *Island) *welcome { return &welcome{is: is} }

func (w *welcome) Size() (float32, float32, float32, float32) { return welW, welH, 0, 0 }

func (w *welcome) Draw(c *gfx.Canvas) {
	w.is.Cfg.Look.Apply()
	fam := gfx.Family // okno powitania czcionką systemową
	gfx.Family = gfx.FamSystem
	defer func() { gfx.Family = fam }()
	W, H := float32(c.W)/c.S, float32(c.H)/c.S
	w.zones = w.zones[:0]
	c.Fill(SwBg())
	c.Vgrad(0, 0, W, 220, blue, .16, 0)
	var list []feature
	if w.page == 0 {
		appIcon(c, W/2-40, 34, 80)
		c.Text(W/2, 156, fmt.Sprintf(Tr("Welcome to %s"), version.Name), 24, gfx.Bold, .5, White, 1)
		sub := fmt.Sprintf(Tr("What's new in version %s"), version.App)
		if v := w.is.prevVer; v != "" && v != version.App {
			sub = fmt.Sprintf(Tr("Updated from %s. Your settings stay."), v)
		}
		c.Text(W/2, 180, sub, 13, gfx.Reg, .5, gray, 1)
		list = whatsNew
	} else {
		c.Circle(W/2, 74, 40, blue, 1)
		c.Icon("sparkle", W/2, 74, 40, onBlue, 1)
		c.Text(W/2, 156, Tr("Getting started"), 24, gfx.Bold, .5, White, 1)
		c.Text(W/2, 180, Tr("A few things worth knowing"), 13, gfx.Reg, .5, gray, 1)
		list = tips
	}
	y := float32(206)
	rh := min(52, (H-110-y)/float32(len(list)))
	for _, f := range list {
		col, fg := f.col, pure
		if themed {
			col, fg = orange, onAcc
		}
		c.Circle(56, y+rh/2, 18, col, 1)
		c.Icon(f.icon, 56, y+rh/2, 19, fg, 1)
		c.Text(88, y+rh/2-2.5, gfx.Ellipsis(Tr(f.title), 14, gfx.Semi, W-88-36), 14, gfx.Semi, 0, White, 1)
		c.Text(88, y+rh/2+14.5, gfx.Ellipsis(Tr(f.desc), 12, gfx.Reg, W-88-36), 12, gfx.Reg, 0, gray, 1)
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
		c.Circle(cx, H-85, 4, White, a)
	}
	t := Tr("Continue")
	if w.page == 1 {
		t = Tr("Get started")
	}
	bw := float32(W - 72)
	hot := w.zone(36, H-66, bw, 42, "wnext", 0)
	c.Rect(36, H-66, bw, 42, 12, blue, map[bool]float32{true: 1, false: .92}[hot])
	c.Text(W/2, H-40, t, 14.5, gfx.Semi, .5, onBlue, 1)
}

func (w *welcome) next() {
	if w.page == 1 {
		w.close = true
		return
	}
	w.page = 1
}

func (w *welcome) Down() { w.pressDown() }

func (w *welcome) Up() {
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

func (w *welcome) Wheel(d int) {}

func (w *welcome) Key(vk int, ctrl bool) bool {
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

func (w *welcome) Typed(s string) {}

func (w *welcome) Done() bool { return w.close }
