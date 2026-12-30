// Reads a date and time out of a task title: "Call Abel tomorrow 3pm".
// No imports, so `npm test` can run it directly in Node.

export interface SmartDate {
  title: string; // the title without the date and time words
  date: string; // YYYY-MM-DD
  time: string; // HH:MM, or '' when only a date was found
}

const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];
const DAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];
const MONTH =
  '(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)';
const DAY_FULL = '(?:sunday|monday|tuesday|wednesday|thursday|friday|saturday)';
const DAY_SHORT = '(?:sun|mon|tues?|wed|thur?s?|fri|sat)';
const END = "(?![\\w'’])"; // "Friday's report" is a name, not a date
const PREP = '(?:\\b(?:on|by)\\s+)?';

const rx = (source: string): RegExp => new RegExp(source + END, 'i');

const toISO = (d: Date): string => d.toISOString().slice(0, 10);

function shift(iso: string, days: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return toISO(d);
}

function real(year: number, month: number, day: number): string | null {
  const d = new Date(Date.UTC(year, month - 1, day));
  return d.getUTCMonth() === month - 1 && d.getUTCDate() === day ? toISO(d) : null;
}

function monthDay(today: string, monthName: string, day: string, year: string | undefined): string | null {
  const month = MONTHS.indexOf(monthName.slice(0, 3).toLowerCase()) + 1;
  if (year) return real(Number(year), month, Number(day));
  const thisYear = Number(today.slice(0, 4));
  const date = real(thisYear, month, Number(day));
  return date && date >= today ? date : real(thisYear + 1, month, Number(day));
}

type Rule<T> = [RegExp, (m: RegExpExecArray, today: string) => T | null];

const DATE_RULES: Rule<string>[] = [
  [rx(`${PREP}\\b(\\d{4})-(\\d{2})-(\\d{2})`), (m) => real(Number(m[1]), Number(m[2]), Number(m[3]))],
  [rx('\\b(?:the\\s+)?day after tomorrow'), (_, today) => shift(today, 2)],
  [rx(`${PREP}\\b(?:tomorrow|tmrw?)`), (_, today) => shift(today, 1)],
  [rx(`${PREP}\\btoday`), (_, today) => today],
  [rx('\\bin\\s+(\\d{1,3})\\s+(day|week)s?'), (m, today) => shift(today, Number(m[1]) * (m[2].toLowerCase() === 'week' ? 7 : 1))],
  [rx('\\bnext week'), (_, today) => shift(today, 7)],
  [rx(`${PREP}\\b${MONTH}\\.?\\s+(\\d{1,2})(?:st|nd|rd|th)?(?:,?\\s+(20\\d{2}))?`), (m, today) => monthDay(today, m[1], m[2], m[3])],
  [rx(`${PREP}\\b(\\d{1,2})(?:st|nd|rd|th)?\\s+${MONTH}(?:,?\\s+(20\\d{2}))?`), (m, today) => monthDay(today, m[2], m[1], m[3])],
  // Short names need a word before them, so "Buy sun cream" stays as it is
  [
    rx(`(?:${PREP}(?:\\b(?:this|next)\\s+)?\\b(${DAY_FULL})|\\b(?:on|by|this|next)\\s+(${DAY_SHORT}))`),
    (m, today) => {
      const wanted = DAYS.indexOf((m[1] ?? m[2]).slice(0, 3).toLowerCase());
      const current = new Date(`${today}T00:00:00Z`).getUTCDay();
      return shift(today, (wanted - current + 7) % 7 || 7);
    },
  ],
];

const hhmm = (hour: number, minute: string | undefined): string => `${String(hour).padStart(2, '0')}:${minute ?? '00'}`;

const TIME_RULES: Rule<string>[] = [
  [
    rx('(?:\\bat\\s+)?\\b(1[0-2]|0?[1-9])(?::([0-5]\\d))?\\s*([ap])\\.?m\\.?'),
    (m) => hhmm((Number(m[1]) % 12) + (m[3].toLowerCase() === 'p' ? 12 : 0), m[2]),
  ],
  // "3:16" alone may be a verse or a score, so a 24-hour time needs "at" or two digits
  [rx('(?:\\bat\\s+([01]?\\d|2[0-3])|\\b([01]\\d|2[0-3])):([0-5]\\d)'), (m) => hhmm(Number(m[1] ?? m[2]), m[3])],
];

function take(text: string, rules: Rule<string>[], today: string): { value: string; rest: string } {
  for (const [pattern, read] of rules) {
    const m = pattern.exec(text);
    const value = m && read(m, today);
    if (m && value) return { value, rest: `${text.slice(0, m.index)} ${text.slice(m.index + m[0].length)}` };
  }
  return { value: '', rest: text };
}

/**
 * Returns null when the title holds no date or time.
 * base is the date already chosen for the task ('' for none); now is the local time as HH:MM.
 */
export function parseSmartDate(text: string, today: string, base: string, now: string): SmartDate | null {
  const date = take(text, DATE_RULES, today);
  const time = take(date.rest, TIME_RULES, today);
  if (!date.value && !time.value) return null;

  const title = time.rest
    .replace(/\s+/g, ' ')
    .replace(/\s+([,.;:!?])/g, '$1')
    .replace(/^[\s,;:-]+|[\s,;:-]+$/g, '');
  if (!title) return null;

  let day = date.value || base || today;
  // "3pm" typed at 5pm means tomorrow
  if (!date.value && day === today && time.value <= now) day = shift(today, 1);
  return { title, date: day, time: time.value };
}
