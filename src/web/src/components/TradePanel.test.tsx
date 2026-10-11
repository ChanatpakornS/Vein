import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { medicine, morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann } from '../test/roster';
import { serve, session } from '../test/session';
import {
  blocked,
  cat,
  catsAsk,
  catsRequest,
  listing,
  overridable,
  pass,
  trade,
  tradePath,
} from '../test/trades';
import { annMorning, detail, veinPath } from '../test/veins';
import { VeinDetailScreen } from '../screens/VeinDetailScreen';

// openAs serves Ann's morning's page to person, and the given replies.
function openAs(person: { id: string; name: string }, replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () =>
      json(session({ person: { ...person, staffId: 'N0009' }, units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    [`GET ${veinPath()}`]: () => json(detail()),
    ...replies,
  });
}

function show() {
  renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
}

// eligibility is a failed eligibility check; a test adds which and its values.
const eligibility = {
  rule: 'eligibility',
  side: 'taker',
  severity: 'block',
  passed: false,
} as const;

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

describe('AC-26 to AC-30 the trade panel', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-26 lets the holder offer the shift with an on-top amount and a reason', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => json(listing, 201),
    });
    show();
    await userEvent.type(await screen.findByLabelText(/On top of the shift/), '500');
    await userEvent.type(screen.getByLabelText('Reason (optional)'), 'Family');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ onTop: 500, reason: 'Family' });
    });
  });

  it('AC-26 sends neither on-top nor reason when the holder gives none', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => json(listing, 201),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({});
    });
  });

  it('AC-26 asks for a reason where one is required, and hides on-top where it is off', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ canRelease: true, toggles: { reasonRequired: true, onTop: false } })),
    });
    show();
    expect(await screen.findByLabelText('Reason')).toBeRequired();
    expect(screen.queryByLabelText(/On top of the shift/)).not.toBeInTheDocument();
  });

  it('AC-27 shows a refused release in the reader’s words', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => apiError(409, 'already_listed'),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Offer this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('This shift is already listed.');
  });

  it('AC-28 shows Cat her own checks before she requests the shift', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () =>
        json({ request: catsRequest, report: pass }, 201),
    });
    show();
    expect(await screen.findByText('✅ Every check passes')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Request this shift' }));
    await waitFor(() => {
      expect(seen.some((r) => r.method === 'POST' && r.path.endsWith('/requests'))).toBe(true);
    });
  });

  it('AC-25 greys Request for a person a check blocks, with the failing check', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: blocked, canRequest: false })),
    });
    show();
    expect(await screen.findByRole('button', { name: 'Request this shift' })).toBeDisabled();
    expect(screen.getByText('⛔ A rule does not allow it')).toBeInTheDocument();
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-25 names a failed eligibility check, and a holder’s failing check as the holder’s', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing,
            canRequest: false,
            myReport: {
              outcome: 'block',
              results: [
                {
                  rule: 'eligibility',
                  side: 'taker',
                  severity: 'block',
                  passed: false,
                  detail: 'rank',
                  limit: '2',
                  actual: '1',
                },
                {
                  rule: 'trade_quota',
                  side: 'holder',
                  severity: 'block',
                  passed: false,
                  measure: 'count',
                  limit: '4',
                  actual: '5',
                },
              ],
            },
          }),
        ),
    });
    show();
    expect(
      await screen.findByText("Eligibility: your rank is below the shift's minimum — PN, limit RN"),
    ).toBeInTheDocument();
    expect(screen.getByText('For the holder: Trades this month: 5, limit 4')).toBeInTheDocument();
  });

  it('AC-25 names the tracks, units and levels a failed eligibility check compares', async () => {
    const other = '00000000-0000-4000-8000-000000000019';
    openAs(cat, {
      'GET /api/v1/tracks': () => json([nursing, { id: other, name: 'Pharmacy', ranks: [] }]),
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing,
            canRequest: false,
            myReport: {
              outcome: 'block',
              results: [
                { ...eligibility, detail: 'track', limit: nursing.id, actual: other },
                { ...eligibility, detail: 'boundary', limit: medicine.id, actual: ward.id },
                { ...eligibility, detail: 'level', limit: '2', actual: '1' },
              ],
            },
          }),
        ),
    });
    show();
    expect(
      await screen.findByText("Eligibility: another profession's shift — Pharmacy, limit Nursing"),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Eligibility: outside your trading boundary — Ward 5, limit Medicine'),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Eligibility: above your unit's level — unit level 1, limit unit level 2"),
    ).toBeInTheDocument();
  });

  it('AC-25 reads a failed eligibility check’s values in Thai', async () => {
    setLanguage('th');
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing,
            canRequest: false,
            myReport: {
              outcome: 'block',
              results: [{ ...eligibility, detail: 'rank', limit: '2', actual: '1' }],
            },
          }),
        ),
    });
    show();
    expect(
      await screen.findByText('คุณสมบัติ: ระดับของคุณต่ำกว่าระดับขั้นต่ำของเวร — PN เกณฑ์ RN'),
    ).toBeInTheDocument();
  });

  it('AC-28 lets Cat withdraw her request', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myRequest: catsAsk })),
      [`POST /api/v1/requests/${catsRequest.id}/withdraw`]: () =>
        json({ ...catsRequest, state: 'withdrawn' }),
    });
    show();
    expect(await screen.findByText('You asked for this shift.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Withdraw my request' }));
    await waitFor(() => {
      expect(seen.some((r) => r.path.endsWith('/withdraw'))).toBe(true);
    });
  });

  it('AC-29 shows the holder each request with its outcome, and picks one', async () => {
    const dee = {
      ...catsRequest,
      id: '00000000-0000-4000-8000-000000000082',
      requester: { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' },
      report: overridable,
    };
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [catsRequest, dee] })),
      [`POST /api/v1/listings/${listing.id}/pick`]: () =>
        json({ listing: { ...listing, state: 'pending' }, report: pass }),
    });
    show();
    const requests = await screen.findByRole('heading', { name: 'Requests' });
    const list = requests.nextElementSibling as HTMLElement;
    const rows = within(list).getAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('Cat');
    expect(rows[0]).toHaveTextContent('✅ Every check passes');
    expect(rows[1]).toHaveTextContent("🔶 Needs an approver's override");
    expect(rows[1]).toHaveTextContent('Rest between duties: 8 hours, limit 11 hours');
    await userEvent.click(screen.getByRole('button', { name: 'Pick Cat' }));
    await waitFor(() => {
      expect(seen.find((r) => r.path.endsWith('/pick'))?.body).toEqual({
        requestId: catsRequest.id,
      });
    });
  });

  it('AC-29 shows a warning as ⚠️ and lets the holder pick no request a check blocks', async () => {
    const warned = {
      ...catsRequest,
      report: { ...overridable, outcome: 'warn' as const },
    };
    const barred = {
      ...catsRequest,
      id: '00000000-0000-4000-8000-000000000083',
      requester: { id: '00000000-0000-4000-8000-000000000034', name: 'Eve' },
      report: blocked,
    };
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [warned, barred] })),
    });
    show();
    expect(await screen.findByText('⚠️ Passes, with warnings')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Pick Cat' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Pick Eve' })).toBeDisabled();
  });

  it('AC-30 lets the holder cancel the listing', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing })),
      [`POST /api/v1/listings/${listing.id}/cancel`]: () =>
        json({ ...listing, state: 'cancelled' }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel the listing' }));
    await waitFor(() => {
      expect(seen.some((r) => r.path.endsWith('/cancel'))).toBe(true);
    });
  });

  it('AC-30 lets the holder cancel a pending listing, and pick no other', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing: { ...listing, state: 'pending', pickedRequestId: catsRequest.id },
            requests: [{ ...catsRequest, state: 'picked' }],
          }),
        ),
    });
    show();
    expect(await screen.findByText('Waiting for an approver')).toBeInTheDocument();
    expect(screen.getByText('Picked; waiting for an approver')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Pick Cat' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel the listing' })).toBeEnabled();
  });

  it('AC-52 says someone got there first, and shows the listing as it now is', async () => {
    let state: 'open' | 'pending' = 'open';
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({ listing: { ...listing, state }, myReport: pass, canRequest: state === 'open' }),
        ),
      [`POST /api/v1/listings/${listing.id}/requests`]: () => {
        state = 'pending';
        return apiError(409, 'already_decided');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Someone else got there first');
    expect(await screen.findByText('Waiting for an approver')).toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'GET' && r.path === tradePath()).length).toBe(2);
  });

  it('AC-41 shows the failing checks a refused request carries', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () =>
        apiError(409, 'trade_blocked', { report: blocked }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('A rule does not allow this trade');
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-41 shows a refusal and its checks in Thai to a Thai reader', async () => {
    setLanguage('th');
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () =>
        apiError(409, 'trade_blocked', { report: blocked }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'ขอรับเวรนี้' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('กฎไม่อนุญาตให้แลกเวรนี้');
    expect(screen.getByText('เวลาทำงานต่อเนื่อง: 20 ชั่วโมง เกณฑ์ 12 ชั่วโมง')).toBeInTheDocument();
  });
});

