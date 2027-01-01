package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/widget"

	"todo-calendar/internal/model"
)

func (x *tester) ctrl(name key.Name) {
	x.r.Queue(key.Event{Name: name, Modifiers: key.ModCtrl, State: key.Press}, key.Event{Name: name, Modifiers: key.ModCtrl, State: key.Release})
	x.frames()
}

func TestDeleteWord(t *testing.T) {
	for _, c := range []struct {
		text string // | is the cursor
		back bool
		want string
	}{
		{"hello big world|", true, "hello big |"},
		{"hello big  |world", true, "hello |world"},
		{"ሰላም ዓለም|", true, "ሰላም |"},
		{"one\n|two", true, "one|two"},
		{"one\n  |two", true, "one\n|two"},
		{"|one", true, "|one"},
		{"one| two three", false, "one| three"},
		{"one|", false, "one|"},
	} {
		var ed widget.Editor
		before, after, _ := strings.Cut(c.text, "|")
		ed.SetText(before + after)
		ed.SetCaret(runes(before), runes(before))
		deleteWord(&ed, c.back)
		at, _ := ed.Selection()
		got := []rune(ed.Text())
		if s := string(got[:at]) + "|" + string(got[at:]); s != c.want {
			t.Errorf("%q: got %q, want %q", c.text, s, c.want)
		}
	}
}

func TestNote(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	x.click("Open Trip")
	x.settle()
	x.click("Add a short note…")
	note := &x.u.form.note
	want := func(s string) {
		t.Helper()
		if note.Text() != s {
			t.Fatalf("note is %q, want %q", note.Text(), s)
		}
	}
	x.typeText("-")
	x.typeText(" ")
	x.typeText("bread and milk")
	x.ctrl(key.NameDeleteBackward)
	want("• bread and ")
	x.typeText("tea")
	x.key(key.NameReturn)
	x.typeText("eggs")
	want("• bread and tea\n• eggs")
	x.key(key.NameReturn)
	x.key(key.NameReturn) // an empty item ends the list
	want("• bread and tea\n• eggs\n")

	note.SetCaret(0, note.Len()-1)
	x.click("Numbers")
	want("1. bread and tea\n2. eggs\n")
	note.SetCaret(runes("1. bread and tea"), runes("1. bread and tea"))
	x.key(key.NameReturn)
	x.typeText("jam")
	want("1. bread and tea\n2. jam\n3. eggs\n")
	x.ctrl("Z")
	x.ctrl("Z")
	want("1. bread and tea\n2. eggs\n")
	note.SetCaret(0, note.Len()-1)
	x.click("Numbers")
	want("bread and tea\neggs\n")
	x.click("Bullets")
	x.click("Save")
	if got := x.only("Trip").Note; got != "bread and tea\n• eggs" && got != "• bread and tea\n• eggs" {
		t.Errorf("saved %q", got)
	}
}

