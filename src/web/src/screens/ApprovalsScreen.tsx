'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useSession } from '../api/queries';
import { decisionLink, holds, useApprovals } from '../api/trades';
import { ErrorMessage } from '../components/ErrorMessage';
import { ShiftBadge } from '../components/ShiftBadge';
import { ShiftTimes } from '../components/ShiftTimes';
import { formatDate } from '../i18n/format';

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
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('approvals.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('approvals.title')}</h1>
      <ErrorMessage error={session.error} />
      {session.isPending && <p role="status">{t('app.loading')}</p>}
      {session.data && (approver ? <Queue /> : <p>{t('approvals.notApprover')}</p>)}
      {holds(session.data, 'vacancy.post') && (
        <Link href="/vacancies/new" className="self-start underline">
          {t('approvals.postVacancy')}
        </Link>
      )}
    </section>
  );
}

// Queue is the approver's queue, which only an approver asks for.
function Queue() {
  const { t, i18n } = useTranslation();
  const queue = useApprovals();
  const units = useUnits();
  const types = useShiftTypes();
  const zone = queue.data?.timeZone ?? '';
  const error = queue.error ?? units.error ?? types.error;
  // The rows wait for the units and shift types that name them; an empty
  // queue needs neither.
  const named = units.data && types.data ? { units: units.data, types: types.data } : null;
  const rows = queue.data?.approvals.length ?? 0;
  const loading = queue.isPending || (!error && !named && rows > 0);
  return (
    <>
      <ErrorMessage error={error} />
      {loading && <p role="status">{t('app.loading')}</p>}
      {queue.data?.approvals.length === 0 && <p>{t('approvals.none')}</p>}
      <ul className="flex flex-col divide-y">
        {named &&
          queue.data?.approvals.map((a) => {
            const type = named.types.find((st) => st.id === a.shift.shiftTypeId);
            const unit = named.units.find((u) => u.id === a.shift.unitId)?.name ?? '';
            return (
              <li key={a.listing.id}>
                <Link href={decisionLink(a.listing.id)} className="flex flex-col gap-1 py-2">
                  <span className="font-medium">{formatDate(a.shift.date, i18n.language)}</span>
                  <span className="flex flex-wrap items-center gap-2">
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
                </Link>
              </li>
            );
          })}
      </ul>
    </>
  );
}
