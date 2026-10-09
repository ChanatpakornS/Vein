'use client';

import Link from 'next/link';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits, type ShiftType } from '../api/admin';
import { ApiError } from '../api/client';
import { useOrg, useSession } from '../api/queries';
import { rosterKeys, rosterUnits, usePublish, useRoster, type Roster } from '../api/roster';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';
import {
  addMonths,
  dateAt,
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
import { RosterImport } from './RosterImport';
import { ShiftEditor } from './ShiftEditor';
import { useRosterParams } from './useRosterParams';

// RosterScreen shows a unit's roster for a month (AC-14): the person's own
// shifts with their times, then the whole unit's month as a grid, a row per
// person and a column per day. The unit and the month live in the URL
// (/roster?unit=…&month=YYYY-MM): by default the person's home unit and the
// month it is now in the organisation's time zone, in which every time is
// shown (AC-57). A unit the URL names counts only when it is one whose
// roster the person sees, so nothing is asked for until the units and the
// session have loaded. The grid scrolls sideways within its own region, so
// the page itself fits a phone (AC-12). A Roster Manager picks a person's
// day on the grid to add, change or remove their shifts, imports the month
// from Excel, and publishes a Draft.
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
  // here are the roster's unit and the units above it, where a shift type
  // applies to its shifts.
  const parentOf = new Map(units.data?.map((u) => [u.id, u.parentId]));
  const here = new Set<string>();
  for (let at: string | undefined = unitId; at; at = parentOf.get(at)) {
    here.add(at);
  }
  const typesHere = (types.data ?? []).filter((st) => !st.unitId || here.has(st.unitId));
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
          key={`${roster.data.unitId} ${roster.data.month}`}
          roster={roster.data}
          types={types.data}
          typesHere={typesHere}
          personId={session.data.person.id}
          unitName={unit.name}
          reloading={roster.isFetching}
        />
      )}
    </section>
  );
}

// RosterView is one roster of unit unitName: its status, the person's own
// shifts and the grid, and for a Roster Manager the day picked on it and
// the way to publish a Draft, held while the roster reloads. typesHere are
// the shift types that apply at the unit. A roster in a zone the browser
// cannot read says so rather than failing.
function RosterView({
  roster,
  types,
  typesHere,
  personId,
  unitName,
  reloading,
}: {
  roster: Roster;
  types: ShiftType[];
  typesHere: ShiftType[];
  personId: string;
  unitName: string;
  reloading: boolean;
}) {
  const { t, i18n } = useTranslation();
  const client = useQueryClient();
  const [picked, setPicked] = useState<{ personId: string; date: string } | null>(null);
  const publish = usePublish();
  // staleAt is the revision the roster was reloaded at after a refusal to
  // publish it because it had changed: the refusal is shown until the
  // roster moves on from it.
  const [staleAt, setStaleAt] = useState<number | null>(null);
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
  const pickedPerson = roster.people.find((p) => p.id === picked?.personId);
  return (
    <>
      <p>
        {roster.status === 'published' && roster.publishedAt
          ? t('roster.published', { at: formatInstant(roster.publishedAt, zone, lng) })
          : roster.status === 'draft'
            ? t('roster.draft')
            : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
      </p>
      {roster.status === 'published' && publish.data && (
        <p role="status">{t('roster.notified', { count: publish.data.notified })}</p>
      )}
      {roster.canManage && roster.status === 'draft' && roster.id && (
        <PublishBar
          error={publish.error}
          stale={staleAt === roster.revision}
          pending={publish.isPending || reloading}
          onPublish={() => {
            setStaleAt(null);
            publish.mutate(
              { id: roster.id ?? '', revision: roster.revision },
              {
                onError: (err) => {
                  if (err instanceof ApiError && err.code === 'roster_stale') {
                    // The roster is reloaded by now.
                    const now = client.getQueryData<Roster>(
                      rosterKeys.roster(roster.unitId, roster.month),
                    );
                    setStaleAt(now?.revision ?? null);
                  }
                },
              },
            );
          }}
        />
      )}
      {roster.canManage && <RosterImport roster={roster} types={types} reloading={reloading} />}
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
                {dateAt(s.endsAt, zone) !== s.date && <NextDay />}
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
                      .map((s) => typeOf.get(s.shiftTypeId)?.code ?? '?')
                      .join(' ');
                    return (
                      <td key={d} className="px-1 text-center">
                        {roster.canManage ? (
                          <button
                            type="button"
                            aria-label={t(codes ? 'roster.cell' : 'roster.cellEmpty', {
                              name: p.name,
                              date: formatDate(date, lng),
                              codes,
                            })}
                            aria-pressed={picked?.personId === p.id && picked.date === date}
                            className="min-h-8 w-full rounded aria-pressed:bg-slate-200"
                            onClick={() => {
                              setPicked({ personId: p.id, date });
                            }}
                          >
                            {codes}
                          </button>
                        ) : (
                          codes
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {roster.canManage && picked && pickedPerson && (
        <ShiftEditor
          key={`${picked.personId} ${picked.date}`}
          roster={roster}
          person={pickedPerson}
          date={picked.date}
          types={types}
          typesHere={typesHere}
          onClose={() => {
            setPicked(null);
          }}
        />
      )}
    </>
  );
}

// NextDay marks a shift that ends on the day after it starts (AC-57). It
// is an element with the marker as its accessible name, which screen
// readers announce, and which the stylesheet shows after the times; it
// adds no text of its own, so the shift's line reads as it did.
function NextDay() {
  const { t } = useTranslation();
  return (
    <span
      role="img"
      aria-label={t('roster.nextDay')}
      className="ms-1 after:content-[attr(aria-label)]"
    />
  );
}

// PublishBar offers a Draft's publishing to its Roster Manager (AC-14). A
// refusal because the roster changed since, stale, says it is reloaded, as
// useChange does, so the next press publishes what is then shown; the
// refusal of a stale roster is no longer shown once it moves on. Once
// published, the roster's status line says so and the bar is gone.
function PublishBar({
  error,
  stale,
  pending,
  onPublish,
}: {
  error: unknown;
  stale: boolean;
  pending: boolean;
  onPublish: () => void;
}) {
  const { t } = useTranslation();
  const staleError = error instanceof ApiError && error.code === 'roster_stale';
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm text-slate-600">{t('roster.publishHint')}</p>
      {staleError ? (
        stale && (
          <p role="alert" className="text-red-700">
            {t('roster.publishStale')}
          </p>
        )
      ) : (
        <ErrorMessage error={error} />
      )}
      <button
        type="button"
        disabled={pending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white disabled:opacity-50"
        onClick={onPublish}
      >
        {t('roster.publish')}
      </button>
    </div>
  );
}
