package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"todo-calendar/internal/model"
)

const (
	schemaVersion = "4"

	// FinishedRetention is how long a finished task is kept before it is permanently deleted.
	FinishedRetention = 7 * 24 * time.Hour

	settingCalendarSystem        = "calendar_system"
	settingShowSecondaryCalendar = "show_secondary_calendar"
	settingWeekStartsOn          = "week_starts_on"
	settingTheme                 = "theme"
	settingSupabaseURL           = "supabase_url"
	settingSupabaseAnonKey       = "supabase_anon_key"
	settingSupabaseUserEmail     = "supabase_user_email"

	taskColumns = `id, title, note, date_type, start_date, end_date, done, completed_at,
		priority, recurrence, reminder_at, reminder_sent, sort_order, parent_recur_id, list_id, recur_day,
		created_at, updated_at, deleted_at, dirty`

	listColumns = `id, name, sort_order, created_at, updated_at, deleted_at, dirty`

	subtaskColumns = `id, task_id, title, done, sort_order, created_at, updated_at, deleted_at, dirty`
)

// ErrNotFound is returned when a requested task does not exist or is soft-deleted.
var ErrNotFound = errors.New("task not found")

// ErrListNotFound is returned when a requested list does not exist or is soft-deleted.
var ErrListNotFound = errors.New("list not found")

// Store wraps the local SQLite database.
type Store struct {
	db     *sql.DB
	dbPath string
}

// DefaultDBPath returns %APPDATA%\TodoCalendar\data.db on Windows (via os.UserConfigDir).
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "TodoCalendar", "data.db"), nil
}

// Open initializes the SQLite database at dbPath, applies pragmas, and runs migrations.
func Open(dbPath string) (*Store, error) {
	dbPath = strings.TrimSpace(dbPath)
	if dbPath == "" {
		return nil, fmt.Errorf("database path is required")
	}

	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file::memory:") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %s: %w", p, err)
		}
	}

	s := &Store{db: db, dbPath: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			date_type TEXT NOT NULL DEFAULT 'specific',
			start_date TEXT NOT NULL,
			end_date TEXT NOT NULL DEFAULT '',
			done INTEGER NOT NULL DEFAULT 0,
			completed_at TEXT NOT NULL DEFAULT '',
			priority TEXT NOT NULL DEFAULT 'medium',
			recurrence TEXT NOT NULL DEFAULT 'none',
			reminder_at TEXT NOT NULL DEFAULT '',
			reminder_sent INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			parent_recur_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			deleted_at TEXT NOT NULL DEFAULT '',
			dirty INTEGER NOT NULL DEFAULT 1
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_start_date ON tasks(start_date);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_end_date ON tasks(end_date);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_deleted_at ON tasks(deleted_at);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_done ON tasks(done);`,
		`CREATE TABLE IF NOT EXISTS subtasks (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			done INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			deleted_at TEXT NOT NULL DEFAULT '',
			dirty INTEGER NOT NULL DEFAULT 1
		);`,
		`CREATE INDEX IF NOT EXISTS idx_subtasks_task_id ON subtasks(task_id);`,
		`CREATE TABLE IF NOT EXISTS lists (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			deleted_at TEXT NOT NULL DEFAULT '',
			dirty INTEGER NOT NULL DEFAULT 1
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("run migration: %w", err)
		}
	}

	// Databases created before v3 have a tasks table without list_id.
	var hasListID int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = 'list_id'`).Scan(&hasListID); err != nil {
		return fmt.Errorf("inspect tasks columns: %w", err)
	}
	if hasListID == 0 {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN list_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add tasks.list_id: %w", err)
		}
	}

	// Databases created before v4 have no recur_day.
	var hasRecurDay int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = 'recur_day'`).Scan(&hasRecurDay); err != nil {
		return fmt.Errorf("inspect tasks columns: %w", err)
	}
	if hasRecurDay == 0 {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN recur_day INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add tasks.recur_day: %w", err)
		}
	}

	if err := s.SetMeta("schema_version", schemaVersion); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DBPath returns the path used to open the store.
func (s *Store) DBPath() string {
	return s.dbPath
}

