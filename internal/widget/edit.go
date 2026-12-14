package widget

// Proste pole tekstowe (jedna linia) i wpisywanie czasu cyframi.

import (
	"strings"
	"unicode"

	"wyspa/internal/gfx"
)

type editor struct {
	kind string // "timer" albo "reply"
	txt  []rune
	cur  int
	all  bool // zaznaczona całość
	from int  // pierwszy widoczny znak
}

func (e *editor) String() string { return string(e.txt) }

func (e *editor) wipeSel() {
	if e.all {
		e.txt, e.cur, e.all = nil, 0, false
	}
}

func (e *editor) insert(s string) {
	e.wipeSel()
	for _, r := range s {
		if e.kind == "timer" {
			if r < '0' || r > '9' || len(e.txt) >= 6 || (len(e.txt) == 0 && r == '0') {
				continue
			}
		} else if e.kind == "id" || e.kind == "secret" {
			if r <= ' ' || r > '~' || len(e.txt) >= 64 || e.kind == "id" && (r < '0' || r > '9') {
				continue
			}
		} else if e.kind == "hex" {
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) || len(e.txt) >= 6 {
				continue
			}
			r = unicode.ToUpper(r)
		} else {
			if r == '\n' || r == '\t' {
				r = ' '
			}
			if r < 32 || r == 0x7F || len(e.txt) >= 1000 || e.kind == "label" && len(e.txt) >= 60 {
				continue
			}
		}
		e.txt = append(e.txt[:e.cur:e.cur], append([]rune{r}, e.txt[e.cur:]...)...)
		e.cur++
	}
}

func (e *editor) wordLeft() int {
	i := e.cur
	for i > 0 && e.txt[i-1] == ' ' {
		i--
	}
	for i > 0 && e.txt[i-1] != ' ' {
		i--
	}
	return i
}

func (e *editor) cut(a, b int) {
	e.txt = append(e.txt[:a:a], e.txt[b:]...)
	e.cur = a
}

// key obsługuje klawisze sterujące (kody Windows).
func (e *editor) key(vk int, ctrl bool) {
	if e.all && (vk == 0x08 || vk == 0x2E) {
		e.wipeSel()
		return
	}
	switch vk {
	case 0x08: // Backspace
		if e.cur > 0 {
			a := e.cur - 1
			if ctrl {
				a = e.wordLeft()
			}
			e.cut(a, e.cur)
		}
	case 0x2E: // Delete
		if e.cur < len(e.txt) {
			e.cut(e.cur, e.cur+1)
		}
	case 0x25:
		if ctrl {
			e.cur = e.wordLeft()
		} else if !e.all {
			e.cur = max(0, e.cur-1)
		} else {
			e.cur = 0
		}
		e.all = false
	case 0x27:
		if !e.all {
			e.cur = min(len(e.txt), e.cur+1)
		}
		e.all = false
	case 0x24:
		e.cur, e.all = 0, false
	case 0x23:
		e.cur, e.all = len(e.txt), false
	case 'A':
		if ctrl && len(e.txt) > 0 {
			e.all, e.cur = true, len(e.txt)
		}
	}
	if e.kind != "reply" && e.kind != "label" {
		e.cur = len(e.txt)
	}
}

// typedSeconds zamienia wpisane cyfry na sekundy: 130 → 1:30, 10000 → 1:00:00.
func typedSeconds(d []rune) int {
	v := 0
	for _, r := range d {
		v = v*10 + int(r-'0')
	}
	return min(v/10000*3600+v/100%100*60+v%100, 24*3600-1)
}

// typedClock pokazuje cyfry tak, jak są wpisywane.
func typedClock(d []rune) string {
	s := string(d)
	if len(s) < 3 {
		s = strings.Repeat("0", 3-len(s)) + s
	}
	n := len(s)
	if n > 4 {
		return s[:n-4] + ":" + s[n-4:n-2] + ":" + s[n-2:]
	}
	return s[:n-2] + ":" + s[n-2:]
}

// visible wybiera fragment mieszczący się w polu tak, żeby kursor był widoczny.
func (e *editor) visible(size, w float32) (string, float32) {
	e.from = min(e.from, e.cur)
	for e.from < e.cur && gfx.Measure(string(e.txt[e.from:e.cur]), size, gfx.Reg) > w {
		e.from++
	}
	for e.from > 0 && gfx.Measure(string(e.txt[e.from-1:]), size, gfx.Reg) <= w {
		e.from--
	}
	end := len(e.txt)
	for end > e.cur && gfx.Measure(string(e.txt[e.from:end]), size, gfx.Reg) > w {
		end--
	}
	return string(e.txt[e.from:end]), gfx.Measure(string(e.txt[e.from:e.cur]), size, gfx.Reg)
}
