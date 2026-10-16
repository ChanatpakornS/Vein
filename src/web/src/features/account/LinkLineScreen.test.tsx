import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { browser } from '@/lib/browser';
import { SessionGate } from '@/components/ui/SessionGate';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { LinkLineScreen } from './LinkLineScreen';

const consent = 'ฉันยินยอมให้ Vein เชื่อมต่อกับบัญชี LINE ของฉันเพื่อส่งการแจ้งเตือน';

describe('AC-09 first sign-in asks to link LINE, with explicit consent', () => {
  it('links LINE only once the person agrees', async () => {
    const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'POST /api/v1/line/link': () =>
        json({ authorizeUrl: 'https://access.line.me/oauth2/v2.1/authorize?state=s' }),
    });
    renderAt(<LinkLineScreen />, '/link-line');
    const link = await screen.findByRole('button', { name: 'เชื่อมต่อ LINE' });
    expect(link).toBeDisabled();
    await userEvent.click(screen.getByLabelText(consent));
    expect(link).toBeEnabled();
    await userEvent.click(link);
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith('https://access.line.me/oauth2/v2.1/authorize?state=s');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/line/link',
      body: { consent: true },
    });
  });

  it('lets the person skip linking for now', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<LinkLineScreen />, '/link-line');
    expect(await screen.findByRole('link', { name: 'ข้ามไปก่อน' })).toHaveAttribute('href', '/');
  });

  it('says when LINE cannot be linked yet', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'POST /api/v1/line/link': () => apiError(503, 'line_unavailable'),
    });
    renderAt(<LinkLineScreen />, '/link-line');
    await userEvent.click(await screen.findByLabelText(consent));
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('ยังเชื่อมต่อ LINE ไม่ได้ในขณะนี้');
  });

  it('says how linking went when LINE sends the person back', async () => {
    serve({ 'GET /api/v1/session': () => json(session({ lineLinked: true })) });
    renderAt(<LinkLineScreen />, '/link-line?result=linked');
    expect(await screen.findByRole('status')).toHaveTextContent('เชื่อมต่อ LINE เรียบร้อยแล้ว');
    expect(screen.getByRole('link', { name: 'ไปต่อ' })).toHaveAttribute('href', '/');
  });

  it('says so when linking failed, and asks for consent again', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<LinkLineScreen />, '/link-line?result=failed');
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อ LINE ไม่สำเร็จ');
    expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
  });

  it('does not say LINE is linked when the session says it is not', async () => {
    serve({ 'GET /api/v1/session': () => json(session({ lineLinked: false })) });
    renderAt(<LinkLineScreen />, '/link-line?result=linked');
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อ LINE ไม่สำเร็จ');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ไปต่อ' })).not.toBeInTheDocument();
    expect(screen.getByLabelText(consent)).not.toBeChecked();
    expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
  });

  it('keeps the link button disabled once linking has started', async () => {
    const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'POST /api/v1/line/link': () =>
        json({ authorizeUrl: 'https://access.line.me/oauth2/v2.1/authorize?state=s' }),
    });
    renderAt(<LinkLineScreen />, '/link-line');
    await userEvent.click(await screen.findByLabelText(consent));
    const link = screen.getByRole('button', { name: 'เชื่อมต่อ LINE' });
    await userEvent.click(link);
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    expect(link).toBeDisabled();
    await userEvent.click(link);
    expect(seen.filter((r) => r.path === '/api/v1/line/link')).toHaveLength(1);
    expect(assign).toHaveBeenCalledTimes(1);
  });

  for (const url of ['http://access.line.me/authorize', 'javascript:alert(1)', 'not a url']) {
    it(`does not follow an authorize URL that is not https: ${url}`, async () => {
      const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
      serve({
        'GET /api/v1/session': () => json(session()),
        'POST /api/v1/line/link': () => json({ authorizeUrl: url }),
      });
      renderAt(<LinkLineScreen />, '/link-line');
      await userEvent.click(await screen.findByLabelText(consent));
      await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง',
      );
      expect(assign).not.toHaveBeenCalled();
    });
  }

  it('sends a person whose session has ended to sign in, and back here after', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'POST /api/v1/line/link': () => apiError(401, 'no_session'),
    });
    renderAt(
      <SessionGate>
        <LinkLineScreen />
      </SessionGate>,
      '/link-line',
    );
    await userEvent.click(await screen.findByLabelText(consent));
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in?next=%2Flink-line');
    });
  });

  it('sends a person who has no password to set one', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'POST /api/v1/line/link': () => apiError(403, 'password_required'),
    });
    renderAt(
      <SessionGate>
        <LinkLineScreen />
      </SessionGate>,
      '/link-line',
    );
    await userEvent.click(await screen.findByLabelText(consent));
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
  });
});
