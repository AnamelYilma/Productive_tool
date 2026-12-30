import { formatDisplayDate } from '../ethcal';
import { icons } from '../icons';
import type { CalendarSystem, DateType, Priority, Recurrence, Task, TaskInput, UserList } from '../types';
import { countSubtasks } from '../utils/date';
import { escapeHtml, fromDatetimeLocalValue, toDatetimeLocalValue } from '../utils/dom';
import { renderListOptions } from './task-list';

/** Shows the date read from the title while typing; pressing it keeps the title as plain text. */
export const smartHint = `<button type="button" class="smart-hint" data-action="ignore-smart" title="Keep this as plain text" hidden></button>`;

export interface QuickAddProps {
  defaultDate: string;
  calendarSystem: CalendarSystem;
  showSecondaryCalendar: boolean;
  lists: UserList[];
  draft?: Partial<TaskInput>;
}

export function renderQuickAdd(props: QuickAddProps): string {
  const dateType: DateType = props.draft?.date_type ?? 'specific';
  const startDate = props.draft?.start_date ?? props.defaultDate;
  const endDate = props.draft?.end_date ?? startDate;
  const priority: Priority = props.draft?.priority ?? 'medium';
  const recurrence: Recurrence = props.draft?.recurrence ?? 'none';
  const note = props.draft?.note ?? '';
  const title = props.draft?.title ?? '';
  const reminderVal = toDatetimeLocalValue(props.draft?.reminder_at ?? null);
  const startLabel = startDate
    ? formatDisplayDate(startDate, props.calendarSystem, props.showSecondaryCalendar)
    : '';

  return `
    <form class="quick-add" id="quick-add-form" autocomplete="off">
      <div class="quick-add-main">
        <span class="quick-add-icon" aria-hidden="true">${icons.plus}</span>
        <input
          id="quick-add-input"
          name="title"
          type="text"
          class="quick-add-input"
          placeholder="Add a task, like Call Abel tomorrow 3pm"
          aria-label="New task"
          value="${escapeHtml(title)}"
        />
        <button type="button" class="btn btn-ghost btn-sm quick-add-more" data-action="toggle-quick-details" aria-expanded="false" aria-controls="quick-add-details" title="Press Tab in the add box to open">Details${icons.chevronRight}</button>
        <button type="submit" class="btn btn-primary btn-sm">Add</button>
      </div>
      ${smartHint}

      <div class="quick-add-details" id="quick-add-details" hidden>
        <div class="field">
          <span class="field-label">When</span>
          <div class="segmented" role="group" aria-label="Date type">
            <button type="button" class="seg-btn${dateType === 'specific' ? ' is-active' : ''}" data-qa-datetype="specific">Day</button>
            <button type="button" class="seg-btn${dateType === 'deadline' ? ' is-active' : ''}" data-qa-datetype="deadline">Deadline</button>
            <button type="button" class="seg-btn${dateType === 'range' ? ' is-active' : ''}" data-qa-datetype="range">Range</button>
          </div>
          <input type="hidden" name="date_type" value="${dateType}" />
        </div>

        <label class="field" title="${escapeHtml(startLabel)}">
          <span class="field-label">${dateType === 'range' ? 'From' : dateType === 'deadline' ? 'Due' : 'Date'}</span>
          <input type="date" name="start_date" class="input" value="${escapeHtml(startDate)}" />
        </label>

        ${
          dateType === 'range'
            ? `<label class="field">
                <span class="field-label">To</span>
                <input type="date" name="end_date" class="input" value="${escapeHtml(endDate)}" />
              </label>`
            : ''
        }

        <label class="field">
          <span class="field-label">Reminder</span>
          <input type="datetime-local" name="reminder_at" class="input" value="${escapeHtml(reminderVal)}" />
        </label>

        <label class="field">
          <span class="field-label">Priority</span>
          <select name="priority" class="input">
            <option value="low"${priority === 'low' ? ' selected' : ''}>Low</option>
            <option value="medium"${priority === 'medium' ? ' selected' : ''}>Medium</option>
            <option value="high"${priority === 'high' ? ' selected' : ''}>High</option>
          </select>
        </label>

        <label class="field">
          <span class="field-label">Repeat</span>
          <select name="recurrence" class="input">
            <option value="none"${recurrence === 'none' ? ' selected' : ''}>Never</option>
            <option value="daily"${recurrence === 'daily' ? ' selected' : ''}>Daily</option>
            <option value="weekly"${recurrence === 'weekly' ? ' selected' : ''}>Weekly</option>
            <option value="monthly"${recurrence === 'monthly' ? ' selected' : ''}>Monthly</option>
            <option value="yearly"${recurrence === 'yearly' ? ' selected' : ''}>Yearly</option>
          </select>
        </label>

        ${
          props.lists.length > 0
            ? `<label class="field">
                <span class="field-label">List</span>
                <select name="list_id" class="input">${renderListOptions(props.lists, props.draft?.list_id ?? '', 'No list')}</select>
              </label>`
            : `<input type="hidden" name="list_id" value="" />`
        }

        <label class="field quick-add-note">
          <span class="field-label">Note</span>
          <input type="text" name="note" class="input" value="${escapeHtml(note)}" />
        </label>
      </div>
    </form>
  `;
}

