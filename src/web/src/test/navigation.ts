import { useMemo, useSyncExternalStore } from 'react';
import { vi } from 'vitest';

// The tests' stand-in for next/navigation, which works only inside a Next
// app: a location that router.push and router.replace move, and that
// usePathname and useSearchParams read. As in Next, a change of the query
// string alone renders the page's readers of the location again. A move to
// another path does not: Next would mount another page there, which a test's
// one rendered screen cannot show.
let current = new URL('http://localhost/');
const listeners = new Set<() => void>();

// goTo moves the location to path, such as '/link-line?result=linked'.
export function goTo(path: string): void {
  const next = new URL(path, 'http://localhost');
  const samePage = next.pathname === current.pathname;
  current = next;
  if (!samePage) {
    return;
  }
  for (const listener of listeners) {
    listener();
  }
}

// location is where the app is now, or went last: path and query.
export function location(): string {
  return current.pathname + current.search;
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// router is the stand-in's router; a test may check how the app moved.
export const router = {
  push: vi.fn(goTo),
  replace: vi.fn(goTo),
  back: vi.fn(),
  forward: vi.fn(),
  refresh: vi.fn(),
  prefetch: vi.fn(),
};

export function resetNavigation(): void {
  goTo('/');
  for (const f of Object.values(router)) {
    f.mockClear();
  }
}

export const nextNavigation = {
  useRouter: () => router,
  usePathname: () =>
    useSyncExternalStore(
      subscribe,
      () => current.pathname,
      () => current.pathname,
    ),
  useSearchParams: () => {
    const search = useSyncExternalStore(
      subscribe,
      () => current.search,
      () => current.search,
    );
    return useMemo(() => new URLSearchParams(search), [search]);
  },
};
