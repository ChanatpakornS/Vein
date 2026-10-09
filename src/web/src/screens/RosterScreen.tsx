'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits, type ShiftType } from '../api/admin';
import { useOrg, useSession } from '../api/queries';
import { rosterUnits, useRoster, type Roster } from '../api/roster';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';
import {
  addMonths,
  dateOf,
  daysIn,
  formatDate,
  formatInstant,
  formatMonth,
  formatTime,
  isMonth,
  isTimeZone,
  monthAt,
} from '../i18n/format';
import { useRosterParams } from './useRosterParams';

// RosterScreen shows a unit's roster for a month (AC-14): the person's own
// shifts with their times, then the whole unit's month as a grid, a row per
// person and a column per day. The unit and the month live in the URL
// (/roster?unit=…&month=YYYY-MM): by default the person's home unit and the
// month it is now in the organisation's time zone, in which every time is
// shown (AC-57). A unit the URL names counts only when it is one whose
// roster the person sees, so nothing is asked for until the units and the
// session have loaded. The grid scrolls sideways within its own region, so
// the page itself fits a phone (AC-12).
export function RosterScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const session = useSession();
  const units = useUnits();
  const types = useShiftTypes();
  const [params, setParams] = useRosterParams();
  const visible = units.data && session.data ? rosterUnits(units.data, session.data) : [];
  const seen = (id: string) => visible.some((u) => u.id === id);
  const unitId = seen(params.unit)
    ? params.unit
    : (session.data?.units.find(seen) ?? visible[0]?.id ?? '');
  const unit = visible.find((u) => u.id === unitId);
  const zone = org.data?.timeZone ?? '';
  const badZone = org.data !== undefined && !isTimeZone(zone);
  const month = isMonth(params.month) ? params.month : org.data ? monthAt(new Date(), zone) : '';
  const roster = useRoster(unitId, month);
  const error = org.error ?? session.error ?? units.error ?? types.error ?? roster.error;
  const loading =
    !error &&
    !badZone &&
    (org.isPending || session.isPending || units.isPending || types.isPending || roster.isLoading);
  const noUnit = units.isSuccess && session.isSuccess && unitId === '';
  const before = month ? addMonths(month, -1) : '';
  const after = month ? addMonths(month, 1) : '';
  return (
    <section className="flex min-w-0 flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('roster.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('roster.title')}</h1>
      {visible.length > 1 && (
        <UnitSelect
          label={t('roster.unit')}
          units={visible}
          value={unitId}
          onChange={(id) => {
            setParams({ unit: id });
          }}
        />
      )}
      {month && (
        <nav aria-label={t('roster.months')} className="flex items-center justify-between gap-2">
          <button
            type="button"
            disabled={!isMonth(before)}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ month: before });
            }}
          >
            {t('roster.previous')}
          </button>
          <h2 className="text-center font-semibold">{formatMonth(month, i18n.language)}</h2>
          <button
            type="button"
            disabled={!isMonth(after)}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ month: after });
            }}
          >
            {t('roster.next')}
          </button>
        </nav>
      )}
      {badZone && (
        <p role="alert" className="text-red-700">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {noUnit && <p>{t('roster.noUnit')}</p>}
      {loading && <p>{t('app.loading')}</p>}
      <ErrorMessage error={error} />
      {roster.data && session.data && types.data && unit && (
        <RosterView
          roster={roster.data}
          types={types.data}
          personId={session.data.person.id}
          unitName={unit.name}
        />
      )}
    </section>
  );
}

// RosterView is one roster of unit unitName: its status, the person's own
// shifts and the grid. A roster in a zone the browser cannot read says so
// rather than failing.
function RosterView({
  roster,
  types,
  personId,
  unitName,
}: {
  roster: Roster;
  types: ShiftType[];
  personId: string;
  unitName: string;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const zone = roster.timeZone;
  if (!isTimeZone(zone)) {
    return (
      <p role="alert" className="text-red-700">
        {t('roster.badZone', { zone })}
      </p>
    );
  }
  const typeOf = new Map(types.map((st) => [st.id, st]));
  const mine = roster.shifts.filter((s) => s.holderId === personId);
  const days = Array.from({ length: daysIn(roster.month) }, (_, i) => i + 1);
  return (
    <>
      <p>
        {roster.status === 'published' && roster.publishedAt
          ? t('roster.published', { at: formatInstant(roster.publishedAt, zone, lng) })
          : roster.status === 'draft'
            ? t('roster.draft')
            : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
      </p>
      {mine.length > 0 && (
        <div className="flex flex-col gap-1">
          <h2 className="font-semibold">{t('roster.mine')}</h2>
          <ul className="flex flex-col gap-1">
            {mine.map((s) => (
              <li key={s.id}>
                {t('roster.myShift', {
                  date: formatDate(s.date, lng),
                  code: typeOf.get(s.shiftTypeId)?.code ?? '?',
                  label: typeOf.get(s.shiftTypeId)?.label ?? '',
                  start: formatTime(s.startsAt, zone, lng),
                  end: formatTime(s.endsAt, zone, lng),
                })}
              </li>
            ))}
          </ul>
        </div>
      )}
      {roster.people.length > 0 && (
        <div
          role="region"
          aria-label={t('roster.grid')}
          tabIndex={0}
          className="max-w-full overflow-x-auto"
        >
          <table className="border-collapse text-sm">
            <caption className="sr-only">
              {t('roster.caption', { unit: unitName, month: formatMonth(roster.month, lng) })}
            </caption>
            <thead>
              <tr>
                <th scope="col" className="sticky left-0 bg-white px-2 text-left">
                  {t('roster.person')}
                </th>
                {days.map((d) => (
                  <th key={d} scope="col" className="min-w-8 px-1">
                    {d}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {roster.people.map((p) => (
                <tr key={p.id} className="border-t border-slate-200">
                  <th scope="row" className="sticky left-0 bg-white px-2 text-left font-normal">
                    {p.name}
                  </th>
                  {days.map((d) => {
                    const date = dateOf(roster.month, d);
                    const codes = roster.shifts
                      .filter((s) => s.holderId === p.id && s.date === date)
                      .map((s) => typeOf.get(s.shiftTypeId)?.code ?? '?');
                    return (
                      <td key={d} className="px-1 text-center">
                        {codes.join(' ')}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
