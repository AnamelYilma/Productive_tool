package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"todo-calendar/internal/ethcal"
	"todo-calendar/internal/model"
	"todo-calendar/internal/reminder"
	"todo-calendar/internal/store"
	appsync "todo-calendar/internal/sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const appVersion = "0.1.0"

// App holds the desktop backend state bound to the Wails frontend.
type App struct {
	ctx        context.Context
	store      *store.Store
	scheduler  *reminder.Scheduler
	syncEngine appsync.Engine

	notifications bool
}

// NewApp constructs a new App instance ready for Wails startup.
func NewApp() *App {
	return &App{
		syncEngine: appsync.NewSupabaseEngine(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dbPath, err := store.DefaultDBPath()
	if err != nil {
		log.Printf("resolve db path failed, falling back to local file: %v", err)
		dbPath = "todo_calendar.db"
	}

	st, err := store.Open(dbPath)
	if err != nil {
		log.Printf("open sqlite store at %s failed: %v", dbPath, err)
		return
	}
	a.store = st

	a.scheduler = reminder.New(st, func(task model.Task) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "reminder:due", task)
			a.notify(task)
		}
	}, 30*time.Second)

	if err := wailsruntime.InitializeNotifications(ctx); err != nil {
		log.Printf("windows notifications unavailable, reminders stay in-app: %v", err)
		return
	}
	a.notifications = true
	wailsruntime.OnNotificationResponse(ctx, func(wailsruntime.NotificationResult) {
		wailsruntime.WindowUnminimise(ctx)
		wailsruntime.WindowShow(ctx)
	})
}

func (a *App) notify(task model.Task) {
	if !a.notifications {
		return
	}
	if err := wailsruntime.SendNotification(a.ctx, wailsruntime.NotificationOptions{
		ID:    task.ID,
		Title: task.Title,
		Body:  "Reminder due",
	}); err != nil {
		log.Printf("send windows notification: %v", err)
	}
}

// StartReminders begins checking for due reminders. The page calls it once it is listening,
// so a reminder that came due while the app was closed is not sent to nobody.
func (a *App) StartReminders() {
	if a.scheduler != nil {
		a.scheduler.Start(a.ctx)
	}
}

func (a *App) shutdown(_ context.Context) {
	if a.scheduler != nil {
		a.scheduler.Stop()
	}
	if a.store != nil {
		if err := a.store.Close(); err != nil {
			log.Printf("close sqlite store: %v", err)
		}
	}
}

func (a *App) ensureStore() (*store.Store, error) {
	if a.store == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	return a.store, nil
}

// GetToday returns the current local date in YYYY-MM-DD format.
func (a *App) GetToday() string {
	return time.Now().Format("2006-01-02")
}

// GetTasksForDay returns all tasks active on the given YYYY-MM-DD date.
func (a *App) GetTasksForDay(date string) ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListTasksForDay(date)
}

// GetTasksForWeek returns all tasks overlapping the week containing anchorDate.
func (a *App) GetTasksForWeek(anchorDate string) ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	start, end, err := a.weekBounds(anchorDate)
	if err != nil {
		return nil, err
	}
	return st.ListTasksForRange(start, end)
}

// GetTasksForRange returns all tasks overlapping [startDate, endDate].
func (a *App) GetTasksForRange(startDate, endDate string) ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListTasksForRange(startDate, endDate)
}

// GetAllTasks returns all non-deleted tasks.
func (a *App) GetAllTasks() ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListAllTasks()
}

// GetOverdueTasks returns all incomplete tasks whose effective end date is before today.
func (a *App) GetOverdueTasks() ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListOverdueTasks(a.GetToday())
}

// SearchTasks searches task titles and notes case-insensitively.
func (a *App) SearchTasks(query string) ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.SearchTasks(query)
}

// CreateTask creates and persists a new task in SQLite.
func (a *App) CreateTask(input model.TaskInput) (*model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.CreateTask(input)
}

// UpdateTask updates an existing task in SQLite.
func (a *App) UpdateTask(id string, input model.TaskInput) (*model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.UpdateTask(id, input)
}

// DeleteTask soft-deletes a task so future sync can propagate deletions.
func (a *App) DeleteTask(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.DeleteTask(id)
}

// RestoreTask undoes DeleteTask.
func (a *App) RestoreTask(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.RestoreTask(id)
}

// RestoreSubtask undoes DeleteSubtask.
func (a *App) RestoreSubtask(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.RestoreSubtask(id)
}

// ToggleTaskDone marks a task done/undone and generates the next occurrence if repeating.
func (a *App) ToggleTaskDone(id string) (*model.ToggleResult, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ToggleTaskDone(id, a.GetToday())
}

// ReorderTasks persists the new sort order for the given task IDs.
func (a *App) ReorderTasks(ids []string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.ReorderTasks(ids)
}

// MoveTaskDate updates a task's date fields (or clears them to un-schedule).
func (a *App) MoveTaskDate(id, newStartDate, newEndDate, newDateType string) (*model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.MoveTaskDate(id, newStartDate, newEndDate, newDateType)
}

// GetLists returns all user-created lists.
func (a *App) GetLists() ([]model.List, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListLists()
}

// CreateList creates a new user list.
func (a *App) CreateList(name string) (*model.List, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.CreateList(name)
}

// RenameList renames a user list.
func (a *App) RenameList(id, name string) (*model.List, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.RenameList(id, name)
}

// DeleteList removes a user list and keeps its tasks.
func (a *App) DeleteList(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.DeleteList(id)
}

