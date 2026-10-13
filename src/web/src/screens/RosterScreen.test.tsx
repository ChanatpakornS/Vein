import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { medicine, morning, root, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { browserZone } from '../test/zone';
import { RosterScreen } from './RosterScreen';

// open serves the roster screen's data, for a hospital in timeZone with the
// person a member of Ward 5, and the given replies.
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

describe('AC-14 the roster of a unit', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 shows a member their shifts with their times, then the unit’s month', async () => {
    open({ [`GET ${rosterPath()}`]: () => json(roster()) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    expect(
      within(mine)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['Sun, Nov 1, 2026 · ด Night · 20:00–08:00']);
    expect(screen.getByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
    expect(screen.getByText('Published Oct 20, 2026, 10:00.')).toBeInTheDocument();
    const grid = screen.getByRole('region', { name: 'The unit’s month' });
    expect(grid).toHaveAttribute('tabindex', '0'); // it scrolls by keyboard too
    const rows = within(grid).getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(within(rows[0] as HTMLElement).getAllByRole('columnheader')).toHaveLength(31);
    expect(within(rows[1] as HTMLElement).getByRole('rowheader')).toHaveTextContent(me.name);
    expect(within(rows[1] as HTMLElement).getAllByRole('cell')[0]).toHaveTextContent('ด');
    expect(within(rows[2] as HTMLElement).getByRole('rowheader')).toHaveTextContent('Ann');
    expect(within(rows[2] as HTMLElement).getAllByRole('cell')[1]).toHaveTextContent('ช');
  });

  it('AC-14 says when the month’s roster is not published yet', async () => {
    open({
      [`GET ${rosterPath()}`]: () => json(roster({ status: 'none', people: [], shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText('This month’s roster is not published yet.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
  });

  it('AC-14 tells a Roster Manager a Draft is theirs alone until it is published', async () => {
    open({
      [`GET ${rosterPath()}`]: () => json(roster({ status: 'draft', canManage: true })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText('Draft: only Roster Managers see it until it is published.'),
    ).toBeInTheDocument();
  });

  it('AC-14 offers the units whose rosters the person sees, and keeps the pick in the URL', async () => {
    const seen = open(
      {
        [`GET ${rosterPath()}`]: () => json(roster()),
        [`GET ${rosterPath(month, medicine.id)}`]: () =>
          json(roster({ unitId: medicine.id, people: [], shifts: [] })),
      },
      session({
        units: [ward.id],
        grants: [{ unitId: medicine.id, permissions: ['roster.view'] }],
      }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const pick = await screen.findByLabelText('Unit');
    expect(
      within(pick)
        .getAllByRole('option')
        .map((o) => o.getAttribute('value')),
    ).toEqual([medicine.id, ward.id]);
    expect(within(pick).queryByRole('option', { name: root.name })).not.toBeInTheDocument();
    expect(pick).toHaveValue(ward.id); // the home unit first
    await userEvent.selectOptions(pick, medicine.id);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath(month, medicine.id));
    });
    expect(location()).toBe(`/roster?month=${month}&unit=${medicine.id}`);
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
  });

  it('AC-14 tells a person in no unit that there is no roster to show', async () => {
    const seen = open({}, session({ units: [] }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText(
        'You are not a member of any unit yet, so there is no roster to show.',
      ),
    ).toBeInTheDocument();
    expect(seen.map((r) => r.path)).not.toContain(rosterPath());
  });

  it('AC-14 opens the unit a link names, at the month it names', async () => {
    const seen = open(
      {
        [`GET ${rosterPath('2027-02', medicine.id)}`]: () =>
          json(roster({ unitId: medicine.id, month: '2027-02', people: [], shifts: [] })),
      },
      session({
        units: [ward.id],
        grants: [{ unitId: medicine.id, permissions: ['roster.view'] }],
      }),
    );
    renderAt(<RosterScreen />, `/roster?unit=${medicine.id}&month=2027-02`);
    expect(await screen.findByRole('heading', { name: 'February 2027' })).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath('2027-02', medicine.id));
    });
  });
});

// held is a reply that waits until its release is called, so a test can see
// the screen while the request is still on its way.
function held(reply: Reply): { reply: Reply; release: () => void } {
  let release = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  return {
    reply: async (request) => {
      await gate;
      return reply(request);
    },
    release,
  };
}

describe('AC-14 what the roster screen waits for, and what it refuses', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 asks for no roster until the units arrive, and opens the person’s own unit when a link names one they cannot see', async () => {
    const unitList = held(() => json(units));
    const seen = open({
      'GET /api/v1/units': unitList.reply,
      [`GET ${rosterPath()}`]: () => json(roster()),
    });
    renderAt(<RosterScreen />, `/roster?unit=${medicine.id}&month=${month}`);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain('/api/v1/units');
    });
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(seen.some((r) => r.path.includes('/rosters/'))).toBe(false);
    unitList.release();
    expect(await screen.findByRole('region', { name: 'The unit’s month' })).toBeInTheDocument();
    expect(seen.map((r) => r.path)).toContain(rosterPath());
    expect(seen.map((r) => r.path)).not.toContain(rosterPath(month, medicine.id));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-14 says why when the units cannot be loaded, and asks for no roster', async () => {
    const seen = open({ 'GET /api/v1/units': () => apiError(403, 'forbidden') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(seen.some((r) => r.path.includes('/rosters/'))).toBe(false);
  });

  it('AC-14 says why when the session cannot be loaded', async () => {
    const seen = open({ 'GET /api/v1/session': () => apiError(403, 'forbidden') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(seen.some((r) => r.path.includes('/rosters/'))).toBe(false);
  });

  it('AC-14 waits for the shift types before it shows any code', async () => {
    const types = held(() => json([morning, night]));
    const seen = open({
      'GET /api/v1/shift-types': types.reply,
      [`GET ${rosterPath()}`]: () => json(roster()),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath());
    });
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
    expect(screen.queryByText(/\?/)).not.toBeInTheDocument();
    types.release();
    const grid = await screen.findByRole('region', { name: 'The unit’s month' });
    expect(
      within(within(grid).getAllByRole('row')[1] as HTMLElement).getAllByRole('cell')[0],
    ).toHaveTextContent('ด');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it.each([
    ['2099-12', 'Next month', 'Previous month'],
    ['2000-01', 'Previous month', 'Next month'],
  ])(
    'AC-14 at %s stops the %s button, as the API takes months from 2000 to 2099',
    async (m, stopped, other) => {
      open({ [`GET ${rosterPath(m)}`]: () => json(roster({ month: m, people: [], shifts: [] })) });
      renderAt(<RosterScreen />, `/roster?month=${m}`);
      expect(await screen.findByRole('button', { name: stopped })).toBeDisabled();
      expect(screen.getByRole('button', { name: other })).toBeEnabled();
    },
  );

  it('AC-14 names the grid’s table by its unit and month, for a screen reader', async () => {
    open({ [`GET ${rosterPath()}`]: () => json(roster()) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByRole('table', { name: 'Roster of Ward 5, November 2026' }),
    ).toBeInTheDocument();
  });
});

describe('AC-57 roster times in the organisation’s time zone', () => {
  // The browser is in New York, where no hospital of these tests is.
  browserZone('America/New_York');

  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-57 opens the month it is now at the hospital, not in the browser, and moves a month at a time', async () => {
    // 18:00 UTC on 31 October is already 1 November in Bangkok, and still
    // 31 October in the browser's New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18)));
    setLanguage('en');
    const seen = open({
      [`GET ${rosterPath('2026-11')}`]: () => json(roster({ month: '2026-11', shifts: [] })),
      [`GET ${rosterPath('2026-12')}`]: () => json(roster({ month: '2026-12', shifts: [] })),
      [`GET ${rosterPath('2026-10')}`]: () => json(roster({ month: '2026-10', shifts: [] })),
    });
    renderAt(<RosterScreen />, '/roster');
    expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByRole('heading', { name: 'December 2026' })).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath('2026-12'));
    });
    expect(location()).toBe('/roster?month=2026-12');
    await userEvent.click(screen.getByRole('button', { name: 'Previous month' }));
    await userEvent.click(screen.getByRole('button', { name: 'Previous month' }));
    expect(await screen.findByRole('heading', { name: 'October 2026' })).toBeInTheDocument();
    expect(location()).toBe('/roster?month=2026-10');
    expect(router.push).not.toHaveBeenCalled();
  });

  it('AC-57 shows a Tokyo hospital’s night from 20:00 to 08:00, in Thai with a Buddhist-era date', async () => {
    open(
      {
        [`GET ${rosterPath()}`]: () =>
          json(
            roster({
              timeZone: 'Asia/Tokyo',
              publishedAt: '2026-10-20T10:00:00+09:00',
              shifts: [shift('00000000-0000-4000-8000-000000000051', me.id, night, 30, '+09:00')],
            }),
          ),
      },
      session({ units: [ward.id] }),
      'Asia/Tokyo',
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    expect(mine).toHaveTextContent('จ. 30 พ.ย. 2569 · ด Night · 20:00–08:00');
    expect(screen.getByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
    expect(screen.getByText('ประกาศเมื่อ 20 ต.ค. 2569 10:00')).toBeInTheDocument();
  });

  it('AC-57 shows a Bangkok night that crosses midnight on the day it starts', async () => {
    setLanguage('en');
    open({
      [`GET ${rosterPath()}`]: () =>
        json(roster({ shifts: [shift('00000000-0000-4000-8000-000000000051', me.id, night, 30)] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    expect(mine).toHaveTextContent('Mon, Nov 30, 2026 · ด Night · 20:00–08:00');
  });

  it('AC-57 shows loading while the hospital is on its way, and why when it cannot be loaded', async () => {
    setLanguage('en');
    const org = held(() => apiError(403, 'forbidden'));
    const seen = open({ 'GET /api/v1/org': org.reply });
    renderAt(<RosterScreen />, '/roster');
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    org.release();
    expect(await screen.findByText('You are not allowed to do this.')).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(seen.some((r) => r.path.includes('/rosters/'))).toBe(false);
  });

  it('AC-57 says when the hospital’s time zone cannot be read, instead of a blank page', async () => {
    setLanguage('en');
    const seen = open({}, session({ units: [ward.id] }), 'Mars/Olympus');
    renderAt(<RosterScreen />, '/roster');
    expect(
      await screen.findByText(
        'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Roster' })).toBeInTheDocument();
    expect(seen.some((r) => r.path.includes('/rosters/'))).toBe(false);
  });

  it('AC-57 says when a roster’s time zone cannot be read, instead of a blank page', async () => {
    setLanguage('en');
    open({ [`GET ${rosterPath()}`]: () => json(roster({ timeZone: 'Mars/Olympus' })) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText(
        'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
  });
});
