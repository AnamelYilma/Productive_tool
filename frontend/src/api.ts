import type {
  AppInfo,
  DateType,
  Settings,
  Stats,
  Subtask,
  SyncResult,
  Task,
  TaskInput,
  ToggleResult,
  UserList,
} from './types';
import { addDays, addGregorianMonths, isOverdue, localTodayISO, taskActiveOnDay, taskEndDate } from './utils/date';

interface WailsAppBindings {
  GetToday(): Promise<string>;
  GetTasksForDay(date: string): Promise<Task[]>;
  GetTasksForRange(startDate: string, endDate: string): Promise<Task[]>;
  GetAllTasks(): Promise<Task[]>;
  GetOverdueTasks(): Promise<Task[]>;
  SearchTasks(query: string): Promise<Task[]>;
  CreateTask(input: TaskInput): Promise<Task>;
  UpdateTask(id: string, input: TaskInput): Promise<Task>;
  DeleteTask(id: string): Promise<void>;
  RestoreTask(id: string): Promise<void>;
  RestoreSubtask(id: string): Promise<void>;
  ToggleTaskDone(id: string): Promise<ToggleResult>;
  ReorderTasks(ids: string[]): Promise<void>;
  GetLists(): Promise<UserList[]>;
  CreateList(name: string): Promise<UserList>;
  RenameList(id: string, name: string): Promise<UserList>;
  DeleteList(id: string): Promise<void>;
  AddSubtask(taskId: string, title: string): Promise<Subtask>;
  ToggleSubtaskDone(id: string): Promise<Subtask>;
  UpdateSubtaskTitle(id: string, title: string): Promise<Subtask>;
  DeleteSubtask(id: string): Promise<void>;
  MoveTaskDate(id: string, newStartDate: string, newEndDate: string, newDateType: string): Promise<Task>;
  GetDayStats(date: string): Promise<Stats>;
  GetSettings(): Promise<Settings>;
  SaveSettings(s: Settings): Promise<Settings>;
  GetAppInfo(): Promise<AppInfo>;
  ExportBackupJSON(): Promise<string>;
  ImportBackupJSON(): Promise<number>;
  StartReminders(): Promise<void>;
  SyncNow(): Promise<SyncResult>;
  AcknowledgeReminder(id: string): Promise<void>;
}

interface WailsRuntime {
  EventsOn?(eventName: string, callback: (...data: unknown[]) => void): () => void;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBindings;
      };
    };
    runtime?: WailsRuntime;
  }
}

const wails = (): WailsAppBindings | null => window.go?.main?.App ?? null;

export const isWails = (): boolean => wails() !== null;

// ---------------------------------------------------------------------------
// LocalStorage fallback for pure browser `vite` dev preview
// ---------------------------------------------------------------------------
const STORE_KEY = 'todo_calendar_dev_tasks_v1';
const SETTINGS_KEY = 'todo_calendar_dev_settings_v1';
const LISTS_KEY = 'todo_calendar_dev_lists_v1';

const defaultDevSettings = (): Settings => ({
  calendar_system: 'gregorian',
  show_secondary_calendar: true,
  week_starts_on: 1,
  theme: 'light',
  supabase_url: '',
  supabase_anon_key: '',
  supabase_user_email: '',
});

