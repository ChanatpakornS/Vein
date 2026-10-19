import { screen, waitFor } from '@testing-library/react';
import type { Approval } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { cat, listing } from '@/test/trades';
import { annMorning } from '@/test/veins';
import { ApprovalsLink } from './ApprovalsLink';

// fifty is a full first page of the default size.
const fifty: Approval[] = Array.from({ length: 50 }, (_, i) => ({
  listing: {
    ...listing,
    id: `00000000-0000-4000-8000-${String(148000 + i).padStart(12, '0')}`,
    state: 'pending',
  },
  shift: annMorning,
  picked: cat,
  requests: 1,
}));

// queue serves an approver a first page of fifty, with a cursor when more
// is true, and returns the requests seen.
function queue(more: boolean) {
  return serve({
    'GET /api/v1/session': () =>
      json(session({ grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] })),
    'GET /api/v1/approvals': () =>
      json({
        timeZone: 'Asia/Bangkok',
        approvals: fifty,
        ...(more ? { next: 'cursor-1' } : {}),
      }),
  });
}

describe('AC-72 QA the home link to a queue of more than a page', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-72 says "Approvals (50+ waiting)" and reads only the first page', async () => {
    const seen = queue(true);
    renderAt(<ApprovalsLink />);
    expect(
      await screen.findByRole('link', { name: 'Approvals (50+ waiting)' }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(seen.filter((r) => r.path === '/api/v1/approvals')).toHaveLength(1);
    });
  });

  it('AC-72 says "Approvals (50 waiting)" when the first page is the last', async () => {
    queue(false);
    renderAt(<ApprovalsLink />);
    expect(await screen.findByRole('link', { name: 'Approvals (50 waiting)' })).toBeInTheDocument();
  });

  it('AC-72 says fifty and more in Thai', async () => {
    setLanguage('th');
    queue(true);
    renderAt(<ApprovalsLink />);
    expect(
      await screen.findByRole('link', { name: 'รายการรออนุมัติ (50+ รายการ)' }),
    ).toBeInTheDocument();
  });
});
