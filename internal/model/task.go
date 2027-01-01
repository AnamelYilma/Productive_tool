package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DateTypeSpecific = "specific"
	DateTypeDeadline = "deadline"
	DateTypeRange    = "range"

	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"

	RecurrenceNone    = "none"
	RecurrenceDaily   = "daily"
	RecurrenceWeekly  = "weekly"
	RecurrenceMonthly = "monthly"
	RecurrenceYearly  = "yearly"

	CalendarGregorian = "gregorian"
	CalendarEthiopian = "ethiopian"

	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// Task represents a persisted todo/calendar item.
type Task struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Note          string    `json:"note"`
	DateType      string    `json:"date_type"`  // specific, deadline, range
	StartDate     string    `json:"start_date"` // YYYY-MM-DD (Gregorian canonical)
	EndDate       string    `json:"end_date"`   // YYYY-MM-DD; empty for non-range
	Done          bool      `json:"done"`
	CompletedAt   string    `json:"completed_at"` // RFC3339 or ""
	Priority      string    `json:"priority"`     // low, medium, high
	Recurrence    string    `json:"recurrence"`   // none, daily, weekly, monthly, yearly; chosen days as in weekly:1,3 (see RepeatDays)
	ReminderAt    string    `json:"reminder_at"`  // RFC3339, local "YYYY-MM-DDTHH:MM", or ""
	ReminderSent  bool      `json:"reminder_sent"`
	SortOrder     int       `json:"sort_order"`
	ParentRecurID string    `json:"parent_recur_id"`
	ListID        string    `json:"list_id"`   // user list; "" when in no list
	RecurDay      int       `json:"recur_day"` // day of month a repeat aims for; 0 = start_date's day
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
	DeletedAt     string    `json:"deleted_at"`
	Dirty         bool      `json:"dirty"`
	Subtasks      []Subtask `json:"subtasks"`
}

// Subtask represents a checklist item nested under a task.
type Subtask struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DeletedAt string `json:"deleted_at"`
	Dirty     bool   `json:"dirty"`
}

// List is a user-created category that tasks can optionally belong to.
type List struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DeletedAt string `json:"deleted_at"`
	Dirty     bool   `json:"dirty"`
}

