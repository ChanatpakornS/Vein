import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Approval } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { cat, listing } from '@/test/trades';
import { annMorning } from '@/test/veins';
import { useApprovals } from '@/lib/api/trades';
import { ApprovalsLink } from './ApprovalsLink';

// fifty is a full first page of the default size.
const fifty: Approval[] = page(0, 50);

// page is n pending releases, IDs from 148000 + from.
function page(from: number, n: number): Approval[] {
  return Array.from({ length: n }, (_, i) => ({
    listing: {
      ...listing,
      id: `00000000-0000-4000-8000-${String(148000 + from + i).padStart(12, '0')}`,
      state: 'pending',
    },
    shift: annMorning,
    picked: cat,
    requests: 1,
  }));
}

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

// ShowMore loads the queue's next page through the cache the link shares,
// as the approvals screen's "Show more" does, held while the queue reads.
function ShowMore() {
  const queue = useApprovals();
  return (
    <button
      type="button"
      disabled={queue.isFetching || !queue.hasNextPage}
      onClick={() => void queue.fetchNextPage()}
    >
      Show more
    </button>
  );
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

  it('AC-72 counts every page loaded through the shared queue, with a plus until the last', async () => {
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
            units: [ward.id],
          }),
        ),
      'GET /api/v1/approvals': (r) => {
        const after = new URL(r.url).searchParams.get('after');
        if (after === 'cursor-2') {
          return json({ timeZone: 'Asia/Bangkok', approvals: page(100, 7) });
        }
        if (after === 'cursor-1') {
          return json({ timeZone: 'Asia/Bangkok', approvals: page(50, 50), next: 'cursor-2' });
        }
        return json({ timeZone: 'Asia/Bangkok', approvals: fifty, next: 'cursor-1' });
      },
    });
    renderAt(
      <>
        <ApprovalsLink />
        <ShowMore />
      </>,
    );
    expect(
      await screen.findByRole('link', { name: 'Approvals (50+ waiting)' }),
    ).toBeInTheDocument();
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    expect(
      await screen.findByRole('link', { name: 'Approvals (100+ waiting)' }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(
      await screen.findByRole('link', { name: 'Approvals (107 waiting)' }),
    ).toBeInTheDocument();
  });
});
