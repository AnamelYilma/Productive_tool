package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"todo-calendar/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%s): %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return st
}

func TestCRUDAndValidation(t *testing.T) {
	st := openTestStore(t)

	// Validation failure: empty title.
	if _, err := st.CreateTask(model.TaskInput{Title: "   ", StartDate: "2026-12-30"}); err == nil {
		t.Fatal("expected error for empty title")
	}
	// Validation failure: range with end_date < start_date.
	if _, err := st.CreateTask(model.TaskInput{
		Title:     "Bad range",
		DateType:  model.DateTypeRange,
		StartDate: "2026-12-30",
		EndDate:   "2026-12-29",
	}); err == nil {
		t.Fatal("expected error when end_date < start_date")
	}

	// Non-range clears end_date and applies defaults.
	created, err := st.CreateTask(model.TaskInput{
		Title:     "  Buy groceries  ",
		Note:      "Milk and eggs",
		StartDate: "2026-12-30",
		EndDate:   "2026-12-31",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if created.Title != "Buy groceries" {
		t.Errorf("Title = %q, want trimmed", created.Title)
	}
	if created.DateType != model.DateTypeSpecific || created.Priority != model.PriorityMedium || created.Recurrence != model.RecurrenceNone {
		t.Errorf("unexpected defaults: %+v", created)
	}
	if created.EndDate != "" {
		t.Errorf("EndDate = %q, want empty for specific task", created.EndDate)
	}
	if !created.Dirty {
		t.Error("expected newly created task to be marked dirty")
	}

	// Update resets reminder_sent when reminder_at changes.
	rem1 := "2026-12-30T09:00"
	updated, err := st.UpdateTask(created.ID, model.TaskInput{
		Title:      "Buy groceries",
		Note:       "Milk, eggs, bread",
		DateType:   model.DateTypeDeadline,
		StartDate:  "2026-12-30",
		Priority:   model.PriorityHigh,
		Recurrence: model.RecurrenceNone,
		ReminderAt: rem1,
	})
	if err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	if err := st.MarkReminderSent(updated.ID); err != nil {
		t.Fatalf("MarkReminderSent: %v", err)
	}

	// Same reminder_at keeps reminder_sent=true.
	sameRem, err := st.UpdateTask(created.ID, model.TaskInput{
		Title:      "Buy groceries (urgent)",
		Note:       "Milk, eggs, bread",
		DateType:   model.DateTypeDeadline,
		StartDate:  "2026-12-30",
		Priority:   model.PriorityHigh,
		Recurrence: model.RecurrenceNone,
		ReminderAt: rem1,
	})
	if err != nil {
		t.Fatalf("UpdateTask same reminder: %v", err)
	}
	if !sameRem.ReminderSent {
		t.Error("expected reminder_sent to remain true when reminder_at unchanged")
	}

	// Changed reminder_at resets reminder_sent=false.
	newRem, err := st.UpdateTask(created.ID, model.TaskInput{
		Title:      "Buy groceries (urgent)",
		Note:       "Milk, eggs, bread",
		DateType:   model.DateTypeDeadline,
		StartDate:  "2026-12-30",
		Priority:   model.PriorityHigh,
		Recurrence: model.RecurrenceNone,
		ReminderAt: "2026-12-30T10:30",
	})
	if err != nil {
		t.Fatalf("UpdateTask new reminder: %v", err)
	}
	if newRem.ReminderSent {
		t.Error("expected reminder_sent to reset when reminder_at changes")
	}

	// Soft delete hides task from GetTask/ListAllTasks, but keeps dirty tombstone in Counts.
	if err := st.DeleteTask(created.ID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if _, err := st.GetTask(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetTask after delete err = %v, want ErrNotFound", err)
	}
	if err := st.DeleteTask(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteTask err = %v, want ErrNotFound", err)
	}
	total, dirty, err := st.Counts()
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if total != 0 || dirty != 1 {
		t.Errorf("Counts() = (total=%d, dirty=%d), want (0, 1)", total, dirty)
	}
}

func TestRangeOverlapOverdueAndStats(t *testing.T) {
	st := openTestStore(t)

	// Past undone task (overdue).
	tPast, err := st.CreateTask(model.TaskInput{Title: "Past due", StartDate: "2026-12-25", DateType: model.DateTypeDeadline})
	if err != nil {
		t.Fatalf("create past: %v", err)
	}
	// Range spanning Dec 28 .. Jan 02 (active on Dec 30, not overdue on Dec 30).
	tRange, err := st.CreateTask(model.TaskInput{
		Title:     "Holiday sprint",
		DateType:  model.DateTypeRange,
		StartDate: "2026-12-28",
		EndDate:   "2027-01-02",
	})
	if err != nil {
		t.Fatalf("create range: %v", err)
	}
	// Done task on Dec 30.
	done := true
	if _, err := st.CreateTask(model.TaskInput{Title: "Finished task", StartDate: "2026-12-30", Done: &done}); err != nil {
		t.Fatalf("create done: %v", err)
	}
	// Future task outside range.
	if _, err := st.CreateTask(model.TaskInput{Title: "Far future", StartDate: "2027-01-15"}); err != nil {
		t.Fatalf("create future: %v", err)
	}

	dayTasks, err := st.ListTasksForDay("2026-12-30")
	if err != nil {
		t.Fatalf("ListTasksForDay: %v", err)
	}
	if len(dayTasks) != 2 {
		t.Fatalf("ListTasksForDay count = %d, want 2", len(dayTasks))
	}
	// Undone tasks sort before done tasks.
	if dayTasks[0].ID != tRange.ID || !dayTasks[1].Done {
		t.Errorf("unexpected day ordering: %+v", dayTasks)
	}

	dayStats, err := st.GetStatsForDay("2026-12-30", "2026-12-30")
	if err != nil {
		t.Fatalf("GetStatsForDay: %v", err)
	}
	if dayStats.Total != 2 || dayStats.Done != 1 || dayStats.Left != 1 || dayStats.Overdue != 0 {
		t.Errorf("dayStats = %+v, want {Done:1 Left:1 Overdue:0 Total:2}", dayStats)
	}

	weekStats, err := st.GetStatsForRange("2026-12-24", "2026-12-31", "2026-12-30")
	if err != nil {
		t.Fatalf("GetStatsForRange: %v", err)
	}
	if weekStats.Total != 3 || weekStats.Done != 1 || weekStats.Left != 2 || weekStats.Overdue != 1 {
		t.Errorf("weekStats = %+v, want {Done:1 Left:2 Overdue:1 Total:3}", weekStats)
	}

	overdue, err := st.ListOverdueTasks("2026-12-30")
	if err != nil {
		t.Fatalf("ListOverdueTasks: %v", err)
	}
	if len(overdue) != 1 || overdue[0].ID != tPast.ID {
		t.Errorf("overdue = %+v, want [%s]", overdue, tPast.ID)
	}
}

func TestReorderTasks(t *testing.T) {
	st := openTestStore(t)

	t1, _ := st.CreateTask(model.TaskInput{Title: "First", StartDate: "2026-12-30"})
	t2, _ := st.CreateTask(model.TaskInput{Title: "Second", StartDate: "2026-12-30"})
	t3, _ := st.CreateTask(model.TaskInput{Title: "Third", StartDate: "2026-12-30"})

	if err := st.ReorderTasks([]string{t3.ID, t1.ID, t2.ID}); err != nil {
		t.Fatalf("ReorderTasks: %v", err)
	}

	tasks, err := st.ListTasksForDay("2026-12-30")
	if err != nil {
		t.Fatalf("ListTasksForDay: %v", err)
	}
	if len(tasks) != 3 || tasks[0].ID != t3.ID || tasks[1].ID != t1.ID || tasks[2].ID != t2.ID {
		t.Fatalf("unexpected order after reorder: %v, %v, %v", tasks[0].Title, tasks[1].Title, tasks[2].Title)
	}
}

func TestReorderSubsetKeepsOtherTasksInPlace(t *testing.T) {
	st := openTestStore(t)

	var ids []string
	for _, title := range []string{"A", "B", "C", "D"} {
		task, err := st.CreateTask(model.TaskInput{Title: title, StartDate: "2026-12-30"})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		ids = append(ids, task.ID)
	}
	// Swap only A and C, as a filtered list would; unknown IDs are ignored.
	if err := st.ReorderTasks([]string{ids[2], "missing", ids[0]}); err != nil {
		t.Fatalf("ReorderTasks: %v", err)
	}
	tasks, err := st.ListTasksForDay("2026-12-30")
	if err != nil {
		t.Fatalf("ListTasksForDay: %v", err)
	}
	got := ""
	for _, task := range tasks {
		got += task.Title
	}
	if got != "CBAD" {
		t.Fatalf("order = %s, want CBAD", got)
	}
}

func TestLists(t *testing.T) {
	st := openTestStore(t)

	if _, err := st.CreateList("  "); err == nil {
		t.Fatal("expected error for empty list name")
	}
	work, err := st.CreateList(" Work ")
	if err != nil || work.Name != "Work" {
		t.Fatalf("CreateList = (%+v, %v)", work, err)
	}
	if _, err := st.CreateTask(model.TaskInput{Title: "x", ListID: "missing"}); !errors.Is(err, ErrListNotFound) {
		t.Fatalf("CreateTask with missing list err = %v, want ErrListNotFound", err)
	}
	if renamed, err := st.RenameList(work.ID, "Office"); err != nil || renamed.Name != "Office" {
		t.Fatalf("RenameList = (%+v, %v)", renamed, err)
	}

	task, err := st.CreateTask(model.TaskInput{Title: "Report", StartDate: "2026-12-30", Recurrence: model.RecurrenceDaily, ListID: work.ID})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	// Moving the date and repeating both keep the list.
	if moved, err := st.MoveTaskDate(task.ID, "2026-12-31", "", model.DateTypeSpecific); err != nil || moved.ListID != work.ID {
		t.Fatalf("MoveTaskDate = (%+v, %v), want list kept", moved, err)
	}
	res, err := st.ToggleTaskDone(task.ID, "2026-12-31")
	if err != nil || res.NextOccurrence == nil || res.NextOccurrence.ListID != work.ID {
		t.Fatalf("ToggleTaskDone = (%+v, %v), want next occurrence in same list", res, err)
	}

	// Deleting the list keeps its tasks.
	if err := st.DeleteList(work.ID); err != nil {
		t.Fatalf("DeleteList: %v", err)
	}
	if err := st.DeleteList(work.ID); !errors.Is(err, ErrListNotFound) {
		t.Fatalf("second DeleteList err = %v, want ErrListNotFound", err)
	}
	lists, err := st.ListLists()
	if err != nil || len(lists) != 0 {
		t.Fatalf("ListLists = (%+v, %v), want empty", lists, err)
	}
	all, err := st.ListAllTasks()
	if err != nil || len(all) != 2 || all[0].ListID != "" || all[1].ListID != "" {
		t.Fatalf("ListAllTasks = (%+v, %v), want 2 tasks without a list", all, err)
	}
}

func TestMigrateAddsListIDToOldDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "old.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := st.CreateTask(model.TaskInput{Title: "Old task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	_ = st.Close()

	// Recreate the v2 shape: no list_id column and no lists table.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	for _, q := range []string{`ALTER TABLE tasks DROP COLUMN list_id`, `DROP TABLE lists`} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = raw.Close()

	st, err = Open(dbPath)
	if err != nil {
		t.Fatalf("reopen old database: %v", err)
	}
	defer st.Close()
	all, err := st.ListAllTasks()
	if err != nil || len(all) != 1 || all[0].Title != "Old task" || all[0].ListID != "" {
		t.Fatalf("ListAllTasks after migrate = (%+v, %v)", all, err)
	}
}

func TestRepeatingTasksAndRangePreservation(t *testing.T) {
	cases := []struct {
		name      string
		dateType  string
		start     string
		end       string
		recur     string
		wantStart string
		wantEnd   string
	}{
		{"daily", model.DateTypeSpecific, "2026-12-30", "", model.RecurrenceDaily, "2026-12-31", ""},
		{"weekly", model.DateTypeSpecific, "2026-12-30", "", model.RecurrenceWeekly, "2027-01-06", ""},
		{"monthly clamped", model.DateTypeSpecific, "2027-01-31", "", model.RecurrenceMonthly, "2027-02-28", ""},
		{"yearly leap clamped", model.DateTypeSpecific, "2024-02-29", "", model.RecurrenceYearly, "2025-02-28", ""},
		{"weekly range preserves span", model.DateTypeRange, "2026-12-28", "2026-12-30", model.RecurrenceWeekly, "2027-01-04", "2027-01-06"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := openTestStore(t)
			task, err := st.CreateTask(model.TaskInput{
				Title:      "Repeat " + tc.name,
				DateType:   tc.dateType,
				StartDate:  tc.start,
				EndDate:    tc.end,
				Recurrence: tc.recur,
			})
			if err != nil {
				t.Fatalf("CreateTask: %v", err)
			}

			res, err := st.ToggleTaskDone(task.ID, tc.start)
			if err != nil {
				t.Fatalf("ToggleTaskDone: %v", err)
			}
			if !res.Task.Done || res.Task.CompletedAt == "" {
				t.Errorf("expected task to be marked done with completed_at: %+v", res.Task)
			}
			if res.NextOccurrence == nil {
				t.Fatal("expected NextOccurrence to be created")
			}
			if res.NextOccurrence.StartDate != tc.wantStart || res.NextOccurrence.EndDate != tc.wantEnd {
				t.Errorf("next dates = (%s, %s), want (%s, %s)",
					res.NextOccurrence.StartDate, res.NextOccurrence.EndDate, tc.wantStart, tc.wantEnd)
			}
			if res.NextOccurrence.ParentRecurID != task.ID {
				t.Errorf("ParentRecurID = %q, want %q", res.NextOccurrence.ParentRecurID, task.ID)
			}

			// Re-toggling undone -> done does not create duplicate occurrence.
			if _, err := st.ToggleTaskDone(task.ID, tc.start); err != nil {
				t.Fatalf("ToggleTaskDone undo: %v", err)
			}
			res2, err := st.ToggleTaskDone(task.ID, tc.start)
			if err != nil {
				t.Fatalf("ToggleTaskDone redo: %v", err)
			}
			if res2.NextOccurrence != nil {
				t.Errorf("expected no duplicate next occurrence, got %+v", res2.NextOccurrence)
			}
		})
	}
}

func TestSearchRemindersSettingsAndExport(t *testing.T) {
	st := openTestStore(t)

	_, err := st.CreateTask(model.TaskInput{
		Title:      "Doctor Appointment",
		Note:       "Bring 100% insurance card",
		StartDate:  "2026-12-30",
		ReminderAt: "2026-12-30T08:00:00Z",
	})
	if err != nil {
		t.Fatalf("CreateTask 1: %v", err)
	}
	_, err = st.CreateTask(model.TaskInput{
		Title:      "Team Standup",
		Note:       "Review roadmap",
		StartDate:  "2026-12-30",
		ReminderAt: "2026-12-30T15:00:00Z",
	})
	if err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}

	// Search matches note case-insensitively and escapes SQL LIKE wildcards.
	hits, err := st.SearchTasks("100%")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(hits) != 1 || hits[0].Title != "Doctor Appointment" {
		t.Fatalf("SearchTasks(100%%) = %+v, want [Doctor Appointment]", hits)
	}

	// Reminders due at 10:00 UTC should only return Doctor Appointment.
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	due, err := st.ListDueReminders(now)
	if err != nil {
		t.Fatalf("ListDueReminders: %v", err)
	}
	if len(due) != 1 || due[0].Title != "Doctor Appointment" {
		t.Fatalf("ListDueReminders = %+v, want [Doctor Appointment]", due)
	}
	if err := st.MarkReminderSent(due[0].ID); err != nil {
		t.Fatalf("MarkReminderSent: %v", err)
	}
	dueAfter, err := st.ListDueReminders(now)
	if err != nil {
		t.Fatalf("ListDueReminders after mark: %v", err)
	}
	if len(dueAfter) != 0 {
		t.Fatalf("expected 0 due reminders after mark sent, got %d", len(dueAfter))
	}

	// Settings defaults.
	defaults, err := st.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings defaults: %v", err)
	}
	if defaults.CalendarSystem != model.CalendarGregorian || !defaults.ShowSecondaryCalendar || defaults.WeekStartsOn != 1 || defaults.Theme != model.ThemeLight {
		t.Errorf("unexpected default settings: %+v", defaults)
	}

	// Save and reload settings.
	saved, err := st.SaveSettings(model.Settings{
		CalendarSystem:        model.CalendarEthiopian,
		ShowSecondaryCalendar: false,
		WeekStartsOn:          0,
		Theme:                 model.ThemeDark,
		SupabaseURL:           "https://example.supabase.co",
		SupabaseAnonKey:       "anon-key",
		SupabaseUserEmail:     "user@example.com",
	})
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := st.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings reload: %v", err)
	}
	if loaded != saved {
		t.Errorf("loaded settings = %+v, want %+v", loaded, saved)
	}

	// Meta round-trip.
	if err := st.SetMeta("last_sync_at", "2026-12-30T10:00:00Z"); err != nil {
		t.Fatalf("SetMeta: %v", err)
	}
	metaVal, err := st.GetMeta("last_sync_at")
	if err != nil || metaVal != "2026-12-30T10:00:00Z" {
		t.Errorf("GetMeta = (%q, %v), want 2026-12-30T10:00:00Z", metaVal, err)
	}

	// Export JSON structure.
	raw, err := st.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	var exported struct {
		Version    string          `json:"version"`
		ExportedAt string          `json:"exported_at"`
		Settings   model.Settings  `json:"settings"`
		Tasks      []model.Task    `json:"tasks"`
		Subtasks   []model.Subtask `json:"subtasks"`
	}
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("unmarshal export JSON: %v", err)
	}
	if exported.Version != "4" || exported.ExportedAt == "" || len(exported.Tasks) != 2 || exported.Subtasks == nil {
		t.Errorf("unexpected export payload: %+v", exported)
	}
}

