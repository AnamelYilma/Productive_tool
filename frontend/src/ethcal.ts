import type { CalendarCell, CalendarSystem, EthDate, MonthGrid } from './types';
import {
  GREGORIAN_MONTHS,
  GREGORIAN_MONTHS_SHORT,
  WEEKDAY_NAMES_LONG,
  addDays,
  daysInGregorianMonth,
  gregorianToJDN,
  jdnToGregorian,
  localTodayISO,
  parseISO,
  toISO,
  weekday,
} from './utils/date';

/**
 * Ethiopian calendar Amete Mihret epoch (year 0 offset).
 * Matches 1 Meskerem 1 E.C. = JDN 1724221 (1723856 + 365).
 * Verified: 2026-09-11 -> 1 Meskerem 2019; 2027-09-11 -> 6 Pagume 2019; 2027-09-12 -> 1 Meskerem 2020.
 */
const ETH_EPOCH_OFFSET = 1723856;
const ETH_EPOCH_YEAR1 = 1724221;

export const ETH_MONTHS_EN = [
  'Meskerem',
  'Tikimt',
  'Hidar',
  'Tahsas',
  'Tir',
  'Yekatit',
  'Megabit',
  'Miazia',
  'Ginbot',
  'Sene',
  'Hamle',
  'Nehase',
  'Pagume',
] as const;

export const ETH_MONTHS_SHORT = [
  'Mes',
  'Tik',
  'Hid',
  'Tah',
  'Tir',
  'Yek',
  'Meg',
  'Mia',
  'Gin',
  'Sen',
  'Ham',
  'Neh',
  'Pag',
] as const;

export const ETH_MONTHS_AM = [
  'መስከረም',
  'ጥቅምት',
  'ኅዳር',
  'ታኅሣሥ',
  'ጥር',
  'የካቲት',
  'መጋቢት',
  'ሚያዝያ',
  'ግንቦት',
  'ሰኔ',
  'ሐምሌ',
  'ነሐሴ',
  'ጳጉሜ',
] as const;

function posMod(n: number, m: number): number {
  return ((n % m) + m) % m;
}

export function isEthiopianLeapYear(year: number): boolean {
  return posMod(year, 4) === 3;
}

export function daysInEthiopianMonth(year: number, month: number): number {
  if (month >= 1 && month <= 12) return 30;
  if (month === 13) return isEthiopianLeapYear(year) ? 6 : 5;
  return 30;
}

export function ethiopianToJDN(year: number, month: number, day: number): number {
  return ETH_EPOCH_YEAR1 + 365 * (year - 1) + Math.floor(year / 4) + 30 * (month - 1) + day - 1;
}

export function jdnToEthiopian(jdn: number): { year: number; month: number; day: number } {
  const diff = jdn - ETH_EPOCH_OFFSET;
  const r = posMod(diff, 1461);
  const n = (r % 365) + 365 * Math.floor(r / 1460);
  const year = 4 * Math.floor(diff / 1461) + Math.floor(r / 365) - Math.floor(r / 1460);
  const month = Math.floor(n / 30) + 1;
  const day = (n % 30) + 1;
  return { year, month, day };
}

export function toISODate(year: number, month: number, day: number): string {
  return toISO(year, month, day);
}

export function gregorianToEthiopian(year: number, month: number, day: number): EthDate {
  const jdn = gregorianToJDN(year, month, day);
  const eth = jdnToEthiopian(jdn);
  const wd = posMod(jdn + 1, 7);
  return {
    year: eth.year,
    month: eth.month,
    day: eth.day,
    month_name: ETH_MONTHS_EN[eth.month - 1],
    month_name_am: ETH_MONTHS_AM[eth.month - 1],
    weekday: wd,
    gregorian: toISO(year, month, day),
  };
}

export function ethiopianToGregorian(year: number, month: number, day: number): { year: number; month: number; day: number } {
  const jdn = ethiopianToJDN(year, month, day);
  return jdnToGregorian(jdn);
}

export function fromISODate(iso: string): EthDate {
  const { year, month, day } = parseISO(iso);
  return gregorianToEthiopian(year, month, day);
}

export function addEthiopianMonths(year: number, month: number, delta: number): { year: number; month: number } {
  const total = year * 13 + (month - 1) + delta;
  const nextYear = Math.floor(total / 13);
  const nextMonth = posMod(total, 13) + 1;
  return { year: nextYear, month: nextMonth };
}

