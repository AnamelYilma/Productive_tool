// Minimal 16px stroke SVG icons — zero external icon library.
const svg = (body: string, cls = ''): string =>
  `<svg class="icon${cls ? ' ' + cls : ''}" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;

export const logo = `<svg class="brand-mark" viewBox="0 0 64 64" aria-hidden="true"><rect x="2" y="2" width="60" height="60" rx="15" fill="#2f8a68"/><path d="M23 11v10M41 11v10" stroke="#fff" stroke-width="5" stroke-linecap="round"/><rect x="13" y="17" width="38" height="34" rx="8" fill="#fff"/><path d="m23 34 7 7 12-13" fill="none" stroke="#2f8a68" stroke-width="5.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;

export const icons = {
  home: svg('<path d="M2.5 7.25 8 2.75l5.5 4.5v6a.75.75 0 0 1-.75.75h-9.5a.75.75 0 0 1-.75-.75ZM6.25 14V9.75h3.5V14"/>'),
  panel: svg('<rect x="2" y="3" width="12" height="10.5" rx="2"/><path d="M6 3v10.5"/>'),
  minus: svg('<path d="M3.25 8h9.5"/>'),
  folder: svg('<path d="M2.25 12V4.25a1 1 0 0 1 1-1h3l1.5 1.75h5a1 1 0 0 1 1 1V12a1 1 0 0 1-1 1h-9.5a1 1 0 0 1-1-1Z"/>'),
  today: svg('<rect x="2.25" y="3" width="11.5" height="10.75" rx="2"/><path d="M2.25 6.25h11.5M5.5 1.75v2.25M10.5 1.75v2.25"/><circle cx="8" cy="9.9" r="1.15" fill="currentColor" stroke="none"/>'),
  calendar: svg('<rect x="2.25" y="3" width="11.5" height="10.75" rx="2"/><path d="M2.25 6.25h11.5M5.5 1.75v2.25M10.5 1.75v2.25M5.25 9.25h1M9.75 9.25h1M5.25 11.5h1M9.75 11.5h1"/>'),
  overdue: svg('<circle cx="8" cy="8" r="5.75"/><path d="M8 5v3.5M8 10.9h.01"/>'),
  search: svg('<circle cx="7.25" cy="7.25" r="4.5"/><path d="M10.6 10.6 13.75 13.75"/>'),
  settings: svg('<circle cx="8" cy="8" r="2.1"/><path d="M8 2v1.4M8 12.6V14M2 8h1.4M12.6 8H14M3.76 3.76l1 1M11.24 11.24l1 1M12.24 3.76l-1 1M4.76 11.24l-1 1"/>'),
  plus: svg('<path d="M8 3.25v9.5M3.25 8h9.5"/>'),
  check: svg('<path d="M3.5 8.2 6.6 11.3 12.5 4.8"/>'),
  close: svg('<path d="M4 4l8 8M12 4l-8 8"/>'),
  trash: svg('<path d="M3 4.25h10M6.25 4.25V3a.75.75 0 0 1 .75-.75h2a.75.75 0 0 1 .75.75v1.25M4.5 4.25l.55 8.3a1 1 0 0 0 1 .95h3.9a1 1 0 0 0 1-.95l.55-8.3"/>'),
  repeat: svg('<path d="M12.25 5.25A4.25 4.25 0 0 0 4.5 4.5L3 6M3 3.25V6h2.75M3.75 10.75a4.25 4.25 0 0 0 7.75.75L13 10M13 12.75V10h-2.75"/>'),
  bell: svg('<path d="M8 2.25a3.5 3.5 0 0 0-3.5 3.5v2.1L3.25 10v.75h9.5V10L11.5 7.85v-2.1A3.5 3.5 0 0 0 8 2.25Z"/><path d="M6.6 12.2a1.5 1.5 0 0 0 2.8 0"/>'),
  flag: svg('<path d="M3.5 13.5V2.75m0 .75h7.25L9.2 6.25 10.75 9H3.5"/>'),
  range: svg('<path d="M2.5 8h11M10.5 5.5 13 8l-2.5 2.5"/>'),
  note: svg('<path d="M3.25 3.75h9.5v8.5h-9.5zM5.5 6.5h5M5.5 9.25h3.25"/>'),
  chevronLeft: svg('<path d="M9.75 3.5 5.25 8l4.5 4.5"/>'),
  chevronRight: svg('<path d="M6.25 3.5 10.75 8l-4.5 4.5"/>'),
  sun: svg('<circle cx="8" cy="8" r="2.6"/><path d="M8 2v1.25M8 12.75V14M2 8h1.25M12.75 8H14M3.76 3.76l.9.9M11.34 11.34l.9.9M12.24 3.76l-.9.9M4.66 11.34l-.9.9"/>'),
  moon: svg('<path d="M12.75 9.7A5.25 5.25 0 0 1 6.3 3.25a5.5 5.5 0 1 0 6.45 6.45Z"/>'),
  globe: svg('<circle cx="8" cy="8" r="5.5"/><ellipse cx="8" cy="8" rx="2.4" ry="5.5"/><path d="M2.6 8h10.8"/>'),
  download: svg('<path d="M8 2.75v7.25M5.25 7.5 8 10.25 10.75 7.5M3 12.5h10"/>'),
  sync: svg('<path d="M12.75 6.5A4.75 4.75 0 0 0 4 4.8L3 6.2M3 3.25v2.95h2.95M3.25 9.5a4.75 4.75 0 0 0 8.75 1.7l1-1.4M13 12.75V9.8h-2.95"/>'),
  grip: svg('<circle cx="5.75" cy="4.25" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="4.25" r="0.85" fill="currentColor" stroke="none"/><circle cx="5.75" cy="8" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="8" r="0.85" fill="currentColor" stroke="none"/><circle cx="5.75" cy="11.75" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="11.75" r="0.85" fill="currentColor" stroke="none"/>'),
  subtask: svg('<path d="M2.5 4.25h7.5M2.5 8h5M2.5 11.75h5M10.25 10.5l1.5 1.5 2.5-3"/>'),
  list: svg('<path d="M5.25 4h8M5.25 8h8M5.25 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01"/>'),
};
