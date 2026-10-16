import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { SignInScreen } from '@/features/auth/SignInScreen';
import { apiError, json, mockFetch } from '@/test/fetch';
import { setLanguage } from '@/lib/i18n';
import { renderAt } from '@/test/render';

describe('the app frame', () => {
  it('shows the hospital this address names, in Thai by default', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }) });
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByText('โรงพยาบาลวัฒนา')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('th');
  });

  it('switches to English and back, and keeps the choice', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'Wattana Hospital', slug: 'wattana' }) });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.click(await screen.findByRole('button', { name: 'English' }));
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('en');
    expect(localStorage.getItem('vein.language')).toBe('en');
    await userEvent.click(screen.getByRole('button', { name: 'ไทย' }));
    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
  });

  it('says so when no hospital uses the address, and shows nothing else', async () => {
    mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบโรงพยาบาลของที่อยู่นี้');
    expect(screen.queryByRole('heading', { name: 'เข้าสู่ระบบ' })).not.toBeInTheDocument();
    expect(screen.queryByRole('main')).not.toBeInTheDocument();
  });

  it("AC-08 speaks the hospital's default language until this browser picks one", async () => {
    localStorage.clear();
    mockFetch({
      'GET /api/v1/org': () =>
        json({ name: 'Wattana Hospital', slug: 'wattana', defaultLanguage: 'en' }),
    });
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    expect(localStorage.getItem('vein.language')).toBeNull();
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
      renderAt(<SignInScreen />, '/sign-in');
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
      renderAt(<SignInScreen />, '/sign-in');
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Vein cannot be reached right now. Please try again.',
      );
      expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    });
  });
});
