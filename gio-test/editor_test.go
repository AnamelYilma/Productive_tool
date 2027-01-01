package main

import (
	"testing"

	"gioui.org/layout"

	"todo-calendar/internal/model"
)

// Changes in the task editor are saved when it closes, not only when Save is pressed.
func TestEditorSavesOnClose(t *testing.T) {
	x := newTester(t)
	id := x.task(model.TaskInput{Title: "Old", StartDate: "2026-12-31", DateType: model.DateTypeDeadline}).ID
	x.u.refresh()
	x.u.open(id)
	x.u.form.title.SetText("New")
	x.u.escape(layout.Context{}) // Escape closes the editor
	if x.u.form != nil {
		t.Fatal("editor is still open")
	}
	x.u.refresh()
	if got := x.u.task(id); got == nil || got.Title != "New" {
		t.Fatalf("title after close = %+v, want New", got)
	}
}

// Cancel still throws the changes away.
func TestEditorCancelDiscards(t *testing.T) {
	x := newTester(t)
	id := x.task(model.TaskInput{Title: "Old", StartDate: "2026-12-31", DateType: model.DateTypeDeadline}).ID
	x.u.refresh()
	x.u.open(id)
	x.u.form.title.SetText("New")
	x.u.form = nil // what the Cancel button does
	x.u.refresh()
	if got := x.u.task(id); got == nil || got.Title != "Old" {
		t.Fatalf("title after cancel = %+v, want Old", got)
	}
}
