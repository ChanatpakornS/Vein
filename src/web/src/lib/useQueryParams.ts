import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback } from 'react';

// useQueryParams reads the named parameters of the page's query string,
// each '' when the URL leaves it out, and returns a setter that writes the
// given ones back, keeping the rest; an empty value removes its parameter.
// The setter replaces the URL rather than adding to the history, so Back
// leaves the page rather than walking its days or months. It reads
// useSearchParams, so the page renders it inside a Suspense boundary.
export function useQueryParams<K extends string>(
  names: readonly K[],
): [Record<K, string>, (change: Partial<Record<K, string>>) => void] {
  const search = useSearchParams();
  const path = usePathname();
  const router = useRouter();
  const set = useCallback(
    (change: Partial<Record<K, string>>) => {
      const next = new URLSearchParams(search);
      for (const [name, value] of Object.entries<string | undefined>(change)) {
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
  const values = Object.fromEntries(names.map((n) => [n, search.get(n) ?? ''])) as Record<
    K,
    string
  >;
  return [values, set];
}
