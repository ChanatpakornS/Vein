'use client';

import type { ShiftType } from '@/lib/api/types';

// ShiftBadge shows a shift's type by its colour and code, such as a yellow
// ช. The colour is an SVG fill, which the CSP allows where a style would
// not be; it is decoration, so screen readers read the code alone. A type
// the app does not know yet shows as ?.
export function ShiftBadge({ type }: { type: ShiftType | undefined }) {
  return (
    <span className="inline-flex items-center gap-1 font-medium">
      {type && (
        <svg width="10" height="10" aria-hidden="true" className="shrink-0">
          <rect width="10" height="10" rx="2" fill={type.colour} />
        </svg>
      )}
      {type?.code ?? '?'}
    </span>
  );
}
