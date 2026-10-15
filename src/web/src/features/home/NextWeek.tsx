'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '@/lib/api/reference';
import { useOrg } from '@/lib/api/queries';
import { useMyShifts } from '@/lib/api/veins';
import { addDays, todayAt } from '@/lib/i18n/format';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Card, cardList } from '@/components/ui/Card';
import { VeinRow } from '@/components/ui/VeinRow';

// NextWeek lists the person's own shifts of the next seven days, today
// included, in the organisation's time zone, each leading to the shift
// (AC-18), and leads to their calendar. From Stage 2 the dashboard adds
// trades, actions, open shifts and approvals beside it (Plan 8).
export function NextWeek() {
  const { t } = useTranslation();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const today = todayAt(new Date(), zone);
  const shifts = useMyShifts(today, today ? addDays(today, 6) : '');
  const units = useUnits();
  const types = useShiftTypes();
  // With an organisation zone the browser cannot read, there is no today to
  // count from: say so rather than an empty section.
  const badZone = org.data !== undefined && today === '';
  const error = org.error ?? shifts.error ?? units.error ?? types.error;
  const ready = shifts.data && units.data && types.data;
  const loading = !error && today !== '' && !ready;
  const list = shifts.data?.shifts ?? [];
  return (
    <Card
      title={t('home.nextWeek')}
      action={
        <Link href="/calendar" className="font-medium text-primary underline">
          {t('home.calendar')}
        </Link>
      }
    >
      {badZone && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {loading && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={error} />
      {ready && list.length === 0 && (
        <p className="text-muted-foreground">{t('home.nextWeekNone')}</p>
      )}
      {units.data && types.data && list.length > 0 && (
        <ul className={cardList}>
          {list.map((v) => (
            <li key={v.id}>
              <VeinRow
                vein={v}
                zone={zone}
                unit={units.data.find((u) => u.id === v.unitId)}
                type={types.data.find((st) => st.id === v.shiftTypeId)}
                withDate
              />
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
