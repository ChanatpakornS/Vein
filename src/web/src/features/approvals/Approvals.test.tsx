import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Approval, Decision, Report, ShiftType } from '@/lib/api/types';
import type { Session } from '@/lib/api/client';
import { useApprovals } from '@/lib/api/trades';
import { setLanguage } from '@/lib/i18n';
import { medicine, morning, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { router } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { ann } from '@/test/roster';
import { serve, session } from '@/test/session';
import { blocked, cat, catsRequest, listing, overridable, pass } from '@/test/trades';
import { annMorning, detail, vein, veinPath } from '@/test/veins';
import { ApprovalsScreen } from './ApprovalsScreen';
import { DecisionScreen } from './DecisionScreen';
import { ReassignScreen } from './ReassignScreen';
import { VacancyScreen } from './VacancyScreen';

const paula = { id: '00000000-0000-4000-8000-000000000039', staffId: 'P0009', name: 'Paula' };
const dee = { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' };
const pending = { ...listing, state: 'pending' as const, pickedRequestId: catsRequest.id };
const decisionPath = `/api/v1/listings/${listing.id}/decision`;
const approvePath = `POST /api/v1/listings/${listing.id}/approve`;
const rejectPath = `POST /api/v1/listings/${listing.id}/reject`;

type Permissions = Session['grants'][number]['permissions'];

// as serves the approvers' screens to Paula, holding permissions at the
// given unit, by default Ward 5, and the given replies.
function as(permissions: Permissions, replies: Record<string, Reply>, unitId = ward.id) {
  return serve({
    'GET /api/v1/session': () =>
      json(session({ person: paula, grants: [{ unitId, permissions }], units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    ...replies,
  });
}

// later is a reply that waits for its release, and release lets it answer.
function later(reply: () => Response): { reply: Reply; release: () => void } {
  let release = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  return {
    reply: async () => {
      await gate;
      return reply();
    },
    release: () => {
      release();
    },
  };
}

function decision(overrides: Partial<Decision> = {}): Decision {
  return {
    listing: pending,
    shift: annMorning,
    cutoffAt: '2026-11-01T08:00:00+07:00',
    mayOverride: false,
    requests: [catsRequest],
    ...overrides,
  };
}

function withReport(report: Report) {
  return [{ ...catsRequest, report }];
}

function decide() {
  renderAt(<DecisionScreen />, `/approvals/decide?listing=${listing.id}`);
}

// posts are the changes among the requests seen.
function posts<T extends { method: string }>(seen: T[]): T[] {
  return seen.filter((r) => r.method === 'POST');
}

describe('AC-33 the approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-33 lists each pending trade with who gives and who takes it, leading to its decision', async () => {
    const vacancy = vein('00000000-0000-4000-8000-000000000063', morning, 5, null);
    const approvals: Approval[] = [
      { listing: pending, shift: annMorning, picked: cat, requests: 1 },
      {
        listing: { ...listing, id: '00000000-0000-4000-8000-000000000072', kind: 'vacancy' },
        shift: vacancy,
        requests: 2,
      },
    ];
    as(['trade.approve', 'vacancy.post'], {
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    const release = await screen.findByText(`Ward 5 · ${ann.name} → Cat`);
    expect(release.closest('a')).toHaveAttribute('href', `/approvals/decide?listing=${listing.id}`);
    const open = screen.getByText('Ward 5 · Vacancy · 2 requests');
    expect(open.closest('a')).toHaveAttribute(
      'href',
      '/approvals/decide?listing=00000000-0000-4000-8000-000000000072',
    );
    expect(screen.getByRole('link', { name: 'Post a vacancy' })).toHaveAttribute(
      'href',
      '/vacancies/new',
    );
  });

  it('AC-33 says when nothing waits, and offers no vacancy to a person who may not post one', async () => {
    as(['trade.approve'], {
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [] }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('Nothing is waiting for you.')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Post a vacancy' })).not.toBeInTheDocument();
  });

  it('AC-33 tells a person who approves nothing so, and asks the API nothing', async () => {
    const seen = as([], {});
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('You do not approve trades.')).toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/approvals')).toBe(false);
    expect(seen.some((r) => r.path === '/api/v1/units')).toBe(false);
  });

  it('AC-33 waits for the units and shift types before listing the queue', async () => {
    const slow = later(() => json(units));
    const seen = as(['trade.approve'], {
      'GET /api/v1/units': slow.reply,
      'GET /api/v1/approvals': () =>
        json({
          timeZone: 'Asia/Bangkok',
          approvals: [{ listing: pending, shift: annMorning, picked: cat, requests: 1 }],
        }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    await waitFor(() => {
      expect(seen.some((r) => r.path === '/api/v1/approvals')).toBe(true);
    });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Cat/ })).not.toBeInTheDocument();
    slow.release();
    expect(await screen.findByText(`Ward 5 · ${ann.name} → Cat`)).toBeInTheDocument();
  });

  it('AC-33 still says nothing waits when the units cannot be read', async () => {
    as(['trade.approve'], {
      'GET /api/v1/units': () => apiError(403, 'forbidden'),
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [] }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('Nothing is waiting for you.')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('You are not allowed to do this.');
  });

  it('AC-33 waits for the session before saying who approves', async () => {
    const slow = later(() =>
      json(
        session({ person: paula, grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] }),
      ),
    );
    serve({
      'GET /api/v1/session': slow.reply,
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [] }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByText('You do not approve trades.')).not.toBeInTheDocument();
    slow.release();
    expect(await screen.findByText('Nothing is waiting for you.')).toBeInTheDocument();
  });
});

describe('AC-72 a paged approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const vacancy: Approval = {
    listing: { ...listing, id: '00000000-0000-4000-8000-000000000072', kind: 'vacancy' },
    shift: vein('00000000-0000-4000-8000-000000000063', morning, 5, null),
    requests: 2,
  };

  // paged serves the queue in two pages: Ann's release, with a cursor, then
  // the vacancy, the last.
  function paged() {
    return as(['trade.approve'], {
      'GET /api/v1/approvals': (r) =>
        new URL(r.url).searchParams.get('after') === 'cursor-1'
          ? json({ timeZone: 'Asia/Bangkok', approvals: [vacancy] })
          : json({
              timeZone: 'Asia/Bangkok',
              approvals: [{ listing: pending, shift: annMorning, picked: cat, requests: 1 }],
              next: 'cursor-1',
            }),
    });
  }

  it('AC-72 shows the first page, and the next below it on demand, after the cursor it gave', async () => {
    const seen = paged();
    renderAt(<ApprovalsScreen />, '/approvals');
    await screen.findByText(`Ward 5 · ${ann.name} → Cat`);
    expect(screen.queryByText('Ward 5 · Vacancy · 2 requests')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(await screen.findByText('Ward 5 · Vacancy · 2 requests')).toBeInTheDocument();
    expect(screen.getByText(`Ward 5 · ${ann.name} → Cat`)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(seen.filter((r) => r.path === '/api/v1/approvals')).toHaveLength(2);
  });

  it('AC-72 offers no more while the queue reloads, as after a decision', async () => {
    let calls = 0;
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    as(['trade.approve'], {
      'GET /api/v1/approvals': async () => {
        calls += 1;
        if (calls > 1) {
          await held;
        }
        return json({
          timeZone: 'Asia/Bangkok',
          approvals: [{ listing: pending, shift: annMorning, picked: cat, requests: 1 }],
          next: 'cursor-1',
        });
      },
    });
    // Reload reloads the queue the screen shows, as a decision does.
    function Reload() {
      const queue = useApprovals();
      return (
        <button type="button" onClick={() => void queue.refetch()}>
          reload
        </button>
      );
    }
    renderAt(
      <>
        <ApprovalsScreen />
        <Reload />
      </>,
      '/approvals',
    );
    expect(await screen.findByRole('button', { name: 'Show more' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: 'reload' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    });
    release();
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
  });

  it('AC-72 offers no more when the first page is the last', async () => {
    as(['trade.approve'], {
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [vacancy] }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    await screen.findByText('Ward 5 · Vacancy · 2 requests');
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });
});

describe('AC-36 to AC-39 and AC-55 a decision', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-36 approves a request every check passes, and says so', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [approvePath]: () => json({ listing: { ...pending, state: 'approved' }, report: pass }),
    });
    decide();
    expect(await screen.findByText('✅ Every check passes')).toBeInTheDocument();
    expect(screen.getByText(`${ann.name} gives this shift.`)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Approve' }));
    const done = await screen.findByText('Approved: Cat now holds the shift.');
    await waitFor(() => {
      expect(done).toHaveFocus();
    });
    expect(posts(seen).map((r) => r.body)).toEqual([{ requestId: catsRequest.id }]);
  });

  it('AC-36 approves a request with warnings, with the reason given', async () => {
    const warned: Report = {
      outcome: 'warn',
      results: [{ rule: 'week', side: 'taker', severity: 'warn', passed: false }],
    };
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision({ requests: withReport(warned) })),
      [approvePath]: () => json({ listing: { ...pending, state: 'approved' }, report: warned }),
    });
    decide();
    expect(await screen.findByText('⚠️ Passes, with warnings')).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Reason (optional)'), '  Agreed  ');
    await userEvent.click(screen.getByRole('button', { name: 'Approve' }));
    await screen.findByText('Approved: Cat now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([
      { requestId: catsRequest.id, reason: 'Agreed' },
    ]);
  });

  it('AC-36 approves once, however often the approver clicks', async () => {
    const slow = later(() => json({ listing: { ...pending, state: 'approved' }, report: pass }));
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [approvePath]: slow.reply,
    });
    decide();
    const approve = await screen.findByRole('button', { name: 'Approve' });
    await userEvent.dblClick(approve);
    slow.release();
    await screen.findByText('Approved: Cat now holds the shift.');
    expect(posts(seen)).toHaveLength(1);
  });

  it('AC-37 approves a request a check fails at Override only with override and a reason', async () => {
    const seen = as(['trade.approve', 'rule.override'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ mayOverride: true, requests: withReport(overridable) })),
      [approvePath]: () =>
        json({ listing: { ...pending, state: 'approved' }, report: overridable }),
    });
    decide();
    const button = await screen.findByRole('button', { name: 'Approve with override' });
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
    expect(screen.getByText('Rest between duties: 8 hours, limit 11 hours')).toBeInTheDocument();
    const reason = screen.getByLabelText('Reason (needed to override)');
    await userEvent.type(reason, '   ');
    await userEvent.click(button);
    expect(await screen.findByText('Please give a reason.')).toBeInTheDocument();
    expect(reason).toHaveFocus();
    expect(posts(seen)).toHaveLength(0);
    await userEvent.type(reason, 'Short-staffed');
    await userEvent.click(button);
    await screen.findByText('Approved: Cat now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([
      { requestId: catsRequest.id, override: true, reason: 'Short-staffed' },
    ]);
  });

  it('AC-37 tells an approver without Rule Override that they cannot override', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision({ requests: withReport(overridable) })),
    });
    decide();
    const button = await screen.findByRole('button', { name: 'Approve with override' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(button).toHaveAccessibleDescription(
      'A rule needs an override, which needs the Rule Override permission.',
    );
    await userEvent.type(screen.getByLabelText('Reason (needed to override)'), 'Please');
    await userEvent.click(button);
    expect(posts(seen)).toHaveLength(0);
  });

  it('AC-38 offers no approval of a request a check blocks, and shows why', async () => {
    as(['trade.approve', 'rule.override'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ mayOverride: true, requests: withReport(blocked) })),
    });
    decide();
    expect(
      await screen.findByText('Continuous duty: 20 hours, limit 12 hours'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reject' })).toBeInTheDocument();
  });

  it('AC-38 shows the checks a refused approval carries', async () => {
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [approvePath]: () => apiError(409, 'trade_blocked', { report: blocked }),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A rule does not allow this trade. See the checks below.',
    );
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-38 names a failed eligibility check as the requester’s, not the reader’s', async () => {
    const rank: Report = {
      outcome: 'block',
      results: [
        {
          rule: 'eligibility',
          side: 'taker',
          severity: 'block',
          passed: false,
          detail: 'rank',
          actual: '1',
          limit: '2',
        },
      ],
    };
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision({ requests: withReport(rank) })),
    });
    decide();
    expect(
      await screen.findByText(
        "Eligibility: their rank is below the shift's minimum — PN, limit RN",
      ),
    ).toBeInTheDocument();
  });

  it('AC-39 rejects a request with a reason', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [rejectPath]: () => json({ ...listing, state: 'open' }),
    });
    decide();
    await userEvent.type(await screen.findByLabelText('Reason (optional)'), 'Needed here');
    await userEvent.click(screen.getByRole('button', { name: 'Reject' }));
    const done = await screen.findByText('Rejected: the shift is offered again.');
    await waitFor(() => {
      expect(done).toHaveFocus();
    });
    expect(posts(seen).map((r) => r.body)).toEqual([
      { requestId: catsRequest.id, reason: 'Needed here' },
    ]);
  });

  it('AC-39 rejects a request without a reason', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [rejectPath]: () => json({ ...listing, state: 'open' }),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Reject' }));
    await screen.findByText('Rejected: the shift is offered again.');
    expect(posts(seen).map((r) => r.body)).toEqual([{ requestId: catsRequest.id }]);
  });

  it('AC-36 approves one of a vacancy’s requests, and offers no rejection', async () => {
    const vacancy = { ...listing, kind: 'vacancy' as const };
    const deesRequest = {
      ...catsRequest,
      id: '00000000-0000-4000-8000-000000000082',
      requester: dee,
    };
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () =>
        json(
          decision({
            listing: vacancy,
            shift: vein(annMorning.id, morning, 2, null),
            requests: [catsRequest, deesRequest],
          }),
        ),
      [approvePath]: () => json({ listing: { ...vacancy, state: 'approved' }, report: pass }),
    });
    decide();
    expect(
      await screen.findByText('A vacancy: approving a request gives it the shift.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reject' })).not.toBeInTheDocument();
    expect(screen.getByLabelText('Reason for Cat (optional)')).toBeInTheDocument();
    expect(screen.getByLabelText('Reason for Dee (optional)')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Approve Dee' }));
    await screen.findByText('Approved: Dee now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([{ requestId: deesRequest.id }]);
  });

  it('AC-52 says someone got there first, though the request is gone on reload', async () => {
    let decided = false;
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () =>
        json(
          decided
            ? decision({ listing: { ...pending, state: 'approved' }, requests: [] })
            : decision(),
        ),
      [approvePath]: () => {
        decided = true;
        return apiError(409, 'already_decided');
      },
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve' }));
    expect(await screen.findByText('Traded')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Someone else got there first. The view has been refreshed.',
    );
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('AC-55 says a decision after the cutoff found the listing expired', async () => {
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [approvePath]: () => apiError(409, 'expired'),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve' }));
    expect(
      await screen.findByText('The cutoff passed before you decided, so the listing has expired.'),
    ).toBeInTheDocument();
  });

  it('AC-55 says a rejection after the cutoff found the listing expired, in Thai', async () => {
    setLanguage('th');
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [rejectPath]: () => apiError(409, 'expired'),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'ไม่อนุมัติ' }));
    expect(
      await screen.findByText('เลยเวลาปิดรับก่อนที่คุณจะตัดสิน ประกาศนี้จึงหมดอายุแล้ว'),
    ).toBeInTheDocument();
  });

  it('AC-33 says a listing not routed to the approver is not theirs to decide', async () => {
    as(['trade.approve'], { [`GET ${decisionPath}`]: () => apiError(403, 'forbidden') });
    decide();
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
  });

  it('AC-36 says a listing that does not exist is not found', async () => {
    as(['trade.approve'], { [`GET ${decisionPath}`]: () => apiError(404, 'not_found') });
    decide();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This listing does not exist, or it is not yours to decide.',
    );
  });

  it('AC-36 says a missing or malformed listing is not found, without asking for it', async () => {
    for (const path of ['/approvals/decide', '/approvals/decide?listing=nope']) {
      const seen = as(['trade.approve'], {});
      const { unmount } = renderAt(<DecisionScreen />, path);
      expect(
        await screen.findByText('This listing does not exist, or it is not yours to decide.'),
      ).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Back to approvals' })).toHaveAttribute(
        'href',
        '/approvals',
      );
      expect(seen.some((r) => r.path.startsWith('/api/v1/listings/'))).toBe(false);
      unmount();
    }
  });

  it('AC-36 shows why the organisation could not be read, rather than a blank page', async () => {
    as(['trade.approve'], {
      'GET /api/v1/org': () => apiError(403, 'forbidden'),
      [`GET ${decisionPath}`]: () => json(decision()),
    });
    decide();
    expect(await screen.findByText('You are not allowed to do this.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('AC-36 says when the organisation’s time zone cannot be read, without failing', async () => {
    as(['trade.approve'], {
      'GET /api/v1/org': () =>
        json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'en', timeZone: 'Mars/Olympus' }),
      [`GET ${decisionPath}`]: () => json(decision()),
    });
    decide();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The hospital’s time zone, Mars/Olympus, cannot be read',
    );
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('AC-37 clears the request for a reason as soon as one is typed', async () => {
    as(['trade.approve', 'rule.override'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ mayOverride: true, requests: withReport(overridable) })),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve with override' }));
    const reason = screen.getByLabelText('Reason (needed to override)');
    expect(await screen.findByText('Please give a reason.')).toBeInTheDocument();
    expect(reason).toHaveAttribute('aria-invalid', 'true');
    await userEvent.type(reason, 'S');
    expect(screen.queryByText('Please give a reason.')).not.toBeInTheDocument();
    expect(reason).not.toHaveAttribute('aria-invalid');
  });
});

