import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { morning, nursing, units, ward } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { ShiftTypesScreen, crossesMidnight, endOf } from './ShiftTypesScreen';

const night = {
  ...morning,
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'Night',
  start: '20:00',
  lengthMinutes: 720,
  unitId: ward.id,
};

function structure(extra: Record<string, () => Response> = {}) {
  return serve({
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

describe('AC-04 shift types', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('lists each type with its hours, track and unit; a type may cross midnight', async () => {
    structure();
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByText('Ward 5', { selector: 'td' });
    const rows = screen.getAllByRole('row');
    expect(rows.slice(1).map((r) => r.textContent)).toEqual([
      'ชMorning08:00–16:00NursingWhole organisationEdit ช',
      'ดNight20:00–08:00 (next day)NursingWard 5Edit ด',
    ]);
    expect(crossesMidnight(night)).toBe(true);
    expect(endOf({ ...night, lengthMinutes: 240 })).toBe('00:00');
    expect(crossesMidnight({ ...night, lengthMinutes: 240 })).toBe(false);
  });

  it('defines a type with code, label, start, length, colour, track and a unit', async () => {
    const seen = structure({ 'POST /api/v1/shift-types': () => json(night, 201) });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.type(await screen.findByLabelText('Code'), 'บ');
    await userEvent.type(screen.getByLabelText('Label'), 'Evening');
    await userEvent.clear(screen.getByLabelText('Start time'));
    await userEvent.type(screen.getByLabelText('Start time'), '16:00');
    await userEvent.clear(screen.getByLabelText('Length in minutes'));
    await userEvent.type(screen.getByLabelText('Length in minutes'), '480');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/shift-types',
        body: {
          code: 'บ',
          label: 'Evening',
          start: '16:00',
          lengthMinutes: 480,
          colour: '#3b82f6',
          trackId: nursing.id,
          unitId: ward.id,
        },
      });
    });
  });

  it('changes a type, which may then apply across the organisation', async () => {
    const seen = structure({
      [`PUT /api/v1/shift-types/${night.id}`]: () => apiError(409, 'shift_code_taken'),
    });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit ด' }));
    await userEvent.selectOptions(screen.getByLabelText('Unit'), '');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This track already has a shift type with this code here.',
    );
    const put = seen.find((r) => r.method === 'PUT');
    expect(put?.body).toEqual({
      code: 'ด',
      label: 'Night',
      start: '20:00',
      lengthMinutes: 720,
      colour: '#ffd700',
      trackId: nursing.id,
    });
  });

  it('empties the form after a type is added', async () => {
    structure({ 'POST /api/v1/shift-types': () => json(night, 201) });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.type(await screen.findByLabelText('Code'), 'บ');
    await userEvent.type(screen.getByLabelText('Label'), 'Evening');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByLabelText('Code')).toHaveValue('');
    });
    expect(screen.getByLabelText('Label')).toHaveValue('');
  });

  it('asks for a track first when there is none, instead of a form that cannot be saved', async () => {
    serve({
      'GET /api/v1/shift-types': () => json([]),
      'GET /api/v1/tracks': () => json([]),
      'GET /api/v1/units': () => json(units),
    });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    expect(
      await screen.findByText('A shift type belongs to a track. Add a track first.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add a track' })).toHaveAttribute(
      'href',
      '/admin/tracks',
    );
    expect(screen.queryByLabelText('Code')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
  });

  it('moves focus to the edit form when it opens; the button column has a name', async () => {
    structure();
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit ด' }));
    expect(screen.getByRole('heading', { name: 'Edit ด' })).toHaveFocus();
    expect(screen.getByLabelText('Label')).toHaveValue('Night');
    expect(screen.getAllByRole('columnheader').at(-1)).toHaveAccessibleName('Actions');
  });
});