function uuid(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

function normalizeTask(t: Task): Task {
  return {
    ...t,
    start_date: t.start_date ?? '',
    list_id: t.list_id ?? '',
    subtasks: Array.isArray(t.subtasks) ? t.subtasks.filter((s) => !s.deleted_at) : [],
  };
}

function loadDevTasks(): Task[] {
  try {
    const raw = localStorage.getItem(STORE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Task[];
      if (Array.isArray(parsed)) return parsed.map(normalizeTask);
    }
  } catch {
    // ignore storage errors
  }
  const today = localTodayISO();
  const now = new Date().toISOString();
  const reviewId = uuid();
  const seed: Task[] = [
    {
      id: reviewId,
      title: 'Review weekly goals',
      note: 'Keep the week focused on top 3 priorities.',
      date_type: 'specific',
      start_date: today,
      end_date: null,
      done: false,
      completed_at: null,
      priority: 'high',
      recurrence: 'weekly',
      reminder_at: null,
      reminder_sent: false,
      sort_order: 0,
      parent_recur_id: null,
      list_id: '',
      subtasks: [
        {
          id: uuid(),
          task_id: reviewId,
          title: 'List top 3 outcomes',
          done: true,
          sort_order: 0,
          created_at: now,
          updated_at: now,
          deleted_at: '',
        },
        {
          id: uuid(),
          task_id: reviewId,
          title: 'Block focus time on calendar',
          done: false,
          sort_order: 1,
          created_at: now,
          updated_at: now,
          deleted_at: '',
        },
      ],
      created_at: now,
      updated_at: now,
      deleted_at: null,
    },
    {
      id: uuid(),
      title: 'Draft release notes',
      note: 'Short changelog for v0.1',
      date_type: 'deadline',
      start_date: addDays(today, 2),
      end_date: null,
      done: false,
      completed_at: null,
      priority: 'medium',
      recurrence: 'none',
      reminder_at: null,
      reminder_sent: false,
      sort_order: 1,
      parent_recur_id: null,
      list_id: '',
      subtasks: [],
      created_at: now,
      updated_at: now,
      deleted_at: null,
    },
    {
      id: uuid(),
      title: 'Plan quiet weekend trip',
      note: 'Multi-day range task example',
      date_type: 'range',
      start_date: today,
      end_date: addDays(today, 3),
      done: false,
      completed_at: null,
      priority: 'low',
      recurrence: 'none',
      reminder_at: null,
      reminder_sent: false,
      sort_order: 2,
      parent_recur_id: null,
      list_id: '',
      subtasks: [],
      created_at: now,
      updated_at: now,
      deleted_at: null,
    },
    {
      id: uuid(),
      title: 'Organize reading list',
      note: 'Drag onto any day when ready to schedule',
      date_type: 'specific',
      start_date: '',
      end_date: null,
      done: false,
      completed_at: null,
      priority: 'low',
      recurrence: 'none',
      reminder_at: null,
      reminder_sent: false,
      sort_order: 3,
      parent_recur_id: null,
      list_id: '',
      subtasks: [],
      created_at: now,
      updated_at: now,
      deleted_at: null,
    },
    {
      id: uuid(),
      title: 'Check inbox & reply',
      note: '',
      date_type: 'specific',
      start_date: today,
      end_date: null,
      done: true,
      completed_at: now,
      priority: 'low',
      recurrence: 'daily',
      reminder_at: null,
      reminder_sent: false,
      sort_order: 4,
      parent_recur_id: null,
      list_id: '',
      subtasks: [],
      created_at: now,
      updated_at: now,
      deleted_at: null,
    },
  ];
  saveDevTasks(seed);
  return seed;
}

function saveDevTasks(tasks: Task[]): void {
  try {
    localStorage.setItem(STORE_KEY, JSON.stringify(tasks));
  } catch {
    // ignore storage errors
  }
}

function loadDevSettings(): Settings {
  try {
    const raw = localStorage.getItem(SETTINGS_KEY);
    if (raw) {
      return { ...defaultDevSettings(), ...(JSON.parse(raw) as Partial<Settings>) };
    }
  } catch {
    // ignore
  }
  return defaultDevSettings();
}

function saveDevSettings(s: Settings): void {
  try {
    localStorage.setItem(SETTINGS_KEY, JSON.stringify(s));
  } catch {
    // ignore
  }
}

function sortTasks(list: Task[]): Task[] {
  return [...list].sort((a, b) => {
    if (a.sort_order !== b.sort_order) return a.sort_order - b.sort_order;
    if (a.start_date !== b.start_date) return a.start_date.localeCompare(b.start_date);
    return a.created_at.localeCompare(b.created_at);
  });
}

function nextOccurrenceDate(iso: string, rec: Task['recurrence']): string | null {
  if (rec === 'none') return null;
  const today = localTodayISO();
  for (let i = 1; ; i++) {
    const next =
      rec === 'daily' ? addDays(iso, i) : rec === 'weekly' ? addDays(iso, 7 * i) : addGregorianMonths(iso, rec === 'monthly' ? i : 12 * i);
    if (next >= today) return next;
  }
}

function computeStats(tasks: Task[], todayISO: string): Stats {
  let done = 0;
  let left = 0;
  let overdue = 0;
  for (const t of tasks) {
    if (t.done) done++;
    else {
      left++;
      if (isOverdue(t, todayISO)) overdue++;
    }
  }
  return { done, left, overdue, total: tasks.length };
}

function normalizeTaskList(res: Task[] | null | undefined): Task[] {
  return Array.isArray(res) ? res.map(normalizeTask) : [];
}

// ---------------------------------------------------------------------------
// Public typed API bridge
// ---------------------------------------------------------------------------
export async function getToday(): Promise<string> {
  const b = wails();
  if (b) return b.GetToday();
  return localTodayISO();
}

export async function getTasksForDay(date: string): Promise<Task[]> {
  const b = wails();
  if (b) return normalizeTaskList(await b.GetTasksForDay(date));
  return sortTasks(loadDevTasks().filter((t) => !t.deleted_at && taskActiveOnDay(t, date)));
}

export async function getTasksForRange(startDate: string, endDate: string): Promise<Task[]> {
  const b = wails();
  if (b) return normalizeTaskList(await b.GetTasksForRange(startDate, endDate));
  return sortTasks(
    loadDevTasks().filter((t) => !t.deleted_at && Boolean(t.start_date) && t.start_date <= endDate && taskEndDate(t) >= startDate)
  );
}

export async function getAllTasks(): Promise<Task[]> {
  const b = wails();
  if (b) return normalizeTaskList(await b.GetAllTasks());
  return sortTasks(loadDevTasks().filter((t) => !t.deleted_at));
}

export async function getOverdueTasks(): Promise<Task[]> {
  const b = wails();
  if (b) return normalizeTaskList(await b.GetOverdueTasks());
  const today = localTodayISO();
  return sortTasks(loadDevTasks().filter((t) => isOverdue(t, today)));
}

export async function searchTasks(query: string): Promise<Task[]> {
  const b = wails();
  if (b) return normalizeTaskList(await b.SearchTasks(query));
  const q = query.trim().toLowerCase();
  if (!q) return [];
  return sortTasks(
    loadDevTasks().filter(
      (t) =>
        !t.deleted_at &&
        (t.title.toLowerCase().includes(q) || t.note.toLowerCase().includes(q))
    )
  );
}

export async function createTask(input: TaskInput): Promise<Task> {
  const b = wails();
  if (b) return normalizeTask(await b.CreateTask(input));
  const tasks = loadDevTasks();
  const maxOrder = tasks.reduce((acc, t) => Math.max(acc, t.sort_order), -1);
  const now = new Date().toISOString();
  const startDate = input.start_date ?? '';
  const task: Task = {
    id: uuid(),
    title: input.title.trim(),
    note: input.note.trim(),
    date_type: input.date_type,
    start_date: startDate,
    end_date: input.date_type === 'range' && startDate ? input.end_date || startDate : null,
    done: false,
    completed_at: null,
    priority: input.priority,
    recurrence: input.recurrence,
    reminder_at: input.reminder_at || null,
    reminder_sent: false,
    sort_order: maxOrder + 1,
    parent_recur_id: null,
    list_id: input.list_id,
    subtasks: [],
    created_at: now,
    updated_at: now,
    deleted_at: null,
  };
  tasks.push(task);
  saveDevTasks(tasks);
  return task;
}

export async function updateTask(id: string, input: TaskInput): Promise<Task> {
  const b = wails();
  if (b) return normalizeTask(await b.UpdateTask(id, input));
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === id);
  if (idx === -1) throw new Error('Task not found');
  const existing = tasks[idx];
  const startDate = input.start_date ?? '';
  const updated: Task = {
    ...existing,
    title: input.title.trim(),
    note: input.note.trim(),
    date_type: input.date_type,
    start_date: startDate,
    end_date: input.date_type === 'range' && startDate ? input.end_date || startDate : null,
    priority: input.priority,
    recurrence: input.recurrence,
    list_id: input.list_id,
    reminder_at: input.reminder_at || null,
    reminder_sent: input.reminder_at !== existing.reminder_at ? false : existing.reminder_sent,
    updated_at: new Date().toISOString(),
  };
  tasks[idx] = updated;
  saveDevTasks(tasks);
  return updated;
}

