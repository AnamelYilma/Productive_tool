import './styles.css';
import * as api from './api';
import { calColumnVars, renderCalendarView } from './components/calendar-view';
import { extractSettingsFromForm, renderSettingsView } from './components/settings-view';
import { renderSidebar } from './components/sidebar';
import { renderStatsBar } from './components/stats-bar';
import {
  extractDrawerInput,
  extractQuickAddInput,
  renderQuickAdd,
  renderTaskDrawer,
} from './components/task-editor';
import { bindTaskListDrag, renderSortSelect, renderTaskList } from './components/task-list';
import {
  formatDayHeading,
  formatDisplayDate,
  getMonthGrid,
  shiftMonthAnchor,
} from './ethcal';
import { icons } from './icons';
import { animateChanges, capture, crossfade, type MotionKeys } from './motion';
import { getState, setPrefs, setState, subscribe } from './state';
import type {
  CalendarSidePanel,
  CalendarSystem,
  DateType,
  Settings,
  SidePanelAddMode,
  Task,
  TaskSort,
  Toast,
  ViewName,
} from './types';
import { addDays, diffDays, sortTaskList, taskEndDate } from './utils/date';
import { escapeHtml } from './utils/dom';

const rootEl = document.getElementById('app') as HTMLElement;
let searchDebounceTimer: number | null = null;
let lastResolvedTheme: 'light' | 'dark' = 'light';
let quickAddDraftDateType: DateType = 'specific';
let quickAddDraftDate: string | null = null;
let quickAddDraftListId: string | null = null;

const isCalendarView = (): boolean => getState().view === 'home' || getState().view === 'calendar';

// Drag & resize runtime state
let activeDraggedTaskId: string | null = null;
let hoveredDropDate: string | null = null;
let suppressNextCalendarClick = false;
let rangeResizeState: {
  taskId: string;
  anchorDate: string;
  hoverDate: string;
  side: 'start' | 'end';
} | null = null;

// ---------------------------------------------------------------------------
// Theme handling
// ---------------------------------------------------------------------------
function resolveTheme(mode: Settings['theme']): 'light' | 'dark' {
  if (mode === 'dark') return 'dark';
  if (mode === 'light') return 'light';
  return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function applyTheme(mode: Settings['theme']): 'light' | 'dark' {
  const resolved = resolveTheme(mode);
  document.documentElement.dataset.theme = resolved;
  localStorage.setItem('todo_calendar_theme', resolved);
  lastResolvedTheme = resolved;
  return resolved;
}

if (window.matchMedia) {
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    const s = getState().settings;
    if (s.theme === 'system') {
      applyTheme('system');
      render();
    }
  });
}

// ---------------------------------------------------------------------------
// Toasts
// ---------------------------------------------------------------------------
function pushToast(toast: Omit<Toast, 'id'>, autoDismissMs = 4200): void {
  const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  const entry: Toast = { ...toast, id };
  setState((curr) => ({ toasts: [...curr.toasts.slice(-3), entry] }));
  if (autoDismissMs > 0) {
    window.setTimeout(() => dismissToast(id), autoDismissMs);
  }
}

function dismissToast(id: string): void {
  setState((curr) => ({ toasts: curr.toasts.filter((t) => t.id !== id) }));
}

function showError(err: unknown): void {
  const msg = err instanceof Error ? err.message : String(err);
  pushToast({ kind: 'error', title: 'Something went wrong', detail: msg }, 5500);
}

// ---------------------------------------------------------------------------
// Data loaders
// ---------------------------------------------------------------------------
async function refreshActiveView(): Promise<void> {
  const st = getState();
  try {
    const [allTasks, lists, overdue] = await Promise.all([api.getAllTasks(), api.getLists(), api.getOverdueTasks()]);
    const common = { allTasks, lists, overdueTasks: overdue, overdueCount: overdue.length };

    if (st.view === 'today') {
      const [tasks, stats] = await Promise.all([api.getTasksForDay(st.today), api.getDayStats(st.today)]);
      setState({ ...common, tasks, todayTasks: tasks, stats });
    } else if (st.view === 'home' || st.view === 'calendar') {
      const grid = getMonthGrid(st.calendarAnchor, st.settings.calendar_system, st.settings.week_starts_on, st.today);
      const [calendarTasks, todayTasks] = await Promise.all([
        api.getTasksForRange(grid.rangeStartISO, grid.rangeEndISO),
        api.getTasksForDay(st.today),
      ]);
      setState({ ...common, calendarTasks, todayTasks });
    } else if (st.view === 'search') {
      const searchResults = st.searchQuery.trim() ? await api.searchTasks(st.searchQuery) : [];
      setState({ ...common, searchResults });
    } else if (st.view === 'settings') {
      const appInfo = await api.getAppInfo();
      setState({ ...common, appInfo });
    } else {
      setState(common);
    }

    // Keep open drawer task synced if it still exists
    const openId = getState().selectedTaskId;
    if (openId) {
      const updated = findTaskInState(openId);
      if (updated) {
        setState({ selectedTask: updated });
      }
    }
  } catch (err) {
    showError(err);
  }
}

function findTaskInState(id: string): Task | null {
  const st = getState();
  const pools = [
    st.allTasks,
    st.calendarTasks,
    st.todayTasks,
    st.tasks,
    st.overdueTasks,
    st.searchResults,
  ];
  for (const list of pools) {
    const found = list.find((t) => t.id === id);
    if (found) return found;
  }
  return st.selectedTask && st.selectedTask.id === id ? st.selectedTask : null;
}

async function switchView(view: ViewName, listId: string | null = null): Promise<void> {
  quickAddDraftDate = null;
  quickAddDraftListId = null;
  setState((curr) => ({
    view,
    activeListId: listId,
    calendarQuickAddDate: null,
    addingList: false,
    fastAddListId: curr.sideListFilter,
    // Home always opens with its task panel; Calendar is the full-width version.
    calendarSidePanel: view === 'home' ? curr.calendarSidePanel ?? 'today' : curr.calendarSidePanel,
  }));
  await refreshActiveView();
  if (view === 'search') {
    window.setTimeout(() => {
      document.getElementById('search-input')?.focus();
    }, 0);
  }
}

async function updateSettingPatch(patch: Partial<Settings>): Promise<void> {
  const curr = getState().settings;
  const next: Settings = { ...curr, ...patch };
  const change = () => {
    applyTheme(next.theme);
    setState({ settings: next });
  };
  if (resolveTheme(next.theme) !== lastResolvedTheme) await crossfade(change);
  else change();
  try {
    const saved = await api.saveSettings(next);
    applyTheme(saved.theme);
    setState({ settings: saved });
    if (isCalendarView()) {
      await refreshActiveView();
    }
  } catch (err) {
    showError(err);
  }
}

