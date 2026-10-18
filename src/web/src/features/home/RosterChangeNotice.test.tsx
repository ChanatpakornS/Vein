import { screen } from '@testing-library/react';
import type { Notice } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { HomeScreen } from './HomeScreen';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';

const shiftId = '00000000-0000-4000-8000-000000000081';

// removed is the notice a Roster Manager's removal of a listed shift gives
// (AC-64): the shift is gone, so the notice names it as it was.
const removed: Notice = {
  id: '00000000-0000-4000-8000-000000000082',
  kind: 'trade.cancelled',
  createdAt: '2026-11-02T09:00:00+07:00',
  read: false,
  rosterChange: { date: '2026-11-12', code: 'ช', label: 'Morning', unitName: 'Ward 5' },
};

describe('AC-64 a listing a roster change cancelled', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-64 says the roster changed and names the removed shift’s date and type', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [removed] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('A listing was cancelled.')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open the shift' })).not.toBeInTheDocument();
  });

  it('AC-64 says it in Thai, with the Buddhist-era year', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [removed] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวรMorning (ช) วันที่ พฤ. 12 พ.ย. 2569 ของ Ward 5',
      ),
    ).toBeInTheDocument();
  });

  it('AC-64 a changed shift still leads to it, and a holder’s own cancellation reads as before', async () => {
    const changed: Notice = { ...removed, shiftId };
    const own: Notice = {
      id: '00000000-0000-4000-8000-000000000083',
      kind: 'trade.cancelled',
      createdAt: '2026-11-01T09:00:00+07:00',
      read: false,
      shiftId: '00000000-0000-4000-8000-000000000084',
    };
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [changed, own] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('A listing was cancelled.')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Open the shift' })[0]).toHaveAttribute(
      'href',
      `/shifts/detail?id=${shiftId}`,
    );
  });
});