export function shiftMonthAnchor(anchorISO: string, system: CalendarSystem, delta: number): string {
  if (system === 'ethiopian') {
    const eth = fromISODate(anchorISO);
    const next = addEthiopianMonths(eth.year, eth.month, delta);
    const g = ethiopianToGregorian(next.year, next.month, 1);
    return toISO(g.year, g.month, g.day);
  }
  const g = parseISO(anchorISO);
  const total = g.year * 12 + (g.month - 1) + delta;
  const nextYear = Math.floor(total / 12);
  const nextMonth = posMod(total, 12) + 1;
  return toISO(nextYear, nextMonth, 1);
}

export function formatDisplayDate(
  iso: string,
  calSystem: CalendarSystem,
  showSecondary: boolean,
  includeWeekday = false
): string {
  const g = parseISO(iso);
  const e = gregorianToEthiopian(g.year, g.month, g.day);
  const wdPrefix = includeWeekday ? `${WEEKDAY_NAMES_LONG[e.weekday]}, ` : '';
  const gregStr = `${GREGORIAN_MONTHS[g.month - 1]} ${g.day}, ${g.year}`;
  const ethStr = `${e.month_name} ${e.day}, ${e.year}`;

  if (calSystem === 'ethiopian') {
    return showSecondary ? `${wdPrefix}${ethStr} · ${GREGORIAN_MONTHS_SHORT[g.month - 1]} ${g.day}` : `${wdPrefix}${ethStr}`;
  }
  return showSecondary ? `${wdPrefix}${gregStr} · ${ETH_MONTHS_SHORT[e.month - 1]} ${e.day}` : `${wdPrefix}${gregStr}`;
}

export function formatCompactDate(iso: string, calSystem: CalendarSystem, showSecondary = false): string {
  const g = parseISO(iso);
  const e = gregorianToEthiopian(g.year, g.month, g.day);
  if (calSystem === 'ethiopian') {
    const primary = `${ETH_MONTHS_SHORT[e.month - 1]} ${e.day}`;
    return showSecondary ? `${primary} (${GREGORIAN_MONTHS_SHORT[g.month - 1]} ${g.day})` : primary;
  }
  const primary = `${GREGORIAN_MONTHS_SHORT[g.month - 1]} ${g.day}`;
  return showSecondary ? `${primary} (${ETH_MONTHS_SHORT[e.month - 1]} ${e.day})` : primary;
}

export function formatDayHeading(iso: string, calSystem: CalendarSystem, showSecondary: boolean): { primary: string; secondary: string } {
  const g = parseISO(iso);
  const e = gregorianToEthiopian(g.year, g.month, g.day);
  const wd = WEEKDAY_NAMES_LONG[e.weekday];
  if (calSystem === 'ethiopian') {
    return {
      primary: `${wd}, ${e.month_name} ${e.day}`,
      secondary: showSecondary ? `${e.month_name_am} ${e.day}, ${e.year} E.C. · ${GREGORIAN_MONTHS[g.month - 1]} ${g.day}, ${g.year}` : `${e.month_name_am} ${e.day}, ${e.year} E.C.`,
    };
  }
  return {
    primary: `${wd}, ${GREGORIAN_MONTHS[g.month - 1]} ${g.day}`,
    secondary: showSecondary ? `${e.month_name} ${e.day}, ${e.year} E.C. (${e.month_name_am})` : String(g.year),
  };
}

export function formatSecondaryRangeHeading(firstISO: string, lastISO: string, system: CalendarSystem): string {
  if (system === 'ethiopian') {
    const g1 = parseISO(firstISO);
    const g2 = parseISO(lastISO);
    if (g1.year === g2.year && g1.month === g2.month) {
      return `${GREGORIAN_MONTHS[g1.month - 1]} ${g1.year}`;
    }
    if (g1.year === g2.year) {
      return `${GREGORIAN_MONTHS_SHORT[g1.month - 1]} – ${GREGORIAN_MONTHS_SHORT[g2.month - 1]} ${g1.year}`;
    }
    return `${GREGORIAN_MONTHS_SHORT[g1.month - 1]} ${g1.year} – ${GREGORIAN_MONTHS_SHORT[g2.month - 1]} ${g2.year}`;
  }
  const e1 = fromISODate(firstISO);
  const e2 = fromISODate(lastISO);
  if (e1.year === e2.year && e1.month === e2.month) {
    return `${e1.month_name} ${e1.year} E.C.`;
  }
  if (e1.year === e2.year) {
    return `${e1.month_name} – ${e2.month_name} ${e1.year} E.C.`;
  }
  return `${e1.month_name} ${e1.year} – ${e2.month_name} ${e2.year} E.C.`;
}

