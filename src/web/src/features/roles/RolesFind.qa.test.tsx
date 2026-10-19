import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { RolesScreen } from './RolesScreen';

const somchai: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000030',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
// Malee is not on the first page of everyone: only a search finds her.
const malee: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N002',
  name: 'มาลี',
};
const roles = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
];

// rolesApi serves the Roles screen; GET /people finds Malee for a search
// her name or staff ID holds, and Somchai otherwise. asked holds each
// search with when it was asked.
function rolesApi() {
  const asked: { q: string; at: number }[] = [];
  const seen = serve({
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () => json({ assignments: [] }),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': (r) => {
      const q = new URL(r.url).searchParams.get('q') ?? '';
      asked.push({ q, at: Date.now() });
      if (q === '') return json({ people: [somchai], next: 'more' });
      return json({ people: ['มาลี', 'n002', 'มา'].includes(q.toLowerCase()) ? [malee] : [] });
    },
    'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201),
  });
  return { asked, seen };
}

const findBox = () => screen.getByLabelText('Find a person by name or staff ID');

describe('AC-73 finding a person to give a role (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73/asks once typing has stopped for 300 ms, not at each key', async () => {
    const { asked } = rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.type(findBox(), 'n002');
    const typed = Date.now();
    await screen.findByRole('option', { name: 'N002 มาลี' });
    expect(asked.map((a) => a.q)).toEqual(['', 'n002']);
    const searched = asked[1]?.at ?? 0;
    // The timer starts at the last key's render, a moment before typed.
    expect(searched - typed).toBeGreaterThanOrEqual(250);
  });

  it('AC-73/gives a role to a person only a search finds', async () => {
    const { seen } = rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    expect(screen.queryByRole('option', { name: 'N002 มาลี' })).not.toBeInTheDocument();
    await userEvent.type(findBox(), 'มาลี');
    await screen.findByRole('option', { name: 'N002 มาลี' });
    await waitFor(() => {
      expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
    });
    await userEvent.selectOptions(screen.getByLabelText('Person'), malee.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:approver');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/role-assignments',
        body: { personId: malee.id, unitId: medicine.id, role: { builtin: 'approver' } },
      });
    });
  });

  it('AC-73/a search that finds no one does not say to import people first', async () => {
    rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.type(findBox(), 'zz');
    expect(
      await screen.findByText('No active person’s name or staff ID contains “zz”.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Import people first' })).not.toBeInTheDocument();
    expect(findBox()).toHaveValue('zz');
  });

  it('AC-73/says the find box and its no-match in Thai', async () => {
    rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    act(() => {
      setLanguage('th');
    });
    const box = await screen.findByLabelText('ค้นหาบุคลากรด้วยชื่อหรือรหัสพนักงาน');
    await userEvent.type(box, 'zz');
    expect(
      await screen.findByText('ไม่พบผู้ที่ใช้งานอยู่ซึ่งชื่อหรือรหัสพนักงานมี “zz”'),
    ).toBeInTheDocument();
  });
});
