import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SignInScreen } from './SignInScreen';

describe('signing in with a password', () => {
  it('signs in with staff ID and password and goes home', async () => {
    const seen = serve({ 'POST /api/v1/session': () => json(session()) });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/session',
      body: { staffId: 'A0001', password: 'correct horse 1' },
    });
  });

  it('says when sign-in is locked, and until when', async () => {
    serve({
      'POST /api/v1/session': () => apiError(429, 'locked', { until: '2026-10-04T09:15:00Z' }),
    });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'wrong');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    const time = new Date('2026-10-04T09:15:00Z').toLocaleTimeString('th', {
      hour: '2-digit',
      minute: '2-digit',
    });
    expect(await screen.findByRole('alert')).toHaveTextContent(`ลองใหม่ได้หลังเวลา ${time}`);
  });

  it('offers the first sign-in with a code', async () => {
    serve({});
    renderAt(<SignInScreen />, '/sign-in');
    expect(
      await screen.findByRole('link', { name: 'เข้าสู่ระบบครั้งแรก? ใช้รหัสครั้งเดียว' }),
    ).toHaveAttribute('href', '/first-sign-in');
  });
});