// CreateTask validates input and inserts a new task marked dirty for sync.
func (s *Store) CreateTask(input model.TaskInput) (*model.Task, error) {
	if err := input.ValidateAndNormalize(); err != nil {
		return nil, fmt.Errorf("validate task input: %w", err)
	}
	if err := s.checkList(input.ListID); err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	done := false
	completedAt := ""
	if input.Done != nil && *input.Done {
		done = true
		completedAt = now
	}

	var maxOrder int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM tasks WHERE deleted_at = ''`).Scan(&maxOrder)
	if err != nil {
		return nil, fmt.Errorf("query next sort_order: %w", err)
	}

	task := &model.Task{
		ID:            uuid.NewString(),
		Title:         input.Title,
		Note:          input.Note,
		DateType:      input.DateType,
		StartDate:     input.StartDate,
		EndDate:       input.EndDate,
		Done:          done,
		CompletedAt:   completedAt,
		Priority:      input.Priority,
		Recurrence:    input.Recurrence,
		ReminderAt:    input.ReminderAt,
		ReminderSent:  false,
		SortOrder:     maxOrder + 1,
		ParentRecurID: "",
		ListID:        input.ListID,
		CreatedAt:     now,
		UpdatedAt:     now,
		DeletedAt:     "",
		Dirty:         true,
		Subtasks:      []model.Subtask{},
	}

	if err := insertTask(s.db, task); err != nil {
		return nil, fmt.Errorf("insert task: %w", err)
	}
	return task, nil
}

// GetTask fetches a single non-deleted task by ID.
func (s *Store) GetTask(id string) (*model.Task, error) {
	t, err := getTask(s.db, id)
	if err != nil {
		return nil, err
	}
	slice := []model.Task{*t}
	if err := s.attachSubtasks(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

// UpdateTask edits an existing non-deleted task, resetting reminder_sent when reminder_at changes.
func (s *Store) UpdateTask(id string, input model.TaskInput) (*model.Task, error) {
	if err := input.ValidateAndNormalize(); err != nil {
		return nil, fmt.Errorf("validate task input: %w", err)
	}
	if err := s.checkList(input.ListID); err != nil {
		return nil, err
	}

	existing, err := getTask(s.db, id)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if input.StartDate != existing.StartDate {
		existing.RecurDay = 0
	}
	existing.Title = input.Title
	existing.Note = input.Note
	existing.DateType = input.DateType
	existing.StartDate = input.StartDate
	existing.EndDate = input.EndDate
	existing.Priority = input.Priority
	existing.Recurrence = input.Recurrence
	existing.ListID = input.ListID

	if input.ReminderAt != existing.ReminderAt {
		existing.ReminderAt = input.ReminderAt
		existing.ReminderSent = false
	}

	if input.Done != nil {
		if *input.Done && !existing.Done {
			existing.Done = true
			existing.CompletedAt = now
		} else if !*input.Done && existing.Done {
			existing.Done = false
			existing.CompletedAt = ""
		}
	}

	existing.UpdatedAt = now
	existing.Dirty = true

	_, err = s.db.Exec(
		`UPDATE tasks SET
			title = ?, note = ?, date_type = ?, start_date = ?, end_date = ?,
			done = ?, completed_at = ?, priority = ?, recurrence = ?, list_id = ?,
			reminder_at = ?, reminder_sent = ?, recur_day = ?, updated_at = ?, dirty = 1
		 WHERE id = ? AND deleted_at = ''`,
		existing.Title, existing.Note, existing.DateType, existing.StartDate, existing.EndDate,
		boolToInt(existing.Done), existing.CompletedAt, existing.Priority, existing.Recurrence, existing.ListID,
		existing.ReminderAt, boolToInt(existing.ReminderSent), existing.RecurDay, existing.UpdatedAt, id,
	)
	if err != nil {
		return nil, fmt.Errorf("update task %s: %w", id, err)
	}
	slice := []model.Task{*existing}
	if err := s.attachSubtasks(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

// MoveTaskDate updates a task's date fields (or clears them to un-schedule) after validation.
func (s *Store) MoveTaskDate(id, newStartDate, newEndDate, newDateType string) (*model.Task, error) {
	existing, err := getTask(s.db, id)
	if err != nil {
		return nil, err
	}

	input := model.TaskInput{
		Title:      existing.Title,
		Note:       existing.Note,
		DateType:   newDateType,
		StartDate:  newStartDate,
		EndDate:    newEndDate,
		Priority:   existing.Priority,
		Recurrence: existing.Recurrence,
		ReminderAt: existing.ReminderAt,
	}
	if err := input.ValidateAndNormalize(); err != nil {
		return nil, fmt.Errorf("validate task dates: %w", err)
	}

	// A reminder moves with its task
	if input.StartDate != existing.StartDate {
		existing.RecurDay = 0
		if shifted := shiftReminder(existing.ReminderAt, existing.StartDate, input.StartDate); shifted != "" && shifted != existing.ReminderAt {
			existing.ReminderAt = shifted
			existing.ReminderSent = false
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	existing.DateType = input.DateType
	existing.StartDate = input.StartDate
	existing.EndDate = input.EndDate
	existing.UpdatedAt = now
	existing.Dirty = true

	if _, err := s.db.Exec(
		`UPDATE tasks SET date_type = ?, start_date = ?, end_date = ?, reminder_at = ?, reminder_sent = ?, recur_day = ?, updated_at = ?, dirty = 1
		 WHERE id = ? AND deleted_at = ''`,
		existing.DateType, existing.StartDate, existing.EndDate, existing.ReminderAt, boolToInt(existing.ReminderSent),
		existing.RecurDay, existing.UpdatedAt, id,
	); err != nil {
		return nil, fmt.Errorf("move task date %s: %w", id, err)
	}

	slice := []model.Task{*existing}
	if err := s.attachSubtasks(slice); err != nil {
		return nil, err
	}
	return &slice[0], nil
}

// ListLists returns all non-deleted user lists in display order.
func (s *Store) ListLists() ([]model.List, error) {
	rows, err := s.db.Query(`SELECT ` + listColumns + ` FROM lists WHERE deleted_at = '' ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list lists: %w", err)
	}
	defer rows.Close()

	out := make([]model.List, 0)
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			return nil, fmt.Errorf("scan list: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate lists: %w", err)
	}
	return out, nil
}

