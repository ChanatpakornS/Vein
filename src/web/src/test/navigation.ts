import { vi } from 'vitest';

// The tests' stand-in for next/navigation, which works only inside a Next
// app: a location that router.push and router.replace move, and that
// usePathname and useSearchParams read.
let current = new URL('http://localhost/');

// goTo moves the location to path, such as '/link-line?result=linked'.
export function goTo(path: string): void {
  current = new URL(path, 'http://localhost');
}

// location is where the app is now, or went last: path and query.
export function location(): string {
  return current.pathname + current.search;
}

const router = {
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
  usePathname: () => current.pathname,
  useSearchParams: () => new URLSearchParams(current.search),
};
