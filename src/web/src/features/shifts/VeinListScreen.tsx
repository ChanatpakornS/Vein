'use client';

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import type { ShiftType, Unit } from '@/lib/api/types';
import { useOrg } from '@/lib/api/queries';
import { useOpenShifts } from '@/lib/api/trades';
import type { OpenShift } from '@/lib/api/types';
import { useMyShifts, type VeinTab } from '@/lib/api/veins';
import { useUnitShifts } from './api';
import type { Veins } from '@/lib/api/types';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { RuleReport } from '@/components/ui/RuleReport';
import { VeinRow } from '@/components/ui/VeinRow';
import { BackLink } from '@/components/ui/BackLink';
import { buttonClass } from '@/components/ui/Button';
import { addDays, formatLongDate, isDate, isTimeZone, todayAt } from '@/lib/i18n/format';
import { useQueryParams } from '@/lib/useQueryParams';

const tabs: readonly VeinTab[] = ['mine', 'open', 'unit'];

// VeinListScreen is the vein list of one day (AC-20): /shifts?date=…&tab=…,
// by default today in the organisation's time zone and the person's own
// shifts. Its tabs are Mine, Open for me and My unit's roster. Each row
// shows the shift's type, times, unit, holder or Vacancy, status and
// on-top amount, and opens the shift; in Open for me each also shows the
// person's results, greyed when they cannot request it (AC-25), or that
// they have requested it. The day and the tab live in
// the URL; moving through days replaces it, so Back leaves the list. It
// fits a 360 px screen (AC-12).
export function VeinListScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const [params, setParams] = useQueryParams(['date', 'tab']);
  const zone = org.data?.timeZone ?? '';
  const date = isDate(params.date) ? params.date : org.data ? todayAt(new Date(), zone) : '';
  const tab: VeinTab = params.tab === 'unit' || params.tab === 'open' ? params.tab : 'mine';
  const mine = useMyShifts(tab === 'mine' ? date : '', tab === 'mine' ? date : '');
  const unit = useUnitShifts(date, tab === 'unit');
  const open = useOpenShifts(date, date, tab === 'open');
  const listed = tab === 'mine' ? mine : unit;
  const shown = tab === 'open' ? open : listed;
  const units = useUnits();
  const types = useShiftTypes();
  const ids = { tabs: useId(), panel: useId() };
  // With no day in the URL and an organisation zone the browser cannot
  // read, there is no today to show: say so rather than a blank page.
  const badZone = org.data !== undefined && date === '';
  const error = org.error ?? shown.error ?? units.error ?? types.error;
  const loading =
    !error && !badZone && (org.isPending || shown.isLoading || units.isPending || types.isPending);
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col">
        <BackLink href="/">{t('veins.home')}</BackLink>
        <h1 className="text-2xl font-semibold">{t('veins.title')}</h1>
      </div>
      {date && (
        // On a phone the heading sits on the left and the two buttons stack on
        // the right, so each label stays whole on one line at 320 px, in
        // English too; from sm up they share one row (AC-12).
        <nav
          aria-label={t('veins.days')}
          className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
        >
          <button
            type="button"
            disabled={!isDate(addDays(date, -1))}
            className={buttonClass(
              'outline',
              'col-start-2 row-start-1 whitespace-nowrap sm:col-start-1',
              'tight',
            )}
            onClick={() => {
              setParams({ date: addDays(date, -1) });
            }}
          >
            {t('veins.previous')}
          </button>
          <h2 className="col-start-1 row-span-2 row-start-1 text-lg font-semibold sm:col-start-2 sm:row-span-1 sm:text-center">
            {formatLongDate(date, i18n.language)}
          </h2>
          <button
            type="button"
            disabled={!isDate(addDays(date, 1))}
            className={buttonClass(
              'outline',
              'col-start-2 row-start-2 whitespace-nowrap sm:col-start-3 sm:row-start-1',
              'tight',
            )}
            onClick={() => {
              setParams({ date: addDays(date, 1) });
            }}
          >
            {t('veins.next')}
          </button>
        </nav>
      )}
      <div
        role="tablist"
        aria-label={t('veins.tabs')}
        className="flex gap-2 border-b border-border"
      >
        {tabs.map((name) => (
          <button
            key={name}
            type="button"
            role="tab"
            id={`${ids.tabs}-${name}`}
            aria-selected={tab === name}
            aria-controls={ids.panel}
            className="-mb-px min-h-11 border-b-2 border-transparent px-3 py-2 text-muted-foreground aria-selected:border-primary aria-selected:font-semibold aria-selected:text-foreground"
            onClick={() => {
              setParams({ tab: name === 'mine' ? '' : name });
            }}
          >
            {t(`veins.tab.${name}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={ids.panel} aria-labelledby={`${ids.tabs}-${tab}`}>
        {loading && <p>{t('app.loading')}</p>}
        {badZone && (
          <p role="alert" className="font-medium text-danger">
            {t('roster.badZone', { zone })}
          </p>
        )}
        <ErrorMessage error={error} />
        {tab === 'open' && open.data && units.data && types.data && (
          <OpenRows
            open={open.data.shifts}
            zone={open.data.timeZone}
            units={units.data}
            types={types.data}
          />
        )}
        {tab !== 'open' && listed.data && units.data && types.data && (
          <VeinRows
            veins={listed.data}
            units={units.data}
            types={types.data}
            empty={t(`veins.none.${tab}`)}
          />
        )}
      </div>
    </section>
  );
}

// VeinRows lists a day's shifts, each a link to the shift, or says there
// are none. A zone the browser cannot read is said rather than failed on.
function VeinRows({
  veins,
  units,
  types,
  empty,
}: {
  veins: Veins;
  units: Unit[];
  types: ShiftType[];
  empty: string;
}) {
  const { t } = useTranslation();
  if (!isTimeZone(veins.timeZone)) {
    return (
      <p role="alert" className="font-medium text-danger">
        {t('roster.badZone', { zone: veins.timeZone })}
      </p>
    );
  }
  if (veins.shifts.length === 0) {
    return <p>{empty}</p>;
  }
  return (
    <ul className="flex flex-col divide-y divide-border overflow-hidden rounded-card border border-border bg-surface shadow-card">
      {veins.shifts.map((v) => (
        <li key={v.id}>
          <VeinRow
            vein={v}
            zone={veins.timeZone}
            unit={units.find((u) => u.id === v.unitId)}
            type={types.find((st) => st.id === v.shiftTypeId)}
          />
        </li>
      ))}
    </ul>
  );
}

// OpenRows lists a day's open shifts for the person, each a link to the
// shift with their results, once the tracks that name the results' ranks
// are in; one they cannot request is greyed (AC-25), and says so when no
// failing check explains it, such as for a person who does not trade,
// whose report is empty. One they have requested says so instead.
function OpenRows({
  open,
  zone,
  units,
  types,
}: {
  open: OpenShift[];
  zone: string;
  units: Unit[];
  types: ShiftType[];
}) {
  const { t } = useTranslation();
  const tracks = useTracks();
  if (!isTimeZone(zone)) {
    return (
      <p role="alert" className="font-medium text-danger">
        {t('roster.badZone', { zone })}
      </p>
    );
  }
  if (open.length === 0) {
    return <p>{t('veins.none.open')}</p>;
  }
  if (!tracks.data) {
    return tracks.error ? (
      <ErrorMessage error={tracks.error} />
    ) : (
      <p role="status">{t('app.loading')}</p>
    );
  }
  return (
    <ul className="flex flex-col divide-y divide-border overflow-hidden rounded-card border border-border bg-surface shadow-card">
      {open.map((o) => (
        <li key={o.shift.id} className={o.canRequest ? '' : 'text-muted-foreground'}>
          <VeinRow
            vein={o.shift}
            zone={zone}
            unit={units.find((u) => u.id === o.shift.unitId)}
            type={types.find((st) => st.id === o.shift.shiftTypeId)}
          />
          {o.requested ? (
            <p className="-mt-2 px-4 pb-3 text-sm font-medium text-primary">
              {t('veins.requested')}
            </p>
          ) : (
            <div className="-mt-2 flex flex-col gap-1 px-4 pb-3 text-sm">
              {o.report.results.length > 0 && (
                <RuleReport
                  report={o.report}
                  names={{ units, tracks: tracks.data, trackId: o.shift.trackId }}
                />
              )}
              {!o.canRequest && o.report.outcome !== 'block' && <p>{t('trade.cannotRequest')}</p>}
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}
