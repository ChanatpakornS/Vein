import { api, unwrap } from '@/lib/api/client';
import type { ShiftType, UnitChange } from '@/lib/api/types';
import { adminKeys } from '@/lib/api/keys';
import { useChange } from '@/lib/api/mutations';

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

export function useAddTrack() {
  return useChange(adminKeys.tracks, async (body: { name: string; ranks: string[] }) =>
    unwrap(await api.POST('/tracks', { body })),
  );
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
