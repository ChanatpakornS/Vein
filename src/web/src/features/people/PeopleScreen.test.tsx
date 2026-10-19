import { act, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { base64Of } from '@/lib/api/files';
import { maxImportFileBytes } from './api';
import { i18n, setLanguage } from '@/lib/i18n';
import { medicine, nursing, units, ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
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
  erased: false,
};

function staffed(extra: Record<string, (r: Request) => Response | Promise<Response>> = {}) {
  return serve({
    'GET /api/v1/people': () => json({ people: [somchai] }),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

// inSixDays is when a code given now expires.
const inSixDays = () => new Date(Date.now() + 6 * 24 * 3_600_000).toISOString();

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
    staffed({
      'GET /api/v1/tracks': () => json([]),
      'GET /api/v1/people': () => json({ people: [] }),
    });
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
    staffed({ 'GET /api/v1/people': () => json({ people: [] }) });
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
      'GET /api/v1/people': () => json({ people: [{ ...somchai, active: false }] }),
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
        json({ code: 'K7Q2M9', expiresAt: inSixDays() }, 201),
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
        json({ code: 'K7Q2M9', expiresAt: inSixDays() }, 201),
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
    staffed({ 'GET /api/v1/people': () => json({ people: [{ ...somchai, active: false }] }) });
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

  it('asks for the file again when it can no longer be read', async () => {
    const seen = staffed();
    const moved = new File([new Uint8Array([1, 2, 3])], 'staff.xlsx');
    vi.spyOn(moved, 'arrayBuffer').mockRejectedValue(new DOMException('gone', 'NotReadableError'));
    await expect(base64Of(moved)).rejects.toMatchObject({ code: 'file_unreadable' });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), moved);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This file can no longer be read. Choose the file again.',
    );
    expect(seen.map((r) => r.method)).not.toContain('POST');
  });

  it('asks for the file again in Thai too', () => {
    setLanguage('th');
    expect(i18n.t('error.file_unreadable')).toBe('อ่านไฟล์นี้ไม่ได้แล้ว โปรดเลือกไฟล์อีกครั้ง');
  });

  it('clears the last result and problems when another file is chosen', async () => {
    let first = true;
    staffed({
      'POST /api/v1/people/import': () => {
        if (first) {
          first = false;
          return apiError(422, 'import_invalid', {
            count: 1,
            problems: [{ line: 3, column: 'rank', code: 'rank_unknown' }],
          });
        }
        return json({ created: 1, updated: 0, unchanged: 0 });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const input = await screen.findByLabelText('Staff list');
    await userEvent.upload(input, xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByText('Line 3, rank: no such rank in this track')).toBeVisible();
    await userEvent.upload(input, new File([new Uint8Array([1])], 'other.xlsx'));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByText(/Line 3/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('status')).toHaveTextContent('1 new');
    await userEvent.upload(input, xlsx);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('reloads the list after a refused change, so it shows what the API holds', async () => {
    let reads = 0;
    staffed({
      'GET /api/v1/people': () => {
        reads += 1;
        return json({ people: reads === 1 ? [somchai] : [{ ...somchai, active: false }] });
      },
      [`PUT /api/v1/people/${somchai.id}/active`]: () => apiError(404, 'not_found'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Switch off Somchai' }));
    expect(await screen.findByRole('button', { name: 'Switch on Somchai' })).toBeInTheDocument();
  });

  it('shows only the latest action’s error in the panel', async () => {
    staffed({
      [`POST /api/v1/people/${somchai.id}/memberships`]: () => apiError(409, 'already_member'),
      [`DELETE /api/v1/people/${somchai.id}/memberships/${medicine.id}`]: () => json(somchai),
      [`POST /api/v1/people/${somchai.id}/invite`]: () => apiError(403, 'forbidden'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The person is already in this unit.',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Remove Medicine' }));
    await waitFor(() => {
      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('The person is already in this unit.');
    });
    expect(screen.getAllByRole('alert')).toHaveLength(1);
  });

  it('hides a code once the person is switched off, even when switched on again', async () => {
    let active = true;
    staffed({
      'GET /api/v1/people': () => json({ people: [{ ...somchai, active }] }),
      [`PUT /api/v1/people/${somchai.id}/active`]: async (r) => {
        active = ((await r.json()) as { active: boolean }).active;
        return json({ ...somchai, active });
      },
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: inSixDays() }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('K7Q2M9');
    await userEvent.click(screen.getByRole('button', { name: 'Switch off Somchai' }));
    await waitFor(() => {
      expect(screen.queryByText(/K7Q2M9/)).not.toBeInTheDocument();
    });
    await userEvent.click(await screen.findByRole('button', { name: 'Switch on Somchai' }));
    expect(await screen.findByRole('button', { name: 'Give a one-time code' })).toBeInTheDocument();
    expect(screen.queryByText(/K7Q2M9/)).not.toBeInTheDocument();
  });

  it('hides a code once it expires, and never shows one already expired', async () => {
    // The clock is faked, so the code expires when the test says and not
    // when a slow render happens to finish: an hour leaves room for any
    // load before it is shown.
    vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ['Date', 'setTimeout', 'clearTimeout'] });
    onTestFinished(() => {
      vi.useRealTimers();
    });
    const hour = 3_600_000;
    let expiresAt = new Date(Date.now() + hour).toISOString();
    staffed({
      [`POST /api/v1/people/${somchai.id}/invite`]: () => json({ code: 'K7Q2M9', expiresAt }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('K7Q2M9');
    await act(() => vi.advanceTimersByTimeAsync(hour - 60_000));
    expect(screen.getByRole('status')).toHaveTextContent('K7Q2M9');
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(screen.queryByText(/K7Q2M9/)).not.toBeInTheDocument();
    expiresAt = new Date(Date.now() - 1000).toISOString();
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    await act(() => new Promise((r) => setTimeout(r, 50)));
    expect(screen.queryByText(/K7Q2M9/)).not.toBeInTheDocument();
  });

  it('keeps no code in the cache once the panel closes', async () => {
    staffed({
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: inSixDays() }, 201),
    });
    const client = new QueryClient();
    render(
      <QueryClientProvider client={client}>
        <PeopleScreen />
      </QueryClientProvider>,
    );
    const manage = await screen.findByRole('button', { name: 'Units and invite for Somchai' });
    await userEvent.click(manage);
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('K7Q2M9');
    await userEvent.click(manage);
    await waitFor(() => {
      expect(
        JSON.stringify(
          client
            .getMutationCache()
            .getAll()
            .map((m) => m.state.data),
        ),
      ).not.toContain('K7Q2M9');
    });
  });

  it('leaves out an expiry it cannot read', async () => {
    staffed({
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: 'soon' }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'One-time code: K7Q2M9. It is shown only now.',
    );
  });

  it('says a rank is not in the track, in both languages', async () => {
    staffed({ 'POST /api/v1/people/import': () => apiError(422, 'rank_not_in_track') });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This rank is not one of the track’s ranks.',
    );
    setLanguage('th');
    expect(i18n.t('error.rank_not_in_track')).toBe('ระดับนี้ไม่อยู่ในสายงานนี้');
  });

  it('names a problem or column it does not know in general words', async () => {
    staffed({
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 1,
          problems: [{ line: 4, column: 'shoeSize', code: 'shoe_too_big' }],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByText('Line 4, a cell: this value cannot be used')).toBeVisible();
    expect(screen.queryByText(/shoe/)).not.toBeInTheDocument();
  });
});

describe('AC-73 a paged, searched people list', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const malee: PersonDetail = {
    ...somchai,
    id: '00000000-0000-4000-8000-000000000031',
    staffId: 'N002',
    name: 'Malee',
  };

  // paged serves Somchai with a cursor, then Malee, the last page, and
  // Malee alone for a search; asked records the query of each request.
  function paged() {
    const asked: string[] = [];
    staffed({
      'GET /api/v1/people': (r) => {
        const q = new URL(r.url).searchParams;
        asked.push(q.toString());
        if (q.get('q') !== null) {
          return json({ people: q.get('q') === 'mal' ? [malee] : [] });
        }
        return q.get('after') === 'cursor-1'
          ? json({ people: [malee] })
          : json({ people: [somchai], next: 'cursor-1' });
      },
    });
    return asked;
  }

  it('AC-73 shows the first page, and the next below it on demand', async () => {
    const asked = paged();
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    expect(screen.queryByRole('cell', { name: 'N002' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'N001' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(asked).toEqual(['', 'after=cursor-1']);
  });

  it('AC-73 searches the people on the server by name or staff ID', async () => {
    const asked = paged();
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await userEvent.type(
      screen.getByRole('searchbox', { name: 'Find by name or staff ID' }),
      'mal',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
    });
    expect(asked).toContain('q=mal');
  });

  it('AC-73 says when a search finds no one, in Thai too', async () => {
    paged();
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await userEvent.type(screen.getByRole('searchbox'), 'zz');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    expect(await screen.findByText('No one’s name or staff ID contains “zz”.')).toBeInTheDocument();
    act(() => {
      setLanguage('th');
    });
    expect(await screen.findByText('ไม่พบผู้ที่ชื่อหรือรหัสพนักงานมี “zz”')).toBeInTheDocument();
  });

  it('AC-73 while a new search loads, the last rows stay, busy, with no Show more or no-match', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    staffed({
      'GET /api/v1/people': async (r) => {
        const q = new URL(r.url).searchParams.get('q');
        if (q === null) return json({ people: [somchai], next: 'cursor-1' });
        if (q === 'zz') return json({ people: [] });
        await held;
        return json({ people: [malee] });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    expect(screen.getByRole('button', { name: 'Show more' })).toBeInTheDocument();
    expect(screen.getByRole('table')).not.toHaveAttribute('aria-busy', 'true');
    const box = screen.getByRole('searchbox', { name: 'Find by name or staff ID' });
    await userEvent.type(box, 'mal');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    expect(screen.getByRole('cell', { name: 'N001' })).toBeInTheDocument();
    expect(screen.getByRole('table')).toHaveAttribute('aria-busy', 'true');
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    release();
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.getByRole('table')).not.toHaveAttribute('aria-busy', 'true');
  });

  it('AC-73 does not say a new search found no one before it is answered', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    staffed({
      'GET /api/v1/people': async (r) => {
        const q = new URL(r.url).searchParams.get('q');
        if (q === 'yy') await held;
        return json({ people: q === null ? [somchai] : [] });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    const box = screen.getByRole('searchbox', { name: 'Find by name or staff ID' });
    await userEvent.type(box, 'zz');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    await screen.findByText('No one’s name or staff ID contains “zz”.');
    await userEvent.clear(box);
    await userEvent.type(box, 'yy');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    expect(screen.queryByText(/contains “/)).not.toBeInTheDocument();
    release();
    expect(await screen.findByText('No one’s name or staff ID contains “yy”.')).toBeInTheDocument();
  });

  it('AC-73 says it is loading while a new search loads over an empty list', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    staffed({
      'GET /api/v1/people': async (r) => {
        const q = new URL(r.url).searchParams.get('q');
        if (q === 'mal') await held;
        return json({ people: q === null ? [somchai] : q === 'mal' ? [malee] : [] });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    const box = screen.getByRole('searchbox', { name: 'Find by name or staff ID' });
    await userEvent.type(box, 'zz');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    await screen.findByText('No one’s name or staff ID contains “zz”.');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    await userEvent.clear(box);
    await userEvent.type(box, 'mal');
    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    release();
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-73 offers no Show more click while a change reloads the list, so no stale page is added', async () => {
    let held = false;
    let release = () => {};
    const asked: string[] = [];
    staffed({
      'GET /api/v1/people': async (r) => {
        asked.push(new URL(r.url).searchParams.toString());
        if (held) {
          await new Promise<void>((done) => {
            release = done;
          });
        }
        return json({ people: [somchai], next: 'cursor-1' });
      },
      [`PUT /api/v1/people/${somchai.id}/active`]: () => {
        held = true;
        return json({ ...somchai, active: false });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const row = (await screen.findByRole('cell', { name: 'N001' })).closest('tr');
    if (!row) throw new Error('no row');
    expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    await userEvent.click(within(row).getByRole('button', { name: 'Switch off Somchai' }));
    await waitFor(() => {
      expect(asked).toEqual(['', '']);
    });
    expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(asked).toEqual(['', '']);
    act(() => {
      release();
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
    expect(asked).toEqual(['', '']);
  });
});
