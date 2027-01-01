package main

import (
	"database/sql"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"todo-calendar/internal/model"
	"todo-calendar/internal/store"
)

func TestMonthGrid(t *testing.T) {
	for _, c := range []struct {
		anchor, system, heading, sub, first, last string
		start                                     int
	}{
		{"2026-12-31", "gregorian", "December 2026", "", "2026-11-30", "2027-01-03", 1},
		{"2026-12-31", "gregorian", "December 2026", "", "2026-11-29", "2027-01-02", 0},
		{"2026-06-15", "gregorian", "June 2026", "", "2026-06-01", "2026-07-05", 1},
		{"2026-12-31", "ethiopian", "Tahsas 2019", "Dec 2026 – Jan 2027", "2026-12-07", "2027-01-10", 1},
	} {
		g := newMonthGrid(c.anchor, c.system, c.start)
		if g.heading != c.heading || g.sub != c.sub || g.cells[0].iso != c.first || g.cells[len(g.cells)-1].iso != c.last {
			t.Errorf("%s %s: got %q %q %s..%s", c.anchor, c.system, g.heading, g.sub, g.cells[0].iso, g.cells[len(g.cells)-1].iso)
		}
	}
	// Ethiopian years have 13 months
	if got := ethOf(monthStart("2026-09-08", "ethiopian", 1)); got.Month != 1 || got.Day != 1 || got.Year != 2019 {
		t.Errorf("month after Pagume 2018 = %+v", got)
	}
}

func TestWeekBars(t *testing.T) {
	g := newMonthGrid("2026-12-31", "gregorian", 1)
	r := func(id, from, to string) model.Task {
		return model.Task{ID: id, DateType: model.DateTypeRange, StartDate: from, EndDate: to}
	}
	bars, lanes := weekBars(g.cells[7:14], []model.Task{r("a", "2026-12-01", "2026-12-08"), r("b", "2026-12-08", "2026-12-20"), r("c", "2026-12-09", "2026-12-09"), r("d", "2026-12-09", "2026-12-10")})
	if lanes != 2 || len(bars) != 3 {
		t.Fatalf("lanes = %d, bars = %+v", lanes, bars)
	}
	if b := bars[1]; b.task.ID != "b" || b.from != 1 || b.to != 6 || b.lane != 1 || !b.startsHere || b.ends {
		t.Errorf("b = %+v", b)
	}
	if b := bars[2]; b.task.ID != "d" || b.lane != 0 {
		t.Errorf("d = %+v", b)
	}
}

func TestOpenCopy(t *testing.T) {
	dir := t.TempDir()
	source, path := filepath.Join(dir, "my data", "data.db"), filepath.Join(dir, "copy", "data.db")
	live, err := store.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close() // stays open, like the current app: its newest task is only in the WAL file
	task, err := live.CreateTask(model.TaskInput{Title: "ገበያ"})
	if err != nil {
		t.Fatal(err)
	}

	st, err := openCopy(source, path)
	if err != nil {
		t.Fatal(err)
	}
	if tasks, _ := st.ListAllTasks(); len(tasks) != 1 || tasks[0].Title != "ገበያ" {
		t.Fatalf("copy has %+v", tasks)
	}
	if err := st.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := live.GetTask(task.ID); err != nil {
		t.Errorf("deleting in the copy changed the original: %v", err)
	}

	st, err = openCopy(source, path)
	if err != nil {
		t.Fatal(err)
	}
	if tasks, _ := st.ListAllTasks(); len(tasks) != 0 {
		t.Error("the second start copied again and undid changes")
	}
	st.Close()
	if _, err := openCopy(source, source); err == nil {
		t.Error("opened the current app's own database")
	}
}

type tester struct {
	*testing.T
	u    *ui
	r    input.Router
	ops  op.Ops
	now  time.Time
	size image.Point
}

func newTester(t *testing.T) *tester {
	faces, err := loadFonts()
	if err != nil {
		t.Skip("needs the Windows fonts:", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)
	x := &tester{T: t, u: newUI(st, newShaper(faces), func() time.Time { return now }), now: now, size: image.Pt(1180, 900)}
	x.frames()
	return x
}

// settle draws until nothing moves any more.
func (x *tester) settle() {
	for range 40 {
		x.now = x.now.Add(15 * time.Millisecond)
		x.frames()
	}
}

func (x *tester) frames() {
	for range 3 {
		x.ops.Reset()
		x.u.frame(layout.Context{
			Ops: &x.ops, Source: x.r.Source(), Now: x.now,
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(x.size),
		})
		x.r.Frame(&x.ops)
	}
	for _, t := range x.u.toasts {
		if t.kind == "error" {
			x.Fatal(t.detail)
		}
	}
}

// bounds returns the place of the topmost visible control with this screen-reader name.
func (x *tester) bounds(name string) (b image.Rectangle, ok bool) {
	names, clickable := map[input.SemanticID]string{}, false
	for _, n := range x.r.AppendSemantics(nil) {
		names[n.ID] = n.Desc.Label
		if names[n.ParentID] == name {
			continue // the text inside the control, not the control
		}
		if n.Desc.Label == name && n.Desc.Bounds.In(image.Rectangle{Max: x.size}) {
			click := n.Desc.Gestures&input.ClickGesture != 0
			if click || !clickable { // a button wins over plain text
				b, ok, clickable = n.Desc.Bounds, true, click
			}
		}
	}
	return b, ok
}

func (x *tester) find(name string) (f32.Point, bool) {
	b, ok := x.bounds(name)
	return f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2), ok
}

