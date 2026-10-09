import { useQuery } from '@tanstack/react-query';
import { isMonth } from '../i18n/format';
import type { Unit } from './admin';
import { api, unwrap, type Session } from './client';
import type { components } from './schema';

export type Roster = components['schemas']['Roster'];
export type RosterPerson = components['schemas']['RosterPerson'];
export type Shift = components['schemas']['Shift'];

// rosterKeys are the query keys of the roster screens' data (Plan 4).
export const rosterKeys = {
  all: ['roster'] as const,
  roster: (unitId: string, month: string) => ['roster', unitId, month] as const,
};

// useRoster is unit unitId's roster for month, YYYY-MM, as the caller may
// see it (AC-14); it waits for both. A roster names staff, so the cache
// drops it as soon as no screen shows it (gcTime 0).
export function useRoster(unitId: string, month: string) {
  return useQuery({
    queryKey: rosterKeys.roster(unitId, month),
    queryFn: async () =>
      unwrap(
        await api.GET('/units/{id}/rosters/{month}', { params: { path: { id: unitId, month } } }),
      ),
    enabled: unitId !== '' && isMonth(month),
    gcTime: 0,
  });
}

// rosterUnits are the units of units whose rosters session's person sees:
// those they are a member of, and those where a grant of theirs, on the
// unit or one above it, holds roster.view or roster.manage. They keep the
// tree's order.
export function rosterUnits(units: Unit[], session: Session): Unit[] {
  const parentOf = new Map(units.map((u) => [u.id, u.parentId]));
  const granted = new Set(
    session.grants
      .filter(
        (g) => g.permissions.includes('roster.view') || g.permissions.includes('roster.manage'),
      )
      .map((g) => g.unitId),
  );
  const underGrant = (id: string): boolean => {
    for (let at: string | undefined = id; at !== undefined; at = parentOf.get(at)) {
      if (granted.has(at)) {
        return true;
      }
    }
    return false;
  };
  return units.filter((u) => session.units.includes(u.id) || underGrant(u.id));
}
