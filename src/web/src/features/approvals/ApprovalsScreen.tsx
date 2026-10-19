'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '@/lib/api/reference';
import { useSession } from '@/lib/api/queries';
import { decisionLink } from './api';
import { holds } from '@/lib/api/permissions';
import { useApprovals } from '@/lib/api/trades';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { ShiftTimes } from '@/components/ui/ShiftTimes';
import { Button, buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Chevron } from '@/components/ui/MenuLink';
import { Screen } from '@/components/ui/Screen';
import { formatDate } from '@/lib/i18n/format';

// ApprovalsScreen is the approver's queue (AC-18, AC-33): each pending
// release routed to them, with who gives the shift and who takes it, and
// each open vacancy with how many requests it has, soonest first, each
// leading to its decision. It waits for the session to say whether the
// person approves; a person who approves nothing is told so, and asks the
// API nothing. A person who may post a vacancy is led to post one.
export function ApprovalsScreen() {
  const { t } = useTranslation();
  const session = useSession();
  const approver = holds(session.data, 'trade.approve');
  return (
    <Screen back={{ href: '/', label: t('approvals.home') }} title={t('approvals.title')}>
      <ErrorMessage error={session.error} />
      {session.isPending && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {session.data &&
        (approver ? (
          <Queue />
        ) : (
          <p className="text-muted-foreground">{t('approvals.notApprover')}</p>
        ))}
      {holds(session.data, 'vacancy.post') && (
        <Link href="/vacancies/new" className={buttonClass('outline', 'self-start')}>
          {t('approvals.postVacancy')}
        </Link>
      )}
    </Screen>
  );
}

// Queue is the approver's queue, which only an approver asks for: one card
// of rows, each a whole tappable link to its decision, a page at a time,
// with a button that adds the next page below while one follows (AC-72).
// The button waits out any read of the queue, such as the reload after a
// decision, which a click would otherwise cancel, leaving a decided row.
function Queue() {
  const { t, i18n } = useTranslation();
  const queue = useApprovals();
  const units = useUnits();
  const types = useShiftTypes();
  const zone = queue.data?.pages[0]?.timeZone ?? '';
  const error = queue.error ?? units.error ?? types.error;
  // The rows wait for the units and shift types that name them; an empty
  // queue needs neither.
  const named = units.data && types.data ? { units: units.data, types: types.data } : null;
  const approvals = queue.data?.pages.flatMap((p) => p.approvals) ?? [];
  const loading = queue.isPending || (!error && !named && approvals.length > 0);
  return (
    <>
      <ErrorMessage error={error} />
      {loading && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {queue.data && approvals.length === 0 && (
        <p className="text-muted-foreground">{t('approvals.none')}</p>
      )}
      {named && approvals.length > 0 && (
        <Card flush>
          <ul className="flex flex-col divide-y divide-border">
            {approvals.map((a) => {
              const type = named.types.find((st) => st.id === a.shift.shiftTypeId);
              const unit = named.units.find((u) => u.id === a.shift.unitId)?.name ?? '';
              return (
                <li key={a.listing.id}>
                  <Link
                    href={decisionLink(a.listing.id)}
                    className="relative flex flex-col gap-1 py-3 pr-11 pl-4 transition-colors hover:bg-muted"
                  >
                    <span className="font-medium">{formatDate(a.shift.date, i18n.language)}</span>
                    <span className="flex flex-wrap items-center gap-2 tabular-nums">
                      <ShiftBadge type={type} />
                      <ShiftTimes shift={a.shift} zone={zone} />
                    </span>
                    <span className="text-sm text-muted-foreground">
                      {a.listing.kind === 'vacancy'
                        ? t('approvals.vacancy', { unit, count: a.requests })
                        : t('approvals.release', {
                            unit,
                            holder: a.shift.holder?.name ?? '',
                            taker: a.picked?.name ?? '',
                          })}
                    </span>
                    <Chevron className="absolute top-1/2 right-4 -translate-y-1/2" />
                  </Link>
                </li>
              );
            })}
          </ul>
        </Card>
      )}
      {named && queue.hasNextPage && (
        <Button
          variant="outline"
          className="self-start"
          disabled={queue.isFetching}
          onClick={() => {
            void queue.fetchNextPage();
          }}
        >
          {t('approvals.more')}
        </Button>
      )}
    </>
  );
}