// CreateList adds a new user list at the end.
func (s *Store) CreateList(name string) (*model.List, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("list name is required")
	}

	var maxOrder int
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM lists WHERE deleted_at = ''`).Scan(&maxOrder); err != nil {
		return nil, fmt.Errorf("query next list sort_order: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	l := &model.List{ID: uuid.NewString(), Name: name, SortOrder: maxOrder + 1, CreatedAt: now, UpdatedAt: now, Dirty: true}
	if _, err := s.db.Exec(
		`INSERT INTO lists (`+listColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		l.ID, l.Name, l.SortOrder, l.CreatedAt, l.UpdatedAt, l.DeletedAt, boolToInt(l.Dirty),
	); err != nil {
		return nil, fmt.Errorf("insert list: %w", err)
	}
	return l, nil
}

// RenameList changes a list's name and marks it dirty.
func (s *Store) RenameList(id, name string) (*model.List, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("list name is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	l, err := scanList(s.db.QueryRow(
		`UPDATE lists SET name = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = '' RETURNING `+listColumns,
		name, now, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrListNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("rename list %s: %w", id, err)
	}
	return &l, nil
}

// DeleteList soft-deletes a list. Its tasks are kept and moved out of the list.
func (s *Store) DeleteList(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin delete list transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(`UPDATE lists SET deleted_at = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`, now, now, id)
	if err != nil {
		return fmt.Errorf("soft-delete list %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted list rows: %w", err)
	}
	if n == 0 {
		return ErrListNotFound
	}
	if _, err := tx.Exec(`UPDATE tasks SET list_id = '', updated_at = ?, dirty = 1 WHERE list_id = ?`, now, id); err != nil {
		return fmt.Errorf("detach tasks from list %s: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete list transaction: %w", err)
	}
	return nil
}

func (s *Store) checkList(id string) error {
	if id == "" {
		return nil
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM lists WHERE id = ? AND deleted_at = ''`, id).Scan(&n); err != nil {
		return fmt.Errorf("check list %s: %w", id, err)
	}
	if n == 0 {
		return ErrListNotFound
	}
	return nil
}

// AddSubtask creates a new non-deleted subtask on an existing task.
func (s *Store) AddSubtask(taskID, title string) (*model.Subtask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("subtask title is required")
	}
	if _, err := getTask(s.db, taskID); err != nil {
		return nil, err
	}

	var maxOrder int
	if err := s.db.QueryRow(
		`SELECT COALESCE(MAX(sort_order), -1) FROM subtasks WHERE task_id = ? AND deleted_at = ''`,
		taskID,
	).Scan(&maxOrder); err != nil {
		return nil, fmt.Errorf("query next subtask sort_order: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	st := &model.Subtask{
		ID:        uuid.NewString(),
		TaskID:    taskID,
		Title:     title,
		Done:      false,
		SortOrder: maxOrder + 1,
		CreatedAt: now,
		UpdatedAt: now,
		DeletedAt: "",
		Dirty:     true,
	}

	if err := insertSubtask(s.db, st); err != nil {
		return nil, fmt.Errorf("insert subtask: %w", err)
	}
	return st, nil
}

// ToggleSubtaskDone flips a subtask's done status and marks it dirty.
func (s *Store) ToggleSubtaskDone(id string) (*model.Subtask, error) {
	st, err := getSubtask(s.db, id)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	st.Done = !st.Done
	st.UpdatedAt = now
	st.Dirty = true

	if _, err := s.db.Exec(
		`UPDATE subtasks SET done = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		boolToInt(st.Done), st.UpdatedAt, id,
	); err != nil {
		return nil, fmt.Errorf("toggle subtask %s: %w", id, err)
	}
	return st, nil
}

// UpdateSubtaskTitle updates a subtask's title and marks it dirty.
func (s *Store) UpdateSubtaskTitle(id, title string) (*model.Subtask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("subtask title is required")
	}
	st, err := getSubtask(s.db, id)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	st.Title = title
	st.UpdatedAt = now
	st.Dirty = true

	if _, err := s.db.Exec(
		`UPDATE subtasks SET title = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		st.Title, st.UpdatedAt, id,
	); err != nil {
		return nil, fmt.Errorf("update subtask %s: %w", id, err)
	}
	return st, nil
}

