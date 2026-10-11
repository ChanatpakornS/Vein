'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useOrg } from '../api/queries';
import { requestable, useOpenShifts } from '../api/trades';
import { dayLink } from '../api/veins';
import { addDays, todayAt } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { VeinRow } from './VeinRow';

// soonest is how many open shifts the dashboard shows (AC-18).
const soonest = 5;

// OpenSoon is the dashboard's five soonest open shifts the person can
// request (AC-18), from today to six weeks on in the organisation's time
// zone, the longest range Open for me answers, each leading to the shift;
// and a link to today's Open for me. It waits for the organisation's zone;
// the frame says so when the organisation cannot be loaded.
export function OpenSoon() {
  const { t } = useTranslation();
  const titleId = useId();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const today = todayAt(new Date(), zone);
  const open = useOpenShifts(today, today ? addDays(today, 41) : '');
  const units = useUnits();
  const types = useShiftTypes();
  const error = open.error ?? units.error ?? types.error;
  const ready = open.data && units.data && types.data;
  const loading = !error && today !== '' && !ready;
  const list = requestable(open.data?.shifts).slice(0, soonest);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="font-semibold">
        {t('home.open')}
      </h2>
      {loading && <p role="status">{t('app.loading')}</p>}
      <ErrorMessage error={error} />
      {ready && list.length === 0 && <p>{t('home.openNone')}</p>}
      {ready && list.length > 0 && (
        <ul className="flex flex-col divide-y">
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
      {today && (
        <Link href={dayLink(today, 'open')} className="self-start underline">
          {t('home.openAll')}
        </Link>
      )}
    </section>
  );
}
