// Dates and times as the app shows them. A time is always shown in the
// organisation's time zone, which the API names, never the browser's
// (AC-57); Thai shows Buddhist-era years (AC-11), which Intl's Thai calendar
// does on its own. A month is written YYYY-MM, as the API takes it.

const monthPattern = /^(20\d\d)-(0[1-9]|1[0-2])$/;

// isMonth reports whether s is a month the API takes: YYYY-MM, 2000 to
// 2099.
export function isMonth(s: string): boolean {
  return monthPattern.test(s);
}

// partsOf returns month's year and month, from 1; month must be valid.
function partsOf(month: string): [number, number] {
  const m = monthPattern.exec(month);
  if (!m?.[1] || !m[2]) {
    throw new Error(`not a month: ${JSON.stringify(month)}`);
  }
  return [Number(m[1]), Number(m[2])];
}

// isTimeZone reports whether timeZone is a zone this browser can show times
// in, such as Asia/Bangkok.
export function isTimeZone(timeZone: string): boolean {
  if (timeZone === '') {
    return false;
  }
  try {
    new Intl.DateTimeFormat('en', { timeZone });
    return true;
  } catch {
    return false;
  }
}

// monthAt is the month it is at instant now in timeZone, YYYY-MM, or '' if
// the browser cannot read timeZone.
export function monthAt(now: Date, timeZone: string): string {
  if (!isTimeZone(timeZone)) {
    return '';
  }
  const parts = new Intl.DateTimeFormat('en', {
    year: 'numeric',
    month: 'numeric',
    calendar: 'gregory',
    numberingSystem: 'latn',
    timeZone,
  }).formatToParts(now);
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? '';
  return `${part('year')}-${part('month').padStart(2, '0')}`;
}

// addMonths is the month by months after month; by may be negative.
export function addMonths(month: string, by: number): string {
  const [y, m] = partsOf(month);
  const d = new Date(Date.UTC(y, m - 1 + by, 1));
  return `${String(d.getUTCFullYear())}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`;
}

// daysIn is how many days month has.
export function daysIn(month: string): number {
  const [y, m] = partsOf(month);
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

// dateOf is day day of month, YYYY-MM-DD.
export function dateOf(month: string, day: number): string {
  return `${month}-${String(day).padStart(2, '0')}`;
}

// formatMonth is month's name and year in language, such as พฤศจิกายน 2569.
export function formatMonth(month: string, language: string): string {
  const [y, m] = partsOf(month);
  return new Intl.DateTimeFormat(language, {
    year: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

// formatDate is a date, YYYY-MM-DD, with its weekday, in language, such as
// อา. 1 พ.ย. 2569. A date names a day, not an instant, so no zone moves it.
export function formatDate(date: string, language: string): string {
  const [y, m, d] = date.split('-').map(Number);
  return new Intl.DateTimeFormat(language, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, d ?? 1)));
}

// formatTime is the time of day of instant iso in timeZone, 24-hour HH:mm.
export function formatTime(iso: string, timeZone: string, language: string): string {
  return new Intl.DateTimeFormat(language, {
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
    timeZone,
  }).format(new Date(iso));
}

// formatInstant is instant iso's date and time in timeZone, in language.
export function formatInstant(iso: string, timeZone: string, language: string): string {
  return new Intl.DateTimeFormat(language, {
    dateStyle: 'medium',
    timeStyle: 'short',
    hourCycle: 'h23',
    timeZone,
  }).format(new Date(iso));
}

// dateAt is the date of instant iso in timeZone, YYYY-MM-DD, such as the
// day a night shift ends on at the hospital.
export function dateAt(iso: string, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en', {
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
    calendar: 'gregory',
    numberingSystem: 'latn',
    timeZone,
  }).formatToParts(new Date(iso));
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? '';
  return `${part('year')}-${part('month').padStart(2, '0')}-${part('day').padStart(2, '0')}`;
}

const datePattern = /^(20\d\d)-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/;

// isDate reports whether s is a date the API takes: YYYY-MM-DD, a day that
// exists, 2000 to 2099.
export function isDate(s: string): boolean {
  const m = datePattern.exec(s);
  return m !== null && Number(m[3]) <= daysIn(`${m[1] ?? ''}-${m[2] ?? ''}`);
}

// todayAt is the date it is at instant now in timeZone, YYYY-MM-DD, or ''
// if the browser cannot read timeZone.
export function todayAt(now: Date, timeZone: string): string {
  return isTimeZone(timeZone) ? dateAt(now.toISOString(), timeZone) : '';
}

// addDays is the date by days after date, YYYY-MM-DD; by may be negative.
export function addDays(date: string, by: number): string {
  const [y, m, d] = date.split('-').map(Number);
  return new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, (d ?? 1) + by)).toISOString().slice(0, 10);
}

// formatLongDate is a date, YYYY-MM-DD, written out with its weekday in
// language, such as วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569.
export function formatLongDate(date: string, language: string): string {
  const [y, m, d] = date.split('-').map(Number);
  return new Intl.DateTimeFormat(language, {
    dateStyle: 'full',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, d ?? 1)));
}
