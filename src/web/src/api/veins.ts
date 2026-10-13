import { useQuery } from '@tanstack/react-query';
import { isDate } from '../i18n/format';
import type { Unit } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type Vein = components['schemas']['Vein'];
export type Veins = components['schemas']['Veins'];
export type VeinDetail = components['schemas']['VeinDetail'];
export type VeinEvent = components['schemas']['VeinEvent'];
export type VeinChange = components['schemas']['VeinChange'];

// veinKeys are the query keys of the listing views' data (Plan 5).
export const veinKeys = {
  all: ['veins'] as const,
  mine: (from: string, to: string) => ['veins', 'mine', from, to] as const,
  unit: (date: string) => ['veins', 'unit', date] as const,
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

// useMyShifts is the person's own shifts in published rosters dated from
// from to to, YYYY-MM-DD, inclusive, at most six weeks (AC-18, AC-19); it
// waits for both.
export function useMyShifts(from: string, to: string) {
  return useQuery({
    queryKey: veinKeys.mine(from, to),
    queryFn: async () => unwrap(await api.GET('/my-shifts', { params: { query: { from, to } } })),
    enabled: isDate(from) && isDate(to),
  });
}

// useUnitShifts is the shifts of the person's units on date, YYYY-MM-DD, in
// published rosters (AC-20). They name staff, so the cache drops them as
// soon as no screen shows them (gcTime 0).
export function useUnitShifts(date: string, enabled = true) {
  return useQuery({
    queryKey: veinKeys.unit(date),
    queryFn: async () => unwrap(await api.GET('/unit-shifts', { params: { query: { date } } })),
    enabled: enabled && isDate(date),
    gcTime: 0,
  });
}

// VeinTab is a tab of the vein list: the person's own shifts, the open
// shifts they may see, or their units' roster for the day (AC-20).
export type VeinTab = 'mine' | 'open' | 'unit';

// dayLink is the vein list of date, YYYY-MM-DD, at tab, by default the
// person's own shifts.
export function dayLink(date: string, tab: VeinTab = 'mine'): string {
  const query = new URLSearchParams({ date });
  if (tab !== 'mine') {
    query.set('tab', tab);
  }
  return `/shifts?${query.toString()}`;
}
