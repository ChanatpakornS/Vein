import type { Session } from './client';
import type { Permission } from './types';

// holds reports whether the session's person holds permission at some
// unit, which decides what the app offers them; the API decides what they
// may do.
export function holds(session: Session | null | undefined, permission: Permission): boolean {
  return session?.grants.some((g) => g.permissions.includes(permission)) ?? false;
}

// holdsAt reports whether the session's person holds permission at the
// unit whose path from the root is path: a grant at a unit holds for its
// whole subtree, and IDs compare regardless of case, as the API's do.
export function holdsAt(
  session: Session | null | undefined,
  permission: Permission,
  path: readonly { id: string }[],
): boolean {
  const ids = new Set(path.map((u) => u.id.toLowerCase()));
  return (
    session?.grants.some(
      (g) => g.permissions.includes(permission) && ids.has(g.unitId.toLowerCase()),
    ) ?? false
  );
}