// DeleteSubtask soft-deletes a subtask by setting deleted_at, updated_at, and dirty=1.
func (s *Store) DeleteSubtask(id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE subtasks SET deleted_at = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		now, now, id,
	)
	if err != nil {
		return fmt.Errorf("soft-delete subtask %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted subtask rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreTask brings back a soft-deleted task.
func (s *Store) RestoreTask(id string) error {
	return s.restoreRow("tasks", id)
}

// RestoreSubtask brings back a soft-deleted subtask.
func (s *Store) RestoreSubtask(id string) error {
	return s.restoreRow("subtasks", id)
}

func (s *Store) restoreRow(table, id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE `+table+` SET deleted_at = '', updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at != ''`, now, id)
	if err != nil {
		return fmt.Errorf("restore %s %s: %w", table, id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check restored rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// PurgeFinished permanently deletes tasks (and their subtasks) finished more than FinishedRetention before now.
func (s *Store) PurgeFinished(now time.Time) (int64, error) {
	cutoff := now.Add(-FinishedRetention).UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`DELETE FROM tasks WHERE done = 1 AND completed_at != '' AND completed_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("purge finished tasks: %w", err)
	}
	return res.RowsAffected()
}

// DeleteTask soft-deletes a task by setting deleted_at, updated_at, and dirty=1.
func (s *Store) DeleteTask(id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE tasks SET deleted_at = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		now, now, id,
	)
	if err != nil {
		return fmt.Errorf("soft-delete task %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ToggleTaskDone flips done state; completing a repeating task spawns its next occurrence.
func (s *Store) ToggleTaskDone(id string, today string) (*model.ToggleResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin toggle transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	task, err := getTask(tx, id)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	wasDone := task.Done
	task.Done = !task.Done
	if task.Done {
		task.CompletedAt = now
	} else {
		task.CompletedAt = ""
	}
	task.UpdatedAt = now
	task.Dirty = true

	if _, err := tx.Exec(
		`UPDATE tasks SET done = ?, completed_at = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		boolToInt(task.Done), task.CompletedAt, task.UpdatedAt, task.ID,
	); err != nil {
		return nil, fmt.Errorf("toggle task %s: %w", id, err)
	}

	taskSlice := []model.Task{*task}
	if err := attachSubtasksWith(tx, taskSlice); err != nil {
		return nil, err
	}
	task = &taskSlice[0]

	var nextOcc *model.Task
	if !wasDone && task.Done && task.Recurrence != model.RecurrenceNone && task.StartDate != "" {
		nextStart, nextEnd, err := nextOccurrenceDates(task, today)
		if err != nil {
			return nil, fmt.Errorf("compute next recurrence for task %s: %w", id, err)
		}

		rootID := task.ParentRecurID
		if rootID == "" {
			rootID = task.ID
		}

		var exists int
		if err := tx.QueryRow(
			`SELECT COUNT(*) FROM tasks WHERE parent_recur_id = ? AND start_date = ? AND done = 0 AND deleted_at = ''`,
			rootID, nextStart,
		).Scan(&exists); err != nil {
			return nil, fmt.Errorf("check existing recurrence: %w", err)
		}

		if exists == 0 {
			var maxOrder int
			if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM tasks WHERE deleted_at = ''`).Scan(&maxOrder); err != nil {
				return nil, fmt.Errorf("query next sort_order: %w", err)
			}

			nextReminder := shiftReminder(task.ReminderAt, task.StartDate, nextStart)
			nextOcc = &model.Task{
				ID:            uuid.NewString(),
				Title:         task.Title,
				Note:          task.Note,
				DateType:      task.DateType,
				StartDate:     nextStart,
				EndDate:       nextEnd,
				Done:          false,
				CompletedAt:   "",
				Priority:      task.Priority,
				Recurrence:    task.Recurrence,
				ReminderAt:    nextReminder,
				ReminderSent:  false,
				SortOrder:     maxOrder + 1,
				ParentRecurID: rootID,
				ListID:        task.ListID,
				RecurDay:      recurDay(task),
				CreatedAt:     now,
				UpdatedAt:     now,
				DeletedAt:     "",
				Dirty:         true,
				Subtasks:      []model.Subtask{},
			}
			if err := insertTask(tx, nextOcc); err != nil {
				return nil, fmt.Errorf("insert next recurrence: %w", err)
			}
			for _, sub := range task.Subtasks {
				sub.ID = uuid.NewString()
				sub.TaskID = nextOcc.ID
				sub.Done = false
				sub.CreatedAt = now
				sub.UpdatedAt = now
				sub.Dirty = true
				if err := insertSubtask(tx, &sub); err != nil {
					return nil, fmt.Errorf("copy subtask to next recurrence: %w", err)
				}
				nextOcc.Subtasks = append(nextOcc.Subtasks, sub)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit toggle transaction: %w", err)
	}
	return &model.ToggleResult{
		Task:           task,
		NextOccurrence: nextOcc,
	}, nil
}

// ReorderTasks applies the given relative order, keeping tasks outside ids in their current places.
func (s *Store) ReorderTasks(ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin reorder transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT id, sort_order FROM tasks WHERE deleted_at = '' ORDER BY done ASC, sort_order ASC, created_at ASC`)
	if err != nil {
		return fmt.Errorf("load current order: %w", err)
	}
	defer rows.Close()
	var current []string
	orders := make(map[string]int)
	for rows.Next() {
		var id string
		var order int
		if err := rows.Scan(&id, &order); err != nil {
			return fmt.Errorf("scan current order: %w", err)
		}
		current = append(current, id)
		orders[id] = order
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate current order: %w", err)
	}

	moved := make(map[string]bool, len(ids))
	queue := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := orders[id]; ok && !moved[id] {
			moved[id] = true
			queue = append(queue, id)
		}
	}

	stmt, err := tx.Prepare(`UPDATE tasks SET sort_order = ?, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`)
	if err != nil {
		return fmt.Errorf("prepare reorder statement: %w", err)
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for i, id := range current {
		if moved[id] {
			id, queue = queue[0], queue[1:]
		}
		if orders[id] == i {
			continue
		}
		if _, err := stmt.Exec(i, now, id); err != nil {
			return fmt.Errorf("update sort_order for %s: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reorder transaction: %w", err)
	}
	return nil
}

// ListTasksForDay returns non-deleted tasks active on date (YYYY-MM-DD).
func (s *Store) ListTasksForDay(date string) ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT `+taskColumns+` FROM tasks
		 WHERE deleted_at = ''
		   AND start_date != ''
		   AND ((date_type = ? AND start_date <= ? AND end_date >= ?)
		     OR (date_type != ? AND start_date = ?))
		 ORDER BY done ASC, sort_order ASC, created_at ASC`,
		model.DateTypeRange, date, date, model.DateTypeRange, date,
	)
	if err != nil {
		return nil, fmt.Errorf("list tasks for day %s: %w", date, err)
	}
	tasks, err := scanTasks(rows)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.attachSubtasks(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// ListTasksForRange returns non-deleted tasks overlapping [startDate, endDate].
func (s *Store) ListTasksForRange(startDate, endDate string) ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT `+taskColumns+` FROM tasks
		 WHERE deleted_at = ''
		   AND start_date != ''
		   AND start_date <= ?
		   AND COALESCE(NULLIF(end_date, ''), start_date) >= ?
		 ORDER BY done ASC, start_date ASC, sort_order ASC, created_at ASC`,
		endDate, startDate,
	)
	if err != nil {
		return nil, fmt.Errorf("list tasks for range %s..%s: %w", startDate, endDate, err)
	}
	tasks, err := scanTasks(rows)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.attachSubtasks(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// ListOverdueTasks returns undone, non-deleted tasks whose effective end date is before today.
func (s *Store) ListOverdueTasks(today string) ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT `+taskColumns+` FROM tasks
		 WHERE deleted_at = ''
		   AND done = 0
		   AND start_date != ''
		   AND COALESCE(NULLIF(end_date, ''), start_date) < ?
		 ORDER BY COALESCE(NULLIF(end_date, ''), start_date) ASC, sort_order ASC, created_at ASC`,
		today,
	)
	if err != nil {
		return nil, fmt.Errorf("list overdue tasks before %s: %w", today, err)
	}
	tasks, err := scanTasks(rows)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.attachSubtasks(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// ListAllTasks returns all non-deleted tasks.
func (s *Store) ListAllTasks() ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT ` + taskColumns + ` FROM tasks
		 WHERE deleted_at = ''
		 ORDER BY done ASC, CASE WHEN start_date = '' THEN 1 ELSE 0 END ASC, start_date ASC, sort_order ASC, created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list all tasks: %w", err)
	}
	tasks, err := scanTasks(rows)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.attachSubtasks(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// SearchTasks performs a case-insensitive substring match against title and note.
func (s *Store) SearchTasks(query string) ([]model.Task, error) {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return []model.Task{}, nil
	}
	pattern := "%" + escapeLike(q) + "%"
	rows, err := s.db.Query(
		`SELECT `+taskColumns+` FROM tasks
		 WHERE deleted_at = ''
		   AND (LOWER(title) LIKE ? ESCAPE '\' OR LOWER(note) LIKE ? ESCAPE '\')
		 ORDER BY done ASC, CASE WHEN start_date = '' THEN 1 ELSE 0 END ASC, start_date ASC, sort_order ASC, created_at ASC`,
		pattern, pattern,
	)
	if err != nil {
		return nil, fmt.Errorf("search tasks %q: %w", query, err)
	}
	tasks, err := scanTasks(rows)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if err := s.attachSubtasks(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// GetStatsForDay computes Done, Left, Overdue, and Total for tasks active on date.
func (s *Store) GetStatsForDay(date, today string) (model.Stats, error) {
	tasks, err := s.ListTasksForDay(date)
	if err != nil {
		return model.Stats{}, err
	}
	return computeStats(tasks, today), nil
}

// GetStatsForRange computes Done, Left, Overdue, and Total for tasks overlapping [startDate, endDate].
func (s *Store) GetStatsForRange(startDate, endDate, today string) (model.Stats, error) {
	tasks, err := s.ListTasksForRange(startDate, endDate)
	if err != nil {
		return model.Stats{}, err
	}
	return computeStats(tasks, today), nil
}

// ListDueReminders returns non-deleted undone tasks with unsent reminders at or before now.
func (s *Store) ListDueReminders(now time.Time) ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT ` + taskColumns + ` FROM tasks
		 WHERE deleted_at = ''
		   AND done = 0
		   AND reminder_sent = 0
		   AND reminder_at != ''
		 ORDER BY reminder_at ASC, created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list due reminders: %w", err)
	}
	defer rows.Close()

	candidates, err := scanTasks(rows)
	if err != nil {
		return nil, err
	}

	due := make([]model.Task, 0)
	for _, task := range candidates {
		rt, err := model.ParseReminderTime(task.ReminderAt, now.Location())
		if err != nil {
			continue
		}
		if !rt.After(now) {
			due = append(due, task)
		}
	}
	return due, nil
}

// MarkReminderSent records that a task's reminder notification has been dispatched.
func (s *Store) MarkReminderSent(id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE tasks SET reminder_sent = 1, updated_at = ?, dirty = 1 WHERE id = ? AND deleted_at = ''`,
		now, id,
	)
	if err != nil {
		return fmt.Errorf("mark reminder sent for %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated reminder rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetSettings loads application preferences with sensible defaults.
func (s *Store) GetSettings() (model.Settings, error) {
	out := model.Settings{
		CalendarSystem:        model.CalendarGregorian,
		ShowSecondaryCalendar: true,
		WeekStartsOn:          1,
		Theme:                 model.ThemeDark,
	}

	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return out, fmt.Errorf("query settings: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, fmt.Errorf("scan setting: %w", err)
		}
		switch k {
		case settingCalendarSystem:
			if v == model.CalendarGregorian || v == model.CalendarEthiopian {
				out.CalendarSystem = v
			}
		case settingShowSecondaryCalendar:
			if b, err := strconv.ParseBool(v); err == nil {
				out.ShowSecondaryCalendar = b
			}
		case settingWeekStartsOn:
			if n, err := strconv.Atoi(v); err == nil && (n == 0 || n == 1) {
				out.WeekStartsOn = n
			}
		case settingTheme:
			if v == model.ThemeLight || v == model.ThemeDark || v == model.ThemeSystem {
				out.Theme = v
			}
		case settingSupabaseURL:
			out.SupabaseURL = v
		case settingSupabaseAnonKey:
			out.SupabaseAnonKey = v
		case settingSupabaseUserEmail:
			out.SupabaseUserEmail = v
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate settings: %w", err)
	}
	return out, nil
}

// SaveSettings normalizes and persists application preferences.
func (s *Store) SaveSettings(settings model.Settings) (model.Settings, error) {
	if settings.CalendarSystem != model.CalendarEthiopian {
		settings.CalendarSystem = model.CalendarGregorian
	}
	if settings.WeekStartsOn != 0 {
		settings.WeekStartsOn = 1
	}
	switch settings.Theme {
	case model.ThemeLight, model.ThemeDark, model.ThemeSystem:
	default:
		settings.Theme = model.ThemeLight
	}
	settings.SupabaseURL = strings.TrimSpace(settings.SupabaseURL)
	settings.SupabaseAnonKey = strings.TrimSpace(settings.SupabaseAnonKey)
	settings.SupabaseUserEmail = strings.TrimSpace(settings.SupabaseUserEmail)

	kv := map[string]string{
		settingCalendarSystem:        settings.CalendarSystem,
		settingShowSecondaryCalendar: strconv.FormatBool(settings.ShowSecondaryCalendar),
		settingWeekStartsOn:          strconv.Itoa(settings.WeekStartsOn),
		settingTheme:                 settings.Theme,
		settingSupabaseURL:           settings.SupabaseURL,
		settingSupabaseAnonKey:       settings.SupabaseAnonKey,
		settingSupabaseUserEmail:     settings.SupabaseUserEmail,
	}

	tx, err := s.db.Begin()
	if err != nil {
		return settings, fmt.Errorf("begin settings transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		return settings, fmt.Errorf("prepare settings upsert: %w", err)
	}
	defer stmt.Close()

	for k, v := range kv {
		if _, err := stmt.Exec(k, v); err != nil {
			return settings, fmt.Errorf("save setting %s: %w", k, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return settings, fmt.Errorf("commit settings transaction: %w", err)
	}
	return settings, nil
}

// Counts returns total non-deleted tasks and the count of tasks marked dirty (including soft-deleted tombstones).
func (s *Store) Counts() (total int, dirty int, err error) {
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE deleted_at = ''`).Scan(&total); err != nil {
		return 0, 0, fmt.Errorf("count tasks: %w", err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE dirty = 1`).Scan(&dirty); err != nil {
		return 0, 0, fmt.Errorf("count dirty tasks: %w", err)
	}
	return total, dirty, nil
}

// GetMeta retrieves a metadata value by key, returning "" if absent.
func (s *Store) GetMeta(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get meta %s: %w", key, err)
	}
	return val, nil
}

// SetMeta inserts or updates a metadata key-value pair.
func (s *Store) SetMeta(key, val string) error {
	_, err := s.db.Exec(
		`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, val,
	)
	if err != nil {
		return fmt.Errorf("set meta %s: %w", key, err)
	}
	return nil
}

// ExportJSON returns a pretty-printed JSON snapshot of settings and all non-deleted tasks, subtasks, and lists.
func (s *Store) ExportJSON() ([]byte, error) {
	settings, err := s.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("load settings for export: %w", err)
	}
	tasks, err := s.ListAllTasks()
	if err != nil {
		return nil, fmt.Errorf("load tasks for export: %w", err)
	}
	subtasks, err := s.listAllSubtasks()
	if err != nil {
		return nil, fmt.Errorf("load subtasks for export: %w", err)
	}

	lists, err := s.ListLists()
	if err != nil {
		return nil, fmt.Errorf("load lists for export: %w", err)
	}

	payload := struct {
		Version    string          `json:"version"`
		ExportedAt string          `json:"exported_at"`
		Settings   model.Settings  `json:"settings"`
		Tasks      []model.Task    `json:"tasks"`
		Subtasks   []model.Subtask `json:"subtasks"`
		Lists      []model.List    `json:"lists"`
	}{
		Version:    schemaVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Settings:   settings,
		Tasks:      tasks,
		Subtasks:   subtasks,
		Lists:      lists,
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal export JSON: %w", err)
	}
	return data, nil
}

// ImportJSON adds back tasks, subtasks, and lists from an ExportJSON backup that are missing or deleted here.
// Anything that still exists is left as it is. It returns the number of tasks added back.
func (s *Store) ImportJSON(data []byte) (int, error) {
	var backup struct {
		Version  string          `json:"version"`
		Tasks    []model.Task    `json:"tasks"`
		Subtasks []model.Subtask `json:"subtasks"`
		Lists    []model.List    `json:"lists"`
	}
	if err := json.Unmarshal(data, &backup); err != nil || backup.Version == "" || backup.Tasks == nil {
		return 0, fmt.Errorf("this file is not a backup of this app")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin import transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Clears the way for a row that was deleted here; false means a live row already exists.
	makeRoom := func(table, id string) (bool, error) {
		if _, err := uuid.Parse(id); err != nil {
			return false, fmt.Errorf("backup contains an invalid id %q", id)
		}
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE id = ? AND deleted_at != ''`, id); err != nil {
			return false, err
		}
		var n int
		err := tx.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE id = ?`, id).Scan(&n)
		return n == 0, err
	}

	for _, l := range backup.Lists {
		free, err := makeRoom("lists", l.ID)
		if err != nil {
			return 0, fmt.Errorf("import list %q: %w", l.Name, err)
		}
		if !free || strings.TrimSpace(l.Name) == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO lists (`+listColumns+`) VALUES (?, ?, ?, ?, ?, '', 1)`,
			l.ID, l.Name, l.SortOrder, l.CreatedAt, l.UpdatedAt); err != nil {
			return 0, fmt.Errorf("import list %q: %w", l.Name, err)
		}
	}

	added := 0
	for _, t := range backup.Tasks {
		input := model.TaskInput{
			Title: t.Title, Note: t.Note, DateType: t.DateType, StartDate: t.StartDate, EndDate: t.EndDate,
			Priority: t.Priority, Recurrence: t.Recurrence, ReminderAt: t.ReminderAt,
		}
		if err := input.ValidateAndNormalize(); err != nil {
			return 0, fmt.Errorf("import task %q: %w", t.Title, err)
		}
		free, err := makeRoom("tasks", t.ID)
		if err != nil {
			return 0, fmt.Errorf("import task %q: %w", t.Title, err)
		}
		if !free {
			continue
		}
		t.DeletedAt = ""
		t.Dirty = true
		if err := insertTask(tx, &t); err != nil {
			return 0, fmt.Errorf("import task %q: %w", t.Title, err)
		}
		added++
	}
	if _, err := tx.Exec(`UPDATE tasks SET list_id = '' WHERE list_id != '' AND list_id NOT IN (SELECT id FROM lists WHERE deleted_at = '')`); err != nil {
		return 0, fmt.Errorf("check imported lists: %w", err)
	}

	for _, st := range backup.Subtasks {
		free, err := makeRoom("subtasks", st.ID)
		if err != nil {
			return 0, fmt.Errorf("import subtask %q: %w", st.Title, err)
		}
		if !free {
			continue
		}
		st.DeletedAt = ""
		st.Dirty = true
		if err := insertSubtask(tx, &st); err != nil {
			return 0, fmt.Errorf("import subtask %q: %w", st.Title, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit import transaction: %w", err)
	}
	return added, nil
}

type queryRunner interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
	Exec(query string, args ...any) (sql.Result, error)
}

func (s *Store) attachSubtasks(tasks []model.Task) error {
	return attachSubtasksWith(s.db, tasks)
}

func attachSubtasksWith(q queryRunner, tasks []model.Task) error {
	if len(tasks) == 0 {
		return nil
	}
	idxByID := make(map[string]int, len(tasks))
	placeholders := make([]string, len(tasks))
	args := make([]any, len(tasks))
	for i := range tasks {
		tasks[i].Subtasks = []model.Subtask{}
		idxByID[tasks[i].ID] = i
		placeholders[i] = "?"
		args[i] = tasks[i].ID
	}

	rows, err := q.Query(
		`SELECT `+subtaskColumns+` FROM subtasks
		 WHERE task_id IN (`+strings.Join(placeholders, ",")+`) AND deleted_at = ''
		 ORDER BY sort_order ASC, created_at ASC`,
		args...,
	)
	if err != nil {
		return fmt.Errorf("load subtasks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		st, err := scanSubtask(rows)
		if err != nil {
			return fmt.Errorf("scan subtask: %w", err)
		}
		if idx, ok := idxByID[st.TaskID]; ok {
			tasks[idx].Subtasks = append(tasks[idx].Subtasks, st)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate subtasks: %w", err)
	}
	return nil
}

func (s *Store) listAllSubtasks() ([]model.Subtask, error) {
	rows, err := s.db.Query(
		`SELECT ` + subtaskColumns + ` FROM subtasks
		 WHERE deleted_at = ''
		 ORDER BY task_id ASC, sort_order ASC, created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list all subtasks: %w", err)
	}
	defer rows.Close()

	out := make([]model.Subtask, 0)
	for rows.Next() {
		st, err := scanSubtask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan subtask: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subtasks: %w", err)
	}
	return out, nil
}

func getSubtask(q queryRunner, id string) (*model.Subtask, error) {
	row := q.QueryRow(
		`SELECT `+subtaskColumns+` FROM subtasks WHERE id = ? AND deleted_at = ''`,
		id,
	)
	st, err := scanSubtask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get subtask %s: %w", id, err)
	}
	return &st, nil
}

func scanSubtask(s rowScanner) (model.Subtask, error) {
	var st model.Subtask
	var done, dirty int
	err := s.Scan(
		&st.ID, &st.TaskID, &st.Title, &done, &st.SortOrder,
		&st.CreatedAt, &st.UpdatedAt, &st.DeletedAt, &dirty,
	)
	if err != nil {
		return model.Subtask{}, err
	}
	st.Done = done != 0
	st.Dirty = dirty != 0
	return st, nil
}

func scanList(s rowScanner) (model.List, error) {
	var l model.List
	var dirty int
	if err := s.Scan(&l.ID, &l.Name, &l.SortOrder, &l.CreatedAt, &l.UpdatedAt, &l.DeletedAt, &dirty); err != nil {
		return model.List{}, err
	}
	l.Dirty = dirty != 0
	return l, nil
}

func insertTask(q queryRunner, t *model.Task) error {
	_, err := q.Exec(
		`INSERT INTO tasks (`+taskColumns+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Title, t.Note, t.DateType, t.StartDate, t.EndDate,
		boolToInt(t.Done), t.CompletedAt, t.Priority, t.Recurrence,
		t.ReminderAt, boolToInt(t.ReminderSent), t.SortOrder, t.ParentRecurID, t.ListID, t.RecurDay,
		t.CreatedAt, t.UpdatedAt, t.DeletedAt, boolToInt(t.Dirty),
	)
	return err
}

func insertSubtask(q queryRunner, st *model.Subtask) error {
	_, err := q.Exec(
		`INSERT INTO subtasks (`+subtaskColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		st.ID, st.TaskID, st.Title, boolToInt(st.Done), st.SortOrder,
		st.CreatedAt, st.UpdatedAt, st.DeletedAt, boolToInt(st.Dirty),
	)
	return err
}

func getTask(q queryRunner, id string) (*model.Task, error) {
	row := q.QueryRow(
		`SELECT `+taskColumns+` FROM tasks WHERE id = ? AND deleted_at = ''`,
		id,
	)
	t, err := scanTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get task %s: %w", id, err)
	}
	return &t, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(s rowScanner) (model.Task, error) {
	var t model.Task
	var done, reminderSent, dirty int
	err := s.Scan(
		&t.ID, &t.Title, &t.Note, &t.DateType, &t.StartDate, &t.EndDate,
		&done, &t.CompletedAt, &t.Priority, &t.Recurrence,
		&t.ReminderAt, &reminderSent, &t.SortOrder, &t.ParentRecurID, &t.ListID, &t.RecurDay,
		&t.CreatedAt, &t.UpdatedAt, &t.DeletedAt, &dirty,
	)
	if err != nil {
		return model.Task{}, err
	}
	t.Done = done != 0
	t.ReminderSent = reminderSent != 0
	t.Dirty = dirty != 0
	t.Subtasks = []model.Subtask{}
	return t, nil
}

func scanTasks(rows *sql.Rows) ([]model.Task, error) {
	tasks := make([]model.Task, 0)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, nil
}

func computeStats(tasks []model.Task, today string) model.Stats {
	stats := model.Stats{Total: len(tasks)}
	for _, t := range tasks {
		if t.Done {
			stats.Done++
			continue
		}
		stats.Left++
		effectiveEnd := t.EndDate
		if effectiveEnd == "" {
			effectiveEnd = t.StartDate
		}
		if effectiveEnd != "" && effectiveEnd < today {
			stats.Overdue++
		}
	}
	return stats
}

// nextOccurrenceDates returns the first repeat after the task's own date that is not already in the past.
func nextOccurrenceDates(t *model.Task, today string) (string, string, error) {
	start, err := time.Parse("2006-01-02", t.StartDate)
	if err != nil {
		return "", "", fmt.Errorf("parse start_date %q: %w", t.StartDate, err)
	}

	kind, days, err := model.RepeatDays(t.Recurrence)
	if err != nil {
		return "", "", err
	}
	day := recurDay(t)
	var nextStart time.Time
	for i := 1; ; i++ {
		if len(days) > 0 {
			nextStart = start.AddDate(0, 0, i)
			if model.RepeatsOn(kind, days, nextStart) && nextStart.Format("2006-01-02") >= today {
				break
			}
			continue
		}
		switch kind {
		case model.RecurrenceDaily:
			nextStart = start.AddDate(0, 0, i)
		case model.RecurrenceWeekly:
			nextStart = start.AddDate(0, 0, 7*i)
		case model.RecurrenceMonthly:
			nextStart = addMonthsOnDay(start, i, day)
		case model.RecurrenceYearly:
			nextStart = addMonthsOnDay(start, 12*i, day)
		default:
			return "", "", fmt.Errorf("unsupported recurrence %q", t.Recurrence)
		}
		if nextStart.Format("2006-01-02") >= today {
			break
		}
	}

	nextEndStr := ""
	if t.DateType == model.DateTypeRange && t.EndDate != "" {
		end, err := time.Parse("2006-01-02", t.EndDate)
		if err != nil {
			return "", "", fmt.Errorf("parse end_date %q: %w", t.EndDate, err)
		}
		spanDays := int(end.Sub(start).Hours() / 24)
		if spanDays < 0 {
			spanDays = 0
		}
		nextEndStr = nextStart.AddDate(0, 0, spanDays).Format("2006-01-02")
	}
	return nextStart.Format("2006-01-02"), nextEndStr, nil
}

// recurDay is the day of the month a repeating task aims for, even after a shorter month moved it earlier.
func recurDay(t *model.Task) int {
	if t.RecurDay > 0 {
		return t.RecurDay
	}
	start, err := time.Parse("2006-01-02", t.StartDate)
	if err != nil {
		return 0
	}
	return start.Day()
}

func addMonthsOnDay(t time.Time, months, day int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(day, daysInGregorianMonth(first.Year(), first.Month()))-1)
}

func daysInGregorianMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func shiftReminder(reminderAt, oldStart, newStart string) string {
	if reminderAt == "" {
		return ""
	}
	oldT, err := time.Parse("2006-01-02", oldStart)
	if err != nil {
		return ""
	}
	newT, err := time.Parse("2006-01-02", newStart)
	if err != nil {
		return ""
	}
	deltaDays := int(newT.Sub(oldT).Hours() / 24)

	if rt, err := time.Parse(time.RFC3339Nano, reminderAt); err == nil {
		return rt.AddDate(0, 0, deltaDays).Format(time.RFC3339)
	}
	if rt, err := time.Parse(time.RFC3339, reminderAt); err == nil {
		return rt.AddDate(0, 0, deltaDays).Format(time.RFC3339)
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if rt, err := time.ParseInLocation(layout, reminderAt, time.Local); err == nil {
			return rt.AddDate(0, 0, deltaDays).Format(layout)
		}
	}
	return ""
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