describe('AC-21 the detail of a traded shift', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-21 shows the on-top amount of the shift’s listing', async () => {
    openAs(cat, {
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            status: 'open',
            listing: { id: listing.id, kind: 'release', state: 'open', onTop: 500 },
          }),
        ),
      [`GET ${tradePath()}`]: () => json(trade({ listing: { ...listing, onTop: 500 } })),
    });
    show();
    await screen.findByRole('heading', { name: 'History' });
    const onTop = (await screen.findAllByRole('term')).find((dt) => dt.textContent === 'On top');
    expect(onTop?.nextElementSibling).toHaveTextContent('500 baht');
  });

  it('AC-21 names the trade actions in the history', async () => {
    openAs(cat, {
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            history: [
              {
                at: '2026-10-21T09:00:00+07:00',
                action: 'listing.released',
                actor: 'Ann',
                changes: [],
              },
              {
                at: '2026-10-21T10:00:00+07:00',
                action: 'request.created',
                actor: 'Cat',
                changes: [],
              },
              {
                at: '2026-10-21T11:00:00+07:00',
                action: 'listing.picked',
                actor: 'Ann',
                changes: [],
              },
              {
                at: '2026-10-21T12:00:00+07:00',
                action: 'listing.approved',
                actor: 'Dee',
                changes: [],
              },
            ],
          }),
        ),
      [`GET ${tradePath()}`]: () => json(trade()),
    });
    show();
    expect(await screen.findByText('Ann offered this shift for trade')).toBeInTheDocument();
    expect(screen.getByText('Cat asked for this shift')).toBeInTheDocument();
    expect(screen.getByText('Ann picked a request')).toBeInTheDocument();
    expect(screen.getByText('Dee approved the trade')).toBeInTheDocument();
  });

  it('AC-21 shows no trade panel for a Draft’s shift, and asks for none', async () => {
    const seen = openAs(ann, {
      [`GET ${veinPath()}`]: () => json(detail({ rosterStatus: 'draft' })),
    });
    show();
    await screen.findByRole('heading', { name: 'History' });
    expect(screen.queryByRole('heading', { name: 'Trade' })).not.toBeInTheDocument();
    expect(seen.some((r) => r.path === tradePath())).toBe(false);
  });

  it('AC-21 shows no trade panel when the API answers that it is beyond reach', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => apiError(404, 'not_found'),
    });
    show();
    await screen.findByRole('heading', { name: 'History' });
    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: 'Trade' })).not.toBeInTheDocument();
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-21 says a shift not on offer is not offered, to someone who does not hold it', async () => {
    openAs(cat, { [`GET ${tradePath()}`]: () => json(trade()) });
    show();
    expect(await screen.findByText('This shift is not offered for trade.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Offer this shift' })).not.toBeInTheDocument();
  });
});

