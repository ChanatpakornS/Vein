import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, ward } from '../test/admin';
import { json } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { night } from '../test/roster';
import { serve, session } from '../test/session';
import { vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { CalendarScreen } from './CalendarScreen';

// QA acceptance tests for VEIN-059: the calendar at /calendar?month=.
// Every month is plain data; the tests that need "now" fake Date alone, at
// a fixed instant.

type Vein = ReturnType<typeof vein>;

// on is a shift of type on date, YYYY-MM-DD, at Bangkok's offset.
function on(
  id: string,
  type: { id?: string; start: string; lengthMinutes: number },
  date: string,
): Vein {
  const startsAt = `${date}T${type.start}:00+07:00`;
  const end = new Date(new Date(startsAt).getTime() + type.lengthMinutes * 60_000 + 7 * 3_600_000);
  return vein(id, type, 1, undefined, {
    date,
    startsAt,
    endsAt: `${end.toISOString().slice(0, 19)}+07:00`,
  });
}

// open serves the calendar at an organisation in timeZone; the person's
// shifts are answered as the API does, only those dated from..to. requests
// records each my-shifts request's path and query.
function open(shifts: Vein[] = [], timeZone = 'Asia/Bangkok') {
  const requests: string[] = [];
  serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone }),
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      const from = u.searchParams.get('from') ?? '';
      const to = u.searchParams.get('to') ?? '';
      return json({ timeZone, shifts: shifts.filter((s) => s.date >= from && s.date <= to) });
    },
  });
  return requests;
}

const mine = (m: string, last: number) => `/api/v1/my-shifts?from=${m}-01&to=${m}-${String(last)}`;

async function weekRows(): Promise<string[][]> {
  const table = await screen.findByRole('table');
  return within(table)
    .getAllByRole('row')
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole('cell')
        .map((c) => c.textContent),
    );
}

// expected is the grid of a month of days days whose first day falls lead
// days after Sunday.
function expected(lead: number, days: number): string[][] {
  const cells = [
    ...Array<string>(lead).fill(''),
    ...Array.from({ length: days }, (_, i) => String(i + 1)),
  ];
  while (cells.length % 7) cells.push('');
  return Array.from({ length: cells.length / 7 }, (_, w) => cells.slice(w * 7, w * 7 + 7));
}

describe('AC-19 QA: the month grid from Sunday', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  // month, weekday of its first day from Sunday, days, weeks.
  it.each([
    ['2026-11', 'Sun', 0, 30, 5],
    ['2026-06', 'Mon', 1, 30, 5],
    ['2026-09', 'Tue', 2, 30, 5],
    ['2026-04', 'Wed', 3, 30, 5],
    ['2026-10', 'Thu', 4, 31, 5],
    ['2026-05', 'Fri', 5, 31, 6],
    ['2026-08', 'Sat', 6, 31, 6],
    ['2026-02', 'Sun', 0, 28, 4],
    ['2027-02', 'Mon', 1, 28, 5],
    ['2028-02', 'Tue', 2, 29, 5],
    ['2000-02', 'Tue', 2, 29, 5],
    ['2025-11', 'Sat', 6, 30, 6],
  ] as const)(
    'AC-19 %s starts on %s under Sunday’s column, with %i days in %i weeks',
    async (m, dow, lead, days, weeks) => {
      const requests = open();
      renderAt(<CalendarScreen />, `/calendar?month=${m}`);
      const rows = await weekRows();
      expect(rows).toEqual(expected(lead, days));
      expect(rows).toHaveLength(weeks);
      const table = screen.getByRole('table');
      expect(within(table).getAllByRole('columnheader')[0]).toHaveTextContent('Sun');
      // Every day sits in the column of its own weekday, as its label reads it.
      const headers = within(table)
        .getAllByRole('columnheader')
        .map((h) => h.textContent);
      const links = within(table).getAllByRole('link');
      expect(links).toHaveLength(days);
      expect(links[0]?.getAttribute('aria-label')?.startsWith(`${dow},`)).toBe(true);
      for (const link of links) {
        const col = (link.closest('td') as HTMLTableCellElement).cellIndex;
        expect(link.getAttribute('aria-label')?.split(',')[0]).toBe(headers[col]);
      }
      expect(requests).toEqual([mine(m, days)]);
    },
  );
});