export async function deleteTask(id: string): Promise<void> {
  const b = wails();
  if (b) return b.DeleteTask(id);
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === id);
  if (idx !== -1) {
    tasks[idx] = { ...tasks[idx], deleted_at: new Date().toISOString(), updated_at: new Date().toISOString() };
    saveDevTasks(tasks);
  }
}

export async function restoreTask(id: string): Promise<void> {
  const b = wails();
  if (b) return b.RestoreTask(id);
  saveDevTasks(loadDevTasks().map((t) => (t.id === id ? { ...t, deleted_at: null } : t)));
}

export async function toggleTaskDone(id: string): Promise<ToggleResult> {
  const b = wails();
  if (b) {
    const res = await b.ToggleTaskDone(id);
    return {
      task: normalizeTask(res.task),
      next_occurrence: res.next_occurrence ? normalizeTask(res.next_occurrence) : null,
    };
  }
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === id);
  if (idx === -1) throw new Error('Task not found');
  const now = new Date().toISOString();
  const target = tasks[idx];
  const nextDone = !target.done;
  const updated: Task = {
    ...target,
    done: nextDone,
    completed_at: nextDone ? now : null,
    updated_at: now,
  };
  tasks[idx] = updated;

  let nextTask: Task | null = null;
  if (nextDone && target.recurrence !== 'none' && target.start_date) {
    const nextStart = nextOccurrenceDate(target.start_date, target.recurrence);
    if (nextStart) {
      let nextEnd: string | null = null;
      if (target.date_type === 'range' && target.end_date) {
        const spanDays = Math.round(
          (new Date(target.end_date + 'T00:00:00Z').getTime() - new Date(target.start_date + 'T00:00:00Z').getTime()) /
            86400000
        );
        nextEnd = addDays(nextStart, Math.max(0, spanDays));
      }
      const maxOrder = tasks.reduce((acc, t) => Math.max(acc, t.sort_order), -1);
      const nextId = uuid();
      nextTask = {
        id: nextId,
        title: target.title,
        note: target.note,
        date_type: target.date_type,
        start_date: nextStart,
        end_date: nextEnd,
        done: false,
        completed_at: null,
        priority: target.priority,
        recurrence: target.recurrence,
        reminder_at: null,
        reminder_sent: false,
        sort_order: maxOrder + 1,
        parent_recur_id: target.parent_recur_id || target.id,
        list_id: target.list_id,
        subtasks: target.subtasks.map((s) => ({ ...s, id: uuid(), task_id: nextId, done: false })),
        created_at: now,
        updated_at: now,
        deleted_at: null,
      };
      tasks.push(nextTask);
    }
  }
  saveDevTasks(tasks);
  return { task: updated, next_occurrence: nextTask };
}

