import { formatCompactDate } from '../ethcal';
import { icons } from '../icons';
import type { CalendarSystem, Task, TaskSort, UserList } from '../types';
import { countSubtasks, isOverdue } from '../utils/date';
import { escapeHtml, formatReminderShort } from '../utils/dom';

export interface TaskListOptions {
  tasks: Task[];
  today: string;
  calendarSystem: CalendarSystem;
  showSecondaryCalendar: boolean;
  emptyTitle?: string;
  emptySubtitle?: string;
  allowReorder?: boolean;
  allowDragToCalendar?: boolean;
  compact?: boolean;
  listId?: string;
  showDateAlways?: boolean;
  expandedSubtaskTaskIds?: Set<string>;
  showFinished?: boolean; // finished tasks are built only when opened
  mixFinished?: boolean; // keep finished tasks among the others, as in search results
  lists?: UserList[]; // when given, rows show which list they belong to
}

export function renderListOptions(lists: UserList[], selectedId: string, emptyLabel: string): string {
  return [{ id: '', name: emptyLabel }, ...lists]
    .map((l) => `<option value="${escapeHtml(l.id)}"${l.id === selectedId ? ' selected' : ''}>${escapeHtml(l.name)}</option>`)
    .join('');
}

const SORT_LABELS: Record<TaskSort, string> = {
  manual: 'My order',
  date: 'Date',
  priority: 'Priority',
  name: 'Name',
};

export function renderSortSelect(sort: TaskSort): string {
  const options = (Object.keys(SORT_LABELS) as TaskSort[])
    .map((key) => `<option value="${key}"${key === sort ? ' selected' : ''}>${SORT_LABELS[key]}</option>`)
    .join('');
  return `
    <label class="chip-field">
      <span class="chip-field-label">Sort</span>
      <select data-action="set-sort">${options}</select>
    </label>
  `;
}

function formatTaskDateBadge(task: Task, opts: TaskListOptions): string {
  if (!task.start_date) {
    return `<span class="meta-chip meta-nodate" title="No date scheduled">No date</span>`;
  }
  const overdue = isOverdue(task, opts.today);
  const startLabel = formatCompactDate(task.start_date, opts.calendarSystem, false);

  if (task.date_type === 'range' && task.end_date && task.end_date > task.start_date) {
    const endLabel = formatCompactDate(task.end_date, opts.calendarSystem, false);
    return `<span class="meta-chip meta-range${overdue ? ' is-overdue' : ''}" title="Date range">${icons.range}<span>${escapeHtml(startLabel)} – ${escapeHtml(endLabel)}</span></span>`;
  }
  if (task.date_type === 'deadline') {
    return `<span class="meta-chip meta-deadline${overdue ? ' is-overdue' : ''}" title="Deadline">${icons.flag}<span>Due ${escapeHtml(startLabel)}</span></span>`;
  }
  if (overdue) {
    return `<span class="meta-chip is-overdue" title="Overdue">Overdue · ${escapeHtml(startLabel)}</span>`;
  }
  if (opts.showDateAlways || task.start_date !== opts.today) {
    return `<span class="meta-chip" title="Specific day">${escapeHtml(startLabel)}</span>`;
  }
  return '';
}

function renderSubtaskPanel(task: Task): string {
  const subs = (task.subtasks ?? []).filter((s) => !s.deleted_at);
  const sorted = [...subs].sort((a, b) => a.sort_order - b.sort_order);

  const counts = countSubtasks(task);

  const itemsHtml = sorted
    .map(
      (s) => `
      <div class="subtask-row${s.done ? ' is-done' : ''}" data-subtask-id="${escapeHtml(s.id)}">
        <button
          type="button"
          class="subtask-check${s.done ? ' is-checked' : ''}"
          data-action="toggle-subtask"
          data-subtask-id="${escapeHtml(s.id)}"
          data-task-id="${escapeHtml(task.id)}"
          aria-label="${s.done ? 'Mark subtask incomplete' : 'Mark subtask complete'}"
          aria-pressed="${s.done}"
        >${s.done ? icons.check : ''}</button>
        <input
          type="text"
          class="subtask-title-input"
          data-action="edit-subtask-title"
          data-subtask-id="${escapeHtml(s.id)}"
          data-task-id="${escapeHtml(task.id)}"
          value="${escapeHtml(s.title)}"
          aria-label="Subtask title"
          autocomplete="off"
        />
        <button
          type="button"
          class="subtask-delete-btn"
          data-action="delete-subtask"
          data-subtask-id="${escapeHtml(s.id)}"
          data-task-id="${escapeHtml(task.id)}"
          title="Delete subtask"
          aria-label="Delete subtask ${escapeHtml(s.title)}"
        >${icons.close}</button>
      </div>
    `
    )
    .join('');

  return `
    <div class="subtask-panel" data-task-id="${escapeHtml(task.id)}">
      ${
        counts.total > 0
          ? `<div class="subtask-progress" aria-hidden="true"><span style="width: ${(counts.done / counts.total) * 100}%"></span></div>`
          : ''
      }
      ${itemsHtml}
      <div class="subtask-add-row">
        <span class="subtask-add-icon" aria-hidden="true">${icons.plus}</span>
        <input
          type="text"
          class="subtask-add-input"
          data-task-id="${escapeHtml(task.id)}"
          placeholder="Add subtask…"
          aria-label="Add subtask for ${escapeHtml(task.title)}"
          autocomplete="off"
        />
      </div>
    </div>
  `;
}

