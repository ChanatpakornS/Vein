import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HomeScreen } from '../screens/HomeScreen';
import { apiError, json, mockFetch } from '../test/fetch';
import { setLanguage } from '../i18n';
import { renderAt } from '../test/render';

describe('the app frame', () => {
  it('shows the hospital this address names, in Thai by default', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }) });
    renderAt(<HomeScreen />);
    expect(
      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา' }),
    ).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('th');
  });

  it('switches to English and back, and keeps the choice', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'Wattana Hospital', slug: 'wattana' }) });
    renderAt(<HomeScreen />);
    await userEvent.click(await screen.findByRole('button', { name: 'English' }));
    expect(
      await screen.findByRole('heading', { name: 'Welcome to Wattana Hospital' }),
    ).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('en');
    expect(localStorage.getItem('vein.language')).toBe('en');
    await userEvent.click(screen.getByRole('button', { name: 'ไทย' }));
    expect(
      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ Wattana Hospital' }),
    ).toBeInTheDocument();
  });

  it('says so when no hospital uses the address', async () => {
    mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบโรงพยาบาลของที่อยู่นี้');
  });

  describe('when the hospital cannot be loaded', () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });
    afterEach(() => {
      vi.useRealTimers();
    });

    it('says Vein is unavailable after a server error, not loading forever', async () => {
      mockFetch({ 'GET /api/v1/org': () => apiError(500, 'internal') });
      renderAt(<HomeScreen />);
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'ไม่สามารถเชื่อมต่อ Vein ได้ในขณะนี้ โปรดลองใหม่อีกครั้ง',
      );
      expect(screen.queryByText('กำลังโหลด…')).not.toBeInTheDocument();
    });

    it('says so in English too, when the network fails', async () => {
      setLanguage('en');
      mockFetch({
        'GET /api/v1/org': () => {
          throw new TypeError('Failed to fetch');
        },
      });
      renderAt(<HomeScreen />);
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Vein cannot be reached right now. Please try again.',
      );
      expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    });
  });

  it('shows loading until the hospital arrives', async () => {
    mockFetch({ 'GET /api/v1/org': () => new Promise<Response>(() => undefined) });
    renderAt(<HomeScreen />);
    expect(await screen.findByText('กำลังโหลด…')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
