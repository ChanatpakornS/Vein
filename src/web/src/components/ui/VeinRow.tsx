'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import type { ShiftType, Unit } from '@/lib/api/types';
import { veinLink } from '@/lib/api/veins';
import type { Vein } from '@/lib/api/types';
import { formatDate } from '@/lib/i18n/format';
import { ShiftBadge } from './ShiftBadge';
import { ShiftTimes } from './ShiftTimes';
import { Chevron } from './MenuLink';

// VeinRow is one shift of a list, a link to the shift (AC-20): its type
// and times in the organisation's zone, its status and the on-top amount
// its listing offers, and its unit and holder, or Vacancy; with withDate, its date first, in the reader's
// language (AC-11). It wraps rather than overflow a 360 px screen (AC-12).
export function VeinRow({
  vein,
  zone,
  unit,
  type,
  withDate = false,
}: {
  vein: Vein;
  zone: string;
  unit: Unit | undefined;
  type: ShiftType | undefined;
  withDate?: boolean;
}) {
  const { t, i18n } = useTranslation();
  return (
    <Link
      href={veinLink(vein.id)}
      className="relative flex flex-col gap-1 py-3 pr-11 pl-4 transition-colors hover:bg-muted"
    >
      {withDate && <span className="font-medium">{formatDate(vein.date, i18n.language)}</span>}
      <span className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <span className="flex items-center gap-2 tabular-nums">
          <ShiftBadge type={type} />
          <ShiftTimes shift={vein} zone={zone} />
        </span>
        <span className="rounded-full bg-muted px-2.5 text-sm text-muted-foreground">
          {t(`vein.statuses.${vein.status}`)}
          {vein.listing?.onTop !== undefined &&
            ` · ${t('veins.onTop', { amount: t('trade.baht', { amount: vein.listing.onTop }) })}`}
        </span>
      </span>
      <span className="text-sm text-muted-foreground">
        {t('veins.where', {
          unit: unit?.name ?? '',
          holder: vein.holder?.name ?? t('vein.vacancy'),
        })}
      </span>
      <Chevron className="absolute top-1/2 right-4 -translate-y-1/2" />
    </Link>
  );
}
