package store

import (
	"path/filepath"
	"testing"

	"todo-calendar/internal/model"
)

func TestRepeatOnChosenDays(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, c := range []struct{ repeat, start, today, want string }{
		{"weekly:1,2", "2026-12-28", "2026-12-28", "2026-12-29"}, // Monday, then Tuesday
		{"weekly:1,2", "2026-12-29", "2026-12-29", "2027-01-04"}, // then Monday of the next week
		{"weekly:1,2", "2026-12-28", "2026-12-31", "2027-01-04"}, // finished late: no day in the past
		{"weekly:0", "2026-12-27", "2026-12-27", "2027-01-03"},
		{"weekly", "2026-12-28", "2026-12-28", "2027-01-04"},
		{"monthly:1,15", "2026-12-15", "2026-12-15", "2027-01-01"},
		{"monthly:31", "2027-01-31", "2027-01-31", "2027-02-28"}, // a short month: its last day
		{"monthly:31", "2027-02-28", "2027-02-28", "2027-03-31"},
		{"monthly:30,31", "2027-02-28", "2027-02-28", "2027-03-30"},
	} {
		task, err := st.CreateTask(model.TaskInput{Title: c.repeat, StartDate: c.start, Recurrence: c.repeat})
		if err != nil {
			t.Fatal(err)
		}
		done, err := st.ToggleTaskDone(task.ID, c.today)
		if err != nil {
			t.Fatal(err)
		}
		if next := done.NextOccurrence; next == nil || next.StartDate != c.want || next.Recurrence != c.repeat {
			t.Errorf("%+v: next is %+v", c, next)
		}
	}
	for _, bad := range []string{"weekly:", "weekly:7", "monthly:0", "monthly:32", "daily:1", "weekly:x", "sometimes"} {
		if _, err := st.CreateTask(model.TaskInput{Title: "x", Recurrence: bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
