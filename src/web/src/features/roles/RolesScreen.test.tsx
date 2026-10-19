import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { roleKey, roleOf } from './api';
import { keys, useSession } from '@/lib/api/queries';
import { i18n, setLanguage } from '@/lib/i18n';
import { medicine, nursing, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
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
const malee: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N002',
  name: 'Malee',
  active: false,
};
const editor = '00000000-0000-4000-8000-000000000040';
const roles = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
  { role: { customId: editor }, name: 'Unit editor', permissions: ['org.manage'] },
];
const assignment = {
  id: '00000000-0000-4000-8000-000000000050',
  personId: somchai.id,
  unitId: medicine.id,
  role: { builtin: 'approver' },
  staffId: 'N001',
  personName: 'Somchai',
};

function rolesApi(extra: Record<string, Reply> = {}) {
  return serve({
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () => json({ assignments: [assignment] }),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': () => json({ people: [somchai, malee] }),
    ...extra,
  });
}

// pickAssignment chooses a person, a role and a unit in the assign form.
async function pickAssignment(role: string) {
  await screen.findByRole('option', { name: 'N001 Somchai' });
  await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
  await userEvent.selectOptions(screen.getByLabelText('Role'), role);
  await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
}

describe('roleKey and roleOf', () => {
  it('name a built-in or custom role in one string and read it back', () => {
    expect(roleKey({ builtin: 'org_admin' })).toBe('builtin:org_admin');
    expect(roleKey({ customId: editor })).toBe(`custom:${editor}`);
    expect(roleOf('builtin:org_admin')).toEqual({ builtin: 'org_admin' });
    expect(roleOf(`custom:${editor}`)).toEqual({ customId: editor });
  });

  it('refuse a key that names no role, rather than guess a custom one', () => {
    for (const key of ['builtin:head_nurse', 'builtin:', 'custom:', 'other:x', 'staff', '']) {
      expect(() => roleOf(key), key).toThrow();
    }
  });
});

