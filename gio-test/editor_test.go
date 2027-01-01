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

// After Add, the details close so the new task is seen in the list, and a message confirms it.
func TestAddClosesDetails(t *testing.T) {
	x := newTester(t)
	x.u.goTo(viewTasks, "")
	x.settle()
	x.click(addHint)
	x.typeText("Buy milk")
	x.click("Details")
	x.click("Add")
	if x.u.details.open {
		t.Error("details are still open after Add")
	}
	if got := x.only("Buy milk"); got.Title != "Buy milk" {
		t.Errorf("task = %+v", got)
	}
	if n := len(x.u.toasts); n == 0 || x.u.toasts[n-1].title != "Task added" {
		t.Error("no message after Add")
	}
}
