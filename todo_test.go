//go:build !windows

package main

import (
	"testing"
	"time"
)

// Lista zadań: dodawanie z klawiatury, odhaczanie, usuwanie; zrobione wczoraj znikają.
func TestTodo(t *testing.T) {
	is, _ := mk()
	at := run(is, base, .5)
	is.mouse(0, 20)
	is.openPage(pgTodo)
	at = run(is, at, 1)
	if is.w.v != todoW {
		t.Fatal("szerokość strony", is.w.v)
	}
	at = hit(t, is, at, "todoadd", 0)
	if !is.todoOn || !is.focused {
		t.Fatal("pole zadania")
	}
	for _, s := range []string{"Finish the report", "Reply to emails", "  ", "Water the plants"} {
		is.typed(s)
		is.keydown(0x0D, false)
	}
	if len(is.cfg.Todo) != 3 || is.cfg.Todo[2].Text != "Water the plants" || !is.todoOn {
		t.Fatal("dodawanie", is.cfg.Todo)
	}
	is.typed("Ola")
	is.keydown(0x1B, false) // Esc: bez dodawania
	if len(is.cfg.Todo) != 3 || is.todoOn || is.focused {
		t.Fatal("Esc", is.cfg.Todo)
	}
	at = hit(t, is, at, "todocheck", 0)
	if !is.cfg.Todo[0].Done || is.todoDone() != 1 {
		t.Fatal("odhaczanie")
	}
	at = hit(t, is, at, "tododel", 1)
	if len(is.cfg.Todo) != 2 || is.cfg.Todo[1].Text != "Water the plants" {
		t.Fatal("usuwanie", is.cfg.Todo)
	}
	// kliknięcie poza polem dopisuje to, co w nim jest
	at = hit(t, is, at, "todoadd", 0)
	is.typed("Kuba")
	at = hit(t, is, at, "todocheck", 1)
	if len(is.cfg.Todo) != 2 || !is.todoOn || !is.cfg.Todo[1].Done {
		t.Fatal("pole zostaje przy odhaczaniu", is.cfg.Todo)
	}
	is.click("nav", pgTimer)
	if len(is.cfg.Todo) != 3 || is.todoOn {
		t.Fatal("wyjście ze strony dopisuje zadanie", is.cfg.Todo)
	}
	// następnego dnia zrobione zadania znikają
	run(is, at.Add(24*time.Hour), .1)
	if len(is.cfg.Todo) != 1 || is.cfg.Todo[0].Text != "Kuba" {
		t.Fatal("nowy dzień", is.cfg.Todo)
	}
	// długa lista przewija się kółkiem nad zadaniami
	for i := 0; i < 8; i++ {
		is.cfg.Todo = append(is.cfg.Todo, task{Text: "Task"})
	}
	is.openPage(pgTodo)
	run(is, at.Add(24*time.Hour), 1)
	over(t, is, "todocheck", 0)
	is.wheel(-2)
	if is.tscroll != 2 || is.cfg.Page != pgTodo {
		t.Fatal("przewijanie", is.tscroll)
	}
}
