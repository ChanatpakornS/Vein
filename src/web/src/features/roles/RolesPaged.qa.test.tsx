import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail, RoleRef } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { RolesScreen } from './RolesScreen';

// QA acceptance tests for AC-73 as VEIN-150 scopes it: the Roles screen
// reads the role assignments a page at a time. A fake API keeps its
// assignments by (unit, staff ID, ID), answers two a page after an opaque
// cursor naming the last one's key, as the real API does, and gives and
// removes roles; what the screen shows after a change is what the API then
// holds, each assignment once.

const uuid = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

type Assignment = {
  id: string;
  personId: string;
  unitId: string;
  role: RoleRef;
  staffId: string;
  personName: string;
};

const person = (n: number, staffId: string, name: string): PersonDetail => ({
  id: uuid(n),
  staffId,
  name,
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
});
const anan = person(30, 'N001', 'Anan');
const bua = person(31, 'N002', 'Bua');
const chai = person(32, 'N003', 'Chai');
const dao = person(33, 'N004', 'Dao');
const everyone = [anan, bua, chai, dao];

const roles = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
];

const at = (
  n: number,
  p: PersonDetail,
  unitId: string,
  builtin: RoleRef['builtin'] = 'staff',
): Assignment => ({
  id: uuid(n),
  personId: p.id,
  unitId,
  role: { builtin },
  staffId: p.staffId,
  personName: p.name,
});

const keyOf = (a: Assignment) => [a.unitId, a.staffId, a.id];
const byKey = (a: Assignment, b: Assignment) => {
  const [x, y] = [keyOf(a), keyOf(b)];
  for (let i = 0; i < 3; i++) {
    const c = (x[i] ?? '').localeCompare(y[i] ?? '');
    if (c !== 0) return c;
  }
  return 0;
};

// pagedRoles is the roles API with assignments, two a page. asked holds
// each list request's cursor ('' for the first page).
function pagedRoles(
  start: Assignment[],
  opts: { hold?: () => Promise<void>; holdFirst?: () => Promise<void> | undefined } = {},
) {
  let held = [...start].sort(byKey);
  let next = 100;
  const asked: string[] = [];
  const replies: Parameters<typeof serve>[0] = {
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': () => json({ people: everyone }),
    'GET /api/v1/role-assignments': async (r) => {
      const after = new URL(r.url).searchParams.get('after') ?? '';
      asked.push(after);
      if (after !== '' && opts.hold) await opts.hold();
      if (after === '' && opts.holdFirst) await opts.holdFirst();
      const key = after === '' ? null : (JSON.parse(atob(after)) as string[]);
      const rest = key
        ? held.filter(
            (a) =>
              byKey(a, { ...a, unitId: key[0] ?? '', staffId: key[1] ?? '', id: key[2] ?? '' }) > 0,
          )
        : held;
      const page = rest.slice(0, 2);
      const last = page.at(-1);
      return json(
        rest.length > 2 && last
          ? { assignments: page, next: btoa(JSON.stringify(keyOf(last))) }
          : { assignments: page },
      );
    },
    'POST /api/v1/role-assignments': async (r) => {
      const body = (await r.json()) as { personId: string; unitId: string; role: RoleRef };
      const p = everyone.find((x) => x.id === body.personId);
      const a: Assignment = {
        id: uuid(next++),
        personId: body.personId,
        unitId: body.unitId,
        role: body.role,
        staffId: p?.staffId ?? '',
        personName: p?.name ?? '',
      };
      held = [...held, a].sort(byKey);
      return json(a, 201);
    },
  };
  for (let n = 50; n < 120; n++) {
    replies[`DELETE /api/v1/role-assignments/${uuid(n)}`] = () => {
      held = held.filter((a) => a.id !== uuid(n));
      return new Response(null, { status: 204 });
    };
  }
  serve(replies);
  return { asked, held: () => held };
}

// Five assignments, by unit then staff ID: root's Anan; Medicine's Anan,
// Bua, Chai; Ward's Dao. Pages: [root Anan, med Anan] [med Bua, med Chai]
// [ward Dao].
const five = [
  at(50, anan, root.id),
  at(51, anan, medicine.id),
  at(52, bua, medicine.id),
  at(53, chai, medicine.id),
  at(54, dao, ward.id),
];

// rows is the staff ID and name cell of every row, in order.
const rows = () =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map((r) => within(r).getAllByRole('cell')[0]?.textContent ?? '');

