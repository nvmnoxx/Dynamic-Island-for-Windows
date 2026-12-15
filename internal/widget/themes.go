package widget

// Motywy: gotowe zestawy wyglądu (tło, akcent, czcionka, okładka) i własne, zapisane z bieżącego wyglądu.
// Własne motywy można wyeksportować do pliku .json i zaimportować na innym komputerze. Plik zawiera
// tylko kolory, czcionkę i nazwy, nic więcej z ustawień.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"wyspa/internal/gfx"
	"wyspa/internal/version"
)

type theme struct {
	Name   string `json:"nazwa"`
	Bg     string `json:"tlo"`
	Accent string `json:"akcent"`
	Font   int    `json:"czcionka"`
	Round  bool   `json:"okragla_okladka"`
	Grad   int    `json:"gradient,omitempty"` // tło jako gradient (kierunek), 0: jeden kolor
	Bg2    string `json:"tlo2,omitempty"`     // drugi kolor gradientu
}

// builtinThemes: gotowe motywy w oknie ustawień. Pierwszy to domyślny wygląd wyspy.
var builtinThemes = []theme{
	{"Default", "000000", "FF9F0A", gfx.FamSystem, false, 0, ""},
	{"Lime Night", "10120C", "C6E64A", gfx.FamSystem, true, 0, ""},
	{"Deep Sea", "0B1A2C", "5AA9FF", gfx.FamSystem, false, 0, ""},
	{"Nothing", "000000", "D71921", gfx.FamNothing, false, 0, ""},
	{"Nothing Light", "F2F2F2", "D71921", gfx.FamNothing, false, 0, ""},
	{"Space", "121214", "E4E4E7", gfx.FamMono, true, 0, ""},
	{"Aurora", "0B1F33", "7CF5C8", gfx.FamSystem, true, gfx.GradDiagonal, "2D1B69"},
	{"Sunset", "2A0F2E", "FFB86B", gfx.FamSystem, false, gfx.GradVertical, "5C1E1E"},
}

const (
	maxThemes    = 24 // tyle własnych motywów
	maxThemeName = 32 // znaków w nazwie
)

// lookTheme: motyw z bieżącego wyglądu.
func lookTheme(name string, l *look) theme {
	t := theme{name, strings.ToUpper(l.Bg), strings.ToUpper(l.Accent), l.Font, l.Round, l.Grad, ""}
	if l.Grad != gfx.GradOff {
		t.Bg2 = strings.ToUpper(l.Bg2)
	}
	return t
}

// themeName: nazwa do wyświetlenia (gotowy „Default” tłumaczymy, resztę zostawiamy).
func themeName(t theme) string {
	if t.Name == "Default" {
		return Tr("Default")
	}
	return t.Name
}

// sameLook: motyw t wygląda dokładnie tak jak bieżące ustawienia.
func (t theme) sameLook(l *look) bool {
	same := strings.EqualFold(t.Bg, l.Bg) && strings.EqualFold(t.Accent, l.Accent) && t.Font == l.Font && t.Round == l.Round && t.Grad == l.Grad
	return same && (t.Grad == gfx.GradOff || strings.EqualFold(t.Bg2, l.Bg2))
}