// ---------------------------------------------------------------------------
// View renderers
// ---------------------------------------------------------------------------
function renderTasksPage(): string {
  const st = getState();
  const { settings } = st;
  const list = st.view === 'list' ? st.lists.find((l) => l.id === st.activeListId) : undefined;
  const tasks = sortTaskList(list ? st.allTasks.filter((t) => t.list_id === list.id) : st.allTasks, st.taskSort);
  const open = tasks.filter((t) => !t.done).length;

  const title = list
    ? `<input type="text" class="view-title list-title-input" data-action="rename-list" data-list-id="${escapeHtml(list.id)}" value="${escapeHtml(list.name)}" aria-label="List name" title="Click to rename" maxlength="80" autocomplete="off" />`
    : '<h1 class="view-title">Task List</h1>';
  const extra = list
    ? `<button type="button" class="btn btn-danger-ghost btn-sm" data-action="delete-list" data-list-id="${escapeHtml(list.id)}">${icons.trash}<span>Delete list</span></button>`
    : st.overdueCount > 0
      ? `<button type="button" class="btn btn-danger-ghost btn-sm" data-nav="overdue">${icons.overdue}<span>${st.overdueCount} overdue</span></button>`
      : '';

  return `
    <div class="view-container">
      <header class="view-header">
        <div class="view-heading">
          ${title}
          <p class="view-subtitle">${open} open · ${tasks.length - open} done</p>
        </div>
        <div class="header-controls">
          ${extra}
          ${renderSortSelect(st.taskSort)}
        </div>
      </header>
      ${renderQuickAdd({
        defaultDate: '',
        calendarSystem: settings.calendar_system,
        showSecondaryCalendar: settings.show_secondary_calendar,
        lists: st.lists,
        draft: {
          date_type: quickAddDraftDateType,
          start_date: quickAddDraftDate ?? '',
          list_id: quickAddDraftListId ?? list?.id ?? '',
        },
      })}
      ${renderTaskList({
        tasks,
        today: st.today,
        calendarSystem: settings.calendar_system,
        showSecondaryCalendar: settings.show_secondary_calendar,
        allowReorder: st.taskSort === 'manual',
        showDateAlways: true,
        listId: list ? `list-${list.id}` : 'tasks',
        lists: list ? undefined : st.lists,
        expandedSubtaskTaskIds: st.expandedSubtaskTaskIds,
        emptyTitle: list ? 'This list is empty' : 'No tasks yet',
        emptySubtitle: list
          ? 'Add a task above, or open any task and choose this list.'
          : 'Add one above. A date is optional.',
      })}
    </div>
  `;
}

function renderMainContent(): string {
  const st = getState();
  const { settings } = st;

  if (st.view === 'today') {
    const heading = formatDayHeading(st.today, settings.calendar_system, settings.show_secondary_calendar);
    return `
      <div class="view-container">
        <header class="view-header">
          <div>
            <h1 class="view-title">Today</h1>
            <p class="view-subtitle">${escapeHtml(heading.primary)} · ${escapeHtml(heading.secondary)}</p>
          </div>
        </header>
        ${renderStatsBar(st.stats)}
        ${renderQuickAdd({
          defaultDate: quickAddDraftDate ?? st.today,
          calendarSystem: settings.calendar_system,
          showSecondaryCalendar: settings.show_secondary_calendar,
          lists: st.lists,
          draft: {
            date_type: quickAddDraftDateType,
            start_date: quickAddDraftDate ?? st.today,
            list_id: quickAddDraftListId ?? '',
          },
        })}
        ${renderTaskList({
          tasks: st.tasks,
          today: st.today,
          calendarSystem: settings.calendar_system,
          showSecondaryCalendar: settings.show_secondary_calendar,
          listId: 'today',
          lists: st.lists,
          expandedSubtaskTaskIds: st.expandedSubtaskTaskIds,
          emptyTitle: 'Clear day ahead',
          emptySubtitle: 'Type above or press N to add a task for today.',
        })}
      </div>
    `;
  }

  if (st.view === 'tasks' || st.view === 'list') return renderTasksPage();

  if (st.view === 'home' || st.view === 'calendar') {
    return renderCalendarView({
      anchorISO: st.calendarAnchor,
      todayISO: st.today,
      calendarSystem: settings.calendar_system,
      showSecondaryCalendar: settings.show_secondary_calendar,
      weekStartsOn: settings.week_starts_on,
      tasks: st.calendarTasks,
      todayTasks: st.todayTasks,
      allTasks: st.allTasks,
      showPanelToggles: st.view === 'home',
      sidePanel: st.view === 'home' ? st.calendarSidePanel : null,
      sidePanelAddMode: st.sidePanelAddMode,
      expandedSubtaskTaskIds: st.expandedSubtaskTaskIds,
      quickAddDate: st.calendarQuickAddDate,
      colWidths: st.calColWidths,
      taskSort: st.taskSort,
      lists: st.lists,
      sideListFilter: st.sideListFilter,
      fastAddListId: st.fastAddListId,
    });
  }

  if (st.view === 'overdue') {
    const overdueStats = {
      done: 0,
      left: st.overdueTasks.length,
      overdue: st.overdueTasks.length,
      total: st.overdueTasks.length,
    };
    return `
      <div class="view-container">
        <header class="view-header">
          <div>
            <h1 class="view-title">Overdue</h1>
            <p class="view-subtitle">Incomplete tasks from earlier days.</p>
          </div>
        </header>
        ${st.overdueTasks.length > 0 ? renderStatsBar(overdueStats) : ''}
        ${renderTaskList({
          tasks: st.overdueTasks,
          lists: st.lists,
          today: st.today,
          calendarSystem: settings.calendar_system,
          showSecondaryCalendar: settings.show_secondary_calendar,
          allowReorder: false,
          showDateAlways: true,
          expandedSubtaskTaskIds: st.expandedSubtaskTaskIds,
          emptyTitle: 'Nothing overdue',
          emptySubtitle: 'You are all caught up.',
        })}
      </div>
    `;
  }

  if (st.view === 'search') {
    return `
      <div class="view-container">
        <header class="view-header">
          <div>
            <h1 class="view-title">Search</h1>
            <p class="view-subtitle">Find tasks by title or note across all dates.</p>
          </div>
        </header>
        <div class="search-bar">
          ${icons.search}
          <input
            id="search-input"
            type="search"
            class="search-input"
            placeholder="Search tasks…"
            value="${escapeHtml(st.searchQuery)}"
            autocomplete="off"
          />
        </div>
        <div id="search-results-wrap">
          ${renderSearchResultsHtml()}
        </div>
      </div>
    `;
  }

  return renderSettingsView({
    settings: st.settings,
    appInfo: st.appInfo,
    syncing: st.syncing,
    lastSyncMessage: st.lastSyncMessage,
  });
}

function renderSearchResultsHtml(): string {
  const st = getState();
  if (!st.searchQuery.trim()) {
    return `
      <div class="empty-state">
        <p class="empty-title">Start typing to search</p>
        <p class="empty-sub">Matches titles and notes immediately.</p>
      </div>
    `;
  }
  return renderTaskList({
    tasks: st.searchResults,
    lists: st.lists,
    today: st.today,
    calendarSystem: st.settings.calendar_system,
    showSecondaryCalendar: st.settings.show_secondary_calendar,
    allowReorder: false,
    showDateAlways: true,
    expandedSubtaskTaskIds: st.expandedSubtaskTaskIds,
    emptyTitle: 'No matching tasks',
    emptySubtitle: `No tasks matched "${st.searchQuery.trim()}".`,
  });
}

