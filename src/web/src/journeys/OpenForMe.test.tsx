import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Session } from '@/lib/api/client';
import { useRequestListing } from '@/features/shifts/api';
import type { MyTrades, OpenShift, Report } from '@/lib/api/types';
import { Notices } from '@/features/home/Notices';
import { setLanguage } from '@/lib/i18n';
import { morning, nursing, units, ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { ann, month } from '@/test/roster';
import { serve, session } from '@/test/session';
import { blocked, cat, catsAsk, listing, pass } from '@/test/trades';
import { annMorning, vein } from '@/test/veins';
import { CalendarScreen } from '@/features/shifts/CalendarScreen';
import { HomeScreen } from '@/features/home/HomeScreen';
import { VeinListScreen } from '@/features/shifts/VeinListScreen';

const day = `${month}-02`;

type Permissions = Session['grants'][number]['permissions'];

// none is the report Open for me gives a person who does not trade: the
// rules do not run for them.
const none: Report = { outcome: 'pass', results: [] };

// offered is shift as Open for me answers it: requestable unless report
// blocks it or the person has requested it.
function offered(shift: ReturnType<typeof vein>, report = pass, requested = false): OpenShift {
  return { shift, report, canRequest: report.outcome !== 'block' && !requested, requested };
}

const releasedByAnn = offered(
  vein(annMorning.id, morning, 2, ann, {
    status: 'open',
    listing: { id: listing.id, kind: 'release', state: 'open', onTop: 500 },
  }),
);
const seniorVacancy = offered(
  vein('00000000-0000-4000-8000-000000000065', morning, 2, null, { status: 'open' }),
  blocked,
);

// open serves the listing views to Cat with the given open shifts and
// trades; requests records each request for open shifts, with its query.
function open(shifts: OpenShift[], trades?: MyTrades, permissions: Permissions = []) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () =>
      json(
        session({
          person: { ...cat, staffId: 'N0032' },
          units: [ward.id],
          grants: [{ unitId: ward.id, permissions }],
        }),
      ),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    'GET /api/v1/open-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
    ...(trades ? { 'GET /api/v1/my-trades': () => json(trades) } : {}),
    'GET /api/v1/approvals': () =>
      json({
        timeZone: 'Asia/Bangkok',
        approvals: [
          {
            listing: { ...listing, state: 'pending' },
            shift: annMorning,
            picked: cat,
            requests: 1,
          },
        ],
      }),
  });
  return requests;
}

// shiftRows are the rows of the list, each a shift, without the failing
// checks listed inside them.
async function shiftRows(): Promise<HTMLElement[]> {
  const items = await screen.findAllByRole('listitem');
  return items.filter((li) => li.querySelector('a') !== null);
}

describe('AC-20 and AC-25 Open for me', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-20 has the tabs Mine, Open for me and My unit’s roster, in that order', async () => {
    open([]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    await screen.findByText('No open shift you can see on this day.');
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
      'Mine',
      'Open for me',
      'My unit’s roster',
    ]);
  });

  it('AC-20 lists the day’s open shifts with the on-top amount, each with the person’s results', async () => {
    const requests = open([releasedByAnn, seniorVacancy]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByRole('tab', { name: 'Open for me' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    const rows = await shiftRows();
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('Open for trade · +500 baht');
    expect(rows[0]).toHaveTextContent('✅ Every check passes');
    expect(within(rows[0] ?? document.body).getByRole('link')).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    expect(requests).toEqual([`/api/v1/open-shifts?from=${day}&to=${day}`]);
  });

  it('AC-20 shows a listing’s on-top amount on the person’s own shifts too', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/my-shifts': () =>
        json({ timeZone: 'Asia/Bangkok', shifts: [releasedByAnn.shift] }),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    const rows = await shiftRows();
    expect(rows[0]).toHaveTextContent('Open for trade · +500 baht');
  });

  it('AC-25 greys an open shift the person cannot request, with the failing check', async () => {
    open([releasedByAnn, seniorVacancy]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const rows = await shiftRows();
    expect(rows[1]).toHaveClass('text-muted-foreground');
    expect(rows[0]).not.toHaveClass('text-muted-foreground');
    expect(
      within(rows[1] ?? document.body).getByText('Continuous duty: 20 hours, limit 12 hours'),
    ).toBeInTheDocument();
  });

  it('AC-25 greys every open shift for a person who does not trade, without claiming checks pass', async () => {
    open([{ shift: releasedByAnn.shift, report: none, canRequest: false, requested: false }]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const rows = await shiftRows();
    expect(rows[0]).toHaveClass('text-muted-foreground');
    expect(rows[0]).toHaveTextContent('You cannot request this shift.');
    expect(rows[0]).not.toHaveTextContent('Every check passes');
  });

  it('AC-28 says when the person has already requested the shift', async () => {
    open([offered(releasedByAnn.shift, pass, true)]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByText('You have requested this shift.')).toBeInTheDocument();
  });

  it('AC-20 says when the open shifts cannot be loaded', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/open-shifts': () => apiError(422, 'range_invalid'),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-11 names the Open for me tab in Thai', async () => {
    setLanguage('th');
    open([]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByRole('tab', { name: 'เปิดให้ฉัน' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(await screen.findByText('ไม่มีเวรเปิดที่คุณเห็นได้ในวันนี้')).toBeInTheDocument();
  });
});

describe('AC-19 the calendar counts open shifts', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 counts the open shifts the person can request each day, over the month', async () => {
    const third = offered(
      vein('00000000-0000-4000-8000-000000000066', morning, 2, ann, { status: 'open' }),
    );
    const requests = open([releasedByAnn, third, seniorVacancy]);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const link = await screen.findByRole('link', {
      name: 'Mon, Nov 2, 2026: no shift, 2 open shifts you can request',
    });
    expect(link).toHaveTextContent('+2 open');
    expect(link).toHaveAttribute('href', `/shifts?date=${day}`);
    expect(requests).toEqual([`/api/v1/open-shifts?from=${month}-01&to=${month}-30`]);
  });

  it('AC-19 still shows the person’s own shifts when the open shifts fail to load', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [annMorning] }),
      'GET /api/v1/open-shifts': () => apiError(403, 'forbidden'),
    });
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    expect(await screen.findByRole('link', { name: 'Mon, Nov 2, 2026: ช' })).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
});

