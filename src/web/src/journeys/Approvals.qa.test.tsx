import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Track } from '@/lib/api/types';
import type { Session } from '@/lib/api/client';
import type { Approval, Decision, Report, TradeRequest } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, morning, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { router } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import {
  blocked,
  cat,
  catsRequest,
  listing,
  overridable,
  pass,
  trade,
  tradePath,
} from '@/test/trades';
import { annMorning, detail, vein, veinPath } from '@/test/veins';
import { ApprovalsScreen } from '@/features/approvals/ApprovalsScreen';
import { DecisionScreen } from '@/features/approvals/DecisionScreen';
import { ReassignScreen } from '@/features/approvals/ReassignScreen';
import { VacancyScreen } from '@/features/approvals/VacancyScreen';
import { VeinDetailScreen } from '@/features/shifts/VeinDetailScreen';

// QA acceptance tests for VEIN-095, written from the story's ACs and the
// API contract (openapi.json), beside the developer's Approvals.test.tsx.

const paula = { id: '00000000-0000-4000-8000-000000000039', staffId: 'P0009', name: 'Paula' };
const dee = { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' };
const pending = { ...listing, state: 'pending' as const, pickedRequestId: catsRequest.id };
const vacancyListing = { ...listing, kind: 'vacancy' as const };
const decisionPath = `GET /api/v1/listings/${listing.id}/decision`;
const approvePath = `POST /api/v1/listings/${listing.id}/approve`;
const rejectPath = `POST /api/v1/listings/${listing.id}/reject`;
const candidatesPath = `GET /api/v1/shifts/${annMorning.id}/candidates`;
const reassignPath = `POST /api/v1/shifts/${annMorning.id}/reassign`;

type Permissions = Session['grants'][number]['permissions'];

function as(
  permissions: Permissions,
  replies: Record<string, Reply>,
  unitId = ward.id,
  tracks: Track[] = [nursing],
) {
  return serve({
    'GET /api/v1/session': () =>
      json(session({ person: paula, grants: [{ unitId, permissions }], units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json(tracks),
    'GET /api/v1/shift-types': () => json([morning]),
    ...replies,
  });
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

const deesRequest: TradeRequest = {
  ...catsRequest,
  id: '00000000-0000-4000-8000-000000000082',
  requester: dee,
};

function vacancyDecision(requests: TradeRequest[], mayOverride = false): Decision {
  return decision({
    listing: vacancyListing,
    shift: vein(annMorning.id, morning, 2, null),
    requests,
    mayOverride,
  });
}

function decide() {
  renderAt(<DecisionScreen />, `/approvals/decide?listing=${listing.id}`);
}

function posts<T extends { method: string }>(seen: T[]): T[] {
  return seen.filter((r) => r.method === 'POST');
}

describe('VEIN-095 QA: the approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-33/a vacancy with one request reads in the singular and leads to its decision', async () => {
    const approvals: Approval[] = [
      { listing: vacancyListing, shift: vein(annMorning.id, morning, 2, null), requests: 1 },
    ];
    as(['trade.approve'], {
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    const row = await screen.findByText('Ward 5 · Vacancy · 1 request');
    expect(row.closest('a')).toHaveAttribute('href', `/approvals/decide?listing=${listing.id}`);
  });

  it('AC-33/a person who may only post vacancies is told they approve nothing and is not asked for a queue', async () => {
    const seen = as(['vacancy.post'], {});
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('You do not approve trades.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Post a vacancy' })).toHaveAttribute(
      'href',
      '/vacancies/new',
    );
    expect(seen.some((r) => r.path === '/api/v1/approvals')).toBe(false);
  });
});

describe('VEIN-095 QA: a decision', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-36/a listing already approved offers neither approval nor rejection', async () => {
    as(['trade.approve'], {
      [decisionPath]: () =>
        json(decision({ listing: { ...pending, state: 'approved' }, requests: [] })),
    });
    decide();
    expect(await screen.findByText('Traded')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve|Reject/ })).not.toBeInTheDocument();
  });

  it('AC-36/an approval answered with the API’s listing and report says who holds the shift', async () => {
    const seen = as(['trade.approve'], {
      [decisionPath]: () => json(vacancyDecision([catsRequest])),
      [approvePath]: () =>
        json({ listing: { ...vacancyListing, state: 'approved' }, report: pass }),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve Cat' }));
    expect(await screen.findByText('Approved: Cat now holds the shift.')).toBeInTheDocument();
    expect(posts(seen).map((r) => [r.path, r.body])).toEqual([
      [`/api/v1/listings/${listing.id}/approve`, { requestId: catsRequest.id }],
    ]);
  });

  it('AC-37/in a vacancy, a request at Override offers only approval with override, beside a plain approval of a passing one', async () => {
    const seen = as(['trade.approve', 'rule.override'], {
      [decisionPath]: () =>
        json(vacancyDecision([{ ...catsRequest, report: overridable }, { ...deesRequest }], true)),
      [approvePath]: () =>
        json({ listing: { ...vacancyListing, state: 'approved' }, report: overridable }),
    });
    decide();
    const override = await screen.findByRole('button', { name: 'Approve Cat with override' });
    expect(screen.queryByRole('button', { name: 'Approve Cat' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve Dee' })).toBeInTheDocument();
    await userEvent.click(override);
    expect(await screen.findByText('Please give a reason.')).toBeInTheDocument();
    expect(posts(seen)).toHaveLength(0);
    await userEvent.type(
      screen.getByLabelText('Reason for Cat (needed to override)'),
      'Short-staffed',
    );
    await userEvent.click(override);
    await screen.findByText('Approved: Cat now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([
      { requestId: catsRequest.id, override: true, reason: 'Short-staffed' },
    ]);
  });

  it('AC-37/an override the API refuses for want of Rule Override says so', async () => {
    as(['trade.approve', 'rule.override'], {
      [decisionPath]: () =>
        json(decision({ mayOverride: true, requests: [{ ...catsRequest, report: overridable }] })),
      [approvePath]: () => apiError(403, 'override_not_allowed', { report: overridable }),
    });
    decide();
    await userEvent.type(
      await screen.findByLabelText('Reason (needed to override)'),
      'Short-staffed',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Approve with override' }));
    expect(
      await screen.findByText('Overriding a rule needs the Rule Override permission.'),
    ).toBeInTheDocument();
  });

  it('AC-38/in a vacancy, a blocked request cannot be approved and shows why, while another can', async () => {
    as(['trade.approve', 'rule.override'], {
      [decisionPath]: () =>
        json(vacancyDecision([{ ...catsRequest, report: blocked }, deesRequest], true)),
    });
    decide();
    expect(
      await screen.findByText('Continuous duty: 20 hours, limit 12 hours'),
    ).toBeInTheDocument();
    expect(screen.getByText('⛔ A rule does not allow it')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve Cat/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve Dee' })).toBeInTheDocument();
  });

  it('AC-39/a rejection reason stops at the API’s 500 characters', async () => {
    const seen = as(['trade.approve'], {
      [decisionPath]: () => json(decision()),
      [rejectPath]: () => json({ ...listing, state: 'open' }),
    });
    decide();
    const reason = await screen.findByLabelText('Reason (optional)');
    expect(reason).toHaveAttribute('maxLength', '500');
    reason.focus();
    await userEvent.paste('x'.repeat(501));
    await userEvent.click(screen.getByRole('button', { name: 'Reject' }));
    await screen.findByText('Rejected: the shift is offered again.');
    expect(posts(seen).map((r) => r.body)).toEqual([
      { requestId: catsRequest.id, reason: 'x'.repeat(500) },
    ]);
  });

  it('AC-55/an override approval after the cutoff says the listing expired', async () => {
    as(['trade.approve', 'rule.override'], {
      [decisionPath]: () =>
        json(decision({ mayOverride: true, requests: [{ ...catsRequest, report: overridable }] })),
      [approvePath]: () => apiError(409, 'expired'),
    });
    decide();
    await userEvent.type(
      await screen.findByLabelText('Reason (needed to override)'),
      'Short-staffed',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Approve with override' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The cutoff passed before you decided, so the listing has expired.',
    );
  });

  it('AC-55/a listing found expired on opening offers no decision', async () => {
    as(['trade.approve'], {
      [decisionPath]: () =>
        json(decision({ listing: { ...pending, state: 'expired' }, requests: [] })),
    });
    decide();
    expect(await screen.findByText('Expired')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve|Reject/ })).not.toBeInTheDocument();
  });
});

describe('VEIN-095 QA: posting a vacancy', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-32/the default minimum rank is the track’s lowest level, whatever order the ranks come in', async () => {
    const reversed: Track = { ...nursing, ranks: [...nursing.ranks].reverse() };
    const posted = vein('00000000-0000-4000-8000-000000000064', morning, 20, null);
    const seen = as(
      ['vacancy.post'],
      {
        [`POST /api/v1/units/${ward.id}/vacancies`]: () =>
          json({ listing: { ...vacancyListing, shiftId: posted.id }, shift: posted }, 201),
      },
      ward.id,
      [reversed],
    );
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('Date'), '2026-11-20');
    await userEvent.selectOptions(screen.getByLabelText('Shift type'), morning.id ?? '');
    expect(screen.getByRole('option', { name: 'Lowest rank (PN)' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'PN' })).not.toBeInTheDocument();
    expect(screen.getByRole('option', { name: 'RN' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    await waitFor(() => {
      expect(router.push).toHaveBeenCalledWith(`/shifts/detail?id=${posted.id}`);
    });
    expect(posts(seen).map((r) => r.body)).toEqual([
      { date: '2026-11-20', shiftTypeId: morning.id },
    ]);
  });

  it('AC-32/a person who may post nowhere is told so and offered no form', async () => {
    as(['trade.approve'], {});
    renderAt(<VacancyScreen />, '/vacancies/new');
    expect(await screen.findByText('You may not post a vacancy at any unit.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Post the vacancy' })).not.toBeInTheDocument();
  });
});