describe('AC-32 posting a vacancy', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const surgery = {
    id: '00000000-0000-4000-8000-000000000004',
    parentId: root.id,
    name: 'Surgery',
    boundary: true,
  };
  const elsewhere: ShiftType = {
    ...morning,
    id: '00000000-0000-4000-8000-000000000021',
    code: 'ผ',
    label: 'Surgery morning',
    unitId: surgery.id,
  };

  // offer serves the vacancy screen to Paula, who may post at Medicine.
  function offer(replies: Record<string, Reply>) {
    return serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: paula,
            grants: [{ unitId: medicine.id, permissions: ['vacancy.post'] }],
          }),
        ),
      'GET /api/v1/units': () => json([...units, surgery]),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning, elsewhere]),
      ...replies,
    });
  }

  const posted = vein('00000000-0000-4000-8000-000000000064', morning, 20, null);
  const postPath = `POST /api/v1/units/${ward.id}/vacancies`;
  const answer = () =>
    json({ listing: { ...listing, kind: 'vacancy', shiftId: posted.id }, shift: posted }, 201);

  async function fill() {
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('Date'), '2026-11-20');
    await userEvent.selectOptions(screen.getByLabelText('Shift type'), morning.id ?? '');
  }

  it('AC-32 posts a vacancy at the lowest rank by default and opens it', async () => {
    const seen = offer({ [postPath]: answer });
    await fill();
    expect(screen.getByRole('option', { name: 'Lowest rank (PN)' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    await waitFor(() => {
      expect(router.push).toHaveBeenCalledWith(`/shifts/detail?id=${posted.id}`);
    });
    expect(posts(seen).map((r) => r.body)).toEqual([
      { date: '2026-11-20', shiftTypeId: morning.id },
    ]);
  });

  it('AC-32 posts a vacancy at a chosen minimum rank', async () => {
    const seen = offer({ [postPath]: answer });
    await fill();
    await userEvent.selectOptions(screen.getByLabelText('Minimum rank'), 'RN');
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    await waitFor(() => {
      expect(posts(seen).map((r) => r.body)).toEqual([
        { date: '2026-11-20', shiftTypeId: morning.id, minRankId: nursing.ranks[1]?.id },
      ]);
    });
  });

  it('AC-32 offers only the units where the person may post, and their shift types', async () => {
    offer({});
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    expect(screen.queryByRole('option', { name: /Surgery/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('option', { name: /Wattana/ })).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    expect(screen.getByRole('option', { name: 'ช Morning' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'ผ Surgery morning' })).not.toBeInTheDocument();
  });

  it('AC-32 asks for what is missing without asking the API', async () => {
    const seen = offer({});
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Choose a unit, a date and a shift type.',
    );
    expect(posts(seen)).toHaveLength(0);
  });

  it('AC-32 moves to the first missing field and marks each missing one', async () => {
    offer({});
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    const submit = screen.getByRole('button', { name: 'Post the vacancy' });
    await userEvent.click(submit);
    const unit = screen.getByLabelText('Unit');
    await waitFor(() => {
      expect(unit).toHaveFocus();
    });
    for (const label of ['Unit', 'Date', 'Shift type']) {
      expect(screen.getByLabelText(label)).toHaveAttribute('aria-invalid', 'true');
      expect(screen.getByLabelText(label)).toHaveAccessibleDescription(
        'Choose a unit, a date and a shift type.',
      );
    }
    await userEvent.selectOptions(unit, ward.id);
    await userEvent.click(submit);
    await waitFor(() => {
      expect(screen.getByLabelText('Date')).toHaveFocus();
    });
    expect(unit).not.toHaveAttribute('aria-invalid');
    await userEvent.type(screen.getByLabelText('Date'), '2026-11-20');
    await userEvent.click(submit);
    await waitFor(() => {
      expect(screen.getByLabelText('Shift type')).toHaveFocus();
    });
    expect(screen.getByLabelText('Minimum rank')).not.toHaveAttribute('aria-invalid');
  });

  it('AC-32 shows a refused vacancy in the reader’s words', async () => {
    offer({ [postPath]: () => apiError(409, 'roster_not_published') });
    await fill();
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "The unit's roster for that month is not published yet.",
    );
    expect(router.push).not.toHaveBeenCalled();
  });
});

describe('AC-40 an emergency reassignment', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const candidatesPath = `GET /api/v1/shifts/${annMorning.id}/candidates`;
  const reassignPath = `POST /api/v1/shifts/${annMorning.id}/reassign`;
  const overlap: Report = {
    outcome: 'block',
    results: [{ rule: 'overlap', side: 'taker', severity: 'block', passed: false }],
  };

  function reassignAs(permissions: Permissions, replies: Record<string, Reply>) {
    return as(permissions, { [`GET ${veinPath()}`]: () => json(detail()), ...replies });
  }

  function open() {
    renderAt(<ReassignScreen />, `/shifts/reassign?id=${annMorning.id}`);
  }

  it('AC-40 reassigns the shift to a candidate every check passes, with a reason', async () => {
    const seen = reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: pass }] }),
      [reassignPath]: () =>
        json({ shift: { ...annMorning, holder: dee, status: 'traded' }, report: pass }),
    });
    open();
    expect(await screen.findByText(`Held by ${ann.name}`)).toBeInTheDocument();
    await userEvent.click(await screen.findByRole('radio', { name: /Dee/ }));
    await userEvent.type(screen.getByLabelText('Reason'), ' Ann is sick ');
    await userEvent.click(screen.getByRole('button', { name: 'Reassign' }));
    const done = await screen.findByText('Reassigned: Dee now holds the shift.');
    await waitFor(() => {
      expect(done).toHaveFocus();
    });
    expect(posts(seen).map((r) => r.body)).toEqual([{ personId: dee.id, reason: 'Ann is sick' }]);
  });

  it('AC-40 names each candidate’s choice by their name, described by their checks', async () => {
    reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({
          mayOverride: false,
          candidates: [
            { person: dee, report: pass },
            { person: cat, report: blocked },
          ],
        }),
    });
    open();
    const deeChoice = await screen.findByRole('radio', { name: 'Dee' });
    expect(deeChoice).toHaveAccessibleDescription(expect.stringContaining('Every check passes'));
    expect(screen.getByRole('radio', { name: 'Cat' })).toHaveAccessibleDescription(
      expect.stringContaining('A rule does not allow it'),
    );
  });

  it('AC-40 asks for a person and a reason without asking the API', async () => {
    const seen = reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: pass }] }),
    });
    open();
    const submit = await screen.findByRole('button', { name: 'Reassign' });
    await userEvent.click(submit);
    expect(await screen.findByText('Choose who takes the shift.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('radio', { name: /Dee/ }));
    const reason = screen.getByLabelText('Reason');
    await userEvent.type(reason, '  ');
    await userEvent.click(submit);
    expect(await screen.findByText('Please give a reason.')).toBeInTheDocument();
    expect(reason).toHaveFocus();
    expect(posts(seen)).toHaveLength(0);
  });

  it('AC-40 needs an override for a candidate a check blocks', async () => {
    const seen = reassignAs(['shift.reassign', 'rule.override'], {
      [candidatesPath]: () =>
        json({ mayOverride: true, candidates: [{ person: cat, report: blocked }] }),
      [reassignPath]: () =>
        json({ shift: { ...annMorning, holder: cat, status: 'traded' }, report: blocked }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Cat/ }));
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Reason'), 'No one else');
    await userEvent.click(screen.getByRole('button', { name: 'Reassign with override' }));
    await screen.findByText('Reassigned: Cat now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([
      { personId: cat.id, reason: 'No one else', override: true },
    ]);
  });

  it('AC-40 offers no override to an approver without Rule Override', async () => {
    const seen = reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: cat, report: overridable }] }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Cat/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'No one else');
    const submit = screen.getByRole('button', { name: 'Reassign with override' });
    expect(submit).toHaveAttribute('aria-disabled', 'true');
    expect(submit).toHaveAccessibleDescription(
      'A rule needs an override, which needs the Rule Override permission.',
    );
    await userEvent.click(submit);
    expect(posts(seen)).toHaveLength(0);
  });

  it('AC-40 offers no reassignment to a candidate on an overlapping shift', async () => {
    const seen = reassignAs(['shift.reassign', 'rule.override'], {
      [candidatesPath]: () =>
        json({ mayOverride: true, candidates: [{ person: cat, report: overlap }] }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Cat/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'No one else');
    const submit = screen.getByRole('button', { name: 'Reassign' });
    expect(submit).toHaveAttribute('aria-disabled', 'true');
    expect(submit).toHaveAccessibleDescription('No override puts a person on two shifts at once.');
    await userEvent.click(submit);
    expect(posts(seen)).toHaveLength(0);
  });

  it('AC-40 shows the eligibility checks a refused reassignment carries', async () => {
    const outside: Report = {
      outcome: 'block',
      results: [
        {
          rule: 'eligibility',
          side: 'taker',
          severity: 'block',
          passed: false,
          detail: 'boundary',
          actual: root.id,
          limit: medicine.id,
        },
      ],
    };
    reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: pass }] }),
      [reassignPath]: () => apiError(409, 'not_eligible', { report: outside }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Dee/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'Ann is sick');
    await userEvent.click(screen.getByRole('button', { name: 'Reassign' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/not eligible/);
    expect(
      screen.getByText('Eligibility: outside their trading boundary — Wattana, limit Medicine'),
    ).toBeInTheDocument();
  });

  it('AC-40 says when the shift is not yet inside its cutoff', async () => {
    reassignAs(['shift.reassign'], { [candidatesPath]: () => apiError(409, 'not_urgent') });
    open();
    expect(
      await screen.findByText("This shift's cutoff has not been reached: it can still be traded."),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reassign/ })).not.toBeInTheDocument();
  });

  it('AC-40 says a missing or malformed shift is not found, and leads back to the shifts', async () => {
    for (const path of ['/shifts/reassign', '/shifts/reassign?id=nope']) {
      const seen = as(['shift.reassign'], {});
      const { unmount } = renderAt(<ReassignScreen />, path);
      expect(
        await screen.findByText('This shift does not exist, or it is not yours to see.'),
      ).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Back to the shift' })).toHaveAttribute(
        'href',
        '/shifts',
      );
      expect(seen.some((r) => r.path.startsWith('/api/v1/shifts/'))).toBe(false);
      unmount();
    }
  });
});
