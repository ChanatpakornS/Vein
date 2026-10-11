import Link from 'next/link';
import type { ReactNode } from 'react';

// BackLink leads back up, to the screen this one was reached from, above a
// screen's title: a chevron pointing left and the place's name. It is a
// 44 px tap target, though it reads as a text link.
export function BackLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      className="-ml-1 inline-flex min-h-11 items-center gap-1 self-start pr-2 font-medium text-primary hover:underline"
    >
      <svg width="20" height="20" viewBox="0 0 20 20" aria-hidden="true" className="shrink-0">
        <path
          d="M12.5 4.5 7 10l5.5 5.5"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.75"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
      {children}
    </Link>
  );
}
