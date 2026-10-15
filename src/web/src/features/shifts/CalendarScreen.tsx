'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes } from '@/lib/api/reference';
import { useOrg } from '@/lib/api/queries';
import { requestable, useOpenShifts } from '@/lib/api/trades';
import { useMyShifts } from '@/lib/api/veins';
import { dayLink } from '@/lib/routes';
import type { Vein } from '@/lib/api/types';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { FieldError } from '@/components/ui/FieldError';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { BackLink } from '@/components/ui/BackLink';
import { buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import {
  addMonths,
  dateOf,
  daysIn,
  formatDate,
  formatMonth,
  isMonth,
  monthAt,
  todayAt,
} from '@/lib/i18n/format';
import { useQueryParams } from '@/lib/useQueryParams';

// CalendarScreen is the person's month (AC-19): /calendar?month=YYYY-MM,
// by default the month it is in the organisation's time zone. Each day
// shows the badges of the person's own shifts in published rosters, and
// leads to that day's vein list, and counts the open shifts they can
// request that day, from the month's Open for me (AC-19). Weeks start on Sunday, as Thai calendars
// do. Seven columns fit a 360 px screen (AC-12); the month's name, the
// weekdays and every date are in the reader's language, in Thai with
// Buddhist-era years (AC-11).
export function CalendarScreen() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const org = useOrg();
  const types = useShiftTypes();
  const [params, setParams] = useQueryParams(['month']);
  const zone = org.data?.timeZone ?? '';
  const now = new Date();
  const month = isMonth(params.month) ? params.month : org.data ? monthAt(now, zone) : '';
  const days = month ? daysIn(month) : 0;
  const first = month ? dateOf(month, 1) : '';
  const last = month ? dateOf(month, days) : '';
  const shifts = useMyShifts(first, last);
  const open = useOpenShifts(first, last);
  const today = todayAt(now, zone);
  // With no month in the URL and an organisation zone the browser cannot
  // read, there is no month to open on: say so rather than a blank page.
  const badZone = org.data !== undefined && month === '';
  // Open shifts only add to the month: a failure to load them is said, and
  // the person's own shifts still show, saying loading until they do.
  const blocking = org.error ?? shifts.error ?? types.error;
  const error = blocking ?? open.error;
  const loading = !blocking && !badZone && (org.isPending || shifts.isLoading || types.isPending);
  const before = month ? addMonths(month, -1) : '';
  const after = month ? addMonths(month, 1) : '';
  const byDate = new Map<string, Vein[]>();
  for (const s of shifts.data?.shifts ?? []) {
    byDate.set(s.date, [...(byDate.get(s.date) ?? []), s]);
  }
  const openOn = new Map<string, number>();
  for (const o of requestable(open.data?.shifts)) {
    openOn.set(o.shift.date, (openOn.get(o.shift.date) ?? 0) + 1);
  }
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col">
        <BackLink href="/">{t('calendar.home')}</BackLink>
        <h1 className="text-2xl font-semibold">{t('calendar.title')}</h1>
      </div>
      {month && (
        // On a phone the heading sits on the left and the two buttons stack on
        // the right, so each label stays whole on one line at 320 px, in
        // English too; from sm up they share one row (AC-12).
        <nav
          aria-label={t('calendar.months')}
          className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
        >
          <button
            type="button"
            disabled={!isMonth(before)}
            className={buttonClass(
              'outline',
              'col-start-2 row-start-1 whitespace-nowrap sm:col-start-1',
              'tight',
            )}
            onClick={() => {
              setParams({ month: before });
            }}
          >
            {t('calendar.previous')}
          </button>
          <h2 className="col-start-1 row-span-2 row-start-1 text-lg font-semibold sm:col-start-2 sm:row-span-1 sm:text-center">
            {formatMonth(month, lng)}
          </h2>
          <button
            type="button"
            disabled={!isMonth(after)}
            className={buttonClass(
              'outline',
              'col-start-2 row-start-2 whitespace-nowrap sm:col-start-3 sm:row-start-1',
              'tight',
            )}
            onClick={() => {
              setParams({ month: after });
            }}
          >
            {t('calendar.next')}
          </button>
        </nav>
      )}
      {badZone && <FieldError>{t('roster.badZone', { zone })}</FieldError>}
      {loading && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={error} />
      {month && shifts.data && types.data && (
        <Card flush>
          <table className="w-full table-fixed border-collapse text-sm">
            <caption className="sr-only">{formatMonth(month, lng)}</caption>
            <thead>
              <tr>
                {weekdays(lng).map((d) => (
                  <th
                    key={d}
                    scope="col"
                    className="bg-muted py-2 font-medium text-muted-foreground"
                  >
                    {d}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {weeks(month).map((week, w) => (
                <tr key={w}>
                  {week.map((day, i) => {
                    if (day === 0) {
                      return (
                        <td key={i} className="border-t border-l border-border first:border-l-0" />
                      );
                    }
                    const date = dateOf(month, day);
                    const mine = byDate.get(date) ?? [];
                    const codes = mine
                      .map((s) => types.data.find((st) => st.id === s.shiftTypeId)?.code ?? '?')
                      .join(' ');
                    const count = openOn.get(date) ?? 0;
                    const label = t(codes ? 'calendar.day' : 'calendar.dayFree', {
                      date: formatDate(date, lng),
                      codes,
                    });
                    return (
                      <td
                        key={i}
                        className="h-16 border-t border-l border-border p-0 align-top first:border-l-0"
                      >
                        <Link
                          href={dayLink(date)}
                          aria-label={
                            count > 0
                              ? t('calendar.withOpen', {
                                  day: label,
                                  open: t('calendar.open', { count }),
                                })
                              : label
                          }
                          aria-current={date === today ? 'date' : undefined}
                          className="flex h-full flex-col gap-1 p-1 tabular-nums transition-colors hover:bg-muted aria-[current=date]:bg-accent aria-[current=date]:font-semibold aria-[current=date]:text-accent-foreground aria-[current=date]:ring-2 aria-[current=date]:ring-primary aria-[current=date]:ring-inset"
                        >
                          <span aria-hidden="true">{day}</span>
                          {mine.map((s) => (
                            <ShiftBadge
                              key={s.id}
                              type={types.data.find((st) => st.id === s.shiftTypeId)}
                            />
                          ))}
                          {count > 0 && (
                            <span aria-hidden="true" className="text-xs font-medium text-primary">
                              {t('calendar.openShort', { count })}
                            </span>
                          )}
                        </Link>
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
    </section>
  );
}

// weekdays are the short names of the days of the week in language, from
// Sunday. 1 November 2026 was a Sunday.
function weekdays(language: string): string[] {
  const f = new Intl.DateTimeFormat(language, { weekday: 'short', timeZone: 'UTC' });
  return Array.from({ length: 7 }, (_, i) => f.format(new Date(Date.UTC(2026, 10, 1 + i))));
}

// weeks lays month out in weeks from Sunday: each week is seven days of the
// month, 0 for a day of the month before or after.
function weeks(month: string): number[][] {
  const [y, m] = month.split('-').map(Number);
  const first = new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, 1)).getUTCDay();
  const cells = [
    ...Array<number>(first).fill(0),
    ...Array.from({ length: daysIn(month) }, (_, i) => i + 1),
  ];
  while (cells.length % 7 !== 0) {
    cells.push(0);
  }
  return Array.from({ length: cells.length / 7 }, (_, w) => cells.slice(w * 7, w * 7 + 7));
}
