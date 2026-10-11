import { screen } from '@testing-library/react';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';

const shiftId = '00000000-0000-4000-8000-000000000071';

// reminder is the notice 12 hours before a cutoff (AC-47); digest, a daily
// digest naming three new open shifts (AC-49).
const reminder: Notice = {
  id: '00000000-0000-4000-8000-000000000072',
  kind: 'trade.reminder',
  createdAt: '2026-11-11T08:00:00+07:00',
  read: false,
  shiftId,
};
const digest: Notice = {
  id: '00000000-0000-4000-8000-000000000073',
  kind: 'digest.daily',
  createdAt: '2026-11-11T18:00:00+07:00',
  read: false,
  count: 3,
};

describe('AC-47 AC-49 the notices LINE also carries, in the app', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-47 a reminder before the cutoff leads to its shift', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [reminder] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('A trade waiting for you reaches its cutoff in 12 hours.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${shiftId}`,
    );
  });

  it('AC-49 a digest says how many shifts it names and leads to Open for me', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [digest] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('3 new open shifts you can request.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See open shifts' })).toHaveAttribute(
      'href',
      '/shifts?tab=open',
    );
  });

  it('AC-49 a digest with no count reads as a notice, not as none', async () => {
    const uncounted: Notice = {
      id: digest.id,
      kind: 'digest.daily',
      createdAt: digest.createdAt,
      read: false,
    };
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [uncounted] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('A notice Vein cannot show yet.')).toBeInTheDocument();
    expect(screen.queryByText(/^0 new open shifts/)).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See open shifts' })).toHaveAttribute(
      'href',
      '/shifts?tab=open',
    );
  });

  it('AC-49 says it in Thai', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [digest, reminder] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('มีเวรว่างใหม่ 3 เวรที่คุณขอรับได้')).toBeInTheDocument();
    expect(
      screen.getByText('อีก 12 ชั่วโมงจะถึงเวลาปิดรับการแลกเวรที่รอคุณดำเนินการ'),
    ).toBeInTheDocument();
  });
});
