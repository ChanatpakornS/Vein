import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { dataFileName } from '@/lib/api/files';
import type { PersonalData } from '@/lib/api/types';
import { browser } from '@/lib/browser';
import { setLanguage } from '@/lib/i18n';
import { apiError, json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AccountScreen } from '@/features/account/AccountScreen';
import { HomeScreen } from '@/features/home/HomeScreen';

const myData: PersonalData = {
  exportedAt: '2026-11-12T03:00:00Z',
  person: {
    id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
    staffId: 'A0001',
    name: 'สมชาย ใจดี',
    track: 'Nursing',
    rank: 'RN',
    active: true,
    createdAt: '2026-10-01T03:00:00Z',
    hasPassword: true,
  },
  units: [{ name: 'Ward 5', home: true }],
  roles: [],
  shifts: [],
  listings: [],
  requests: [],
  decisions: [],
  notices: [],
  actions: [],
};

describe('AC-49 the person chooses their daily digest', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-49 opts in at a time of their choosing', async () => {
    let digest = { subscribed: false, sendAt: '18:00' };
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json(digest),
      'PUT /api/v1/digest': async (request) => {
        digest = (await request.json()) as typeof digest;
        return json(digest);
      },
    });
    renderAt(<AccountScreen />, '/account');
    const optIn = await screen.findByLabelText('Send me the daily digest');
    expect(optIn).not.toBeChecked();
    expect(screen.getByLabelText('Send it at')).toHaveValue('18:00');
    await userEvent.click(optIn);
    await userEvent.clear(screen.getByLabelText('Send it at'));
    await userEvent.type(screen.getByLabelText('Send it at'), '07:30');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will get the digest every day at 07:30.',
    );
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/digest',
      body: { subscribed: true, sendAt: '07:30' },
    });
  });

  it('AC-49 opts out', async () => {
    let digest = { subscribed: true, sendAt: '07:30' };
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json(digest),
      'PUT /api/v1/digest': async (request) => {
        const body = (await request.json()) as typeof digest;
        digest = { subscribed: body.subscribed, sendAt: body.subscribed ? body.sendAt : '18:00' };
        return json(digest);
      },
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will not get the daily digest.',
    );
  });

  it('AC-49 says why a time is refused', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'PUT /api/v1/digest': () => apiError(422, 'digest_time_invalid'),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The digest time is HH:MM, from 00:00 to 23:59.',
    );
  });

  it('AC-49 shows the saved setting while the digest has not reloaded', async () => {
    let reads = 0;
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => {
        reads++;
        return reads === 1
          ? json({ subscribed: false, sendAt: '18:00' })
          : new Promise<Response>(() => undefined);
      },
      'PUT /api/v1/digest': async (request) => json(await request.json()),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.clear(screen.getByLabelText('Send it at'));
    await userEvent.type(screen.getByLabelText('Send it at'), '07:30');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will get the digest every day at 07:30.',
    );
    expect(screen.getByLabelText('Send me the daily digest')).toBeChecked();
    expect(screen.getByLabelText('Send it at')).toHaveValue('07:30');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('AC-49 keeps the saved setting when the digest cannot be reloaded', async () => {
    let reads = 0;
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => {
        reads++;
        return reads === 1
          ? json({ subscribed: false, sendAt: '18:00' })
          : apiError(500, 'internal');
      },
      'PUT /api/v1/digest': async (request) => json(await request.json()),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.clear(screen.getByLabelText('Send it at'));
    await userEvent.type(screen.getByLabelText('Send it at'), '07:30');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will get the digest every day at 07:30.',
    );
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
    });
    expect(screen.getByLabelText('Send me the daily digest')).toBeChecked();
    expect(screen.getByLabelText('Send it at')).toHaveValue('07:30');
  });

  it('AC-49 the time cannot be changed while opted out', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
    });
    renderAt(<AccountScreen />, '/account');
    const optIn = await screen.findByLabelText('Send me the daily digest');
    expect(screen.getByLabelText('Send it at')).toBeDisabled();
    await userEvent.click(optIn);
    expect(screen.getByLabelText('Send it at')).toBeEnabled();
    await userEvent.click(optIn);
    expect(screen.getByLabelText('Send it at')).toBeDisabled();
  });

  it('AC-49 the saved setting is told in a live region already in the page', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: true, sendAt: '07:30' }),
      'PUT /api/v1/digest': async (request) => json(await request.json()),
    });
    renderAt(<AccountScreen />, '/account');
    await screen.findByLabelText('Send me the daily digest');
    const live = document.querySelector('[aria-live="polite"]');
    expect(live).toBeInTheDocument();
    expect(live).toBeEmptyDOMElement();
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(live).toHaveTextContent('You will get the digest every day at 07:30.');
    });
  });

  it('AC-49 a refused time describes the time field', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: true, sendAt: '07:30' }),
      'PUT /api/v1/digest': () => apiError(422, 'digest_time_invalid'),
    });
    renderAt(<AccountScreen />, '/account');
    await screen.findByLabelText('Send me the daily digest');
    expect(screen.getByLabelText('Send it at')).not.toHaveAttribute('aria-describedby');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByRole('alert');
    expect(screen.getByLabelText('Send it at')).toHaveAccessibleDescription(
      'The digest time is HH:MM, from 00:00 to 23:59.',
    );
  });

  it('AC-49 the dashboard leads to the account', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'My account' })).toHaveAttribute(
      'href',
      '/account',
    );
    // The link to the audit log waits for the session: wait for it too.
    expect(await screen.findByRole('heading', { name: 'Hello, สมชาย ใจดี' })).toBeVisible();
    expect(screen.queryByRole('link', { name: 'Audit log' })).not.toBeInTheDocument();
  });

  it('AC-49 the dashboard leads whoever may read the audit log to it too', async () => {
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            grants: [
              { unitId: '00000000-0000-4000-8000-000000000001', permissions: ['audit.view'] },
            ],
          }),
        ),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'My account' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Audit log' })).toHaveAttribute(
      'href',
      '/audit',
    );
  });
});

describe('AC-61 the person downloads their data', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-61 saves everything Vein holds about them as JSON', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => json(myData),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByRole('button', { name: 'Download my data' }));
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledTimes(1);
    });
    expect(saveText).toHaveBeenCalledWith(
      'vein-data-A0001-2026-11-12.json',
      expect.any(String),
      'application/json',
    );
    const text = saveText.mock.calls[0]?.[1] ?? '';
    expect(JSON.parse(text) as unknown).toEqual(myData);
  });

  it('AC-61 says so when the data cannot be read', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => apiError(500, 'internal'),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByRole('button', { name: 'Download my data' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
  it('AC-61 says so when the file cannot be saved', async () => {
    vi.spyOn(browser, 'saveText').mockImplementation(() => {
      throw new Error('blocked');
    });
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => json(myData),
    });
    renderAt(<AccountScreen />, '/account');
    const button = await screen.findByRole('button', { name: 'Download my data' });
    await userEvent.click(button);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(button).toBeEnabled();
  });

  it('AC-61 names the file for the day it is in Bangkok', () => {
    expect(dataFileName({ ...myData, exportedAt: '2026-11-11T18:30:00Z' })).toBe(
      'vein-data-A0001-2026-11-12.json',
    );
    expect(dataFileName({ ...myData, exportedAt: '2026-11-12T16:59:59Z' })).toBe(
      'vein-data-A0001-2026-11-12.json',
    );
  });
});
