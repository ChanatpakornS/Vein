import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Approval } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { morning, nursing, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { ann } from '@/test/roster';
import { serve, session } from '@/test/session';
import { cat, catsRequest, listing } from '@/test/trades';
import { annMorning, vein } from '@/test/veins';
import { useApprove } from './api';
import { ApprovalsScreen } from './ApprovalsScreen';

const paula = { id: '00000000-0000-4000-8000-000000000039', staffId: 'P0009', name: 'Paula' };
const pending = { ...listing, state: 'pending' as const, pickedRequestId: catsRequest.id };
const released: Approval = { listing: pending, shift: annMorning, picked: cat, requests: 1 };

function vacancyOf(id: string, shiftId: string, day: number, requests: number): Approval {
  return {
    listing: { ...listing, id, shiftId, kind: 'vacancy' },
    shift: vein(shiftId, morning, day, null),
    requests,
  };
}

const second = vacancyOf(
  '00000000-0000-4000-8000-000000001481',
  '00000000-0000-4000-8000-000000001482',
  5,
  2,
);
const joined = vacancyOf(
  '00000000-0000-4000-8000-000000001483',
  '00000000-0000-4000-8000-000000001484',
  4,
  3,
);

// Decide approves Ann's release, as the decision screen does.
function Decide() {
  const approve = useApprove();
  return (
    <button
      type="button"
      onClick={() => {
        approve.mutate({ listingId: listing.id, requestId: catsRequest.id });
      }}
    >
      Decide
    </button>
  );
}

describe('AC-72 QA a paged approvals queue reloaded after a decision', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-72 reloads from the first page after a decision, following the new cursors', async () => {
    let decided = false;
    const afters: string[] = [];
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: paula,
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
            units: [ward.id],
          }),
        ),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/approvals': (r) => {
        const after = new URL(r.url).searchParams.get('after') ?? '';
        afters.push(after);
        if (!decided) {
          return after === 'cursor-1'
            ? json({ timeZone: 'Asia/Bangkok', approvals: [second] })
            : json({ timeZone: 'Asia/Bangkok', approvals: [released], next: 'cursor-1' });
        }
        // Ann's release is decided; a vacancy joined before the old cursor.
        return after === 'cursor-2'
          ? json({ timeZone: 'Asia/Bangkok', approvals: [second] })
          : json({ timeZone: 'Asia/Bangkok', approvals: [joined], next: 'cursor-2' });
      },
      [`POST /api/v1/listings/${listing.id}/approve`]: () => {
        decided = true;
        return json({
          listing: { ...pending, state: 'approved' },
          report: { outcome: 'pass', results: [] },
        });
      },
    });
    renderAt(
      <>
        <ApprovalsScreen />
        <Decide />
      </>,
      '/approvals',
    );
    await screen.findByText(`Ward 5 · ${ann.name} → Cat`);
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByText('Ward 5 · Vacancy · 2 requests');
    expect(afters).toEqual(['', 'cursor-1']);

    await userEvent.click(screen.getByRole('button', { name: 'Decide' }));
    expect(await screen.findByText('Ward 5 · Vacancy · 3 requests')).toBeInTheDocument();
    await waitFor(() => {
      expect(afters).toEqual(['', 'cursor-1', '', 'cursor-2']);
    });
    expect(screen.queryByText(`Ward 5 · ${ann.name} → Cat`)).not.toBeInTheDocument();
    expect(screen.getAllByText('Ward 5 · Vacancy · 2 requests')).toHaveLength(1);
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });

  it('AC-72 holds "Show more" while the queue reloads after a decision, then drops the decided row', async () => {
    let decided = false;
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: paula,
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
            units: [ward.id],
          }),
        ),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/approvals': async (r) => {
        const after = new URL(r.url).searchParams.get('after') ?? '';
        if (!decided) {
          return json({ timeZone: 'Asia/Bangkok', approvals: [released], next: 'cursor-1' });
        }
        await held;
        return after === 'cursor-2'
          ? json({ timeZone: 'Asia/Bangkok', approvals: [second] })
          : json({ timeZone: 'Asia/Bangkok', approvals: [joined], next: 'cursor-2' });
      },
      [`POST /api/v1/listings/${listing.id}/approve`]: () => {
        decided = true;
        return json({
          listing: { ...pending, state: 'approved' },
          report: { outcome: 'pass', results: [] },
        });
      },
    });
    renderAt(
      <>
        <ApprovalsScreen />
        <Decide />
      </>,
      '/approvals',
    );
    expect(await screen.findByRole('button', { name: 'Show more' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: 'Decide' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    });
    // A click while held does nothing: the reload is not cancelled.
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    release();
    expect(await screen.findByText('Ward 5 · Vacancy · 3 requests')).toBeInTheDocument();
    expect(screen.queryByText(`Ward 5 · ${ann.name} → Cat`)).not.toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
  });

  it('AC-72 shows "Show more" in Thai while a page follows', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: paula,
            grants: [{ unitId: ward.id, permissions: ['trade.approve'] }],
            units: [ward.id],
          }),
        ),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      'GET /api/v1/approvals': () =>
        json({ timeZone: 'Asia/Bangkok', approvals: [released], next: 'cursor-1' }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByRole('button', { name: 'แสดงเพิ่ม' })).toBeInTheDocument();
  });
});
