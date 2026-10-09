import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { medicine, morning, units, ward } from '../test/admin';
import { json, type Reply } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { ann, me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { browserZone } from '../test/zone';
import { RosterScreen } from './RosterScreen';

// QA acceptance tests for VEIN-048. Every date below is plain data that the
// screen is given; the one test that needs "now" fakes Date alone, at a
// fixed instant, so nothing here goes out of date or waits on render speed.

function open(
  replies: Record<string, Reply>,
  who = session({ units: [ward.id] }),
  timeZone = 'Asia/Bangkok',
) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone }),
    'GET /api/v1/session': () => json(who),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...replies,
  });
}

const id = (n: number) => `00000000-0000-4000-8000-0000000001${String(n).padStart(2, '0')}`;

describe('AC-57 QA: the browser ahead of the organisation', () => {
  // Auckland is ahead of Bangkok: a month there turns before it does in
  // Bangkok.
  browserZone('Pacific/Auckland');

  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-57 opens the month it still is at the hospital when the browser has already turned the month', async () => {
    // 12:00 UTC on 31 October: 19:00 on 31 October in Bangkok, 01:00 on
    // 1 November in Auckland.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 12)));
    expect(new Date().getDate()).toBe(1); // the browser's own calendar
    setLanguage('th');
    const seen = open({
      [`GET ${rosterPath('2026-10')}`]: () => json(roster({ month: '2026-10', shifts: [] })),
    });
    renderAt(<RosterScreen />, '/roster');
    expect(await screen.findByRole('heading', { name: 'ตุลาคม 2569' })).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath('2026-10'));
    });
    expect(seen.map((r) => r.path)).not.toContain(rosterPath('2026-11'));
  });

  it('AC-57 shows when a roster was published on the hospital’s date, not the browser’s', async () => {
    // 23:30 on 20 October in Bangkok is already 05:30 on 21 October in
    // Auckland.
    setLanguage('th');
    open({
      [`GET ${rosterPath()}`]: () => json(roster({ publishedAt: '2026-10-20T23:30:00+07:00' })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText('ประกาศเมื่อ 20 ต.ค. 2569 23:30')).toBeInTheDocument();
  });

  it('AC-57 shows a shift’s times in the hospital’s zone, in English too', async () => {
    setLanguage('en');
    open({
      [`GET ${rosterPath()}`]: () =>
        json(roster({ shifts: [shift(id(1), me.id, morning, 5), shift(id(2), me.id, night, 6)] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    const items = within(mine)
      .getAllByRole('listitem')
      .map((li) => li.textContent);
    expect(items).toHaveLength(2);
    expect(items[0]).toBe('Thu, Nov 5, 2026 · ช Morning · 08:00–16:00');
    expect(items[1]).toBe('Fri, Nov 6, 2026 · ด Night · 20:00–08:00');
  });
});

describe('AC-57 QA: shifts that cross midnight and Buddhist-era years', () => {
  browserZone('America/New_York');

  it('AC-57 puts a night that crosses into the next month in its start day’s column only', async () => {
    setLanguage('en');
    open({
      [`GET ${rosterPath()}`]: () =>
        json(roster({ shifts: [shift(id(3), me.id, night, 30), shift(id(4), ann.id, night, 1)] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const grid = await screen.findByRole('region', { name: 'The unit’s month' });
    const rows = within(grid).getAllByRole('row');
    expect(within(rows[0] as HTMLElement).getAllByRole('columnheader')).toHaveLength(31); // 30 days
    const mine = within(rows[1] as HTMLElement)
      .getAllByRole('cell')
      .map((c) => c.textContent);
    expect(mine).toHaveLength(30);
    expect(mine[29]).toBe('ด');
    expect(mine.filter((c) => c !== '')).toEqual(['ด']);
    const anns = within(rows[2] as HTMLElement)
      .getAllByRole('cell')
      .map((c) => c.textContent);
    expect(anns[0]).toBe('ด');
    expect(anns[1]).toBe(''); // the night ends on the 2nd, but sits on the 1st
    expect(screen.getByRole('list')).toHaveTextContent('Mon, Nov 30, 2026 · ด Night · 20:00–08:00');
  });

  it('AC-57 moves from December to January in Buddhist-era years, keeping the unit in the URL', async () => {
    setLanguage('th');
    const empty = (m: string) => () => json(roster({ month: m, people: [], shifts: [] }));
    const seen = open(
      {
        [`GET ${rosterPath('2026-12', medicine.id)}`]: empty('2026-12'),
        [`GET ${rosterPath('2027-01', medicine.id)}`]: empty('2027-01'),
      },
      session({
        units: [ward.id],
        grants: [{ unitId: medicine.id, permissions: ['roster.view'] }],
      }),
    );
    renderAt(<RosterScreen />, `/roster?unit=${medicine.id}&month=2026-12`);
    expect(await screen.findByRole('heading', { name: 'ธันวาคม 2569' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'เดือนถัดไป' }));
    expect(await screen.findByRole('heading', { name: 'มกราคม 2570' })).toBeInTheDocument();
    expect(location()).toBe(`/roster?unit=${medicine.id}&month=2027-01`);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath('2027-01', medicine.id));
    });
    expect(screen.getByLabelText('หน่วยงาน')).toHaveValue(medicine.id);
    expect(router.push).not.toHaveBeenCalled();
  });
});

describe('AC-14 QA: who sees which roster', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 shows a Roster Manager the Draft’s shifts in the grid and in their own list', async () => {
    const draft = roster({ status: 'draft', canManage: true });
    delete draft.publishedAt;
    open({ [`GET ${rosterPath()}`]: () => json(draft) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText('Draft: only Roster Managers see it until it is published.'),
    ).toBeInTheDocument();
    expect(screen.queryByText(/^Published/)).not.toBeInTheDocument();
    expect(screen.getByRole('list')).toHaveTextContent('Sun, Nov 1, 2026 · ด Night · 20:00–08:00');
    const grid = screen.getByRole('region', { name: 'The unit’s month' });
    expect(within(grid).getAllByRole('row')).toHaveLength(3);
  });

  it('AC-14 tells a Roster Manager with no roster yet how to start one, and a member that it is not published', async () => {
    open({
      [`GET ${rosterPath()}`]: () =>
        json(roster({ status: 'none', canManage: true, people: [], shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText(
        'This month has no roster yet. Import one, or add shifts one by one.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('This month’s roster is not published yet.')).not.toBeInTheDocument();
  });

  it('AC-14 shows a member a published roster with no shift of theirs: the grid, and no list of their own', async () => {
    open({
      [`GET ${rosterPath()}`]: () => json(roster({ shifts: [shift(id(5), ann.id, morning, 3)] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const grid = await screen.findByRole('region', { name: 'The unit’s month' });
    expect(screen.getByText('Published Oct 20, 2026, 10:00.')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'My shifts' })).not.toBeInTheDocument();
    const anns = within(within(grid).getAllByRole('row')[2] as HTMLElement).getAllByRole('cell');
    expect(anns[2]).toHaveTextContent('ช');
  });

  it('AC-14 opens on a month the URL names wrongly at the hospital’s current month', async () => {
    // A malformed month is not sent to the API. 18:00 UTC on 31 October is
    // 1 November in Bangkok.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18)));
    try {
      const seen = open({ [`GET ${rosterPath('2026-11')}`]: () => json(roster()) });
      renderAt(<RosterScreen />, '/roster?month=2026-13');
      expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
      await waitFor(() => {
        expect(seen.map((r) => r.path)).toContain(rosterPath('2026-11'));
      });
      expect(seen.some((r) => r.path.endsWith('/2026-13'))).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });
});