export function renderTaskList(opts: TaskListOptions): string {
  const open = opts.mixFinished ? opts.tasks : opts.tasks.filter((t) => !t.done);
  const finished = opts.mixFinished ? [] : opts.tasks.filter((t) => t.done);
  return renderOpenTasks(open, opts) + renderFinished(finished, opts);
}

function renderFinished(tasks: Task[], opts: TaskListOptions): string {
  if (tasks.length === 0) return '';
  const shown = Boolean(opts.showFinished);
  return `
    <section class="finished${shown ? ' is-open' : ''}">
      <button type="button" class="finished-toggle" data-action="toggle-finished" aria-expanded="${shown}">
        ${icons.chevronRight}<span>Finished</span><span class="finished-count">${tasks.length}</span>
      </button>
      ${
        shown
          ? `${renderRows(tasks, { ...opts, allowReorder: false, listId: `${opts.listId ?? 'tasks'}-finished` })}
             <p class="finished-note">Deleted for good 7 days after you finish them.</p>`
          : ''
      }
    </section>
  `;
}

function renderOpenTasks(tasks: Task[], opts: TaskListOptions): string {
  if (tasks.length === 0) {
    return `
      <div class="empty-state${opts.compact ? ' is-compact' : ''}">
        <p class="empty-title">${escapeHtml(opts.emptyTitle ?? 'Nothing here yet')}</p>
        <p class="empty-sub">${escapeHtml(opts.emptySubtitle ?? 'Press N to add a task, or click any day in Calendar.')}</p>
      </div>
    `;
  }
  return renderRows(tasks, opts);
}

function renderRows(tasks: Task[], opts: TaskListOptions): string {
  const allowReorder = opts.allowReorder !== false && tasks.length > 1;
  const allowDrag = allowReorder || Boolean(opts.allowDragToCalendar);
  const expanded = opts.expandedSubtaskTaskIds;

  const rows = tasks
    .map((task) => {
      const overdue = isOverdue(task, opts.today);
      const dateBadge = formatTaskDateBadge(task, opts);
      const recBadge =
        task.recurrence !== 'none'
          ? `<span class="meta-chip meta-icon" title="Repeats ${escapeHtml(task.recurrence)}">${icons.repeat}<span>${escapeHtml(task.recurrence)}</span></span>`
          : '';
      const list = opts.lists?.find((l) => l.id === task.list_id);
      const listBadge = list
        ? `<span class="meta-chip" title="List">${icons.folder}<span>${escapeHtml(list.name)}</span></span>`
        : '';
      const remTime = formatReminderShort(task.reminder_at);
      const remBadge = task.reminder_at
        ? `<span class="meta-chip meta-icon" title="Reminder set">${icons.bell}${remTime ? `<span>${escapeHtml(remTime)}</span>` : ''}</span>`
        : '';
      const notePreview = !opts.compact && task.note.trim()
        ? `<div class="task-note">${escapeHtml(task.note.trim())}</div>`
        : '';

      const subCounts = countSubtasks(task);
      const isExpanded = Boolean(expanded && expanded.has(task.id));
      const allSubsDone = subCounts.total > 0 && subCounts.done === subCounts.total;

      const subToggleBtn =
        subCounts.total > 0
          ? `<button
              type="button"
              class="meta-chip subtask-toggle-btn has-items${allSubsDone ? ' is-complete' : ''}${isExpanded ? ' is-open' : ''}"
              data-action="toggle-subtasks"
              data-task-id="${escapeHtml(task.id)}"
              title="${isExpanded ? 'Hide subtasks' : 'Show subtasks'}"
              aria-expanded="${isExpanded}"
            >${icons.subtask}<span>${subCounts.done}/${subCounts.total}</span></button>`
          : `<button
              type="button"
              class="meta-chip subtask-toggle-btn is-add-hint${isExpanded ? ' is-open' : ''}"
              data-action="toggle-subtasks"
              data-task-id="${escapeHtml(task.id)}"
              title="Add subtask"
              aria-expanded="${isExpanded}"
            >${icons.plus}<span>Subtask</span></button>`;

      return `
        <li
          class="task-row${opts.compact ? ' is-compact' : ''}${task.done ? ' is-done' : ''}${overdue ? ' is-overdue' : ''}${isExpanded ? ' is-expanded' : ''}"
          data-task-id="${escapeHtml(task.id)}"
          ${allowDrag ? 'draggable="true"' : ''}
        >
          <div class="task-row-main">
            ${allowDrag ? `<span class="drag-handle" title="${opts.allowDragToCalendar ? 'Drag to reorder or drop onto a calendar day' : 'Drag to reorder'}" aria-hidden="true">${icons.grip}</span>` : ''}
            <button
              type="button"
              class="task-check${task.done ? ' is-checked' : ''}"
              data-action="toggle-task"
              data-task-id="${escapeHtml(task.id)}"
              aria-label="${task.done ? 'Mark incomplete' : 'Mark complete'}"
              aria-pressed="${task.done}"
            >
              ${task.done ? icons.check : ''}
            </button>

            <div class="task-content">
              <button
                type="button"
                class="task-body"
                data-action="open-task"
                data-task-id="${escapeHtml(task.id)}"
              >
                <div class="task-title-line">
                  <span class="priority-dot p-${task.priority}" title="${escapeHtml(task.priority)} priority"></span>
                  <span class="task-title">${escapeHtml(task.title)}</span>
                </div>
                ${notePreview}
              </button>
              <div class="task-meta">
                ${dateBadge}${listBadge}${recBadge}${remBadge}${subToggleBtn}
              </div>
            </div>

            <button
              type="button"
              class="task-delete-btn"
              data-action="delete-task"
              data-task-id="${escapeHtml(task.id)}"
              title="Delete task"
              aria-label="Delete ${escapeHtml(task.title)}"
            >
              ${icons.trash}
            </button>
          </div>
          ${isExpanded ? renderSubtaskPanel(task) : ''}
        </li>
      `;
    })
    .join('');

  return `<ul class="task-list${opts.compact ? ' is-compact' : ''}" ${opts.listId ? `data-list-id="${escapeHtml(opts.listId)}"` : ''} data-allow-reorder="${allowReorder ? '1' : '0'}">${rows}</ul>`;
}