function renderToasts(): string {
  const { toasts } = getState();
  if (toasts.length === 0) return '';
  return `
    <div class="toast-stack" aria-live="polite">
      ${toasts
        .map(
          (t) => `
        <div class="toast toast-${t.kind}" data-toast-id="${escapeHtml(t.id)}">
          <div class="toast-top">
            <div>
              <div class="toast-title">${escapeHtml(t.title)}</div>
              ${t.detail ? `<div class="toast-detail">${escapeHtml(t.detail)}</div>` : ''}
            </div>
            <button type="button" class="icon-btn" data-action="dismiss-toast" data-toast-id="${escapeHtml(t.id)}" aria-label="Dismiss">${icons.close}</button>
          </div>
          ${
            t.kind === 'reminder' && t.taskId
              ? `<div class="toast-actions">
                  <button type="button" class="btn btn-primary btn-sm" data-action="reminder-done" data-task-id="${escapeHtml(t.taskId)}" data-toast-id="${escapeHtml(t.id)}">Mark Done</button>
                  <button type="button" class="btn btn-secondary btn-sm" data-action="reminder-dismiss" data-task-id="${escapeHtml(t.taskId)}" data-toast-id="${escapeHtml(t.id)}">Dismiss</button>
                </div>`
              : ''
          }
        </div>
      `
        )
        .join('')}
    </div>
  `;
}

let renderedKeys: MotionKeys = { view: '', month: '', panel: '' };

function render(): void {
  const st = getState();
  const resolved = applyTheme(st.settings.theme);

  const before = capture(rootEl, renderedKeys);
  const keys: MotionKeys = {
    view: `${st.view}:${st.activeListId ?? ''}`,
    month: `${st.settings.calendar_system}:${st.calendarAnchor}`,
    panel: st.calendarSidePanel ?? '',
  };

  // Preserve scroll positions across re-renders
  const prevMainScroll =
    keys.view === renderedKeys.view ? rootEl.querySelector<HTMLElement>('.main-pane')?.scrollTop ?? 0 : 0;
  const prevDrawerScroll = rootEl.querySelector<HTMLElement>('.task-drawer')?.scrollTop ?? 0;
  const prevCalBody = rootEl.querySelector<HTMLElement>('.cal-body');
  const prevCalScroll = { top: prevCalBody?.scrollTop ?? 0, left: prevCalBody?.scrollLeft ?? 0 };
  const prevSidebarScroll = rootEl.querySelector<HTMLElement>('.sidebar-nav')?.scrollTop ?? 0;
  const prevSideScroll = rootEl.querySelector<HTMLElement>('.cal-side-body')?.scrollTop ?? 0;

  // Preserve active input focus & cursor position across re-renders
  const activeEl = document.activeElement as HTMLElement | null;
  const searchFocused = activeEl?.id === 'search-input';
  const searchCursor = searchFocused ? (activeEl as HTMLInputElement).selectionStart : null;
  const calInlineFocused = activeEl?.classList?.contains('cal-inline-input') ?? false;
  const sideAddFocused = activeEl?.id === 'side-panel-add-input';
  const newListFocused = activeEl?.id === 'new-list-input';
  const drawerSubFocused = activeEl?.id === 'drawer-subtask-input';
  const inlineSubAddTaskId =
    activeEl && activeEl.classList.contains('subtask-add-input') && activeEl.id !== 'drawer-subtask-input'
      ? activeEl.dataset.taskId ?? null
      : null;

  rootEl.innerHTML = `
    <div class="app-shell${st.sidebarHidden ? ' is-sidebar-hidden' : ''}">
      ${st.sidebarHidden ? `<button type="button" class="icon-btn sidebar-show-btn" data-action="toggle-sidebar" title="Show sidebar (B)" aria-label="Show sidebar">${icons.panel}</button>` : renderSidebar({
        view: st.view,
        lists: st.lists,
        activeListId: st.activeListId,
        addingList: st.addingList,
        allTasks: st.allTasks,
        calendarSystem: st.settings.calendar_system,
        theme: st.settings.theme,
        resolvedTheme: resolved,
      })}
      <main class="main-pane${isCalendarView() ? ' is-calendar' : ''}">
        ${renderMainContent()}
      </main>
    </div>
    ${
      st.selectedTask
        ? renderTaskDrawer({
            task: st.selectedTask,
            lists: st.lists,
            todayISO: st.today,
            calendarSystem: st.settings.calendar_system,
            showSecondaryCalendar: st.settings.show_secondary_calendar,
          })
        : ''
    }
    ${renderToasts()}
  `;

  // Restore scroll positions
  const calBody = rootEl.querySelector<HTMLElement>('.cal-body');
  if (calBody) calBody.scrollTo(prevCalScroll);
  const sidebarNav = rootEl.querySelector<HTMLElement>('.sidebar-nav');
  if (sidebarNav) sidebarNav.scrollTop = prevSidebarScroll;
  const sideBody = rootEl.querySelector<HTMLElement>('.cal-side-body');
  if (sideBody && prevSideScroll > 0) sideBody.scrollTop = prevSideScroll;

  const mainPane = rootEl.querySelector<HTMLElement>('.main-pane');
  if (mainPane) mainPane.scrollTop = prevMainScroll;
  const drawer = rootEl.querySelector<HTMLElement>('.task-drawer');
  if (drawer) drawer.scrollTop = prevDrawerScroll;

  animateChanges(rootEl, keys, before);
  renderedKeys = keys;

  bindTaskListDrag(rootEl, async (orderedIds) => {
    try {
      await api.reorderTasks(orderedIds);
      await refreshActiveView();
    } catch (err) {
      showError(err);
    }
  });

  if (searchFocused) {
    const input = document.getElementById('search-input') as HTMLInputElement | null;
    if (input) {
      input.focus();
      if (searchCursor !== null) {
        input.setSelectionRange(searchCursor, searchCursor);
      }
    }
  } else if (newListFocused) {
    document.getElementById('new-list-input')?.focus();
  } else if (drawerSubFocused) {
    document.getElementById('drawer-subtask-input')?.focus();
  } else if (inlineSubAddTaskId) {
    rootEl
      .querySelector<HTMLInputElement>(`.subtask-add-input[data-task-id="${inlineSubAddTaskId}"]`)
      ?.focus();
  } else if (sideAddFocused) {
    document.getElementById('side-panel-add-input')?.focus();
  } else if (
    st.calendarQuickAddDate &&
    (calInlineFocused || !activeEl || activeEl === document.body || activeEl.classList.contains('cal-cell-bg'))
  ) {
    const inlineInput = rootEl.querySelector<HTMLInputElement>('.cal-inline-input');
    if (inlineInput) inlineInput.focus();
  }
}

// ---------------------------------------------------------------------------
// Calendar drag-and-drop helpers (move days + range resize handles)
// ---------------------------------------------------------------------------
function clearDropTargetHighlight(): void {
  hoveredDropDate = null;
  rootEl.querySelectorAll('.cal-cell-bg.is-drop-target').forEach((el) => {
    el.classList.remove('is-drop-target');
  });
}

function setDropTargetHighlight(iso: string | null): void {
  if (hoveredDropDate === iso) return;
  clearDropTargetHighlight();
  hoveredDropDate = iso;
  if (!iso) return;
  const cell = rootEl.querySelector<HTMLElement>(`.cal-cell-bg[data-cal-date="${iso}"]`);
  if (cell) cell.classList.add('is-drop-target');
}

function updateRangePreview(anchorISO: string, hoverISO: string): void {
  const minISO = hoverISO <= anchorISO ? hoverISO : anchorISO;
  const maxISO = hoverISO <= anchorISO ? anchorISO : hoverISO;
  rootEl.querySelectorAll<HTMLElement>('.cal-cell-bg[data-cal-date]').forEach((cell) => {
    const d = cell.dataset.calDate ?? '';
    const inPreview = d >= minISO && d <= maxISO;
    cell.classList.toggle('is-range-preview', inPreview);
    cell.classList.toggle('is-range-preview-start', inPreview && d === minISO);
    cell.classList.toggle('is-range-preview-end', inPreview && d === maxISO);
  });
}

