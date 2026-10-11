import { useMutation, useQuery, useQueryClient, type QueryKey } from '@tanstack/react-query';
import { api, ApiError, unwrap, unwrapEmpty } from './client';
import { keys } from './queries';
import type { components } from './schema';

export type SetupStepName = components['schemas']['SetupStepName'];
export type Setup = components['schemas']['Setup'];
export type Unit = components['schemas']['Unit'];
export type UnitChange = components['schemas']['UnitChange'];
export type Track = components['schemas']['Track'];
export type ShiftType = components['schemas']['ShiftType'];
export type PersonDetail = components['schemas']['PersonDetail'];
export type ImportProblem = components['schemas']['ImportProblem'];
export type Role = components['schemas']['Role'];
export type RoleRef = components['schemas']['RoleRef'];
export type Permission = components['schemas']['Permission'];
export type Settings = components['schemas']['Settings'];
export type SettingsChange = components['schemas']['SettingsChange'];
export type LineConnect = components['schemas']['LineConnect'];

// adminKeys are the query keys of the setup screens' data (Plan 3).
export const adminKeys = {
  setup: ['setup'] as const,
  units: ['units'] as const,
  tracks: ['tracks'] as const,
  shiftTypes: ['shift-types'] as const,
  people: ['people'] as const,
  roles: ['roles'] as const,
  assignments: ['role-assignments'] as const,
  settings: ['settings'] as const,
};

// stepPages are the screens of the setup checklist's steps (AC-07).
export const stepPages: Record<SetupStepName, string> = {
  tree: '/admin/units',
  tracks: '/admin/tracks',
  shift_types: '/admin/shift-types',
  people: '/admin/people',
  roles: '/admin/roles',
  rules: '/admin/rules',
  settings: '/admin/settings',
};

// useSetup is the setup checklist (AC-07).
export function useSetup() {
  return useQuery({
    queryKey: adminKeys.setup,
    queryFn: async () => unwrap(await api.GET('/setup')),
  });
}

// useMarkStep marks a step done or reopens it, and keeps the checklist the
// API answers. It cancels a read of the checklist still on its way first, so
// an older answer cannot overwrite this one.
export function useMarkStep() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({ step, done }: { step: SetupStepName; done: boolean }) =>
      unwrap(await api.PUT('/setup/steps/{step}', { params: { path: { step } }, body: { done } })),
    onSuccess: async (setup) => {
      await client.cancelQueries({ queryKey: adminKeys.setup });
      client.setQueryData(adminKeys.setup, setup);
    },
  });
}

// useChange runs a change and then reloads the data under key, and under
// also, whether the API made the change or refused it, so every screen shows
// what the API holds: a refusal often means the list is out of date. The
// change stays pending until the reloads are done.
export function useChange<T, R>(
  key: QueryKey,
  call: (input: T) => Promise<R>,
  also: QueryKey[] = [],
) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSettled: () =>
      Promise.all([key, ...also].map((k) => client.invalidateQueries({ queryKey: k }))),
  });
}

// useUnits is the unit tree, depth first from the root (AC-01).
export function useUnits() {
  return useQuery({
    queryKey: adminKeys.units,
    queryFn: async () => unwrap(await api.GET('/units')),
  });
}

export function useAddUnit() {
  return useChange(adminKeys.units, async (body: { parentId: string; name: string }) =>
    unwrap(await api.POST('/units', { body })),
  );
}

// useChangeUnit renames, moves or marks a unit as a trading boundary
// (AC-01, AC-02).
export function useChangeUnit() {
  return useChange(adminKeys.units, async ({ id, ...body }: UnitChange & { id: string }) =>
    unwrap(await api.PATCH('/units/{id}', { params: { path: { id } }, body })),
  );
}

// useTracks is every track with its ranks in order (AC-03).
export function useTracks() {
  return useQuery({
    queryKey: adminKeys.tracks,
    queryFn: async () => unwrap(await api.GET('/tracks')),
  });
}

