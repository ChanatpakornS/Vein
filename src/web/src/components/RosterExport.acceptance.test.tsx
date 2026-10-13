import { screen } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { RosterScreen } from '../screens/RosterScreen';
import { morning, nursing, units, ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night, roster, rosterPath } from '../test/roster';
import { serve, session } from '../test/session';

// QA acceptance: the export is offered to the month's Roster Managers only.
describe('AC-51 the roster export is for Roster Managers', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-51/a member viewing a published month is offered no export', async () => {
    const seen = serve({
      'GET /api/v1/session': () =>
        json(
          session({
            units: [ward.id],
            grants: [{ unitId: ward.id, permissions: ['roster.view'] }],
          }),
        ),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/shift-types': () => json([morning, night]),
      'GET /api/v1/tracks': () => json([nursing]),
      [`GET ${rosterPath()}`]: () => json(roster({ canManage: false, status: 'published' })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText(/Published/)).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Download the roster as Excel' }),
    ).not.toBeInTheDocument();
    expect(seen.some((r) => r.path.endsWith('/export'))).toBe(false);
  });
});
