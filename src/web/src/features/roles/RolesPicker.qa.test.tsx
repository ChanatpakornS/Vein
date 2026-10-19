import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { RolesScreen } from './RolesScreen';

// Round 2 (Feedback 1–4): the Roles person picker reads on past pages with
// no active person, keeps its find box while a search loads or fails, gives
// no role on Enter in the find box, and forgets a choice a search drops.

const somchai: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000040',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
const gone: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000041',
  staffId: 'N002',
  name: 'Nid',
  active: false,
};
const noi: PersonDetail = {
  ...gone,
  id: '00000000-0000-4000-8000-000000000043',
  staffId: 'N004',
  name: 'Noi',
};
const malee: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000042',
  staffId: 'N003',
  name: 'Malee',
};
const roles = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
];

// api serves the Roles screen with people answering GET /people; asked
// holds each people request's q and after.
function api(people: Reply) {
  const asked: { q: string | null; after: string | null }[] = [];
  const seen = serve({
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () => json({ assignments: [] }),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': (r) => {
      const p = new URL(r.url).searchParams;
      asked.push({ q: p.get('q'), after: p.get('after') });
      return people(r);
    },
    'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201),
  });
  return { asked, seen };
}

const findBox = () => screen.getByLabelText('Find a person by name or staff ID');
const posts = (seen: { method: string }[]) => seen.filter((s) => s.method === 'POST');
const settle = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 400));
  });

describe('AC-73 the Roles person picker, round 2 (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73/reads on through a search past pages with none active, then gives the role end to end', async () => {
    const { asked, seen } = api((r) => {
      const p = new URL(r.url).searchParams;
      const q = p.get('q');
      if (q === null) return json({ people: [malee] });
      if (q !== 'n') return json({ people: [] });
      switch (p.get('after')) {
        case null:
          return json({ people: [gone], next: 'c1' });
        case 'c1':
          return json({ people: [noi], next: 'c2' });
        case 'c2':
          return json({ people: [somchai] });
        default:
          return apiError(400, 'bad_request');
      }
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N003 Malee' });
    await userEvent.type(findBox(), 'n');
    expect(await screen.findByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'N002 Nid' })).not.toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'N003 Malee' })).not.toBeInTheDocument();
    expect(screen.queryByText(/No active person/)).not.toBeInTheDocument();
    expect(asked).toEqual([
      { q: null, after: null },
      { q: 'n', after: null },
      { q: 'n', after: 'c1' },
      { q: 'n', after: 'c2' },
    ]);
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:approver');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(posts(seen)).toEqual([
        {
          method: 'POST',
          path: '/api/v1/role-assignments',
          body: { personId: somchai.id, unitId: medicine.id, role: { builtin: 'approver' } },
        },
      ]);
    });
  });

  it('AC-73/says no one matches only after the last page, and reads no further', async () => {
    const { asked } = api((r) => {
      const p = new URL(r.url).searchParams;
      if (p.get('q') === null) return json({ people: [malee] });
      return p.get('after') === null
        ? json({ people: [gone], next: 'c1' })
        : json({ people: [gone] });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N003 Malee' });
    await userEvent.type(findBox(), 'nid');
    expect(
      await screen.findByText('No active person’s name or staff ID contains “nid”.'),
    ).toBeInTheDocument();
    await settle();
    expect(asked.filter((a) => a.q === 'nid')).toEqual([
      { q: 'nid', after: null },
      { q: 'nid', after: 'c1' },
    ]);
    expect(findBox()).toHaveValue('nid');
  });

  it('AC-73/Enter in the find box with a search typed and a person chosen gives no role', async () => {
    const { seen } = api((r) => {
      const q = new URL(r.url).searchParams.get('q');
      return json({ people: q === null || q === 'som' ? [somchai] : [] });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    await userEvent.type(findBox(), 'som{Enter}');
    await settle();
    await userEvent.type(findBox(), '{Enter}');
    await settle();
    expect(posts(seen)).toEqual([]);
    // The search still lists Somchai, so the choice stands.
    expect(screen.getByLabelText('Person')).toHaveValue(somchai.id);
  });

  it('AC-73/the find box stays, and can be typed in, while a search loads', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    api(async (r) => {
      const q = new URL(r.url).searchParams.get('q');
      if (q === 'mal') await held;
      return json({ people: q === null ? [somchai] : q === 'mal' ? [malee] : [] });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    const box = findBox();
    await userEvent.type(box, 'mal');
    await settle();
    // Still loading 'mal': the box is the same, and the last list stands.
    expect(findBox()).toBe(box);
    expect(screen.getByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
    expect(screen.queryByText(/No active person/)).not.toBeInTheDocument();
    await userEvent.type(box, 'e');
    expect(box).toHaveValue('male');
    release();
    await userEvent.clear(box);
    await userEvent.type(box, 'mal');
    expect(await screen.findByRole('option', { name: 'N003 Malee' })).toBeInTheDocument();
  });

  it('AC-73/a page that fails while reading on keeps the find box and does not say to import people', async () => {
    api((r) => {
      const p = new URL(r.url).searchParams;
      if (p.get('after') === 'c1') return apiError(400, 'bad_request');
      if (p.get('q') === 'som') return json({ people: [somchai] });
      return json({ people: [gone], next: 'c1' });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('alert');
    expect(screen.queryByRole('link', { name: 'Import people first' })).not.toBeInTheDocument();
    const box = findBox();
    await userEvent.type(box, 'som');
    expect(await screen.findByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
  });

  it('AC-73/a choice a search drops is not given when the form is sent', async () => {
    const { seen } = api((r) => {
      const q = new URL(r.url).searchParams.get('q');
      if (q === null) return json({ people: [somchai, malee] });
      return json({ people: q === 'mal' ? [malee] : [] });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    await userEvent.type(findBox(), 'mal');
    await waitFor(() => {
      expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText('Person')).toHaveValue('');
    expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
    await userEvent.clear(findBox());
    await screen.findByRole('option', { name: 'N001 Somchai' });
    expect(screen.getByLabelText('Person')).toHaveValue('');
    expect(posts(seen)).toEqual([]);
  });
});
