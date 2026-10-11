import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, detail, vein, veinPath } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinDetailScreen } from './VeinDetailScreen';

// open serves what the shift's page reads, and the given replies.
function open(replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...replies,
  });
}

// facts returns the screen's terms and what each says.
function facts(): Record<string, string> {
  const out: Record<string, string> = {};
  for (const dt of screen.getAllByRole('term')) {
    out[dt.textContent] = dt.nextElementSibling?.textContent ?? '';
  }
  return out;
}

describe('AC-21 a shift’s detail', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-21 shows the unit path, date, type and times, track and minimum rank, holder and status', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('heading', { name: 'History' })).toBeInTheDocument();
    expect(facts()).toEqual({
      Unit: 'Wattana › Medicine › Ward 5',
      Date: 'Mon, Nov 2, 2026',
      Type: 'ช Morning',
      Times: '08:00–16:00',
      Track: 'Nursing',
      'Minimum rank': 'RN',
      Holder: 'Ann',
      Status: 'As rostered',
    });
    expect(screen.getByRole('link', { name: 'All shifts of this day' })).toHaveAttribute(
      'href',
      `/shifts?date=${annMorning.date}`,
    );
  });

  it('AC-21 shows its history, oldest first, with who changed what', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    const history = (await screen.findAllByRole('list'))[0] as HTMLElement;
    const events = within(history)
      .getAllByRole('listitem')
      .filter((li) => li.parentElement === history);
    expect(events.map((li) => li.firstChild?.textContent)).toEqual([
      'Oct 20, 2026, 09:00',
      'Oct 20, 2026, 09:30',
      'Oct 20, 2026, 10:00',
    ]);
    expect(events[0]).toHaveTextContent('Rosa added this shift');
    expect(
      within(events[0] as HTMLElement)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual([
      'Date: — → Sun, Nov 1, 2026',
      'Type: — → ช Morning',
      'Holder: — → Ann',
      'Minimum rank: — → RN',
    ]);
    expect(events[1]).toHaveTextContent(
      'Rosa changed this shiftDate: Sun, Nov 1, 2026 → Mon, Nov 2, 2026',
    );
    expect(events[2]).toHaveTextContent('Rosa published the roster');
    expect(within(events[2] as HTMLElement).queryByRole('list')).not.toBeInTheDocument();
  });

  it('AC-21 shows a history date it cannot read as it came, instead of a blank page', async () => {
    open({
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            history: [
              {
                at: '2026-10-20T09:30:00+07:00',
                action: 'shift.updated',
                actor: 'Rosa',
                changes: [{ field: 'date', from: 'someday', to: `${month}-02` }],
              },
            ],
          }),
        ),
    });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(
      screen
        .getAllByRole('listitem')
        .some((li) => li.textContent === 'Date: someday → Mon, Nov 2, 2026'),
    ).toBe(true);
  });

  it('AC-21 translates a trade’s states and Vein’s own reasons, and shows a written reason as it came', async () => {
    open({
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            history: [
              {
                at: '2026-10-20T09:00:00+07:00',
                action: 'listing.released',
                actor: 'Ann',
                changes: [
                  { field: 'state', to: 'open' },
                  { field: 'onTop', to: '500' },
                  { field: 'reason', to: 'not_eligible' },
                ],
              },
              {
                at: '2026-10-20T09:30:00+07:00',
                action: 'request.declined',
                actor: 'Vein',
                changes: [
                  { field: 'state', from: 'active', to: 'declined' },
                  { field: 'reason', to: 'listing_cancelled' },
                ],
              },
              {
                at: '2026-10-20T10:00:00+07:00',
                action: 'listing.reopened',
                actor: '',
                changes: [{ field: 'state', from: 'pending', to: 'open' }],
              },
              {
                at: '2026-10-20T10:30:00+07:00',
                action: 'listing.cancelled',
                actor: 'Ann',
                changes: [{ field: 'state', from: 'open', to: 'someday' }],
              },
            ],
          }),
        ),
    });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    const changes = screen.getAllByRole('listitem').map((li) => li.textContent);
    expect(changes).toEqual(
      expect.arrayContaining([
        'State: — → Open',
        'On top (baht): — → 500',
        'Reason: — → not_eligible',
        'State: Active → Declined',
        'Reason: — → The listing was cancelled',
        'State: Waiting for approval → Open',
        'State: Open → someday',
      ]),
    );
    expect(screen.getByText(/^Someone reopened the listing/)).toBeInTheDocument();
  });

  it('AC-21 says a vacancy has no holder, and a Draft is not published', async () => {
    const vacancy = vein(annNight.id, night, 3, null);
    open({
      [`GET ${veinPath(annNight.id)}`]: () =>
        json(detail({ rosterStatus: 'draft', history: [] }, vacancy)),
    });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annNight.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()).toMatchObject({
      Holder: 'Vacancy',
      Status: 'Vacancy · Draft, not published yet',
      Times: '20:00–08:00',
    });
    expect(screen.getByRole('img', { name: '(next day)' })).toBeInTheDocument();
  });

  it('AC-21 says a shift it cannot show does not exist, or is not the person’s to see', async () => {
    open({ [`GET ${veinPath()}`]: () => apiError(404, 'not_found') });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This shift does not exist, or it is not yours to see.',
    );
  });

  it('AC-21 asks for nothing when the link names no shift', async () => {
    const seen = open({});
    renderAt(<VeinDetailScreen />, '/shifts/detail?id=nothing');
    expect(await screen.findByRole('alert')).toHaveTextContent('This shift does not exist');
    expect(seen.map((r) => r.path)).not.toContain(veinPath('nothing'));
  });
});

describe('AC-11 and AC-57 a shift’s dates and times', () => {
  browserZone('America/New_York');

  it('AC-11 shows Thai with Buddhist-era years, and times in the hospital’s zone', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    const f = facts();
    expect(f['วันที่']).toContain('2569');
    expect(f['วันที่']).not.toContain('2026');
    expect(f['เวลา']).toBe('08:00–16:00');
    expect(f['ผู้รับเวร']).toBe('Ann');
    expect(screen.getByText('Rosa เพิ่มเวรนี้')).toBeInTheDocument();
  });
});
