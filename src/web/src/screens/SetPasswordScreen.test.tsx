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

  describe('when the session cannot be loaded', () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });
    afterEach(() => {
      vi.useRealTimers();
    });

    it('says what went wrong, not loading forever', async () => {
      serve({ 'GET /api/v1/session': () => apiError(500, 'internal') });
      renderAt(<SetPasswordScreen />, '/set-password');
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง',
      );
      expect(screen.queryByText('กำลังโหลด…')).not.toBeInTheDocument();
    });
  });

  it('sends a person whose session ended while typing to sign in', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => apiError(401, 'no_session'),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
  });

  it('says a wrong current password, marks that field and moves focus to it', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'PUT /api/v1/session/password': () => apiError(403, 'wrong_password'),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านปัจจุบัน'), 'not it');
    await userEvent.type(screen.getByLabelText('รหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('รหัสผ่านปัจจุบันไม่ถูกต้อง');
    const current = screen.getByLabelText('รหัสผ่านปัจจุบัน');
    expect(current).toHaveAttribute('aria-invalid', 'true');
    expect(current).toHaveAccessibleDescription('รหัสผ่านปัจจุบันไม่ถูกต้อง');
    await waitFor(() => {
      expect(current).toHaveFocus();
    });
    expect(screen.getByLabelText('รหัสผ่านใหม่')).not.toHaveAttribute('aria-invalid', 'true');
    expect(location()).toBe('/set-password');
  });

  it("ties the server's password rule to the new password field", async () => {
    serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => apiError(422, 'password_too_short', { min: 8 }),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'short');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await screen.findByRole('alert');
    const fresh = screen.getByLabelText('รหัสผ่านใหม่');
    expect(fresh).toHaveAttribute('aria-invalid', 'true');
    expect(fresh).toHaveAccessibleDescription(
      'อย่างน้อย 8 ตัวอักษร รหัสผ่านต้องมีอย่างน้อย 8 ตัวอักษร',
    );
    await waitFor(() => {
      expect(fresh).toHaveFocus();
    });
  });

  it("clears the server's message when the two fields then disagree, and marks the confirmation", async () => {
    serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => apiError(422, 'password_too_short', { min: 8 }),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'short');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('รหัสผ่านต้องมีอย่างน้อย');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('รหัสผ่านทั้งสองช่องไม่ตรงกัน');
    });
    expect(screen.getAllByRole('alert')).toHaveLength(1);
    const confirm = screen.getByLabelText('ยืนยันรหัสผ่านใหม่');
    expect(confirm).toHaveAttribute('aria-invalid', 'true');
    expect(confirm).toHaveFocus();
  });

  it('keeps the form as it was, and disabled, after the password is saved', async () => {
    let answer: (r: Response) => void = () => undefined;
    const seen = serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 1');
    const save = screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' });
    await userEvent.click(save);
    expect(save).toBeDisabled();
    answer(json(session()));
    await waitFor(() => {
      expect(location()).toBe('/link-line');
    });
    expect(screen.queryByLabelText('รหัสผ่านปัจจุบัน')).not.toBeInTheDocument();
    expect(save).toBeDisabled();
    await userEvent.click(save);
    expect(seen.filter((r) => r.method === 'PUT')).toHaveLength(1);
  });
});
