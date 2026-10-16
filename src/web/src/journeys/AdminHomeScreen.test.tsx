import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '@/lib/i18n';
import { apiError, json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AdminHomeScreen } from '@/features/setup/AdminHomeScreen';
import { HomeScreen } from '@/features/home/HomeScreen';

const names = ['tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings'] as const;

function checklist(done: string[]) {
  return {
    steps: names.map((step) =>
      done.includes(step)
        ? { step, done: true, doneAt: '2026-10-08T02:00:00Z' }
        : { step, done: false },
    ),
  };
}

describe('AC-07 setup checklist', () => {
  it('shows every step in order with its completion state', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/setup': () => json(checklist(['tree'])) });
    renderAt(<AdminHomeScreen />, '/admin');
    const items = await screen.findAllByRole('listitem');
    expect(items.map((li) => within(li).getByRole('link').textContent)).toEqual([
      '1. Unit tree',
      '2. Tracks and ranks',
      '3. Shift types',
      '4. People',
      '5. Roles',
      '6. Rules',
      '7. Settings',
    ]);
    expect(screen.getByRole('link', { name: '1. Unit tree' })).toHaveAttribute(
      'href',
      '/admin/units',
    );
    expect(items[0]).toHaveTextContent('Done');
    expect(items[1]).toHaveTextContent('Not done');
    expect(screen.getByText('1 of 7 steps done')).toBeInTheDocument();
  });

  it('marks a step done and reopens a done one', async () => {
    let state = checklist(['tree']);
    const seen = serve({
      'GET /api/v1/setup': () => json(state),
      'PUT /api/v1/setup/steps/tracks': () => json((state = checklist(['tree', 'tracks']))),
      'PUT /api/v1/setup/steps/tree': () => json((state = checklist(['tracks']))),
    });
    renderAt(<AdminHomeScreen />, '/admin');
    await userEvent.click(
      await screen.findByRole('button', { name: 'ทำเครื่องหมายว่าสายงานและระดับเสร็จแล้ว' }),
    );
    expect(await screen.findByText('เสร็จแล้ว 2 จาก 7 ขั้นตอน')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'เปิดโครงสร้างหน่วยงานอีกครั้ง' }));
    await waitFor(() => {
      expect(screen.getByText('เสร็จแล้ว 1 จาก 7 ขั้นตอน')).toBeInTheDocument();
    });
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([
      { method: 'PUT', path: '/api/v1/setup/steps/tracks', body: { done: true } },
      { method: 'PUT', path: '/api/v1/setup/steps/tree', body: { done: false } },
    ]);
  });

  it('is reached from home by a person who manages the organisation, and only by one', async () => {
    const admin = session({
      grants: [{ unitId: '0b5f7f2b-1e01-4c47-9d1a-6f1c2a526a0e', permissions: ['org.manage'] }],
    });
    serve({ 'GET /api/v1/session': () => json(admin) });
    const { unmount } = renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'ตั้งค่าโรงพยาบาล' })).toHaveAttribute(
      'href',
      '/admin',
    );
    unmount();
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ตั้งค่าโรงพยาบาล' })).not.toBeInTheDocument();
  });

  it('shows only the refusal to a person who may not set up the organisation', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/setup': () => apiError(403, 'forbidden') });
    renderAt(<AdminHomeScreen />, '/admin');
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.queryByRole('heading')).not.toBeInTheDocument();
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
  });
});
