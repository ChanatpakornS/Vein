import { screen, waitFor } from '@testing-library/react';
import { Notices } from '@/features/home/Notices';
import { RosterScreen } from '@/features/roster/RosterScreen';
import type { Notice } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, morning, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { night, roster, rosterPath } from '@/test/roster';
import { serve, session } from '@/test/session';

// published says Medicine's roster for February 2027 is published: neither
// the unit nor the month the roster screen opens at by itself, so only a
// link the screen reads leads there.
const published: Notice = {
  id: '00000000-0000-4000-8000-000000000063',
  kind: 'roster.published',
  createdAt: '2027-01-20T10:00:00+07:00',
  read: false,
  roster: {
    id: '00000000-0000-4000-8000-000000000041',
    unitId: medicine.id,
    unitName: medicine.name,
    month: '2027-02',
  },
};

describe('a roster notice', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('leads to the roster of the unit and month it names', async () => {
    const seen = serve({
      'GET /api/v1/session': () =>
        json(
          session({
            units: [ward.id],
            grants: [{ unitId: medicine.id, permissions: ['roster.view'] }],
          }),
        ),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [published] }),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/shift-types': () => json([morning, night]),
      [`GET ${rosterPath('2027-02', medicine.id)}`]: () =>
        json(roster({ unitId: medicine.id, month: '2027-02', people: [], shifts: [] })),
    });
    const home = renderAt(<Notices />);
    const href = (await screen.findByRole('link', { name: 'Open the roster' })).getAttribute(
      'href',
    );
    home.unmount();
    renderAt(<RosterScreen />, href ?? '');
    expect(await screen.findByRole('heading', { name: 'February 2027' })).toBeInTheDocument();
    expect(await screen.findByLabelText('Unit')).toHaveValue(medicine.id);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath('2027-02', medicine.id));
    });
  });
});
