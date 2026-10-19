import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Permission, PersonDetail, RoleRef } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { RolesScreen } from './RolesScreen';

// QA acceptance tests for AC-06 as VEIN-039 scopes it: /admin/roles lists
// who holds which role where, gives built-in and custom roles at a unit,
// removes them and creates custom roles from permissions. The API decides
// what may be granted; a fake API keeps its assignments and roles and
// applies the API's rules, so what the screen shows after a change is what
// the API then holds, and each refusal is the one the real API answers.

const uuid = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

const somchai: PersonDetail = {
  id: uuid(30),
  staffId: 'N001',
  name: 'สมชาย ใจดี',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
const malee: PersonDetail = { ...somchai, id: uuid(31), staffId: 'N002', name: 'Malee' };
const admin: PersonDetail = { ...somchai, id: uuid(32), staffId: 'A0001', name: 'Admin' };

const builtins: { role: RoleRef; permissions: Permission[] }[] = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
  { role: { builtin: 'rule_override' }, permissions: ['rule.override'] },
  {
    role: { builtin: 'roster_manager' },
    permissions: [
      'roster.manage',
      'vacancy.post',
      'shift.reassign',
      'people.manage',
      'roles.manage',
    ],
  },
  {
    role: { builtin: 'org_admin' },
    permissions: [
      'roster.view',
      'trade.participate',
      'trade.approve',
      'vacancy.post',
      'shift.reassign',
      'rule.override',
      'roster.manage',
      'audit.view',
      'org.manage',
      'people.manage',
      'roles.manage',
    ],
  },
];

type Assignment = {
  id: string;
  personId: string;
  unitId: string;
  role: RoleRef;
  staffId: string;
  personName: string;
};

// under says whether unit is at or below top in the test tree.
function under(unit: string, top: string): boolean {
  let u = units.find((x) => x.id === unit);
  while (u) {
    if (u.id === top) return true;
    u = units.find((x) => x.id === u?.parentId);
  }
  return false;
}

// fakeRoles is the roles API for a caller who holds the given permissions
// at cover and its subtree: it refuses (403 forbidden) a grant or removal
// of a role with a permission the caller lacks there, a custom role unless
// cover is the root, a repeated assignment, a switched-off person, and the
// last Org Admin's removal.
function fakeRoles(opts: {
  cover: string;
  holds: Permission[];
  assignments: Assignment[];
  inactive?: string[];
  extra?: Record<string, Reply>;
}) {
  const roles: { role: RoleRef; name?: string; permissions: Permission[] }[] = [...builtins];
  let assignments = [...opts.assignments];
  let next = 100;
  const permsOf = (r: RoleRef) =>
    roles.find((x) => (r.builtin ? x.role.builtin === r.builtin : x.role.customId === r.customId))
      ?.permissions;
  const grantable = (unit: string, perms: Permission[]) =>
    under(unit, opts.cover) && perms.every((p) => opts.holds.includes(p));
  const replies: Record<string, Reply> = {
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () =>
      json({ assignments: assignments.filter((a) => under(a.unitId, opts.cover)) }),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': () => json({ people: [admin, somchai, malee] }),
    'POST /api/v1/role-assignments': async (r) => {
      const body = (await r.json()) as { personId: string; unitId: string; role: RoleRef };
      const perms = permsOf(body.role);
      if (!perms) return apiError(422, 'unknown_role');
      if (!grantable(body.unitId, perms)) return apiError(403, 'forbidden');
      if (opts.inactive?.includes(body.personId)) return apiError(409, 'person_inactive');
      const same = (a: Assignment) =>
        a.personId === body.personId &&
        a.unitId === body.unitId &&
        a.role.builtin === body.role.builtin &&
        a.role.customId === body.role.customId;
      if (assignments.some(same)) return apiError(409, 'already_assigned');
      const p = [admin, somchai, malee].find((x) => x.id === body.personId);
      const a: Assignment = {
        id: uuid(next++),
        personId: body.personId,
        unitId: body.unitId,
        role: body.role,
        staffId: p?.staffId ?? '',
        personName: p?.name ?? '',
      };
      assignments.push(a);
      return json(a, 201);
    },
    'POST /api/v1/roles': async (r) => {
      const body = (await r.json()) as { name: string; permissions: Permission[] };
      if (!grantable(root.id, body.permissions)) return apiError(403, 'forbidden');
      if (body.permissions.length === 0) return apiError(422, 'no_permissions');
      if (roles.some((x) => x.name === body.name)) return apiError(409, 'role_name_taken');
      const made = {
        role: { customId: uuid(next++) },
        name: body.name,
        permissions: body.permissions,
      };
      roles.push(made);
      return json(made, 201);
    },
  };
  for (let n = 50; n < 120; n++) {
    replies[`DELETE /api/v1/role-assignments/${uuid(n)}`] = () => {
      const a = assignments.find((x) => x.id === uuid(n));
      if (!a) return apiError(404, 'not_found');
      if (!grantable(a.unitId, permsOf(a.role) ?? [])) return apiError(403, 'forbidden');
      const admins = assignments.filter((x) => x.role.builtin === 'org_admin');
      if (a.role.builtin === 'org_admin' && admins.length === 1) {
        return apiError(409, 'last_org_admin');
      }
      assignments = assignments.filter((x) => x.id !== a.id);
      return new Response(null, { status: 204 });
    };
  }
  const seen = serve({ ...replies, ...opts.extra });
  return { seen, held: () => assignments, roles };
}

