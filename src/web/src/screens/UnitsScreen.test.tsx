import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { medicine, root, units, ward } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { UnitsScreen } from './UnitsScreen';

describe('AC-01 unit tree', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('shows the tree under the organisation, at any depth', async () => {
    serve({ 'GET /api/v1/units': () => json(units) });
    renderAt(<UnitsScreen />, '/admin/units');
    const items = await screen.findAllByRole('listitem');
    expect(items.map((li) => li.textContent)).toEqual([
      'WattanaTrading boundaryEdit Wattana',
      '— MedicineTrading boundaryEdit Medicine',
      '— — Ward 5Edit Ward 5',
    ]);
  });

  it('adds a unit under the unit picked', async () => {
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      'POST /api/v1/units': () =>
        json(
          {
            id: '00000000-0000-4000-8000-000000000004',
            parentId: medicine.id,
            name: 'ICU',
            boundary: false,
          },
          201,
        ),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const form = screen.getByRole('heading', { name: 'Add a unit' }).closest('form');
    if (!form) throw new Error('no add form');
    await userEvent.type(within(form).getByLabelText('Name'), 'ICU');
    await userEvent.selectOptions(within(form).getByLabelText('Under'), medicine.id);
    await userEvent.click(within(form).getByRole('button', { name: 'Add unit' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/units',
        body: { parentId: medicine.id, name: 'ICU' },
      });
    });
  });

  it('renames and moves a unit, sending only what changed, and says why a move is refused', async () => {
    let reply = () => json({ ...ward, name: 'Ward 5A', parentId: root.id });
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      [`PATCH /api/v1/units/${ward.id}`]: () => reply(),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    const name = screen.getAllByLabelText('Name')[0];
    if (!name) throw new Error('no name field');
    await userEvent.clear(name);
    await userEvent.type(name, 'Ward 5A');
    await userEvent.selectOptions(screen.getAllByLabelText('Under')[0] ?? name, root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PATCH',
        path: `/api/v1/units/${ward.id}`,
        body: { name: 'Ward 5A', parentId: root.id },
      });
    });
    reply = () => apiError(409, 'move_cycle');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.selectOptions(screen.getAllByLabelText('Under')[0] ?? name, root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A unit cannot move under itself or one of its own units.',
    );
  });
});

describe('AC-02 trading boundary', () => {
  it('marks a unit as a trading boundary; the root always is one', async () => {
    setLanguage('en');
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      [`PATCH /api/v1/units/${ward.id}`]: () => json({ ...ward, boundary: true }),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Wattana' }));
    expect(screen.getByRole('checkbox', { name: /Trading boundary/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Trading boundary/ })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await userEvent.click(screen.getByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.click(screen.getByRole('checkbox', { name: /Trading boundary/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PATCH',
        path: `/api/v1/units/${ward.id}`,
        body: { boundary: true },
      });
    });
  });
});

describe('AC-01 unit edit form', () => {
  it('moves focus to the edit form when it opens', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/units': () => json(units) });
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    expect(screen.getByRole('heading', { name: 'Edit Ward 5' })).toHaveFocus();
  });
});
