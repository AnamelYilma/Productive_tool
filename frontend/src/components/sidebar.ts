import { icons, logo } from '../icons';
import type { CalendarSystem, Task, ThemeMode, UserList, ViewName } from '../types';
import { escapeHtml } from '../utils/dom';

export interface SidebarProps {
  view: ViewName;
  lists: UserList[];
  activeListId: string | null;
  addingList: boolean;
  allTasks: Task[];
  calendarSystem: CalendarSystem;
  theme: ThemeMode;
  resolvedTheme: 'light' | 'dark';
}

interface NavItem {
  id: ViewName;
  label: string;
  icon: string;
}

const NAV_ITEMS: NavItem[] = [
  { id: 'home', label: 'Home', icon: icons.home },
  { id: 'tasks', label: 'Task List', icon: icons.list },
  { id: 'today', label: 'Today', icon: icons.today },
  { id: 'calendar', label: 'Calendar', icon: icons.calendar },
];

export function renderSidebar(props: SidebarProps): string {
  const navHtml = NAV_ITEMS.map((item) => {
    const active = props.view === item.id || (item.id === 'tasks' && props.view === 'overdue');
    return `
      <button
        type="button"
        class="nav-item${active ? ' is-active' : ''}"
        data-nav="${item.id}"
        ${active ? 'aria-current="page"' : ''}
      >
        <span class="nav-icon">${item.icon}</span>
        <span class="nav-label">${item.label}</span>
      </button>
    `;
  }).join('');

  const listsHtml = props.lists
    .map((list) => {
      const active = props.view === 'list' && props.activeListId === list.id;
      const open = props.allTasks.filter((t) => t.list_id === list.id && !t.done).length;
      return `
        <button
          type="button"
          class="nav-item${active ? ' is-active' : ''}"
          data-nav="list"
          data-list-id="${escapeHtml(list.id)}"
          title="${escapeHtml(list.name)}"
          ${active ? 'aria-current="page"' : ''}
        >
          <span class="nav-icon">${icons.folder}</span>
          <span class="nav-label">${escapeHtml(list.name)}</span>
          <span class="nav-count" aria-label="${open} open tasks">${open}</span>
        </button>
      `;
    })
    .join('');

  const newListHtml = props.addingList
    ? `<form id="new-list-form" class="new-list-form" autocomplete="off">
        <input id="new-list-input" name="name" type="text" class="side-add-input" placeholder="List name…" aria-label="New list name" maxlength="80" />
        <button type="submit" class="btn btn-primary btn-sm">Add</button>
      </form>`
    : props.lists.length === 0
      ? '<button type="button" class="new-list-hint" data-action="new-list">+ Create your first list</button>'
      : '';

  const calLabel = props.calendarSystem === 'ethiopian' ? 'Ethiopian' : 'Gregorian';
  const themeLabel = props.resolvedTheme === 'dark' ? 'Dark' : 'Light';
  const themeIcon = props.resolvedTheme === 'dark' ? icons.moon : icons.sun;

  return `
    <aside class="sidebar" aria-label="Primary navigation">
      <div class="sidebar-resize" role="separator" aria-orientation="vertical" aria-label="Sidebar width" tabindex="0" title="Drag to change the width. Double-click to reset."></div>
      <div class="sidebar-brand">
        ${logo}
        <span class="brand-name">Todo Calendar</span>
        <button type="button" class="icon-btn sidebar-hide-btn" data-action="toggle-sidebar" title="Hide sidebar (B)" aria-label="Hide sidebar">${icons.panel}</button>
      </div>

      <nav class="sidebar-nav">
        ${navHtml}
        <div class="nav-section">
          <span class="side-section-title">My Lists</span>
          <button type="button" class="icon-btn nav-section-add" data-action="new-list" title="New list" aria-label="New list">${icons.plus}</button>
        </div>
        ${listsHtml}
        ${newListHtml}
      </nav>

      <div class="sidebar-footer">
        <button
          type="button"
          class="rail-control${props.view === 'search' ? ' is-active' : ''}"
          data-nav="search"
          ${props.view === 'search' ? 'aria-current="page"' : ''}
        >
          <span class="nav-icon">${icons.search}</span>
          <span class="rail-control-label">Search</span>
          <kbd class="nav-kbd">/</kbd>
        </button>

        <button
          type="button"
          class="rail-control"
          data-action="toggle-calendar-system"
          title="Switch calendar system (C)"
        >
          <span class="nav-icon">${icons.globe}</span>
          <span class="rail-control-label">${calLabel}</span>
          <kbd class="nav-kbd">C</kbd>
        </button>

        <button
          type="button"
          class="rail-control"
          data-action="toggle-theme"
          title="Toggle light or dark mode"
        >
          <span class="nav-icon">${themeIcon}</span>
          <span class="rail-control-label">${themeLabel}</span>
        </button>

        <button
          type="button"
          class="rail-control${props.view === 'settings' ? ' is-active' : ''}"
          data-nav="settings"
          ${props.view === 'settings' ? 'aria-current="page"' : ''}
        >
          <span class="nav-icon">${icons.settings}</span>
          <span class="rail-control-label">Settings</span>
        </button>
      </div>
    </aside>
  `;
}
