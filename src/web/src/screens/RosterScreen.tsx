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
  monthAt,
} from '../i18n/format';
import { useRosterParams } from './useRosterParams';

// RosterScreen shows a unit's roster for a month (AC-14): the person's own
// shifts with their times, then the whole unit's month as a grid, a row per
// person and a column per day. The unit and the month live in the URL
// (/roster?unit=…&month=YYYY-MM): by default the person's home unit and the
// month it is now in the organisation's time zone, in which every time is
// shown (AC-57). The grid scrolls sideways within its own region, so the
// page itself fits a phone (AC-12).
export function RosterScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const session = useSession();
  const units = useUnits();
  const types = useShiftTypes();
  const [params, setParams] = useRosterParams();
  const visible = units.data && session.data ? rosterUnits(units.data, session.data) : [];
  const unitId = params.unit || session.data?.units[0] || visible[0]?.id || '';
  const month = isMonth(params.month)
    ? params.month
    : org.data
      ? monthAt(new Date(), org.data.timeZone)
      : '';
  const roster = useRoster(unitId, month);
  const noUnit = units.isSuccess && session.isSuccess && unitId === '';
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
            className="rounded border border-slate-400 px-3 py-1"
            onClick={() => {
              setParams({ month: addMonths(month, -1) });
            }}
          >
            {t('roster.previous')}
          </button>
          <h2 className="text-center font-semibold">{formatMonth(month, i18n.language)}</h2>
          <button
            type="button"
            className="rounded border border-slate-400 px-3 py-1"
            onClick={() => {
              setParams({ month: addMonths(month, 1) });
            }}
          >
            {t('roster.next')}
          </button>
        </nav>
      )}
      {noUnit && <p>{t('roster.noUnit')}</p>}
      {roster.isLoading && <p>{t('app.loading')}</p>}
      <ErrorMessage error={roster.error ?? units.error ?? types.error} />
      {roster.data && session.data && (
        <RosterView
          roster={roster.data}
          types={types.data ?? []}
          personId={session.data.person.id}
        />
      )}
    </section>
  );
}

// RosterView is one roster: its status, the person's own shifts and the
// grid.
function RosterView({
  roster,
  types,
  personId,
}: {
  roster: Roster;
  types: ShiftType[];
  personId: string;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const zone = roster.timeZone;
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
