import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback } from 'react';

// RosterParams are the roster screen's unit ID and month, YYYY-MM, as the
// URL holds them; each is '' when the URL leaves it out.
export type RosterParams = { unit: string; month: string };

// useRosterParams reads the roster screen's unit and month from the query
// string (/roster?unit=…&month=…) and returns a setter that writes the
// given ones back, keeping the rest. The setter replaces the URL rather
// than adding to the history, so Back leaves the roster instead of walking
// its months. It reads useSearchParams, so the page renders it inside a
// Suspense boundary. It is the screen's one tie to the URL, which a URL
// state library may take over later.
export function useRosterParams(): [RosterParams, (change: Partial<RosterParams>) => void] {
  const search = useSearchParams();
  const path = usePathname();
  const router = useRouter();
  const set = useCallback(
    (change: Partial<RosterParams>) => {
      const next = new URLSearchParams(search);
      for (const [name, value] of Object.entries(change)) {
        if (value) {
          next.set(name, value);
        } else {
          next.delete(name);
        }
      }
      const query = next.toString();
      router.replace(query ? `${path}?${query}` : path, { scroll: false });
    },
    [search, path, router],
  );
  return [{ unit: search.get('unit') ?? '', month: search.get('month') ?? '' }, set];
}
