import { formatCompactDate, getMonthGrid } from '../ethcal';
import { icons } from '../icons';
import type { CalendarCell, CalendarSidePanel, CalendarSystem, SidePanelAddMode, Task, TaskSort, UserList } from '../types';
import { countSubtasks, orderedWeekdayLabels, sortTaskList, taskEndDate } from '../utils/date';
import { escapeHtml } from '../utils/dom';
import { smartHint } from './task-editor';
import { renderListOptions, renderSortSelect, renderTaskList } from './task-list';

const AUTO_COL_WIDTH = 80;

/** Each day column is at least its chosen width and shares any spare space; wider than the window scrolls. */
export function calColumnVars(widths: number[] | null, zoom: number): string {
  const cols = widths ?? Array<number>(7).fill(AUTO_COL_WIDTH);
  const total = cols.reduce((sum, w) => sum + w, 0);
  return `--cal-cols: ${cols.map((w) => `minmax(${w}px, ${w}fr)`).join(' ')}; --cal-min: ${total}px; --cal-zoom: ${zoom};`;
}

export interface CalendarViewProps {
  anchorISO: string;
  todayISO: string;
  calendarSystem: CalendarSystem;
  showSecondaryCalendar: boolean;
  weekStartsOn: 0 | 1;
  tasks: Task[];
  todayTasks: Task[];
  allTasks: Task[];
  showPanelToggles: boolean;
  sidePanel: CalendarSidePanel;
  sidePanelAddMode: SidePanelAddMode;
  showFinished: boolean;
  expandedSubtaskTaskIds: Set<string>;
  quickAddDate: string | null;
  colWidths: number[] | null;
  zoom: number;
  taskSort: TaskSort;
  lists: UserList[];
  sideListFilter: string;
  fastAddListId: string;
}

interface PlacedRange {
  task: Task;
  colStart: number; // 1..7 (CSS grid 1-indexed)
  colSpan: number; // 1..7
  lane: number; // 0..N
  continuesLeft: boolean;
  continuesRight: boolean;
}

function layoutWeekRanges(week: CalendarCell[], rangeTasks: Task[]): { placed: PlacedRange[]; laneCount: number } {
  const weekStart = week[0].iso;
  const weekEnd = week[6].iso;

  const overlapping = rangeTasks
    .filter((t) => {
      if (!t.start_date) return false;
      const end = taskEndDate(t);
      return t.start_date <= weekEnd && end >= weekStart;
    })
    .sort((a, b) => {
      if (a.start_date !== b.start_date) return a.start_date.localeCompare(b.start_date);
      const aSpan = taskEndDate(a);
      const bSpan = taskEndDate(b);
      if (aSpan !== bSpan) return bSpan.localeCompare(aSpan);
      return a.sort_order - b.sort_order;
    });

  const laneEnds: number[] = [];
  const placed: PlacedRange[] = [];

  for (const task of overlapping) {
    const end = taskEndDate(task);
    const startIdx = task.start_date <= weekStart ? 0 : week.findIndex((c) => c.iso === task.start_date);
    const endIdx = end >= weekEnd ? 6 : week.findIndex((c) => c.iso === end);
    if (startIdx < 0 || endIdx < 0 || endIdx < startIdx) continue;

    let lane = laneEnds.findIndex((lastEnd) => lastEnd < startIdx);
    if (lane === -1) {
      lane = laneEnds.length;
      laneEnds.push(endIdx);
    } else {
      laneEnds[lane] = endIdx;
    }

    placed.push({
      task,
      colStart: startIdx + 1,
      colSpan: endIdx - startIdx + 1,
      lane,
      continuesLeft: task.start_date < weekStart,
      continuesRight: end > weekEnd,
    });
  }

  return { placed, laneCount: laneEnds.length };
}

function renderSubtaskCountPill(task: Task): string {
  const counts = countSubtasks(task);
  if (counts.total === 0) return '';
  const complete = counts.done === counts.total;
  return `<span class="pill-subtask-count${complete ? ' is-complete' : ''}" title="${counts.done} of ${counts.total} subtasks done">${counts.done}/${counts.total}</span>`;
}

function renderFastAddListSelect(props: CalendarViewProps): string {
  if (props.lists.length === 0) return '';
  return `<select class="fast-add-list" data-action="fast-add-list" aria-label="Add to list">${renderListOptions(props.lists, props.fastAddListId, 'No list')}</select>`;
}

