import { QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import type { Settings } from '../api/admin';
import type { Session } from '../api/client';
import { newQueryClient } from '../api/queries';
import { Frame } from '../components/Frame';
import { SessionGate } from '../components/SessionGate';
import { setLanguage } from '../i18n';
import { apiError, json, type Reply } from '../test/fetch';
import { goTo, location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { RulesScreen } from './RulesScreen';
import { SettingsScreen } from './SettingsScreen';

// QA acceptance tests for AC-07 and AC-08 as VEIN-040 scopes them: the rules
// step shows a new organisation's rules read-only; settings set the trade
// cutoff (1 to 720 hours, 24 by default) and the default language (Thai by
// default), and connect, change and disconnect LINE, never showing the secret
// or token back. A fake API keeps the settings, the channel and the staff's
// LINE links and applies the real API's rules: bounds, the root-only
// org.manage check, and links cleared when the login channel ID changes
// (product default 6).

const ROOT = '7a1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01';
const CHILD = '7a1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e02';
const SECRET = 'fedcba9876543210fedcba9876543210';
const TOKEN = 'qa-token.ABCDEFGHIJKLMNOPQRSTUVWXYZ';
const SECRET2 = '00112233445566778899aabbccddeeff';
const TOKEN2 = 'qa-token-two.0123456789';

type Channel = { id: string; secret: string; token: string; at: string };

// fakeApi is the settings API of one organisation, as the real API answers
// it, for a person whose org.manage grants are at the given units.
function fakeApi(manageAt: string[], start: { linked?: boolean; channel?: Channel } = {}) {
  const state = {
    cutoff: 24,
    language: 'th' as 'th' | 'en',
    channel: start.channel,
    linked: start.linked ?? false,
  };
  const allowed = manageAt.includes(ROOT);
  const body = (): Settings => ({
    tradeCutoffHours: state.cutoff,
    defaultLanguage: state.language,
    line: state.channel
      ? { connected: true, loginChannelId: state.channel.id, connectedAt: state.channel.at }
      : { connected: false },
  });
  const me = (): Session =>
    session({
      lineLinked: state.linked,
      grants: manageAt.map((unitId) => ({ unitId, permissions: ['org.manage'] })),
    });
  const replies: Record<string, Reply> = {
    'GET /api/v1/org': () =>
      json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana', defaultLanguage: state.language }),
    'GET /api/v1/session': () => json(me()),
    'GET /api/v1/settings': () => (allowed ? json(body()) : apiError(403, 'forbidden')),
    'PUT /api/v1/settings': async (r) => {
      if (!allowed) return apiError(403, 'forbidden');
      const b = (await r.json()) as { tradeCutoffHours: number; defaultLanguage: string };
      if (
        !Number.isInteger(b.tradeCutoffHours) ||
        b.tradeCutoffHours < 1 ||
        b.tradeCutoffHours > 720
      )
        return apiError(422, 'cutoff_invalid', { max: 720 });
      if (b.defaultLanguage !== 'th' && b.defaultLanguage !== 'en')
        return apiError(422, 'language_invalid');
      state.cutoff = b.tradeCutoffHours;
      state.language = b.defaultLanguage;
      return json(body());
    },
    'PUT /api/v1/settings/line': async (r) => {
      if (!allowed) return apiError(403, 'forbidden');
      const b = (await r.json()) as {
        loginChannelId: string;
        loginChannelSecret: string;
        messagingAccessToken: string;
      };
      if (
        !/^\d{6,20}$/.test(b.loginChannelId) ||
        !/^[0-9a-f]{32}$/.test(b.loginChannelSecret) ||
        b.messagingAccessToken.trim() === ''
      )
        return apiError(422, 'line_channel_invalid');
      if (state.channel?.id !== b.loginChannelId) state.linked = false;
      state.channel = {
        id: b.loginChannelId,
        secret: b.loginChannelSecret,
        token: b.messagingAccessToken,
        at: new Date().toISOString(),
      };
      return json(body());
    },
    'DELETE /api/v1/settings/line': () => {
      if (!allowed) return apiError(403, 'forbidden');
      if (state.channel) state.linked = false;
      state.channel = undefined;
      return new Response(null, { status: 204 });
    },
  };
  return { state, replies };
}

const rootAdmin = (start?: Parameters<typeof fakeApi>[1]) => fakeApi([ROOT], start);
const connectedChannel = (): Channel => ({
  id: '1650000000',
  secret: SECRET,
  token: TOKEN,
  at: new Date().toISOString(),
});

// gated is the settings page as app/(member) renders it.
function gated(ui: ReactElement): ReactElement {
  return <SessionGate>{ui}</SessionGate>;
}

const cutoffLabel = {
  en: 'Trade cutoff: hours before a shift starts',
  th: 'ปิดการแลกเวร: กี่ชั่วโมงก่อนเริ่มเวร',
};

async function setCutoff(value: string, label = cutoffLabel.en) {
  const input = await screen.findByLabelText(label);
  await userEvent.clear(input);
  if (value) await userEvent.type(input, value);
}

async function fillLine(
  id: string,
  secret: string,
  token: string,
  labels = [
    'LINE Login channel ID',
    'LINE Login channel secret',
    'Messaging API channel access token',
  ],
) {
  await userEvent.type(await screen.findByLabelText(labels[0] ?? ''), id);
  await userEvent.type(screen.getByLabelText(labels[1] ?? ''), secret);
  await userEvent.type(screen.getByLabelText(labels[2] ?? ''), token);
}

// leaks says where in the page a secret appears: its text, any field's
// value, or any attribute.
function leaks(...secrets: string[]): string[] {
  const found: string[] = [];
  const html = document.documentElement.outerHTML;
  const text = document.body.textContent;
  const values = Array.from(document.querySelectorAll('input, textarea, select')).map(
    (e) => (e as HTMLInputElement).value,
  );
  for (const s of secrets) {
    if (html.includes(s)) found.push(`html:${s}`);
    if (text.includes(s)) found.push(`text:${s}`);
    if (values.some((v) => v.includes(s))) found.push(`value:${s}`);
  }
  return found;
}

describe('AC-07 the rules step (QA)', () => {
  it('AC-07/rules in Thai: the eleven defaults, nothing on the page can edit them', async () => {
    serve(rootAdmin().replies);
    renderAt(<RulesScreen />, '/admin/rules');
    const table = await screen.findByRole('table');
    await waitFor(() => {
      expect(within(table).getAllByRole('row')).toHaveLength(12);
    });
    // The cutoff comes from the settings once they arrive.
    await waitFor(() => {
      expect(table).toHaveTextContent(/24/);
    });
    const main = screen.getByRole('main');
    expect(main.querySelectorAll('input, select, textarea, [contenteditable=true]')).toHaveLength(
      0,
    );
    expect(within(main).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'ตั้งเวลาปิดการแลกเวรที่การตั้งค่า' })).toHaveAttribute(
      'href',
      '/admin/settings',
    );
  });

  it('AC-07/rules show each AC-44 default for Nursing and Medicine, and its severity', async () => {
    setLanguage('en');
    serve(rootAdmin().replies);
    renderAt(<RulesScreen />, '/admin/rules');
    const row = async (name: string) =>
      (await screen.findByText(name)).closest('tr') as HTMLTableRowElement;
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent('24 h24 hBlocks');
    });
    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h8 hBlocks');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent('60 h80 hNeeds an override');
    const text = screen.getByRole('table').textContent;
    // continuous duty 12/24 block, 7 consecutive days block, trade quota 4 override
    expect(text).toMatch(/12 h24 hBlocks/);
    expect(text).toMatch(/77Blocks/);
    expect(text).toMatch(/44Needs an override/);
  });

  it('AC-07/the rules show the cutoff the admin saved in settings, not a fixed 24', async () => {
    setLanguage('en');
    const api = rootAdmin();
    serve(api.replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    await setCutoff('48');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Saved.');
    });
    cleanup();
    renderAt(<RulesScreen />, '/admin/rules');
    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
    await waitFor(() => {
      expect(cutoff).toHaveTextContent('48 h48 hBlocks');
    });
  });
});

