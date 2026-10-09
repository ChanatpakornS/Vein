import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { nursing } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { TracksScreen } from './TracksScreen';

describe('AC-03 tracks and ranks', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('shows each track with its ranks from the lowest to the highest', async () => {
    serve({ 'GET /api/v1/tracks': () => json([nursing]) });
    renderAt(<TracksScreen />, '/admin/tracks');
    const track = (await screen.findByRole('heading', { name: 'Nursing' })).closest('section');
    if (!track) throw new Error('no track section');
    expect(
      within(track)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['PN', 'RN']);
  });

  it('defines a track with ordered ranks, one per line', async () => {
    const seen = serve({
      'GET /api/v1/tracks': () => json([]),
      'POST /api/v1/tracks': () =>
        json({ ...nursing, id: '00000000-0000-4000-8000-000000000013' }, 201),
    });
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Medicine');
    await userEvent.type(
      screen.getByLabelText('Ranks, one per line, from the lowest to the highest'),
      'Intern{enter}Resident{enter}{enter} Staff {enter}',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/tracks',
        body: { name: 'Medicine', ranks: ['Intern', 'Resident', 'Staff'] },
      });
    });
  });

  it('says why a track is refused', async () => {
    serve({
      'GET /api/v1/tracks': () => json([nursing]),
      'POST /api/v1/tracks': () => apiError(422, 'rank_name_repeated'),
    });
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Pharmacy');
    await userEvent.type(
      screen.getByLabelText('Ranks, one per line, from the lowest to the highest'),
      'P1{enter}P1',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Each rank of a track needs its own name.',
    );
  });

  it('says when there is no track yet', async () => {
    serve({ 'GET /api/v1/tracks': () => json([]) });
    renderAt(<TracksScreen />, '/admin/tracks');
    expect(await screen.findByText('No tracks yet.')).toBeInTheDocument();
  });
});