export function useAddTrack() {
  return useChange(adminKeys.tracks, async (body: { name: string; ranks: string[] }) =>
    unwrap(await api.POST('/tracks', { body })),
  );
}

// useShiftTypes is every shift type (AC-04).
export function useShiftTypes() {
  return useQuery({
    queryKey: adminKeys.shiftTypes,
    queryFn: async () => unwrap(await api.GET('/shift-types')),
  });
}

// useSaveShiftType adds a shift type, or changes every field of the one
// its id names.
export function useSaveShiftType() {
  return useChange(adminKeys.shiftTypes, async ({ id, ...body }: ShiftType) =>
    id
      ? unwrap(await api.PUT('/shift-types/{id}', { params: { path: { id } }, body }))
      : unwrap(await api.POST('/shift-types', { body })),
  );
}

// withDepth gives each unit of a depth-first list its depth: the root's is
// 0.
export function withDepth(units: Unit[]): (Unit & { depth: number })[] {
  const depth = new Map<string, number>();
  return units.map((u) => {
    const d = u.parentId === undefined ? 0 : (depth.get(u.parentId) ?? 0) + 1;
    depth.set(u.id, d);
    return { ...u, depth: d };
  });
}

// usePeople is everyone at home where the caller manages people (AC-05).
export function usePeople() {
  return useQuery({
    queryKey: adminKeys.people,
    queryFn: async () => unwrap(await api.GET('/people')),
  });
}

// maxImportFileBytes is the largest staff list the import takes: the API
// reads at most 4 MiB of body, the file in base64 inside {"file":"…"}.
export const maxImportFileBytes = Math.floor(((4 << 20) - '{"file":""}'.length) / 4) * 3;

// base64Of is file's bytes in base64, as the import takes them. It encodes
// in chunks, so a large file does not overflow the call stack. A file
// changed, moved or deleted since it was picked can no longer be read: that
// is a file_unreadable error, which asks for the file again.
export async function base64Of(file: Blob): Promise<string> {
  let buffer: ArrayBuffer;
  try {
    buffer = await file.arrayBuffer();
  } catch {
    throw new ApiError(0, 'file_unreadable');
  }
  const bytes = new Uint8Array(buffer);
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary);
}

// useImportPeople imports a staff list, an .xlsx file (AC-05).
export function useImportPeople() {
  return useChange(adminKeys.people, async (file: Blob) =>
    unwrap(await api.POST('/people/import', { body: { file: await base64Of(file) } })),
  );
}

// useInvite gives a person a new one-time code, shown once. The code is
// dropped from the cache as soon as no screen shows it.
export function useInvite() {
  return useMutation({
    gcTime: 0,
    mutationFn: async (id: string) =>
      unwrap(await api.POST('/people/{id}/invite', { params: { path: { id } } })),
  });
}

// useSetActive switches a person off or back on (AC-05).
export function useSetActive() {
  return useChange(adminKeys.people, async ({ id, active }: { id: string; active: boolean }) =>
    unwrap(await api.PUT('/people/{id}/active', { params: { path: { id } }, body: { active } })),
  );
}

// useErasePerson erases an inactive person's data (AC-61): their name and
// staff ID become anonymous, and what was theirs alone is deleted. Erasing
// a person erased before changes nothing.
export function useErasePerson() {
  return useChange(adminKeys.people, async (id: string) =>
    unwrap(await api.POST('/people/{id}/erase', { params: { path: { id } } })),
  );
}

// useAddMembership gives a person another unit besides their home unit.
export function useAddMembership() {
  return useChange(adminKeys.people, async ({ id, unitId }: { id: string; unitId: string }) =>
    unwrap(
      await api.POST('/people/{id}/memberships', { params: { path: { id } }, body: { unitId } }),
    ),
  );
}

