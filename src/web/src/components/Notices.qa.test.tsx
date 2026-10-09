import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { browserZone } from '../test/zone';

// QA acceptance tests for VEIN-051 (AC-14, the in-app notice). Every date
// is plain data the screen is given; nothing reads the clock.

const notice = (n: number, read: boolean, month = '2026-11', unitName = 'Ward 5'): Notice => ({
  id: `00000000-0000-4000-8000-0000000002${String(n).padStart(2, '0')}`,
  kind: 'roster.published',
  createdAt: '2026-10-20T10:00:00+07:00',
  read,
  roster: {
    id: `00000000-0000-4000-8000-0000000003${String(n).padStart(2, '0')}`,
    unitId: ward.id,
    unitName,
    month,
  },
});

async function section(): Promise<HTMLElement> {
  const s = (await screen.findByRole('heading', { name: /^Notices \(/ })).closest('section');
  if (!s) {
    throw new Error('no notices section');
  }
  return s;
}

describe('AC-14 QA: in-app notices on the home screen', () => {
  browserZone('America/New_York');

  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 marks only unread notices as unread, and "Mark all as read" sends every unread id shown and no read one', async () => {
    const a = notice(1, false, '2026-12', 'ICU');
    const b = notice(2, true, '2026-11');
    const c = notice(3, false, '2026-10');
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [a, b, c] }),
      'POST /api/v1/notifications/read': () => new Response(null, { status: 204 }),
    });
    renderAt(<HomeScreen />, '/');
    const s = await section();
    expect(within(s).getByRole('heading', { name: 'Notices (2 unread)' })).toBeInTheDocument();
    const [first, second, third, ...rest] = within(s).getAllByRole('listitem');
    if (!first || !second || !third) {
      throw new Error('fewer than 3 notices');
    }
    expect(rest).toHaveLength(0);
    expect(first).toHaveTextContent(/^Unread:/);
    expect(first).toHaveTextContent('The roster of ICU for December 2026 is published.');
    expect(second).not.toHaveTextContent('Unread:');
    expect(third).toHaveTextContent(/^Unread:/);
    expect(within(s).queryByText(/more unread/)).not.toBeInTheDocument();
    expect(within(first).getByRole('link', { name: 'Open the roster' })).toHaveAttribute(
      'href',
      `/roster?unit=${ward.id}&month=2026-12`,
    );
    await userEvent.click(within(s).getByRole('button', { name: 'Mark all as read' }));
    await waitFor(() => {
      expect(seen.filter((r) => r.method === 'POST')).toEqual([
        { method: 'POST', path: '/api/v1/notifications/read', body: { ids: [a.id, c.id] } },
      ]);
    });
  });

  it('AC-14 offers no "Mark all as read" when every notice is read', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 0, notices: [notice(1, true)] }),
    });
    renderAt(<HomeScreen />, '/');
    const s = await section();
    expect(within(s).getByRole('heading', { name: 'Notices (0 unread)' })).toBeInTheDocument();
    expect(within(s).getByText(/The roster of Ward 5/)).toBeInTheDocument();
    expect(within(s).queryByRole('button', { name: 'Mark all as read' })).not.toBeInTheDocument();
    expect(within(s).queryByText('No notices yet.')).not.toBeInTheDocument();
  });

  it('AC-14 sends one mark-read request for a double click while it is on its way', async () => {
    let release!: () => void;
    const gate = new Promise<void>((r) => {
      release = r;
    });
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1, false)] }),
      'POST /api/v1/notifications/read': async () => {
        await gate;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<HomeScreen />, '/');
    const button = await screen.findByRole('button', { name: 'Mark all as read' });
    await userEvent.click(button);
    await waitFor(() => {
      expect(button).toBeDisabled();
    });
    await userEvent.click(button);
    release();
    await waitFor(() => {
      expect(seen.filter((r) => r.method === 'POST')).toHaveLength(1);
    });
  });

  it('AC-14 says why the notices could not be listed', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => apiError(400, 'bad_request'),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('alert')).toHaveTextContent('The request was not valid.');
    expect(screen.getByRole('heading', { name: 'Notices' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mark all as read' })).not.toBeInTheDocument();
  });

  it('AC-14 says "1 more unread notice" in the singular', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [notice(1, false)] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('1 more unread notice will show once you mark these as read.'),
    ).toBeInTheDocument();
  });
});