describe('AC-18 the dashboard’s trades', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const trades: MyTrades = {
    timeZone: 'Asia/Bangkok',
    listings: [
      { listing, shift: { ...annMorning, status: 'open' }, requests: 2 },
      {
        listing: { ...listing, id: '00000000-0000-4000-8000-000000000073', state: 'pending' },
        shift: vein('00000000-0000-4000-8000-000000000067', morning, 4, cat, { status: 'pending' }),
        requests: 1,
      },
      {
        listing: { ...listing, id: '00000000-0000-4000-8000-000000000074' },
        shift: vein('00000000-0000-4000-8000-000000000068', morning, 5, cat, { status: 'open' }),
        requests: 0,
      },
    ],
    requests: [
      { request: catsAsk, shift: vein(listing.shiftId, morning, 6, ann) },
      {
        request: { ...catsAsk, id: '00000000-0000-4000-8000-000000000082', state: 'picked' },
        shift: vein('00000000-0000-4000-8000-000000000069', morning, 7, ann),
      },
    ],
  };

  it('AC-18 shows what needs the person’s action and their trades', async () => {
    open([], trades);
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(
      await within(action).findByText('2 requests wait for you to pick one.'),
    ).toBeInTheDocument();
    expect(within(action).getByRole('link')).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(within(mine).getByText('Waiting for an approver.')).toBeInTheDocument();
    expect(within(mine).getByText('Offered: no request yet.')).toBeInTheDocument();
    expect(within(mine).getByText('You requested this shift.')).toBeInTheDocument();
    expect(
      within(mine).getByText('The holder picked you; waiting for an approver.'),
    ).toBeInTheDocument();
  });

  it('AC-18 says when nothing needs the person’s action and they trade nothing', async () => {
    open([]);
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(await within(action).findByText('Nothing needs your action.')).toBeInTheDocument();
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(within(mine).getByText('You have no trade in progress.')).toBeInTheDocument();
  });

  it('AC-18 shows the five soonest open shifts the person can request', async () => {
    const many = Array.from({ length: 7 }, (_, i) =>
      offered(
        vein(
          `00000000-0000-4000-8000-0000000001${String(i).padStart(2, '0')}`,
          morning,
          10 + i,
          ann,
          { status: 'open' },
        ),
      ),
    );
    open([seniorVacancy, ...many]);
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    await waitFor(() => {
      expect(within(soon).getAllByRole('listitem')).toHaveLength(5);
    });
    expect(within(soon).getAllByRole('listitem')[0]).toHaveTextContent('Tue, Nov 10, 2026');
    expect(within(soon).getByRole('link', { name: 'All open shifts' })).toHaveAttribute(
      'href',
      expect.stringMatching(/^\/shifts\?date=\d{4}-\d{2}-\d{2}&tab=open$/),
    );
  });

  it('AC-18 asks for six weeks of open shifts from today', async () => {
    const requests = open([]);
    renderAt(<HomeScreen />);
    await screen.findByText('No open shift you can request in the next six weeks.');
    expect(requests).toHaveLength(1);
    const query = new URL(`http://x${requests[0] ?? ''}`).searchParams;
    const days =
      (Date.parse(query.get('to') ?? '') - Date.parse(query.get('from') ?? '')) / 86_400_000;
    expect(days).toBe(41);
  });

  it('AC-18 leads an approver to the approvals queue, with how many wait', async () => {
    open([], undefined, ['trade.approve']);
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('link', { name: 'Approvals (1 waiting)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-18 names the approvals link in Thai', async () => {
    setLanguage('th');
    open([], undefined, ['trade.approve']);
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('link', { name: 'รายการรออนุมัติ (1 รายการ)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-18 offers no approvals to a person who approves nothing', async () => {
    open([]);
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('region', { name: 'Your trades' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Approvals/ })).not.toBeInTheDocument();
  });
});

describe('AC-27 to AC-40 trade notices', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('names a trade notice and leads to its shift', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/notifications': () =>
        json({
          unread: 1,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000091',
              kind: 'trade.requested',
              createdAt: '2026-10-21T10:00:00+07:00',
              read: false,
              shiftId: annMorning.id,
            },
          ],
        }),
    });
    renderAt(<Notices />);
    expect(await screen.findByText('Someone requested a shift you offered.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
  });

  it('names a trade notice whose shift is gone, with no link', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/notifications': () =>
        json({
          unread: 0,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000092',
              kind: 'trade.cancelled',
              createdAt: '2026-10-21T10:00:00+07:00',
              read: true,
            },
          ],
        }),
    });
    renderAt(<Notices />);
    expect(await screen.findByText('A listing was cancelled.')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open the shift' })).not.toBeInTheDocument();
  });
});

