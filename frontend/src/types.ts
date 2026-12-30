export type DateType = 'specific' | 'deadline' | 'range';
export type Priority = 'low' | 'medium' | 'high';
export type Recurrence = 'none' | 'daily' | 'weekly' | 'monthly' | 'yearly';
export type CalendarSystem = 'gregorian' | 'ethiopian';
export type ThemeMode = 'light' | 'dark' | 'system';
export type ViewName = 'home' | 'tasks' | 'today' | 'calendar' | 'list' | 'overdue' | 'search' | 'settings';
export type CalendarSidePanel = 'today' | 'all' | null;
export type SidePanelAddMode = 'no-date' | 'today';
export type TaskSort = 'manual' | 'date' | 'priority' | 'name';

/** User-created category; a task belongs to at most one. */
export interface UserList {
  id: string;
  name: string;
  sort_order: number;
}

export interface Subtask {
  id: string;
  task_id: string;
  title: string;
  done: boolean;
  sort_order: number;
  created_at: string;
  updated_at: string;
  deleted_at: string;
}

export interface Task {
  id: string;
  title: string;
  note: string;
  date_type: DateType;
  start_date: string; // YYYY-MM-DD (Gregorian canonical) or '' for undated tasks
  end_date: string | null; // YYYY-MM-DD for range tasks
  done: boolean;
  completed_at: string | null;
  priority: Priority;
  recurrence: Recurrence;
  reminder_at: string | null; // ISO/RFC3339 or local datetime string
  reminder_sent: boolean;
  sort_order: number;
  parent_recur_id: string | null;
  list_id: string; // '' when in no list
  subtasks: Subtask[];
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
}

export interface TaskInput {
  title: string;
  note: string;
  date_type: DateType;
  start_date: string;
  end_date: string | null;
  priority: Priority;
  recurrence: Recurrence;
  reminder_at: string | null;
  list_id: string;
}

export interface ToggleResult {
  task: Task;
  next_occurrence?: Task | null;
}

export interface Stats {
  done: number;
  left: number;
  overdue: number;
  total: number;
}

export interface Settings {
  calendar_system: CalendarSystem;
  show_secondary_calendar: boolean;
  week_starts_on: 0 | 1; // 0 = Sunday, 1 = Monday
  theme: ThemeMode;
  supabase_url: string;
  supabase_anon_key: string;
  supabase_user_email: string;
}

export interface SyncResult {
  synced: boolean;
  pushed: number;
  pulled: number;
  message: string;
  last_sync_at?: string;
}

export interface AppInfo {
  version: string;
  db_path: string;
  task_count: number;
  dirty_count: number;
  sync_configured: boolean;
  last_sync_at?: string;
}

export interface EthDate {
  year: number;
  month: number; // 1..13
  day: number; // 1..30 (Pagume: 1..5 or 1..6)
  month_name: string;
  month_name_am: string;
  weekday: number; // 0 = Sunday .. 6 = Saturday
  gregorian: string; // YYYY-MM-DD
}

export interface CalendarCell {
  iso: string; // canonical Gregorian YYYY-MM-DD
  inMonth: boolean;
  primaryDay: number;
  primaryMonth: number;
  primaryYear: number;
  secondaryLabel: string; // compact e.g. "Mes 1" or "Sep 11"
  isToday: boolean;
  weekday: number; // 0..6
}

export interface MonthGrid {
  system: CalendarSystem;
  year: number;
  month: number;
  heading: string;
  secondaryHeading: string;
  rangeStartISO: string;
  rangeEndISO: string;
  weeks: CalendarCell[][];
}

export interface Toast {
  id: string;
  kind: 'info' | 'error' | 'reminder';
  title: string;
  detail?: string;
  taskId?: string;
  undo?: { kind: 'task' | 'subtask'; id: string };
}