// Lists stay on the page between renders, so each one is bound only once.
const boundLists = new WeakSet<HTMLElement>();

export function bindTaskListDrag(container: HTMLElement, onReorder: (orderedIds: string[]) => void): void {
  const lists = container.querySelectorAll<HTMLUListElement>('.task-list');
  lists.forEach((list) => {
    if (boundLists.has(list)) return;
    boundLists.add(list);
    const canReorder = () => list.dataset.allowReorder === '1';
    let draggedEl: HTMLLIElement | null = null;
    let placeholderBefore: HTMLLIElement | null = null;
    let insertAfter = false;

    const clearIndicators = () => {
      list.querySelectorAll('.drop-before, .drop-after, .is-dragging').forEach((el) => {
        el.classList.remove('drop-before', 'drop-after', 'is-dragging');
      });
      placeholderBefore = null;
    };

    list.addEventListener('dragstart', (e) => {
      // Do not hijack dragging when selecting text inside subtask inputs
      const rawTarget = e.target as HTMLElement | null;
      if (rawTarget && (rawTarget.tagName === 'INPUT' || rawTarget.tagName === 'TEXTAREA')) {
        e.preventDefault();
        return;
      }
      const target = rawTarget?.closest<HTMLLIElement>('.task-row');
      if (!target || !target.draggable) return;
      const taskId = target.dataset.taskId ?? '';
      if (!taskId) return;
      draggedEl = target;
      target.classList.add('is-dragging');
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('application/x-task-id', taskId);
        e.dataTransfer.setData('text/plain', taskId);
      }
    });

    list.addEventListener('dragover', (e) => {
      if (!draggedEl || !canReorder()) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
      const row = (e.target as HTMLElement | null)?.closest<HTMLLIElement>('.task-row');
      if (!row || row === draggedEl || row.parentElement !== list) return;
      const rect = row.getBoundingClientRect();
      insertAfter = e.clientY > rect.top + rect.height / 2;
      if (placeholderBefore !== row || !row.classList.contains(insertAfter ? 'drop-after' : 'drop-before')) {
        list.querySelectorAll('.drop-before, .drop-after').forEach((el) => el.classList.remove('drop-before', 'drop-after'));
        row.classList.add(insertAfter ? 'drop-after' : 'drop-before');
        placeholderBefore = row;
      }
    });

    list.addEventListener('dragleave', (e) => {
      if (!list.contains(e.relatedTarget as Node | null)) {
        list.querySelectorAll('.drop-before, .drop-after').forEach((el) => el.classList.remove('drop-before', 'drop-after'));
      }
    });

    list.addEventListener('drop', (e) => {
      if (!draggedEl || !canReorder()) return;
      e.preventDefault();
      const targetRow = placeholderBefore;
      if (targetRow && targetRow !== draggedEl && targetRow.parentElement === list) {
        // Only the order is worked out here; the render that follows moves the row
        const rows = Array.from(list.querySelectorAll<HTMLLIElement>('.task-row')).filter((li) => li !== draggedEl);
        rows.splice(rows.indexOf(targetRow) + (insertAfter ? 1 : 0), 0, draggedEl);
        const orderedIds = rows.map((li) => li.dataset.taskId ?? '').filter(Boolean);
        clearIndicators();
        draggedEl = null;
        onReorder(orderedIds);
        return;
      }
      clearIndicators();
      draggedEl = null;
    });

    list.addEventListener('dragend', () => {
      clearIndicators();
      draggedEl = null;
    });
  });
}
