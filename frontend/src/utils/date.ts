import type { Priority, Task, TaskSort } from '../types';

export const GREGORIAN_MONTHS = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
] as const;

export const GREGORIAN_MONTHS_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
] as const;

export const WEEKDAY_NAMES_LONG = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
] as const;

export const WEEKDAY_NAMES_SHORT = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] as const;

const pad2 = (n: number): string => String(n).padStart(2, '0');
const pad4 = (n: number): string => String(n).padStart(4, '0');

export interface YMD {
  year: number;
  month: number; // 1..12
  day: number; // 1..31
}

/** Pure YYYY-MM-DD parser with zero timezone drift. */
export function parseISO(iso: string): YMD {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso.trim());
  if (!m) {
    const now = new Date();
    return { year: now.getFullYear(), month: now.getMonth() + 1, day: now.getDate() };
  }
  return {
    year: Number(m[1]),
    month: Number(m[2]),
    day: Number(m[3]),
  };
}

/** Pure YYYY-MM-DD formatter. */
export function toISO(year: number, month: number, day: number): string {
  return `${pad4(year)}-${pad2(month)}-${pad2(day)}`;
}

/** Local machine today as YYYY-MM-DD. */
export function localTodayISO(): string {
  const now = new Date();
  return toISO(now.getFullYear(), now.getMonth() + 1, now.getDate());
}

/** Fliegel–Van Flandern Gregorian calendar date to Julian Day Number (integer, noon-aligned). */
export function gregorianToJDN(year: number, month: number, day: number): number {
  const a = Math.floor((14 - month) / 12);
  const y = year + 4800 - a;
  const m = month + 12 * a - 3;
  return (
    day +
    Math.floor((153 * m + 2) / 5) +
    365 * y +
    Math.floor(y / 4) -
    Math.floor(y / 100) +
    Math.floor(y / 400) -
    32045
  );
}

/** Inverse Fliegel–Van Flandern Julian Day Number to Gregorian calendar date. */
export function jdnToGregorian(jdn: number): YMD {
  const a = jdn + 32044;
  const b = Math.floor((4 * a + 3) / 146097);
  const c = a - Math.floor((146097 * b) / 4);
  const d = Math.floor((4 * c + 3) / 1461);
  const e = c - Math.floor((1461 * d) / 4);
  const m = Math.floor((5 * e + 2) / 153);
  const day = e - Math.floor((153 * m + 2) / 5) + 1;
  const month = m + 3 - 12 * Math.floor(m / 10);
  const year = 100 * b + d - 4800 + Math.floor(m / 10);
  return { year, month, day };
}

export function isGregorianLeapYear(year: number): boolean {
  return (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
}

export function daysInGregorianMonth(year: number, month: number): number {
  switch (month) {
    case 2:
      return isGregorianLeapYear(year) ? 29 : 28;
    case 4:
    case 6:
    case 9:
    case 11:
      return 30;
    default:
      return 31;
  }
}

export function addDays(iso: string, delta: number): string {
  const { year, month, day } = parseISO(iso);
  const next = jdnToGregorian(gregorianToJDN(year, month, day) + delta);
  return toISO(next.year, next.month, next.day);
}

export function addGregorianMonths(iso: string, delta: number): string {
  const { year, month, day } = parseISO(iso);
  const total = year * 12 + (month - 1) + delta;
  const nextYear = Math.floor(total / 12);
  const nextMonth = (((total % 12) + 12) % 12) + 1;
  const maxDay = daysInGregorianMonth(nextYear, nextMonth);
  return toISO(nextYear, nextMonth, Math.min(day, maxDay));
}

export function diffDays(aISO: string, bISO: string): number {
  const a = parseISO(aISO);
  const b = parseISO(bISO);
  return gregorianToJDN(b.year, b.month, b.day) - gregorianToJDN(a.year, a.month, a.day);
}

/** Weekday 0 = Sunday .. 6 = Saturday. */
export function weekday(iso: string): number {
  const { year, month, day } = parseISO(iso);
  const jdn = gregorianToJDN(year, month, day);
  return (((jdn + 1) % 7) + 7) % 7;
}

export function formatShortDate(iso: string): string {
  const { month, day } = parseISO(iso);
  return `${GREGORIAN_MONTHS_SHORT[month - 1]} ${day}`;
}

export function formatMonthYear(year: number, month: number): string {
  return `${GREGORIAN_MONTHS[month - 1]} ${year}`;
}

export function orderedWeekdayLabels(weekStartsOn: 0 | 1): string[] {
  if (weekStartsOn === 1) {
    return ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
  }
  return ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
}

export function taskEndDate(task: Task): string {
  if (!task.start_date) return '';
  if (task.date_type === 'range' && task.end_date && task.end_date >= task.start_date) {
    return task.end_date;
  }
  return task.start_date;
}

export function isOverdue(task: Task, todayISO: string): boolean {
  if (task.done || task.deleted_at || !task.start_date) return false;
  return taskEndDate(task) < todayISO;
}

export function taskActiveOnDay(task: Task, dateISO: string): boolean {
  if (task.deleted_at || !task.start_date || !dateISO) return false;
  if (task.date_type === 'range' && task.end_date && task.end_date >= task.start_date) {
    return task.start_date <= dateISO && dateISO <= task.end_date;
  }
  return task.start_date === dateISO;
}

const PRIORITY_RANK: Record<Priority, number> = { high: 0, medium: 1, low: 2 };

/** One flat list: open tasks first, then the chosen order. Undated tasks go last when sorting by date. */
export function sortTaskList(tasks: Task[], sort: TaskSort): Task[] {
  return [...tasks].sort((a, b) => {
    if (a.done !== b.done) return a.done ? 1 : -1;
    let cmp = 0;
    if (sort === 'date') cmp = (a.start_date || '9999').localeCompare(b.start_date || '9999');
    else if (sort === 'priority') cmp = PRIORITY_RANK[a.priority] - PRIORITY_RANK[b.priority];
    else if (sort === 'name') cmp = a.title.localeCompare(b.title);
    return cmp || a.sort_order - b.sort_order || a.created_at.localeCompare(b.created_at);
  });
}

export function countSubtasks(task: Task): { done: number; total: number } {
  const subs = task.subtasks;
  if (!Array.isArray(subs) || subs.length === 0) return { done: 0, total: 0 };
  let done = 0;
  let total = 0;
  for (const s of subs) {
    if (s.deleted_at) continue;
    total++;
    if (s.done) done++;
  }
  return { done, total };
}