describe('AC-08 settings: cutoff and language (QA)', () => {
  it('AC-08/a new organisation shows 24 hours and Thai, in Thai', async () => {
    serve(rootAdmin().replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    expect(await screen.findByLabelText(cutoffLabel.th)).toHaveValue(24);
    expect(screen.getByLabelText('ภาษาเริ่มต้น')).toHaveValue('th');
    expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeInTheDocument();
  });

  it.each([1, 720])('AC-08/cutoff %i hours, the bound, is saved', async (hours) => {
    setLanguage('en');
    const api = rootAdmin();
    serve(api.replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    await setCutoff(String(hours));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Saved.');
    });
    expect(api.state.cutoff).toBe(hours);
    expect(screen.getByLabelText(cutoffLabel.en)).toHaveValue(hours);
  });

  it.each(['0', '721', '-1', '1.5', ''])(
    'AC-08/cutoff "%s" is never saved, and "Saved." never shows',
    async (value) => {
      setLanguage('en');
      const api = rootAdmin();
      const seen = serve(api.replies);
      renderAt(<SettingsScreen />, '/admin/settings');
      await setCutoff(value);
      await userEvent.click(screen.getByRole('button', { name: 'Save' }));
      // Either the form stops it or the API refuses it, with the reason.
      await waitFor(() => {
        const puts = seen.filter((r) => r.method === 'PUT');
        if (puts.length > 0) {
          expect(screen.getByRole('alert')).toHaveTextContent(
            'The trade cutoff is 1 to 720 hours.',
          );
        }
      });
      expect(api.state.cutoff).toBe(24);
      expect(screen.getByRole('status')).not.toHaveTextContent('Saved.');
    },
  );

  it('AC-08/the cutoff field states its bounds: whole hours from 1 to 720', async () => {
    serve(rootAdmin().replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    const input = await screen.findByLabelText(cutoffLabel.th);
    expect(input).toHaveAttribute('min', '1');
    expect(input).toHaveAttribute('max', '720');
    expect(input).toHaveAttribute('step', '1');
    expect(input).toBeRequired();
  });

  it('AC-08/a refused cutoff is explained in Thai', async () => {
    const api = rootAdmin();
    serve({
      ...api.replies,
      'PUT /api/v1/settings': () => apiError(422, 'cutoff_invalid', { max: 720 }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await setCutoff('5', cutoffLabel.th);
    await userEvent.click(screen.getByRole('button', { name: 'บันทึก' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'เวลาปิดการแลกเวรต้องอยู่ระหว่าง 1 ถึง 720 ชั่วโมง',
    );
  });

  it('AC-08/a refused language is explained in both languages', async () => {
    const api = rootAdmin();
    serve({ ...api.replies, 'PUT /api/v1/settings': () => apiError(422, 'language_invalid') });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'บันทึก' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('โปรดเลือกภาษาไทยหรืออังกฤษ');
    cleanup();
    setLanguage('en');
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Pick Thai or English.');
  });

  it('AC-08/the language select offers exactly Thai and English', async () => {
    serve(rootAdmin().replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    const select = await screen.findByLabelText('ภาษาเริ่มต้น');
    const options = within(select)
      .getAllByRole('option')
      .map((o) => (o as HTMLOptionElement).value);
    expect(options).toEqual(['th', 'en']);
  });

  it('AC-08/saving English as the default changes the language a new visitor starts in', async () => {
    const api = rootAdmin();
    serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await userEvent.selectOptions(await screen.findByLabelText('ภาษาเริ่มต้น'), 'en');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึก' }));
    await waitFor(() => {
      expect(api.state.language).toBe('en');
    });
    cleanup();
    // A new browser: nothing stored, a fresh cache, the HTML in Thai.
    localStorage.clear();
    setLanguage('th');
    localStorage.clear();
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    expect(await screen.findByLabelText(cutoffLabel.en)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument();
  });
});

describe('AC-08 settings: LINE (QA)', () => {
  it('AC-08/connect: the warning before, then only the channel ID; secret and token nowhere', async () => {
    setLanguage('en');
    const api = rootAdmin();
    const seen = serve(api.replies);
    const client = newQueryClient();
    goTo('/admin/settings');
    render(
      <QueryClientProvider client={client}>
        <Frame>{gated(<SettingsScreen />)}</Frame>
      </QueryClientProvider>,
    );
    await fillLine('1650000000', SECRET, TOKEN);
    expect(
      screen.getByText(/other than the one in use clears every staff member’s LINE link/),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    expect(await screen.findByText(/Connected: channel 1650000000/)).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('LINE is connected.');
    });
    expect(api.state.channel?.secret).toBe(SECRET);
    expect(leaks(SECRET, TOKEN)).toEqual([]);
    // No GET the screen made ever answered a secret, and the settings it
    // keeps hold none.
    const cached = JSON.stringify(
      client
        .getQueryCache()
        .getAll()
        .map((q) => q.state.data),
    );
    expect(cached).not.toContain(SECRET);
    expect(cached).not.toContain(TOKEN);
    expect(
      seen.filter((r) => r.method === 'PUT' && r.path === '/api/v1/settings/line'),
    ).toHaveLength(1);
    // Leaving the screen forgets what was sent.
    cleanup();
    await waitFor(() => {
      const kept = JSON.stringify(
        client
          .getMutationCache()
          .getAll()
          .map((m) => m.state),
      );
      expect(kept).not.toContain(SECRET);
      expect(kept).not.toContain(TOKEN);
    });
  });

  it('AC-08/after a connect, opening settings again shows the channel and empty secret fields', async () => {
    setLanguage('en');
    const api = rootAdmin({ channel: connectedChannel() });
    serve(api.replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    expect(await screen.findByText(/Connected: channel 1650000000/)).toBeInTheDocument();
    expect(screen.getByLabelText('LINE Login channel ID')).toHaveValue('');
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveValue('');
    expect(screen.getByLabelText('Messaging API channel access token')).toHaveValue('');
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveAttribute('type', 'password');
    expect(screen.getByLabelText('Messaging API channel access token')).toHaveAttribute(
      'type',
      'password',
    );
    expect(leaks(SECRET, TOKEN)).toEqual([]);
  });

  it('AC-08/changing to another channel ID clears the staff links, after the warning', async () => {
    setLanguage('en');
    const api = rootAdmin({ channel: connectedChannel(), linked: true });
    serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await fillLine('1650000999', SECRET2, TOKEN2);
    expect(screen.getByText(/clears every staff member’s LINE link/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Change the LINE channel' }));
    expect(await screen.findByText(/Connected: channel 1650000999/)).toBeInTheDocument();
    expect(api.state.linked).toBe(false);
    expect(leaks(SECRET, TOKEN, SECRET2, TOKEN2)).toEqual([]);
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveValue('');
    expect(screen.getByLabelText('Messaging API channel access token')).toHaveValue('');
  });

  it('AC-08/a refused channel is explained in Thai, and nothing is connected', async () => {
    const api = rootAdmin();
    serve(api.replies);
    renderAt(<SettingsScreen />, '/admin/settings');
    await fillLine('12345', SECRET, TOKEN, [
      'รหัสช่อง LINE Login',
      'Secret ของช่อง LINE Login',
      'Access token ของช่อง Messaging API',
    ]);
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/โปรดตรวจสอบรหัสช่อง/);
    expect(api.state.channel).toBeUndefined();
    expect(screen.queryByText(/เชื่อมต่อแล้ว: ช่อง/)).not.toBeInTheDocument();
  });

  it('AC-08/disconnect in Thai: asks, "keep" changes nothing, "yes" disconnects and clears links', async () => {
    const api = rootAdmin({ channel: connectedChannel(), linked: true });
    const seen = serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'ยกเลิกการเชื่อมต่อ LINE' }));
    expect(screen.getByText(/การเชื่อม LINE ของบุคลากรทุกคนจะถูกยกเลิก/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE ต่อไป' }));
    expect(seen.some((r) => r.method === 'DELETE')).toBe(false);
    expect(api.state.channel).toBeDefined();
    await userEvent.click(screen.getByRole('button', { name: 'ยกเลิกการเชื่อมต่อ LINE' }));
    await userEvent.click(screen.getByRole('button', { name: 'ใช่ ยกเลิกการเชื่อมต่อ LINE' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('ยกเลิกการเชื่อมต่อ LINE แล้ว');
    });
    expect(await screen.findByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeInTheDocument();
    expect(api.state.channel).toBeUndefined();
    expect(api.state.linked).toBe(false);
    expect(seen.filter((r) => r.method === 'DELETE')).toHaveLength(1);
  });

  it('AC-08/connect reloads the session through SessionGate, and the page stays', async () => {
    setLanguage('en');
    const api = rootAdmin({ linked: true });
    const seen = serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await fillLine('1650000000', SECRET, TOKEN);
    const before = seen.filter((r) => r.path === '/api/v1/session').length;
    expect(before).toBeGreaterThan(0);
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    await waitFor(() => {
      expect(seen.filter((r) => r.path === '/api/v1/session').length).toBeGreaterThan(before);
    });
    expect(api.state.linked).toBe(false);
    expect(await screen.findByText(/Connected: channel 1650000000/)).toBeInTheDocument();
    expect(location()).toBe('/admin/settings');
  });

  it('AC-08/disconnect reloads the session through SessionGate, and the page stays', async () => {
    setLanguage('en');
    const api = rootAdmin({ channel: connectedChannel(), linked: true });
    const seen = serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Disconnect LINE' }));
    const before = seen.filter((r) => r.path === '/api/v1/session').length;
    await userEvent.click(screen.getByRole('button', { name: 'Yes, disconnect LINE' }));
    await waitFor(() => {
      expect(seen.filter((r) => r.path === '/api/v1/session').length).toBeGreaterThan(before);
    });
    expect(await screen.findByRole('button', { name: 'Connect LINE' })).toBeInTheDocument();
    expect(location()).toBe('/admin/settings');
  });
});

describe('AC-08 settings: who may change them (QA)', () => {
  it('AC-08/org.manage below the root only: the note in Thai, no form, nothing sent', async () => {
    const api = fakeApi([CHILD]);
    const seen = serve(api.replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    expect(
      await screen.findByText('เฉพาะผู้ดูแลองค์กรของทั้งองค์กรเท่านั้นที่เปลี่ยนการตั้งค่าได้'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'บันทึก' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'เชื่อมต่อ LINE' })).not.toBeInTheDocument();
    expect(document.querySelectorAll('input, select')).toHaveLength(0);
    expect(seen.filter((r) => r.method !== 'GET')).toEqual([]);
  });

  it('AC-08/org.manage below the root: the note in English, and the rules point to Settings', async () => {
    setLanguage('en');
    serve(fakeApi([CHILD]).replies);
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    expect(
      await screen.findByText('Only an Org Admin of the whole organisation can change settings.'),
    ).toBeInTheDocument();
    cleanup();
    renderAt(gated(<RulesScreen />), '/admin/rules');
    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
    await waitFor(() => {
      expect(cutoff).toHaveTextContent('Set in SettingsSet in SettingsBlocks');
    });
  });

  it('AC-08/a visitor without a session is sent to sign in, and back to settings', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(gated(<SettingsScreen />), '/admin/settings');
    await waitFor(() => {
      expect(location()).toBe('/sign-in?next=%2Fadmin%2Fsettings');
    });
    expect(within(screen.getByRole('main')).queryByRole('button')).not.toBeInTheDocument();
  });
});
