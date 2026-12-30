import type {
  AppInfo,
  CalendarSidePanel,
  Settings,
  SidePanelAddMode,
  Stats,
  Task,
  TaskSort,
  Toast,
  UserList,
  ViewName,
} from './types';
import { localTodayISO } from './utils/date';

export interface AppState {
  ready: boolean;
  view: ViewName;
  today: string;
  calendarAnchor: string;
  calendarSidePanel: CalendarSidePanel;
  sidePanelAddMode: SidePanelAddMode;
  sidebarHidden: boolean;
  sidebarWidth: number | null; // px; null = automatic
  calColWidths: number[] | null; // minimum px per weekday column; null = automatic
  calZoom: number; // size of the calendar boxes and text; 1 = fits the window
  taskSort: TaskSort;
  settings: Settings;
  appInfo: AppInfo | null;

  lists: UserList[];
  activeListId: string | null;
  addingList: boolean;
  sideListFilter: string; // list shown in the All Tasks panel; '' = every task
  fastAddListId: string; // list chosen in the side panel and calendar-cell add forms

  tasks: Task[];
  todayTasks: Task[];
  allTasks: Task[];
  calendarTasks: Task[];
  overdueTasks: Task[];
  overdueCount: number;
  searchQuery: string;
  searchResults: Task[];
  stats: Stats;

  showFinished: boolean;
  expandedSubtaskTaskIds: Set<string>;
  selectedTaskId: string | null;
  selectedTask: Task | null;
  calendarQuickAddDate: string | null;

  loading: boolean;
  syncing: boolean;
  lastSyncMessage: string;
  toasts: Toast[];
}

const defaultSettings: Settings = {
  calendar_system: 'gregorian',
  show_secondary_calendar: true,
  week_starts_on: 1,
  theme: 'light',
  supabase_url: '',
  supabase_anon_key: '',
  supabase_user_email: '',
};

const today = localTodayISO();

const PREFS_KEY = 'todo_calendar_ui_v1';
type UiPrefs = Pick<AppState, 'sidebarHidden' | 'sidebarWidth' | 'calColWidths' | 'calZoom' | 'taskSort'>;

export const clampSidebarWidth = (px: number): number => Math.min(400, Math.max(150, Math.round(px)));

function loadPrefs(): UiPrefs {
  let raw: Partial<UiPrefs> = {};
  try {
    raw = (JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') as Partial<UiPrefs> | null) ?? {};
  } catch {
    // unreadable layout preferences fall back to defaults
  }
  const w = raw.calColWidths;
  return {
    sidebarHidden: raw.sidebarHidden === true,
    sidebarWidth: typeof raw.sidebarWidth === 'number' ? clampSidebarWidth(raw.sidebarWidth) : null,
    calColWidths: Array.isArray(w) && w.length === 7 && w.every((n) => Number.isFinite(n) && n > 0) ? w : null,
    calZoom: typeof raw.calZoom === 'number' && raw.calZoom >= 0.7 && raw.calZoom <= 2 ? raw.calZoom : 1,
    taskSort: raw.taskSort && ['manual', 'date', 'priority', 'name'].includes(raw.taskSort) ? raw.taskSort : 'manual',
  };
}

let state: AppState = {
  ready: false,
  view: 'home',
  today,
  calendarAnchor: today,
  calendarSidePanel: 'today',
  sidePanelAddMode: 'no-date',
  ...loadPrefs(),
  settings: { ...defaultSettings },
  appInfo: null,

  lists: [],
  activeListId: null,
  addingList: false,
  sideListFilter: '',
  fastAddListId: '',

  tasks: [],
  todayTasks: [],
  allTasks: [],
  calendarTasks: [],
  overdueTasks: [],
  overdueCount: 0,
  searchQuery: '',
  searchResults: [],
  stats: { done: 0, left: 0, overdue: 0, total: 0 },

  showFinished: false,
  expandedSubtaskTaskIds: new Set<string>(),
  selectedTaskId: null,
  selectedTask: null,
  calendarQuickAddDate: null,

  loading: false,
  syncing: false,
  lastSyncMessage: '',
  toasts: [],
};

type Listener = (next: AppState, prev: AppState) => void;
const listeners = new Set<Listener>();

export function getState(): AppState {
  return state;
}

export function setState(patch: Partial<AppState> | ((curr: AppState) => Partial<AppState>)): void {
  const prev = state;
  const partial = typeof patch === 'function' ? patch(prev) : patch;
  state = { ...prev, ...partial };
  for (const fn of listeners) {
    fn(state, prev);
  }
}

/** Updates layout preferences and remembers them on this device. */
export function setPrefs(patch: Partial<UiPrefs>): void {
  setState(patch);
  const { sidebarHidden, sidebarWidth, calColWidths, calZoom, taskSort } = state;
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify({ sidebarHidden, sidebarWidth, calColWidths, calZoom, taskSort }));
  } catch {
    // layout preferences are optional
  }
}

export function subscribe(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