export function extractQuickAddInput(form: HTMLFormElement): TaskInput | null {
  const data = new FormData(form);
  const title = String(data.get('title') ?? '').trim();
  if (!title) return null;
  const dateType = (String(data.get('date_type') ?? 'specific') as DateType) || 'specific';
  const startDate = String(data.get('start_date') ?? '').trim();
  const rawEnd = String(data.get('end_date') ?? '').trim();
  const endDate =
    dateType === 'range' && startDate ? (rawEnd && rawEnd >= startDate ? rawEnd : startDate) : null;
  const priority = (String(data.get('priority') ?? 'medium') as Priority) || 'medium';
  const recurrence = (String(data.get('recurrence') ?? 'none') as Recurrence) || 'none';
  const rawReminder = String(data.get('reminder_at') ?? '').trim();
  const note = String(data.get('note') ?? '').trim();

  return {
    title,
    note,
    date_type: dateType,
    start_date: startDate,
    end_date: endDate,
    priority,
    recurrence,
    reminder_at: fromDatetimeLocalValue(rawReminder),
    list_id: String(data.get('list_id') ?? ''),
  };
}

export interface DrawerProps {
  task: Task;
  lists: UserList[];
  todayISO: string;
  calendarSystem: CalendarSystem;
  showSecondaryCalendar: boolean;
}