function loadDevLists(): UserList[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(LISTS_KEY) ?? '[]') as UserList[];
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function saveDevLists(lists: UserList[]): void {
  try {
    localStorage.setItem(LISTS_KEY, JSON.stringify(lists));
  } catch {
    // ignore storage errors
  }
}

export async function getLists(): Promise<UserList[]> {
  const b = wails();
  if (b) return (await b.GetLists()) ?? [];
  return loadDevLists();
}

export async function createList(name: string): Promise<UserList> {
  const b = wails();
  if (b) return b.CreateList(name);
  const lists = loadDevLists();
  const list: UserList = { id: uuid(), name: name.trim(), sort_order: lists.length };
  saveDevLists([...lists, list]);
  return list;
}

export async function renameList(id: string, name: string): Promise<void> {
  const b = wails();
  if (b) {
    await b.RenameList(id, name);
    return;
  }
  saveDevLists(loadDevLists().map((l) => (l.id === id ? { ...l, name: name.trim() } : l)));
}

export async function deleteList(id: string): Promise<void> {
  const b = wails();
  if (b) return b.DeleteList(id);
  saveDevLists(loadDevLists().filter((l) => l.id !== id));
  saveDevTasks(loadDevTasks().map((t) => (t.list_id === id ? { ...t, list_id: '' } : t)));
}

