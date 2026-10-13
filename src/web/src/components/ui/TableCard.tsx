import type { ReactNode } from 'react';
import { Card } from './Card';

// The look of a table inside a TableCard: tableClass for the table itself,
// thClass for a column's heading, tdClass for a cell, each row under a line.
export const tableClass = 'w-full min-w-xl border-collapse text-left';
export const thClass = 'bg-muted px-4 py-2 text-left text-sm font-medium text-muted-foreground';
export const tdClass = 'border-t border-border px-4 py-3 align-top';

// TableCard holds a wide table in a card, the one place on a phone that
// scrolls sideways: the table keeps a readable width (min-w-xl) and the
// region scrolls, keyboard included, while the page does not. It is
// relative, so screen-reader-only text inside stays inside it. label names
// the region, as the table's caption or heading would.
export function TableCard({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Card flush>
      <div role="region" aria-label={label} tabIndex={0} className="relative overflow-x-auto">
        {children}
      </div>
    </Card>
  );
}
