import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Session } from '@/lib/api/client';
import type { Notice } from '@/lib/api/types';
import type { OpenShift, Report } from '@/lib/api/types';
import { Notices } from '@/features/home/Notices';
import { setLanguage } from '@/lib/i18n';
import en from '@/lib/i18n/en.json';
import { morning, nursing, root, units, ward } from '@/test/admin';
import { json, type Reply } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { ann, month } from '@/test/roster';
import { serve, session } from '@/test/session';
import { blocked, cat, listing, pass } from '@/test/trades';
import { vein } from '@/test/veins';
import { browserZone } from '@/test/zone';
import { CalendarScreen } from '@/features/shifts/CalendarScreen';
import { HomeScreen } from '@/features/home/HomeScreen';
import { VeinListScreen } from '@/features/shifts/VeinListScreen';

// QA acceptance tests for VEIN-096: open shifts and trades in the listing
// views (AC-18, AC-19, AC-20, AC-25). The API is answered as its contract
// says: Open for me gives every open listing the person may see, eligible or
// not, by start, each with the person's report, requested and canRequest.

type Vein = ReturnType<typeof vein>;
type Permissions = Session['grants'][number]['permissions'];

const day = `${month}-02`;
const id = (n: number) => `00000000-0000-4000-8000-0000000007${String(n).padStart(2, '0')}`;

// on is an open shift of Ward 5's morning type on date, YYYY-MM-DD, held by
// holder, or a vacancy, with overrides.
function on(n: number, date: string, holder = ann as typeof ann | null, overrides = {}): Vein {
  const startsAt = `${date}T08:00:00+07:00`;
  return vein(id(n), morning, 1, holder, {
    date,
    startsAt,
    endsAt: `${date}T16:00:00+07:00`,
    status: 'open',
    ...overrides,
  });
}

// offer is shift as Open for me answers it.
function offer(shift: Vein, report: Report = pass, requested = false): OpenShift {
  return { shift, report, canRequest: report.outcome !== 'block' && !requested, requested };
}

// serveTo serves the listing views to Cat, holding permissions at unitId,
// with the given replies; requests records each request of a listing or
// trading route, path and query.
function serveTo(
  replies: Record<string, Reply>,
  permissions: Permissions = ['trade.participate'],
  unitId = ward.id,
) {
  const requests: string[] = [];
  const recorded = (reply: Reply) => (r: Request) => {
    const u = new URL(r.url);
    requests.push(u.pathname + u.search);
    return reply(r);
  };
  serve({
    'GET /api/v1/session': () =>
      json(
        session({
          person: { ...cat, staffId: 'N0032' },
          units: [ward.id],
          grants: [{ unitId, permissions }],
        }),
      ),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    ...Object.fromEntries(Object.entries(replies).map(([k, reply]) => [k, recorded(reply)])),
  });
  return requests;
}

const openShifts = (shifts: OpenShift[]) => () => json({ timeZone: 'Asia/Bangkok', shifts });

// shiftRows are the list's rows of shifts in the tab panel.
async function shiftRows(): Promise<HTMLElement[]> {
  const panel = await screen.findByRole('tabpanel');
  await within(panel).findAllByRole('link');
  return within(panel)
    .getAllByRole('listitem')
    .filter((li) => li.querySelector('a') !== null);
}

afterEach(() => {
  vi.useRealTimers();
});

