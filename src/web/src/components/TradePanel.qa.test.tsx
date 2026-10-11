import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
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

// QA acceptance tests for VEIN-094: the trade panel on a shift's page,
// against the API contract in openapi.json. Plain data; nothing reads the
// clock.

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

function failingItems(): string[] {
  return screen.getAllByRole('listitem').map((li) => li.textContent);
}

const listingPath = `/api/v1/listings/${listing.id}`;

describe('VEIN-094 QA trade panel', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-21/no on-top row when the shift has no listing', async () => {
    openAs(cat, { [`GET ${tradePath()}`]: () => json(trade()) });
    show();
    await screen.findByRole('heading', { name: 'History' });
    const terms = screen.getAllByRole('term').map((dt) => dt.textContent);
    expect(terms).not.toContain('On top');
  });

  it('AC-26/on-top at the limit 100000 is sent as a whole number', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => json(listing, 201),
    });
    show();
    const field = await screen.findByLabelText(/On top of the shift/);
    expect(field).toHaveAttribute('max', '100000');
    expect(field).toHaveAttribute('min', '0');
    await userEvent.type(field, '100000');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ onTop: 100000 });
    });
  });

  it('AC-26/on-top field off sends no on-top amount', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ canRelease: true, toggles: { reasonRequired: true, onTop: false } })),
      [`POST ${veinPath()}/release`]: () => json(listing, 201),
    });
    show();
    await userEvent.type(await screen.findByLabelText('Reason'), 'Sick child');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ reason: 'Sick child' });
    });
  });

  it('AC-26/a refused reason_required shows in the reader’s words', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ canRelease: true, toggles: { reasonRequired: true, onTop: true } })),
      [`POST ${veinPath()}/release`]: () => apiError(422, 'reason_required'),
    });
    show();
    await userEvent.type(await screen.findByLabelText('Reason'), '   ');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Please give a reason.');
  });

  it('AC-26/after release the panel reloads and shows the listing open', async () => {
    let listed = false;
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(listed ? trade({ listing: { ...listing, onTop: 300 } }) : trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => {
        listed = true;
        return json({ ...listing, onTop: 300 }, 201);
      },
    });
    show();
    await userEvent.type(await screen.findByLabelText(/On top of the shift/), '300');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    expect(await screen.findByText('Offered for trade')).toBeInTheDocument();
    expect(screen.getByText('300 baht on top')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel the listing' })).toBeEnabled();
  });

  it('AC-27/no Offer button for a shift already listed', async () => {
    openAs(ann, { [`GET ${tradePath()}`]: () => json(trade({ listing, canRelease: false })) });
    show();
    expect(await screen.findByText('Offered for trade')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Offer this shift' })).not.toBeInTheDocument();
  });

  it('AC-25/a failed eligibility check shows its limit and actual value', async () => {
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
              ],
            },
          }),
        ),
    });
    show();
    expect(await screen.findByRole('button', { name: 'Request this shift' })).toBeDisabled();
    const line = failingItems().find((s) => s.startsWith('Eligibility'));
    expect(line).toBeDefined();
    // The limit is rank level 2 (RN) and the actual value level 1 (PN).
    expect(line).toMatch(/RN|2/);
    expect(line).toMatch(/PN|1/);
  });

  it('AC-25/every failing check is listed, the passing ones are not', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing,
            canRequest: false,
            myReport: {
              outcome: 'block',
              results: [
                ...blocked.results,
                {
                  rule: 'week',
                  side: 'taker',
                  severity: 'warn',
                  passed: false,
                  measure: 'minutes',
                  limit: '2880',
                  actual: '3000',
                },
                {
                  rule: 'days',
                  side: 'taker',
                  severity: 'block',
                  passed: true,
                  measure: 'count',
                  limit: '6',
                  actual: '3',
                },
              ],
            },
          }),
        ),
    });
    show();
    expect(
      await screen.findByText('Continuous duty: 20 hours, limit 12 hours'),
    ).toBeInTheDocument();
    expect(screen.getByText('Hours in 7 days: 50 hours, limit 48 hours')).toBeInTheDocument();
    expect(screen.queryByText(/Days in a row/)).not.toBeInTheDocument();
  });

  it('AC-28/after requesting, Cat sees her live request and no second Request', async () => {
    let asked = false;
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          asked
            ? trade({ listing, myRequest: catsAsk })
            : trade({ listing, myReport: pass, canRequest: true }),
        ),
      [`POST ${listingPath}/requests`]: () => {
        asked = true;
        return json({ request: catsAsk, report: pass }, 201);
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByText('You asked for this shift.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Withdraw my request' })).toBeEnabled();
  });

  it('AC-28/a picked requester can still withdraw before approval', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({
            listing: { ...listing, state: 'pending', pickedRequestId: catsAsk.id },
            myRequest: { ...catsAsk, state: 'picked' },
          }),
        ),
      [`POST /api/v1/requests/${catsAsk.id}/withdraw`]: () =>
        json({ ...catsAsk, state: 'withdrawn' }),
    });
    show();
    expect(
      await screen.findByText('The holder picked you; waiting for an approver.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Withdraw my request' }));
    await waitFor(() => {
      expect(seen.some((r) => r.method === 'POST' && r.path.endsWith('/withdraw'))).toBe(true);
    });
  });

  it('AC-28/no Request on a pending listing for someone without a request', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ listing: { ...listing, state: 'pending' }, canRequest: false })),
    });
    show();
    expect(await screen.findByText('Waiting for an approver')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Request this shift' })).not.toBeInTheDocument();
  });

  it('AC-29/a warning request has expandable rule detail', async () => {
    const warned = { ...catsRequest, report: { ...overridable, outcome: 'warn' as const } };
    openAs(ann, { [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [warned] })) });
    show();
    expect(await screen.findByText('⚠️ Passes, with warnings')).toBeInTheDocument();
    const summary = screen.getByText('Which checks failed');
    expect(summary.tagName).toBe('SUMMARY');
    await userEvent.click(summary);
    expect(screen.getByText('Rest between duties: 8 hours, limit 11 hours')).toBeVisible();
  });

  it('AC-41/Override allows the holder to pick', async () => {
    const dee = {
      ...catsRequest,
      id: '00000000-0000-4000-8000-000000000082',
      requester: { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' },
      report: overridable,
    };
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [dee] })),
      [`POST ${listingPath}/pick`]: () =>
        json({ listing: { ...listing, state: 'pending' }, report: overridable }),
    });
    show();
    const pick = await screen.findByRole('button', { name: 'Pick Dee' });
    expect(pick).toBeEnabled();
    await userEvent.click(pick);
    await waitFor(() => {
      expect(seen.find((r) => r.path.endsWith('/pick'))?.body).toEqual({ requestId: dee.id });
    });
  });

  it('AC-41/a pick refused with trade_blocked shows the failing checks', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [catsRequest] })),
      [`POST ${listingPath}/pick`]: () => apiError(409, 'trade_blocked', { report: blocked }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Pick Cat' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('A rule does not allow this trade');
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-41/Thai holder sees a refused release in Thai', async () => {
    setLanguage('th');
    openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => apiError(409, 'cutoff_passed'),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'ประกาศแลกเวรนี้' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('เวรนี้เลยเวลาปิดรับการแลกแล้ว');
  });

  it('AC-30/after cancelling, the panel reloads and the listing is gone', async () => {
    let cancelled = false;
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(cancelled ? trade({ canRelease: true }) : trade({ listing, requests: [catsRequest] })),
      [`POST ${listingPath}/cancel`]: () => {
        cancelled = true;
        return json({ ...listing, state: 'cancelled' });
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel the listing' }));
    expect(await screen.findByRole('button', { name: 'Offer this shift' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Pick Cat' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(seen.filter((r) => r.method === 'GET' && r.path === veinPath()).length).toBe(2);
    });
  });

  it('AC-52/a pick after the requester withdrew says already decided and refreshes', async () => {
    let withdrawn = false;
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ listing, requests: withdrawn ? [] : [catsRequest] })),
      [`POST ${listingPath}/pick`]: () => {
        withdrawn = true;
        return apiError(409, 'already_decided');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Pick Cat' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Someone else got there first');
    expect(await screen.findByText('No one has asked for it yet.')).toBeInTheDocument();
  });

  it('AC-52/a request on a listing just cancelled says already decided with the refreshed view', async () => {
    let gone = false;
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(gone ? trade() : trade({ listing, myReport: pass, canRequest: true })),
      [`POST ${listingPath}/requests`]: () => {
        gone = true;
        return apiError(409, 'already_decided');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByText('This shift is not offered for trade.')).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Someone else got there first');
  });

  it('AC-52/a withdrawal after approval says already decided with the refreshed view', async () => {
    let approved = false;
    openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          approved
            ? trade()
            : trade({
                listing: { ...listing, state: 'pending', pickedRequestId: catsAsk.id },
                myRequest: { ...catsAsk, state: 'picked' },
              }),
        ),
      [`POST /api/v1/requests/${catsAsk.id}/withdraw`]: () => {
        approved = true;
        return apiError(409, 'already_decided');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Withdraw my request' }));
    expect(await screen.findByText('This shift is not offered for trade.')).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Someone else got there first');
  });

  it('AC-52/the holder’s cancel after approval says already decided with the refreshed view', async () => {
    let approved = false;
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(
          approved
            ? trade()
            : trade({
                listing: { ...listing, state: 'pending', pickedRequestId: catsRequest.id },
                requests: [{ ...catsRequest, state: 'picked' }],
              }),
        ),
      [`POST ${listingPath}/cancel`]: () => {
        approved = true;
        return apiError(409, 'already_decided');
      },
    });
    show();
    const panel = (await screen.findByRole('heading', { name: 'Trade' })).closest('section');
    expect(panel).not.toBeNull();
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel the listing' }));
    expect(await screen.findByText('This shift is not offered for trade.')).toBeInTheDocument();
    if (panel) {
      expect(await within(panel).findByRole('alert')).toHaveTextContent(
        'Someone else got there first',
      );
    }
  });
});
