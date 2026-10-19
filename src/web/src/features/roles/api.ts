import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { api, unwrap, unwrapEmpty } from '@/lib/api/client';
import { keys } from '@/lib/api/queries';
import type { Permission, RoleRef } from '@/lib/api/types';
import { adminKeys } from '@/lib/api/keys';
import { useChange } from '@/lib/api/mutations';

// roleKeys are the query keys of the roles and their assignments.
const roleKeys = {
  roles: ['roles'] as const,
  assignments: ['role-assignments'] as const,
};

// permissions is the catalogue a custom role picks from (AC-06), in the
// order the API lists it.
export const permissions: Permission[] = [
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
];

type Builtin = NonNullable<RoleRef['builtin']>;

// builtinRoles holds every built-in role's code: satisfies makes the build
// fail when the API's schema gains or drops one.
const builtinRoles = {
  staff: true,
  approver: true,
  rule_override: true,
  roster_manager: true,
  org_admin: true,
} as const satisfies Record<Builtin, true>;

function isBuiltin(code: string): code is Builtin {
  return Object.hasOwn(builtinRoles, code);
}

// roleKey names a role in one string, for a <select>: builtin:<code> or
// custom:<id>; roleOf reads it back, and throws on a key that names no
// role, rather than send the API a guess.
export function roleKey(role: RoleRef): string {
  return role.builtin ? `builtin:${role.builtin}` : `custom:${role.customId ?? ''}`;
}

export function roleOf(key: string): RoleRef {
  const at = key.indexOf(':');
  const kind = at < 0 ? '' : key.slice(0, at);
  const value = key.slice(at + 1);
  if (kind === 'builtin' && isBuiltin(value)) {
    return { builtin: value };
  }
  if (kind === 'custom' && value !== '') {
    return { customId: value };
  }
  throw new Error(`no role is named ${JSON.stringify(key)}`);
}

// useRoles is the built-in and custom roles.
export function useRoles() {
  return useQuery({
    queryKey: roleKeys.roles,
    queryFn: async () => unwrap(await api.GET('/roles')),
  });
}

// useAddRole creates a custom role (AC-06); the API refuses one that
// bundles a permission the caller does not hold at the root. A new role
// has no assignments yet, so only the roles are reloaded.
export function useAddRole() {
  return useChange(roleKeys.roles, async (body: { name: string; permissions: Permission[] }) =>
    unwrap(await api.POST('/roles', { body })),
  );
}

// useAssignments is the role assignments at the units where the caller
// manages roles, by unit, then staff ID, a page at a time (AC-06, AC-73):
// fetchNextPage reads the page after the last with the cursor it gave.
export function useAssignments() {
  return useInfiniteQuery({
    queryKey: roleKeys.assignments,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET('/role-assignments', {
          params: { query: pageParam === '' ? {} : { after: pageParam } },
        }),
      ),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
  });
}

// useAssign gives a person a role at a unit and its subtree; the API
// refuses a role with a permission the caller does not hold there. The
// session is reloaded too: the person may be the caller, whose grants
// decide what the app offers; and so are the people, since a refusal may
// mean the person was switched off.
export function useAssign() {
  return useChange(
    roleKeys.assignments,
    async (body: { personId: string; unitId: string; role: RoleRef }) =>
      unwrap(await api.POST('/role-assignments', { body })),
    [keys.session, adminKeys.people],
  );
}

// useUnassign removes an assignment; the API refuses the last Org Admin's.
// Like useAssign, it reloads the session. It leaves the people alone: the
// API removes an inactive person's assignment as readily as an active
// one's, so neither a removal nor a refusal says anything new about them.
export function useUnassign() {
  return useChange(
    roleKeys.assignments,
    async (id: string) => {
      unwrapEmpty(await api.DELETE('/role-assignments/{id}', { params: { path: { id } } }));
    },
    [keys.session],
  );
}
