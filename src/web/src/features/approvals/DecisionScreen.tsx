'use client';

import { useSearchParams } from 'next/navigation';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import { ApiError } from '@/lib/api/client';
import { useOrg } from '@/lib/api/queries';
import { reportOf } from '@/lib/api/trades';
import { type Approve, type Reject, useApprove, useDecision, useReject } from './api';
import type { Decision, TradeRequest } from '@/lib/api/types';
import { isID, veinLink } from '@/lib/api/veins';
import { unitPath } from '@/lib/api/reference';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { RuleReport, type Names } from '@/components/ui/RuleReport';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { ShiftTimes } from '@/components/ui/ShiftTimes';
import { Button } from '@/components/ui/Button';
import { Card, cardClass, cardTitleClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { MenuLink } from '@/components/ui/MenuLink';
import { Screen } from '@/components/ui/Screen';
import { useFocusOnError } from '@/lib/useFocusOnError';
import { formatDate, formatInstant, isTimeZone } from '@/lib/i18n/format';

// maxReason is the API's limit on a decision's reason.
const maxReason = 500;

// Done is the decision that last went through, and whom it named.
type Done = { kind: 'approved' | 'rejected'; name: string };

// Actions are the decisions a request's view starts. Each one is ignored
// while a decision is pending.
type Actions = {
  approve: (a: Approve, name: string) => void;
  reject: (r: Reject, name: string) => void;
};

// DecisionScreen is one listing as its approver decides it, which
// /approvals/decide?listing=… names (AC-36 to AC-39): the shift, and each
// request routed to the approver, rechecked now, with its results. A
// request every check passes, or only warns about, is approved; one a
// check fails at Override offers only Approve with override, which needs
// the Rule Override permission and a reason (AC-37); one a check blocks
// cannot be approved, and shows why (AC-38). A pending release's request
// may be rejected, with an optional reason (AC-39); a vacancy's requests
// are each approved or left. A decision after the cutoff says the listing
// expired (AC-55). The screen owns the decisions and their refusal, so a
// refusal such as already_decided still shows when the reload finds the
// request gone (AC-52); a decision that goes through moves focus to a line
// saying what happened. It reads the query string, so its page renders it
// inside a Suspense boundary.
export function DecisionScreen() {
  const { t, i18n } = useTranslation();
  const id = useSearchParams().get('listing') ?? '';
  const decision = useDecision(id);
  const units = useUnits();
  const tracks = useTracks();
  const types = useShiftTypes();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const approve = useApprove();
  const reject = useReject();
  const busy = approve.isPending || reject.isPending;
  const error = approve.error ?? reject.error ?? undefined;
  const failed = reportOf(error);
  const alert = useRef<HTMLParagraphElement>(null);
  useFocusOnError(error, () => alert.current);
  const [done, setDone] = useState<Done | null>(null);
  const status = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (done) {
      status.current?.focus();
    }
  }, [done]);
  // start runs a decision unless one is pending, after clearing the last
  // refusal and the last success, so only the newest shows.
  const start = (run: (ok: { onSuccess: () => void }) => void, next: Done) => {
    if (busy) {
      return;
    }
    approve.reset();
    reject.reset();
    setDone(null);
    run({
      onSuccess: () => {
        setDone(next);
      },
    });
  };
  const actions: Actions = {
    approve: (a, name) => {
      start(
        (ok) => {
          approve.mutate(a, ok);
        },
        { kind: 'approved', name },
      );
    },
    reject: (r, name) => {
      start(
        (ok) => {
          reject.mutate(r, ok);
        },
        { kind: 'rejected', name },
      );
    },
  };
  const d = decision.data;
  const missing =
    !isID(id) || (decision.error instanceof ApiError && decision.error.code === 'not_found');
  const type = types.data?.find((st) => st.id === d?.shift.shiftTypeId);
  const names: Names = {
    units: units.data ?? [],
    tracks: tracks.data ?? [],
    trackId: d?.shift.trackId ?? '',
  };
  return (
    <Screen back={{ href: '/approvals', label: t('decision.back') }} title={t('decision.title')}>
      {missing ? (
        <p role="alert">{t('decision.notFound')}</p>
      ) : (
        // After a decision, the reload may no longer be the approver's to
        // see; the status line says what happened instead.
        !done && <ErrorMessage error={decision.error ?? units.error ?? types.error ?? org.error} />
      )}
      {decision.isPending && decision.fetchStatus !== 'idle' && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {/* Empty, it takes no room; it stays in the page so what it says is read. */}
      <p
        ref={status}
        tabIndex={-1}
        role="status"
        className="rounded-control bg-success-soft px-4 py-3 text-success empty:sr-only"
      >
        {done && t(`decision.${done.kind}`, { name: done.name })}
      </p>
      <ErrorMessage error={error} ref={alert} {...(failed ? {} : { scope: 'trade.noReport' })} />
      {failed && <RuleReport report={failed} names={names} theirs />}
      {d && org.data && !isTimeZone(zone) && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {d && isTimeZone(zone) && (
        <>
          <Card>
            <p className="flex flex-col gap-1">
              <span className="font-medium">{formatDate(d.shift.date, i18n.language)}</span>
              <span className="flex flex-wrap items-center gap-2 tabular-nums">
                <ShiftBadge type={type} />
                <ShiftTimes shift={d.shift} zone={zone} />
              </span>
              <span className="text-sm text-muted-foreground">
                {unitPath(units.data ?? [], d.shift.unitId)
                  .map((u) => u.name)
                  .join(' › ')}
              </span>
            </p>
            <p>
              {d.listing.kind === 'vacancy'
                ? t('decision.vacancy')
                : t('decision.release', { holder: d.shift.holder?.name ?? '' })}
            </p>
            {d.listing.onTop !== undefined && (
              <p>{t('trade.offer', { amount: d.listing.onTop })}</p>
            )}
            {d.listing.reason && (
              <p className="text-sm">{t('trade.because', { reason: d.listing.reason })}</p>
            )}
            <p className="text-sm text-muted-foreground">
              {t('trade.cutoff', { at: formatInstant(d.cutoffAt, zone, i18n.language) })}
            </p>
            <p className="font-medium">{t(`trade.state.${d.listing.state}`)}</p>
          </Card>
          {decidable(d) && d.requests.length === 0 && (
            <p className="text-muted-foreground">{t('decision.none')}</p>
          )}
          {d.requests.length > 0 && (
            <ul className="flex flex-col gap-5">
              {d.requests.map((r) => (
                <li key={r.id} className={cardClass}>
                  <RequestDecision
                    decision={d}
                    request={r}
                    names={names}
                    busy={busy}
                    actions={actions}
                  />
                </li>
              ))}
            </ul>
          )}
          <MenuLink href={veinLink(d.shift.id)}>{t('decision.shift')}</MenuLink>
        </>
      )}
    </Screen>
  );
}

// decidable reports whether d's listing waits for a decision: a pending
// release, or an open vacancy.
function decidable(d: Decision): boolean {
  return d.listing.kind === 'release' ? d.listing.state === 'pending' : d.listing.state === 'open';
}

// RequestDecision is one request with its results and what the approver
// may do with it, the content of the request's card. A reason an override needs, left empty or only spaces,
// is asked for without asking the API; an override the approver may not
// make is greyed, with a hint that says why. Among a vacancy's requests,
// each button names its requester.
function RequestDecision({
  decision: d,
  request,
  names,
  busy,
  actions,
}: {
  decision: Decision;
  request: TradeRequest;
  names: Names;
  busy: boolean;
  actions: Actions;
}) {
  const { t } = useTranslation();
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  const ids = { reason: useId(), missing: useId(), hint: useId() };
  const reasonField = useRef<HTMLTextAreaElement>(null);
  const outcome = request.report?.outcome ?? 'pass';
  const name = request.requester.name;
  const vacancy = d.listing.kind === 'vacancy';
  const listingId = d.listing.id;
  const requestId = request.id;
  const given = reason.trim();
  const optional = given === '' ? {} : { reason: given };
  const cannotOverride = outcome === 'override' && !d.mayOverride;
  return (
    <>
      <h2 className={cardTitleClass}>{name}</h2>
      {request.report && <RuleReport report={request.report} names={names} theirs />}
      {decidable(d) && (
        <>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.reason} className={labelClass}>
              {outcome === 'override'
                ? vacancy
                  ? t('decision.overrideReasonName', { name })
                  : t('decision.overrideReason')
                : vacancy
                  ? t('decision.reasonName', { name })
                  : t('decision.reason')}
            </label>
            <textarea
              id={ids.reason}
              ref={reasonField}
              maxLength={maxReason}
              aria-invalid={missing || undefined}
              aria-describedby={missing ? ids.missing : undefined}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
                setMissing(false);
              }}
              className={controlClass}
            />
            {missing && (
              <p id={ids.missing} role="alert" className="font-medium text-danger">
                {t('error.reason_required')}
              </p>
            )}
          </div>
          {cannotOverride && (
            <p id={ids.hint} className="text-sm">
              {t('decision.noOverride')}
            </p>
          )}
          <div className="flex flex-wrap gap-3">
            {(outcome === 'pass' || outcome === 'warn') && (
              <Button
                disabled={busy}
                onClick={() => {
                  actions.approve({ listingId, requestId, ...optional }, name);
                }}
              >
                {vacancy ? t('decision.approveName', { name }) : t('decision.approve')}
              </Button>
            )}
            {outcome === 'override' && (
              <Button
                disabled={busy && !cannotOverride}
                aria-disabled={cannotOverride || undefined}
                aria-describedby={cannotOverride ? ids.hint : undefined}
                onClick={() => {
                  if (cannotOverride) {
                    return;
                  }
                  if (given === '') {
                    setMissing(true);
                    reasonField.current?.focus();
                    return;
                  }
                  setMissing(false);
                  actions.approve({ listingId, requestId, override: true, reason: given }, name);
                }}
              >
                {vacancy
                  ? t('decision.approveOverrideName', { name })
                  : t('decision.approveOverride')}
              </Button>
            )}
            {!vacancy && (
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => {
                  setMissing(false);
                  actions.reject({ listingId, requestId, ...optional }, name);
                }}
              >
                {t('decision.reject')}
              </Button>
            )}
          </div>
        </>
      )}
    </>
  );
}
