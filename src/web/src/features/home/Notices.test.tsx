import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { noticeKeys } from '@/lib/api/keys';
import type { Notice } from '@/lib/api/types';
import { keys, newQueryClient } from '@/lib/api/queries';
import { setLanguage } from '@/lib/i18n';
import { HomeScreen } from './HomeScreen';
import { ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { browserZone } from '@/test/zone';

// published is a notice that Ward 5's roster for November 2026 is
// published, sent at 10:00 at the hospital, as the API writes it: in the
// organisation's zone. Its dates are plain data; no test reads the clock.
const published: Notice = {
  id: '00000000-0000-4000-8000-000000000061',
  kind: 'roster.published',
  createdAt: '2026-10-20T10:00:00+07:00',
  read: false,
  roster: {
    id: '00000000-0000-4000-8000-000000000040',
    unitId: ward.id,
    unitName: 'Ward 5',
    month: '2026-11',
  },
};

describe('AC-14 in-app notices', () => {
  // A time shown in the browser's zone instead of the hospital's fails.
  browserZone('America/New_York');

  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 tells a member their unit’s roster is published, and leads to it', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [published] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'Notices (1 unread)' })).toBeInTheDocument();
    expect(
      screen.getByText('The roster of Ward 5 for November 2026 is published.', { exact: false }),
    ).toBeInTheDocument();
    expect(await screen.findByText('Oct 20, 2026, 10:00')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the roster' })).toHaveAttribute(
      'href',
      `/roster?unit=${ward.id}&month=2026-11`,
    );
  });

  it('AC-14 says it in Thai, with the Buddhist-era year', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [published] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByRole('heading', { name: 'การแจ้งเตือน (ยังไม่อ่าน 1)' }),
    ).toBeInTheDocument();
    expect(
      screen.getByText('ประกาศตารางเวรของ Ward 5 เดือนพฤศจิกายน 2569แล้ว', { exact: false }),
    ).toBeInTheDocument();
    expect(await screen.findByText('20 ต.ค. 2569 10:00')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'เปิดตารางเวร' })).toHaveAttribute(
      'href',
      `/roster?unit=${ward.id}&month=2026-11`,
    );
  });

  it('AC-14 marks the unread notices as read', async () => {
    let notices = [published];
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        json({ unread: notices.filter((n) => !n.read).length, notices }),
      'POST /api/v1/notifications/read': () => {
        notices = [{ ...published, read: true }];
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('heading', { name: 'Notices (0 unread)' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mark all as read' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/notifications/read',
        body: { ids: [published.id] },
      });
    });
  });

  it('AC-14 marks only the unread ones shown, and says how many older unread are not', async () => {
    const old: Notice = { ...published, id: '00000000-0000-4000-8000-000000000062', read: true };
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 53, notices: [published, old] }),
      'POST /api/v1/notifications/read': () => new Response(null, { status: 204 }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'Notices (53 unread)' })).toBeInTheDocument();
    expect(
      screen.getByText('52 more unread notices will show once you mark these as read.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Mark all as read' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/notifications/read',
        body: { ids: [published.id] },
      });
    });
  });

  it('AC-14 says why the notices could not be marked, until they are read', async () => {
    let notices = [published];
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        json({ unread: notices.filter((n) => !n.read).length, notices }),
      'POST /api/v1/notifications/read': () => apiError(503, 'unavailable'),
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('busy');
    expect(screen.getByRole('button', { name: 'Mark all as read' })).toBeEnabled();
    // Read in another tab: the next listing has nothing unread, so the
    // refusal is out of date.
    notices = [{ ...published, read: true }];
    await userEvent.click(screen.getByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('heading', { name: 'Notices (0 unread)' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
  });

  it('AC-14 says when there is none', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('No notices yet.')).toBeInTheDocument();
  });

  it('AC-14 forgets the notices on signing out', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [published] }),
      'DELETE /api/v1/session': () => new Response(null, { status: 204 }),
    });
    const client = newQueryClient();
    render(
      <QueryClientProvider client={client}>
        <HomeScreen />
      </QueryClientProvider>,
    );
    await userEvent.click(await screen.findByRole('button', { name: 'Sign out' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(client.getQueryData(keys.session)).toBeNull();
    expect(client.getQueryData(noticeKeys.all)).toBeUndefined();
  });
});