// useRemoveMembership ends a person's membership of a unit other than their
// home unit.
export function useRemoveMembership() {
  return useChange(adminKeys.people, async ({ id, unitId }: { id: string; unitId: string }) =>
    unwrap(
      await api.DELETE('/people/{id}/memberships/{unitId}', { params: { path: { id, unitId } } }),
    ),
  );
}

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
    queryKey: adminKeys.roles,
    queryFn: async () => unwrap(await api.GET('/roles')),
  });
}

// useAddRole creates a custom role (AC-06); the API refuses one that
// bundles a permission the caller does not hold at the root. The
// assignments are reloaded too, so one naming the new role finds its name.
export function useAddRole() {
  return useChange(
    adminKeys.roles,
    async (body: { name: string; permissions: Permission[] }) =>
      unwrap(await api.POST('/roles', { body })),
    [adminKeys.assignments],
  );
}

// useAssignments is every role assignment at the units where the caller
// manages roles (AC-06).
export function useAssignments() {
  return useQuery({
    queryKey: adminKeys.assignments,
    queryFn: async () => unwrap(await api.GET('/role-assignments')),
  });
}

// useAssign gives a person a role at a unit and its subtree; the API
// refuses a role with a permission the caller does not hold there. The
// session is reloaded too: the person may be the caller, whose grants
// decide what the app offers; and so are the people, since a refusal may
// mean the person was switched off.
export function useAssign() {
  return useChange(
    adminKeys.assignments,
    async (body: { personId: string; unitId: string; role: RoleRef }) =>
      unwrap(await api.POST('/role-assignments', { body })),
    [keys.session, adminKeys.people],
  );
}

// useUnassign removes an assignment; the API refuses the last Org Admin's.
// Like useAssign, it reloads the session.
export function useUnassign() {
  return useChange(
    adminKeys.assignments,
    async (id: string) => {
      unwrapEmpty(await api.DELETE('/role-assignments/{id}', { params: { path: { id } } }));
    },
    [keys.session],
  );
}

// useSettings is the organisation's settings (AC-08); the API answers them
// only to an Org Admin of the root.
export function useSettings() {
  return useQuery({
    queryKey: adminKeys.settings,
    queryFn: async () => unwrap(await api.GET('/settings')),
  });
}

// useSaveSettings sets the trade cutoff and the default language, and
// reloads the organisation, which carries the language the app starts in. A
// read of the settings still on its way is cancelled first, so an older
// answer cannot overwrite this one. A refusal reloads the settings, which
// may be out of date.
export function useSaveSettings() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (body: SettingsChange) => unwrap(await api.PUT('/settings', { body })),
    onSuccess: async (settings) => {
      await client.cancelQueries({ queryKey: adminKeys.settings });
      client.setQueryData(adminKeys.settings, settings);
      await client.invalidateQueries({ queryKey: keys.org });
    },
    onError: () => client.invalidateQueries({ queryKey: adminKeys.settings }),
  });
}

// useConnectLine connects the organisation's LINE Official Account, or
// replaces its channel. The secret and token it sends are its variables:
// the screen resets the mutation as soon as the API answers, and gcTime 0
// drops it from the cache at once. Like useSaveSettings, it cancels a read
// of the settings on its way. A new login channel clears the staff's LINE
// links, the admin's own among them, so the session is reloaded too, in the
// background: the outcome does not wait for it.
export function useConnectLine() {
  const client = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: async (body: LineConnect) => unwrap(await api.PUT('/settings/line', { body })),
    onSuccess: async (settings) => {
      await client.cancelQueries({ queryKey: adminKeys.settings });
      client.setQueryData(adminKeys.settings, settings);
      void client.invalidateQueries({ queryKey: keys.session });
    },
    onError: () => client.invalidateQueries({ queryKey: adminKeys.settings }),
  });
}

// useDisconnectLine disconnects the organisation's LINE Official Account,
// which clears the staff's LINE links; like useConnectLine, it reloads the
// session.
export function useDisconnectLine() {
  return useChange(
    adminKeys.settings,
    async () => {
      unwrapEmpty(await api.DELETE('/settings/line'));
    },
    [keys.session],
  );
}
