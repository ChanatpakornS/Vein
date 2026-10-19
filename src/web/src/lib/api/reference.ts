import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { api, unwrap } from './client';
import type { Unit } from './types';
import { adminKeys } from './keys';

// useUnits is the unit tree, depth first from the root (AC-01).
export function useUnits() {
  return useQuery({
    queryKey: adminKeys.units,
    queryFn: async () => unwrap(await api.GET('/units')),
  });
}

// useTracks is every track with its ranks in order (AC-03).
export function useTracks() {
  return useQuery({
    queryKey: adminKeys.tracks,
    queryFn: async () => unwrap(await api.GET('/tracks')),
  });
}

// useShiftTypes is every shift type (AC-04).
export function useShiftTypes() {
  return useQuery({
    queryKey: adminKeys.shiftTypes,
    queryFn: async () => unwrap(await api.GET('/shift-types')),
  });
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

// usePeople is the people at home where the caller manages people, by
// staff ID, a page at a time (AC-05, AC-73): those whose name or staff ID
// contains search, as the server finds them, or everyone for ''.
// fetchNextPage reads the page after the last with the cursor it gave.
// While a new search loads, the last one's people stay, as placeholder
// data (isPlaceholderData): a screen says nothing of the new search, and
// reads no next page, until it is answered.
export function usePeople(search = '') {
  return useInfiniteQuery({
    queryKey: [...adminKeys.people, search] as const,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET('/people', {
          params: {
            query: {
              ...(search === '' ? {} : { q: search }),
              ...(pageParam === '' ? {} : { after: pageParam }),
            },
          },
        }),
      ),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
    placeholderData: keepPreviousData,
  });
}

// useSettings is the organisation's settings (AC-08); the API answers them
// only to an Org Admin of the root.
export function useSettings() {
  return useQuery({
    queryKey: adminKeys.settings,
    queryFn: async () => unwrap(await api.GET('/settings')),
  });
}

// unitPath is unit id and the units above it, from the root down, as units
// holds them; empty for a unit it does not hold.
export function unitPath(units: Unit[], id: string): Unit[] {
  const byId = new Map(units.map((u) => [u.id, u]));
  const path: Unit[] = [];
  for (let u = byId.get(id); u !== undefined; u = u.parentId ? byId.get(u.parentId) : undefined) {
    path.unshift(u);
    if (path.length > units.length) {
      break; // a cycle, which the API never answers
    }
  }
  return path;
}