export function getMonthGrid(
  anchorISO: string,
  calSystem: CalendarSystem,
  weekStartsOn: 0 | 1,
  todayISO: string = localTodayISO()
): MonthGrid {
  if (calSystem === 'ethiopian') {
    const anchorEth = fromISODate(anchorISO);
    const firstG = ethiopianToGregorian(anchorEth.year, anchorEth.month, 1);
    const firstISO = toISO(firstG.year, firstG.month, firstG.day);
    const monthDays = daysInEthiopianMonth(anchorEth.year, anchorEth.month);
    const lastISO = addDays(firstISO, monthDays - 1);

    const leadOffset = posMod(weekday(firstISO) - weekStartsOn, 7);
    const totalNeeded = leadOffset + monthDays;
    const totalCells = Math.ceil(totalNeeded / 7) * 7;
    const gridStartISO = addDays(firstISO, -leadOffset);
    const gridEndISO = addDays(gridStartISO, totalCells - 1);

    const weeks: CalendarCell[][] = [];
    for (let i = 0; i < totalCells; i += 7) {
      const row: CalendarCell[] = [];
      for (let j = 0; j < 7; j++) {
        const iso = addDays(gridStartISO, i + j);
        const g = parseISO(iso);
        const e = gregorianToEthiopian(g.year, g.month, g.day);
        const inMonth = e.year === anchorEth.year && e.month === anchorEth.month;
        row.push({
          iso,
          inMonth,
          primaryDay: e.day,
          primaryMonth: e.month,
          primaryYear: e.year,
          secondaryLabel: `${GREGORIAN_MONTHS_SHORT[g.month - 1]} ${g.day}`,
          isToday: iso === todayISO,
          weekday: e.weekday,
        });
      }
      weeks.push(row);
    }

    return {
      system: 'ethiopian',
      year: anchorEth.year,
      month: anchorEth.month,
      heading: `${ETH_MONTHS_EN[anchorEth.month - 1]} ${anchorEth.year}`,
      secondaryHeading: `${ETH_MONTHS_AM[anchorEth.month - 1]} · ${formatSecondaryRangeHeading(firstISO, lastISO, 'ethiopian')}`,
      rangeStartISO: gridStartISO,
      rangeEndISO: gridEndISO,
      weeks,
    };
  }

  // Gregorian month grid
  const anchorG = parseISO(anchorISO);
  const firstISO = toISO(anchorG.year, anchorG.month, 1);
  const monthDays = daysInGregorianMonth(anchorG.year, anchorG.month);
  const lastISO = toISO(anchorG.year, anchorG.month, monthDays);

  const leadOffset = posMod(weekday(firstISO) - weekStartsOn, 7);
  const totalNeeded = leadOffset + monthDays;
  const totalCells = Math.ceil(totalNeeded / 7) * 7;
  const gridStartISO = addDays(firstISO, -leadOffset);
  const gridEndISO = addDays(gridStartISO, totalCells - 1);

  const weeks: CalendarCell[][] = [];
  for (let i = 0; i < totalCells; i += 7) {
    const row: CalendarCell[] = [];
    for (let j = 0; j < 7; j++) {
      const iso = addDays(gridStartISO, i + j);
      const g = parseISO(iso);
      const e = gregorianToEthiopian(g.year, g.month, g.day);
      const inMonth = g.year === anchorG.year && g.month === anchorG.month;
      row.push({
        iso,
        inMonth,
        primaryDay: g.day,
        primaryMonth: g.month,
        primaryYear: g.year,
        secondaryLabel: `${ETH_MONTHS_SHORT[e.month - 1]} ${e.day}`,
        isToday: iso === todayISO,
        weekday: e.weekday,
      });
    }
    weeks.push(row);
  }

  return {
    system: 'gregorian',
    year: anchorG.year,
    month: anchorG.month,
    heading: `${GREGORIAN_MONTHS[anchorG.month - 1]} ${anchorG.year}`,
    secondaryHeading: formatSecondaryRangeHeading(firstISO, lastISO, 'gregorian'),
    rangeStartISO: gridStartISO,
    rangeEndISO: gridEndISO,
    weeks,
  };
}
