import { Suspense, type ReactNode } from 'react';
import { SessionGate } from '../../src/components/SessionGate';

// The pages in (member) are for a signed-in person who has set a password;
// the group adds nothing to their paths. SessionGate reads the query string,
// which a static export knows only in the browser, so it renders inside a
// Suspense boundary.
export default function MemberLayout({ children }: { children: ReactNode }) {
  return (
    <Suspense>
      <SessionGate>{children}</SessionGate>
    </Suspense>
  );
}