const adminAtRoot: Assignment = {
  id: uuid(50),
  personId: admin.id,
  unitId: root.id,
  role: { builtin: 'org_admin' },
  staffId: 'A0001',
  personName: 'Admin',
};
const approverAtWard: Assignment = {
  id: uuid(51),
  personId: somchai.id,
  unitId: ward.id,
  role: { builtin: 'approver' },
  staffId: 'N001',
  personName: 'สมชาย ใจดี',
};
const allPerms = builtins[4]?.permissions ?? [];
const managerPerms = builtins[3]?.permissions ?? [];

// give picks a person, role and unit and submits the assign form.
async function give(person: string, role: string, unit: string, submit: string) {
  await screen.findByRole('option', { name: 'N001 สมชาย ใจดี' });
  await userEvent.selectOptions(screen.getAllByRole('combobox')[0] as HTMLElement, person);
  await userEvent.selectOptions(screen.getAllByRole('combobox')[1] as HTMLElement, role);
  await userEvent.selectOptions(screen.getAllByRole('combobox')[2] as HTMLElement, unit);
  await userEvent.click(screen.getByRole('button', { name: submit }));
}

const rowOf = (staffId: string, role: string) =>
  screen
    .getAllByRole('row')
    .find((r) => r.textContent.startsWith(staffId) && r.textContent.includes(role));