function renderSidePanel(props: CalendarViewProps): string {
  if (!props.sidePanel) return '';

  const isTodayMode = props.sidePanel === 'today';
  const todayLabel = formatCompactDate(props.todayISO, props.calendarSystem, props.showSecondaryCalendar);
  const addMode = props.sidePanelAddMode;

  const shownTasks = sortTaskList(
    props.sideListFilter ? props.allTasks.filter((t) => t.list_id === props.sideListFilter) : props.allTasks,
    props.taskSort
  );

  const bodyHtml = isTodayMode
    ? renderTaskList({
        tasks: props.todayTasks,
        today: props.todayISO,
        calendarSystem: props.calendarSystem,
        showSecondaryCalendar: props.showSecondaryCalendar,
        allowReorder: true,
        allowDragToCalendar: true,
        compact: true,
        listId: 'side-today',
        showFinished: props.showFinished,
        lists: props.lists,
        expandedSubtaskTaskIds: props.expandedSubtaskTaskIds,
        emptyTitle: 'Clear day ahead',
        emptySubtitle: 'Add a task above, or drag one onto a calendar day.',
      })
    : renderTaskList({
        tasks: shownTasks,
        today: props.todayISO,
        calendarSystem: props.calendarSystem,
        showSecondaryCalendar: props.showSecondaryCalendar,
        allowReorder: props.taskSort === 'manual',
        allowDragToCalendar: true,
        compact: true,
        showDateAlways: true,
        listId: 'side-all',
        showFinished: props.showFinished,
        lists: props.lists,
        expandedSubtaskTaskIds: props.expandedSubtaskTaskIds,
        emptyTitle: 'No tasks yet',
        emptySubtitle: 'Add one above. A date is optional.',
      });

  const filterHtml = isTodayMode
    ? ''
    : `
      <div class="side-filters">
        ${
          props.lists.length > 0
            ? `<label class="chip-field">
                <span class="chip-field-label">Show</span>
                <select data-action="set-side-filter">${renderListOptions(props.lists, props.sideListFilter, 'All tasks')}</select>
              </label>`
            : ''
        }
        ${renderSortSelect(props.taskSort)}
      </div>
    `;

  const addChipsHtml = isTodayMode
    ? ''
    : `
      <div class="side-add-modes" role="group" aria-label="Default date for new task">
        <button
          type="button"
          class="side-mode-chip${addMode === 'no-date' ? ' is-active' : ''}"
          data-action="set-side-add-mode"
          data-mode="no-date"
        >No date</button>
        <button
          type="button"
          class="side-mode-chip${addMode === 'today' ? ' is-active' : ''}"
          data-action="set-side-add-mode"
          data-mode="today"
        >Today</button>
      </div>
    `;

  const addPlaceholder = isTodayMode
    ? 'Add task for today…'
    : addMode === 'no-date'
      ? 'Capture undated task…'
      : 'Add task for today…';

  return `
    <aside class="cal-side-panel" aria-label="${isTodayMode ? 'Today tasks' : 'All tasks'}">
      <div class="cal-side-header">
        <div>
          <h2 class="cal-side-title">${isTodayMode ? 'Today' : 'All Tasks'}</h2>
          <p class="cal-side-sub">${isTodayMode ? escapeHtml(todayLabel) : 'Drag any task onto a day to schedule'}</p>
        </div>
        <button
          type="button"
          class="icon-btn"
          data-action="close-side-panel"
          title="Close panel"
          aria-label="Close side panel"
        >${icons.close}</button>
      </div>

      <form id="side-panel-add-form" class="side-panel-add" autocomplete="off">
        ${addChipsHtml}
        <div class="side-add-row">
          <input
            id="side-panel-add-input"
            name="title"
            type="text"
            class="side-add-input"
            placeholder="${addPlaceholder}"
            aria-label="${addPlaceholder}"
          />
          ${renderFastAddListSelect(props)}
          <button type="submit" class="btn btn-primary btn-sm">Add</button>
        </div>
        ${smartHint}
      </form>
      ${filterHtml}

      <div class="cal-side-body">
        ${bodyHtml}
      </div>
    </aside>
  `;
}

