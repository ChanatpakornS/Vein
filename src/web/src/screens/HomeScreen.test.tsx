import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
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
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'ไม่สามารถเชื่อมต่อ Vein ได้ในขณะนี้ โปรดลองใหม่อีกครั้ง',
      );
      expect(screen.queryByText('กำลังโหลด…')).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    });
  });
});