// never is a reply that never comes, to hold a request in flight.
const never = () => new Promise<Response>(() => undefined);

// Ask requests the listing of the shift Ann released, as the shift's page
// does, so a test can see the listing views reload after a trade action.
function Ask() {
  const ask = useRequestListing();
  return (
    <button
      type="button"
      onClick={() => {
        ask.mutate(listing.id);
      }}
    >
      Ask
    </button>
  );
}

// asked serves Cat the listing views before and after Cat requests the
// shift Ann released: the shift is then requested, and Cat's request is a
// trade in progress.
function asked() {
  let requested = false;
  serve({
    'GET /api/v1/session': () =>
      json(session({ person: { ...cat, staffId: 'N0032' }, units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning]),
    'GET /api/v1/open-shifts': () =>
      json({
        timeZone: 'Asia/Bangkok',
        shifts: [offered(releasedByAnn.shift, pass, requested)],
      }),
    'GET /api/v1/my-trades': () =>
      json({
        timeZone: 'Asia/Bangkok',
        listings: [],
        requests: requested ? [{ request: catsAsk, shift: releasedByAnn.shift }] : [],
      }),
    [`POST /api/v1/listings/${listing.id}/requests`]: () => {
      requested = true;
      return json(catsAsk, 201);
    },
  });
}

describe('AC-18 and AC-19 the listing views after a trade action', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-18 the dashboard reloads its open shifts and trades after the person requests a shift', async () => {
    asked();
    renderAt(
      <>
        <HomeScreen />
        <Ask />
      </>,
    );
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    await waitFor(() => {
      expect(within(soon).getAllByRole('listitem')).toHaveLength(1);
    });
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(await within(mine).findByText('You have no trade in progress.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }));
    expect(
      await within(soon).findByText('No open shift you can request in the next six weeks.'),
    ).toBeInTheDocument();
    expect(await within(mine).findByText('You requested this shift.')).toBeInTheDocument();
  });

  it('AC-19 the calendar stops counting a shift once the person requests it', async () => {
    asked();
    renderAt(
      <>
        <CalendarScreen />
        <Ask />
      </>,
      `/calendar?month=${month}`,
    );
    expect(
      await screen.findByRole('link', {
        name: 'Mon, Nov 2, 2026: no shift, 1 open shift you can request',
      }),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }));
    expect(
      await screen.findByRole('link', { name: 'Mon, Nov 2, 2026: no shift' }),
    ).toBeInTheDocument();
  });
});

