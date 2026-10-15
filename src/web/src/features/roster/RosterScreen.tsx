'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '@/lib/api/reference';
import type { ShiftType } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import { useOrg, useSession } from '@/lib/api/queries';
import { rosterKeys, rosterUnits, usePublish, useRoster } from './api';
import type { Roster } from '@/lib/api/types';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { RosterExport } from './RosterExport';
import { NextDay } from '@/components/ui/NextDay';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { Card, cardList } from '@/components/ui/Card';
import { Notice } from '@/components/ui/Notice';
import { Screen } from '@/components/ui/Screen';
import { TableCard } from '@/components/ui/TableCard';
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
} from '@/lib/i18n/format';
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
// from Excel, publishes a Draft, and exports a published month to Excel
// (AC-51).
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
    <Screen back={{ href: '/', label: t('roster.home') }} title={t('roster.title')}>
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
        // On a phone the month's name sits on the left and the two buttons
        // stack on the right, so each label stays whole on one line at
        // 320 px; from sm up they share one row, as the calendar's do (AC-12).
        <nav
          aria-label={t('roster.months')}
          className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
        >
          <Button
            variant="outline"
            size="tight"
            disabled={!isMonth(before)}
            className="col-start-2 row-start-1 whitespace-nowrap sm:col-start-1"
            onClick={() => {
              setParams({ month: before });
            }}
          >
            {t('roster.previous')}
          </Button>
          <h2 className="col-start-1 row-span-2 row-start-1 text-lg font-semibold sm:col-start-2 sm:row-span-1 sm:text-center">
            {formatMonth(month, i18n.language)}
          </h2>
          <Button
            variant="outline"
            size="tight"
            disabled={!isMonth(after)}
            className="col-start-2 row-start-2 whitespace-nowrap sm:col-start-3 sm:row-start-1"
            onClick={() => {
              setParams({ month: after });
            }}
          >
            {t('roster.next')}
          </Button>
        </nav>
      )}
      {badZone && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {noUnit && <p className="text-muted-foreground">{t('roster.noUnit')}</p>}
      {loading && <p className="text-muted-foreground">{t('app.loading')}</p>}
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
    </Screen>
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
      <p role="alert" className="font-medium text-danger">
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
      {/* The month's status, with what its Roster Manager can do about it. */}
      <Card>
        <p>
          {roster.status === 'published' && roster.publishedAt
            ? t('roster.published', { at: formatInstant(roster.publishedAt, zone, lng) })
            : roster.status === 'draft'
              ? t('roster.draft')
              : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
        </p>
        {roster.status === 'published' && publish.data && (
          <Notice tone="success" role="status">
            {t('roster.notified', { count: publish.data.notified })}
          </Notice>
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
        {roster.canManage && roster.status === 'published' && (
          <RosterExport unitId={roster.unitId} month={roster.month} />
        )}
      </Card>
      {roster.canManage && <RosterImport roster={roster} types={types} reloading={reloading} />}
      {mine.length > 0 && (
        <Card title={t('roster.mine')}>
          <ul className={cardList}>
            {mine.map((s) => (
              <li key={s.id} className="px-4 py-3 tabular-nums">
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
        </Card>
      )}
      {roster.people.length > 0 && (
        // The month is the one place that scrolls sideways, the names
        // staying in view; a name longer than its column wraps (AC-12).
        <TableCard label={t('roster.grid')}>
          <table className="min-w-full border-separate border-spacing-0 text-sm">
            <caption className="sr-only">
              {t('roster.caption', { unit: unitName, month: formatMonth(roster.month, lng) })}
            </caption>
            <thead>
              <tr>
                <th
                  scope="col"
                  className="sticky left-0 z-10 min-w-28 border-r border-border bg-muted px-3 py-2 text-left font-medium text-muted-foreground sm:min-w-40"
                >
                  {t('roster.person')}
                </th>
                {days.map((d) => (
                  <th
                    key={d}
                    scope="col"
                    className="min-w-8 border-l border-border bg-muted px-1 py-2 text-center font-medium text-muted-foreground tabular-nums nth-2:border-l-0"
                  >
                    {d}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {roster.people.map((p) => (
                <tr key={p.id}>
                  <th
                    scope="row"
                    className="sticky left-0 z-10 border-t border-r border-border bg-surface px-3 py-2 text-left font-medium"
                  >
                    {p.name}
                  </th>
                  {days.map((d) => {
                    const date = dateOf(roster.month, d);
                    const codes = roster.shifts
                      .filter((s) => s.holderId === p.id && s.date === date)
                      .map((s) => typeOf.get(s.shiftTypeId)?.code ?? '?')
                      .join(' ');
                    return (
                      <td
                        key={d}
                        className={`h-11 border-t border-l border-border text-center nth-2:border-l-0 ${roster.canManage ? 'p-0' : 'px-1'}`}
                      >
                        {roster.canManage ? (
                          <button
                            type="button"
                            aria-label={t(codes ? 'roster.cell' : 'roster.cellEmpty', {
                              name: p.name,
                              date: formatDate(date, lng),
                              codes,
                            })}
                            aria-pressed={picked?.personId === p.id && picked.date === date}
                            className="flex min-h-11 w-full min-w-8 items-center justify-center px-1 transition-colors hover:bg-muted aria-pressed:bg-accent aria-pressed:font-semibold aria-pressed:text-accent-foreground aria-pressed:ring-2 aria-pressed:ring-primary aria-pressed:ring-inset"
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
        </TableCard>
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
    <div className="flex flex-col gap-3">
      <p className="text-sm text-muted-foreground">{t('roster.publishHint')}</p>
      {staleError ? (
        stale && (
          <p role="alert" className="font-medium text-danger">
            {t('roster.publishStale')}
          </p>
        )
      ) : (
        <ErrorMessage error={error} />
      )}
      <Button disabled={pending} className="self-start" onClick={onPublish}>
        {t('roster.publish')}
      </Button>
    </div>
  );
}