func TestSubNotes(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	x.click("Open Trip")
	x.settle()
	x.click("Add a short note…")
	note := &x.u.form.note
	want := func(s string) {
		t.Helper()
		if note.Text() != s {
			t.Fatalf("note is %q, want %q", note.Text(), s)
		}
	}
	// As the window does it: the focus moves on when nothing takes the key
	tab := func(mod key.Modifiers, dir key.FocusDirection) {
		x.settle()
		x.r.WakeupTime() // drops the one of the blinking caret
		x.r.Queue(input.SystemEvent{Event: key.Event{Name: key.NameTab, Modifiers: mod, State: key.Press}})
		if _, taken := x.r.WakeupTime(); !taken {
			x.r.MoveFocus(dir)
		}
		x.frames()
	}
	in := func() { tab(0, key.FocusForward) }
	out := func() { tab(key.ModShift, key.FocusBackward) }
	x.typeText("food")
	in() // nothing above it
	want("food")
	x.key(key.NameReturn)
	in()
	in() // only one level below the line above
	x.typeText("-")
	x.typeText(" ")
	x.typeText("bread")
	x.key(key.NameReturn)
	x.typeText("milk")
	want("food\n    • bread\n    • milk")
	out()
	want("food\n    • bread\n• milk")
	x.ctrl("Z")
	want("food\n    • bread\n    • milk")
	if s := note.SelectedText(); s != "    " { // typing now must not replace the whole line
		t.Errorf("undo selected %q", s)
	}
	note.SetCaret(note.Len(), note.Len())
	x.key(key.NameReturn)
	x.key(key.NameReturn) // an empty sub-note goes one level out
	want("food\n    • bread\n    • milk\n• ")

	note.SetText("1. a\n2. b\n    1. c\n3. d")
	note.SetCaret(6, 6)
	x.frames()
	in() // takes its sub-note along
	want("1. a\n    1. b\n        1. c\n2. d")
	out()
	want("1. a\n2. b\n    1. c\n3. d")
	note.SetCaret(4, 4)
	x.key(key.NameReturn)
	want("1. a\n2. \n3. b\n    1. c\n4. d")
	x.ctrl("Z")

	note.SetCaret(0, 0)
	x.frames()
	out() // not a sub-note, so it leaves the field
	if x.u.form == nil || x.r.Source().Focused(note) {
		t.Error("Shift+Tab does not leave the note")
	}
	x.click("Save")
	if got := x.only("Trip").Note; got != "1. a\n2. b\n    1. c\n3. d" {
		t.Errorf("saved %q", got)
	}
}

func TestRepeatPicker(t *testing.T) {
	x := newTester(t) // today is Thursday
	x.task(model.TaskInput{Title: "Gym", StartDate: "2026-12-31"})
	x.click("Open Gym")
	x.settle()
	x.click("Repeat: None")
	x.click("Weekly")
	x.click("Repeat on Monday")
	x.click("Repeat on Tuesday")
	x.click("Repeat on Thursday") // removes the day of its date
	if x.u.form.start != "2027-01-04" {
		t.Errorf("starts on %s", x.u.form.start)
	}
	x.click("Save")
	if g := x.only("Gym"); g.Recurrence != "weekly:1,2" || g.StartDate != "2027-01-04" {
		t.Errorf("saved %+v", g)
	}
	x.click("Show All Tasks")
	x.settle()
	x.click("Open Gym")
	x.settle()
	x.click("Repeat: Weekly")
	x.click("Monthly")
	x.click("Repeat on day 15")
	x.click("Save")
	if g := x.only("Gym"); g.Recurrence != "monthly:4,15" {
		t.Errorf("saved %+v", g)
	}
	if s := repeatText("weekly:0,1,3", 1); s != "Mon, Wed, Sun" {
		t.Error(s)
	}
}

func TestLongSubtaskWraps(t *testing.T) {
	x := newTester(t)
	task := x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	long := strings.Repeat("a long subtask ", 12)
	if _, err := x.u.st.AddSubtask(task.ID, long); err != nil {
		t.Fatal(err)
	}
	x.u.refresh()
	x.click("Open Trip")
	x.settle()
	if b, ok := x.bounds("Subtask title"); !ok || b.Dy() < 40 {
		t.Errorf("one line high: %v %v", b, ok)
	}
	x.click("Subtask title")
	x.key(key.NameEnd)
	x.u.subEditor("form" + x.only("Trip").Subtasks[0].ID).ed.Insert("\nend") // as pasting does
	x.frames()
	x.key(key.NameReturn)
	x.frames()
	if s := x.only("Trip").Subtasks[0].Title; strings.Contains(s, "\n") || !strings.Contains(s, "end") {
		t.Errorf("saved %q", s)
	}
}

func TestNarrowWindow(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	for _, size := range []image.Point{{340, 340}, {384, 1000}, {640, 1000}, {640, 360}, {860, 560}} {
		x.size = size
		for _, view := range []string{viewHome, viewTasks, viewToday, viewSettings} {
			x.u.goTo(view, "")
			x.settle()
		}
	}
	x.size = image.Pt(384, 1000)
	x.u.goTo(viewHome, "")
	x.settle()
	for _, name := range []string{"Next month", "Show All Tasks", "Hide done tasks", "Add"} {
		if _, ok := x.find(name); !ok {
			t.Errorf("%q does not fit", name)
		}
	}
	x.click("Show sidebar")
	x.settle()
	x.click("Task List")
	x.settle()
	if x.u.view != viewTasks || x.u.sideOpen || x.u.prefs.SidebarHidden {
		t.Error("the sidebar over the page did not open the page and close")
	}
}