describe('AC-06 roles', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-06 lists who holds which role at which unit, and removes one', async () => {
    const seen = rolesApi({
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () =>
        new Response(null, { status: 204 }),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    const row = (await screen.findByRole('cell', { name: 'N001 Somchai' })).closest('tr');
    if (!row) throw new Error('no row');
    await waitFor(() => {
      expect(row).toHaveTextContent('N001 SomchaiApproverMedicine');
    });
    await userEvent.click(
      within(row).getByRole('button', { name: 'Remove Approver from Somchai' }),
    );
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'DELETE',
        path: `/api/v1/role-assignments/${assignment.id}`,
        body: undefined,
      });
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-06 says when no one has a role at the units the admin manages', async () => {
    rolesApi({ 'GET /api/v1/role-assignments': () => json({ assignments: [] }) });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(
      await screen.findByText('No one has a role at the units you manage yet.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('AC-06 shows why the API refuses to remove the last Org Admin', async () => {
    rolesApi({
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () => apiError(409, 'last_org_admin'),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Remove Approver from Somchai' }),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The last Org Admin cannot be switched off or lose the role.',
    );
  });

  it('AC-06 gives a person a built-in or custom role at a unit and its subtree', async () => {
    const seen = rolesApi({ 'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201) });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment(`custom:${editor}`);
    expect(
      screen.getByText('The role applies at this unit and every unit under it.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/role-assignments',
        body: { personId: somchai.id, unitId: medicine.id, role: { customId: editor } },
      });
    });
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:approver');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/role-assignments',
        body: { personId: somchai.id, unitId: medicine.id, role: { builtin: 'approver' } },
      });
    });
  });

  it('AC-06 offers only active people, since a switched-off person cannot get a role', async () => {
    rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    expect(screen.queryByRole('option', { name: 'N002 Malee' })).not.toBeInTheDocument();
  });

  it('AC-06 says why the API refuses an assignment, and forgets it when the choice changes', async () => {
    rolesApi({ 'POST /api/v1/role-assignments': () => apiError(403, 'forbidden') });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:approver');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    await userEvent.selectOptions(screen.getByLabelText('Role'), 'builtin:staff');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-06 names a switched-off person, not the admin, when the API refuses one', async () => {
    rolesApi({ 'POST /api/v1/role-assignments': () => apiError(409, 'person_inactive') });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:staff');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This person is switched off. Switch them back on before giving a role.',
    );
  });

  it('AC-06 shows only the latest action’s refusal', async () => {
    rolesApi({
      'POST /api/v1/role-assignments': () => apiError(409, 'already_assigned'),
      'POST /api/v1/roles': () => apiError(409, 'role_name_taken'),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:approver');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The person already has this role at this unit.',
    );
    await userEvent.type(screen.getByLabelText('Role name'), 'Night lead');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Another role has this name.');
    });
    expect(screen.getAllByRole('alert')).toHaveLength(1);
  });

  it('AC-06 says to import people first when there is no one to give a role', async () => {
    rolesApi({ 'GET /api/v1/people': () => json({ people: [] }) });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(await screen.findByRole('link', { name: 'Import people first' })).toHaveAttribute(
      'href',
      '/admin/people',
    );
    expect(screen.queryByRole('button', { name: 'Give role' })).not.toBeInTheDocument();
  });

  it('AC-06 says the admin cannot list people instead of a form that cannot succeed', async () => {
    rolesApi({ 'GET /api/v1/people': () => apiError(403, 'forbidden') });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(
      await screen.findByText(
        'Giving a role needs the right to manage people, to choose the person.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Give role' })).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-06 creates a custom role from any set of permissions, and says why one is refused', async () => {
    let reply = () => json({ role: { customId: 'y' }, name: 'Night lead', permissions: [] }, 201);
    const seen = rolesApi({ 'POST /api/v1/roles': () => reply() });
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.type(await screen.findByLabelText('Role name'), 'Night lead');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
    await userEvent.click(screen.getByRole('checkbox', { name: 'Reassign shifts' }));
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/roles',
        body: { name: 'Night lead', permissions: ['trade.approve', 'shift.reassign'] },
      });
    });
    await waitFor(() => {
      expect(screen.getByLabelText('Role name')).toHaveValue('');
    });
    expect(screen.getByRole('checkbox', { name: 'Approve trades' })).not.toBeChecked();
    reply = () => apiError(422, 'no_permissions');
    await userEvent.type(screen.getByLabelText('Role name'), 'Empty');
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Pick at least one permission.');
    await userEvent.click(screen.getByRole('checkbox', { name: 'See the roster' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-06 has text for every refusal the roles API can answer, in both languages', () => {
    const codes = [
      'forbidden',
      'not_found',
      'bad_request',
      'payload_too_large',
      'name_required',
      'name_invalid',
      'unknown_permission',
      'no_permissions',
      'unknown_role',
      'role_name_taken',
      'already_assigned',
      'last_org_admin',
      'assignee_inactive',
    ];
    for (const lng of ['en', 'th']) {
      for (const code of codes) {
        expect(i18n.exists(`error.${code}`, { lng }), `${lng} error.${code}`).toBe(true);
      }
    }
  });

  it('AC-06 reloads the signed-in person’s grants after giving or removing a role', async () => {
    let sessions = 0;
    rolesApi({
      'GET /api/v1/session': () => {
        sessions++;
        return json(session());
      },
      'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201),
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () =>
        new Response(null, { status: 204 }),
    });
    const client = new QueryClient();
    const SessionReader = () => {
      useSession();
      return null;
    };
    render(
      <QueryClientProvider client={client}>
        <SessionReader />
        <RolesScreen />
      </QueryClientProvider>,
    );
    await waitFor(() => {
      expect(sessions).toBe(1);
    });
    await pickAssignment('builtin:staff');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(sessions).toBe(2);
    });
    await userEvent.click(screen.getByRole('button', { name: 'Remove Approver from Somchai' }));
    await waitFor(() => {
      expect(sessions).toBe(3);
    });
    expect(client.getQueryState(keys.session)?.status).toBe('success');
  });

  it('AC-06 asks before the signed-in person removes their own role, in both languages', async () => {
    const seen = rolesApi({
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () =>
        new Response(null, { status: 204 }),
    });
    const client = new QueryClient();
    client.setQueryData(
      keys.session,
      session({ person: { id: somchai.id, staffId: 'N001', name: 'Somchai' } }),
    );
    const view = render(
      <QueryClientProvider client={client}>
        <RolesScreen />
      </QueryClientProvider>,
    );
    await userEvent.click(
      await screen.findByRole('button', { name: 'Remove Approver from Somchai' }),
    );
    expect(screen.getByText('Remove my own role? I may lose access to this page.')).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'No' }));
    expect(screen.queryByText(/Remove my own role/)).not.toBeInTheDocument();
    expect(seen.some((r) => r.method === 'DELETE')).toBe(false);
    await userEvent.click(screen.getByRole('button', { name: 'Remove Approver from Somchai' }));
    await userEvent.click(screen.getByRole('button', { name: 'Yes' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'DELETE',
        path: `/api/v1/role-assignments/${assignment.id}`,
        body: undefined,
      });
    });
    view.unmount();
    for (const lng of ['en', 'th']) {
      for (const key of ['roles.confirmSelf', 'roles.yes', 'roles.no', 'roles.unknownRole']) {
        expect(i18n.exists(key, { lng }), `${lng} ${key}`).toBe(true);
      }
    }
  });

  it('AC-06 names a role missing from the loaded list as unknown, not blank', async () => {
    rolesApi({
      'GET /api/v1/role-assignments': () =>
        json({
          assignments: [
            { ...assignment, role: { customId: '00000000-0000-4000-8000-000000000099' } },
          ],
        }),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(
      await screen.findByRole('button', { name: 'Remove Unknown role from Somchai' }),
    ).toBeInTheDocument();
  });

  it('AC-06 says politely what was done after giving, creating or removing', async () => {
    rolesApi({
      'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201),
      'POST /api/v1/roles': () =>
        json({ role: { customId: 'y' }, name: 'Night lead', permissions: [] }, 201),
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () =>
        new Response(null, { status: 204 }),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:staff');
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    expect(await screen.findByRole('status')).toHaveTextContent('The role was given.');
    await userEvent.type(screen.getByLabelText('Role name'), 'Night lead');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('The role Night lead was created.');
    });
    await userEvent.click(screen.getByRole('button', { name: 'Remove Approver from Somchai' }));
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('The role was removed.');
    });
    expect(screen.getAllByRole('status')).toHaveLength(1);
  });

  it('AC-06 treats a chosen person who left the list as no choice', async () => {
    let people = [somchai];
    rolesApi({
      'GET /api/v1/people': () => json({ people }),
      'POST /api/v1/role-assignments': () => apiError(409, 'person_inactive'),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:staff');
    people = [{ ...somchai, id: '00000000-0000-4000-8000-000000000032', staffId: 'N003' }];
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await screen.findByRole('option', { name: 'N003 Somchai' });
    expect(screen.getByLabelText('Person')).toHaveValue('');
    expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
  });
});

