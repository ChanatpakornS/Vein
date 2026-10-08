import { screen, waitFor } from '@testing-library/react';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SessionGate } from './SessionGate';

describe('AC-09 first sign-in: the session gate', () => {
  it('sends a visitor without a session to sign in', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(<SessionGate>member page</SessionGate>, '/');
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(screen.queryByText('member page')).not.toBeInTheDocument();
  });

  it('sends a person who has no password yet to set one', async () => {
    serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SessionGate>member page</SessionGate>, '/link-line');
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
    expect(screen.queryByText('member page')).not.toBeInTheDocument();
  });

  it('lets a person with a password in', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<SessionGate>member page</SessionGate>, '/');
    expect(await screen.findByText('member page')).toBeInTheDocument();
    expect(location()).toBe('/');
  });
});
