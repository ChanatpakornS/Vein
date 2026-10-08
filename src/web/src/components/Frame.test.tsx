import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HomeScreen } from '../screens/HomeScreen';
import { apiError, json, mockFetch } from '../test/fetch';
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
});
