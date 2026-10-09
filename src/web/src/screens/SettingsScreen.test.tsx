import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { newQueryClient } from '../api/queries';
import { Frame } from '../components/Frame';
import { setLanguage } from '../i18n';
import { goTo } from '../test/navigation';
import en from '../i18n/en.json';
import th from '../i18n/th.json';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { RulesScreen } from './RulesScreen';
import { SettingsScreen } from './SettingsScreen';

const defaults = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };
const connected = {
  ...defaults,
  line: { connected: true, loginChannelId: '1650000000', connectedAt: '2026-10-08T02:00:00Z' },
};
const secret = '0123456789abcdef0123456789abcdef';
const token = 'tok.en-123456789012345';

// fillLine types a LINE channel into the connect form.
async function fillLine() {
  await userEvent.type(await screen.findByLabelText('LINE Login channel ID'), '1650000000');
  await userEvent.type(screen.getByLabelText('LINE Login channel secret'), secret);
  await userEvent.type(screen.getByLabelText('Messaging API channel access token'), token);
}

describe('AC-08 settings', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-08 sets the trade cutoff, 24 hours by default, and the default language, Thai', async () => {
    const seen = serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings': () =>
        json({ ...defaults, tradeCutoffHours: 12, defaultLanguage: 'en' }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    const cutoff = await screen.findByLabelText('Trade cutoff: hours before a shift starts');
    expect(cutoff).toHaveValue(24);
    expect(screen.getByLabelText('Default language')).toHaveValue('th');
    await userEvent.clear(cutoff);
    await userEvent.type(cutoff, '12');
    await userEvent.selectOptions(screen.getByLabelText('Default language'), 'en');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Saved.');
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/settings',
      body: { tradeCutoffHours: 12, defaultLanguage: 'en' },
    });
    // The organisation is loaded again, for the language the app starts in.
    await waitFor(() => {
      expect(seen.filter((r) => r.path === '/api/v1/org').length).toBeGreaterThan(1);
    });
  });

  it('AC-08 puts the cursor in the cutoff when the screen opens', async () => {
    serve({ 'GET /api/v1/settings': () => json(defaults) });
    renderAt(<SettingsScreen />, '/admin/settings');
    const cutoff = await screen.findByLabelText('Trade cutoff: hours before a shift starts');
    await waitFor(() => {
      expect(cutoff).toHaveFocus();
    });
  });

  it('AC-08 says why a cutoff is refused, until the cutoff changes', async () => {
    serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings': () => apiError(422, 'cutoff_invalid', { max: 720 }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The trade cutoff is 1 to 720 hours.',
    );
    await userEvent.type(
      screen.getByLabelText('Trade cutoff: hours before a shift starts'),
      '{Backspace}',
    );
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-08 forgets "Saved." once the form changes again', async () => {
    serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings': () => json(defaults),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Saved.');
    });
    await userEvent.selectOptions(screen.getByLabelText('Default language'), 'en');
    expect(screen.getByRole('status')).toHaveTextContent('');
  });

  it('AC-08 connects the LINE Official Account, then shows only the channel ID', async () => {
    let current: object = defaults;
    const seen = serve({
      'GET /api/v1/settings': () => json(current),
      'PUT /api/v1/settings/line': () => json((current = connected)),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await fillLine();
    // Before the admin connects, the screen says what a new channel does.
    expect(screen.getByText(/clears every staff member’s LINE link/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    expect(await screen.findByText(/Connected: channel 1650000000/)).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('LINE is connected.');
    });
    expect(screen.queryByDisplayValue(secret)).not.toBeInTheDocument();
    expect(screen.queryByDisplayValue(token)).not.toBeInTheDocument();
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveValue('');
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/settings/line',
      body: {
        loginChannelId: '1650000000',
        loginChannelSecret: secret,
        messagingAccessToken: token,
      },
    });
  });

  it('AC-08 keeps what was typed when LINE refuses the channel, and says why', async () => {
    serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings/line': () => apiError(422, 'line_channel_invalid'),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await fillLine();
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/Check the channel ID/);
    expect(screen.getByLabelText('LINE Login channel ID')).toHaveValue('1650000000');
    await userEvent.type(screen.getByLabelText('LINE Login channel ID'), '1');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-08 sends the LINE fields without the spaces a paste brings along', async () => {
    const seen = serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings/line': () => json(connected),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.type(await screen.findByLabelText('LINE Login channel ID'), ' 1650000000 ');
    await userEvent.type(screen.getByLabelText('LINE Login channel secret'), `${secret}  `);
    await userEvent.type(screen.getByLabelText('Messaging API channel access token'), ` ${token}`);
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: '/api/v1/settings/line',
        body: {
          loginChannelId: '1650000000',
          loginChannelSecret: secret,
          messagingAccessToken: token,
        },
      });
    });
  });

  it('AC-08 forgets the secret and token as soon as LINE is connected', async () => {
    serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings/line': () => json(connected),
    });
    const client = newQueryClient();
    goTo('/admin/settings');
    render(
      <QueryClientProvider client={client}>
        <Frame>
          <SettingsScreen />
        </Frame>
      </QueryClientProvider>,
    );
    await fillLine();
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveAttribute(
      'autocomplete',
      'new-password',
    );
    expect(screen.getByLabelText('Messaging API channel access token')).toHaveAttribute(
      'autocomplete',
      'new-password',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('LINE is connected.');
    });
    expect(screen.getByLabelText('LINE Login channel secret')).toHaveValue('');
    expect(screen.getByLabelText('Messaging API channel access token')).toHaveValue('');
    await waitFor(() => {
      const kept = JSON.stringify(
        client
          .getMutationCache()
          .getAll()
          .map((m) => m.state),
      );
      expect(kept).not.toContain(secret);
      expect(kept).not.toContain(token);
    });
    // The screen still says what happened.
    expect(screen.getByRole('status')).toHaveTextContent('LINE is connected.');
  });

  it('AC-08 lets nothing else be sent while a change is on its way', async () => {
    let answer: (r: Response) => void = () => undefined;
    serve({
      'GET /api/v1/settings': () => json(connected),
      'PUT /api/v1/settings': () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    });
    expect(screen.getByRole('button', { name: 'Change the LINE channel' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Disconnect LINE' })).toBeDisabled();
    answer(json(connected));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Disconnect LINE' })).toBeEnabled();
    });
  });

  it('AC-08 asks before it disconnects LINE, which may clear every LINE link', async () => {
    let current: object = connected;
    const seen = serve({
      'GET /api/v1/settings': () => json(current),
      'DELETE /api/v1/settings/line': () => {
        current = defaults;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Disconnect LINE' }));
    const question = screen.getByText(/Disconnect LINE\? Every staff member’s LINE link may/);
    await waitFor(() => {
      expect(question).toHaveFocus();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Keep LINE connected' }));
    expect(seen.some((r) => r.method === 'DELETE')).toBe(false);
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Disconnect LINE' })).toHaveFocus();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Disconnect LINE' }));
    await userEvent.click(screen.getByRole('button', { name: 'Yes, disconnect LINE' }));
    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'LINE Official Account' })).toHaveFocus();
    });
    expect(await screen.findByRole('button', { name: 'Connect LINE' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('LINE is disconnected.');
    });
    expect(screen.queryByText(/Connected: channel/)).not.toBeInTheDocument();
  });

  it('AC-08 replaces a connected channel, saying first whether the links are kept', async () => {
    const seen = serve({
      'GET /api/v1/settings': () => json(connected),
      'PUT /api/v1/settings/line': () => json(connected),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    const id = await screen.findByLabelText('LINE Login channel ID');
    await userEvent.type(id, '1650000001');
    expect(screen.getByText(/clears every staff member’s LINE link/)).toBeInTheDocument();
    await userEvent.clear(id);
    await fillLine();
    // The same channel, with a new secret or token, keeps everyone's link.
    expect(screen.getByText(/keeps every staff member’s LINE link/)).toBeInTheDocument();
    expect(screen.queryByText(/clears every staff member’s LINE link/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Connect LINE' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Change the LINE channel' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('LINE is connected.');
    });
    expect(seen.filter((r) => r.method === 'PUT')).toHaveLength(1);
  });

  it('AC-08 says who may change settings instead of a form that cannot be saved', async () => {
    serve({ 'GET /api/v1/settings': () => apiError(403, 'forbidden') });
    renderAt(<SettingsScreen />, '/admin/settings');
    expect(
      await screen.findByText('Only an Org Admin of the whole organisation can change settings.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-08 has text in Thai and English for every refusal the screen meets', () => {
    const codes = [
      'cutoff_invalid',
      'language_invalid',
      'line_channel_invalid',
      'forbidden',
      'bad_request',
      'payload_too_large',
      'bad_origin',
      'unsupported_media_type',
      'no_session',
      'password_required',
      'person_inactive',
      'internal',
      'unavailable',
    ];
    for (const code of codes) {
      expect(en.error).toHaveProperty(code);
      expect(th.error).toHaveProperty(code);
    }
  });
});

describe('AC-07 the rules step', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it("AC-07 shows a new organisation's rules read-only, with the cutoff from the settings", async () => {
    serve({ 'GET /api/v1/settings': () => json({ ...defaults, tradeCutoffHours: 36 }) });
    renderAt(<RulesScreen />, '/admin/rules');
    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
    await waitFor(() => {
      expect(cutoff).toHaveTextContent('36 h36 hBlocks');
    });
    expect(screen.getByText('Minimum rest between shifts').closest('tr')).toHaveTextContent(
      '11 h8 hBlocks',
    );
    expect(screen.getByText('Maximum hours in any 7 days').closest('tr')).toHaveTextContent(
      '60 h80 hNeeds an override',
    );
    expect(screen.getAllByRole('row')).toHaveLength(12);
    expect(screen.getAllByRole('columnheader')).toHaveLength(4);
    expect(screen.getAllByRole('rowheader')).toHaveLength(11);
    expect(screen.getByRole('rowheader', { name: 'Monthly trade quota' })).toBeInTheDocument();
    const table = screen.getByRole('table');
    expect(within(table).queryByRole('textbox')).not.toBeInTheDocument();
    expect(within(table).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Set the trade cutoff in Settings' })).toHaveAttribute(
      'href',
      '/admin/settings',
    );
  });

  it('AC-07 points to Settings for the cutoff when the settings cannot be read', async () => {
    serve({ 'GET /api/v1/settings': () => apiError(403, 'forbidden') });
    renderAt(<RulesScreen />, '/admin/rules');
    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
    await waitFor(() => {
      expect(cutoff).toHaveTextContent('Set in SettingsSet in SettingsBlocks');
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
