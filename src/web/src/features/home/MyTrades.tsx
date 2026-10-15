'use client';

import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '@/lib/api/reference';
import type { ShiftType, Unit } from '@/lib/api/types';
import { useMyTrades } from './api';
import type { MyTrades as Trades } from '@/lib/api/types';
import type { Vein } from '@/lib/api/types';
import { isTimeZone } from '@/lib/i18n/format';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Card, cardList } from '@/components/ui/Card';
import { VeinRow } from '@/components/ui/VeinRow';

type Named = { units: Unit[]; types: ShiftType[]; zone: string };

// MyTrades is the dashboard's trades (AC-18): first what needs the
// person's action, their offered shifts with requests waiting for them to
// pick one (AC-29); then their trades, their other offered shifts and
// their requests, each with where it stands. Every row leads to its shift.
// Each part says loading while it waits, why when the trades cannot be
// loaded or their time zone cannot be read, and so when it has nothing.
export function MyTrades() {
  const { t } = useTranslation();
  const trades = useMyTrades();
  const units = useUnits();
  const types = useShiftTypes();
  const error = trades.error ?? units.error ?? types.error;
  const data = trades.data;
  // A zone the browser cannot read would throw while formatting the rows.
  const badZone = data !== undefined && !isTimeZone(data.timeZone);
  const named: Named | null =
    data && !badZone && units.data && types.data
      ? { units: units.data, types: types.data, zone: data.timeZone }
      : null;
  const loading = !error && !badZone && !named;
  const action = data?.listings.filter(needsPick) ?? [];
  const waiting = data?.listings.filter((l) => !needsPick(l)) ?? [];
  const requests = data?.requests ?? [];
  const state = (
    <>
      {badZone && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone: data.timeZone })}
        </p>
      )}
      {loading && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      <ErrorMessage error={error} />
    </>
  );
  return (
    <>
      <Card title={t('home.action')}>
        {state}
        {named && action.length === 0 && (
          <p className="text-muted-foreground">{t('home.actionNone')}</p>
        )}
        {named && action.length > 0 && (
          <ul className={cardList}>
            {action.map((l) => (
              <li key={l.listing.id}>
                <Row vein={l.shift} named={named} />
                <p className={`${note} font-medium text-primary`}>
                  {t('home.pick', { count: l.requests })}
                </p>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Card title={t('home.trades')}>
        {state}
        {named && waiting.length + requests.length === 0 && (
          <p className="text-muted-foreground">{t('home.tradesNone')}</p>
        )}
        {named && waiting.length + requests.length > 0 && (
          <ul className={cardList}>
            {waiting.map((l) => (
              <li key={l.listing.id}>
                <Row vein={l.shift} named={named} />
                <p className={note}>
                  {l.listing.state === 'pending'
                    ? t('home.listing.pending')
                    : t('home.listing.open')}
                </p>
              </li>
            ))}
            {requests.map((r) => (
              <li key={r.request.id}>
                <Row vein={r.shift} named={named} />
                <p className={note}>
                  {r.request.state === 'picked'
                    ? t('home.request.picked')
                    : t('home.request.active')}
                </p>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </>
  );
}

// note is where a trade stands, under its shift's row.
const note = '-mt-2 px-4 pb-3 text-sm';

// needsPick reports whether a listing waits on its holder: it is open and
// has requests to pick from.
function needsPick(l: Trades['listings'][number]): boolean {
  return l.listing.state === 'open' && l.requests > 0;
}

// Row is one trade's shift, with its date, leading to the shift.
function Row({ vein, named }: { vein: Vein; named: Named }) {
  return (
    <VeinRow
      vein={vein}
      zone={named.zone}
      unit={named.units.find((u) => u.id === vein.unitId)}
      type={named.types.find((st) => st.id === vein.shiftTypeId)}
      withDate
    />
  );
}