function clearRangePreview(): void {
  rootEl
    .querySelectorAll('.cal-cell-bg.is-range-preview, .cal-cell-bg.is-range-preview-start, .cal-cell-bg.is-range-preview-end')
    .forEach((cell) => {
      cell.classList.remove('is-range-preview', 'is-range-preview-start', 'is-range-preview-end');
    });
}

// Day column width: drag a weekday header edge, double-click it to go back to automatic
function measureCalColumns(): number[] {
  return Array.from(rootEl.querySelectorAll<HTMLElement>('.cal-weekday'), (el) => Math.floor(el.getBoundingClientRect().width));
}

function scaleCalColumns(factor: number): void {
  const next = measureCalColumns().map((w) => Math.min(800, Math.max(60, Math.round(w * factor))));
  const available = rootEl.querySelector<HTMLElement>('.cal-body')?.clientWidth ?? 0;
  const fits = next.reduce((sum, w) => sum + w, 0) <= available;
  setPrefs({ calColWidths: fits ? null : next });
}

rootEl.addEventListener('pointerdown', (e) => {
  const handle = (e.target as HTMLElement | null)?.closest<HTMLElement>('.cal-col-resize');
  if (!handle || e.button !== 0) return;
  e.preventDefault();

  const col = Number(handle.dataset.col);
  const startX = e.clientX;
  const startWidths = measureCalColumns();
  let widths: number[] | null = null;
  document.body.classList.add('is-resizing-range');

  const onMove = (ev: PointerEvent) => {
    widths = startWidths.map((w, i) => (i === col ? Math.min(800, Math.max(60, Math.round(w + ev.clientX - startX))) : w));
    rootEl.querySelector<HTMLElement>('.cal-body')?.setAttribute('style', calColumnVars(widths));
  };
  const onEnd = () => {
    window.removeEventListener('pointermove', onMove);
    window.removeEventListener('pointerup', onEnd);
    window.removeEventListener('pointercancel', onEnd);
    document.body.classList.remove('is-resizing-range');
    if (widths) setPrefs({ calColWidths: widths });
  };
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', onEnd);
  window.addEventListener('pointercancel', onEnd);
});

rootEl.addEventListener('dblclick', (e) => {
  if ((e.target as HTMLElement).closest('.cal-col-resize')) setPrefs({ calColWidths: null });
});