export function renderCalendarView(props: CalendarViewProps): string {
  const grid = getMonthGrid(props.anchorISO, props.calendarSystem, props.weekStartsOn, props.todayISO);
  const weekdayLabels = orderedWeekdayLabels(props.weekStartsOn);

  const todayIncompleteCount = props.todayTasks.filter((t) => !t.deleted_at && !t.done).length;
  const allTaskCount = props.allTasks.filter((t) => !t.done).length;

  const rangeTasks = props.tasks.filter(
    (t) => !t.deleted_at && Boolean(t.start_date) && t.date_type === 'range' && t.end_date && t.end_date > t.start_date
  );
  const singleTasksByDay = new Map<string, Task[]>();
  for (const t of props.tasks) {
    if (t.deleted_at || !t.start_date) continue;
    if (t.date_type === 'range' && t.end_date && t.end_date > t.start_date) continue;
    const list = singleTasksByDay.get(t.start_date) ?? [];
    list.push(t);
    singleTasksByDay.set(t.start_date, list);
  }

  const weeksHtml = grid.weeks
    .map((week) => {
      const { placed, laneCount } = layoutWeekRanges(week, rangeTasks);

      const bgCells = week
        .map(
          (cell) => `
          <div
            class="cal-cell-bg${cell.inMonth ? '' : ' is-outside'}${cell.isToday ? ' is-today' : ''}${props.quickAddDate === cell.iso ? ' is-adding' : ''}"
            data-cal-date="${cell.iso}"
          >
            <div class="cal-cell-header">
              <span class="cal-day-num${cell.isToday ? ' is-today' : ''}">${cell.primaryDay}</span>
              ${props.showSecondaryCalendar ? `<span class="cal-day-sec">${escapeHtml(cell.secondaryLabel)}</span>` : ''}
            </div>
            <span class="cal-add-hint" aria-hidden="true">${icons.plus}</span>
          </div>
        `
        )
        .join('');

      const rangeBarsHtml = placed
        .map((item) => {
          const { task } = item;
          const cls = [
            'cal-range-bar',
            `p-${task.priority}`,
            task.done ? 'is-done' : '',
            item.continuesLeft ? 'cont-left' : '',
            item.continuesRight ? 'cont-right' : '',
          ]
            .filter(Boolean)
            .join(' ');
          return `
            <div
              class="${cls}"
              style="grid-column: ${item.colStart} / span ${item.colSpan}; grid-row: ${item.lane + 1};"
              data-cal-date="${week[item.colStart - 1].iso}"
              data-task-id="${escapeHtml(task.id)}"
              draggable="true"
            >
              ${
                !item.continuesLeft
                  ? `<span class="cal-resize-handle cal-resize-start" data-resize-side="start" data-task-id="${escapeHtml(task.id)}" title="Drag left or right to change start date" aria-hidden="true"></span>`
                  : ''
              }
              <button
                type="button"
                class="pill-check${task.done ? ' is-checked' : ''}"
                data-action="toggle-task"
                data-task-id="${escapeHtml(task.id)}"
                aria-label="${task.done ? 'Mark incomplete' : 'Mark complete'}"
                title="${task.done ? 'Mark incomplete' : 'Mark complete'}"
              >${task.done ? icons.check : ''}</button>
              <button
                type="button"
                class="pill-title"
                data-action="open-task"
                data-task-id="${escapeHtml(task.id)}"
                title="${escapeHtml(task.title)}"
              >${escapeHtml(task.title)}</button>
              ${renderSubtaskCountPill(task)}
              ${
                !item.continuesRight
                  ? `<span class="cal-resize-handle cal-resize-end" data-resize-side="end" data-task-id="${escapeHtml(task.id)}" title="Drag to change end date" aria-hidden="true"></span>`
                  : ''
              }
            </div>
          `;
        })
        .join('');

      const dayColumnsHtml = week
        .map((cell) => {
          const dayTasks = singleTasksByDay.get(cell.iso) ?? [];
          const pills = dayTasks
            .map((task) => {
              const isDeadline = task.date_type === 'deadline';
              const isOverdue = !task.done && task.start_date < props.todayISO;
              return `
                <div
                  class="cal-pill${task.done ? ' is-done' : ''}${isDeadline ? ' is-deadline' : ''}${isOverdue ? ' is-overdue' : ''}"
                  data-task-id="${escapeHtml(task.id)}"
                  draggable="true"
                >
                  <button
                    type="button"
                    class="pill-check p-${task.priority}${task.done ? ' is-checked' : ''}"
                    data-action="toggle-task"
                    data-task-id="${escapeHtml(task.id)}"
                    aria-label="${task.done ? 'Mark incomplete' : 'Mark complete'}"
                  >${task.done ? icons.check : ''}</button>
                  <button
                    type="button"
                    class="pill-title"
                    data-action="open-task"
                    data-task-id="${escapeHtml(task.id)}"
                    title="${escapeHtml(task.title)}${isDeadline ? ' (Deadline)' : ''}"
                  >${isDeadline ? '<span class="pill-flag" aria-hidden="true">⚑</span>' : ''}${escapeHtml(task.title)} ${renderSubtaskCountPill(task)}</button>
                  <span class="cal-resize-handle cal-resize-end" data-resize-side="end" data-task-id="${escapeHtml(task.id)}" title="Drag edge to extend across days" aria-hidden="true"></span>
                </div>
              `;
            })
            .join('');

          const inlineInput =
            props.quickAddDate === cell.iso
              ? `<div class="cal-inline-add"><input
                  type="text"
                  class="cal-inline-input"
                  data-cal-inline-date="${cell.iso}"
                  placeholder="Task title…"
                  aria-label="New task for ${cell.iso}"
                  autocomplete="off"
                /><div class="cal-inline-extra">${renderFastAddListSelect(props)}${smartHint}</div></div>`
              : '';

          return `
            <div class="cal-day-items" data-cal-date="${cell.iso}">
              ${pills}
              ${inlineInput}
            </div>
          `;
        })
        .join('');

      return `
        <div class="cal-week" style="--cal-weeks: ${grid.weeks.length}">
          <div class="cal-week-bg">
            ${bgCells}
          </div>
          <div class="cal-week-overlay">
            ${
              laneCount > 0
                ? `<div class="cal-range-layer" style="grid-template-rows: repeat(${laneCount}, 23px);">
                    ${rangeBarsHtml}
                  </div>`
                : ''
            }
            <div class="cal-items-layer">
              ${dayColumnsHtml}
            </div>
          </div>
        </div>
      `;
    })
    .join('');

  return `
    <section class="calendar-view" aria-label="Monthly calendar">
      <header class="cal-toolbar">
        <div class="cal-toolbar-left">
          <div class="cal-nav-group">
            <button type="button" class="icon-btn" data-action="cal-prev" title="Previous month" aria-label="Previous month">
              ${icons.chevronLeft}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" data-action="cal-today">Today</button>
            <button type="button" class="icon-btn" data-action="cal-next" title="Next month" aria-label="Next month">
              ${icons.chevronRight}
            </button>
          </div>
          <div class="cal-heading-group">
            <h1 class="cal-heading">${escapeHtml(grid.heading)}</h1>
            <span class="cal-subheading">${escapeHtml(grid.secondaryHeading)}</span>
          </div>
        </div>

        <div class="cal-toolbar-right">
          <div class="cal-width-group" role="group" aria-label="Calendar size">
            <button type="button" class="icon-btn" data-action="cal-smaller" title="Smaller calendar" aria-label="Smaller calendar">${icons.minus}</button>
            <button type="button" class="btn btn-secondary btn-sm" data-action="cal-fit" title="Fit all days in the window">Fit</button>
            <button type="button" class="icon-btn" data-action="cal-bigger" title="Bigger calendar" aria-label="Bigger calendar">${icons.plus}</button>
          </div>

          <div class="segmented" role="group" aria-label="Calendar system">
            <button
              type="button"
              class="seg-btn${props.calendarSystem === 'gregorian' ? ' is-active' : ''}"
              data-action="set-cal-system"
              data-system="gregorian"
            >Gregorian</button>
            <button
              type="button"
              class="seg-btn${props.calendarSystem === 'ethiopian' ? ' is-active' : ''}"
              data-action="set-cal-system"
              data-system="ethiopian"
            >Ethiopian</button>
          </div>

          ${props.showPanelToggles ? `<div class="cal-panel-toggles" role="group" aria-label="Side task panel">
            <button
              type="button"
              class="cal-panel-toggle${props.sidePanel === 'today' ? ' is-active' : ''}"
              data-action="toggle-side-panel"
              data-panel="today"
              aria-pressed="${props.sidePanel === 'today'}"
            >
              ${icons.today}
              <span>Today</span>
              <span class="panel-count">${todayIncompleteCount}</span>
            </button>
            <button
              type="button"
              class="cal-panel-toggle${props.sidePanel === 'all' ? ' is-active' : ''}"
              data-action="toggle-side-panel"
              data-panel="all"
              aria-pressed="${props.sidePanel === 'all'}"
            >
              ${icons.list}
              <span>All Tasks</span>
              <span class="panel-count">${allTaskCount}</span>
            </button>
          </div>` : ''}
        </div>
      </header>

      <div class="cal-workspace">
        <div class="cal-grid" role="grid">
          <div class="cal-body" style="${calColumnVars(props.colWidths, props.zoom)}">
            <div class="cal-zoom">
            <div class="cal-weekdays" role="row">
              ${weekdayLabels
                .map(
                  (wd, i) =>
                    `<div class="cal-weekday" role="columnheader">${wd}<span class="cal-col-resize" data-col="${i}" title="Drag to change width. Double-click to fit all days." aria-hidden="true"></span></div>`
                )
                .join('')}
            </div>
            ${weeksHtml}
            </div>
          </div>
        </div>
        ${renderSidePanel(props)}
      </div>
    </section>
  `;
}
