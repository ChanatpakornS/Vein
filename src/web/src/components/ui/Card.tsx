import { useId } from 'react';
import type { ReactNode } from 'react';

// cardList is a list that runs to a card's edges, under its title: rows
// separated by dividers, each row padding itself (px-4), as VeinRow does.
// It is the card's last child.
export const cardList = '-mx-4 -mb-4 flex flex-col divide-y divide-border border-t border-border';

// Card groups one topic of a screen on a raised surface. With title it is a
// <section> its heading names; without, a plain box. Cards never nest: put
// rows inside one with dividers instead. className is for layout only.
export function Card({
  title,
  action,
  children,
  className = '',
}: {
  title?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  const titleId = useId();
  const box = `flex flex-col gap-3 rounded-card border border-border bg-surface p-4 shadow-card ${className}`;
  if (title === undefined) {
    return <div className={box.trim()}>{children}</div>;
  }
  return (
    <section aria-labelledby={titleId} className={box.trim()}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h2 id={titleId} className="text-lg font-semibold">
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}