// drag moves the mouse from one place to another with the button down.
func (x *tester) drag(from, to f32.Point) {
	send := func(k pointer.Kind, b pointer.Buttons, at f32.Point) {
		x.r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: at})
		x.frames()
	}
	send(pointer.Press, pointer.ButtonPrimary, from)
	for i := 1; i <= 4; i++ {
		send(pointer.Move, pointer.ButtonPrimary, from.Add(to.Sub(from).Mul(float32(i)/4)))
	}
	send(pointer.Release, 0, to)
}

func (x *tester) dragTo(from, to string) {
	x.Helper()
	a, ok1 := x.find(from)
	b, ok2 := x.find(to)
	if !ok1 || !ok2 {
		x.Fatalf("no %q or %q on screen", from, to)
	}
	x.drag(a, b)
}

func (x *tester) task(in model.TaskInput) model.Task {
	x.Helper()
	t, err := x.u.st.CreateTask(in)
	if err != nil {
		x.Fatal(err)
	}
	x.u.refresh()
	x.frames()
	return *t
}

func (x *tester) click(name string) {
	x.Helper()
	at, ok := x.find(name)
	if !ok {
		x.Fatalf("no %q on screen", name)
	}
	x.clickAt(at)
}

func (x *tester) clickAt(at f32.Point) {
	x.r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	x.frames()
}

func (x *tester) typeText(s string) {
	at := x.r.EditorState().Selection.Range
	end := min(at.Start, at.End) + len([]rune(s))
	x.r.Queue(key.EditEvent{Range: at, Text: s}, key.SelectionEvent{Start: end, End: end}) // as the window does
	x.frames()
}

func (x *tester) key(name key.Name) {
	x.r.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	x.frames()
}

func (x *tester) only(title string) model.Task {
	x.Helper()
	tasks, err := x.u.st.ListAllTasks()
	if err != nil {
		x.Fatal(err)
	}
	for _, t := range tasks {
		if t.Title == title {
			return t
		}
	}
	x.Fatalf("no task %q in %+v", title, tasks)
	return model.Task{}
}

func TestHome(t *testing.T) {
	x := newTester(t)
	x.click("Add task for today…")
	x.typeText("ወተት ግዛ 123 cn") // digits and letters must not trigger shortcuts
	x.key(key.NameReturn)
	if got := x.only("ወተት ግዛ 123 cn"); got.StartDate != "2026-12-31" || x.u.view != viewHome || x.u.settings.CalendarSystem != model.CalendarGregorian {
		t.Errorf("task = %+v, view = %s", got, x.u.view)
	}

	// A click on a calendar day opens a box that is ready for typing, and stays open for more
	x.click("Add task on 2026-12-15")
	x.typeText("One")
	x.key(key.NameReturn)
	x.typeText("Two")
	x.key(key.NameReturn)
	if a, b := x.only("One"), x.only("Two"); a.StartDate != "2026-12-15" || b.StartDate != "2026-12-15" {
		t.Errorf("quick add dates: %s, %s", a.StartDate, b.StartDate)
	}
	x.key(key.NameEscape)
	if x.u.quickDay != "" {
		t.Error("Escape did not close the add box")
	}
	x.click("Add task on 2026-12-16")
	x.click("Task title…")
	if x.u.quickDay == "" {
		t.Error("a click inside the add box closed it")
	}
	x.click("Hide sidebar")
	x.click("Show sidebar")
	if x.u.quickDay != "" {
		t.Error("a click elsewhere did not close the empty add box")
	}

	// The done mark lies on top of the task, and the task on top of the day
	x.click("Mark complete: One")
	if !x.only("One").Done || x.u.form != nil || x.u.quickDay != "" {
		t.Error("the done mark did more or less than finish the task")
	}
	x.click("Open Two")
	if x.u.form == nil || x.u.quickDay != "" {
		t.Error("clicking a task in the calendar did not open it")
	}
	x.key(key.NameEscape)

	x.click("Next month")
	x.click("Next month")
	if x.u.anchor != "2027-02-01" {
		t.Errorf("anchor = %s", x.u.anchor)
	}
	x.clickAt(f32.Pt(289, 26)) // Today in the toolbar
	x.key("C")
	if x.u.settings.CalendarSystem != model.CalendarEthiopian {
		t.Error("C did not switch the calendar")
	}
	x.click("Next month")
	if e := ethOf(x.u.anchor); e.Month != 5 || e.Day != 1 {
		t.Errorf("Ethiopian next month = %+v", e)
	}
	x.key("2")
	if x.u.view != viewTasks {
		t.Error("2 did not open the task list")
	}
}