// TaskInput carries user-editable fields for creating or updating a task.
type TaskInput struct {
	Title      string `json:"title"`
	Note       string `json:"note"`
	DateType   string `json:"date_type"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	Priority   string `json:"priority"`
	Recurrence string `json:"recurrence"`
	ReminderAt string `json:"reminder_at"`
	ListID     string `json:"list_id"`
	Done       *bool  `json:"done"`
}

// ToggleResult is returned when toggling a task's completion status.
type ToggleResult struct {
	Task           *Task `json:"task"`
	NextOccurrence *Task `json:"next_occurrence,omitempty"`
}

// Stats summarizes task counts for a day or date range.
type Stats struct {
	Done    int `json:"done"`
	Left    int `json:"left"`
	Overdue int `json:"overdue"`
	Total   int `json:"total"`
}

// Settings holds persisted application preferences.
type Settings struct {
	CalendarSystem        string `json:"calendar_system"` // gregorian | ethiopian
	ShowSecondaryCalendar bool   `json:"show_secondary_calendar"`
	WeekStartsOn          int    `json:"week_starts_on"` // 0=Sun, 1=Mon
	Theme                 string `json:"theme"`          // light | dark | system
	SupabaseURL           string `json:"supabase_url"`
	SupabaseAnonKey       string `json:"supabase_anon_key"`
	SupabaseUserEmail     string `json:"supabase_user_email"`
}

// SyncResult reports the outcome of a sync attempt.
type SyncResult struct {
	Synced     bool   `json:"synced"`
	Pushed     int    `json:"pushed"`
	Pulled     int    `json:"pulled"`
	Message    string `json:"message"`
	LastSyncAt string `json:"last_sync_at"`
}

// AppInfo exposes diagnostics and status for the UI.
type AppInfo struct {
	Version        string `json:"version"`
	DBPath         string `json:"db_path"`
	TaskCount      int    `json:"task_count"`
	DirtyCount     int    `json:"dirty_count"`
	SyncConfigured bool   `json:"sync_configured"`
	LastSyncAt     string `json:"last_sync_at"`
}

// ValidateAndNormalize trims inputs, applies defaults, and checks field validity.
func (i *TaskInput) ValidateAndNormalize() error {
	i.Title = strings.TrimSpace(i.Title)
	if i.Title == "" {
		return fmt.Errorf("title is required")
	}

	i.Note = strings.TrimSpace(i.Note)
	i.ListID = strings.TrimSpace(i.ListID)
	i.DateType = strings.TrimSpace(strings.ToLower(i.DateType))
	if i.DateType == "" {
		i.DateType = DateTypeSpecific
	}
	switch i.DateType {
	case DateTypeSpecific, DateTypeDeadline, DateTypeRange:
	default:
		return fmt.Errorf("invalid date_type %q: must be specific, deadline, or range", i.DateType)
	}

	i.Priority = strings.TrimSpace(strings.ToLower(i.Priority))
	if i.Priority == "" {
		i.Priority = PriorityMedium
	}
	switch i.Priority {
	case PriorityLow, PriorityMedium, PriorityHigh:
	default:
		return fmt.Errorf("invalid priority %q: must be low, medium, or high", i.Priority)
	}

	i.Recurrence = strings.TrimSpace(strings.ToLower(i.Recurrence))
	if i.Recurrence == "" {
		i.Recurrence = RecurrenceNone
	}
	if _, _, err := RepeatDays(i.Recurrence); err != nil {
		return err
	}

	i.StartDate = strings.TrimSpace(i.StartDate)
	i.EndDate = strings.TrimSpace(i.EndDate)
	if i.DateType == DateTypeRange {
		if err := validateISODate(i.StartDate); err != nil {
			return fmt.Errorf("invalid start_date %q: %w", i.StartDate, err)
		}
		if err := validateISODate(i.EndDate); err != nil {
			return fmt.Errorf("invalid end_date %q: %w", i.EndDate, err)
		}
		if i.EndDate < i.StartDate {
			return fmt.Errorf("end_date %q must be on or after start_date %q", i.EndDate, i.StartDate)
		}
	} else if i.StartDate != "" {
		if err := validateISODate(i.StartDate); err != nil {
			return fmt.Errorf("invalid start_date %q: %w", i.StartDate, err)
		}
		i.EndDate = ""
	} else {
		i.EndDate = ""
	}

	i.ReminderAt = strings.TrimSpace(i.ReminderAt)
	if i.ReminderAt != "" {
		if _, err := ParseReminderTime(i.ReminderAt, time.Local); err != nil {
			return fmt.Errorf("invalid reminder_at %q: %w", i.ReminderAt, err)
		}
	}

	return nil
}

// RepeatDays splits a recurrence into its kind and the days chosen for it: "weekly:1,3" repeats on
// Monday and Wednesday (0 = Sunday), "monthly:1,15" on those days of the month.
// Without chosen days, the task's own date decides.
func RepeatDays(recurrence string) (kind string, days []int, err error) {
	kind, list, chosen := strings.Cut(recurrence, ":")
	low, high := 0, -1
	switch kind {
	case RecurrenceNone, RecurrenceDaily, RecurrenceYearly:
	case RecurrenceWeekly:
		low, high = 0, 6
	case RecurrenceMonthly:
		low, high = 1, 31
	default:
		return "", nil, fmt.Errorf("invalid recurrence %q: must be none, daily, weekly, monthly, or yearly", recurrence)
	}
	if !chosen {
		return kind, nil, nil
	}
	for _, s := range strings.Split(list, ",") {
		day, err := strconv.Atoi(s)
		if err != nil || day < low || day > high {
			return "", nil, fmt.Errorf("invalid day %q in recurrence %q", s, recurrence)
		}
		days = append(days, day)
	}
	return kind, days, nil
}

// RepeatsOn reports whether date is one of the chosen days. A day that a month does not have falls on its last day.
func RepeatsOn(kind string, days []int, date time.Time) bool {
	if kind == RecurrenceWeekly {
		return slices.Contains(days, int(date.Weekday()))
	}
	last := date.AddDate(0, 0, 1).Day() == 1
	return slices.ContainsFunc(days, func(d int) bool { return d == date.Day() || last && d > date.Day() })
}

// ParseReminderTime parses either an RFC3339 timestamp or a local YYYY-MM-DDTHH:MM[:SS] string.
func ParseReminderTime(raw string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 or YYYY-MM-DDTHH:MM")
}

func validateISODate(s string) error {
	if len(s) != 10 {
		return fmt.Errorf("expected YYYY-MM-DD")
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return fmt.Errorf("expected valid YYYY-MM-DD date")
	}
	return nil
}