// Pointer events for range resize / extending a pill across days
rootEl.addEventListener('pointerdown', (e) => {
  const handle = (e.target as HTMLElement | null)?.closest<HTMLElement>('.cal-resize-handle');
  if (!handle || e.button !== 0) return;

  const taskId = handle.dataset.taskId;
  const side = handle.dataset.resizeSide === 'start' ? 'start' : 'end';
  if (!taskId) return;

  const task = findTaskInState(taskId);
  if (!task || !task.start_date) return;

  e.preventDefault();
  e.stopPropagation();

  const endISO = taskEndDate(task);
  const anchorDate = side === 'end' ? task.start_date : endISO;
  const initialHover = side === 'end' ? endISO : task.start_date;

  rangeResizeState = { taskId, anchorDate, hoverDate: initialHover, side };
  suppressNextCalendarClick = true;
  document.body.classList.add('is-resizing-range');
  updateRangePreview(anchorDate, initialHover);

  const onPointerMove = (ev: PointerEvent) => {
    if (!rangeResizeState) return;
    const hit = document.elementFromPoint(ev.clientX, ev.clientY) as HTMLElement | null;
    const cell = hit?.closest<HTMLElement>('[data-cal-date]');
    const nextDate = cell?.dataset.calDate;
    if (nextDate && nextDate !== rangeResizeState.hoverDate) {
      rangeResizeState.hoverDate = nextDate;
      updateRangePreview(rangeResizeState.anchorDate, nextDate);
    }
  };

  const finishResize = async (cancelled: boolean) => {
    window.removeEventListener('pointermove', onPointerMove);
    window.removeEventListener('pointerup', onPointerUp);
    window.removeEventListener('pointercancel', onPointerCancel);
    document.body.classList.remove('is-resizing-range');
    clearRangePreview();

    const snap = rangeResizeState;
    rangeResizeState = null;

    // Allow click event generated right after pointerup to be swallowed cleanly
    window.setTimeout(() => {
      suppressNextCalendarClick = false;
    }, 150);

    if (cancelled || !snap) return;

    const minISO = snap.hoverDate <= snap.anchorDate ? snap.hoverDate : snap.anchorDate;
    const maxISO = snap.hoverDate <= snap.anchorDate ? snap.anchorDate : snap.hoverDate;
    const currTask = findTaskInState(snap.taskId);
    if (!currTask) return;

    if (minISO !== maxISO) {
      if (currTask.date_type === 'range' && currTask.start_date === minISO && currTask.end_date === maxISO) {
        return;
      }
      try {
        await api.moveTaskDate(currTask.id, minISO, maxISO, 'range');
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
    } else {
      if (currTask.date_type !== 'range' && currTask.start_date === minISO && !currTask.end_date) {
        return;
      }
      try {
        await api.moveTaskDate(currTask.id, minISO, '', 'specific');
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
    }
  };

  const onPointerUp = () => {
    void finishResize(false);
  };
  const onPointerCancel = () => {
    void finishResize(true);
  };

  window.addEventListener('pointermove', onPointerMove);
  window.addEventListener('pointerup', onPointerUp);
  window.addEventListener('pointercancel', onPointerCancel);
});

// HTML5 dragstart on calendar pills & range bars
rootEl.addEventListener('dragstart', (e) => {
  const target = e.target as HTMLElement | null;
  if (rangeResizeState || target?.closest('.cal-resize-handle')) {
    e.preventDefault();
    return;
  }
  const calItem = target?.closest<HTMLElement>('.cal-pill, .cal-range-bar');
  if (calItem) {
    const taskId = calItem.dataset.taskId;
    if (!taskId) return;
    activeDraggedTaskId = taskId;
    calItem.classList.add('is-dragging');
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('application/x-task-id', taskId);
      e.dataTransfer.setData('text/plain', taskId);
    }
    return;
  }
  // Track task row drags started from side panel so drop fallback always has taskId
  const taskRow = target?.closest<HTMLElement>('.task-row');
  if (taskRow?.dataset.taskId && !target?.closest('input, textarea')) {
    activeDraggedTaskId = taskRow.dataset.taskId;
  }
});

rootEl.addEventListener('dragover', (e) => {
  if (!isCalendarView()) return;
  const target = e.target as HTMLElement | null;
  const calGrid = target?.closest('.cal-grid');
  if (!calGrid) {
    setDropTargetHighlight(null);
    return;
  }
  // Avoid dropping onto side panel inside calendar-view
  if (target?.closest('.cal-side-panel')) {
    setDropTargetHighlight(null);
    return;
  }

  let dayEl = target?.closest<HTMLElement>('[data-cal-date]');
  let dropDate = dayEl?.dataset.calDate ?? null;

  // If hovering a multi-day range bar, resolve the underlying cell via element position
  if (target?.closest('.cal-range-bar')) {
    const bgCells = calGrid.querySelectorAll<HTMLElement>('.cal-cell-bg[data-cal-date]');
    for (const c of bgCells) {
      const r = c.getBoundingClientRect();
      if (e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom) {
        dropDate = c.dataset.calDate ?? null;
        break;
      }
    }
  }

  if (dropDate) {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    setDropTargetHighlight(dropDate);
  }
});

rootEl.addEventListener('dragleave', (e) => {
  if (!isCalendarView()) return;
  const calGrid = rootEl.querySelector('.cal-grid');
  if (calGrid && !calGrid.contains(e.relatedTarget as Node | null)) {
    clearDropTargetHighlight();
  }
});

rootEl.addEventListener('drop', async (e) => {
  if (!isCalendarView()) return;
  const target = e.target as HTMLElement | null;
  const calGrid = target?.closest('.cal-grid');
  if (!calGrid || target?.closest('.cal-side-panel')) return;

  let dropDate = hoveredDropDate ?? target?.closest<HTMLElement>('[data-cal-date]')?.dataset.calDate ?? null;
  if (target?.closest('.cal-range-bar')) {
    const bgCells = calGrid.querySelectorAll<HTMLElement>('.cal-cell-bg[data-cal-date]');
    for (const c of bgCells) {
      const r = c.getBoundingClientRect();
      if (e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom) {
        dropDate = c.dataset.calDate ?? dropDate;
        break;
      }
    }
  }

  const taskId =
    e.dataTransfer?.getData('application/x-task-id') ||
    e.dataTransfer?.getData('text/plain') ||
    activeDraggedTaskId;

  clearDropTargetHighlight();
  activeDraggedTaskId = null;

  if (!dropDate || !taskId) return;
  e.preventDefault();

  const task = findTaskInState(taskId);
  if (!task) return;

  let newStart = dropDate;
  let newEnd = '';
  let newType: DateType = task.date_type === 'deadline' ? 'deadline' : 'specific';

  if (task.date_type === 'range' && task.start_date && task.end_date && task.end_date > task.start_date) {
    const spanDays = Math.max(0, diffDays(task.start_date, task.end_date));
    newStart = dropDate;
    newEnd = addDays(dropDate, spanDays);
    newType = 'range';
  }

  if (task.start_date === newStart && (task.end_date || '') === newEnd && task.date_type === newType) {
    return;
  }

  try {
    await api.moveTaskDate(taskId, newStart, newEnd, newType);
    await refreshActiveView();
  } catch (err) {
    showError(err);
  }
});

rootEl.addEventListener('dragend', () => {
  activeDraggedTaskId = null;
  clearDropTargetHighlight();
  rootEl.querySelectorAll('.cal-pill.is-dragging, .cal-range-bar.is-dragging').forEach((el) => {
    el.classList.remove('is-dragging');
  });
});

// ---------------------------------------------------------------------------
// Subtask helpers
// ---------------------------------------------------------------------------
async function handleAddSubtask(taskId: string, input: HTMLInputElement): Promise<void> {
  const title = input.value.trim();
  if (!title) return;
  input.disabled = true;
  try {
    await api.addSubtask(taskId, title);
    input.value = '';
    // Ensure task stays expanded in list view
    const expanded = new Set(getState().expandedSubtaskTaskIds);
    expanded.add(taskId);
    setState({ expandedSubtaskTaskIds: expanded });
    await refreshActiveView();
    window.setTimeout(() => {
      if (input.id === 'drawer-subtask-input') {
        document.getElementById('drawer-subtask-input')?.focus();
      } else {
        rootEl
          .querySelector<HTMLInputElement>(`.subtask-add-input[data-task-id="${taskId}"]`)
          ?.focus();
      }
    }, 0);
  } catch (err) {
    input.disabled = false;
    showError(err);
  }
}

async function handleSaveSubtaskTitle(input: HTMLInputElement): Promise<void> {
  const subtaskId = input.dataset.subtaskId;
  const taskId = input.dataset.taskId;
  if (!subtaskId || !taskId) return;
  const trimmed = input.value.trim();
  const task = findTaskInState(taskId);
  const existing = task?.subtasks?.find((s) => s.id === subtaskId);
  if (!trimmed) {
    if (existing) input.value = existing.title;
    return;
  }
  if (existing && existing.title === trimmed) return;
  try {
    await api.updateSubtaskTitle(subtaskId, trimmed);
    await refreshActiveView();
  } catch (err) {
    showError(err);
  }
}

// ---------------------------------------------------------------------------
// Global event delegation (fast, leak-free, zero framework overhead)
// ---------------------------------------------------------------------------
rootEl.addEventListener('click', async (e) => {
  const target = e.target as HTMLElement;

  // Sidebar nav
  const navBtn = target.closest<HTMLElement>('[data-nav]');
  if (navBtn) {
    const view = navBtn.dataset.nav as ViewName;
    if (view) await switchView(view, navBtn.dataset.listId ?? null);
    return;
  }

  // Quick-add date type buttons
  const qaDt = target.closest<HTMLElement>('[data-qa-datetype]');
  if (qaDt) {
    const dt = qaDt.dataset.qaDatetype as DateType;
    quickAddDraftDateType = dt;
    const form = qaDt.closest<HTMLFormElement>('#quick-add-form');
    if (form) {
      const titleInput = form.querySelector<HTMLInputElement>('input[name="title"]');
      const noteInput = form.querySelector<HTMLInputElement>('input[name="note"]');
      const startInput = form.querySelector<HTMLInputElement>('input[name="start_date"]');
      const prevTitle = titleInput?.value ?? '';
      const prevNote = noteInput?.value ?? '';
      quickAddDraftDate = startInput?.value ?? getState().today;
      quickAddDraftListId = form.querySelector<HTMLSelectElement>('select[name="list_id"]')?.value ?? null;
      render();
      const newForm = document.getElementById('quick-add-form') as HTMLFormElement | null;
      if (newForm) {
        const nt = newForm.querySelector<HTMLInputElement>('input[name="title"]');
        const nn = newForm.querySelector<HTMLInputElement>('input[name="note"]');
        if (nt) nt.value = prevTitle;
        if (nn) nn.value = prevNote;
        nt?.focus();
      }
    }
    return;
  }

  // Drawer date type toggle
  const drawerDt = target.closest<HTMLElement>('[data-drawer-datetype]');
  if (drawerDt) {
    const dt = drawerDt.dataset.drawerDatetype as DateType;
    const form = drawerDt.closest<HTMLFormElement>('#task-edit-form');
    if (form) {
      const todayISO = form.dataset.todayIso || getState().today;
      const hidden = form.querySelector<HTMLInputElement>('input[name="date_type"]');
      if (hidden) hidden.value = dt;
      form.querySelectorAll('[data-drawer-datetype]').forEach((b) => {
        b.classList.toggle('is-active', (b as HTMLElement).dataset.drawerDatetype === dt);
      });
      const startLabel = form.querySelector<HTMLElement>('[data-drawer-start-label]');
      if (startLabel) {
        startLabel.textContent = dt === 'range' ? 'Start date' : dt === 'deadline' ? 'Deadline date' : 'Date';
      }
      const startInput = form.querySelector<HTMLInputElement>('input[name="start_date"]');
      const endWrap = form.querySelector<HTMLElement>('[data-drawer-end-wrap]');
      const endInput = form.querySelector<HTMLInputElement>('input[name="end_date"]');
      const clearDateBtn = form.querySelector<HTMLElement>('[data-action="clear-start-date"]');
      const startHint = form.querySelector<HTMLElement>('[data-drawer-start-hint]');
      if (startInput) {
        startInput.required = dt === 'range';
        if (dt === 'range' && !startInput.value) {
          startInput.value = todayISO;
        }
      }
      if (endWrap) {
        endWrap.hidden = dt !== 'range';
      }
      if (dt === 'range' && endInput && !endInput.value) {
        endInput.value = startInput?.value || todayISO;
      }
      if (clearDateBtn) {
        clearDateBtn.hidden = dt === 'range' || !startInput?.value;
      }
      if (startHint && startInput?.value) {
        startHint.textContent = formatDisplayDate(
          startInput.value,
          getState().settings.calendar_system,
          getState().settings.show_secondary_calendar,
          true
        );
      }
    }
    return;
  }

  // Settings segmented controls
  const setCal = target.closest<HTMLElement>('[data-setting-cal]');
  if (setCal) {
    const cal = setCal.dataset.settingCal as CalendarSystem;
    const form = setCal.closest<HTMLFormElement>('#settings-form');
    if (form) {
      const hidden = form.querySelector<HTMLInputElement>('input[name="calendar_system"]');
      if (hidden) hidden.value = cal;
      form.querySelectorAll('[data-setting-cal]').forEach((b) => {
        b.classList.toggle('is-active', (b as HTMLElement).dataset.settingCal === cal);
      });
    }
    return;
  }

  const setTheme = target.closest<HTMLElement>('[data-setting-theme]');
  if (setTheme) {
    const theme = setTheme.dataset.settingTheme as Settings['theme'];
    const form = setTheme.closest<HTMLFormElement>('#settings-form');
    if (form) {
      const hidden = form.querySelector<HTMLInputElement>('input[name="theme"]');
      if (hidden) hidden.value = theme;
      form.querySelectorAll('[data-setting-theme]').forEach((b) => {
        b.classList.toggle('is-active', (b as HTMLElement).dataset.settingTheme === theme);
      });
    }
    applyTheme(theme);
    return;
  }

  // Generic action buttons
  const actionEl = target.closest<HTMLElement>('[data-action]');
  if (actionEl) {
    const action = actionEl.dataset.action;

    if (action === 'close-drawer') {
      if (
        target.closest('[data-stop-close]') &&
        !actionEl.closest('.drawer-header') &&
        !actionEl.closest('.drawer-footer')
      ) {
        return;
      }
      if (actionEl.classList.contains('drawer-backdrop') && target !== actionEl) {
        return;
      }
      setState({ selectedTaskId: null, selectedTask: null });
      return;
    }

    if (action === 'toggle-sidebar') {
      setPrefs({ sidebarHidden: !getState().sidebarHidden });
      return;
    }

    if (action === 'new-list') {
      setState({ addingList: true });
      document.getElementById('new-list-input')?.focus();
      return;
    }

    if (action === 'delete-list') {
      const id = actionEl.dataset.listId;
      const list = getState().lists.find((l) => l.id === id);
      if (!list || !window.confirm(`Delete the list "${list.name}"? Its tasks are kept.`)) return;
      try {
        await api.deleteList(list.id);
        setState((curr) => ({
          sideListFilter: curr.sideListFilter === list.id ? '' : curr.sideListFilter,
          fastAddListId: curr.fastAddListId === list.id ? '' : curr.fastAddListId,
        }));
        await switchView('tasks');
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'cal-wider' || action === 'cal-narrower') {
      scaleCalColumns(action === 'cal-wider' ? 1.25 : 0.8);
      return;
    }

    if (action === 'cal-fit') {
      setPrefs({ calColWidths: null });
      return;
    }

    if (action === 'toggle-calendar-system') {
      const next: CalendarSystem = getState().settings.calendar_system === 'gregorian' ? 'ethiopian' : 'gregorian';
      await updateSettingPatch({ calendar_system: next });
      return;
    }

    if (action === 'set-cal-system') {
      const sys = actionEl.dataset.system as CalendarSystem;
      if (sys && sys !== getState().settings.calendar_system) {
        await updateSettingPatch({ calendar_system: sys });
      }
      return;
    }

    if (action === 'toggle-side-panel') {
      const panel = actionEl.dataset.panel as CalendarSidePanel;
      if (!panel) return;
      const curr = getState().calendarSidePanel;
      setState({ calendarSidePanel: curr === panel ? null : panel });
      return;
    }

    if (action === 'close-side-panel') {
      setState({ calendarSidePanel: null });
      return;
    }

    if (action === 'set-side-add-mode') {
      const mode = actionEl.dataset.mode as SidePanelAddMode;
      if (mode === 'no-date' || mode === 'today') {
        setState({ sidePanelAddMode: mode });
        window.setTimeout(() => {
          document.getElementById('side-panel-add-input')?.focus();
        }, 0);
      }
      return;
    }

    if (action === 'toggle-theme') {
      const nextTheme: Settings['theme'] = lastResolvedTheme === 'dark' ? 'light' : 'dark';
      await updateSettingPatch({ theme: nextTheme });
      return;
    }

    if (action === 'toggle-task') {
      e.stopPropagation();
      const id = actionEl.dataset.taskId;
      if (!id) return;
      try {
        const res = await api.toggleTaskDone(id);
        if (res.next_occurrence) {
          pushToast({
            kind: 'info',
            title: 'Next repeat scheduled',
            detail: formatDisplayDate(
              res.next_occurrence.start_date,
              getState().settings.calendar_system,
              getState().settings.show_secondary_calendar
            ),
          });
        }
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'toggle-subtasks') {
      e.stopPropagation();
      const taskId = actionEl.dataset.taskId;
      if (!taskId) return;
      const next = new Set(getState().expandedSubtaskTaskIds);
      const opening = !next.has(taskId);
      if (opening) next.add(taskId);
      else next.delete(taskId);
      setState({ expandedSubtaskTaskIds: next });
      if (opening) {
        window.setTimeout(() => {
          rootEl
            .querySelector<HTMLInputElement>(`.subtask-add-input[data-task-id="${taskId}"]`)
            ?.focus();
        }, 0);
      }
      return;
    }

    if (action === 'toggle-subtask') {
      e.stopPropagation();
      const subId = actionEl.dataset.subtaskId;
      if (!subId) return;
      try {
        await api.toggleSubtaskDone(subId);
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'delete-subtask') {
      e.stopPropagation();
      const subId = actionEl.dataset.subtaskId;
      if (!subId) return;
      try {
        await api.deleteSubtask(subId);
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'drawer-add-subtask') {
      e.stopPropagation();
      const taskId = actionEl.dataset.taskId;
      const input = document.getElementById('drawer-subtask-input') as HTMLInputElement | null;
      if (taskId && input) {
        await handleAddSubtask(taskId, input);
      }
      return;
    }

    if (action === 'open-task') {
      e.stopPropagation();
      if (suppressNextCalendarClick) return;
      const id = actionEl.dataset.taskId;
      if (!id) return;
      const task = findTaskInState(id);
      if (task) {
        setState({ selectedTaskId: task.id, selectedTask: task, calendarQuickAddDate: null });
      }
      return;
    }

    if (action === 'delete-task') {
      e.stopPropagation();
      const id = actionEl.dataset.taskId;
      if (!id) return;
      try {
        await api.deleteTask(id);
        if (getState().selectedTaskId === id) {
          setState({ selectedTaskId: null, selectedTask: null });
        }
        await refreshActiveView();
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'clear-start-date') {
      const form = actionEl.closest<HTMLFormElement>('#task-edit-form');
      const input = form?.querySelector<HTMLInputElement>('input[name="start_date"]');
      const hint = form?.querySelector<HTMLElement>('[data-drawer-start-hint]');
      if (input) input.value = '';
      if (hint) hint.textContent = 'No date — drag onto calendar or pick a date';
      actionEl.hidden = true;
      return;
    }

    if (action === 'clear-reminder') {
      const form = actionEl.closest<HTMLFormElement>('#task-edit-form');
      const input = form?.querySelector<HTMLInputElement>('input[name="reminder_at"]');
      if (input) input.value = '';
      actionEl.remove();
      return;
    }

    // Calendar nav
    if (action === 'cal-prev') {
      const st = getState();
      setState({
        calendarAnchor: shiftMonthAnchor(st.calendarAnchor, st.settings.calendar_system, -1),
        calendarQuickAddDate: null,
      });
      await refreshActiveView();
      return;
    }
    if (action === 'cal-next') {
      const st = getState();
      setState({
        calendarAnchor: shiftMonthAnchor(st.calendarAnchor, st.settings.calendar_system, 1),
        calendarQuickAddDate: null,
      });
      await refreshActiveView();
      return;
    }
    if (action === 'cal-today') {
      setState({ calendarAnchor: getState().today, calendarQuickAddDate: null });
      await refreshActiveView();
      return;
    }

    // Settings actions
    if (action === 'export-backup') {
      try {
        const result = await api.exportBackupJSON();
        if (api.isWails()) {
          if (result) {
            pushToast({ kind: 'info', title: 'Backup exported', detail: result });
          }
          return;
        }
        const blob = new Blob([result], { type: 'application/json' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `todo-calendar-backup-${getState().today}.json`;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
        pushToast({ kind: 'info', title: 'Backup exported', detail: 'Saved as JSON file.' });
      } catch (err) {
        showError(err);
      }
      return;
    }

    if (action === 'save-and-sync') {
      const form = document.getElementById('settings-form') as HTMLFormElement | null;
      if (!form) return;
      const nextSettings = extractSettingsFromForm(form, getState().settings);
      setState({ syncing: true, lastSyncMessage: 'Saving & syncing…' });
      try {
        const saved = await api.saveSettings(nextSettings);
        applyTheme(saved.theme);
        setState({ settings: saved });
        const res = await api.syncNow();
        const appInfo = await api.getAppInfo();
        setState({
          syncing: false,
          lastSyncMessage: res.message || (res.synced ? `Synced (${res.pushed} up, ${res.pulled} down)` : 'Sync skipped'),
          appInfo,
        });
        await refreshActiveView();
      } catch (err) {
        setState({ syncing: false, lastSyncMessage: err instanceof Error ? err.message : String(err) });
        showError(err);
      }
      return;
    }

    // Toasts & reminders
    if (action === 'dismiss-toast') {
      const tid = actionEl.dataset.toastId;
      if (tid) dismissToast(tid);
      return;
    }
    if (action === 'reminder-dismiss') {
      const taskId = actionEl.dataset.taskId;
      const tid = actionEl.dataset.toastId;
      if (taskId) api.acknowledgeReminder(taskId).catch(() => {});
      if (tid) dismissToast(tid);
      return;
    }
    if (action === 'reminder-done') {
      const taskId = actionEl.dataset.taskId;
      const tid = actionEl.dataset.toastId;
      if (taskId) {
        try {
          await api.acknowledgeReminder(taskId);
          await api.toggleTaskDone(taskId);
          await refreshActiveView();
        } catch (err) {
          showError(err);
        }
      }
      if (tid) dismissToast(tid);
      return;
    }
  }

  // Fast inline calendar add: clicking empty space in any day cell opens inline input
  if (
    isCalendarView() &&
    !suppressNextCalendarClick &&
    !rangeResizeState &&
    !target.closest('.cal-pill') &&
    !target.closest('.cal-range-bar') &&
    !target.closest('.cal-inline-add') &&
    !target.closest('.cal-side-panel') &&
    !target.closest('.cal-resize-handle')
  ) {
    const dayEl = target.closest<HTMLElement>('[data-cal-date]');
    if (dayEl?.dataset.calDate) {
      const date = dayEl.dataset.calDate;
      setState({ calendarQuickAddDate: date });
      window.setTimeout(() => {
        const input = rootEl.querySelector<HTMLInputElement>(`.cal-inline-input[data-cal-inline-date="${date}"]`);
        input?.focus();
      }, 0);
    }
  }
});

// Form submissions
rootEl.addEventListener('submit', async (e) => {
  const form = e.target as HTMLFormElement;
  if (form.id === 'new-list-form') {
    e.preventDefault();
    const name = form.querySelector<HTMLInputElement>('input[name="name"]')?.value.trim() ?? '';
    if (!name) {
      setState({ addingList: false });
      return;
    }
    try {
      const list = await api.createList(name);
      await switchView('list', list.id);
    } catch (err) {
      showError(err);
    }
    return;
  }

  if (form.id === 'quick-add-form') {
    e.preventDefault();
    const input = extractQuickAddInput(form);
    if (!input) {
      form.querySelector<HTMLInputElement>('input[name="title"]')?.focus();
      return;
    }
    try {
      await api.createTask(input);
      quickAddDraftDate = null;
      quickAddDraftListId = input.list_id;
      await refreshActiveView();
      document.getElementById('quick-add-input')?.focus();
    } catch (err) {
      showError(err);
    }
    return;
  }

  if (form.id === 'side-panel-add-form') {
    e.preventDefault();
    const titleInput = form.querySelector<HTMLInputElement>('input[name="title"]');
    const title = titleInput?.value.trim() ?? '';
    if (!title) {
      titleInput?.focus();
      return;
    }
    const st = getState();
    const startDate =
      st.calendarSidePanel === 'today' || st.sidePanelAddMode === 'today' ? st.today : '';
    try {
      await api.createTask({
        title,
        note: '',
        date_type: 'specific',
        start_date: startDate,
        end_date: null,
        priority: 'medium',
        recurrence: 'none',
        reminder_at: null,
        list_id: st.fastAddListId,
      });
      await refreshActiveView();
      document.getElementById('side-panel-add-input')?.focus();
    } catch (err) {
      showError(err);
    }
    return;
  }

  if (form.id === 'task-edit-form') {
    e.preventDefault();
    const id = form.dataset.taskId;
    if (!id) return;
    const input = extractDrawerInput(form);
    if (!input) return;
    try {
      await api.updateTask(id, input);
      setState({ selectedTaskId: null, selectedTask: null });
      await refreshActiveView();
    } catch (err) {
      showError(err);
    }
    return;
  }

  if (form.id === 'settings-form') {
    e.preventDefault();
    const nextSettings = extractSettingsFromForm(form, getState().settings);
    try {
      const saved = await api.saveSettings(nextSettings);
      applyTheme(saved.theme);
      const appInfo = await api.getAppInfo();
      setState({ settings: saved, appInfo });
      pushToast({ kind: 'info', title: 'Settings saved' });
    } catch (err) {
      showError(err);
    }
  }
});

// Live search (mutate without re-rendering #search-input so IME / Amharic typing is never interrupted)
rootEl.addEventListener('input', (e) => {
  const target = e.target as HTMLInputElement;
  if (target.id === 'search-input') {
    const query = target.value;
    const st = getState();
    st.searchQuery = query;
    if (searchDebounceTimer !== null) window.clearTimeout(searchDebounceTimer);
    searchDebounceTimer = window.setTimeout(async () => {
      try {
        const results = query.trim() ? await api.searchTasks(query) : [];
        const curr = getState();
        if (curr.searchQuery === query) {
          curr.searchResults = results;
          const wrap = document.getElementById('search-results-wrap');
          if (wrap) {
            wrap.innerHTML = renderSearchResultsHtml();
          }
        }
      } catch (err) {
        showError(err);
      }
    }, 150);
  }
});

// List & sort selects, list rename, drawer date clear toggle + subtask title editing
rootEl.addEventListener('change', async (e) => {
  const target = e.target as HTMLInputElement;
  const action = target.dataset.action;
  if (action === 'set-sort') {
    setPrefs({ taskSort: target.value as TaskSort });
    return;
  }
  if (action === 'set-side-filter') {
    // New tasks default to the list being looked at
    setState({ sideListFilter: target.value, fastAddListId: target.value });
    return;
  }
  if (action === 'fast-add-list') {
    // Mutated without a re-render so the half-typed title is kept
    getState().fastAddListId = target.value;
    target.closest('form, .cal-inline-add')?.querySelector<HTMLInputElement>('input[type="text"]')?.focus();
    return;
  }
  if (action === 'rename-list' && target.dataset.listId) {
    try {
      if (target.value.trim()) await api.renameList(target.dataset.listId, target.value);
      await refreshActiveView();
    } catch (err) {
      showError(err);
    }
    return;
  }

  if (target.name === 'start_date' && target.closest('#task-edit-form')) {
    const form = target.closest<HTMLFormElement>('#task-edit-form')!;
    const clearBtn = form.querySelector<HTMLElement>('[data-action="clear-start-date"]');
    const dateType = form.querySelector<HTMLInputElement>('input[name="date_type"]')?.value ?? 'specific';
    const hint = form.querySelector<HTMLElement>('[data-drawer-start-hint]');
    if (clearBtn) clearBtn.hidden = dateType === 'range' || !target.value;
    if (hint) {
      hint.textContent = target.value
        ? formatDisplayDate(
            target.value,
            getState().settings.calendar_system,
            getState().settings.show_secondary_calendar,
            true
          )
        : 'No date — drag onto calendar or pick a date';
    }
    return;
  }

  if (target.dataset.action === 'edit-subtask-title') {
    await handleSaveSubtaskTitle(target);
  }
});

// Inline subtask & calendar fast-add key handling
rootEl.addEventListener('keydown', async (e) => {
  const target = e.target as HTMLInputElement;

  // Subtask rapid-add input (in list OR drawer)
  if (target.classList.contains('subtask-add-input')) {
    if (e.key === 'Enter') {
      e.preventDefault();
      e.stopPropagation();
      const taskId = target.dataset.taskId;
      if (taskId) {
        await handleAddSubtask(taskId, target);
      }
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      target.blur();
    }
    return;
  }

  // Inline subtask title & list name edit
  if (target.dataset.action === 'edit-subtask-title' || target.dataset.action === 'rename-list') {
    if (e.key === 'Enter') {
      e.preventDefault();
      e.stopPropagation();
      target.blur();
    }
    return;
  }

  // Calendar inline fast-add
  if (!target.classList.contains('cal-inline-input')) return;
  const date = target.dataset.calInlineDate;
  if (!date) return;

  if (e.key === 'Escape') {
    e.preventDefault();
    e.stopPropagation();
    setState({ calendarQuickAddDate: null });
    return;
  }

  if (e.key === 'Enter') {
    e.preventDefault();
    e.stopPropagation();
    const title = target.value.trim();
    if (!title) {
      setState({ calendarQuickAddDate: null });
      return;
    }
    target.disabled = true;
    try {
      await api.createTask({
        title,
        note: '',
        date_type: 'specific',
        start_date: date,
        end_date: null,
        priority: 'medium',
        recurrence: 'none',
        reminder_at: null,
        list_id: getState().fastAddListId,
      });
      // Keep focus on the same day for effortless rapid adding
      await refreshActiveView();
      setState({ calendarQuickAddDate: date });
      window.setTimeout(() => {
        const nextInput = rootEl.querySelector<HTMLInputElement>(`.cal-inline-input[data-cal-inline-date="${date}"]`);
        nextInput?.focus();
      }, 0);
    } catch (err) {
      target.disabled = false;
      showError(err);
    }
  }
});

// Blur on empty calendar inline input closes it gently
rootEl.addEventListener('focusout', (e) => {
  const target = e.target as HTMLInputElement;
  if (!target.classList.contains('cal-inline-input')) return;
  window.setTimeout(() => {
    const active = document.activeElement;
    if (active?.closest('.cal-inline-add')) return;
    if (!target.value.trim() && getState().calendarQuickAddDate === target.dataset.calInlineDate) {
      setState({ calendarQuickAddDate: null });
    }
  }, 120);
});

// Keyboard shortcuts
window.addEventListener('keydown', async (e) => {
  const target = e.target as HTMLElement | null;
  const inEditable = Boolean(
    target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable)
  );

  if (e.key === 'Escape') {
    if (getState().selectedTaskId) {
      setState({ selectedTaskId: null, selectedTask: null });
      return;
    }
    if (getState().addingList) {
      setState({ addingList: false });
      return;
    }
    if (getState().calendarQuickAddDate) {
      setState({ calendarQuickAddDate: null });
      return;
    }
    if (inEditable && target) {
      target.blur();
    }
    return;
  }

  if (inEditable || e.ctrlKey || e.metaKey || e.altKey) return;

  const viewKeys: Record<string, ViewName> = { '1': 'home', '2': 'tasks', '3': 'today', '4': 'calendar' };
  if (viewKeys[e.key]) {
    e.preventDefault();
    await switchView(viewKeys[e.key]);
  } else if (e.key === 'b' || e.key === 'B') {
    e.preventDefault();
    setPrefs({ sidebarHidden: !getState().sidebarHidden });
  } else if (e.key === '/') {
    e.preventDefault();
    await switchView('search');
  } else if (e.key === 'n' || e.key === 'N') {
    e.preventDefault();
    const st = getState();
    if (isCalendarView()) {
      if (st.view === 'home' && st.calendarSidePanel) {
        document.getElementById('side-panel-add-input')?.focus();
        return;
      }
      setState({ calendarQuickAddDate: st.today });
      window.setTimeout(() => {
        rootEl.querySelector<HTMLInputElement>(`.cal-inline-input[data-cal-inline-date="${st.today}"]`)?.focus();
      }, 0);
      return;
    }
    if (st.view === 'overdue' || st.view === 'search' || st.view === 'settings') {
      await switchView('today');
    }
    window.setTimeout(() => {
      document.getElementById('quick-add-input')?.focus();
    }, 0);
  } else if (e.key === 'c' || e.key === 'C') {
    e.preventDefault();
    const next: CalendarSystem = getState().settings.calendar_system === 'gregorian' ? 'ethiopian' : 'gregorian';
    await updateSettingPatch({ calendar_system: next });
  }
});

// ---------------------------------------------------------------------------
// Subscribe & Bootstrap
// ---------------------------------------------------------------------------
subscribe(() => {
  render();
});

async function bootstrap(): Promise<void> {
  try {
    const [today, settings, appInfo] = await Promise.all([
      api.getToday(),
      api.getSettings(),
      api.getAppInfo(),
    ]);
    applyTheme(settings.theme);
    setState({
      ready: true,
      today,
      calendarAnchor: today,
      settings,
      appInfo,
    });
    await refreshActiveView();

    api.subscribeReminder((task) => {
      pushToast(
        {
          kind: 'reminder',
          title: task.title,
          detail: 'Reminder due',
          taskId: task.id,
        },
        0
      );
    });
  } catch (err) {
    render();
    showError(err);
  }
}

void bootstrap();
