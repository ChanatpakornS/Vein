import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { keys, newQueryClient } from '@/lib/api/queries';
import { setLanguage } from '@/lib/i18n';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { SignInScreen, safeNext } from './SignInScreen';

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

  it('opens the page the person was sent from, and only a page of this app', async () => {
    serve({ 'POST /api/v1/session': () => json(session()) });
    renderAt(<SignInScreen />, '/sign-in?next=%2Flink-line%3Fresult%3Dfailed');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/link-line?result=failed');
    });
    for (const next of ['//evil.example/', '/\\evil.example', 'https://evil.example/', null]) {
      expect(safeNext(next)).toBe('/');
    }
  });

  it('never follows a next that a browser would read as another site', () => {
    // Browsers drop tabs and newlines from a URL before reading it.
    for (const next of [
      '/\t/evil.example',
      '/\n/evil.example',
      '/\r/evil.example',
      '/\t\\evil.example',
      '/\n\\evil.example',
      '\t//evil.example',
      'javascript:alert(1)',
      '',
    ]) {
      expect(safeNext(next)).toBe('/');
    }
  });

  it('keeps the path, query and hash of a next of this app', () => {
    expect(safeNext('/admin/people?q=a%2Fb#top')).toBe('/admin/people?q=a%2Fb#top');
  });

  it('forgets what was loaded for another person', async () => {
    serve({
      'POST /api/v1/session': () =>
        json(
          session({
            person: { id: '0b5f7f2b-0000-4c47-9d1a-6f1c2a526a0e', staffId: 'B0002', name: 'B' },
          }),
        ),
    });
    const client = newQueryClient();
    client.setQueryData(keys.session, null);
    client.setQueryData(['setup'], { steps: [] });
    render(
      <QueryClientProvider client={client}>
        <SignInScreen />
      </QueryClientProvider>,
    );
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'B0002');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(client.getQueryData(['setup'])).toBeUndefined();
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

  it('stays disabled after signing in, so a second tap sends nothing', async () => {
    let answer: (r: Response) => void = () => undefined;
    const seen = serve({
      'POST /api/v1/session': () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    const submit = screen.getByRole('button', { name: 'เข้าสู่ระบบ' });
    await userEvent.click(submit);
    expect(submit).toBeDisabled();
    answer(json(session()));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(submit).toBeDisabled();
    await userEvent.click(submit);
    expect(seen.filter((r) => r.path === '/api/v1/session')).toHaveLength(1);
  });

  it('says a wrong password in English when English is chosen, and marks the fields', async () => {
    setLanguage('en');
    serve({ 'POST /api/v1/session': () => apiError(401, 'invalid_credentials') });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('Staff ID'), 'A0001');
    await userEvent.type(screen.getByLabelText('Password'), 'wrong');
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The staff ID, password or code is wrong.',
    );
    expect(screen.getByLabelText('Password')).toHaveAttribute('aria-invalid', 'true');
    await waitFor(() => {
      expect(screen.getByLabelText('Staff ID')).toHaveFocus();
    });
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeEnabled();
  });
});
