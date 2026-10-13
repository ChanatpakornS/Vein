import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import { keys, newQueryClient } from '../api/queries';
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

  it('sends a visitor without a session to sign in, and back to this page after', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(<SessionGate>member page</SessionGate>, '/link-line?result=failed');
    await waitFor(() => {
      expect(location()).toBe('/sign-in?next=%2Flink-line%3Fresult%3Dfailed');
    });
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

  describe('when the session cannot be loaded', () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });
    afterEach(() => {
      vi.useRealTimers();
    });

    it('says what went wrong when there is no session to show, not loading forever', async () => {
      serve({ 'GET /api/v1/session': () => apiError(500, 'internal') });
      renderAt(<SessionGate>member page</SessionGate>, '/');
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง',
      );
      expect(screen.queryByText('กำลังโหลด…')).not.toBeInTheDocument();
      expect(screen.queryByText('member page')).not.toBeInTheDocument();
    });

    it('keeps the member area when a later refetch fails', async () => {
      let up = true;
      serve({
        'GET /api/v1/session': () => (up ? json(session()) : apiError(500, 'internal')),
      });
      const client = newQueryClient();
      render(
        <QueryClientProvider client={client}>
          <SessionGate>member page</SessionGate>
        </QueryClientProvider>,
      );
      expect(await screen.findByText('member page')).toBeInTheDocument();
      up = false;
      void client.refetchQueries({ queryKey: keys.session });
      await vi.advanceTimersByTimeAsync(30_000);
      await waitFor(() => {
        expect(client.getQueryState(keys.session)?.status).toBe('error');
      });
      expect(screen.getByText('member page')).toBeInTheDocument();
      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
  });
});
