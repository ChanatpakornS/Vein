import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SetPasswordScreen } from './SetPasswordScreen';

describe('AC-09 first sign-in sets a password', () => {
  it('sets a password, with no current one, then asks to link LINE', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => json(session()),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    expect(screen.queryByLabelText('รหัสผ่านปัจจุบัน')).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(location()).toBe('/link-line');
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/session/password',
      body: { password: 'correct horse 1' },
    });
  });

  it('will not send a password the two fields disagree on', async () => {
    const seen = serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('รหัสผ่านทั้งสองช่องไม่ตรงกัน');
    expect(seen.some((r) => r.method === 'PUT')).toBe(false);
  });

  it("shows the server's password rule in Thai", async () => {
    serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => apiError(422, 'password_too_short', { min: 8 }),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'short');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รหัสผ่านต้องมีอย่างน้อย 8 ตัวอักษร',
    );
  });

  it('asks for the current password once one is set, and goes home if LINE is linked', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session({ lineLinked: true })),
      'PUT /api/v1/session/password': () => json(session({ lineLinked: true })),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านปัจจุบัน'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('รหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/session/password',
      body: { currentPassword: 'correct horse 1', password: 'correct horse 2' },
    });
  });

  it('sends a visitor without a session to sign in', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(<SetPasswordScreen />, '/set-password');
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
  });
});