export function renderTaskDrawer(props: DrawerProps): string {
  const { task } = props;
  const dateType = task.date_type;
  const hasDate = Boolean(task.start_date);
  const endDate = task.end_date ?? task.start_date;
  const reminderVal = toDatetimeLocalValue(task.reminder_at);
  const startHint = hasDate
    ? formatDisplayDate(task.start_date, props.calendarSystem, props.showSecondaryCalendar, true)
    : 'No date — drag onto calendar or pick a date';
  const endHint =
    hasDate && task.end_date
      ? formatDisplayDate(task.end_date, props.calendarSystem, props.showSecondaryCalendar, true)
      : '';

  const subs = [...(task.subtasks ?? []).filter((s) => !s.deleted_at)].sort((a, b) => a.sort_order - b.sort_order);
  const subCounts = countSubtasks(task);

  const subtasksHtml = subs
    .map(
      (s) => `
      <div class="subtask-row drawer-subtask-row${s.done ? ' is-done' : ''}" data-subtask-id="${escapeHtml(s.id)}">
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
    <div class="drawer-backdrop" data-action="close-drawer" data-key="${escapeHtml(task.id)}">
      <aside
        class="task-drawer"
        role="dialog"
        aria-modal="true"
        aria-label="Edit task"
        data-stop-close
      >
        <div class="drawer-header">
          <button
            type="button"
            class="btn btn-secondary btn-sm drawer-toggle-done${task.done ? ' is-done' : ''}"
            data-action="toggle-task"
            data-task-id="${escapeHtml(task.id)}"
          >
            <span class="mini-check${task.done ? ' is-checked' : ''}">${task.done ? icons.check : ''}</span>
            <span>${task.done ? 'Completed' : 'Mark done'}</span>
          </button>
          <button
            type="button"
            class="icon-btn"
            data-action="close-drawer"
            title="Close (Esc)"
            aria-label="Close editor"
          >
            ${icons.close}
          </button>
        </div>

        <form id="task-edit-form" class="drawer-form" data-task-id="${escapeHtml(task.id)}" data-today-iso="${escapeHtml(props.todayISO)}" autocomplete="off">
          <label class="field">
            <span class="field-label">Title</span>
            <input
              type="text"
              name="title"
              class="input input-title"
              value="${escapeHtml(task.title)}"
              required
              placeholder="Task title"
            />
          </label>

          <label class="field">
            <span class="field-label">Note</span>
            <textarea
              name="note"
              class="textarea"
              rows="3"
              placeholder="Add a short note..."
            >${escapeHtml(task.note)}</textarea>
          </label>

          <div class="field drawer-subtasks-section">
            <div class="field-label-row">
              <span class="field-label">Subtasks</span>
              ${subCounts.total > 0 ? `<span class="drawer-subtask-count">${subCounts.done}/${subCounts.total}</span>` : ''}
            </div>
            <div class="drawer-subtasks-box">
              ${subtasksHtml}
              <div class="drawer-subtask-add">
                <input
                  type="text"
                  id="drawer-subtask-input"
                  class="subtask-add-input"
                  data-task-id="${escapeHtml(task.id)}"
                  placeholder="Add a subtask and press Enter…"
                  aria-label="Add subtask"
                  autocomplete="off"
                />
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  data-action="drawer-add-subtask"
                  data-task-id="${escapeHtml(task.id)}"
                >Add</button>
              </div>
            </div>
          </div>

          ${
            props.lists.length > 0
              ? `<label class="field">
                  <span class="field-label">List</span>
                  <select name="list_id" class="input">${renderListOptions(props.lists, task.list_id, 'No list')}</select>
                </label>`
              : ''
          }

          <div class="field">
            <span class="field-label">Date type</span>
            <div class="segmented segmented-full" role="group" aria-label="Date type">
              <button type="button" class="seg-btn${dateType === 'specific' ? ' is-active' : ''}" data-drawer-datetype="specific">Specific day</button>
              <button type="button" class="seg-btn${dateType === 'deadline' ? ' is-active' : ''}" data-drawer-datetype="deadline">Deadline</button>
              <button type="button" class="seg-btn${dateType === 'range' ? ' is-active' : ''}" data-drawer-datetype="range">Range</button>
            </div>
            <input type="hidden" name="date_type" value="${dateType}" />
          </div>

          <div class="field-row">
            <label class="field">
              <span class="field-label" data-drawer-start-label>${dateType === 'range' ? 'Start date' : dateType === 'deadline' ? 'Deadline date' : 'Date'}</span>
              <div class="reminder-row">
                <input type="date" name="start_date" class="input" value="${escapeHtml(task.start_date)}"${dateType === 'range' ? ' required' : ''} />
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  data-action="clear-start-date"
                  ${dateType === 'range' || !hasDate ? 'hidden' : ''}
                >Clear</button>
              </div>
              <span class="field-hint" data-drawer-start-hint>${escapeHtml(startHint)}</span>
            </label>

            <label class="field" data-drawer-end-wrap${dateType === 'range' ? '' : ' hidden'}>
              <span class="field-label">End date</span>
              <input type="date" name="end_date" class="input" value="${escapeHtml(endDate)}" min="${escapeHtml(task.start_date || props.todayISO)}" />
              ${endHint ? `<span class="field-hint">${escapeHtml(endHint)}</span>` : ''}
            </label>
          </div>

          <div class="field-row">
            <label class="field">
              <span class="field-label">Priority</span>
              <select name="priority" class="input">
                <option value="low"${task.priority === 'low' ? ' selected' : ''}>Low</option>
                <option value="medium"${task.priority === 'medium' ? ' selected' : ''}>Medium</option>
                <option value="high"${task.priority === 'high' ? ' selected' : ''}>High</option>
              </select>
            </label>

            <label class="field">
              <span class="field-label">Repeat</span>
              <select name="recurrence" class="input">
                <option value="none"${task.recurrence === 'none' ? ' selected' : ''}>None</option>
                <option value="daily"${task.recurrence === 'daily' ? ' selected' : ''}>Daily</option>
                <option value="weekly"${task.recurrence === 'weekly' ? ' selected' : ''}>Weekly</option>
                <option value="monthly"${task.recurrence === 'monthly' ? ' selected' : ''}>Monthly</option>
                <option value="yearly"${task.recurrence === 'yearly' ? ' selected' : ''}>Yearly</option>
              </select>
            </label>
          </div>

          <label class="field">
            <span class="field-label">Reminder</span>
            <div class="reminder-row">
              <input type="datetime-local" name="reminder_at" class="input" value="${escapeHtml(reminderVal)}" />
              ${reminderVal ? `<button type="button" class="btn btn-secondary btn-sm" data-action="clear-reminder">Clear</button>` : ''}
            </div>
          </label>

          <div class="drawer-footer">
            <button
              type="button"
              class="btn btn-ghost"
              data-action="delete-task"
              title="Delete task (Delete key)"
              data-task-id="${escapeHtml(task.id)}"
            >
              ${icons.trash}
              <span>Delete</span>
            </button>
            <div class="drawer-footer-right">
              <button type="button" class="btn btn-secondary" data-action="close-drawer">Cancel</button>
              <button type="submit" class="btn btn-primary">Save</button>
            </div>
          </div>
        </form>
      </aside>
    </div>
  `;
}

export function extractDrawerInput(form: HTMLFormElement): TaskInput | null {
  return extractQuickAddInput(form);
}