func TestEditor(t *testing.T) {
	x := newTester(t)
	if _, err := x.u.st.CreateList("Work"); err != nil {
		t.Fatal(err)
	}
	task, err := x.u.st.CreateTask(model.TaskInput{Title: "Trip", StartDate: "2026-12-31", ReminderAt: "2026-12-30T06:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	x.u.refresh()
	x.frames()

	x.click("Open Trip")
	x.click("Task title")
	x.key(key.NameEnd)
	x.typeText(" north")
	x.click("Add a subtask and press Enter…")
	x.typeText("Pack")
	x.key(key.NameReturn)
	x.typeText("Tickets")
	x.key(key.NameReturn)
	x.click("Subtask done: Pack")
	x.click("List: No list")
	x.click("Work")
	x.click("Priority: Medium")
	x.click("High")
	x.click("Repeat: None")
	x.click("Weekly")
	x.click("Date: Dec 31, 2026")
	x.click("Date range")
	x.click("Pick 2026-12-29") // the start was already chosen; an earlier day becomes the start
	x.click("Done")
	if got := x.only("Trip"); got.DateType != model.DateTypeSpecific {
		t.Error("changes were saved before Save")
	}
	x.click("Save")
	got := x.only("Trip north")
	if got.DateType != model.DateTypeRange || got.StartDate != "2026-12-29" || got.EndDate != "2026-12-31" ||
		got.Priority != model.PriorityHigh || got.Recurrence != model.RecurrenceWeekly || got.ListID != x.u.lists[0].ID ||
		got.ReminderAt != task.ReminderAt || len(got.Subtasks) != 2 || !got.Subtasks[0].Done {
		t.Errorf("saved %+v", got)
	}
	if x.u.form != nil {
		t.Error("Save did not close the editor")
	}

	// Cancel keeps nothing; a wrong time is refused and the editor stays open
	x.click("Open Trip north")
	x.click("Priority: High")
	x.click("Low")
	x.click("Cancel")
	if x.only("Trip north").Priority != model.PriorityHigh {
		t.Error("Cancel saved a change")
	}
	x.click("Open Trip north")
	x.u.form.clock.SetText("25:99")
	x.click("Save")
	if x.u.form == nil || !strings.Contains(x.u.form.err, "15:30") {
		t.Fatal("a wrong reminder time was accepted")
	}
	x.u.form.clock.SetText("8:05")
	x.click("Save")
	if d, c := reminderParts(x.only("Trip north").ReminderAt); c != "08:05" || d != "2026-12-30" {
		t.Errorf("reminder = %s %s", d, c)
	}

	// A click on an empty part of the editor keeps it open; one beside it closes it
	x.click("Open Trip north")
	x.clickAt(f32.Pt(1180-6, 450))
	if x.u.form == nil {
		t.Fatal("a click inside the editor closed it")
	}
	x.clickAt(f32.Pt(400, 450))
	if x.u.form != nil {
		t.Error("a click beside the editor did not close it")
	}

	x.click("Open Trip north")
	x.click("Delete")
	if tasks, _ := x.u.st.ListAllTasks(); len(tasks) != 0 || x.u.form != nil {
		t.Error("Delete did not delete and close")
	}
	x.click("Undo")
	x.only("Trip north")
}

func TestLists(t *testing.T) {
	x := newTester(t)
	x.click("New list")
	x.typeText("ቤት")
	x.key(key.NameReturn)
	if len(x.u.lists) != 1 || x.u.lists[0].Name != "ቤት" || x.u.view != viewList {
		t.Fatalf("lists = %+v, view = %s", x.u.lists, x.u.view)
	}
	x.click(addHint)
	x.typeText("Clean")
	x.key(key.NameReturn)
	if got := x.only("Clean"); got.ListID != x.u.lists[0].ID || got.StartDate != "" {
		t.Errorf("task = %+v", got)
	}
	x.click("List name")
	x.key(key.NameEnd)
	x.typeText("2")
	x.key(key.NameReturn)
	if x.u.lists[0].Name != "ቤት2" {
		t.Errorf("renamed to %q", x.u.lists[0].Name)
	}
	x.click("Mark complete: Clean")
	if _, ok := x.find("Open Clean"); ok {
		t.Error("the finished task is not folded away")
	}
	x.click("Finished")
	x.click("Mark incomplete: Clean")
	x.click("Delete list")
	x.click("Yes, delete")
	if len(x.u.lists) != 0 || x.only("Clean").ListID != "" || x.u.view != viewTasks {
		t.Error("deleting the list did not keep its task")
	}
}

const addHint = "Add a task, like Call Abel tomorrow 3pm"

func TestSmartDates(t *testing.T) {
	const today = "2026-12-31" // a Thursday
	for _, c := range [][4]string{
		{"Call Abel tomorrow 3pm", "Call Abel", "2027-01-01", "15:00"},
		{"tomorrow call Abel at 3:30 pm", "call Abel", "2027-01-01", "15:30"},
		{"Call Abel tomorrow about rent", "Call Abel about rent", "2027-01-01"},
		{"Lunch today 12pm", "Lunch", today, "12:00"},
		{"Backup today 12am", "Backup", today, "00:00"},
		{"Meeting friday at 14:30", "Meeting", "2027-01-01", "14:30"},
		{"Meeting thursday", "Meeting", "2027-01-07"},
		{"Meeting on Mon", "Meeting", "2027-01-04"},
		{"Pay rent in 2 weeks", "Pay rent", "2027-01-14"},
		{"Pay rent Jan 5", "Pay rent", "2027-01-05"},
		{"Pay rent on 5th January 2028", "Pay rent", "2028-01-05"},
		{"Trip dec 30", "Trip", "2027-12-30"},
		{"Trip 2027-02-03 09:15", "Trip", "2027-02-03", "09:15"},
		{"Visit the day after tomorrow", "Visit", "2027-01-02"},
		{"አበበን ደውል tomorrow 3pm", "አበበን ደውል", "2027-01-01", "15:00"},
	} {
		got := parseSmart(c[0], today, "", "10:00")
		if got == nil || *got != (smartDate{c[1], c[2], c[3]}) {
			t.Errorf("%q = %+v", c[0], got)
		}
	}
	for _, c := range []struct{ text, base, now, date string }{
		{"Call 3pm", "", "10:00", today},
		{"Call 3pm", "", "17:00", "2027-01-01"},
		{"Call 3pm", "2027-03-01", "17:00", "2027-03-01"},
		{"Call today 3pm", "", "17:00", today},
	} {
		if got := parseSmart(c.text, today, c.base, c.now); got == nil || got.date != c.date {
			t.Errorf("%+v = %+v", c, got)
		}
	}
	for _, text := range []string{"Buy milk", "Buy sun cream", "Read John 3:16", "Friday's report", "Call 5 people", "I may go", "Fix bug at 3", "tomorrow", "Feb 31 test", "March plan"} {
		if got := parseSmart(text, today, "", "10:00"); got != nil {
			t.Errorf("%q = %+v", text, got)
		}
	}
}

func TestQuickAdd(t *testing.T) {
	x := newTester(t)
	x.key("2")
	x.key("N")
	x.typeText("Call Abel tomorrow 3pm")
	if _, ok := x.find("Keep as plain text: January 1, 2027, reminder 15:00"); !ok {
		t.Error("the date read from the title is not shown")
	}
	x.key(key.NameReturn)
	got := x.only("Call Abel")
	if _, clock := reminderParts(got.ReminderAt); got.StartDate != "2027-01-01" || clock != "15:00" {
		t.Errorf("task = %+v", got)
	}

	x.typeText("Read tomorrow")
	x.click("Keep as plain text: January 1, 2027")
	x.key(key.NameReturn)
	if got := x.only("Read tomorrow"); got.StartDate != "" {
		t.Errorf("plain title got the date %s", got.StartDate)
	}

	x.click("Details")
	x.click("Date: none")
	x.click("Date range")
	x.click("Pick 2026-12-31")
	x.click("Next month in date picker")
	x.click("Pick 2027-01-04")
	x.click("Done")
	x.click("Priority: Medium")
	x.click("Low")
	x.click(addHint)
	x.typeText("Course")
	x.click("Add")
	if got := x.only("Course"); got.StartDate != "2026-12-31" || got.EndDate != "2027-01-04" || got.Priority != model.PriorityLow {
		t.Errorf("task = %+v", got)
	}

	// Subtasks are edited in the row
	x.click("Show subtasks: Course")
	x.typeText("Book")
	x.key(key.NameReturn)
	x.click("Subtask title")
	x.key(key.NameEnd)
	x.typeText(" a seat")
	x.click("Subtask done: Book") // leaving the field saves it too
	if got := x.only("Course").Subtasks; len(got) != 1 || got[0].Title != "Book a seat" || !got[0].Done {
		t.Errorf("subtasks = %+v", got)
	}
}

func TestDragging(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "A", StartDate: "2026-12-15"})
	x.task(model.TaskInput{Title: "B", StartDate: "2026-12-31"})
	x.task(model.TaskInput{Title: "C", StartDate: "2026-12-31"})
	x.click("Show Today") // closes the panel, so names are unique
	date := func(title string) string {
		got := x.only(title)
		return got.DateType + " " + got.StartDate + " " + got.EndDate
	}

	x.dragTo("Open A", "Add task on 2026-12-17")
	if got := date("A"); got != "specific 2026-12-17 " {
		t.Errorf("moved to %q", got)
	}
	if x.u.form != nil || x.u.quickDay != "" || x.u.drag != nil {
		t.Error("the drag also counted as a click")
	}
	end := func(name string) f32.Point {
		b, ok := x.bounds(name)
		if !ok {
			t.Fatalf("no %q", name)
		}
		return f32.Pt(float32(b.Max.X-3), float32(b.Min.Y+b.Max.Y)/2)
	}
	day := func(iso string) f32.Point { at, _ := x.find("Add task on " + iso); return at }
	x.drag(end("Open A"), day("2026-12-19"))
	if got := date("A"); got != "range 2026-12-17 2026-12-19" {
		t.Errorf("stretched to %q", got)
	}
	x.dragTo("Open A", "Add task on 2026-12-09") // held by its middle day
	if got := date("A"); got != "range 2026-12-08 2026-12-10" {
		t.Errorf("moved range to %q", got)
	}
	b, _ := x.bounds("Open A")
	x.drag(f32.Pt(float32(b.Min.X+3), float32(b.Min.Y+b.Max.Y)/2), day("2026-12-10"))
	if got := date("A"); got != "specific 2026-12-10 " {
		t.Errorf("shrunk to %q", got)
	}
	// A one-day task also starts earlier or later by its left edge, and its check mark beside that edge still works
	start := func() f32.Point {
		b, _ := x.bounds("Open A")
		return f32.Pt(float32(b.Min.X+3), float32(b.Min.Y+b.Max.Y)/2)
	}
	x.drag(start(), day("2026-12-08"))
	if got := date("A"); got != "range 2026-12-08 2026-12-10" {
		t.Errorf("stretched to the left to %q", got)
	}
	x.drag(start(), day("2026-12-10"))
	x.clickAt(start().Add(f32.Pt(6, 0)))
	if got := x.only("A"); !got.Done || got.StartDate != "2026-12-10" {
		t.Errorf("the check mark beside the left edge: %+v", got)
	}
	x.clickAt(start().Add(f32.Pt(6, 0)))
	x.dragTo("Open A", "Home") // outside the calendar nothing happens
	if got := x.only("A"); got.StartDate != "2026-12-10" {
		t.Errorf("dropped outside: %+v", got)
	}

	// Rows change places in the panel, and go from there to the calendar
	x.click("Show Today")
	order := func() string {
		var out []string
		for _, task := range x.u.pick(func(t model.Task) bool { return onDay(t, x.u.today) }) {
			out = append(out, task.Title)
		}
		return strings.Join(out, "")
	}
	first, second := order()[:1], order()[1:]
	to, _ := x.bounds("Open " + second)
	from, _ := x.find("Open " + first)
	x.drag(from, f32.Pt(from.X, float32(to.Max.Y-4)))
	if got := order(); got != second+first {
		t.Errorf("order = %q, want %q", got, second+first)
	}
	x.dragTo("Open "+first, "Add task on 2026-12-02")
	if got := x.only(first).StartDate; got != "2026-12-02" {
		t.Errorf("row dropped on %s", got)
	}
}

