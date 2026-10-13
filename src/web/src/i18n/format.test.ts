import { browserZone } from '../test/zone';
import {
  addDays,
  addMonths,
  dateAt,
  dateOf,
  daysIn,
  formatDate,
  formatInstant,
  formatLongDate,
  formatMonth,
  formatTime,
  isDate,
  isMonth,
  isTimeZone,
  monthAt,
  todayAt,
} from './format';

// The dates below are plain data: nothing here reads the clock.

describe('AC-57 times in the organisation’s time zone', () => {
  // The browser is in New York, where no organisation of these tests is.
  browserZone('America/New_York');

  // One instant: 20:00 in Bangkok is 22:00 in Tokyo and 13:00 in London.
  const instant = '2026-11-30T20:00:00+07:00';

  it.each([
    ['Asia/Bangkok', '20:00'],
    ['Asia/Tokyo', '22:00'],
    ['Europe/London', '13:00'],
  ])('shows an instant in %s as %s, whatever the browser’s zone', (zone, want) => {
    expect(new Date(instant).getHours()).toBe(8); // the browser's own clock
    expect(formatTime(instant, zone, 'en')).toBe(want);
    expect(formatTime(instant, zone, 'th')).toBe(want);
  });

  it('a night shift that crosses midnight ends on the next day', () => {
    expect(formatInstant('2026-12-01T08:00:00+07:00', 'Asia/Bangkok', 'en')).toBe(
      'Dec 1, 2026, 08:00',
    );
  });

  it('takes an instant’s date from the organisation’s zone', () => {
    // 08:00 on 1 December in Bangkok is still 30 November in New York.
    expect(dateAt('2026-12-01T08:00:00+07:00', 'Asia/Bangkok')).toBe('2026-12-01');
    expect(dateAt('2026-12-01T08:00:00+07:00', 'America/New_York')).toBe('2026-11-30');
  });

  it('takes the month from the organisation’s zone at a month’s turn', () => {
    // 18:00 UTC on 31 October is 1 November in Bangkok, and still October
    // in London and in the browser's New York.
    const turn = new Date(Date.UTC(2026, 9, 31, 18));
    expect(monthAt(turn, 'Asia/Bangkok')).toBe('2026-11');
    expect(monthAt(turn, 'Europe/London')).toBe('2026-10');
  });

  it('takes the year from the organisation’s zone at a year’s turn', () => {
    // 18:00 UTC on 31 December is 1 January in Bangkok, and still December
    // in the browser's New York.
    const turn = new Date(Date.UTC(2026, 11, 31, 18));
    expect(monthAt(turn, 'Asia/Bangkok')).toBe('2027-01');
    expect(monthAt(turn, 'America/New_York')).toBe('2026-12');
  });

  it('knows no month in a zone it cannot read, rather than failing', () => {
    expect(isTimeZone('Asia/Bangkok')).toBe(true);
    expect(isTimeZone('Mars/Olympus')).toBe(false);
    expect(isTimeZone('')).toBe(false);
    expect(monthAt(new Date(Date.UTC(2026, 9, 31, 18)), 'Mars/Olympus')).toBe('');
  });
});

describe('AC-11 months and dates in Thai and English', () => {
  it('shows Buddhist-era years in Thai', () => {
    expect(formatMonth('2026-11', 'th')).toBe('พฤศจิกายน 2569');
    expect(formatMonth('2026-11', 'en')).toBe('November 2026');
    expect(formatDate('2026-11-01', 'th')).toBe('อา. 1 พ.ย. 2569');
    expect(formatDate('2026-11-01', 'en')).toBe('Sun, Nov 1, 2026');
    expect(formatInstant('2026-12-01T08:00:00+07:00', 'Asia/Bangkok', 'th')).toBe(
      '1 ธ.ค. 2569 08:00',
    );
  });

  it('counts months and their days', () => {
    expect(addMonths('2026-12', 1)).toBe('2027-01');
    expect(addMonths('2026-01', -1)).toBe('2025-12');
    expect(daysIn('2028-02')).toBe(29);
    expect(daysIn('2026-11')).toBe(30);
    expect(dateOf('2026-11', 3)).toBe('2026-11-03');
    expect(['2026-11', '2026-13', '1999-12', '2026-1', ''].map(isMonth)).toEqual([
      true,
      false,
      false,
      false,
      false,
    ]);
  });
});

describe('AC-11 and AC-57 days', () => {
  it('AC-11 writes a day out in Thai with its Buddhist-era year', () => {
    expect(formatLongDate('2026-11-02', 'th')).toBe('วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569');
    expect(formatLongDate('2026-11-02', 'en')).toBe('Monday, November 2, 2026');
  });

  it('counts days across a month’s and a year’s turn', () => {
    expect(addDays('2026-11-30', 1)).toBe('2026-12-01');
    expect(addDays('2027-01-01', -1)).toBe('2026-12-31');
    expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
    expect(
      ['2028-02-29', '2026-02-29', '2026-11-31', '1999-12-31', '2026-11-1'].map(isDate),
    ).toEqual([true, false, false, false, false]);
  });

  it('AC-57 takes today from the organisation’s zone', () => {
    // 18:00 UTC on 1 November is 2 November in Bangkok.
    const at = new Date(Date.UTC(2026, 10, 1, 18));
    expect(todayAt(at, 'Asia/Bangkok')).toBe('2026-11-02');
    expect(todayAt(at, 'America/New_York')).toBe('2026-11-01');
    expect(todayAt(at, 'Mars/Olympus')).toBe('');
  });
});