describe('AC-06 roles screen (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-06/lists every assignment with person, role name and unit, built-in and custom, in Thai', async () => {
    setLanguage('th');
    const custom = uuid(60);
    fakeRoles({
      cover: root.id,
      holds: allPerms,
      assignments: [
        adminAtRoot,
        approverAtWard,
        { ...approverAtWard, id: uuid(52), unitId: medicine.id, role: { customId: custom } },
      ],
      extra: {
        'GET /api/v1/roles': () =>
          json([
            ...builtins,
            { role: { customId: custom }, name: 'หัวหน้าเวรดึก', permissions: ['trade.approve'] },
          ]),
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('cell', { name: 'A0001 Admin' });
    await waitFor(() => {
      expect(screen.getAllByRole('row').map((r) => r.textContent)).toEqual(
        expect.arrayContaining([
          expect.stringContaining('A0001 Adminผู้ดูแลองค์กรWattana'),
          expect.stringContaining('N001 สมชาย ใจดีผู้อนุมัติWard 5'),
          expect.stringContaining('N001 สมชาย ใจดีหัวหน้าเวรดึกMedicine'),
        ]),
      );
    });
    expect(
      screen.getByRole('button', { name: 'นำบทบาท หัวหน้าเวรดึก ออกจาก สมชาย ใจดี' }),
    ).toBeInTheDocument();
  });

  it('AC-06/offers all five built-in roles and the custom ones to give', async () => {
    fakeRoles({ cover: root.id, holds: allPerms, assignments: [adminAtRoot] });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 สมชาย ใจดี' });
    const roleSelect = screen.getByLabelText('Role');
    expect(
      within(roleSelect)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Staff', 'Approver', 'Rule Override', 'Roster Manager', 'Org Admin']);
    expect(within(screen.getByLabelText('Unit')).getAllByRole('option')).toHaveLength(3);
  });

  it('AC-06/gives a built-in role and the list shows what the API now holds', async () => {
    const api = fakeRoles({ cover: root.id, holds: allPerms, assignments: [adminAtRoot] });
    renderAt(<RolesScreen />, '/admin/roles');
    await give(malee.id, 'builtin:roster_manager', medicine.id, 'Give role');
    await waitFor(() => {
      expect(rowOf('N002', 'Roster Manager')).toHaveTextContent('N002 MaleeRoster ManagerMedicine');
    });
    expect(api.held()).toHaveLength(2);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    // The person choice is cleared for the next one.
    expect(screen.getByLabelText('Person')).toHaveValue('');
    expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
  });

  it('AC-06/creates a custom role from chosen permissions and can then give it', async () => {
    const api = fakeRoles({ cover: root.id, holds: allPerms, assignments: [adminAtRoot] });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 สมชาย ใจดี' });
    expect(screen.getAllByRole('checkbox')).toHaveLength(11);
    await userEvent.type(screen.getByLabelText('Role name'), 'Night lead');
    await userEvent.click(screen.getByRole('checkbox', { name: 'See the audit log' }));
    await userEvent.click(screen.getByRole('checkbox', { name: 'Post vacancies' }));
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    const option = await screen.findByRole('option', { name: 'Night lead' });
    expect(api.roles.at(-1)).toMatchObject({
      name: 'Night lead',
      permissions: ['audit.view', 'vacancy.post'],
    });
    await give(somchai.id, option.getAttribute('value') ?? '', ward.id, 'Give role');
    await waitFor(() => {
      expect(rowOf('N001', 'Night lead')).toHaveTextContent('N001 สมชาย ใจดีNight leadWard 5');
    });
  });

  it('AC-06/removes an assignment and the row goes', async () => {
    const api = fakeRoles({
      cover: root.id,
      holds: allPerms,
      assignments: [adminAtRoot, approverAtWard],
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Remove Approver from สมชาย ใจดี' }),
    );
    await waitFor(() => {
      expect(
        screen.queryByRole('button', { name: 'Remove Approver from สมชาย ใจดี' }),
      ).not.toBeInTheDocument();
    });
    expect(api.held()).toEqual([adminAtRoot]);
  });

  describe('AC-06/a manager at a unit (roster manager at Medicine)', () => {
    const managerAtMedicine: Assignment = {
      id: uuid(53),
      personId: malee.id,
      unitId: medicine.id,
      role: { builtin: 'roster_manager' },
      staffId: 'N002',
      personName: 'Malee',
    };
    const manager = () =>
      fakeRoles({
        cover: medicine.id,
        holds: managerPerms,
        assignments: [adminAtRoot, managerAtMedicine, approverAtWard],
      });

    it('AC-06/sees only the assignments in their cover', async () => {
      manager();
      renderAt(<RolesScreen />, '/admin/roles');
      await screen.findByRole('cell', { name: 'N001 สมชาย ใจดี' });
      expect(screen.queryByRole('cell', { name: 'A0001 Admin' })).not.toBeInTheDocument();
    });

    it('AC-06/gives a role within their cover', async () => {
      const api = manager();
      renderAt(<RolesScreen />, '/admin/roles');
      await give(somchai.id, 'builtin:roster_manager', ward.id, 'Give role');
      await waitFor(() => {
        expect(rowOf('N001', 'Roster Manager')).toHaveTextContent('Ward 5');
      });
      expect(api.held()).toHaveLength(4);
    });

    it('AC-06/is refused a role at a unit above their cover, and nothing is given', async () => {
      const api = manager();
      renderAt(<RolesScreen />, '/admin/roles');
      await give(somchai.id, 'builtin:staff', root.id, 'Give role');
      expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
      expect(api.held()).toHaveLength(3);
    });

    it('AC-06/is refused a role with a permission they do not hold (Org Admin), in Thai', async () => {
      setLanguage('th');
      const api = manager();
      renderAt(<RolesScreen />, '/admin/roles');
      await give(somchai.id, 'builtin:org_admin', ward.id, 'มอบบทบาท');
      expect(await screen.findByRole('alert')).toHaveTextContent('คุณไม่มีสิทธิ์ทำรายการนี้');
      expect(api.held()).toHaveLength(3);
    });

    it('AC-06/is refused creating a custom role, which needs the root', async () => {
      const api = manager();
      renderAt(<RolesScreen />, '/admin/roles');
      await userEvent.type(await screen.findByLabelText('Role name'), 'Ward lead');
      await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
      await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
      expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
      expect(api.roles).toHaveLength(5);
      // The form keeps what was typed after a refusal.
      expect(screen.getByLabelText('Role name')).toHaveValue('Ward lead');
    });
  });

  it.each([
    [
      'en' as const,
      'Remove Org Admin from Admin',
      'The last Org Admin cannot be switched off or lose the role.',
    ],
    [
      'th' as const,
      'นำบทบาท ผู้ดูแลองค์กร ออกจาก Admin',
      'ผู้ดูแลองค์กรคนสุดท้ายถูกปิดการใช้งานหรือนำบทบาทออกไม่ได้',
    ],
  ])(
    'AC-06/refuses removing the last Org Admin (%s) and keeps the row',
    async (lng, button, text) => {
      setLanguage(lng);
      const api = fakeRoles({ cover: root.id, holds: allPerms, assignments: [adminAtRoot] });
      renderAt(<RolesScreen />, '/admin/roles');
      await userEvent.click(await screen.findByRole('button', { name: button }));
      expect(await screen.findByRole('alert')).toHaveTextContent(text);
      expect(screen.getByRole('button', { name: button })).toBeInTheDocument();
      expect(api.held()).toEqual([adminAtRoot]);
    },
  );

  it.each([
    ['en' as const, 'Give role', 'The person already has this role at this unit.'],
    ['th' as const, 'มอบบทบาท', 'บุคลากรมีบทบาทนี้ที่หน่วยงานนี้อยู่แล้ว'],
  ])('AC-06/refuses a duplicate assignment (%s)', async (lng, submit, text) => {
    setLanguage(lng);
    const api = fakeRoles({
      cover: root.id,
      holds: allPerms,
      assignments: [adminAtRoot, approverAtWard],
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await give(somchai.id, 'builtin:approver', ward.id, submit);
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(api.held()).toHaveLength(2);
  });

  it.each([
    [
      'en' as const,
      'Give role',
      'This person is switched off. Switch them back on before giving a role.',
    ],
    ['th' as const, 'มอบบทบาท', 'บุคลากรนี้ถูกปิดการใช้งาน โปรดเปิดใช้งานก่อนมอบบทบาท'],
  ])(
    'AC-06/refuses a person switched off since the list loaded (%s)',
    async (lng, submit, text) => {
      setLanguage(lng);
      fakeRoles({
        cover: root.id,
        holds: allPerms,
        assignments: [adminAtRoot],
        inactive: [malee.id],
      });
      renderAt(<RolesScreen />, '/admin/roles');
      await give(malee.id, 'builtin:staff', ward.id, submit);
      expect(await screen.findByRole('alert')).toHaveTextContent(text);
    },
  );

  it.each([
    [
      'en' as const,
      'Role name',
      'Create role',
      'Another role has this name.',
      'Pick at least one permission.',
    ],
    [
      'th' as const,
      'ชื่อบทบาท',
      'สร้างบทบาท',
      'มีบทบาทชื่อนี้อยู่แล้ว',
      'โปรดเลือกอย่างน้อยหนึ่งสิทธิ์',
    ],
  ])(
    'AC-06/refuses a custom role with a taken name or no permissions (%s)',
    async (lng, label, submit, taken, none) => {
      setLanguage(lng);
      const api = fakeRoles({ cover: root.id, holds: allPerms, assignments: [adminAtRoot] });
      api.roles.push({
        role: { customId: uuid(61) },
        name: 'Night lead',
        permissions: ['trade.approve'],
      });
      renderAt(<RolesScreen />, '/admin/roles');
      await userEvent.type(await screen.findByLabelText(label), 'Other');
      await userEvent.click(screen.getByRole('button', { name: submit }));
      expect(await screen.findByRole('alert')).toHaveTextContent(none);
      await userEvent.clear(screen.getByLabelText(label));
      await userEvent.type(screen.getByLabelText(label), 'Night lead');
      await userEvent.click(screen.getAllByRole('checkbox')[0] as HTMLElement);
      await userEvent.click(screen.getByRole('button', { name: submit }));
      expect(await screen.findByRole('alert')).toHaveTextContent(taken);
      expect(api.roles).toHaveLength(6);
    },
  );

  describe('AC-06/pending states', () => {
    function deferred() {
      let answer: (r: Response) => void = () => undefined;
      const reply = new Promise<Response>((resolve) => {
        answer = resolve;
      });
      return { reply: () => reply, answer };
    }

    it('AC-06/says it is loading until the assignments arrive', async () => {
      const list = deferred();
      fakeRoles({
        cover: root.id,
        holds: allPerms,
        assignments: [],
        extra: { 'GET /api/v1/role-assignments': list.reply },
      });
      renderAt(<RolesScreen />, '/admin/roles');
      expect(await screen.findAllByText('Loading…')).not.toHaveLength(0);
      list.answer(json({ assignments: [adminAtRoot] }));
      await screen.findByRole('cell', { name: 'A0001 Admin' });
    });

    it('AC-06/disables giving while a give is under way', async () => {
      const post = deferred();
      fakeRoles({
        cover: root.id,
        holds: allPerms,
        assignments: [adminAtRoot],
        extra: { 'POST /api/v1/role-assignments': post.reply },
      });
      renderAt(<RolesScreen />, '/admin/roles');
      await give(somchai.id, 'builtin:staff', ward.id, 'Give role');
      await waitFor(() => {
        expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
      });
      post.answer(json({ ...approverAtWard, role: { builtin: 'staff' } }, 201));
      await waitFor(() => {
        expect(screen.getByLabelText('Person')).toHaveValue('');
      });
    });

    it('AC-06/disables removing while a removal is under way', async () => {
      const del = deferred();
      fakeRoles({
        cover: root.id,
        holds: allPerms,
        assignments: [adminAtRoot, approverAtWard],
        extra: { [`DELETE /api/v1/role-assignments/${approverAtWard.id}`]: del.reply },
      });
      renderAt(<RolesScreen />, '/admin/roles');
      await userEvent.click(
        await screen.findByRole('button', { name: 'Remove Approver from สมชาย ใจดี' }),
      );
      await waitFor(() => {
        expect(screen.getByRole('button', { name: 'Remove Org Admin from Admin' })).toBeDisabled();
      });
      expect(
        screen.getByRole('button', { name: 'Remove Approver from สมชาย ใจดี' }),
      ).toBeDisabled();
      del.answer(new Response(null, { status: 204 }));
      await waitFor(() => {
        expect(screen.getByRole('button', { name: 'Remove Org Admin from Admin' })).toBeEnabled();
      });
    });

    it('AC-06/disables creating while a custom role is being created', async () => {
      const post = deferred();
      fakeRoles({
        cover: root.id,
        holds: allPerms,
        assignments: [adminAtRoot],
        extra: { 'POST /api/v1/roles': post.reply },
      });
      renderAt(<RolesScreen />, '/admin/roles');
      await userEvent.type(await screen.findByLabelText('Role name'), 'Night lead');
      await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
      await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
      await waitFor(() => {
        expect(screen.getByRole('button', { name: 'Create role' })).toBeDisabled();
      });
      post.answer(
        json(
          { role: { customId: uuid(62) }, name: 'Night lead', permissions: ['trade.approve'] },
          201,
        ),
      );
      await waitFor(() => {
        expect(screen.getByRole('button', { name: 'Create role' })).toBeEnabled();
      });
      expect(screen.getByLabelText('Role name')).toHaveValue('');
    });
  });
});
