import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { browser } from '../browser';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { LinkLineScreen } from './LinkLineScreen';

const consent = 'ฉันยินยอมให้ Vein เชื่อมต่อกับบัญชี LINE ของฉันเพื่อส่งการแจ้งเตือน';

describe('AC-09 first sign-in asks to link LINE, with explicit consent', () => {
  it('links LINE only once the person agrees', async () => {
    const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
    const seen = serve({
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
    serve({});
    renderAt(<LinkLineScreen />, '/link-line');
    expect(await screen.findByRole('link', { name: 'ข้ามไปก่อน' })).toHaveAttribute('href', '/');
  });

  it('says when LINE cannot be linked yet', async () => {
    serve({ 'POST /api/v1/line/link': () => apiError(503, 'line_unavailable') });
    renderAt(<LinkLineScreen />, '/link-line');
    await userEvent.click(await screen.findByLabelText(consent));
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('ยังเชื่อมต่อ LINE ไม่ได้ในขณะนี้');
  });

  it('says how linking went when LINE sends the person back', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line?result=linked');
    expect(await screen.findByRole('status')).toHaveTextContent('เชื่อมต่อ LINE เรียบร้อยแล้ว');
    expect(screen.getByRole('link', { name: 'ไปต่อ' })).toHaveAttribute('href', '/');
  });

  it('says so when linking failed, and asks for consent again', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line?result=failed');
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อ LINE ไม่สำเร็จ');
    expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
  });
});
