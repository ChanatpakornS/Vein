import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { FirstSignInScreen } from './FirstSignInScreen';

describe('AC-09 first sign-in with a one-time code', () => {
  it('signs in with staff ID and code, then goes to set a password', async () => {
    const seen = serve({
      'POST /api/v1/session/code': () => json(session({ passwordSet: false })),
    });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), '83aca 3wvxd');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/session/code',
      body: { staffId: 'A0001', code: '83aca 3wvxd' },
    });
  });

  it('says a refused code in Thai, whatever was wrong', async () => {
    serve({ 'POST /api/v1/session/code': () => apiError(401, 'invalid_credentials') });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), 'WRONG-CODE0');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รหัสพนักงาน รหัสผ่าน หรือรหัสครั้งเดียวไม่ถูกต้อง',
    );
    expect(location()).toBe('/first-sign-in');
  });

  it('stays disabled after the code is accepted, so a second tap sends nothing', async () => {
    let answer: (r: Response) => void = () => undefined;
    const seen = serve({
      'POST /api/v1/session/code': () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), '83aca 3wvxd');
    const next = screen.getByRole('button', { name: 'ถัดไป' });
    await userEvent.click(next);
    expect(next).toBeDisabled();
    answer(json(session({ passwordSet: false })));
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
    expect(next).toBeDisabled();
    expect(screen.getByLabelText('รหัสครั้งเดียว')).toBeDisabled();
    await userEvent.click(next);
    expect(seen.filter((r) => r.path === '/api/v1/session/code')).toHaveLength(1);
  });

  it('marks both fields invalid and moves focus to the first after a refused code', async () => {
    serve({ 'POST /api/v1/session/code': () => apiError(401, 'invalid_credentials') });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), 'WRONG-CODE0');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    const alert = await screen.findByRole('alert');
    const staffId = screen.getByLabelText('รหัสพนักงาน');
    const code = screen.getByLabelText('รหัสครั้งเดียว');
    await waitFor(() => {
      expect(staffId).toHaveFocus();
    });
    for (const field of [staffId, code]) {
      expect(field).toHaveAttribute('aria-invalid', 'true');
      expect(field).toHaveAccessibleDescription(alert.textContent);
    }
  });

  it('moves focus to the message when the refusal is not about a field', async () => {
    serve({ 'POST /api/v1/session/code': () => apiError(503, 'unavailable') });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), 'WRONG-CODE0');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    const alert = await screen.findByRole('alert');
    await waitFor(() => {
      expect(alert).toHaveFocus();
    });
    expect(screen.getByLabelText('รหัสพนักงาน')).not.toHaveAttribute('aria-invalid', 'true');
  });
});
