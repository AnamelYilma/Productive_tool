package store

import (
	"testing"
	"time"

	"todo-calendar/internal/model"
)

func mustCreate(t *testing.T, st *Store, in model.TaskInput) *model.Task {
	t.Helper()
	task, err := st.CreateTask(in)
	if err != nil {
		t.Fatalf("CreateTask(%q): %v", in.Title, err)
	}
	return task
}

func TestLateRepeatSkipsPastDates(t *testing.T) {
	for _, tc := range []struct{ rec, start, today, want string }{
		{"daily", "2026-12-20", "2026-12-30", "2026-12-30"},
		{"weekly", "2026-12-20", "2026-12-30", "2027-01-03"},
		{"daily", "2027-01-05", "2026-12-30", "2027-01-06"},
		{"yearly", "2024-02-29", "2027-06-01", "2028-02-29"},
	} {
		st := openTestStore(t)
		task := mustCreate(t, st, model.TaskInput{Title: "x", StartDate: tc.start, Recurrence: tc.rec})
		res, err := st.ToggleTaskDone(task.ID, tc.today)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.NextOccurrence.StartDate; got != tc.want {
			t.Errorf("%s from %s done on %s: next = %s, want %s", tc.rec, tc.start, tc.today, got, tc.want)
		}
	}
}

func TestMonthlyRepeatReturnsToDay31AndCopiesSubtasks(t *testing.T) {
	st := openTestStore(t)
	task := mustCreate(t, st, model.TaskInput{Title: "rent", StartDate: "2027-01-31", Recurrence: "monthly"})
	sub, err := st.AddSubtask(task.ID, "pay")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ToggleSubtaskDone(sub.ID); err != nil {
		t.Fatal(err)
	}
	id := task.ID
	for _, want := range []string{"2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"} {
		res, err := st.ToggleTaskDone(id, "2027-01-31")
		if err != nil {
			t.Fatal(err)
		}
		if res.NextOccurrence.StartDate != want {
			t.Fatalf("next = %s, want %s", res.NextOccurrence.StartDate, want)
		}
		id = res.NextOccurrence.ID
		saved, err := st.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(saved.Subtasks) != 1 || saved.Subtasks[0].Title != "pay" || saved.Subtasks[0].Done {
			t.Fatalf("subtasks not copied as open: %+v", saved.Subtasks)
		}
	}
}

func TestMoveTaskShiftsReminder(t *testing.T) {
	st := openTestStore(t)
	task := mustCreate(t, st, model.TaskInput{Title: "x", StartDate: "2027-01-01", ReminderAt: "2027-01-01T09:00"})
	if err := st.MarkReminderSent(task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.MoveTaskDate(task.ID, "2027-01-10", "", "specific"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReminderAt != "2027-01-10T09:00" || got.ReminderSent {
		t.Fatalf("reminder = %q sent=%v", got.ReminderAt, got.ReminderSent)
	}
}

func TestPurgeFinishedDeletesOnlyOldFinishedTasks(t *testing.T) {
	st := openTestStore(t)
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	done := true
	add := func(title string, isDone bool, age time.Duration) string {
		in := model.TaskInput{Title: title, StartDate: "2020-01-01"}
		if isDone {
			in.Done = &done
		}
		task := mustCreate(t, st, in)
		if isDone {
			if _, err := st.db.Exec(`UPDATE tasks SET completed_at = ? WHERE id = ?`, now.Add(-age).Format(time.RFC3339), task.ID); err != nil {
				t.Fatal(err)
			}
		}
		return task.ID
	}
	old := add("old", true, 7*24*time.Hour+time.Minute)
	if _, err := st.AddSubtask(old, "child"); err != nil {
		t.Fatal(err)
	}
	add("recent", true, 7*24*time.Hour-time.Minute)
	add("open and years late", false, 0)

	n, err := st.PurgeFinished(now)
	if err != nil || n != 1 {
		t.Fatalf("purged %d, err %v; want 1", n, err)
	}
	var rows int
	if err := st.db.QueryRow(`SELECT (SELECT COUNT(*) FROM tasks) * 10 + (SELECT COUNT(*) FROM subtasks)`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 20 {
		t.Fatalf("want 2 tasks and 0 subtasks left, got code %d", rows)
	}
}

func TestDeleteUndoAndImport(t *testing.T) {
	src := openTestStore(t)
	list, err := src.CreateList("Work")
	if err != nil {
		t.Fatal(err)
	}
	a := mustCreate(t, src, model.TaskInput{Title: "a", ListID: list.ID})
	b := mustCreate(t, src, model.TaskInput{Title: "b"})
	sub, err := src.AddSubtask(a.ID, "step")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := src.ExportJSON()
	if err != nil {
		t.Fatal(err)
	}

	if err := src.DeleteSubtask(sub.ID); err != nil {
		t.Fatal(err)
	}
	if err := src.RestoreSubtask(sub.ID); err != nil {
		t.Fatal(err)
	}
	if err := src.DeleteTask(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := src.RestoreTask(a.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := src.GetTask(a.ID); err != nil || len(got.Subtasks) != 1 {
		t.Fatalf("undo delete: %+v, %v", got, err)
	}

	// Same database: a deleted task returns, an edited one is not overwritten.
	if err := src.DeleteTask(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := src.UpdateTask(b.ID, model.TaskInput{Title: "b edited"}); err != nil {
		t.Fatal(err)
	}
	if n, err := src.ImportJSON(backup); err != nil || n != 1 {
		t.Fatalf("import added %d, err %v; want 1", n, err)
	}
	if got, _ := src.GetTask(b.ID); got.Title != "b edited" {
		t.Fatalf("import overwrote an existing task: %q", got.Title)
	}

	// New computer.
	dst := openTestStore(t)
	if n, err := dst.ImportJSON(backup); err != nil || n != 2 {
		t.Fatalf("import added %d, err %v; want 2", n, err)
	}
	got, err := dst.GetTask(a.ID)
	if err != nil || len(got.Subtasks) != 1 || got.ListID != list.ID {
		t.Fatalf("imported task: %+v, %v", got, err)
	}

	for _, bad := range []string{`{}`, `nope`, `{"version":"4","tasks":[{"id":"x","title":"t"}]}`} {
		if _, err := dst.ImportJSON([]byte(bad)); err == nil {
			t.Errorf("ImportJSON(%s) should fail", bad)
		}
	}
}