export async function addSubtask(taskId: string, title: string): Promise<Subtask> {
  const b = wails();
  if (b) return b.AddSubtask(taskId, title);
  const trimmed = title.trim();
  if (!trimmed) throw new Error('Subtask title cannot be empty');
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === taskId);
  if (idx === -1) throw new Error('Task not found');
  const subs = tasks[idx].subtasks ?? [];
  const maxOrder = subs.reduce((acc, s) => Math.max(acc, s.sort_order), -1);
  const now = new Date().toISOString();
  const sub: Subtask = {
    id: uuid(),
    task_id: taskId,
    title: trimmed,
    done: false,
    sort_order: maxOrder + 1,
    created_at: now,
    updated_at: now,
    deleted_at: '',
  };
  tasks[idx] = { ...tasks[idx], subtasks: [...subs, sub], updated_at: now };
  saveDevTasks(tasks);
  return sub;
}

export async function toggleSubtaskDone(id: string): Promise<Subtask> {
  const b = wails();
  if (b) return b.ToggleSubtaskDone(id);
  const tasks = loadDevTasks();
  const now = new Date().toISOString();
  for (let i = 0; i < tasks.length; i++) {
    const subs = tasks[i].subtasks ?? [];
    const j = subs.findIndex((s) => s.id === id);
    if (j !== -1) {
      const updated: Subtask = { ...subs[j], done: !subs[j].done, updated_at: now };
      const nextSubs = [...subs];
      nextSubs[j] = updated;
      tasks[i] = { ...tasks[i], subtasks: nextSubs, updated_at: now };
      saveDevTasks(tasks);
      return updated;
    }
  }
  throw new Error('Subtask not found');
}

export async function updateSubtaskTitle(id: string, title: string): Promise<Subtask> {
  const b = wails();
  if (b) return b.UpdateSubtaskTitle(id, title);
  const trimmed = title.trim();
  if (!trimmed) throw new Error('Subtask title cannot be empty');
  const tasks = loadDevTasks();
  const now = new Date().toISOString();
  for (let i = 0; i < tasks.length; i++) {
    const subs = tasks[i].subtasks ?? [];
    const j = subs.findIndex((s) => s.id === id);
    if (j !== -1) {
      const updated: Subtask = { ...subs[j], title: trimmed, updated_at: now };
      const nextSubs = [...subs];
      nextSubs[j] = updated;
      tasks[i] = { ...tasks[i], subtasks: nextSubs, updated_at: now };
      saveDevTasks(tasks);
      return updated;
    }
  }
  throw new Error('Subtask not found');
}

let lastDeletedDevSubtask: Subtask | null = null;

export async function restoreSubtask(id: string): Promise<void> {
  const b = wails();
  if (b) return b.RestoreSubtask(id);
  const sub = lastDeletedDevSubtask;
  if (sub?.id !== id) throw new Error('Subtask not found');
  saveDevTasks(loadDevTasks().map((t) => (t.id === sub.task_id ? { ...t, subtasks: [...t.subtasks, sub] } : t)));
}

export async function deleteSubtask(id: string): Promise<void> {
  const b = wails();
  if (b) return b.DeleteSubtask(id);
  const tasks = loadDevTasks();
  const now = new Date().toISOString();
  for (let i = 0; i < tasks.length; i++) {
    const subs = tasks[i].subtasks ?? [];
    const sub = subs.find((s) => s.id === id);
    if (sub) {
      lastDeletedDevSubtask = sub;
      tasks[i] = { ...tasks[i], subtasks: subs.filter((s) => s.id !== id), updated_at: now };
      saveDevTasks(tasks);
      return;
    }
  }
}