func TestUndatedTasks(t *testing.T) {
	st := openTestStore(t)

	// Range task still requires valid start_date and end_date.
	if _, err := st.CreateTask(model.TaskInput{
		Title:    "Bad undated range",
		DateType: model.DateTypeRange,
	}); err == nil {
		t.Fatal("expected error for range task without start_date")
	}

	// Dated task comes before undated tasks in ListAllTasks.
	dated, err := st.CreateTask(model.TaskInput{
		Title:     "Dated task",
		StartDate: "2026-12-30",
	})
	if err != nil {
		t.Fatalf("create dated task: %v", err)
	}

	// Undated task with non-empty end_date should normalize end_date to "".
	undated, err := st.CreateTask(model.TaskInput{
		Title:      "Someday idea",
		StartDate:  "",
		EndDate:    "2026-12-31",
		Recurrence: model.RecurrenceDaily,
	})
	if err != nil {
		t.Fatalf("create undated task: %v", err)
	}
	if undated.StartDate != "" || undated.EndDate != "" {
		t.Fatalf("expected empty dates, got start=%q end=%q", undated.StartDate, undated.EndDate)
	}

	// Appears in ListAllTasks after dated tasks.
	all, err := st.ListAllTasks()
	if err != nil {
		t.Fatalf("ListAllTasks: %v", err)
	}
	if len(all) != 2 || all[0].ID != dated.ID || all[1].ID != undated.ID {
		t.Fatalf("ListAllTasks order = %+v, want [dated, undated]", all)
	}

	// Excluded from day, range, and overdue queries.
	dayTasks, err := st.ListTasksForDay("2026-12-30")
	if err != nil {
		t.Fatalf("ListTasksForDay: %v", err)
	}
	if len(dayTasks) != 1 || dayTasks[0].ID != dated.ID {
		t.Fatalf("ListTasksForDay = %+v, want only dated task", dayTasks)
	}

	rangeTasks, err := st.ListTasksForRange("2000-01-01", "2099-12-31")
	if err != nil {
		t.Fatalf("ListTasksForRange: %v", err)
	}
	if len(rangeTasks) != 1 || rangeTasks[0].ID != dated.ID {
		t.Fatalf("ListTasksForRange = %+v, want only dated task", rangeTasks)
	}

	overdue, err := st.ListOverdueTasks("2027-01-10")
	if err != nil {
		t.Fatalf("ListOverdueTasks: %v", err)
	}
	if len(overdue) != 1 || overdue[0].ID != dated.ID {
		t.Fatalf("ListOverdueTasks = %+v, want only dated task", overdue)
	}

	// Completing a repeating undated task does not spawn a next occurrence.
	res, err := st.ToggleTaskDone(undated.ID, "2026-12-30")
	if err != nil {
		t.Fatalf("ToggleTaskDone undated: %v", err)
	}
	if !res.Task.Done || res.NextOccurrence != nil {
		t.Fatalf("unexpected toggle result for undated repeating task: %+v", res)
	}
}

