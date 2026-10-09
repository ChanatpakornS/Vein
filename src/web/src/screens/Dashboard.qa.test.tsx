import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, units, ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { night } from '../test/roster';
import { serve, session } from '../test/session';
import { vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { HomeScreen } from './HomeScreen';

// QA acceptance tests for VEIN-060: the dashboard's next seven days at /.
// Each test fakes Date alone, at a fixed instant; the API is answered as it
// answers, only the shifts dated from..to, both included.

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

// open serves the dashboard with shifts as the person's own, filtered by
// date as the API does; requests records each my-shifts path and query.
function open(shifts: Vein[]) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      const from = u.searchParams.get('from') ?? '';
      const to = u.searchParams.get('to') ?? '';
      return json({
        timeZone: 'Asia/Bangkok',
        shifts: shifts.filter((s) => s.date >= from && s.date <= to),
      });
    },
  });
  return requests;
}

const mine = (from: string, to: string) => `/api/v1/my-shifts?from=${from}&to=${to}`;

// region is the dashboard's next-seven-days section, by its heading.
async function region(name: string): Promise<HTMLElement> {
  return screen.findByRole('region', { name });
}

// dates is the first line, the date, of each row of the section.
async function dates(section: HTMLElement): Promise<string[]> {
  const rows = await within(section).findAllByRole('listitem');
  return rows.map((li) => li.querySelector('a > span')?.textContent ?? '');
}

const id = (n: number) => `00000000-0000-4000-8000-0000000009${String(n).padStart(2, '0')}`;

function at(iso: string) {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(iso));
}

afterEach(() => {
  vi.useRealTimers();
});

