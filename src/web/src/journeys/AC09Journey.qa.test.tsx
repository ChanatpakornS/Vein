import { cleanup, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { vi } from 'vitest';
import type { Session } from '@/lib/api/client';
import { browser } from '@/lib/browser';
import { SessionGate } from '@/components/ui/SessionGate';
import { setLanguage } from '@/lib/i18n';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { FirstSignInScreen } from '@/features/auth/FirstSignInScreen';
import { HomeScreen } from '@/features/home/HomeScreen';
import { LinkLineScreen } from '@/features/account/LinkLineScreen';
import { SetPasswordScreen } from '@/features/auth/SetPasswordScreen';
import { SignInScreen } from '@/features/auth/SignInScreen';

// QA acceptance tests for AC-09 (VEIN-026). They drive the real screens, the
// real SessionGate and the real query cache against a fake API that keeps
// state, as the server does: a code works once, a session without a
// password reaches no member call, and signing out ends the session.

const CODE = 'P7JBX-QHV07';
const CONSENT_TH = 'ฉันยินยอมให้ Vein เชื่อมต่อกับบัญชี LINE ของฉันเพื่อส่งการแจ้งเตือน';
const WRONG_TH = 'รหัสพนักงาน รหัสผ่าน หรือรหัสครั้งเดียวไม่ถูกต้อง';

// page is what app/ serves at path: the member pages sit behind SessionGate.
function page(path: string): ReactElement {
  switch (path) {
    case '/first-sign-in':
      return <FirstSignInScreen />;
    case '/set-password':
      return <SetPasswordScreen />;
    case '/sign-in':
      return <SignInScreen />;
    case '/link-line':
      return (
        <SessionGate>
          <LinkLineScreen />
        </SessionGate>
      );
    case '/':
      return (
        <SessionGate>
          <HomeScreen />
        </SessionGate>
      );
    default:
      throw new Error(`no page at ${path}`);
  }
}

// open loads path as a new page load: a fresh query cache, as a browser
// that navigates to it has.
function open(path: string) {
  cleanup();
  renderAt(page(new URL(path, 'http://localhost').pathname), path);
}

// server is a fake API with the server's rules for one invited person.
function server() {
  const state = {
    signedIn: false,
    passwordSet: false,
    password: '',
    codeUsed: false,
    consents: [] as unknown[],
  };
  const current = (): Session => session({ passwordSet: state.passwordSet });
  const seen = serve({
    'GET /api/v1/session': () => (state.signedIn ? json(current()) : apiError(401, 'no_session')),
    'POST /api/v1/session/code': async (r) => {
      const body = (await r.json()) as { staffId: string; code: string };
      const typed = body.code.toUpperCase().replace(/[^0-9A-Z]/g, '');
      if (body.staffId !== 'A0001' || typed !== CODE.replace('-', '') || state.codeUsed) {
        return apiError(401, 'invalid_credentials');
      }
      state.codeUsed = true;
      state.signedIn = true;
      return json(current());
    },
    'PUT /api/v1/session/password': async (r) => {
      if (!state.signedIn) {
        return apiError(401, 'no_session');
      }
      const body = (await r.json()) as { password: string };
      if (body.password.length < 8) {
        return apiError(422, 'password_too_short', { min: 8 });
      }
      state.password = body.password;
      state.passwordSet = true;
      return json(current());
    },
    'POST /api/v1/line/link': async (r) => {
      if (!state.signedIn) {
        return apiError(401, 'no_session');
      }
      if (!state.passwordSet) {
        return apiError(403, 'password_required');
      }
      const body = (await r.json()) as { consent?: unknown };
      state.consents.push(body.consent);
      if (body.consent !== true) {
        return apiError(422, 'consent_required');
      }
      return json({ authorizeUrl: 'https://access.line.me/oauth2/v2.1/authorize?state=qa' });
    },
    'DELETE /api/v1/session': () => {
      state.signedIn = false;
      return new Response(null, { status: 204 });
    },
    'POST /api/v1/session': async (r) => {
      const body = (await r.json()) as { staffId: string; password: string };
      if (body.staffId !== 'A0001' || !state.passwordSet || body.password !== state.password) {
        return apiError(401, 'invalid_credentials');
      }
      state.signedIn = true;
      return json(current());
    },
  });
  return { state, seen };
}

async function arriveAt(path: string) {
  await waitFor(() => {
    expect(location()).toBe(path);
  });
}

describe('AC-09 first sign-in, the whole journey (QA)', () => {
  it('code, then a password, then asked to link LINE with consent, skip, home; sign out and back in', async () => {
    const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
    const { state, seen } = server();

    // No session: home sends the visitor to sign in, and shows nothing of a member.
    open('/');
    await arriveAt('/sign-in');
    expect(screen.queryByRole('button', { name: 'ออกจากระบบ' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: /สวัสดี/ })).not.toBeInTheDocument();

    // A wrong code and an unknown staff ID read alike, in Thai, and keep the person here.
    open('/first-sign-in');
    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบครั้งแรก' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('th');
    await userEvent.type(screen.getByLabelText('รหัสพนักงาน'), 'Z9999');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), CODE);
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(WRONG_TH);
    await userEvent.clear(screen.getByLabelText('รหัสพนักงาน'));
    await userEvent.type(screen.getByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.clear(screen.getByLabelText('รหัสครั้งเดียว'));
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), 'AAAAA-BBBBB');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    await waitFor(() => {
      expect(seen.filter((r) => r.path === '/api/v1/session/code')).toHaveLength(2);
    });
    expect(await screen.findByRole('alert')).toHaveTextContent(WRONG_TH);
    expect(location()).toBe('/first-sign-in');

    // The right code, typed in lower case, signs them in; they set a password next.
    await userEvent.clear(screen.getByLabelText('รหัสครั้งเดียว'));
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), CODE.toLowerCase());
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    await arriveAt('/set-password');

    // Until they set it, the member pages are out of reach.
    for (const member of ['/', '/link-line']) {
      open(member);
      await arriveAt('/set-password');
      expect(screen.queryByRole('heading', { name: /สวัสดี/ })).not.toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'เชื่อมต่อ LINE' })).not.toBeInTheDocument();
    }

    // Setting the password: the rule shows, the server's rule is shown when broken.
    open('/set-password');
    const fresh = await screen.findByLabelText('รหัสผ่านใหม่');
    expect(fresh).toHaveAccessibleDescription('อย่างน้อย 8 ตัวอักษร');
    expect(screen.queryByLabelText('รหัสผ่านปัจจุบัน')).not.toBeInTheDocument();
    await userEvent.type(fresh, 'short');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รหัสผ่านต้องมีอย่างน้อย 8 ตัวอักษร',
    );
    expect(state.passwordSet).toBe(false);
    await userEvent.clear(fresh);
    await userEvent.type(fresh, 'correct horse 1');
    await userEvent.clear(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'));
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await arriveAt('/link-line');

    // Asked to link LINE: nothing is sent without explicit consent.
    open('/link-line');
    const link = await screen.findByRole('button', { name: 'เชื่อมต่อ LINE' });
    const box = screen.getByLabelText(CONSENT_TH);
    expect(box).not.toBeChecked();
    expect(link).toBeDisabled();
    await userEvent.click(link);
    expect(state.consents).toEqual([]);
    await userEvent.click(box);
    expect(link).toBeEnabled();
    await userEvent.click(box);
    expect(link).toBeDisabled();
    await userEvent.click(box);
    await userEvent.click(link);
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith('https://access.line.me/oauth2/v2.1/authorize?state=qa');
    });
    expect(state.consents).toEqual([true]);

    // Or they skip it, and land home.
    open('/link-line');
    expect(await screen.findByRole('link', { name: 'ข้ามไปก่อน' })).toHaveAttribute('href', '/');
    open('/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    expect(await screen.findByText('ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา')).toBeInTheDocument();

    // Signing out ends the session; home then shows nothing of theirs.
    await userEvent.click(screen.getByRole('button', { name: 'ออกจากระบบ' }));
    await arriveAt('/sign-in');
    expect(state.signedIn).toBe(false);
    open('/');
    await arriveAt('/sign-in');
    expect(screen.queryByRole('heading', { name: /สวัสดี/ })).not.toBeInTheDocument();

    // The code worked once; afterwards they sign in with the password.
    open('/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), CODE);
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(WRONG_TH);
    open('/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await arriveAt('/');
    open('/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
  });
});