// A long range is changed from another week, with the calendar scrolled and while things move.
func TestDraggingMoves(t *testing.T) {
	x := newTester(t)
	x.u.motion = true
	x.u.saveSettings(func(s *model.Settings) { s.CalendarSystem = model.CalendarEthiopian })
	x.click("Show Today") // closes the panel, so names are unique
	for range 20 {        // makes one week tall, so the calendar scrolls
		x.task(model.TaskInput{Title: "filler", StartDate: "2026-12-22"})
	}
	x.task(model.TaskInput{Title: "A", StartDate: "2026-12-31", EndDate: "2027-01-01", DateType: model.DateTypeRange})
	x.settle()
	x.u.cal.off.Y = 400
	x.settle()

	send := func(k pointer.Kind, b pointer.Buttons, at f32.Point) {
		x.r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: at})
		x.frames()
	}
	b, ok := x.bounds("Open A")
	if !ok {
		t.Fatal("the bar is not on the screen")
	}
	from := f32.Pt(float32(b.Max.X-3), float32(b.Min.Y+b.Max.Y)/2)
	send(pointer.Press, pointer.ButtonPrimary, from)
	for _, c := range append([]cellRect(nil), x.u.cal.cells...) {
		p := c.r.Min.Add(image.Pt(20, 20))
		if g := x.u.cal.grid; !p.In(image.Rect(g.Min.X, g.Min.Y+70, g.Max.X, g.Max.Y-40)) {
			continue
		}
		send(pointer.Move, pointer.ButtonPrimary, f32.Pt(float32(p.X), float32(p.Y)))
		if d := x.u.drag; d == nil || d.from != min(c.iso, "2026-12-31") || d.to != max(c.iso, "2026-12-31") {
			t.Fatalf("over %s the task would get %+v", c.iso, d)
		}
	}
	// Held at the top edge, the calendar scrolls and the day follows
	top := f32.Pt(from.X, float32(x.u.cal.grid.Min.Y+40))
	send(pointer.Move, pointer.ButtonPrimary, top)
	x.settle()
	want := x.u.dayAt(top.Round())
	if x.u.cal.off.Y != 0 || x.u.drag.day != want {
		t.Errorf("scrolled to %d over %s, the drag says %s", x.u.cal.off.Y, want, x.u.drag.day)
	}
	send(pointer.Release, 0, top)
	if got := x.only("A"); got.StartDate != want || got.EndDate != "2026-12-31" {
		t.Errorf("dropped on %s: %s to %s", want, got.StartDate, got.EndDate)
	}

	// Escape gives up a drag
	x.settle()
	a, _ := x.find("Open A")
	send(pointer.Press, pointer.ButtonPrimary, a)
	send(pointer.Move, pointer.ButtonPrimary, a.Add(f32.Pt(0, 150)))
	x.key(key.NameEscape)
	send(pointer.Move, pointer.ButtonPrimary, a.Add(f32.Pt(0, 160)))
	send(pointer.Release, 0, a.Add(f32.Pt(0, 160)))
	if got := x.only("A"); got.StartDate != want || x.u.drag != nil {
		t.Errorf("Escape did not stop the drag: %+v", got)
	}
}

