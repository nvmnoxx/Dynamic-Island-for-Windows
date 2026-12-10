package main

// Strona „Lista zadań”: zadania z odhaczaniem. Po lewej ile zrobiono dziś, po prawej lista.
// Zadania zrobione poprzedniego dnia same znikają, więc licznik zawsze dotyczy dzisiaj.

import (
	"fmt"
	"math"
	"strings"
	"time"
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

func (is *island) todoDone() int {
	n := 0
	for _, t := range is.cfg.Todo {
		if t.Done {
			n++
		}
	}
	return n
}

// todoNewDay usuwa zadania zrobione przed dzisiejszym dniem.
func (is *island) todoNewDay() {
	y, m, d := is.t.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, is.t.Location()).UnixMilli()
	out := is.cfg.Todo[:0]
	changed := false
	for _, t := range is.cfg.Todo {
		if t.Done && t.DoneAt < start {
			changed = true
			continue
		}
		out = append(out, t)
	}
	if changed {
		is.cfg.Todo = out
		is.tscroll = 0
		is.p.Save()
	}
}

func (is *island) startTodo() {
	is.todoOn = true
	is.todoEd = editor{kind: "todo"}
	is.setFocus(true)
}

// endTodo kończy wpisywanie; keep = dopisz to, co już jest w polu.
func (is *island) endTodo(keep bool) {
	if !is.todoOn {
		return
	}
	if keep {
		is.addTask()
	}
	is.todoOn = false
	is.leftAt = is.now
	is.setFocus(false)
}

// addTask dopisuje zadanie z pola i czyści pole na następne.
func (is *island) addTask() {
	s := strings.TrimSpace(is.todoEd.String())
	is.todoEd = editor{kind: "todo"}
	if s == "" || len(is.cfg.Todo) >= maxTasks {
		return
	}
	is.cfg.Todo = append(is.cfg.Todo, task{Text: s})
	is.tscroll = max(0, len(is.cfg.Todo)-todoRows) // nowe zadanie widać od razu
	is.p.Save()
}

func (is *island) clickTodo(id string, arg int) {
	l := is.cfg.Todo
	switch id {
	case "todocheck":
		if arg >= 0 && arg < len(l) {
			l[arg].Done = !l[arg].Done
			l[arg].DoneAt = 0
			if l[arg].Done {
				l[arg].DoneAt = is.now
			}
			is.p.Save()
		}
	case "tododel":
		if arg >= 0 && arg < len(l) {
			is.cfg.Todo = append(l[:arg:arg], l[arg+1:]...)
			is.tscroll = max(0, min(is.tscroll, len(is.cfg.Todo)-todoRows))
			is.p.Save()
		}
	case "todoadd":
		if !is.todoOn {
			is.startTodo()
		}
	}
}

func (is *island) todoPageH() float32 {
	return 16 + float32(todoRows+1)*(todoRowH+todoGap) + 50
}

func (is *island) pageTodo(c *canvas) {
	l := is.cfg.Todo
	c.text(22, 34, tr("To-Do"), 14, semi, 0, white, 1)
	c.text(22, 96, fmt.Sprintf("%d/%d", is.todoDone(), len(l)), 44, semi, 0, white, 1)
	c.text(22, 120, tr("Done today"), 12.5, reg, 0, gray, 1)
	if n := len(l); n > 0 { // pasek postępu
		c.rect(22, 136, 140, 5, 2.5, white, .14)
		if d := is.todoDone(); d > 0 {
			c.rect(22, 136, max(5, 140*float32(d)/float32(n)), 5, 2.5, green, 1)
		}
	}
	w := float32(todoW - todoX - 18)
	y := float32(16)
	if len(l) == 0 && !is.todoOn {
		c.text(todoX+w/2, y+70, tr("No tasks yet. Add the first one."), 13, reg, .5, gray, 1)
	}
	for i := is.tscroll; i < len(l) && i < is.tscroll+todoRows; i++ {
		t := l[i]
		hot := is.zone(todoX, y, w-36, todoRowH, "todocheck", i)
		ba := float32(.06)
		if hot {
			ba = .1
		}
		if t.Done {
			c.rect(todoX, y, w, todoRowH, 12, green, .12)
		} else {
			c.rect(todoX, y, w, todoRowH, 12, white, ba)
		}
		cx, cy := float32(todoX+18), y+todoRowH/2
		if t.Done {
			c.circle(cx, cy, 8, green, 1)
			c.icon("check", cx, cy, 12, onGreen, 1)
		} else {
			c.ring(cx, cy, 7.5, 1.6, 1, white, .7)
		}
		col, al := white, float32(1)
		if t.Done {
			col, al = gray, .9
		}
		txt := ellipsis(t.Text, 13, reg, w-36-44)
		c.text(todoX+36, cy+4.6, txt, 13, reg, 0, col, al)
		if t.Done { // przekreślenie
			c.rect(todoX+36, cy-.6, measure(txt, 13, reg), 1.3, .6, col, al)
		}
		dx := todoX + w - 18
		if is.zone(dx-14, y+3, 28, todoRowH-6, "tododel", i) {
			c.circle(dx, cy, 12, white, .12)
		}
		c.icon("x", dx, cy, 11, white, map[bool]float32{true: .9, false: .35}[hot])
		y += todoRowH + todoGap
	}
	// pole „Dodaj zadanie”: po kliknięciu wpisuje się tekst, Enter dodaje, Esc kończy
	ba := float32(.08)
	if is.zone(todoX, y, w, todoRowH, "todoadd", 0) || is.todoOn {
		ba = .14
	}
	c.rect(todoX, y, w, todoRowH, 12, white, ba)
	c.icon("plus", todoX+18, y+todoRowH/2, 13, white, .8)
	e := &is.todoEd
	if !is.todoOn || len(e.txt) == 0 {
		hint := tr("Add a task")
		if is.todoOn {
			hint = tr("Type and press Enter")
		}
		c.text(todoX+36, y+todoRowH/2+4.6, hint, 13, reg, 0, gray, 1)
	}
	if is.todoOn {
		t, cx := e.visible(13, w-50)
		if e.all && t != "" {
			c.rect(todoX+34, y+7, measure(t, 13, reg)+4, 20, 4, blue, .6)
		}
		c.text(todoX+36, y+todoRowH/2+4.6, t, 13, reg, 0, white, 1)
		if !e.all && math.Mod(is.anim, 1) < .55 {
			c.rect(todoX+36+cx, y+8, 1.6, 18, .8, white, 1)
		}
	}
	if n := len(l); n > todoRows { // pasek przewijania
		h := float32(todoRows*(todoRowH+todoGap)) - todoGap
		c.rect(todoW-10, 16, 3, h, 1.5, white, .1)
		c.rect(todoW-10, 16+h*float32(is.tscroll)/float32(n), 3, h*todoRows/float32(n), 1.5, white, .4)
	}
}
