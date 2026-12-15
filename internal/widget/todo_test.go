//go:build !windows

package widget

import (
	"testing"
	"time"
)

// Lista zadań: dodawanie z klawiatury, odhaczanie, usuwanie; zrobione wczoraj znikają.
func TestTodo(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.Mouse(0, 20)
	is.openPage(pgTodo)
	at = run(is, at, 1)
	if is.W.v != todoW {
		t.Fatal("szerokość strony", is.W.v)
	}
	at = hit(t, is, at, "todoadd", 0)
	if !is.todoOn || !is.Focused {
		t.Fatal("pole zadania")
	}
	for _, s := range []string{"Finish the report", "Reply to emails", "  ", "Water the plants"} {
		is.Typed(s)
		is.Keydown(0x0D, false)
	}
	if len(is.Cfg.Todo) != 3 || is.Cfg.Todo[2].Text != "Water the plants" || !is.todoOn {
		t.Fatal("dodawanie", is.Cfg.Todo)
	}
	is.Typed("Ola")
	is.Keydown(0x1B, false) // Esc: bez dodawania
	if len(is.Cfg.Todo) != 3 || is.todoOn || is.Focused {
		t.Fatal("Esc", is.Cfg.Todo)
	}
	at = hit(t, is, at, "todocheck", 0)
	if !is.Cfg.Todo[0].Done || is.todoDone() != 1 {
		t.Fatal("odhaczanie")
	}
	at = hit(t, is, at, "tododel", 1)
	if len(is.Cfg.Todo) != 2 || is.Cfg.Todo[1].Text != "Water the plants" {
		t.Fatal("usuwanie", is.Cfg.Todo)
	}
	// kliknięcie poza polem dopisuje to, co w nim jest
	at = hit(t, is, at, "todoadd", 0)
	is.Typed("Kuba")
	at = hit(t, is, at, "todocheck", 1)
	if len(is.Cfg.Todo) != 2 || !is.todoOn || !is.Cfg.Todo[1].Done {
		t.Fatal("pole zostaje przy odhaczaniu", is.Cfg.Todo)
	}
	is.Click("nav", PgTimer)
	if len(is.Cfg.Todo) != 3 || is.todoOn {
		t.Fatal("wyjście ze strony dopisuje zadanie", is.Cfg.Todo)
	}
	// następnego dnia zrobione zadania znikają
	run(is, at.Add(24*time.Hour), .1)
	if len(is.Cfg.Todo) != 1 || is.Cfg.Todo[0].Text != "Kuba" {
		t.Fatal("nowy dzień", is.Cfg.Todo)
	}
	// długa lista przewija się kółkiem nad zadaniami
	for i := 0; i < 8; i++ {
		is.Cfg.Todo = append(is.Cfg.Todo, task{Text: "Task"})
	}
	is.openPage(pgTodo)
	run(is, at.Add(24*time.Hour), 1)
	over(t, is, "todocheck", 0)
	is.Wheel(-2)
	if is.tscroll != 2 || is.Cfg.Page != pgTodo {
		t.Fatal("przewijanie", is.tscroll)
	}
}