describe('AC-73 finding the person to give a role', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73 asks the server for the people whose name or staff ID is typed, once typing stops', async () => {
    const asked: string[] = [];
    rolesApi({
      'GET /api/v1/people': (r) => {
        const q = new URL(r.url).searchParams.get('q') ?? '';
        asked.push(q);
        return json({ people: q === 'som' ? [somchai] : q === '' ? [somchai, malee] : [] });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.type(screen.getByLabelText('Find a person by name or staff ID'), 'som');
    await waitFor(() => {
      expect(asked).toContain('som');
    });
    expect(asked).toEqual(['', 'som']);
    expect(screen.getByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText('Find a person by name or staff ID'));
    await userEvent.type(screen.getByLabelText('Find a person by name or staff ID'), 'zz');
    expect(
      await screen.findByText('No active person’s name or staff ID contains “zz”.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
  });

  it('AC-73 Enter in the find box does not give the role', async () => {
    const seen = rolesApi();
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:staff');
    await userEvent.type(screen.getByLabelText('Find a person by name or staff ID'), '{Enter}');
    await act(async () => {
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(seen.filter((s) => s.method === 'POST')).toEqual([]);
    expect(screen.getByLabelText('Person')).toHaveValue(somchai.id);
  });

  it('AC-73 reads on past a page with no active person to find one', async () => {
    rolesApi({
      'GET /api/v1/people': (r) => {
        const after = new URL(r.url).searchParams.get('after');
        return after === 'c1' ? json({ people: [somchai] }) : json({ people: [malee], next: 'c1' });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(await screen.findByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
    expect(screen.queryByText(/No active person/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Import people first' })).not.toBeInTheDocument();
  });

  it('AC-73 keeps the find box while a search fails, so it can be changed', async () => {
    rolesApi({
      'GET /api/v1/people': (r) => {
        const q = new URL(r.url).searchParams.get('q') ?? '';
        if (q === 'zz') return apiError(400, 'bad_request');
        return json({ people: q === '' || q === 'som' ? [somchai] : [] });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    const box = screen.getByLabelText('Find a person by name or staff ID');
    await userEvent.type(box, 'zz');
    await waitFor(() => {
      expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText('Find a person by name or staff ID')).toBe(box);
    expect(box).toHaveValue('zz');
    await userEvent.clear(box);
    await userEvent.type(box, 'som');
    expect(await screen.findByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
  });

  it('AC-73 forgets the chosen person once a search no longer lists them', async () => {
    rolesApi({
      'GET /api/v1/people': (r) => {
        const q = new URL(r.url).searchParams.get('q') ?? '';
        return json({ people: q === '' ? [somchai] : [] });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await pickAssignment('builtin:staff');
    const box = screen.getByLabelText('Find a person by name or staff ID');
    await userEvent.type(box, 'zz');
    await screen.findByText('No active person’s name or staff ID contains “zz”.');
    await userEvent.clear(box);
    await screen.findByRole('option', { name: 'N001 Somchai' });
    expect(screen.getByLabelText('Person')).toHaveValue('');
    expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
  });

  it('AC-73 reads on through page after page with no active person until one appears', async () => {
    const gone = { ...malee, active: false };
    const after: (string | null)[] = [];
    rolesApi({
      'GET /api/v1/people': (r) => {
        const cursor = new URL(r.url).searchParams.get('after');
        after.push(cursor);
        const next = { null: 'c1', c1: 'c2', c2: 'c3' }[String(cursor)];
        return next === undefined ? json({ people: [somchai] }) : json({ people: [gone], next });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(await screen.findByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
    expect(after).toEqual([null, 'c1', 'c2', 'c3']);
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-73 a page that fails while reading on is no answer: the find box stays, nothing says no one is there', async () => {
    rolesApi({
      'GET /api/v1/people': (r) => {
        const p = new URL(r.url).searchParams;
        if (p.get('after') === 'c1') return apiError(400, 'bad_request');
        return json({ people: [{ ...malee, active: false }], next: 'c1' });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('alert');
    expect(screen.getByLabelText('Find a person by name or staff ID')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Import people first' })).not.toBeInTheDocument();
    expect(screen.queryByText(/No active person/)).not.toBeInTheDocument();
  });

  it('AC-73 keeps the chosen person while a search fails', async () => {
    rolesApi({
      'GET /api/v1/people': (r) => {
        const q = new URL(r.url).searchParams.get('q') ?? '';
        return q === 'zz' ? apiError(400, 'bad_request') : json({ people: [somchai] });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    const box = screen.getByLabelText('Find a person by name or staff ID');
    await userEvent.type(box, 'zz');
    await screen.findByRole('alert');
    await userEvent.clear(box);
    await waitFor(() => {
      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText('Person')).toHaveValue(somchai.id);
  });
});

describe('AC-73 paged role assignments', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73 shows the first page of assignments, and the next below it on demand', async () => {
    const asked: string[] = [];
    const malees = {
      ...assignment,
      id: '00000000-0000-4000-8000-000000000051',
      personId: malee.id,
      staffId: 'N002',
      personName: 'Malee',
    };
    rolesApi({
      'GET /api/v1/role-assignments': (r) => {
        const after = new URL(r.url).searchParams.get('after') ?? '';
        asked.push(after);
        return after === 'cursor-1'
          ? json({ assignments: [malees] })
          : json({ assignments: [assignment], next: 'cursor-1' });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('cell', { name: 'N001 Somchai' });
    expect(screen.queryByRole('cell', { name: 'N002 Malee' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(await screen.findByRole('cell', { name: 'N002 Malee' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'N001 Somchai' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(asked).toEqual(['', 'cursor-1']);
  });

  it('AC-73 offers no Show more click while a removal reloads the list, so no stale page is added', async () => {
    let held = false;
    let release = () => {};
    const asked: string[] = [];
    rolesApi({
      'GET /api/v1/role-assignments': async (r) => {
        asked.push(new URL(r.url).searchParams.get('after') ?? '');
        if (held) {
          await new Promise<void>((done) => {
            release = done;
          });
        }
        return json({ assignments: [assignment], next: 'cursor-1' });
      },
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () => {
        held = true;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<RolesScreen />, '/admin/roles');
    const row = (await screen.findByRole('cell', { name: 'N001 Somchai' })).closest('tr');
    if (!row) throw new Error('no row');
    const more = screen.getByRole('button', { name: 'Show more' });
    expect(more).toBeEnabled();
    await userEvent.click(
      within(row).getByRole('button', { name: 'Remove Approver from Somchai' }),
    );
    await waitFor(() => {
      expect(asked).toEqual(['', '']);
    });
    expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(asked).toEqual(['', '']);
    act(() => {
      release();
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
    expect(asked).toEqual(['', '']);
  });
});
