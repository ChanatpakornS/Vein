'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '@/lib/api/reference';
import { useOrg } from '@/lib/api/queries';
import { requestable, useOpenShifts } from '@/lib/api/trades';
import { dayLink } from '@/lib/api/veins';
import { addDays, isTimeZone, todayAt } from '@/lib/i18n/format';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Card, cardList } from '@/components/ui/Card';
import { VeinRow } from '@/components/ui/VeinRow';

// soonest is how many open shifts the dashboard shows (AC-18).
const soonest = 5;

// OpenSoon is the dashboard's five soonest open shifts the person can
// request (AC-18), from today to six weeks on in the organisation's time
// zone, the longest range Open for me answers, each leading to the shift;
// and a link to today's Open for me. It says loading while it waits, also
// for the organisation's zone, why when anything cannot be loaded, and so
// when a time zone cannot be read.
export function OpenSoon() {
  const { t } = useTranslation();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const today = todayAt(new Date(), zone);
  const open = useOpenShifts(today, today ? addDays(today, 41) : '');
  const units = useUnits();
  const types = useShiftTypes();
  // With an organisation zone the browser cannot read there is no today to
  // count from; with an answer in one, the rows cannot be formatted.
  const badZone =
    (org.data !== undefined && today === '') ||
    (open.data !== undefined && !isTimeZone(open.data.timeZone));
  const shownZone = open.data?.timeZone ?? zone;
  const error = org.error ?? open.error ?? units.error ?? types.error;
  const ready = !badZone && open.data && units.data && types.data;
  const loading = !error && !badZone && !ready;
  const list = requestable(open.data?.shifts).slice(0, soonest);
  return (
    <Card
      title={t('home.open')}
      action={
        today && (
          <Link href={dayLink(today, 'open')} className="font-medium text-primary underline">
            {t('home.openAll')}
          </Link>
        )
      }
    >
      {badZone && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone: shownZone })}
        </p>
      )}
      {loading && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      <ErrorMessage error={error} />
      {ready && list.length === 0 && <p className="text-muted-foreground">{t('home.openNone')}</p>}
      {ready && list.length > 0 && (
        <ul className={cardList}>
          {list.map((o) => (
            <li key={o.shift.id}>
              <VeinRow
                vein={o.shift}
                zone={open.data.timeZone}
                unit={units.data.find((u) => u.id === o.shift.unitId)}
                type={types.data.find((st) => st.id === o.shift.shiftTypeId)}
                withDate
              />
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