func TestDatePicker(t *testing.T) {
	x := newTester(t)
	remind := time.Date(2026, 12, 20, 8, 30, 0, 0, time.Local).UTC().Format(time.RFC3339)
	x.task(model.TaskInput{Title: "Due", StartDate: "2026-12-20", DateType: model.DateTypeDeadline, ReminderAt: remind})
	x.click("Show Today")

	// Saving without a change keeps the kind of date and the time
	x.click("Open Due")
	x.click("Save")
	if got := x.only("Due"); got.DateType != model.DateTypeDeadline || got.StartDate != "2026-12-20" || got.ReminderAt != remind {
		t.Errorf("changed to %+v", got)
	}
	x.click("Open Due")
	x.click("Date: Due Dec 20, 2026 · 08:30")
	x.click("Pick 2026-12-22")
	x.click("Date range")
	x.click("Pick 2026-12-24")
	x.click("Done")
	x.click("Save")
	got := x.only("Due")
	if day, clock := reminderParts(got.ReminderAt); got.DateType != model.DateTypeRange || got.StartDate != "2026-12-22" || got.EndDate != "2026-12-24" || day != "2026-12-22" || clock != "08:30" {
		t.Errorf("range = %+v, reminder %s %s", got, day, clock)
	}
	x.click("Open Due")
	x.click("Date: Dec 22 – Dec 24, 2026 · 08:30")
	x.click("All day")
	x.click("Done")
	x.click("Save")
	if got := x.only("Due"); got.ReminderAt != "" || got.EndDate != "2026-12-24" {
		t.Errorf("all day = %+v", got)
	}

	// The keyboard alone: down one week, left one day, Enter
	x.click("Open Due")
	x.click("Clear date")
	x.click("Date: none")
	x.key(key.NameDownArrow)
	x.key(key.NameLeftArrow)
	x.key(key.NameReturn)
	if x.u.menu != "" || x.u.form.start != "2027-01-06" {
		t.Errorf("menu %q, date %q", x.u.menu, x.u.form.start)
	}
	x.click("Date: Jan 6, 2027")
	x.key(key.NameEscape)
	if x.u.menu != "" || x.u.form == nil {
		t.Error("Escape must close the calendar box only")
	}
	x.click("Clear date")
	x.click("Save")
	if got := x.only("Due"); got.StartDate != "" || got.EndDate != "" {
		t.Errorf("cleared = %+v", got)
	}
}

