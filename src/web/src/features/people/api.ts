import { useMutation } from '@tanstack/react-query';
import { api, unwrap } from '@/lib/api/client';
import { adminKeys } from '@/lib/api/keys';
import { useChange } from '@/lib/api/mutations';
import { base64Of } from '@/lib/api/files';
import type { PersonalData } from '@/lib/api/types';

// maxImportFileBytes is the largest staff list the import takes: the API
// reads at most 4 MiB of body, the file in base64 inside {"file":"…"}.
export const maxImportFileBytes = Math.floor(((4 << 20) - '{"file":""}'.length) / 4) * 3;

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

// fetchPersonData reads everything Vein holds about person id (AC-61), for
// someone who manages people to hand them; it is never cached.
export async function fetchPersonData(id: string): Promise<PersonalData> {
  return unwrap(await api.GET('/people/{id}/data', { params: { path: { id } } }));
}