func TestLaterTasks(t *testing.T) {
	x := newTester(t) // today is 2026-12-31
	x.task(model.TaskInput{Title: "Soon", StartDate: "2027-01-10"})
	x.task(model.TaskInput{Title: "Plan", StartDate: "2027-01-11"})
	x.task(model.TaskInput{Title: "Old", StartDate: "2026-10-01"})
	x.task(model.TaskInput{Title: "Undated"})
	shown := func(name string) bool { _, ok := x.find("Open " + name); return ok }
	check := func(plan bool) {
		t.Helper()
		x.settle()
		if !shown("Soon") || !shown("Old") || !shown("Undated") || shown("Plan") != plan {
			t.Errorf("wrong tasks in %s, plan should be shown: %v", x.u.view, plan)
		}
	}
	x.u.goTo(viewTasks, "")
	check(false)
	x.click("Show tasks more than 10 days away")
	check(true)
	if again := newUI(x.u.st, x.u.th.Shaper, x.u.clock); !again.prefs.ShowLater {
		t.Error("the switch is not remembered")
	}
	x.click("Hide tasks more than 10 days away")
	x.u.anchor = "2026-10-01" // the calendar shows another month, so only the panel has the tasks
	x.u.goTo(viewHome, "")
	x.settle()
	x.click("Show All Tasks")
	if x.settle(); !shown("Soon") || shown("Plan") {
		t.Error("the panel shows the wrong tasks")
	}
	x.u.anchor = "2027-01-11"
	if x.settle(); !shown("Plan") {
		t.Error("the calendar must still show the plan")
	}
}

func TestDeleteWordInTaskBoxes(t *testing.T) {
	x := newTester(t)
	check := func(where, field string, ed *widget.Editor) {
		t.Helper()
		x.settle()
		x.click(field)
		x.typeText("Call the bank")
		x.ctrl(key.NameDeleteBackward)
		if ed.Text() != "Call the " {
			t.Errorf("%s: %q", where, ed.Text())
		}
		ed.SetText("")
	}
	check("panel", "Add task for today…", &x.u.panelAdd.ed)
	x.u.openDay(x.u.today)
	check("calendar day", "Task title…", &x.u.dayAdd.ed)
	x.u.goTo(viewTasks, "")
	check("page", "Add a task, like Call Abel tomorrow 3pm", &x.u.pageAdd.ed)
	x.u.goTo(viewSearch, "")
	check("search", "Search tasks…", &x.u.searchEd)
	x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	x.u.goTo(viewTasks, "")
	x.settle()
	x.click("Open Trip")
	x.u.form.title.SetText("")
	check("title", "Task title", &x.u.form.title)
	check("subtask", "Add a subtask and press Enter…", &x.u.subEditor("formnew:"+x.u.form.id).ed)
}

// The Gregorian calendar must not show Ethiopian months, not even in English letters.
func TestNoEthiopianMonthsInGregorian(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "Trip", StartDate: "2026-12-31"})
	for _, view := range []string{viewHome, viewCalendar, viewToday, viewTasks} {
		x.u.goTo(view, "")
		x.settle()
		for _, n := range x.r.AppendSemantics(nil) {
			for _, month := range []string{"Tah", "Hid ", "Hidar", "E.C."} {
				if strings.Contains(n.Desc.Label, month) {
					t.Errorf("%s shows %q", view, n.Desc.Label)
				}
			}
		}
	}
	s := x.u.settings
	if d := displayDate("2026-12-31", s, true); d != "Thursday, December 31, 2026" {
		t.Error(d)
	}
	if main, other := longDate("2026-12-31", s); main != "Thursday, December 31" || other != "2026" {
		t.Error(main, other)
	}
}
