import type { ReactNode } from 'react';
import { SessionGate } from '../../src/components/SessionGate';

// The pages in (member) are for a signed-in person who has set a password;
// the group adds nothing to their paths.
export default function MemberLayout({ children }: { children: ReactNode }) {
  return <SessionGate>{children}</SessionGate>;
}
