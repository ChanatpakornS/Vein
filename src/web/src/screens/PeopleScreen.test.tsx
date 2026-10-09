import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '../api/admin';
import { base64Of, maxImportFileBytes } from '../api/admin';
import { setLanguage } from '../i18n';
import { medicine, nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { PeopleScreen } from './PeopleScreen';

const somchai: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000030',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [medicine.id],
  active: true,
};

function staffed(extra: Record<string, (r: Request) => Response | Promise<Response>> = {}) {
  return serve({
    'GET /api/v1/people': () => json([somchai]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

// xlsx is a stand-in for an .xlsx file: the API, not the app, reads it.
const xlsx = new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0xff])], 'staff.xlsx');

describe('AC-05 people', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('imports a staff list and says what it did', async () => {
    const seen = staffed({
      'POST /api/v1/people/import': () => json({ created: 12, updated: 3, unchanged: 40 }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByRole('button', { name: 'Import' })).toBeDisabled();
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 12 new, 3 changed, 40 unchanged.',
    );
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/people/import',
      body: { file: 'UEsDBP8=' },
    });
  });

  it('lists every problem of a list it refused', async () => {
    staffed({
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 2,
          problems: [
            { line: 3, column: 'rank', code: 'rank_unknown' },
            { line: 7, column: 'staffId', code: 'staff_id_repeated' },
          ],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 2 problems, so nothing was imported.',
    );
    expect(screen.getByText('Line 3, rank: no such rank in this track')).toBeInTheDocument();
    expect(
      screen.getByText('Line 7, staff ID: this staff ID is on another line too'),
    ).toBeInTheDocument();
  });

  it('says how many more problems there are than it lists', async () => {
    staffed({
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 201,
          problems: [{ line: 2, column: 'name', code: 'name_missing' }],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 201 problems, so nothing was imported.',
    );
    expect(screen.getByText('Line 2, name: no name')).toBeInTheDocument();
    expect(screen.getByText('…and 200 more.')).toBeInTheDocument();
  });

  it('says a file cannot be read', async () => {
    staffed({ 'POST /api/v1/people/import': () => apiError(422, 'import_unreadable') });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This file cannot be read. Save it as an Excel .xlsx file and try again.',
    );
  });

  it('does not send a file too large to import', async () => {
    const seen = staffed();
    renderAt(<PeopleScreen />, '/admin/people');
    const big = new File([new Uint8Array(maxImportFileBytes + 1)], 'big.xlsx');
    await userEvent.upload(await screen.findByLabelText('Staff list'), big);
    expect(screen.getByText('This file is too large: a staff list is at most 3 MB.')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
    expect(seen.map((r) => r.method)).not.toContain('POST');
  });

  it('asks for a track before a staff list', async () => {
    staffed({ 'GET /api/v1/tracks': () => json([]), 'GET /api/v1/people': () => json([]) });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(
      await screen.findByText('A staff list names each person’s track and rank.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add a track first' })).toHaveAttribute(
      'href',
      '/admin/tracks',
    );
    expect(screen.queryByLabelText('Staff list')).not.toBeInTheDocument();
  });

  it('says when there is nobody yet', async () => {
    staffed({ 'GET /api/v1/people': () => json([]) });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(
      await screen.findByText('No people yet. Import a staff list to add them.'),
    ).toBeInTheDocument();
  });

  it('lists people with their rank and home unit, and switches one off', async () => {
    const seen = staffed({
      [`PUT /api/v1/people/${somchai.id}/active`]: () => json({ ...somchai, active: false }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const row = (await screen.findByRole('cell', { name: 'N001' })).closest('tr');
    if (!row) throw new Error('no row');
    await waitFor(() => {
      expect(row).toHaveTextContent('N001SomchaiNursing · RNWard 5Active');
    });
    await userEvent.click(within(row).getByRole('button', { name: 'Switch off Somchai' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/people/${somchai.id}/active`,
        body: { active: false },
      });
    });
  });

  it('switches a person back on', async () => {
    const seen = staffed({
      'GET /api/v1/people': () => json([{ ...somchai, active: false }]),
      [`PUT /api/v1/people/${somchai.id}/active`]: () => json(somchai),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const row = (await screen.findByRole('cell', { name: 'N001' })).closest('tr');
    if (!row) throw new Error('no row');
    expect(row).toHaveTextContent('Switched off');
    await userEvent.click(within(row).getByRole('button', { name: 'Switch on Somchai' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/people/${somchai.id}/active`,
        body: { active: true },
      });
    });
  });

  it('says why the last Org Admin cannot be switched off', async () => {
    staffed({
      [`PUT /api/v1/people/${somchai.id}/active`]: () => apiError(409, 'last_org_admin'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Switch off Somchai' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The last Org Admin cannot be switched off or lose the role.',
    );
  });

  it('adds and removes secondary units, and gives a one-time code shown once', async () => {
    const seen = staffed({
      [`POST /api/v1/people/${somchai.id}/memberships`]: () => json(somchai),
      [`DELETE /api/v1/people/${somchai.id}/memberships/${medicine.id}`]: () => json(somchai),
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: '2026-10-15T02:00:00Z' }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.click(await screen.findByRole('button', { name: 'Remove Medicine' }));
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('One-time code: K7Q2M9');
    expect(seen.map((r) => `${r.method} ${r.path}`)).toEqual(
      expect.arrayContaining([
        `DELETE /api/v1/people/${somchai.id}/memberships/${medicine.id}`,
        `POST /api/v1/people/${somchai.id}/memberships`,
        `POST /api/v1/people/${somchai.id}/invite`,
      ]),
    );
    expect(seen).toContainEqual({
      method: 'POST',
      path: `/api/v1/people/${somchai.id}/memberships`,
      body: { unitId: medicine.id },
    });
  });

  it('focuses the panel it opens, and forgets the code once closed', async () => {
    staffed({
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: '2026-10-15T02:00:00Z' }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const manage = await screen.findByRole('button', { name: 'Units and invite for Somchai' });
    await userEvent.click(manage);
    expect(manage).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('heading', { name: 'Somchai' })).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('One-time code: K7Q2M9');
    await userEvent.click(manage);
    await userEvent.click(manage);
    expect(screen.queryByText(/K7Q2M9/)).not.toBeInTheDocument();
  });

  it('offers no code to a person who is switched off', async () => {
    staffed({ 'GET /api/v1/people': () => json([{ ...somchai, active: false }]) });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    expect(screen.getByText('Switch Somchai on to give them a one-time code.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Give a one-time code' })).not.toBeInTheDocument();
  });

  it('does not offer the home unit as another unit', async () => {
    staffed();
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    const options = within(screen.getByLabelText('Add a unit')).getAllByRole('option');
    expect(options.map((o) => o.getAttribute('value'))).not.toContain(ward.id);
  });

  it('sends a file as base64, whatever its size', async () => {
    const bytes = new Uint8Array(100_000).map((_, i) => i % 256);
    const expected = Buffer.from(bytes).toString('base64');
    expect(await base64Of(new Blob([bytes]))).toBe(expected);
  });

  it('keeps the largest file it sends within the API’s 4 MiB body', () => {
    const envelope = JSON.stringify({ file: '' }).length;
    expect(Math.ceil(maxImportFileBytes / 3) * 4 + envelope).toBeLessThanOrEqual(4 << 20);
    expect(Math.ceil((maxImportFileBytes + 3) / 3) * 4 + envelope).toBeGreaterThan(4 << 20);
  });
});