func TestPanelDate(t *testing.T) {
	x := newTester(t)
	x.click("Show All Tasks")
	x.click("Date: none")
	x.click("Date range")
	x.click("Pick 2026-12-29")
	x.click("Pick 2026-12-30")
	x.click("All day")
	x.u.panelForm.clock.SetText("16:45")
	x.click("Done")
	x.click("Add a task…")
	x.typeText("Fair")
	x.click("Add")
	got := x.only("Fair")
	if day, clock := reminderParts(got.ReminderAt); got.StartDate != "2026-12-29" || got.EndDate != "2026-12-30" || day != "2026-12-29" || clock != "16:45" {
		t.Errorf("task = %+v", got)
	}
	if x.u.panelForm.start != "" {
		t.Error("the date stayed for the next task")
	}
	x.click("Add a task…")
	x.typeText("Someday")
	x.key(key.NameReturn)
	if got := x.only("Someday"); got.StartDate != "" {
		t.Errorf("undated task = %+v", got)
	}
}

func TestPanelDetails(t *testing.T) {
	x := newTester(t)
	if _, err := x.u.st.CreateList("Work"); err != nil {
		t.Fatal(err)
	}
	x.u.refresh()
	x.click("Show All Tasks")
	x.click("Details")
	x.click("Priority: Medium")
	x.click("High")
	x.click("Repeat: Never")
	x.click("Daily")
	x.click("Add to list: No list")
	x.click("Work")
	x.u.panelForm.note.SetText("Bring the form")
	x.click("Add task for today…") // repeating needs a date
	x.typeText("Report")
	x.click("Add")
	got := x.only("Report")
	if got.Priority != model.PriorityHigh || got.Recurrence != model.RecurrenceDaily || got.ListID != x.u.lists[0].ID || got.Note != "Bring the form" {
		t.Errorf("task = %+v", got)
	}
	if f := x.u.panelForm; !f.open || f.priority != model.PriorityMedium || f.note.Text() != "" {
		t.Error("the details must stay open and be empty for the next task")
	}
	x.key(key.NameEscape)
	if x.u.panelForm.open {
		t.Error("Escape did not close the details")
	}
	if _, ok := x.find("Add to list: Work"); !ok {
		t.Error("the list for new tasks is not shown while the details are closed")
	}
}