describe('VEIN-095 QA: an emergency reassignment', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  function reassignAs(permissions: Permissions, replies: Record<string, Reply>) {
    return as(permissions, { [`GET ${veinPath()}`]: () => json(detail()), ...replies });
  }

  function open() {
    renderAt(<ReassignScreen />, `/shifts/reassign?id=${annMorning.id}`);
  }

  it('AC-40/every candidate is shown with their rule results before one is chosen', async () => {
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
    expect(await screen.findByRole('radio', { name: 'Dee' })).toHaveAccessibleDescription(
      expect.stringContaining('✅ Every check passes'),
    );
    expect(screen.getByRole('radio', { name: 'Cat' })).toHaveAccessibleDescription(
      expect.stringContaining('⛔ A rule does not allow it'),
    );
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-40/a candidate with only warnings is reassigned without an override', async () => {
    const warned: Report = {
      outcome: 'warn',
      results: [{ rule: 'week', side: 'taker', severity: 'warn', passed: false }],
    };
    const seen = reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: warned }] }),
      [reassignPath]: () =>
        json({ shift: { ...annMorning, holder: dee, status: 'traded' }, report: warned }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Dee/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'Ann is sick');
    expect(
      screen.queryByRole('button', { name: 'Reassign with override' }),
    ).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Reassign' }));
    await screen.findByText('Reassigned: Dee now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([{ personId: dee.id, reason: 'Ann is sick' }]);
  });

  it('AC-40/a reason is required even when every check passes, and stops at 500 characters', async () => {
    const seen = reassignAs(['shift.reassign'], {
      [candidatesPath]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: pass }] }),
      [reassignPath]: () =>
        json({ shift: { ...annMorning, holder: dee, status: 'traded' }, report: pass }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Dee/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Reassign' }));
    expect(await screen.findByText('Please give a reason.')).toBeInTheDocument();
    expect(posts(seen)).toHaveLength(0);
    const reason = screen.getByLabelText('Reason');
    expect(reason).toHaveAttribute('maxLength', '500');
    reason.focus();
    await userEvent.paste('y'.repeat(501));
    await userEvent.click(screen.getByRole('button', { name: 'Reassign' }));
    await screen.findByText('Reassigned: Dee now holds the shift.');
    expect(posts(seen).map((r) => r.body)).toEqual([{ personId: dee.id, reason: 'y'.repeat(500) }]);
  });

  it('AC-40/an override the API refuses for want of Rule Override says so', async () => {
    reassignAs(['shift.reassign', 'rule.override'], {
      [candidatesPath]: () =>
        json({ mayOverride: true, candidates: [{ person: cat, report: overridable }] }),
      [reassignPath]: () => apiError(403, 'override_not_allowed', { report: overridable }),
    });
    open();
    await userEvent.click(await screen.findByRole('radio', { name: /Cat/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'No one else');
    await userEvent.click(screen.getByRole('button', { name: 'Reassign with override' }));
    expect(
      await screen.findByText('Overriding a rule needs the Rule Override permission.'),
    ).toBeInTheDocument();
  });

  it('AC-40/a shift with no one to choose from says so', async () => {
    reassignAs(['shift.reassign'], {
      [candidatesPath]: () => json({ mayOverride: false, candidates: [] }),
    });
    open();
    expect(await screen.findByText('No one can be reassigned this shift.')).toBeInTheDocument();
  });
});