describe('AC-20 QA: Open for me in the vein list', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-20/a vacancy row shows its type, times, unit, Vacancy and status, and no on-top when none is offered', async () => {
    serveTo({
      'GET /api/v1/open-shifts': openShifts([offer(on(1, day, null, { status: 'vacancy' }))]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const [row] = await shiftRows();
    expect(row).toHaveTextContent('ช');
    expect(row).toHaveTextContent('08:00–16:00');
    expect(row).toHaveTextContent('Ward 5 · Vacancy');
    expect(row).toHaveTextContent('Vacancy');
    expect(row).not.toHaveTextContent('baht');
    expect(within(row ?? document.body).getByRole('link')).toHaveAttribute(
      'href',
      `/shifts/detail?id=${id(1)}`,
    );
  });

  it('AC-20/the unit roster tab shows a listing’s on-top amount too', async () => {
    serveTo({
      'GET /api/v1/unit-shifts': () =>
        json({
          timeZone: 'Asia/Bangkok',
          shifts: [
            on(2, day, ann, {
              listing: { id: listing.id, kind: 'release', state: 'open', onTop: 300 },
            }),
          ],
        }),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    const [row] = await shiftRows();
    expect(row).toHaveTextContent('+300 baht');
    expect(row).toHaveTextContent('Ward 5 · Ann');
  });

  it('AC-20/choosing Open for me lists that day’s open shifts, and the next day keeps the tab', async () => {
    const requests = serveTo({
      'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
      'GET /api/v1/open-shifts': openShifts([offer(on(3, day))]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    await screen.findByText('You have no shift on this day.');
    await userEvent.click(screen.getByRole('tab', { name: 'Open for me' }));
    expect(location()).toBe(`/shifts?date=${day}&tab=open`);
    expect(await screen.findByRole('tab', { name: 'Open for me' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(await shiftRows()).toHaveLength(1);
    await userEvent.click(screen.getByRole('button', { name: 'Next day' }));
    await waitFor(() => {
      expect(requests).toContain(`/api/v1/open-shifts?from=${month}-03&to=${month}-03`);
    });
    expect(requests.filter((r) => r.startsWith('/api/v1/open-shifts'))).toEqual([
      `/api/v1/open-shifts?from=${day}&to=${day}`,
      `/api/v1/open-shifts?from=${month}-03&to=${month}-03`,
    ]);
    expect(screen.getByRole('tab', { name: 'Open for me' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
  });
});

describe('AC-25 QA: an open shift the person cannot request', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  // three is a report with three failing checks: the person's rank, their
  // rest, and the holder's trade quota.
  const three: Report = {
    outcome: 'block',
    results: [
      {
        rule: 'eligibility',
        side: 'taker',
        severity: 'block',
        passed: false,
        detail: 'rank',
        limit: '2',
        actual: '1',
      },
      {
        rule: 'rest',
        side: 'taker',
        severity: 'override',
        passed: false,
        measure: 'minutes',
        limit: '660',
        actual: '480',
      },
      {
        rule: 'trade_quota',
        side: 'holder',
        severity: 'warn',
        passed: false,
        measure: 'count',
        limit: '4',
        actual: '5',
      },
      { rule: 'overlap', side: 'taker', severity: 'block', passed: true },
    ],
  };

  it('AC-25/every failing check is shown with its limit and actual value, and the row is greyed', async () => {
    serveTo({ 'GET /api/v1/open-shifts': openShifts([offer(on(4, day), three)]) });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const [row] = await shiftRows();
    const r = within(row ?? document.body);
    expect(row).toHaveClass('text-muted-foreground');
    expect(r.getByText('⛔ A rule does not allow it')).toBeInTheDocument();
    expect(
      r.getByText("Eligibility: your rank is below the shift's minimum — PN, limit RN"),
    ).toBeInTheDocument();
    expect(r.getByText('Rest between duties: 8 hours, limit 11 hours')).toBeVisible();
    expect(r.getByText('For the holder: Trades this month: 5, limit 4')).toBeVisible();
    expect(r.queryByText(/Overlapping shifts/)).not.toBeInTheDocument();
    expect(r.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
  });

  it('AC-25/a requestable shift with warnings is not greyed', async () => {
    const warned: Report = {
      outcome: 'warn',
      results: [
        {
          rule: 'week',
          side: 'taker',
          severity: 'warn',
          passed: false,
          measure: 'minutes',
          limit: '2880',
          actual: '3000',
        },
      ],
    };
    serveTo({
      'GET /api/v1/open-shifts': openShifts([
        offer(on(5, day), warned),
        offer(on(6, day), blocked),
      ]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const rows = await shiftRows();
    expect(rows).toHaveLength(2);
    expect(rows[0]).not.toHaveClass('text-muted-foreground');
    expect(rows[0]).toHaveTextContent('⚠️ Passes, with warnings');
    expect(rows[0]).toHaveTextContent('Hours in 7 days: 50 hours, limit 48 hours');
    expect(rows[1]).toHaveClass('text-muted-foreground');
  });

  it('AC-25/a shift the person has requested is greyed and says so', async () => {
    serveTo({ 'GET /api/v1/open-shifts': openShifts([offer(on(7, day), pass, true)]) });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const [row] = await shiftRows();
    expect(row).toHaveTextContent('You have requested this shift.');
    expect(row).toHaveClass('text-muted-foreground');
  });
});

describe('AC-19 QA: the calendar counts the open shifts the person can request', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19/a 31-day month asks for the whole month and counts only requestable shifts, by day', async () => {
    const requests = serveTo({
      'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
      'GET /api/v1/open-shifts': openShifts([
        offer(on(10, '2026-12-01')),
        offer(on(11, '2026-12-05')),
        offer(on(12, '2026-12-05'), blocked),
        offer(on(13, '2026-12-05'), pass, true),
        offer(on(14, '2026-12-09'), blocked),
        offer(on(15, '2026-12-31')),
        offer(on(16, '2026-12-31')),
        offer(on(17, '2026-12-31')),
      ]),
    });
    renderAt(<CalendarScreen />, '/calendar?month=2026-12');
    const first = await screen.findByRole('link', {
      name: 'Tue, Dec 1, 2026: no shift, 1 open shift you can request',
    });
    expect(first).toHaveTextContent('+1 open');
    expect(first).toHaveAttribute('href', '/shifts?date=2026-12-01');
    expect(
      screen.getByRole('link', {
        name: 'Sat, Dec 5, 2026: no shift, 1 open shift you can request',
      }),
    ).toHaveTextContent('+1 open');
    const blockedOnly = screen.getByRole('link', { name: 'Wed, Dec 9, 2026: no shift' });
    expect(blockedOnly).not.toHaveTextContent('open');
    expect(
      screen.getByRole('link', {
        name: 'Thu, Dec 31, 2026: no shift, 3 open shifts you can request',
      }),
    ).toHaveTextContent('+3 open');
    expect(requests.filter((r) => r.startsWith('/api/v1/open-shifts'))).toEqual([
      '/api/v1/open-shifts?from=2026-12-01&to=2026-12-31',
    ]);
  });

  it('AC-19/a day with the person’s own shift and open shifts shows both', async () => {
    serveTo({
      'GET /api/v1/my-shifts': () =>
        json({
          timeZone: 'Asia/Bangkok',
          shifts: [vein(id(20), morning, 2, { id: cat.id, name: cat.name })],
        }),
      'GET /api/v1/open-shifts': openShifts([offer(on(21, day)), offer(on(22, day))]),
    });
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const link = await screen.findByRole('link', {
      name: 'Mon, Nov 2, 2026: ช, 2 open shifts you can request',
    });
    expect(link).toHaveTextContent('ช');
    expect(link).toHaveTextContent('+2 open');
    expect(link).toHaveAttribute('href', `/shifts?date=${day}`);
  });

  it('AC-19/February asks for its 28 days', async () => {
    const requests = serveTo({
      'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
      'GET /api/v1/open-shifts': openShifts([]),
    });
    renderAt(<CalendarScreen />, '/calendar?month=2027-02');
    await screen.findByRole('link', { name: 'Sun, Feb 28, 2027: no shift' });
    expect(requests.filter((r) => r.startsWith('/api/v1/open-shifts'))).toEqual([
      '/api/v1/open-shifts?from=2027-02-01&to=2027-02-28',
    ]);
  });
});

describe('AC-18 QA: the dashboard’s open shifts and approvals', () => {
  browserZone('America/New_York');
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-18/six weeks from today in the hospital’s zone, not the browser’s', async () => {
    // 18:30 UTC on 31 October is 1 November in Bangkok, 31 October in New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18, 30)));
    const requests = serveTo({ 'GET /api/v1/open-shifts': openShifts([]) });
    renderAt(<HomeScreen />);
    await screen.findByText('No open shift you can request in the next six weeks.');
    expect(requests.filter((r) => r.startsWith('/api/v1/open-shifts'))).toEqual([
      '/api/v1/open-shifts?from=2026-11-01&to=2026-12-12',
    ]);
    expect(screen.getByRole('link', { name: 'All open shifts' })).toHaveAttribute(
      'href',
      '/shifts?date=2026-11-01&tab=open',
    );
  });

  it('AC-18/the five soonest are the first five requestable, leaving out blocked and requested ones', async () => {
    serveTo({
      'GET /api/v1/open-shifts': openShifts([
        offer(on(30, `${month}-10`), blocked),
        offer(on(31, `${month}-11`), pass, true),
        ...[12, 13, 14, 15, 16, 17].map((d) => offer(on(30 + d, `${month}-${String(d)}`))),
      ]),
    });
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    await waitFor(() => {
      expect(within(soon).getAllByRole('listitem')).toHaveLength(5);
    });
    const items = within(soon).getAllByRole('listitem');
    expect(items.map((li) => li.querySelector('a')?.getAttribute('href'))).toEqual(
      [12, 13, 14, 15, 16].map((d) => `/shifts/detail?id=${id(30 + d)}`),
    );
    expect(items[0]).toHaveTextContent('Thu, Nov 12, 2026');
    expect(soon).not.toHaveTextContent('Nov 10');
    expect(soon).not.toHaveTextContent('Nov 11');
    expect(soon).not.toHaveTextContent('Nov 17');
  });

  it('AC-18/fewer than five requestable shows them all', async () => {
    serveTo({
      'GET /api/v1/open-shifts': openShifts([
        offer(on(50, `${month}-12`)),
        offer(on(51, `${month}-13`)),
      ]),
    });
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    await waitFor(() => {
      expect(within(soon).getAllByRole('listitem')).toHaveLength(2);
    });
  });

  it('AC-18/an approver at another unit is led to an empty queue, with none waiting', async () => {
    serveTo(
      {
        'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [] }),
      },
      ['trade.approve'],
      root.id,
    );
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('link', { name: 'Approvals (0 waiting)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-18/a person who does not approve never asks for the approvals queue', async () => {
    const requests = serveTo({
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [] }),
    });
    renderAt(<HomeScreen />);
    await screen.findByText('No open shift you can request in the next six weeks.');
    await screen.findByText('You have no trade in progress.');
    expect(requests.filter((r) => r.startsWith('/api/v1/approvals'))).toEqual([]);
    expect(screen.queryByRole('link', { name: /Approvals/ })).not.toBeInTheDocument();
  });

  it('AC-18/one request to pick reads in the singular', async () => {
    serveTo({
      'GET /api/v1/my-trades': () =>
        json({
          timeZone: 'Asia/Bangkok',
          listings: [{ listing, shift: on(60, `${month}-12`), requests: 1 }],
          requests: [],
        }),
    });
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(await within(action).findByText('1 request waits for you to pick it.')).toBeVisible();
    expect(screen.getByRole('region', { name: 'Your trades' })).toHaveTextContent(
      'You have no trade in progress.',
    );
  });
});

describe('Trade notices QA: each kind has its words and leads to its shift', () => {
  const kinds: Notice['kind'][] = [
    'trade.requested',
    'trade.withdrawn',
    'trade.picked',
    'trade.approved',
    'trade.rejected',
    'trade.declined',
    'trade.cancelled',
    'trade.expired',
    'trade.fyi',
    'trade.reminder',
    'shift.reassigned',
    'shift.flagged',
  ];
  const notices: Notice[] = kinds.map((kind, i) => ({
    id: id(80 + i),
    kind,
    createdAt: '2026-10-21T10:00:00+07:00',
    read: false,
    shiftId: id(1),
  }));
  // A digest names no one shift: NoticeDelivery.test.tsx has its words.
  const english = [en.notices.kinds.trade, en.notices.kinds.shift].flatMap((group) =>
    Object.values(group),
  );

  it.each<['en' | 'th', string, string]>([
    ['en', 'Open the shift', 'A notice Vein cannot show yet.'],
    ['th', 'เปิดเวร', 'การแจ้งเตือนที่ยังแสดงไม่ได้'],
  ])('in %s', async (lng, open, unknown) => {
    setLanguage(lng);
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/notifications': () => json({ unread: notices.length, notices }),
    });
    renderAt(<Notices />);
    const links = await screen.findAllByRole('link', { name: open });
    expect(links).toHaveLength(kinds.length);
    for (const link of links) {
      expect(link).toHaveAttribute('href', `/shifts/detail?id=${id(1)}`);
    }
    const text = document.body.textContent;
    expect(text).not.toContain('notices.');
    expect(text).not.toContain(unknown);
    if (lng === 'th') {
      for (const words of english) {
        expect(text).not.toContain(words);
      }
    } else {
      for (const words of english) {
        expect(text).toContain(words);
      }
    }
  });
});
