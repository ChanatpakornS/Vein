import { screen, waitFor } from '@testing-library/react';
import { Notices } from '@/features/home/Notices';
import { VeinListScreen } from '@/features/shifts/VeinListScreen';
import type { Notice } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';

// digest is a daily digest naming two new open shifts: its link leads to
// Open for me, which the vein list shows only when it reads the tab the
// link writes.
const digest: Notice = {
  id: '00000000-0000-4000-8000-000000000985',
  kind: 'digest.daily',
  createdAt: '2026-11-11T18:00:00+07:00',
  read: false,
  count: 2,
};

describe('a daily digest', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('leads to the vein list with Open for me selected', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [digest] }),
    });
    const home = renderAt(<Notices />);
    const href = (await screen.findByRole('link', { name: 'See open shifts' })).getAttribute(
      'href',
    );
    home.unmount();
    renderAt(<VeinListScreen />, href ?? '');
    expect(await screen.findByRole('tab', { name: 'Open for me' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'false');
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain('/api/v1/open-shifts');
    });
    expect(seen.map((r) => r.path)).not.toContain('/api/v1/my-shifts');
  });
});
