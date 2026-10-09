import { useQuery } from '@tanstack/react-query';
import type { Unit } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type Vein = components['schemas']['Vein'];
export type VeinDetail = components['schemas']['VeinDetail'];
export type VeinEvent = components['schemas']['VeinEvent'];
export type VeinChange = components['schemas']['VeinChange'];

// veinKeys are the query keys of the listing views' data (Plan 5).
export const veinKeys = {
  all: ['veins'] as const,
  detail: (id: string) => ['veins', 'detail', id] as const,
};

// idPattern is the form of an ID the API gives: a UUID.
const idPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// isID reports whether s can name a shift, so that a link with no ID, or a
// mangled one, asks the API nothing.
export function isID(s: string): boolean {
  return idPattern.test(s);
}

// useVein is one shift with its history (AC-21). It names staff, so the
// cache drops it as soon as no screen shows it (gcTime 0).
export function useVein(id: string) {
  return useQuery({
    queryKey: veinKeys.detail(id),
    queryFn: async () => unwrap(await api.GET('/shifts/{id}', { params: { path: { id } } })),
    enabled: isID(id),
    gcTime: 0,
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

// veinLink is the page of one shift.
export function veinLink(id: string): string {
  return `/shifts/detail?${new URLSearchParams({ id }).toString()}`;
}