export async function moveTaskDate(
  id: string,
  newStartDate: string,
  newEndDate: string,
  newDateType: DateType | string
): Promise<Task> {
  const b = wails();
  if (b) return normalizeTask(await b.MoveTaskDate(id, newStartDate, newEndDate, newDateType));
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === id);
  if (idx === -1) throw new Error('Task not found');
  const resolvedType: DateType =
    newDateType === 'range' || newDateType === 'deadline' ? newDateType : 'specific';
  const start = newStartDate.trim();
  const end = resolvedType === 'range' && start ? (newEndDate.trim() || start) : null;
  const updated: Task = {
    ...tasks[idx],
    date_type: resolvedType,
    start_date: start,
    end_date: end,
    updated_at: new Date().toISOString(),
  };
  tasks[idx] = updated;
  saveDevTasks(tasks);
  return updated;
}

export async function reorderTasks(ids: string[]): Promise<void> {
  const b = wails();
  if (b) return b.ReorderTasks(ids);
  const tasks = loadDevTasks();
  const orderMap = new Map<string, number>();
  ids.forEach((id, index) => orderMap.set(id, index));
  const now = new Date().toISOString();
  for (let i = 0; i < tasks.length; i++) {
    const pos = orderMap.get(tasks[i].id);
    if (pos !== undefined) {
      tasks[i] = { ...tasks[i], sort_order: pos, updated_at: now };
    }
  }
  saveDevTasks(tasks);
}

export async function getDayStats(date: string): Promise<Stats> {
  const b = wails();
  if (b) return b.GetDayStats(date);
  const dayTasks = await getTasksForDay(date);
  return computeStats(dayTasks, localTodayISO());
}

export async function getSettings(): Promise<Settings> {
  const b = wails();
  if (b) return b.GetSettings();
  return loadDevSettings();
}

export async function saveSettings(s: Settings): Promise<Settings> {
  const b = wails();
  if (b) return b.SaveSettings(s);
  saveDevSettings(s);
  return s;
}

export async function getAppInfo(): Promise<AppInfo> {
  const b = wails();
  if (b) return b.GetAppInfo();
  const settings = loadDevSettings();
  return {
    version: '0.1.0-dev',
    db_path: 'Browser localStorage (dev preview)',
    task_count: loadDevTasks().filter((t) => !t.deleted_at).length,
    dirty_count: 0,
    sync_configured: Boolean(settings.supabase_url && settings.supabase_anon_key),
    last_sync_at: '',
  };
}

export async function exportBackupJSON(): Promise<string> {
  const b = wails();
  if (b) return b.ExportBackupJSON();
  return JSON.stringify(
    {
      exported_at: new Date().toISOString(),
      tasks: loadDevTasks(),
      lists: loadDevLists(),
      settings: loadDevSettings(),
    },
    null,
    2
  );
}

/** Resolves to the number of tasks added back, or -1 when the file dialog was cancelled. */
export async function importBackupJSON(): Promise<number> {
  const b = wails();
  if (b) return b.ImportBackupJSON();
  throw new Error('Restoring a backup works in the Windows app.');
}

export async function syncNow(): Promise<SyncResult> {
  const b = wails();
  if (b) return b.SyncNow();
  return {
    synced: false,
    pushed: 0,
    pulled: 0,
    message: 'Cloud sync runs in the Windows desktop app once Supabase credentials are configured.',
    last_sync_at: '',
  };
}

export async function acknowledgeReminder(id: string): Promise<void> {
  const b = wails();
  if (b) return b.AcknowledgeReminder(id);
  const tasks = loadDevTasks();
  const idx = tasks.findIndex((t) => t.id === id);
  if (idx !== -1) {
    tasks[idx] = { ...tasks[idx], reminder_sent: true };
    saveDevTasks(tasks);
  }
}

/** Call after subscribeReminder, so reminders missed while the app was closed are seen. */
export async function startReminders(): Promise<void> {
  await wails()?.StartReminders();
}

export function subscribeReminder(cb: (task: Task) => void): () => void {
  const eventsOn = window.runtime?.EventsOn;
  if (!eventsOn) return () => {};
  const unsub = eventsOn('reminder:due', (payload: unknown) => {
    if (!payload) return;
    if (Array.isArray(payload)) {
      for (const item of payload) {
        if (item && typeof item === 'object' && 'id' in item) {
          cb(item as Task);
        }
      }
      return;
    }
    if (typeof payload === 'object' && 'id' in payload) {
      cb(payload as Task);
    }
  });
  return typeof unsub === 'function' ? unsub : () => {};
}