// AddSubtask creates a new subtask under the given task.
func (a *App) AddSubtask(taskID, title string) (*model.Subtask, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.AddSubtask(taskID, title)
}

// ToggleSubtaskDone flips a subtask's completion state.
func (a *App) ToggleSubtaskDone(id string) (*model.Subtask, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ToggleSubtaskDone(id)
}

// UpdateSubtaskTitle updates a subtask's title.
func (a *App) UpdateSubtaskTitle(id, title string) (*model.Subtask, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.UpdateSubtaskTitle(id, title)
}

// DeleteSubtask soft-deletes a subtask.
func (a *App) DeleteSubtask(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.DeleteSubtask(id)
}

// GetDayStats returns Done, Left, Overdue, and Total counts for a given day.
func (a *App) GetDayStats(date string) (model.Stats, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.Stats{}, err
	}
	return st.GetStatsForDay(date, a.GetToday())
}

// GetWeekStats returns Done, Left, Overdue, and Total counts for the week containing anchorDate.
func (a *App) GetWeekStats(anchorDate string) (model.Stats, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.Stats{}, err
	}
	start, end, err := a.weekBounds(anchorDate)
	if err != nil {
		return model.Stats{}, err
	}
	return st.GetStatsForRange(start, end, a.GetToday())
}

// GetSettings returns the stored user preferences.
func (a *App) GetSettings() (model.Settings, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.Settings{}, err
	}
	return st.GetSettings()
}

// SaveSettings validates and persists user preferences.
func (a *App) SaveSettings(s model.Settings) (model.Settings, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.Settings{}, err
	}
	return st.SaveSettings(s)
}

// GetAppInfo returns runtime metadata for the Settings screen.
func (a *App) GetAppInfo() (model.AppInfo, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.AppInfo{}, err
	}
	total, dirty, err := st.Counts()
	if err != nil {
		return model.AppInfo{}, err
	}
	settings, err := st.GetSettings()
	if err != nil {
		return model.AppInfo{}, err
	}
	lastSync, _ := st.GetMeta("last_sync_at")

	return model.AppInfo{
		Version:        appVersion,
		DBPath:         st.DBPath(),
		TaskCount:      total,
		DirtyCount:     dirty,
		SyncConfigured: settings.SupabaseURL != "" && settings.SupabaseAnonKey != "",
		LastSyncAt:     lastSync,
	}, nil
}

// ExportBackupJSON prompts for a save path and writes a full JSON snapshot of tasks and settings.
func (a *App) ExportBackupJSON() (string, error) {
	st, err := a.ensureStore()
	if err != nil {
		return "", err
	}
	data, err := st.ExportJSON()
	if err != nil {
		return "", err
	}

	defaultName := fmt.Sprintf("todo-calendar-backup-%s.json", a.GetToday())
	target, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "Export Todo Calendar Backup",
		DefaultFilename: defaultName,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "JSON Files (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("open save dialog: %w", err)
	}
	if target == "" {
		return "", nil
	}

	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", fmt.Errorf("write backup file: %w", err)
	}
	return target, nil
}

// ImportBackupJSON prompts for a backup file and adds back what is missing here.
// It returns the number of tasks added, or -1 when the dialog was cancelled.
func (a *App) ImportBackupJSON() (int, error) {
	st, err := a.ensureStore()
	if err != nil {
		return 0, err
	}
	source, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Restore Todo Calendar Backup",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "JSON Files (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil {
		return 0, fmt.Errorf("open file dialog: %w", err)
	}
	if source == "" {
		return -1, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return 0, fmt.Errorf("read backup file: %w", err)
	}
	return st.ImportJSON(data)
}

// SyncNow triggers an offline-safe sync pass against the configured sync engine.
func (a *App) SyncNow() (model.SyncResult, error) {
	st, err := a.ensureStore()
	if err != nil {
		return model.SyncResult{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.syncEngine.Sync(ctx, st)
}

// AcknowledgeReminder marks a task's reminder as sent/dismissed.
func (a *App) AcknowledgeReminder(id string) error {
	st, err := a.ensureStore()
	if err != nil {
		return err
	}
	return st.MarkReminderSent(id)
}

// GetDueReminders returns tasks with reminders due right now that haven't been sent yet.
func (a *App) GetDueReminders() ([]model.Task, error) {
	st, err := a.ensureStore()
	if err != nil {
		return nil, err
	}
	return st.ListDueReminders(time.Now())
}

// GregorianToEthiopian converts a YYYY-MM-DD Gregorian date to Ethiopian date details.
func (a *App) GregorianToEthiopian(date string) (ethcal.EthDate, error) {
	return ethcal.FromISODate(date)
}

// EthiopianToGregorian converts an Ethiopian date to a YYYY-MM-DD Gregorian date string.
func (a *App) EthiopianToGregorian(year, month, day int) (string, error) {
	return ethcal.ToISODate(year, month, day)
}

func (a *App) weekBounds(anchorDate string) (string, string, error) {
	anchor, err := time.Parse("2006-01-02", anchorDate)
	if err != nil {
		return "", "", fmt.Errorf("invalid date %q: %w", anchorDate, err)
	}
	weekStartDay := 1 // Monday default
	if a.store != nil {
		if s, err := a.store.GetSettings(); err == nil {
			weekStartDay = s.WeekStartsOn
		}
	}
	wd := int(anchor.Weekday()) // Sunday=0..Saturday=6
	offset := (wd - weekStartDay + 7) % 7
	start := anchor.AddDate(0, 0, -offset)
	end := start.AddDate(0, 0, 6)
	return start.Format("2006-01-02"), end.Format("2006-01-02"), nil
}
