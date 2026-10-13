import Link from 'next/link';
import type { ReactNode } from 'react';

// MenuLink is a place to go, as a whole tappable row: a label, an optional
// line under it, and a chevron. Use it for navigation between screens;
// a link inside a sentence stays an underlined text link. The chevron is
// decoration, so screen readers read the label alone.
export function MenuLink({
  href,
  children,
  description,
}: {
  href: string;
  children: ReactNode;
  description?: ReactNode;
}) {
  return (
    <Link
      href={href}
      className="flex min-h-14 items-center justify-between gap-3 rounded-card border border-border bg-surface px-4 py-3 shadow-card transition-colors hover:border-primary hover:bg-accent"
    >
      <span className="flex min-w-0 flex-col">
        <span className="font-medium">{children}</span>
        {description && <span className="text-sm text-muted-foreground">{description}</span>}
      </span>
      <Chevron />
    </Link>
  );
}

// Chevron points right, at where a row leads. className places it.
export function Chevron({ className = '' }: { className?: string }) {
  return (
    <svg
      width="20"
      height="20"
      viewBox="0 0 20 20"
      aria-hidden="true"
      className={`shrink-0 text-muted-foreground ${className}`.trim()}
    >
      <path
        d="M7.5 4.5 13 10l-5.5 5.5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.75"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
