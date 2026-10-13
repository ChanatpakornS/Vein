import { useId } from 'react';
import type { ReactNode } from 'react';

// cardClass is a card's look, for an element that must stay itself, such
// as a <form> whose heading tests and screen readers find inside it; give
// its heading cardTitleClass. Card is the same box with its heading built
// in.
export const cardClass =
  'flex flex-col gap-3 rounded-card border border-border bg-surface p-4 shadow-card';
export const cardTitleClass = 'text-lg font-semibold';

// cardList is a list that runs to a card's edges, under its title: rows
// separated by dividers, each row padding itself (px-4), as VeinRow does.
// It is the card's last child.
export const cardList = '-mx-4 -mb-4 flex flex-col divide-y divide-border border-t border-border';

// Card groups one topic of a screen on a raised surface. With title it is a
// <section> its heading names; without, a plain box. Cards never nest: put
// rows inside one with dividers instead. flush drops the padding, for a
// grid or table that draws its own lines to the card's edges, such as the
// calendar's month. className is for layout only.
export function Card({
  title,
  action,
  flush = false,
  children,
  className = '',
}: {
  title?: ReactNode;
  action?: ReactNode;
  flush?: boolean;
  children: ReactNode;
  className?: string;
}) {
  const titleId = useId();
  const box = flush
    ? `flex flex-col overflow-hidden rounded-card border border-border bg-surface shadow-card ${className}`
    : `${cardClass} ${className}`;
  if (title === undefined) {
    return <div className={box.trim()}>{children}</div>;
  }
  return (
    <section aria-labelledby={titleId} className={box.trim()}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h2 id={titleId} className={cardTitleClass}>
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}