describe('AC-19 QA: each day’s badges and its link', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 shows every shift of a day, and a night shift on its start day only', async () => {
    open([
      on('00000000-0000-4000-8000-000000000071', morning, '2026-11-10'),
      on('00000000-0000-4000-8000-000000000072', night, '2026-11-10'),
      on('00000000-0000-4000-8000-000000000073', night, '2026-11-30'),
    ]);
    renderAt(<CalendarScreen />, '/calendar?month=2026-11');
    const rows = await weekRows();
    expect(rows[1]).toEqual(['8', '9', '10ชด', '11', '12', '13', '14']);
    expect(rows[4]).toEqual(['29', '30ด', '', '', '', '', '']);
    expect(screen.getByRole('link', { name: 'Tue, Nov 10, 2026: ช ด' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Wed, Nov 11, 2026: no shift' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Mon, Nov 30, 2026: ด' })).toBeInTheDocument();
  });

  it('AC-19 a night shift crossing into the next month stays on its start day', async () => {
    open([on('00000000-0000-4000-8000-000000000073', night, '2026-11-30')]);
    renderAt(<CalendarScreen />, '/calendar?month=2026-12');
    expect(
      await screen.findByRole('link', { name: 'Tue, Dec 1, 2026: no shift' }),
    ).toBeInTheDocument();
    expect((await weekRows()).flat().join('')).not.toContain('ด');
  });

  it('AC-19 shows the badge of 29 February in a leap year', async () => {
    open([on('00000000-0000-4000-8000-000000000074', morning, '2028-02-29')]);
    renderAt(<CalendarScreen />, '/calendar?month=2028-02');
    expect(await screen.findByRole('link', { name: 'Tue, Feb 29, 2028: ช' })).toHaveAttribute(
      'href',
      '/shifts?date=2028-02-29',
    );
  });

  it('AC-19 links every day of the month to that day’s vein list, and no blank cell', async () => {
    open();
    renderAt(<CalendarScreen />, '/calendar?month=2026-08');
    await weekRows();
    const links = within(screen.getByRole('table')).getAllByRole('link');
    expect(links.map((l) => l.getAttribute('href'))).toEqual(
      Array.from(
        { length: 31 },
        (_, i) => `/shifts?date=2026-08-${String(i + 1).padStart(2, '0')}`,
      ),
    );
  });
});