describe('AC-18 every dashboard section says where it stands', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const badZone =
    'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.';

  it('AC-18 says the time zone cannot be read when the trades come in one the browser cannot read', async () => {
    open([], {
      timeZone: 'Mars/Olympus',
      listings: [{ listing, shift: { ...annMorning, status: 'open' }, requests: 2 }],
      requests: [{ request: catsAsk, shift: vein(listing.shiftId, morning, 6, ann) }],
    });
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(await within(action).findByRole('alert')).toHaveTextContent(badZone);
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(within(mine).getByRole('alert')).toHaveTextContent(badZone);
    expect(within(mine).queryByRole('listitem')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign out' })).toBeInTheDocument();
  });

  it('AC-18 says loading in each trades section while the trades are on their way', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/my-trades': never,
    });
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(within(action).getByText('Loading…')).toBeInTheDocument();
    expect(
      within(screen.getByRole('region', { name: 'Your trades' })).getByText('Loading…'),
    ).toBeInTheDocument();
  });

  it('AC-18 says why in each trades section when the trades cannot be loaded', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/my-trades': () => apiError(403, 'forbidden'),
    });
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(await within(action).findByRole('alert')).toBeInTheDocument();
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(within(mine).getByRole('alert')).toBeInTheDocument();
    expect(within(action).queryByText('Loading…')).not.toBeInTheDocument();
    expect(within(mine).queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-18 says loading in the open shifts while the hospital is on its way', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/org': never,
    });
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    expect(within(soon).getByText('Loading…')).toBeInTheDocument();
  });

  it('AC-18 says the hospital’s time zone cannot be read in the open shifts', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/org': () =>
        json({
          name: 'โรงพยาบาลวัฒนา',
          slug: 'wattana',
          defaultLanguage: 'th',
          timeZone: 'Mars/Olympus',
        }),
    });
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    expect(await within(soon).findByRole('alert')).toHaveTextContent(badZone);
    expect(within(soon).queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-18 says the time zone cannot be read when the open shifts come in one the browser cannot read', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/open-shifts': () => json({ timeZone: 'Mars/Olympus', shifts: [releasedByAnn] }),
    });
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    expect(await within(soon).findByRole('alert')).toHaveTextContent(badZone);
    expect(within(soon).queryByRole('listitem')).not.toBeInTheDocument();
  });

  it('AC-18 says the approvals count could not be loaded, and still leads to the queue', async () => {
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            units: [ward.id],
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
          }),
        ),
      'GET /api/v1/approvals': () => apiError(403, 'forbidden'),
    });
    renderAt(<HomeScreen />);
    expect(
      await screen.findByText('The number of trades waiting could not be loaded.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Approvals' })).toHaveAttribute('href', '/approvals');
  });

  it('AC-18 says in Thai that the approvals count could not be loaded', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            units: [ward.id],
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
          }),
        ),
      'GET /api/v1/approvals': () => apiError(403, 'forbidden'),
    });
    renderAt(<HomeScreen />);
    expect(await screen.findByText('โหลดจำนวนรายการที่รออนุมัติไม่ได้')).toBeInTheDocument();
  });
});

describe('AC-19 the calendar while open shifts fail', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 keeps saying loading while the person’s own shifts are on their way', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/my-shifts': never,
      'GET /api/v1/open-shifts': () => apiError(403, 'forbidden'),
    });
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByText('Loading…')).toBeInTheDocument();
  });
});

describe('AC-27 to AC-40 where a trade notice leads', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  // notice serves one unread notice of kind about Ann's morning shift to a
  // person holding permissions.
  function notice(kind: string, permissions: Permissions = []) {
    serve({
      'GET /api/v1/session': () =>
        json(session({ units: [ward.id], grants: [{ unitId: ward.id, permissions }] })),
      'GET /api/v1/notifications': () =>
        json({
          unread: 1,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000093',
              kind,
              createdAt: '2026-10-21T10:00:00+07:00',
              read: false,
              shiftId: annMorning.id,
            },
          ],
        }),
    });
  }

  it('AC-33 leads an approver from a trade waiting for approval to the approvals queue', async () => {
    notice('trade.picked', ['trade.approve']);
    renderAt(<Notices />);
    expect(await screen.findByText('A trade waits for your approval.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the approvals' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-33 names the approvals link of a notice in Thai', async () => {
    setLanguage('th');
    notice('trade.picked', ['trade.approve']);
    renderAt(<Notices />);
    expect(await screen.findByRole('link', { name: 'เปิดรายการรออนุมัติ' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-33 leads someone who does not approve from a picked trade to its shift', async () => {
    notice('trade.picked');
    renderAt(<Notices />);
    expect(await screen.findByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
  });

  it('describes each notice’s link by the notice’s words', async () => {
    notice('trade.approved');
    renderAt(<Notices />);
    expect(await screen.findByRole('link', { name: 'Open the shift' })).toHaveAccessibleDescription(
      'A trade was approved.',
    );
  });

  it('shows a notice of a kind it does not know as a notice it cannot show yet', async () => {
    notice('trade.renamed');
    renderAt(<Notices />);
    expect(await screen.findByText('A notice Vein cannot show yet.')).toBeInTheDocument();
    expect(document.body.textContent).not.toContain('notices.kinds');
  });
});