func TestSubtasksCRUDAndAttachment(t *testing.T) {
	st := openTestStore(t)

	task, err := st.CreateTask(model.TaskInput{
		Title:     "Launch prep",
		StartDate: "2026-12-30",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Newly fetched task has non-nil empty subtasks slice (encodes as [] not null).
	fetched, err := st.GetTask(task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if fetched.Subtasks == nil || len(fetched.Subtasks) != 0 {
		t.Fatalf("expected non-nil empty subtasks, got %#v", fetched.Subtasks)
	}

	// Validation: empty title or missing task.
	if _, err := st.AddSubtask(task.ID, "   "); err == nil {
		t.Fatal("expected error for empty subtask title")
	}
	if _, err := st.AddSubtask("nonexistent-id", "Step"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing task, got %v", err)
	}

	// Add two subtasks.
	s1, err := st.AddSubtask(task.ID, "  Draft notes  ")
	if err != nil {
		t.Fatalf("AddSubtask 1: %v", err)
	}
	s2, err := st.AddSubtask(task.ID, "Ship build")
	if err != nil {
		t.Fatalf("AddSubtask 2: %v", err)
	}
	if s1.Title != "Draft notes" || s1.SortOrder != 0 || s2.SortOrder != 1 || !s1.Dirty {
		t.Fatalf("unexpected subtasks: s1=%+v s2=%+v", s1, s2)
	}

	// Toggle and rename s1.
	toggled, err := st.ToggleSubtaskDone(s1.ID)
	if err != nil {
		t.Fatalf("ToggleSubtaskDone: %v", err)
	}
	if !toggled.Done {
		t.Fatalf("expected toggled subtask to be done")
	}

	renamed, err := st.UpdateSubtaskTitle(s1.ID, "Finalize notes")
	if err != nil {
		t.Fatalf("UpdateSubtaskTitle: %v", err)
	}
	if renamed.Title != "Finalize notes" || !renamed.Done {
		t.Fatalf("unexpected renamed subtask: %+v", renamed)
	}

	// Verify attachment via GetTask and ListTasksForDay.
	got, err := st.GetTask(task.ID)
	if err != nil {
		t.Fatalf("GetTask with subtasks: %v", err)
	}
	if len(got.Subtasks) != 2 || got.Subtasks[0].Title != "Finalize notes" || !got.Subtasks[0].Done {
		t.Fatalf("unexpected GetTask subtasks: %+v", got.Subtasks)
	}

	dayTasks, err := st.ListTasksForDay("2026-12-30")
	if err != nil {
		t.Fatalf("ListTasksForDay: %v", err)
	}
	if len(dayTasks) != 1 || len(dayTasks[0].Subtasks) != 2 {
		t.Fatalf("expected 2 attached subtasks in ListTasksForDay, got %+v", dayTasks)
	}

	// Export JSON includes top-level subtasks.
	raw, err := st.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	var exported struct {
		Subtasks []model.Subtask `json:"subtasks"`
	}
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("unmarshal export JSON: %v", err)
	}
	if len(exported.Subtasks) != 2 {
		t.Fatalf("expected 2 exported subtasks, got %d", len(exported.Subtasks))
	}

	// Soft-delete s2 hides it from attached subtasks and returns ErrNotFound on repeat delete.
	if err := st.DeleteSubtask(s2.ID); err != nil {
		t.Fatalf("DeleteSubtask: %v", err)
	}
	if err := st.DeleteSubtask(s2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteSubtask err = %v, want ErrNotFound", err)
	}
	afterDel, err := st.GetTask(task.ID)
	if err != nil {
		t.Fatalf("GetTask after subtask delete: %v", err)
	}
	if len(afterDel.Subtasks) != 1 || afterDel.Subtasks[0].ID != s1.ID {
		t.Fatalf("unexpected subtasks after delete: %+v", afterDel.Subtasks)
	}
}

func TestMoveTaskDate(t *testing.T) {
	st := openTestStore(t)

	task, err := st.CreateTask(model.TaskInput{
		Title:     "Design review",
		StartDate: "2026-12-30",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, err := st.AddSubtask(task.ID, "Prepare slides"); err != nil {
		t.Fatalf("AddSubtask: %v", err)
	}

	// Move to another day.
	moved, err := st.MoveTaskDate(task.ID, "2026-12-31", "", model.DateTypeSpecific)
	if err != nil {
		t.Fatalf("MoveTaskDate specific: %v", err)
	}
	if moved.StartDate != "2026-12-31" || moved.EndDate != "" || moved.DateType != model.DateTypeSpecific || len(moved.Subtasks) != 1 {
		t.Fatalf("unexpected moved task: %+v", moved)
	}

	// Convert to range across days.
	ranged, err := st.MoveTaskDate(task.ID, "2026-12-30", "2027-01-02", model.DateTypeRange)
	if err != nil {
		t.Fatalf("MoveTaskDate range: %v", err)
	}
	if ranged.DateType != model.DateTypeRange || ranged.StartDate != "2026-12-30" || ranged.EndDate != "2027-01-02" || len(ranged.Subtasks) != 1 {
		t.Fatalf("unexpected ranged task: %+v", ranged)
	}

	// Invalid range is rejected.
	if _, err := st.MoveTaskDate(task.ID, "2027-01-05", "2027-01-02", model.DateTypeRange); err == nil {
		t.Fatal("expected error when moving to invalid range")
	}

	// Un-schedule task.
	unscheduled, err := st.MoveTaskDate(task.ID, "", "", model.DateTypeSpecific)
	if err != nil {
		t.Fatalf("MoveTaskDate unschedule: %v", err)
	}
	if unscheduled.StartDate != "" || unscheduled.EndDate != "" || unscheduled.DateType != model.DateTypeSpecific || len(unscheduled.Subtasks) != 1 {
		t.Fatalf("unexpected unscheduled task: %+v", unscheduled)
	}
}
