import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { nursing, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { PeopleScreen } from './PeopleScreen';

const bea: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000035',
  staffId: 'N0005',
  name: 'Bea',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: false,
  erased: false,
};

const sure = 'I understand erasing cannot be undone. The audit log keeps their name.';

// QA acceptance: erasing happens only once the admin has ticked that it
// cannot be undone, and an erased person is never named or switched back on.
describe('AC-61 erasure in the browser', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-61/unticking the confirmation disables Erase again and nothing is erased', async () => {
    const seen = serve({
      'GET /api/v1/people': () => json({ people: [bea] }),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/units': () => json(units),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Bea' }));
    const erase = screen.getByRole('button', { name: 'Erase their data' });
    const box = screen.getByLabelText(sure);
    expect(box).not.toBeChecked();
    await userEvent.click(erase);
    await userEvent.click(box);
    expect(erase).toBeEnabled();
    await userEvent.click(box);
    expect(erase).toBeDisabled();
    await userEvent.click(erase);
    expect(seen.some((r) => r.method === 'POST')).toBe(false);
  });

  it('AC-61/an erased person is shown as (erased) everywhere, with no Reactivate or Erase', async () => {
    serve({
      'GET /api/v1/people': () =>
        json({ people: [{ ...bea, name: 'Bea', staffId: 'erased-0005', erased: true }] }),
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/units': () => json(units),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByRole('cell', { name: '(erased)' })).toBeInTheDocument();
    expect(screen.queryByText('Bea')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reactivate/ })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Units and invite for (erased)' }));
    expect(screen.getByRole('heading', { name: '(erased)' })).toBeInTheDocument();
    expect(screen.getByText('This person’s data was erased.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Erase their data' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reactivate/ })).not.toBeInTheDocument();
  });
});
