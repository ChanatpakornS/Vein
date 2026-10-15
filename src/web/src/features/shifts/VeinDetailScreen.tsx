'use client';

import { useSearchParams } from 'next/navigation';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import type { ShiftType, Track } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import { useSession } from '@/lib/api/queries';
import { holdsAt } from '@/lib/api/permissions';
import { dayLink, isID, useVein } from '@/lib/api/veins';
import { unitPath } from '@/lib/api/reference';
import type { VeinChange, VeinEvent } from '@/lib/api/types';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { ShiftTimes } from '@/components/ui/ShiftTimes';
import { TradePanel } from './TradePanel';
import { BackLink } from '@/components/ui/BackLink';
import { Card } from '@/components/ui/Card';
import { MenuLink } from '@/components/ui/MenuLink';
import { formatDate, formatInstant, isDate, isTimeZone } from '@/lib/i18n/format';

// VeinDetailScreen shows one shift, which /shifts/detail?id=… names (AC-21):
// its unit with the units above it, date, type and times, track and minimum
// rank, holder and status, the on-top amount of its listing, and its
// history, oldest first, its trades' actions included; a published shift
// has its trade panel (AC-25 to AC-30), once the session says whether the
// reader holds it, with IDs compared regardless of case as the API does,
// and whether they may reassign it at its unit (AC-40).
// Dates are in the reader's language, in Thai with Buddhist-era years
// (AC-11); times are in the organisation's time zone (AC-57). A shift the
// person may not see reads as one that does not exist, as the API answers
// it. It reads the query string, so its page renders it inside a Suspense
// boundary.
export function VeinDetailScreen() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const id = useSearchParams().get('id') ?? '';
  const vein = useVein(id);
  const units = useUnits();
  const tracks = useTracks();
  const types = useShiftTypes();
  const session = useSession();
  const error = vein.error ?? units.error ?? tracks.error ?? types.error;
  const missing = !isID(id) || (vein.error instanceof ApiError && vein.error.code === 'not_found');
  const v = vein.data;
  const loading =
    !missing && !error && (!v || units.isPending || tracks.isPending || types.isPending);
  const type = types.data?.find((st) => st.id === v?.shiftTypeId);
  const track = tracks.data?.find((tr) => tr.id === v?.trackId);
  const zone = v?.timeZone ?? '';
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col">
        <BackLink href="/">{t('vein.home')}</BackLink>
        <h1 className="text-2xl font-semibold">{t('vein.title')}</h1>
      </div>
      {missing ? <p role="alert">{t('vein.notFound')}</p> : <ErrorMessage error={error} />}
      {loading && <p className="text-muted-foreground">{t('app.loading')}</p>}
      {v && !loading && !isTimeZone(zone) && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {v && !loading && isTimeZone(zone) && (
        <>
          <Card>
            <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-3 [&_dt]:text-muted-foreground">
              <dt>{t('vein.unit')}</dt>
              <dd>
                {unitPath(units.data ?? [], v.unitId)
                  .map((u) => u.name)
                  .join(' › ')}
              </dd>
              <dt>{t('vein.date')}</dt>
              <dd>{formatDate(v.date, lng)}</dd>
              <dt>{t('vein.type')}</dt>
              <dd>
                <ShiftBadge type={type} /> {type?.label}
              </dd>
              <dt>{t('vein.times')}</dt>
              <dd className="tabular-nums">
                <ShiftTimes shift={v} zone={zone} />
              </dd>
              <dt>{t('vein.track')}</dt>
              <dd>{track?.name}</dd>
              <dt>{t('vein.minRank')}</dt>
              <dd>{track?.ranks.find((r) => r.id === v.minRankId)?.name}</dd>
              <dt>{t('vein.holder')}</dt>
              <dd>{v.holder?.name ?? t('vein.vacancy')}</dd>
              <dt>{t('vein.status')}</dt>
              <dd>
                {t(`vein.statuses.${v.status}`)}
                {v.rosterStatus === 'draft' && ` · ${t('vein.draft')}`}
              </dd>
              {v.listing?.onTop !== undefined && (
                <>
                  <dt>{t('vein.onTop')}</dt>
                  <dd>{t('trade.baht', { amount: v.listing.onTop })}</dd>
                </>
              )}
            </dl>
          </Card>
          {v.rosterStatus === 'published' && session.data && (
            <TradePanel
              shiftId={v.id}
              zone={zone}
              holder={
                v.holder !== undefined &&
                v.holder.id.toLowerCase() === session.data.person.id.toLowerCase()
              }
              names={{ units: units.data ?? [], tracks: tracks.data ?? [], trackId: v.trackId }}
              mayReassign={holdsAt(
                session.data,
                'shift.reassign',
                unitPath(units.data ?? [], v.unitId),
              )}
            />
          )}
          <MenuLink href={dayLink(v.date)}>{t('vein.day')}</MenuLink>
          <Card title={t('vein.history')}>
            <ol className="flex flex-col gap-4 border-l-2 border-border pl-4">
              {v.history.map((e, i) => (
                <li
                  key={i}
                  className="relative before:absolute before:top-2 before:-left-[1.3125rem] before:size-2 before:rounded-full before:bg-input"
                >
                  <span className="block text-sm text-muted-foreground tabular-nums">
                    {formatInstant(e.at, zone, lng)}
                  </span>
                  {t(`vein.actions.${actionKey(e)}`, { actor: e.actor || t('vein.someone') })}
                  {e.changes.length > 0 && (
                    <ul className="mt-1 ms-4 list-disc text-sm text-muted-foreground">
                      {e.changes.map((c) => (
                        <li key={c.field}>
                          {t('vein.change', {
                            field: t(`vein.fields.${c.field}`),
                            from: valueOf(
                              e,
                              c,
                              'from',
                              lng,
                              types.data ?? [],
                              tracks.data ?? [],
                              t,
                            ),
                            to: valueOf(e, c, 'to', lng, types.data ?? [], tracks.data ?? [], t),
                          })}
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              ))}
            </ol>
          </Card>
        </>
      )}
    </section>
  );
}

// actionKey is the text key of an event's action; one this app does not
// know yet reads as a change.
function actionKey(e: VeinEvent): string {
  switch (e.action) {
    case 'shift.created':
      return 'created';
    case 'shift.updated':
      return 'updated';
    case 'roster.published':
      return 'published';
    default:
      return tradeActions.has(e.action) ? e.action.replace('.', '_') : 'other';
  }
}

// tradeActions are the actions of a shift's trades the history names
// (AC-21), each as vein.actions.<action with _ for .>.
const tradeActions = new Set([
  'listing.released',
  'listing.picked',
  'listing.reopened',
  'listing.approved',
  'listing.rejected',
  'listing.cancelled',
  'listing.expired',
  'request.created',
  'request.withdrawn',
  'request.declined',
  'vacancy.posted',
  'shift.reassigned',
]);

// writtenReasons are the actions whose reason someone wrote, which reads
// as it came; every other reason is one of Vein's own codes.
const writtenReasons = new Set([
  'listing.released',
  'listing.approved',
  'listing.rejected',
  'shift.reassigned',
]);

// valueOf is one side of change c of event e as the reader reads it: a
// date in their language, a shift type by its code and label, a rank by
// its name, a holder by the name the API gives, a trade's state and Vein's
// own reasons in their words, a reason someone wrote as it came, and — for
// none. A state or code this app does not know reads as it came.
function valueOf(
  e: VeinEvent,
  c: VeinChange,
  side: 'from' | 'to',
  language: string,
  types: ShiftType[],
  tracks: Track[],
  t: TFunction,
): string {
  const value = c[side];
  if (value === undefined || value === '') {
    return '—';
  }
  switch (c.field) {
    case 'date':
      return isDate(value) ? formatDate(value, language) : value;
    case 'shiftType': {
      const st = types.find((x) => x.id === value);
      return st ? `${st.code} ${st.label}` : '?';
    }
    case 'minRank':
      return tracks.flatMap((tr) => tr.ranks).find((r) => r.id === value)?.name ?? '?';
    case 'state':
      return t(`vein.states.${value}`, { defaultValue: value });
    case 'reason':
      return writtenReasons.has(e.action)
        ? value
        : t(`vein.reasonCodes.${value}`, { defaultValue: value });
    case 'holder':
    case 'onTop':
      return value;
  }
}