describe('AC-73 paged role assignments (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73/shows a page, then each next one below it on demand, until none is left', async () => {
    const api = pagedRoles(five);
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findAllByRole('cell', { name: 'N001 Anan' });
    await waitFor(() => {
      expect(rows()).toEqual(['N001 Anan', 'N001 Anan']);
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(rows()).toEqual(['N001 Anan', 'N001 Anan', 'N002 Bua', 'N003 Chai']);
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N004 Dao' });
    expect(rows()).toHaveLength(5);
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(api.asked).toHaveLength(3);
    expect(api.asked[0]).toBe('');
  });

  it('AC-73/says Show more in Thai', async () => {
    setLanguage('th');
    pagedRoles(five);
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(await screen.findByRole('button', { name: 'แสดงเพิ่ม' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(rows()).toHaveLength(4);
  });

  it('AC-73/one page with nothing after it offers no Show more', async () => {
    pagedRoles(five.slice(0, 2));
    renderAt(<RolesScreen />, '/admin/roles');
    await waitFor(() => {
      expect(rows()).toHaveLength(2);
    });
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });

  it('AC-73/cannot ask for the next page twice while it loads', async () => {
    let release = () => {};
    const gate = new Promise<void>((r) => {
      release = r;
    });
    const api = pagedRoles(five, { hold: () => gate });
    renderAt(<RolesScreen />, '/admin/roles');
    const more = await screen.findByRole('button', { name: 'Show more' });
    await userEvent.click(more);
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    release();
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(api.asked).toHaveLength(2);
    expect(rows()).toHaveLength(4);
  });

  it('AC-73/after giving a role, the pages read so far are read again: the new one shows, each once', async () => {
    const api = pagedRoles(five);
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    // Dao at Medicine sorts within the second page.
    await screen.findByRole('option', { name: 'N004 Dao' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), dao.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:approver');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(rows()).toEqual(['N001 Anan', 'N001 Anan', 'N002 Bua', 'N003 Chai']);
    });
    await waitFor(() => {
      expect(api.asked.filter((c) => c === '')).toHaveLength(2);
    });
    // The second page after the refetch ends at Chai; Dao follows on demand.
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await waitFor(() => {
      expect(rows()).toEqual([
        'N001 Anan',
        'N001 Anan',
        'N002 Bua',
        'N003 Chai',
        'N004 Dao',
        'N004 Dao',
      ]);
    });
    const ids = api.held().map((a) => a.id);
    expect(new Set(ids).size).toBe(6);
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });

  it('AC-73/after giving a role that sorts first, it shows at the top and nothing repeats', async () => {
    pagedRoles(five);
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    await screen.findByRole('option', { name: 'N002 Bua' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), bua.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:staff');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    // Root: Anan, Bua | Medicine: Anan, Bua — Chai moves to the next page.
    await waitFor(() => {
      expect(rows()).toEqual(['N001 Anan', 'N002 Bua', 'N001 Anan', 'N002 Bua']);
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(rows()).toEqual([
      'N001 Anan',
      'N002 Bua',
      'N001 Anan',
      'N002 Bua',
      'N003 Chai',
      'N004 Dao',
    ]);
  });

  it('AC-73/after removing one, its row goes and the one after it is not shown twice', async () => {
    const api = pagedRoles(five);
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    // Remove Medicine's Anan, on the first page: Bua moves up into it.
    const medAnan = screen
      .getAllByRole('row')
      .find((r) => r.textContent.startsWith('N001 Anan') && r.textContent.includes('Medicine'));
    if (!medAnan) throw new Error('no row for Anan at Medicine');
    await userEvent.click(within(medAnan).getByRole('button', { name: 'Remove Staff from Anan' }));
    await waitFor(() => {
      expect(rows()).toEqual(['N001 Anan', 'N002 Bua', 'N003 Chai', 'N004 Dao']);
    });
    expect(api.held().map((a) => a.id)).not.toContain(uuid(51));
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });

  it('AC-73/Show more cannot add a stale page while the list reloads after a give', async () => {
    let armed = false;
    let release = () => {};
    const gate = new Promise<void>((r) => {
      release = r;
    });
    const api = pagedRoles(five, { holdFirst: () => (armed ? gate : undefined) });
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(api.asked).toHaveLength(2);
    const staleCursor = api.asked[1];
    // Giving Bua Staff at the root sorts first: every later row moves down.
    await screen.findByRole('option', { name: 'N002 Bua' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), bua.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:staff');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), root.id);
    armed = true;
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(api.asked).toHaveLength(3);
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(api.asked).toHaveLength(3);
    act(() => {
      release();
    });
    await waitFor(() => {
      expect(rows()).toEqual(['N001 Anan', 'N002 Bua', 'N001 Anan', 'N002 Bua']);
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
    // Only the refetch's two pages were asked; the stale cursor was not reused.
    expect(api.asked).toHaveLength(4);
    expect(api.asked[2]).toBe('');
    expect(api.asked[3]).not.toBe(staleCursor);
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N003 Chai' });
    expect(rows()).toEqual([
      'N001 Anan',
      'N002 Bua',
      'N001 Anan',
      'N002 Bua',
      'N003 Chai',
      'N004 Dao',
    ]);
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });
});
