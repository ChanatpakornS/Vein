'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits, type ShiftType, type Unit } from '../api/admin';
import { useOrg } from '../api/queries';
import { useMyShifts, useUnitShifts, type VeinTab, type Veins } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { VeinRow } from '../components/VeinRow';
import { addDays, formatLongDate, isDate, isTimeZone, todayAt } from '../i18n/format';
import { useQueryParams } from './useQueryParams';

const tabs: readonly VeinTab[] = ['mine', 'unit'];

// VeinListScreen is the vein list of one day (AC-20): /shifts?date=…&tab=…,
// by default today in the organisation's time zone and the person's own
// shifts. Its tabs are Mine and My unit's roster; Open for me comes with
// trading (Plan 8). Each row shows the shift's type, times, unit, holder or
// Vacancy, and status, and opens the shift. The day and the tab live in
// the URL; moving through days replaces it, so Back leaves the list. It
// fits a 360 px screen (AC-12).
export function VeinListScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const [params, setParams] = useQueryParams(['date', 'tab']);
  const zone = org.data?.timeZone ?? '';
  const date = isDate(params.date) ? params.date : org.data ? todayAt(new Date(), zone) : '';
  const tab: VeinTab = params.tab === 'unit' ? 'unit' : 'mine';
  const mine = useMyShifts(tab === 'mine' ? date : '', tab === 'mine' ? date : '');
  const unit = useUnitShifts(date, tab === 'unit');
  const shown = tab === 'mine' ? mine : unit;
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
      <Link href="/" className="self-start underline">
        {t('veins.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('veins.title')}</h1>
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
            className="col-start-2 row-start-1 rounded border border-slate-400 px-3 py-1 whitespace-nowrap disabled:opacity-50 sm:col-start-1"
            onClick={() => {
              setParams({ date: addDays(date, -1) });
            }}
          >
            {t('veins.previous')}
          </button>
          <h2 className="col-start-1 row-span-2 row-start-1 font-semibold sm:col-start-2 sm:row-span-1 sm:text-center">
            {formatLongDate(date, i18n.language)}
          </h2>
          <button
            type="button"
            disabled={!isDate(addDays(date, 1))}
            className="col-start-2 row-start-2 rounded border border-slate-400 px-3 py-1 whitespace-nowrap disabled:opacity-50 sm:col-start-3 sm:row-start-1"
            onClick={() => {
              setParams({ date: addDays(date, 1) });
            }}
          >
            {t('veins.next')}
          </button>
        </nav>
      )}
      <div role="tablist" aria-label={t('veins.tabs')} className="flex gap-2 border-b">
        {tabs.map((name) => (
          <button
            key={name}
            type="button"
            role="tab"
            id={`${ids.tabs}-${name}`}
            aria-selected={tab === name}
            aria-controls={ids.panel}
            className="-mb-px border-b-2 border-transparent px-3 py-2 aria-selected:border-slate-800 aria-selected:font-semibold"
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
          <p role="alert" className="text-red-700">
            {t('roster.badZone', { zone })}
          </p>
        )}
        <ErrorMessage error={error} />
        {shown.data && units.data && types.data && (
          <VeinRows
            veins={shown.data}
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
      <p role="alert" className="text-red-700">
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
