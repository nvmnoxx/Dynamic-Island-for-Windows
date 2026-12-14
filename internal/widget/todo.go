package widget

// Strona „Lista zadań”: zadania z odhaczaniem. Po lewej ile zrobiono dziś, po prawej lista.
// Zadania zrobione poprzedniego dnia same znikają, więc licznik zawsze dotyczy dzisiaj.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"wyspa/internal/gfx"
)

// task: jedno zadanie z listy.
type task struct {
	Text   string `json:"tekst"`
	Done   bool   `json:"zrobione"`
	DoneAt int64  `json:"zrobione_o,omitempty"` // ms
}

const (
	todoW    = 520 // szerokość strony
	todoRows = 4   // tyle zadań widać naraz
	todoRowH = 34
	todoGap  = 4
	todoX    = 190 // początek listy
	maxTasks = 50
)

func (is *Island) todoDone() int {
	n := 0
	for _, t := range is.Cfg.Todo {
		if t.Done {
			n++
		}
	}
	return n
}

// todoNewDay usuwa zadania zrobione przed dzisiejszym dniem.
func (is *Island) todoNewDay() {
	y, m, d := is.t.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, is.t.Location()).UnixMilli()
	out := is.Cfg.Todo[:0]
	changed := false
	for _, t := range is.Cfg.Todo {
		if t.Done && t.DoneAt < start {
			changed = true
			continue
		}
		out = append(out, t)
	}
	if changed {
		is.Cfg.Todo = out
		is.tscroll = 0
		is.p.Save()
	}
}

func (is *Island) startTodo() {
	is.todoOn = true
	is.todoEd = editor{kind: "todo"}
	is.setFocus(true)
}

// endTodo kończy wpisywanie; keep = dopisz to, co już jest w polu.
func (is *Island) endTodo(keep bool) {
	if !is.todoOn {
		return
	}
	if keep {
		is.addTask()
	}
	is.todoOn = false
	is.LeftAt = is.Now
	is.setFocus(false)
}

// addTask dopisuje zadanie z pola i czyści pole na następne.
func (is *Island) addTask() {
	s := strings.TrimSpace(is.todoEd.String())
	is.todoEd = editor{kind: "todo"}
	if s == "" || len(is.Cfg.Todo) >= maxTasks {
		return
	}
	is.Cfg.Todo = append(is.Cfg.Todo, task{Text: s})
	is.tscroll = max(0, len(is.Cfg.Todo)-todoRows) // nowe zadanie widać od razu
	is.p.Save()
}

func (is *Island) clickTodo(id string, arg int) {
	l := is.Cfg.Todo
	switch id {
	case "todocheck":
		if arg >= 0 && arg < len(l) {
			l[arg].Done = !l[arg].Done
			l[arg].DoneAt = 0
			if l[arg].Done {
				l[arg].DoneAt = is.Now
			}
			is.p.Save()
		}
	case "tododel":
		if arg >= 0 && arg < len(l) {
			is.Cfg.Todo = append(l[:arg:arg], l[arg+1:]...)
			is.tscroll = max(0, min(is.tscroll, len(is.Cfg.Todo)-todoRows))
			is.p.Save()
		}
	case "todoadd":
		if !is.todoOn {
			is.startTodo()
		}
	}
}

func (is *Island) todoPageH() float32 {
	return 16 + float32(todoRows+1)*(todoRowH+todoGap) + 50
}

func (is *Island) pageTodo(c *gfx.Canvas) {
	l := is.Cfg.Todo
	c.Text(22, 34, Tr("To-Do"), 14, gfx.Semi, 0, White, 1)
	c.Text(22, 96, fmt.Sprintf("%d/%d", is.todoDone(), len(l)), 44, gfx.Semi, 0, White, 1)
	c.Text(22, 120, Tr("Done today"), 12.5, gfx.Reg, 0, gray, 1)
	if n := len(l); n > 0 { // pasek postępu
		c.Rect(22, 136, 140, 5, 2.5, White, .14)
		if d := is.todoDone(); d > 0 {
			c.Rect(22, 136, max(5, 140*float32(d)/float32(n)), 5, 2.5, green, 1)
		}
	}
	w := float32(todoW - todoX - 18)
	y := float32(16)
	if len(l) == 0 && !is.todoOn {
		c.Text(todoX+w/2, y+70, Tr("No tasks yet. Add the first one."), 13, gfx.Reg, .5, gray, 1)
	}
	for i := is.tscroll; i < len(l) && i < is.tscroll+todoRows; i++ {
		t := l[i]
		hot := is.zone(todoX, y, w-36, todoRowH, "todocheck", i)
		ba := float32(.06)
		if hot {
			ba = .1
		}
		if t.Done {
			c.Rect(todoX, y, w, todoRowH, 12, green, .12)
		} else {
			c.Rect(todoX, y, w, todoRowH, 12, White, ba)
		}
		cx, cy := float32(todoX+18), y+todoRowH/2
		if t.Done {
			c.Circle(cx, cy, 8, green, 1)
			c.Icon("check", cx, cy, 12, onGreen, 1)
		} else {
			c.Ring(cx, cy, 7.5, 1.6, 1, White, .7)
		}
		col, al := White, float32(1)
		if t.Done {
			col, al = gray, .9
		}
		txt := gfx.Ellipsis(t.Text, 13, gfx.Reg, w-36-44)
		c.Text(todoX+36, cy+4.6, txt, 13, gfx.Reg, 0, col, al)
		if t.Done { // przekreślenie
			c.Rect(todoX+36, cy-.6, gfx.Measure(txt, 13, gfx.Reg), 1.3, .6, col, al)
		}
		dx := todoX + w - 18
		if is.zone(dx-14, y+3, 28, todoRowH-6, "tododel", i) {
			c.Circle(dx, cy, 12, White, .12)
		}
		c.Icon("x", dx, cy, 11, White, map[bool]float32{true: .9, false: .35}[hot])
		y += todoRowH + todoGap
	}
	// pole „Dodaj zadanie”: po kliknięciu wpisuje się tekst, Enter dodaje, Esc kończy
	ba := float32(.08)
	if is.zone(todoX, y, w, todoRowH, "todoadd", 0) || is.todoOn {
		ba = .14
	}
	c.Rect(todoX, y, w, todoRowH, 12, White, ba)
	c.Icon("plus", todoX+18, y+todoRowH/2, 13, White, .8)
	e := &is.todoEd
	if !is.todoOn || len(e.txt) == 0 {
		hint := Tr("Add a task")
		if is.todoOn {
			hint = Tr("Type and press Enter")
		}
		c.Text(todoX+36, y+todoRowH/2+4.6, hint, 13, gfx.Reg, 0, gray, 1)
	}
	if is.todoOn {
		t, cx := e.visible(13, w-50)
		if e.all && t != "" {
			c.Rect(todoX+34, y+7, gfx.Measure(t, 13, gfx.Reg)+4, 20, 4, blue, .6)
		}
		c.Text(todoX+36, y+todoRowH/2+4.6, t, 13, gfx.Reg, 0, White, 1)
		if !e.all && math.Mod(is.anim, 1) < .55 {
			c.Rect(todoX+36+cx, y+8, 1.6, 18, .8, White, 1)
		}
	}
	if n := len(l); n > todoRows { // pasek przewijania
		h := float32(todoRows*(todoRowH+todoGap)) - todoGap
		c.Rect(todoW-10, 16, 3, h, 1.5, White, .1)
		c.Rect(todoW-10, 16+h*float32(is.tscroll)/float32(n), 3, h*todoRows/float32(n), 1.5, White, .4)
	}
}
