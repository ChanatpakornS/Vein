import type { ReactNode } from 'react';
import { BackLink } from './BackLink';

// Screen is a screen's frame: an optional way back up, its title as the
// h1, and its content, a column of cards and lines. back names where it
// leads, as BackLink does.
export function Screen({
  back,
  title,
  children,
}: {
  back?: { href: string; label: string };
  title: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-5">
      <div className="flex flex-col">
        {back && <BackLink href={back.href}>{back.label}</BackLink>}
        <h1 className="text-2xl font-semibold">{title}</h1>
      </div>
      {children}
    </section>
  );
}