describe('AC-25 to AC-52 the trade panel, as it answers each change', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-29 shows the holder no trade panel until it knows who is reading', async () => {
    const who = later(() =>
      json(session({ person: { ...ann, staffId: 'N0009' }, units: [ward.id] })),
    );
    openAs(ann, {
      'GET /api/v1/session': who.reply,
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [catsRequest] })),
    });
    show();
    await screen.findByRole('heading', { name: 'History' });
    expect(screen.queryByRole('heading', { name: 'Trade' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
    who.release();
    expect(await screen.findByRole('button', { name: 'Pick Cat' })).toBeEnabled();
    expect(screen.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
  });

  it('AC-29 knows the holder whatever the case of their ID', async () => {
    openAs(
      { ...ann, id: ann.id.toUpperCase() },
      { [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [catsRequest] })) },
    );
    show();
    expect(await screen.findByRole('button', { name: 'Pick Cat' })).toBeEnabled();
  });

  it('AC-25 says why Request is refused when no checks explain it', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, canRequest: false })),
    });
    show();
    const ask = await screen.findByRole('button', { name: 'Request this shift' });
    expect(ask).toHaveAttribute('aria-disabled', 'true');
    expect(ask).toHaveAccessibleDescription('You cannot request this shift.');
    await userEvent.click(ask);
    expect(seen.some((r) => r.method === 'POST')).toBe(false);
  });

  it('AC-28 moves focus to what happened after a request is sent', async () => {
    let asked = false;
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          asked
            ? trade({ listing, myRequest: catsAsk })
            : trade({ listing, myReport: pass, canRequest: true }),
        ),
      [`POST /api/v1/listings/${listing.id}/requests`]: () => {
        asked = true;
        return json({ request: catsAsk, report: pass }, 201);
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveFocus();
    });
    expect(screen.getByRole('status')).toHaveTextContent('Your request is sent.');
  });

  it('AC-26 moves focus to what happened after the holder offers the shift', async () => {
    let listed = false;
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(listed ? trade({ listing }) : trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => {
        listed = true;
        return json(listing, 201);
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveFocus();
    });
    expect(screen.getByRole('status')).toHaveTextContent('Your shift is offered for trade.');
  });

  it('AC-41 says a rule refused the trade, and points at no checks it lacks', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () => apiError(409, 'trade_blocked'),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('A rule does not allow this trade.');
    expect(alert).not.toHaveTextContent('below');
  });

  it('AC-26 asks for a reason without asking the API when only spaces are given', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ canRelease: true, toggles: { reasonRequired: true, onTop: false } })),
    });
    show();
    await userEvent.type(await screen.findByLabelText('Reason'), '   ');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Please give a reason.');
    expect(screen.getByLabelText('Reason')).toHaveAttribute('aria-invalid', 'true');
    expect(seen.some((r) => r.method === 'POST')).toBe(false);
  });

  it('AC-26 offers the shift once, however often the holder submits', async () => {
    const answer = later(() => json(listing, 201));
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: answer.reply,
    });
    show();
    const offer = await screen.findByRole('button', { name: 'Offer this shift' });
    const form = offer.closest('form');
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
      await waitFor(() => {
        expect(offer).toBeDisabled();
      });
      fireEvent.submit(form);
    }
    answer.release();
    await waitFor(() => {
      expect(offer).toBeEnabled();
    });
    expect(seen.filter((r) => r.method === 'POST').length).toBe(1);
  });

  it('AC-28 sends one request for a double click', async () => {
    const answer = later(() => json({ request: catsAsk, report: pass }, 201));
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: answer.reply,
    });
    show();
    await userEvent.dblClick(await screen.findByRole('button', { name: 'Request this shift' }));
    answer.release();
    await screen.findByRole('status');
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Your request is sent.');
    });
    expect(seen.filter((r) => r.method === 'POST').length).toBe(1);
  });

  it('AC-41 hides the panel when a change finds the session has ended', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () => apiError(401, 'no_session'),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: 'Trade' })).not.toBeInTheDocument();
    });
  });

  it('AC-52 says a request that is gone is not found, and shows the panel as it now is', async () => {
    let gone = false;
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(gone ? trade({ listing, canRequest: true }) : trade({ listing, myRequest: catsAsk })),
      [`POST /api/v1/requests/${catsAsk.id}/withdraw`]: () => {
        gone = true;
        return apiError(404, 'not_found');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Withdraw my request' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Not found.');
    expect(await screen.findByRole('button', { name: 'Request this shift' })).toBeEnabled();
    expect(seen.filter((r) => r.method === 'GET' && r.path === tradePath()).length).toBe(2);
  });

  it('AC-52 says the shift is already listed when an offer finds it listed', async () => {
    let listed = false;
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(listed ? trade({ listing }) : trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => {
        listed = true;
        return apiError(409, 'already_listed');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Offer this shift' }));
    expect(await screen.findByText('Offered for trade')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('This shift is already listed.');
  });
});

describe('AC-40 the trade panel inside the cutoff', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const past = '2020-01-01T08:00:00+07:00';

  // reassigner serves Ann's morning's page to Paula, who may reassign shifts
  // at unitId, with the trade panel the given one.
  function reassigner(unitId: string, panel: ReturnType<typeof trade>) {
    return serve({
      'GET /api/v1/session': () =>
        json(
          session({
            person: { id: '00000000-0000-4000-8000-000000000039', staffId: 'P0009', name: 'Paula' },
            units: [ward.id],
            grants: [{ unitId, permissions: ['shift.reassign'] }],
          }),
        ),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/shift-types': () => json([morning]),
      [`GET ${veinPath()}`]: () => json(detail()),
      [`GET ${tradePath()}`]: () => json(panel),
    });
  }

  it('AC-40 leads a person who may reassign shifts to reassign one inside its cutoff', async () => {
    reassigner(medicine.id, trade({ cutoffAt: past }));
    show();
    expect(
      await screen.findByRole('link', { name: 'Reassign this shift in an emergency' }),
    ).toHaveAttribute('href', `/shifts/reassign?id=${annMorning.id}`);
  });

  it('AC-40 offers no reassignment before the cutoff', async () => {
    reassigner(ward.id, trade({ cutoffAt: '2999-01-01T08:00:00+07:00' }));
    show();
    expect(await screen.findByText(/Trading stops at/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Reassign/ })).not.toBeInTheDocument();
  });

  it('AC-40 offers no reassignment to a person who may not reassign', async () => {
    openAs(cat, { [`GET ${tradePath()}`]: () => json(trade({ cutoffAt: past })) });
    show();
    expect(await screen.findByText(/Trading stops at/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Reassign/ })).not.toBeInTheDocument();
  });
});