describe('AC-09 first sign-in, details (QA)', () => {
  const outcomes = [
    {
      result: 'linked',
      role: 'status',
      th: 'เชื่อมต่อ LINE เรียบร้อยแล้ว',
      en: 'LINE is linked.',
    },
    {
      result: 'cancelled',
      role: 'alert',
      th: 'ยังไม่ได้เชื่อมต่อ LINE เพราะยกเลิกที่หน้าของ LINE',
      en: "LINE is not linked: it was cancelled on LINE's page.",
    },
    {
      result: 'failed',
      role: 'alert',
      th: 'เชื่อมต่อ LINE ไม่สำเร็จ โปรดลองใหม่อีกครั้ง',
      en: 'LINE could not be linked. Please try again.',
    },
    {
      result: 'taken',
      role: 'alert',
      th: 'บัญชี LINE นี้เชื่อมต่อกับผู้ใช้คนอื่นแล้ว',
      en: 'This LINE account is linked to someone else.',
    },
  ] as const;

  for (const o of outcomes) {
    it(`LINE sending the person back with result=${o.result} says so, in Thai and English`, async () => {
      serve({});
      renderAt(<LinkLineScreen />, `/link-line?result=${o.result}`);
      expect(await screen.findByRole(o.role)).toHaveTextContent(o.th);
      if (o.result === 'linked') {
        expect(screen.getByRole('link', { name: 'ไปต่อ' })).toHaveAttribute('href', '/');
        expect(screen.queryByLabelText(CONSENT_TH)).not.toBeInTheDocument();
      } else {
        // Not linked: they are asked again, with consent unticked, and may skip.
        expect(screen.getByLabelText(CONSENT_TH)).not.toBeChecked();
        expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
        expect(screen.getByRole('link', { name: 'ข้ามไปก่อน' })).toHaveAttribute('href', '/');
      }
      await userEvent.click(screen.getByRole('button', { name: 'English' }));
      expect(await screen.findByRole(o.role)).toHaveTextContent(o.en);
    });
  }

  it('an unknown result says nothing about linking and still asks for consent', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line?result=bogus');
    expect(await screen.findByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('a lock on the code screen says until when, and does not move on', async () => {
    serve({
      'POST /api/v1/session/code': () => apiError(429, 'locked', { until: '2026-10-04T09:15:00Z' }),
    });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), CODE);
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    const time = new Date('2026-10-04T09:15:00Z').toLocaleTimeString('th', {
      hour: '2-digit',
      minute: '2-digit',
    });
    expect(await screen.findByRole('alert')).toHaveTextContent(
      `ลองผิดหลายครั้งเกินไป ลองใหม่ได้หลังเวลา ${time}`,
    );
    expect(location()).toBe('/first-sign-in');
  });

  it('the first sign-in reads in English when English is chosen', async () => {
    setLanguage('en');
    serve({ 'POST /api/v1/session/code': () => apiError(401, 'invalid_credentials') });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    expect(await screen.findByRole('heading', { name: 'First sign-in' })).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Staff ID'), 'A0001');
    await userEvent.type(screen.getByLabelText('One-time code'), 'WRONG-CODE0');
    await userEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The staff ID, password or code is wrong.',
    );
  });

  it('the person sees the password rule before typing one, in English too', async () => {
    serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SetPasswordScreen />, '/set-password');
    expect(await screen.findByLabelText('รหัสผ่านใหม่')).toHaveAccessibleDescription(
      'อย่างน้อย 8 ตัวอักษร',
    );
    await userEvent.click(screen.getByRole('button', { name: 'English' }));
    expect(await screen.findByLabelText('New password')).toHaveAccessibleDescription(
      'At least 8 characters',
    );
  });

  it('a password sign-in of a person who has no password yet goes to set one', async () => {
    serve({ 'POST /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'whatever 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await arriveAt('/set-password');
  });

  it('signing out on home leaves nothing of the person on the page', async () => {
    let signedIn = true;
    serve({
      'GET /api/v1/session': () => (signedIn ? json(session()) : apiError(401, 'no_session')),
      'DELETE /api/v1/session': () => {
        signedIn = false;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(
      <SessionGate>
        <HomeScreen />
      </SessionGate>,
      '/',
    );
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    await arriveAt('/sign-in');
    // The stand-in router does not unmount the page, so this checks the
    // cache: nothing of the person is left to show.
    await waitFor(() => {
      expect(screen.queryByText(/สมชาย ใจดี/)).not.toBeInTheDocument();
    });
  });
});