describe('AC-19 QA: moving months', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 Previous month crosses into the year before and replaces the URL', async () => {
    const requests = open();
    renderAt(<CalendarScreen />, '/calendar?month=2026-01');
    await weekRows();
    await userEvent.click(screen.getByRole('button', { name: 'Previous month' }));
    expect(await screen.findByRole('heading', { name: 'December 2025' })).toBeInTheDocument();
    expect(location()).toBe('/calendar?month=2025-12');
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
    await waitFor(() => {
      expect(requests).toEqual([mine('2026-01', 31), mine('2025-12', 31)]);
    });
  });

  it('AC-19 Next month crosses into the year after, and back again', async () => {
    const requests = open();
    renderAt(<CalendarScreen />, '/calendar?month=2026-12');
    await weekRows();
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByRole('heading', { name: 'January 2027' })).toBeInTheDocument();
    expect(location()).toBe('/calendar?month=2027-01');
    await waitFor(async () => {
      expect((await weekRows())[0]).toEqual(['', '', '', '', '', '1', '2']);
    });
    await userEvent.click(screen.getByRole('button', { name: 'Previous month' }));
    expect(await screen.findByRole('heading', { name: 'December 2026' })).toBeInTheDocument();
    expect(location()).toBe('/calendar?month=2026-12');
    expect(requests.slice(0, 2)).toEqual([mine('2026-12', 31), mine('2027-01', 31)]);
  });

  it('AC-19 offers no month outside the range the API takes', async () => {
    open();
    renderAt(<CalendarScreen />, '/calendar?month=2000-01');
    await weekRows();
    expect(screen.getByRole('button', { name: 'Previous month' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Next month' })).toBeEnabled();
  });

  it('AC-19 makes one my-shifts call for the month, for the first to the last day', async () => {
    const requests = open([on('00000000-0000-4000-8000-000000000071', morning, '2026-11-10')]);
    renderAt(<CalendarScreen />, '/calendar?month=2026-11');
    await screen.findByRole('link', { name: 'Tue, Nov 10, 2026: ช' });
    // Let anything further settle before counting.
    await new Promise((r) => setTimeout(r, 50));
    expect(requests).toEqual([mine('2026-11', 30)]);
  });
});

describe('AC-57 QA: the default month and today in the organisation’s zone', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  describe('with the browser in New York', () => {
    browserZone('America/New_York');

    it.each(['2026-13', '2026-00', '2026-1', 'November', '1999-12', '2100-01', '2026-11-01', ''])(
      'AC-57 an invalid month (%j) falls back to the month in the organisation’s zone',
      async (bad) => {
        // 18:00 UTC on 31 October is 1 November in Bangkok, 31 October in New York.
        vi.useFakeTimers({ toFake: ['Date'] });
        vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18)));
        setLanguage('en');
        const requests = open();
        renderAt(<CalendarScreen />, `/calendar?month=${encodeURIComponent(bad)}`);
        expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
        expect(
          await screen.findByRole('link', { name: 'Sun, Nov 1, 2026: no shift' }),
        ).toHaveAttribute('aria-current', 'date');
        expect(requests).toEqual([mine('2026-11', 30)]);
      },
    );

    it('AC-57 marks exactly one day as today, and none in another month', async () => {
      vi.useFakeTimers({ toFake: ['Date'] });
      vi.setSystemTime(new Date(Date.UTC(2026, 10, 9, 20)));
      setLanguage('en');
      open();
      const { unmount } = renderAt(<CalendarScreen />, '/calendar?month=2026-11');
      await weekRows();
      const current = within(screen.getByRole('table'))
        .getAllByRole('link')
        .filter((l) => l.hasAttribute('aria-current'));
      // 20:00 UTC on 9 November is 10 November in Bangkok.
      expect(current.map((l) => l.getAttribute('aria-label'))).toEqual([
        'Tue, Nov 10, 2026: no shift',
      ]);
      expect(current[0]).toHaveAttribute('aria-current', 'date');
      unmount();
      open();
      renderAt(<CalendarScreen />, '/calendar?month=2026-12');
      await weekRows();
      expect(
        within(screen.getByRole('table'))
          .getAllByRole('link')
          .filter((l) => l.hasAttribute('aria-current')),
      ).toEqual([]);
    });
  });

  describe('with the browser a day ahead of the organisation', () => {
    browserZone('Pacific/Kiritimati');

    it('AC-57 opens on the organisation’s month, not the browser’s', async () => {
      // 12:00 UTC on 30 November is 19:00 that day in Bangkok, 1 December in Kiritimati.
      vi.useFakeTimers({ toFake: ['Date'] });
      vi.setSystemTime(new Date(Date.UTC(2026, 10, 30, 12)));
      setLanguage('en');
      const requests = open();
      renderAt(<CalendarScreen />, '/calendar');
      expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
      expect(
        await screen.findByRole('link', { name: 'Mon, Nov 30, 2026: no shift' }),
      ).toHaveAttribute('aria-current', 'date');
      expect(requests).toEqual([mine('2026-11', 30)]);
    });
  });

  describe('with an organisation outside Bangkok', () => {
    browserZone('Asia/Bangkok');

    it('AC-57 uses the organisation’s zone, Honolulu, for the month and today', async () => {
      // 05:00 UTC on 1 December is 19:00 on 30 November in Honolulu.
      vi.useFakeTimers({ toFake: ['Date'] });
      vi.setSystemTime(new Date(Date.UTC(2026, 11, 1, 5)));
      setLanguage('en');
      const requests = open([], 'Pacific/Honolulu');
      renderAt(<CalendarScreen />, '/calendar');
      expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
      expect(
        await screen.findByRole('link', { name: 'Mon, Nov 30, 2026: no shift' }),
      ).toHaveAttribute('aria-current', 'date');
      expect(requests).toEqual([mine('2026-11', 30)]);
    });
  });
});

describe('AC-11 QA: the calendar in Thai', () => {
  it('AC-11 names a leap February and its days with the Buddhist-era year', async () => {
    setLanguage('th');
    open([on('00000000-0000-4000-8000-000000000074', morning, '2028-02-29')]);
    renderAt(<CalendarScreen />, '/calendar?month=2028-02');
    expect(await screen.findByRole('heading', { name: 'กุมภาพันธ์ 2571' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'อ. 29 ก.พ. 2571: ช' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'เดือนก่อน' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'เดือนถัดไป' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('ปฏิทินเวรของฉัน');
  });
});
