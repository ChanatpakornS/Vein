import { screen } from '@testing-library/react';
import { setLanguage } from '@/lib/i18n';
import { ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { cat, listing } from '@/test/trades';
import { annMorning } from '@/test/veins';
import { ApprovalsLink } from './ApprovalsLink';

// queue serves an approver a first page of one pending release, with a
// cursor to more when more is true.
function queue(more: boolean) {
  serve({
    'GET /api/v1/session': () =>
      json(session({ grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] })),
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
        ...(more ? { next: 'cursor-1' } : {}),
      }),
  });
}

describe('AC-72 the home link to a paged approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-72 counts the first page, with a plus when more pages follow', async () => {
    queue(true);
    renderAt(<ApprovalsLink />);
    expect(await screen.findByRole('link', { name: 'Approvals (1+ waiting)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-72 counts a queue of one page as it is', async () => {
    queue(false);
    renderAt(<ApprovalsLink />);
    expect(await screen.findByRole('link', { name: 'Approvals (1 waiting)' })).toBeInTheDocument();
  });

  it('AC-72 says so in Thai', async () => {
    setLanguage('th');
    queue(true);
    renderAt(<ApprovalsLink />);
    expect(
      await screen.findByRole('link', { name: 'รายการรออนุมัติ (1+ รายการ)' }),
    ).toBeInTheDocument();
  });
});
