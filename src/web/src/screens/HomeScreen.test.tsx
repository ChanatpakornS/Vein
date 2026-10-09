import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { keys, newQueryClient } from '../api/queries';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { HomeScreen } from './HomeScreen';

describe('the home screen', () => {
  it('greets the person at their hospital', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    expect(await screen.findByText('ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา')).toBeInTheDocument();
  });

  it('AC-14 leads the person to their roster', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'ตารางเวร' })).toHaveAttribute(
      'href',
      '/roster',
    );
  });

  it('signs out', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'DELETE /api/v1/session': () => new Response(null, { status: 204 }),
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(seen).toContainEqual({ method: 'DELETE', path: '/api/v1/session', body: undefined });
  });

  it('shows loading while the hospital is on its way', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/org': () => new Promise<Response>(() => undefined),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('กำลังโหลด…')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  describe('when the hospital cannot be loaded', () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });
    afterEach(() => {
      vi.useRealTimers();
    });

    it('stops loading, and the frame says Vein is unavailable', async () => {
      serve({
        'GET /api/v1/session': () => json(session()),
        'GET /api/v1/org': () => apiError(500, 'internal'),
      });
      renderAt(<HomeScreen />, '/');
      await vi.advanceTimersByTimeAsync(30_000);
      // The frame says so first; the next seven days say their own load failed.
      const [frame] = await screen.findAllByRole('alert');
      expect(frame).toHaveTextContent('ไม่สามารถเชื่อมต่อ Vein ได้ในขณะนี้ โปรดลองใหม่อีกครั้ง');
      expect(screen.queryByText('กำลังโหลด…')).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    });
  });

  it('says so when signing out fails, and stays', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'DELETE /api/v1/session': () => apiError(503, 'unavailable'),
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('ระบบไม่ว่างในขณะนี้');
    expect(location()).toBe('/');
    expect(screen.getByRole('button', { name: 'ออกจากระบบ' })).toBeEnabled();
  });

  it('treats signing out of a session that has already ended as signed out', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'DELETE /api/v1/session': () => apiError(401, 'no_session'),
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('forgets the session and member data after signing out, but keeps the hospital', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'DELETE /api/v1/session': () => new Response(null, { status: 204 }),
    });
    const client = newQueryClient();
    client.setQueryData(['shifts'], ['a shift']);
    render(
      <QueryClientProvider client={client}>
        <HomeScreen />
      </QueryClientProvider>,
    );
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(client.getQueryData(keys.session)).toBeNull();
    expect(client.getQueryData(['shifts'])).toBeUndefined();
    expect(client.getQueryData(keys.org)).toEqual({
      name: 'โรงพยาบาลวัฒนา',
      slug: 'wattana',
      defaultLanguage: 'th',
      timeZone: 'Asia/Bangkok',
    });
  });
});