describe('AC-18 QA: the seven-day window in the hospital’s zone', () => {
  browserZone('America/New_York');
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-18 includes day 0 and day 6, excludes day 7 and a night shift started yesterday', async () => {
    // 18:00 UTC on 1 November: 13:00 on the 1st in New York, 01:00 on the
    // 2nd in Bangkok.
    at('2026-11-01T18:00:00Z');
    const requests = open([
      on(id(1), night, '2026-11-01'),
      on(id(2), morning, '2026-11-02'),
      on(id(3), morning, '2026-11-08'),
      on(id(4), morning, '2026-11-09'),
    ]);
    renderAt(<HomeScreen />, '/');
    const section = await region('Your next 7 days');
    expect(await dates(section)).toEqual(['Mon, Nov 2, 2026', 'Sun, Nov 8, 2026']);
    expect(requests).toEqual([mine('2026-11-02', '2026-11-08')]);
  });

  it.each([
    ['one second before midnight in Bangkok', '2026-11-01T16:59:59Z', '2026-11-01', '2026-11-07'],
    ['at midnight in Bangkok', '2026-11-01T17:00:00Z', '2026-11-02', '2026-11-08'],
  ])('AC-18 counts today in Bangkok, %s', async (_, now, from, to) => {
    at(now);
    const requests = open([]);
    renderAt(<HomeScreen />, '/');
    await within(await region('Your next 7 days')).findByText(
      'You have no shift in the next 7 days.',
    );
    expect(requests).toEqual([mine(from, to)]);
  });

  it('AC-18 crosses a month boundary inside the window', async () => {
    at('2026-11-27T00:00:00Z');
    const requests = open([
      on(id(5), morning, '2026-11-26'),
      on(id(6), morning, '2026-11-27'),
      on(id(7), night, '2026-11-30'),
      on(id(8), morning, '2026-12-03'),
      on(id(9), morning, '2026-12-04'),
    ]);
    renderAt(<HomeScreen />, '/');
    const section = await region('Your next 7 days');
    expect(await dates(section)).toEqual([
      'Fri, Nov 27, 2026',
      'Mon, Nov 30, 2026',
      'Thu, Dec 3, 2026',
    ]);
    expect(requests).toEqual([mine('2026-11-27', '2026-12-03')]);
  });

  it('AC-18 links every row to its own shift, and the section to the calendar', async () => {
    at('2026-11-01T18:00:00Z');
    const shifts = [
      on(id(10), morning, '2026-11-02'),
      on(id(11), night, '2026-11-02'),
      on(id(12), morning, '2026-11-05'),
    ];
    open(shifts);
    renderAt(<HomeScreen />, '/');
    const section = await region('Your next 7 days');
    const rows = await within(section).findAllByRole('listitem');
    expect(rows.map((li) => within(li).getByRole('link').getAttribute('href'))).toEqual(
      shifts.map((s) => `/shifts/detail?id=${s.id}`),
    );
    expect(within(section).getByRole('link', { name: 'My calendar' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });

  it('AC-18 says there is no shift, shows no list, and still links to the calendar', async () => {
    at('2026-11-01T18:00:00Z');
    // Shifts outside the window only.
    open([on(id(13), night, '2026-11-01'), on(id(14), morning, '2026-11-09')]);
    renderAt(<HomeScreen />, '/');
    const section = await region('Your next 7 days');
    expect(
      await within(section).findByText('You have no shift in the next 7 days.'),
    ).toBeInTheDocument();
    expect(within(section).queryByRole('list')).not.toBeInTheDocument();
    expect(within(section).getByRole('link', { name: 'My calendar' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });
});

describe('AC-18 QA: a browser ahead of the hospital', () => {
  // Kiritimati is UTC+14: at 12:00 UTC on 1 November its day is the 2nd,
  // while Bangkok's is still the 1st.
  browserZone('Pacific/Kiritimati');

  it('AC-18 counts from the hospital’s today, not the browser’s', async () => {
    setLanguage('en');
    at('2026-11-01T12:00:00Z');
    const requests = open([on(id(15), morning, '2026-11-01'), on(id(16), morning, '2026-11-08')]);
    renderAt(<HomeScreen />, '/');
    const section = await region('Your next 7 days');
    expect(await dates(section)).toEqual(['Sun, Nov 1, 2026']);
    expect(requests).toEqual([mine('2026-11-01', '2026-11-07')]);
  });
});

describe('AC-11 QA: the next seven days in Thai', () => {
  browserZone('America/New_York');
  beforeEach(() => {
    setLanguage('th');
  });

  it('AC-18 AC-11 crosses the year in Buddhist-era dates', async () => {
    // 01:00 on 28 December in Bangkok, the 27th in New York.
    at('2026-12-27T18:00:00Z');
    const requests = open([
      on(id(17), morning, '2026-12-28'),
      on(id(18), night, '2026-12-31'),
      on(id(19), morning, '2027-01-03'),
      on(id(20), morning, '2027-01-04'),
    ]);
    renderAt(<HomeScreen />, '/');
    const section = await region('เวร 7 วันข้างหน้า');
    expect(await dates(section)).toEqual([
      'จ. 28 ธ.ค. 2569',
      'พฤ. 31 ธ.ค. 2569',
      'อา. 3 ม.ค. 2570',
    ]);
    expect(requests).toEqual([mine('2026-12-28', '2027-01-03')]);
    const rows = within(section).getAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('08:00–16:00');
    expect(rows[0]).toHaveTextContent('ตามตารางเวร');
    expect(rows[0]).toHaveTextContent('Ward 5 · Ann');
    expect(rows[1]).toHaveTextContent('20:00–08:00');
    expect(within(section).getByRole('link', { name: 'ปฏิทินเวรของฉัน' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });

  it('AC-18 AC-11 says in Thai that there is no shift', async () => {
    at('2026-11-01T18:00:00Z');
    open([]);
    renderAt(<HomeScreen />, '/');
    const section = await region('เวร 7 วันข้างหน้า');
    expect(await within(section).findByText('คุณไม่มีเวรใน 7 วันข้างหน้า')).toBeInTheDocument();
    expect(within(section).getByRole('link', { name: 'ปฏิทินเวรของฉัน' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });
});