// valid: kolory i czcionka mają sens; nazwa przycięta i bez znaków sterujących.
func (t *theme) valid() bool {
	if _, ok := parseHex(t.Bg); !ok {
		return false
	}
	if _, ok := parseHex(t.Accent); !ok {
		return false
	}
	if t.Font < 0 || t.Font >= gfx.FamN || t.Grad < gfx.GradOff || t.Grad > gfx.GradDiagonal {
		return false
	}
	if _, ok := parseHex(t.Bg2); t.Grad != gfx.GradOff && !ok {
		return false
	}
	if t.Grad == gfx.GradOff {
		t.Bg2 = ""
	}
	t.Bg, t.Accent, t.Bg2 = strings.ToUpper(t.Bg), strings.ToUpper(t.Accent), strings.ToUpper(t.Bg2)
	t.Name = cleanName(t.Name)
	return t.Name != ""
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 0x7F {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	for utf8.RuneCountInString(s) > maxThemeName {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	return strings.TrimSpace(s)
}

// applyTheme ustawia wygląd z motywu (pozostałe ustawienia wyglądu zostają).
func (is *Island) applyTheme(t theme) {
	l := &is.Cfg.Look
	l.Bg, l.Accent, l.Font, l.Round, l.Grad = t.Bg, t.Accent, t.Font, t.Round, t.Grad
	if t.Grad != gfx.GradOff {
		l.Bg2 = t.Bg2
	}
	l.fix()
	is.p.Save()
}

// saveTheme zapisuje bieżący wygląd jako nowy własny motyw i zwraca jego numer (-1: brak miejsca).
func (is *Island) saveTheme() int {
	if len(is.Cfg.Themes) >= maxThemes {
		return -1
	}
	l := &is.Cfg.Look
	n := 1
	for {
		name := fmt.Sprintf(Tr("My theme %d"), n)
		if !is.hasTheme(name) {
			is.Cfg.Themes = append(is.Cfg.Themes, lookTheme(name, l))
			is.p.Save()
			return len(is.Cfg.Themes) - 1
		}
		n++
	}
}

func (is *Island) hasTheme(name string) bool {
	for _, t := range is.Cfg.Themes {
		if strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

func (is *Island) renameTheme(i int, name string) {
	if name = cleanName(name); name != "" && i >= 0 && i < len(is.Cfg.Themes) {
		is.Cfg.Themes[i].Name = name
		is.p.Save()
	}
}

func (is *Island) deleteTheme(i int) {
	if i >= 0 && i < len(is.Cfg.Themes) {
		is.Cfg.Themes = append(is.Cfg.Themes[:i:i], is.Cfg.Themes[i+1:]...)
		is.p.Save()
	}
}

// themeFile: zawartość pliku z motywami.
type themeFile struct {
	App    string  `json:"program"`
	Themes []theme `json:"motywy"`
}

// exportThemes: własne motywy w formacie pliku; bez własnych eksportujemy bieżący wygląd.
func (is *Island) exportThemes() []byte {
	l := &is.Cfg.Look
	list := is.Cfg.Themes
	if len(list) == 0 {
		list = []theme{lookTheme(Tr("My theme"), l)}
	}
	b, _ := json.MarshalIndent(themeFile{version.Name, list}, "", "  ")
	return b
}

var errNoThemes = errors.New("no themes in this file")

// importThemes dodaje motywy z pliku (także sam motyw albo lista motywów); zwraca, ile doszło.
func (is *Island) importThemes(b []byte) (int, error) {
	var f themeFile
	if err := json.Unmarshal(b, &f); err != nil || len(f.Themes) == 0 {
		var list []theme
		if json.Unmarshal(b, &list) != nil {
			var one theme
			if json.Unmarshal(b, &one) != nil || one.Bg == "" {
				return 0, errNoThemes
			}
			list = []theme{one}
		}
		f.Themes = list
	}
	n := 0
	for _, t := range f.Themes {
		if !t.valid() || len(is.Cfg.Themes) >= maxThemes {
			continue
		}
		dup := false
		for _, o := range is.Cfg.Themes {
			if strings.EqualFold(o.Name, t.Name) && o.sameLook(&look{Bg: t.Bg, Accent: t.Accent, Font: t.Font, Round: t.Round, Grad: t.Grad, Bg2: t.Bg2}) {
				dup = true
			}
		}
		if dup {
			continue
		}
		for base, k := t.Name, 2; is.hasTheme(t.Name); k++ { // ta sama nazwa, inny wygląd: dopisujemy numer
			t.Name = cleanName(fmt.Sprintf("%s %d", base, k))
		}
		is.Cfg.Themes = append(is.Cfg.Themes, t)
		n++
	}
	if n == 0 && len(f.Themes) > 0 {
		for _, t := range f.Themes {
			if t.valid() {
				return 0, nil // wszystkie już są
			}
		}
		return 0, errNoThemes
	}
	if n > 0 {
		is.p.Save()
	}
	return n, nil
}

// FileOpened: plik wybrany w oknie „Otwórz” (import motywów).
func (is *Island) FileOpened(b []byte, err error) {
	if err != nil {
		is.themeMsg = Tr("Couldn't read the file.")
		return
	}
	n, err := is.importThemes(b)
	switch {
	case err != nil:
		is.themeMsg = Tr("This file has no themes.")
	case n == 0:
		is.themeMsg = Tr("These themes are already here.")
	default:
		is.themeMsg = fmt.Sprintf(Tr("Imported themes: %d"), n)
	}
}

// FileSaved: wynik zapisu w oknie „Zapisz jako” (eksport motywów).
func (is *Island) FileSaved(err error) {
	if err != nil {
		is.themeMsg = Tr("Couldn't save the file.")
		return
	}
	is.themeMsg = Tr("Themes exported.")
}

// drawThemeCard: podgląd motywu: okładka, „Aa” w czcionce motywu, przycisk odtwarzania i pasek postępu
// (w stylu Nothing z kropek), wszystko w kolorach motywu.
func drawThemeCard(c *gfx.Canvas, t theme, x, y, w, h float32, sel, hot bool) {
	bg, _ := parseHex(t.Bg)
	acc, _ := parseHex(t.Accent)
	fg := pure
	if lum(bg) > .55 {
		fg = gfx.RGB{R: 18, G: 18, B: 20}
	}
	switch {
	case sel:
		c.Rect(x-3, y-3, w+6, h+6, 15, blue, 1)
		c.Rect(x-1, y-1, w+2, h+2, 13, SwBg(), 1)
	case hot:
		c.Rect(x-1, y-1, w+2, h+2, 13, White, .28)
	default:
		c.Rect(x-1, y-1, w+2, h+2, 13, White, .12)
	}
	bg2, _ := parseHex(t.Bg2)
	c.GradRect(x, y, w, h, 12, bg, bg2, t.Grad, 1)
	if t.Grad != gfx.GradOff {
		bg = blend(bg, bg2, .5)
		if lum(bg) > .55 {
			fg = gfx.RGB{R: 18, G: 18, B: 20}
		} else {
			fg = pure
		}
	}
	// okładka: dwukolorowa, okrągła albo kwadratowa
	ax, ay, as := x+11, y+11, float32(24)
	light, dark := blend(acc, pure, .45), blend(acc, gfx.RGB{}, .35)
	if t.Font == gfx.FamNothing {
		light, dark = blend(acc, pure, .25), blend(acc, gfx.RGB{}, .55)
	}
	if t.Round {
		c.Circle(ax+as/2, ay+as/2, as/2, dark, 1)
		c.Pie(ax+as/2, ay+as/2, as/2, .62, 1.12, light)
	} else {
		c.Rect(ax, ay, as, as, 6, dark, 1)
		c.Rect(ax, ay, as, as/2+2, 6, light, 1)
		c.Rect(ax, ay+as/2-4, as, 6, 0, light, 1)
		c.Rect(ax, ay+as/2, as, as/2, 6, dark, 1)
	}
	gfx.WithFamily(t.Font, func() {
		c.Text(ax+as+8, ay+as/2+6, "Aa", 17, gfx.Semi, 0, fg, 1)
	})
	// przycisk odtwarzania w kolorze akcentu
	px, py := x+w-20, ay+as/2
	c.Circle(px, py, 10, acc, 1)
	on := gfx.RGB{}
	if lum(acc) < .42 {
		on = pure
	}
	c.Icon("play", px+.8, py, 9, on, 1)
	// pasek postępu
	by := y + h - 15
	if t.Font == gfx.FamNothing {
		n := 14
		step := (w - 24) / float32(n-1)
		for i := 0; i < n; i++ {
			if i < 6 {
				c.Circle(x+12+float32(i)*step, by, 1.7, acc, 1)
			} else {
				c.Circle(x+12+float32(i)*step, by, 1.4, fg, .3)
			}
		}
		return
	}
	bw := w - 24
	c.Rect(x+12, by-1.5, bw, 3, 1.5, fg, .22)
	c.Rect(x+12, by-1.5, bw*.42, 3, 1.5, acc, 1)
	c.Circle(x+12+bw*.42, by, 4, acc, 1)
}
