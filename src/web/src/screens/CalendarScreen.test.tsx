import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, ward } from '../test/admin';
import { json } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { CalendarScreen } from './CalendarScreen';

// open serves what the calendar reads, with shifts as the person's own;
// requests records each request for them, with its query.
function open(...shifts: ReturnType<typeof vein>[]) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
  });
  return requests;
}

// openOnMars serves the calendar at an organisation whose time zone no
// browser can read; requests records each request for the person's shifts.
function openOnMars(...shifts: ReturnType<typeof vein>[]) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Mars/Olympus' }),
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Mars/Olympus', shifts });
    },
  });
  return requests;
}

// weekRows returns each week's days as the calendar shows them: the day's
// number and its badges, '' for a day of another month.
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

describe('AC-19 the calendar of the person’s month', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 shows each day with the badges of the person’s shifts', async () => {
    const requests = open(
      annMorning,
      annNight,
      vein('00000000-0000-4000-8000-000000000065', night, 2),
    );
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const rows = await weekRows();
    expect(rows).toHaveLength(5);
    expect(rows[0]).toEqual(['1', '2ชด', '3ด', '4', '5', '6', '7']);
    expect(rows[4]).toEqual(['29', '30', '', '', '', '', '']);
    expect(
      within(screen.getByRole('table'))
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']);
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-01&to=${month}-30`]);
  });

  it('AC-19 opens the vein list of a day the person taps', async () => {
    open(annMorning);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const day = await screen.findByRole('link', { name: 'Mon, Nov 2, 2026: ช' });
    expect(day).toHaveAttribute('href', `/shifts?date=${month}-02`);
    expect(screen.getByRole('link', { name: 'Tue, Nov 3, 2026: no shift' })).toHaveAttribute(
      'href',
      `/shifts?date=${month}-03`,
    );
  });

  it('AC-19 moves through months, keeping the month in the URL', async () => {
    const requests = open();
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    await weekRows();
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByRole('heading', { name: 'December 2026' })).toBeInTheDocument();
    expect(location()).toBe('/calendar?month=2026-12');
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
    await waitFor(async () => {
      expect((await weekRows())[0]).toEqual(['', '', '1', '2', '3', '4', '5']);
    });
    expect(requests).toContain('/api/v1/my-shifts?from=2026-12-01&to=2026-12-31');
  });
});

describe('AC-11 and AC-57 the month in the hospital’s calendar and zone', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-11 names the month and weekdays in Thai, with the Buddhist-era year', async () => {
    open(annMorning);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    expect(await screen.findByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
    expect(
      within(await screen.findByRole('table'))
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['อา.', 'จ.', 'อ.', 'พ.', 'พฤ.', 'ศ.', 'ส.']);
    expect(screen.getByRole('link', { name: 'จ. 2 พ.ย. 2569: ช' })).toBeInTheDocument();
  });

  it('AC-57 opens on the month, and marks the day, it is in the hospital’s zone', async () => {
    // 18:00 UTC on 31 October is 1 November in Bangkok, still 31 October
    // in the browser's New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18)));
    const requests = open();
    renderAt(<CalendarScreen />, '/calendar');
    expect(await screen.findByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'อา. 1 พ.ย. 2569: ไม่มีเวร' })).toHaveAttribute(
      'aria-current',
      'date',
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-01&to=${month}-30`]);
  });

  it('AC-57 says when the hospital’s time zone cannot be read and no month is given, instead of a blank page', async () => {
    setLanguage('en');
    const requests = openOnMars(annMorning);
    renderAt(<CalendarScreen />, '/calendar');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
    );
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it('AC-57 still shows a month the URL names when the hospital’s zone cannot be read, marking no day as today', async () => {
    setLanguage('en');
    const requests = openOnMars(annMorning);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const day = await screen.findByRole('link', { name: 'Mon, Nov 2, 2026: ช' });
    expect(day).toHaveAttribute('href', `/shifts?date=${month}-02`);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(
      within(screen.getByRole('table'))
        .getAllByRole('link')
        .filter((l) => l.hasAttribute('aria-current')),
    ).toEqual([]);
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-01&to=${month}-30`]);
  });
});
