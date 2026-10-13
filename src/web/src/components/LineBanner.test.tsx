import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';

// notice is the nth notice that Ward 5's roster for November 2026 is
// published, unread unless read.
function notice(n: number, read = false): Notice {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'roster.published',
    createdAt: '2026-10-20T10:00:00+07:00',
    read,
    roster: {
      id: '00000000-0000-4000-8000-000000000040',
      unitId: ward.id,
      unitName: 'Ward 5',
      month: '2026-11',
    },
  };
}

describe('AC-10 a person without LINE linked', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-10 gets the notice in the app, and a banner prompts them to link LINE', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: true })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('The roster of Ward 5 for November 2026 is published.'),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        'For now Vein can tell you only here in the app. Link LINE to get your notices in LINE too.',
        { exact: false },
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Link LINE' })).toHaveAttribute('href', '/link-line');
  });

  it('AC-10 shows no banner once LINE is linked', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: true, lineAvailable: true })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    await screen.findByText('The roster of Ward 5 for November 2026 is published.');
    expect(screen.queryByRole('link', { name: 'Link LINE' })).not.toBeInTheDocument();
  });

  it('AC-10 shows no banner where LINE cannot be linked', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: false })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    await screen.findByText('The roster of Ward 5 for November 2026 is published.');
    expect(screen.queryByRole('link', { name: 'Link LINE' })).not.toBeInTheDocument();
  });

  it('AC-10 reaches every unread notice: marking those shown brings the older ones', async () => {
    // The API lists 50, unread first; 52 are unread.
    let marked = false;
    const first = Array.from({ length: 50 }, (_, i) => notice(i + 3));
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        marked
          ? json({
              unread: 2,
              notices: [notice(1), notice(2), ...first.map((n) => ({ ...n, read: true }))].slice(
                0,
                50,
              ),
            })
          : json({ unread: 52, notices: first }),
      'POST /api/v1/notifications/read': () => {
        marked = true;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('2 more unread notices will show once you mark these as read.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('heading', { name: 'Notices (2 unread)' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText(/more unread/)).not.toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: 'Mark all as read' })).toBeInTheDocument();
  });
});
