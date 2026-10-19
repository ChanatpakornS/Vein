import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useApprovals } from '@/lib/api/trades';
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

// LoadNext is a screen beside the link that shares its cache and loads the
// queue's next page, as the approvals screen's "Show more" does.
function LoadNext() {
  const approvals = useApprovals();
  return (
    <button type="button" onClick={() => void approvals.fetchNextPage()}>
      next
    </button>
  );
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

  it('AC-72 counts every loaded page, without a plus once the last is in', async () => {
    const page = (id: string) => ({
      listing: { ...listing, id, state: 'pending' },
      shift: annMorning,
      picked: cat,
      requests: 1,
    });
    serve({
      'GET /api/v1/session': () =>
        json(session({ grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] })),
      'GET /api/v1/approvals': (request) =>
        new URL(request.url).searchParams.get('after') === 'cursor-1'
          ? json({
              timeZone: 'Asia/Bangkok',
              approvals: [
                page('00000000-0000-4000-8000-000000148002'),
                page('00000000-0000-4000-8000-000000148003'),
              ],
            })
          : json({
              timeZone: 'Asia/Bangkok',
              approvals: [page('00000000-0000-4000-8000-000000148001')],
              next: 'cursor-1',
            }),
    });
    renderAt(
      <>
        <ApprovalsLink />
        <LoadNext />
      </>,
    );
    expect(await screen.findByRole('link', { name: 'Approvals (1+ waiting)' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'next' }));
    expect(await screen.findByRole('link', { name: 'Approvals (3 waiting)' })).toBeInTheDocument();
  });
});
