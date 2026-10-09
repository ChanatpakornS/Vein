import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';

// QA acceptance tests for VEIN-061 (AC-10 in the app): the banner that
// prompts a person without LINE to link it, and the text about unread
// notices beyond the listed 50 being true.

function notice(n: number, read: boolean): Notice {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'roster.published',
    // A later n is a newer notice.
    createdAt: new Date(Date.UTC(2026, 9, 1) + n * 60_000).toISOString(),
    read,
    roster: {
      id: '00000000-0000-4000-8000-000000000040',
      unitId: ward.id,
      unitName: 'Ward 5',
      month: '2026-11',
    },
  };
}

async function section(name: RegExp): Promise<HTMLElement> {
  const s = (await screen.findByRole('heading', { name })).closest('section');
  if (!s) {
    throw new Error('no notices section');
  }
  return s;
}

// fakeNotices serves the notices as the API does after VEIN-056: at most
// 50, unread first, then newest first, with the count of every unread one;
// marking read marks only the given ids that are unread. It records every
// id marked, once per time it is marked.
function fakeNotices(store: Notice[]) {
  const marked: string[] = [];
  const replies = {
    'GET /api/v1/notifications': () => {
      const sorted = [...store].sort(
        (a, b) =>
          Number(a.read) - Number(b.read) ||
          b.createdAt.localeCompare(a.createdAt) ||
          b.id.localeCompare(a.id),
      );
      return json({
        unread: store.filter((n) => !n.read).length,
        notices: sorted.slice(0, 50),
      });
    },
    'POST /api/v1/notifications/read': async (r: Request) => {
      const { ids } = (await r.json()) as { ids: string[] };
      for (const n of store) {
        if (ids.includes(n.id) && !n.read) {
          n.read = true;
          marked.push(n.id);
        }
      }
      return new Response(null, { status: 204 });
    },
  };
  return { replies, marked };
}

describe('AC-10 QA: the LINE banner in the notices', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-10 shows the banner in Thai, linking to /link-line, inside the notices', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: true })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1, false)] }),
    });
    renderAt(<HomeScreen />, '/');
    const s = await section(/^การแจ้งเตือน \(/);
    expect(
      within(s).getByText(
        'ตอนนี้ Vein แจ้งเตือนคุณได้เฉพาะในแอปนี้ เชื่อมต่อ LINE เพื่อรับการแจ้งเตือนทาง LINE ด้วย',
        { exact: false },
      ),
    ).toBeInTheDocument();
    expect(within(s).getByRole('link', { name: 'เชื่อมต่อ LINE' })).toHaveAttribute(
      'href',
      '/link-line',
    );
    expect(screen.getAllByRole('link', { name: 'เชื่อมต่อ LINE' })).toHaveLength(1);
  });

  it('AC-10 shows the banner to a person without LINE before any notice, and when notices fail to load', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: true })),
      'GET /api/v1/notifications': () => apiError(400, 'bad_request'),
    });
    renderAt(<HomeScreen />, '/');
    const s = await section(/^Notices$/);
    expect(await within(s).findByText('The request was not valid.')).toBeInTheDocument();
    expect(within(s).getByRole('link', { name: 'Link LINE' })).toHaveAttribute(
      'href',
      '/link-line',
    );
  });

  it('AC-10 shows no banner to a person with LINE linked where LINE is unavailable', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: true, lineAvailable: false })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1, false)] }),
    });
    renderAt(<HomeScreen />, '/');
    const s = await section(/^Notices \(/);
    await within(s).findByText('The roster of Ward 5 for November 2026 is published.');
    expect(screen.queryByRole('link', { name: 'Link LINE' })).not.toBeInTheDocument();
    expect(screen.queryByText(/Link LINE to get your notices/)).not.toBeInTheDocument();
  });

  it('AC-10 says in Thai how many more unread notices will show', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 4, notices: [notice(1, false)] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'ยังมีการแจ้งเตือนที่ยังไม่อ่านอีก 3 รายการ ซึ่งจะแสดงเมื่อคุณทำเครื่องหมายว่าอ่านแล้ว',
      ),
    ).toBeInTheDocument();
  });

  it('AC-10 reaches all 120 unread notices of 130, 50 at a time, and the "more unread" count is true at each step', async () => {
    const store = [
      ...Array.from({ length: 120 }, (_, i) => notice(i + 1, false)),
      // Ten read notices newer than every unread one: newest-first alone
      // would list them before the unread.
      ...Array.from({ length: 10 }, (_, i) => notice(1000 + i, true)),
    ];
    const { replies, marked } = fakeNotices(store);
    serve({ 'GET /api/v1/session': () => json(session()), ...replies });
    renderAt(<HomeScreen />, '/');

    const steps: [number, string | null][] = [
      [120, '70 more unread notices will show once you mark these as read.'],
      [70, '20 more unread notices will show once you mark these as read.'],
      [20, null],
    ];
    for (const [unread, more] of steps) {
      const s = await section(new RegExp(`^Notices \\(${String(unread)} unread\\)$`));
      const items = within(s).getAllByRole('listitem');
      expect(items).toHaveLength(50);
      expect(items.filter((li) => li.textContent.startsWith('Unread:'))).toHaveLength(
        Math.min(unread, 50),
      );
      if (more) {
        expect(within(s).getByText(more)).toBeInTheDocument();
      } else {
        expect(within(s).queryByText(/more unread/)).not.toBeInTheDocument();
      }
      await userEvent.click(within(s).getByRole('button', { name: 'Mark all as read' }));
    }
    const s = await section(/^Notices \(0 unread\)$/);
    await waitFor(() => {
      expect(within(s).queryByRole('button', { name: 'Mark all as read' })).not.toBeInTheDocument();
    });
    expect(within(s).queryByText(/more unread/)).not.toBeInTheDocument();
    expect(new Set(marked).size).toBe(120);
    expect(marked).toHaveLength(120);
  });
});
