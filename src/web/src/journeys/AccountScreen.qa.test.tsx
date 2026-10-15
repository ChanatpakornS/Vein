import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { dataFileName } from '@/lib/api/files';
import type { PersonalData } from '@/lib/api/types';
import type { Notice } from '@/lib/api/types';
import { browser } from '@/lib/browser';
import { Notices } from '@/features/home/Notices';
import { setLanguage } from '@/lib/i18n';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AccountScreen } from '@/features/account/AccountScreen';

// QA acceptance checks for VEIN-108, beyond the developer's tests: the
// boundaries AC-47, AC-49 and AC-61 name for the person's side.

const shiftId = '00000000-0000-4000-8000-000000000981';
const unitId = '00000000-0000-4000-8000-000000000982';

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

describe('VEIN-108 QA: reminder and digest notices', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-47 a reminder to a routed approver leads to the vein detail, not the queue', async () => {
    serve({
      'GET /api/v1/session': () =>
        json(session({ grants: [{ unitId, permissions: ['trade.approve'] }] })),
      'GET /api/v1/notifications': () =>
        json({
          unread: 1,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000983',
              kind: 'trade.reminder',
              createdAt: '2026-11-11T08:00:00+07:00',
              read: false,
              shiftId,
            } satisfies Notice,
          ],
        }),
    });
    renderAt(<Notices />);
    expect(
      await screen.findByText('A trade waiting for you reaches its cutoff in 12 hours.'),
    ).toBeVisible();
    expect(screen.getByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${shiftId}`,
    );
  });

  it('AC-49 a digest naming exactly one shift reads in the singular', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        json({
          unread: 1,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000984',
              kind: 'digest.daily',
              createdAt: '2026-11-11T18:00:00+07:00',
              read: false,
              count: 1,
            } satisfies Notice,
          ],
        }),
    });
    renderAt(<Notices />);
    expect(await screen.findByText('1 new open shift you can request.')).toBeVisible();
    expect(screen.getByRole('link', { name: 'See open shifts' })).toHaveAttribute(
      'href',
      '/shifts?tab=open',
    );
  });
});

describe('VEIN-108 QA: the digest time', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-49 a person already opted in changes only the time', async () => {
    let digest = { subscribed: true, sendAt: '07:30' };
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json(digest),
      'PUT /api/v1/digest': async (request) => {
        digest = (await request.json()) as typeof digest;
        return json(digest);
      },
    });
    renderAt(<AccountScreen />, '/account');
    expect(await screen.findByLabelText('Send me the daily digest')).toBeChecked();
    const time = screen.getByLabelText('Send it at');
    expect(time).toHaveValue('07:30');
    await userEvent.clear(time);
    await userEvent.type(time, '21:15');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will get the digest every day at 21:15.',
    );
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([
      { method: 'PUT', path: '/api/v1/digest', body: { subscribed: true, sendAt: '21:15' } },
    ]);
  });

  it('AC-49 a person not opted in sees the default time, 18:00, in Thai', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
    });
    renderAt(<AccountScreen />, '/account');
    expect(await screen.findByLabelText('รับสรุปประจำวัน')).not.toBeChecked();
    expect(screen.getByLabelText('เวลาส่ง')).toHaveValue('18:00');
  });
});

describe('VEIN-108 QA: downloading my data', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-61 each download reads the data afresh', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    let name = 'สมชาย ใจดี';
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => json({ ...myData, person: { ...myData.person, name } }),
    });
    renderAt(<AccountScreen />, '/account');
    const button = await screen.findByRole('button', { name: 'Download my data' });
    await userEvent.click(button);
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledTimes(1);
    });
    name = 'สมหญิง ใจดี';
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    await userEvent.click(button);
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledTimes(2);
    });
    expect(seen.filter((r) => r.path === '/api/v1/my-data')).toHaveLength(2);
    const second = JSON.parse(saveText.mock.calls[1]?.[1] ?? '{}') as PersonalData;
    expect(second.person.name).toBe('สมหญิง ใจดี');
  });

  it.each([
    ['A0001', 'vein-data-A0001-2026-11-12.json'],
    ['พย-001', 'vein-data-พย-001-2026-11-12.json'],
    ['../N 01/x', 'vein-data----N-01-x-2026-11-12.json'],
  ])('AC-61 staff ID %s is saved as a safe file name', (staffId, file) => {
    expect(dataFileName({ ...myData, person: { ...myData.person, staffId } })).toBe(file);
  });
});