describe('VEIN-095 QA: the trade panel leads to reassignment', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const surgery = {
    id: '00000000-0000-4000-8000-000000000004',
    parentId: root.id,
    name: 'Surgery',
    boundary: true,
  };

  function reassigner(unitId: string) {
    return serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: paula,
            units: [ward.id],
            grants: [{ unitId, permissions: ['shift.reassign'] }],
          }),
        ),
      'GET /api/v1/units': () => json([...units, surgery]),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      [`GET ${veinPath()}`]: () => json(detail()),
      [`GET ${tradePath()}`]: () => json(trade({ cutoffAt: '2020-01-01T08:00:00+07:00' })),
    });
  }

  function show() {
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
  }

  it('AC-40/a reassign grant at another branch does not lead to reassigning this shift', async () => {
    reassigner(surgery.id);
    show();
    expect(await screen.findByText(/Trading stops at/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Reassign/ })).not.toBeInTheDocument();
  });

  it('AC-40/a reassign grant at the shift’s own unit, its ID in capitals, leads to reassigning it', async () => {
    reassigner(ward.id.toUpperCase());
    show();
    expect(
      await screen.findByRole('link', { name: 'Reassign this shift in an emergency' }),
    ).toHaveAttribute('href', `/shifts/reassign?id=${annMorning.id}`);
  });

  it('AC-40/a reassign grant at the organisation root covers the shift', async () => {
    reassigner(root.id);
    show();
    expect(
      await screen.findByRole('link', { name: 'Reassign this shift in an emergency' }),
    ).toBeInTheDocument();
    expect(medicine.parentId).toBe(root.id);
  });
});