func TestHideDone(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "One", StartDate: "2026-12-15"})
	x.task(model.TaskInput{Title: "Two", StartDate: "2026-12-16", EndDate: "2026-12-18", DateType: model.DateTypeRange})
	shown := func(name string) bool { _, ok := x.find("Open " + name); return ok }
	x.click("Mark complete: One")
	x.click("Hide done tasks")
	if shown("One") || !shown("Two") {
		t.Error("only the done task must go")
	}
	x.click("Mark complete: Two")
	if shown("Two") || !x.only("Two").Done {
		t.Error("a task that gets done must go too")
	}
	if again := newUI(x.u.st, x.u.th.Shaper, x.u.clock); !again.prefs.HideDone {
		t.Error("the switch is not remembered")
	}
	x.click("Show done tasks")
	if !shown("One") || !shown("Two") {
		t.Error("the done tasks did not come back")
	}
}

func TestDropdownKeys(t *testing.T) {
	x := newTester(t)
	for _, n := range []string{"Home list", "Work list"} {
		if _, err := x.u.st.CreateList(n); err != nil {
			t.Fatal(err)
		}
	}
	x.u.refresh()
	x.frames()
	x.click("Details")
	x.click("Add to list: No list")
	x.key(key.NameDownArrow)
	x.key(key.NameDownArrow)
	x.key(key.NameReturn)
	if x.u.fastList != x.u.lists[1].ID || x.u.menu != "" {
		t.Errorf("list %q, menu %q", x.u.fastList, x.u.menu)
	}
	x.click("Add to list: Work list")
	x.key(key.NameUpArrow)
	x.key(key.NameEscape)
	if x.u.fastList != x.u.lists[1].ID || x.u.menu != "" || !x.r.Source().Focused(x.u.btn("panel-list")) {
		t.Error("Escape must close the list, change nothing and return to the button")
	}
	x.key(key.NameDownArrow) // opens it again
	if x.u.menu != "panel-list" {
		t.Error("the arrow did not open the list")
	}
	x.clickAt(f32.Pt(600, 500))
	if x.u.menu != "" || x.u.quickDay != "" {
		t.Error("a click outside must close the list and do nothing else")
	}
}

