import { useQuery } from '@tanstack/react-query';
import { isDate } from '@/lib/i18n/format';
import { api, unwrap } from './client';
import { veinKeys } from './keys';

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
