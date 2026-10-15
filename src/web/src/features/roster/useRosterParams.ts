import { rosterParams } from '@/lib/api/veins';
import { useQueryParams } from '@/lib/useQueryParams';

// RosterParams are the roster screen's unit ID and month, YYYY-MM, as the
// URL holds them; each is '' when the URL leaves it out.
export type RosterParams = { unit: string; month: string };

// useRosterParams reads the roster screen's unit and month from the query
// string (/roster?unit=…&month=…) and returns a setter that writes the
// given ones back, keeping the rest, through useQueryParams: it replaces
// the URL, so Back leaves the roster instead of walking its months, and
// the page renders it inside a Suspense boundary.
export function useRosterParams(): [RosterParams, (change: Partial<RosterParams>) => void] {
  return useQueryParams(rosterParams);
}