func TestSettingsAndLayout(t *testing.T) {
	x := newTester(t)
	x.task(model.TaskInput{Title: "Water plants", Note: "balcony", StartDate: "2026-12-20", DateType: model.DateTypeDeadline})
	x.key("/")
	x.typeText("balc")
	if _, ok := x.find("Open Water plants"); !ok {
		t.Error("search does not find a note")
	}
	x.key(key.NameEscape)
	x.click("Task List")
	x.click("1 overdue")
	if _, ok := x.find("Open Water plants"); !ok || x.u.view != viewOverdue {
		t.Error("the overdue page is empty")
	}

	x.click("Settings")
	x.click("Dark")
	x.click("Show Gregorian dates too")
	x.click("Week starts on: Monday")
	x.click("Sunday")
	if s := x.u.settings; s.Theme != themeDark || s.ShowSecondaryCalendar || s.WeekStartsOn != 0 || pal != dark {
		t.Errorf("settings = %+v", s)
	}
	data, err := x.u.st.ExportJSON()
	if err != nil {
		t.Fatal(err)
	}
	x.u.restoreBackup(data)
	if n := len(x.u.toasts); n == 0 || x.u.toasts[n-1].title != "Nothing to restore" {
		t.Error("restoring the same tasks added some")
	}

	x.click("Home")
	x.click("Bigger calendar")
	x.drag(f32.Pt(210, 450), f32.Pt(260, 450)) // the sidebar's edge
	if w := x.u.prefs.SidebarWidth; w < 255 || w > 270 {
		t.Errorf("sidebar width = %d", w)
	}
	x.key("B")
	again := newUI(x.u.st, x.u.th.Shaper, x.u.clock)
	if again.prefs != x.u.prefs || !again.prefs.SidebarHidden || again.prefs.Zoom != 1.1 {
		t.Errorf("remembered %+v, want %+v", again.prefs, x.u.prefs)
	}
	x.click("Show sidebar")
}

// Gio crashes when an opaque color fills the whole window on top of something see-through, such as a done task.
func TestCoversOverDoneTasks(t *testing.T) {
	win, err := headless.NewWindow(1180, 900)
	if err != nil {
		t.Skip("needs a GPU:", err)
	}
	defer win.Release()
	draw := func(t *testing.T, x *tester) {
		if err := win.Frame(&x.ops); err != nil {
			t.Fatal(err)
		}
	}
	setup := func(t *testing.T) *tester {
		x := newTester(t)
		task := x.task(model.TaskInput{Title: "Water plants", StartDate: "2026-12-31"})
		if _, err := x.u.st.ToggleTaskDone(task.ID, x.u.today); err != nil {
			t.Fatal(err)
		}
		x.u.refresh()
		x.u.motion, x.u.prefs.SidebarHidden = true, true
		return x
	}
	t.Run("page", func(t *testing.T) {
		x := setup(t)
		x.frames()
		draw(t, x)
	})
	t.Run("theme", func(t *testing.T) {
		x := setup(t)
		x.settle()
		x.u.oldBg = pal.bg
		x.frames()
		draw(t, x)
	})
}

func TestReminder(t *testing.T) {
	x := newTester(t)
	task := x.task(model.TaskInput{Title: "Pills", StartDate: "2026-12-31", ReminderAt: "2026-12-30T06:00:00Z", Recurrence: model.RecurrenceDaily})
	x.u.later(func() { x.u.remind(task) })
	x.frames()
	x.click("Mark Done")
	next := x.u.pick(func(t model.Task) bool { return !t.Done })
	if len(next) != 1 || next[0].StartDate != "2027-01-01" {
		t.Errorf("open tasks after Mark Done: %+v", next)
	}
	if _, ok := x.find("Mark Done"); ok {
		t.Error("the reminder is still shown")
	}
}

// Set GIO_CHECK_DB to the current app's database to check that every character in it has a glyph in the loaded
// fonts. It works on a copy and prints characters only, never whole titles.
func TestGlyphsForRealData(t *testing.T) {
	source := os.Getenv("GIO_CHECK_DB")
	if source == "" {
		t.Skip("GIO_CHECK_DB is not set")
	}
	path := filepath.Join(t.TempDir(), "data.db")
	if err := copyDB(source, path); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT title || note FROM tasks UNION ALL SELECT title FROM subtasks UNION ALL SELECT name FROM lists`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	faces, err := loadFonts()
	if err != nil {
		t.Fatal(err)
	}
	n, missing := 0, map[rune]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		n++
		for _, r := range s {
			found := r < ' '
			for _, f := range faces {
				if _, ok := f.Face.Face().NominalGlyph(r); ok {
					found = true
				}
			}
			if !found {
				missing[r] = true
			}
		}
	}
	t.Logf("%d texts checked", n)
	for r := range missing {
		t.Errorf("no glyph for %q (%U)", r, r)
	}
}
