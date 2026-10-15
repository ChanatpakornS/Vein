'use client';

import Link from 'next/link';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';
import { maxReason } from '@/lib/api/limits';
import { reportOf } from '@/lib/api/trades';
import { reassignLink } from '@/lib/routes';
import {
  useCancelListing,
  usePick,
  useRelease,
  useRequestListing,
  useTrade,
  useWithdrawRequest,
} from './api';
import type { Listing, Trade } from '@/lib/api/types';
import { formatInstant } from '@/lib/i18n/format';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { FieldError } from '@/components/ui/FieldError';
import { RuleReport, type Names } from '@/components/ui/RuleReport';
import { buttonClass } from '@/components/ui/Button';
import { controlClass } from '@/components/ui/controls';
import { useFocusOnError } from '@/lib/useFocusOnError';

// outlineButton is the look of the panel's actions besides releasing.
const outlineButton = buttonClass('outline', 'self-start');

// maxOnTop is the API's limit on a release's on-top amount (AC-26).
const maxOnTop = 100_000;

// Done is the change that last went through, which the status line names.
type Done = 'released' | 'cancelled' | 'picked' | 'requested' | 'withdrawn';

// Release is what the holder offers their shift with (AC-26).
type Release = { shiftId: string; onTop?: number; reason?: string };

// Actions are the panel's changes, as its views start them. Each one is
// ignored while a change is pending.
type Actions = {
  release: (r: Release) => void;
  cancel: (listingId: string) => void;
  pick: (listingId: string, requestId: string) => void;
  ask: (listingId: string) => void;
  withdraw: (requestId: string) => void;
};

// TradePanel is a published shift's trading (AC-25 to AC-30): the holder
// releases it, with an on-top amount and a reason where its toggles ask
// (AC-26, AC-44), cancels the listing (AC-30), and picks a request from
// those shown with their results (AC-29); anyone else sees their own
// results before requesting it (AC-28), a greyed Request when a check
// blocks them (AC-25), and withdraws their request. A refusal shows in the
// reader's language, with the failing checks when it carries them (AC-41);
// the panel then shows the listing as it now is (AC-52). The panel owns
// the changes and their refusal, so a refusal still shows when the view it
// came from is gone, such as a listing cancelled meanwhile. A change that
// goes through moves focus to a line saying what happened. A shift whose
// panel the API does not answer, beyond the person's reach, shows none.
// Inside the cutoff, a person who may reassign the shift (mayReassign) is
// led to reassign it (AC-40); the panel reads the clock once, when it
// opens.
export function TradePanel({
  shiftId,
  zone,
  holder,
  names,
  mayReassign,
}: {
  shiftId: string;
  zone: string;
  holder: boolean;
  names: Names;
  mayReassign: boolean;
}) {
  const { t, i18n } = useTranslation();
  const trade = useTrade(shiftId);
  const titleId = useId();
  const [openedAt] = useState(() => Date.now());
  const release = useRelease();
  const cancel = useCancelListing();
  const pick = usePick();
  const ask = useRequestListing();
  const withdraw = useWithdrawRequest();
  const changes = [release, cancel, pick, ask, withdraw];
  const busy = changes.some((c) => c.isPending);
  const error =
    release.error ?? cancel.error ?? pick.error ?? ask.error ?? withdraw.error ?? undefined;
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
  // start runs a change unless one is pending, after clearing every
  // change's last refusal and the last success, so only the newest shows.
  const start = (run: (ok: { onSuccess: () => void }) => void, what: Done) => {
    if (busy) {
      return;
    }
    for (const c of changes) {
      c.reset();
    }
    setDone(null);
    run({
      onSuccess: () => {
        setDone(what);
      },
    });
  };
  const actions: Actions = {
    release: (r) => {
      start((ok) => {
        release.mutate(r, ok);
      }, 'released');
    },
    cancel: (listingId) => {
      start((ok) => {
        cancel.mutate(listingId, ok);
      }, 'cancelled');
    },
    pick: (listingId, requestId) => {
      start((ok) => {
        pick.mutate({ listingId, requestId }, ok);
      }, 'picked');
    },
    ask: (listingId) => {
      start((ok) => {
        ask.mutate(listingId, ok);
      }, 'requested');
    },
    withdraw: (requestId) => {
      start((ok) => {
        withdraw.mutate(requestId, ok);
      }, 'withdrawn');
    },
  };
  if (trade.error instanceof ApiError && trade.error.code === 'not_found') {
    return null;
  }
  const tr = trade.data;
  return (
    <section
      aria-labelledby={titleId}
      className="flex flex-col gap-3 rounded-card border border-border bg-surface p-4 shadow-card"
    >
      <h2 id={titleId} className="text-lg font-semibold">
        {t('trade.title')}
      </h2>
      <ErrorMessage error={trade.error} />
      {trade.isPending && trade.fetchStatus !== 'idle' && (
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
        {done && t(`trade.done.${done}`)}
      </p>
      <ErrorMessage error={error} ref={alert} {...(failed ? {} : { scope: 'trade.noReport' })} />
      {failed && <RuleReport report={failed} names={names} />}
      {tr && (
        <>
          <p className="text-sm text-muted-foreground">
            {t('trade.cutoff', { at: formatInstant(tr.cutoffAt, zone, i18n.language) })}
          </p>
          {tr.listing ? (
            <ListingView
              trade={tr}
              listing={tr.listing}
              holder={holder}
              names={names}
              busy={busy}
              actions={actions}
            />
          ) : tr.canRelease ? (
            <ReleaseForm trade={tr} busy={busy} actions={actions} />
          ) : (
            <p>{t('trade.notListed')}</p>
          )}
          {mayReassign && new Date(tr.cutoffAt).getTime() <= openedAt && (
            <Link href={reassignLink(shiftId)} className={outlineButton}>
              {t('trade.reassign')}
            </Link>
          )}
        </>
      )}
    </section>
  );
}

// ReleaseForm releases the holder's shift (AC-26): the on-top field only
// where it is on, and a reason that is required where the toggles say. A
// required reason of only spaces is asked for without asking the API.
function ReleaseForm({ trade, busy, actions }: { trade: Trade; busy: boolean; actions: Actions }) {
  const { t } = useTranslation();
  const [onTop, setOnTop] = useState('');
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  const ids = { onTop: useId(), reason: useId(), missing: useId() };
  const reasonField = useRef<HTMLTextAreaElement>(null);
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (busy) {
          return;
        }
        if (trade.toggles.reasonRequired && reason.trim() === '') {
          setMissing(true);
          reasonField.current?.focus();
          return;
        }
        setMissing(false);
        actions.release({
          shiftId: trade.shiftId,
          ...(trade.toggles.onTop && onTop.trim() !== '' ? { onTop: Number(onTop) } : {}),
          ...(reason.trim() !== '' ? { reason: reason.trim() } : {}),
        });
      }}
    >
      {trade.toggles.onTop && (
        <>
          <label htmlFor={ids.onTop}>{t('trade.onTop')}</label>
          <input
            id={ids.onTop}
            type="number"
            inputMode="numeric"
            min={0}
            max={maxOnTop}
            step={1}
            value={onTop}
            onChange={(e) => {
              setOnTop(e.target.value);
            }}
            className={controlClass}
          />
        </>
      )}
      <label htmlFor={ids.reason}>
        {trade.toggles.reasonRequired ? t('trade.reasonRequired') : t('trade.reason')}
      </label>
      <textarea
        id={ids.reason}
        ref={reasonField}
        maxLength={maxReason}
        required={trade.toggles.reasonRequired}
        aria-invalid={missing || undefined}
        aria-describedby={missing ? ids.missing : undefined}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value);
        }}
        className={controlClass}
      />
      {missing && <FieldError id={ids.missing}>{t('error.reason_required')}</FieldError>}
      <button type="submit" disabled={busy} className={buttonClass('primary', 'self-start')}>
        {t('trade.release')}
      </button>
    </form>
  );
}

// ListingView is a listed shift: its state and offer, then the holder's
// requests to pick from, or the person's own results and request. A
// Request the API refuses with no checks to explain it says why in a hint.
function ListingView({
  trade,
  listing: l,
  holder,
  names,
  busy,
  actions,
}: {
  trade: Trade;
  listing: Listing;
  holder: boolean;
  names: Names;
  busy: boolean;
  actions: Actions;
}) {
  const { t } = useTranslation();
  const hintId = useId();
  const mine = trade.myRequest;
  const open = l.state === 'open';
  const unexplained = !trade.canRequest && !trade.myReport;
  return (
    <div className="flex flex-col gap-3">
      <p>{t(`trade.state.${l.state}`)}</p>
      {l.onTop !== undefined && <p>{t('trade.offer', { amount: l.onTop })}</p>}
      {l.reason && <p className="text-sm">{t('trade.because', { reason: l.reason })}</p>}
      {holder ? (
        <>
          <h3 className="font-medium">{t('trade.requests')}</h3>
          <ul className="flex flex-col divide-y divide-border">
            {trade.requests.map((r) => (
              <li key={r.id} className="flex flex-col gap-2 py-3">
                <span className="font-medium">{r.requester.name}</span>
                {r.report && <RuleReport report={r.report} names={names} />}
                {r.state === 'picked' && <span className="text-sm">{t('trade.picked')}</span>}
                {open && (
                  <button
                    type="button"
                    disabled={busy || r.report?.outcome === 'block'}
                    className={outlineButton}
                    onClick={() => {
                      actions.pick(l.id, r.id);
                    }}
                  >
                    {t('trade.pick', { name: r.requester.name })}
                  </button>
                )}
              </li>
            ))}
          </ul>
          {trade.requests.length === 0 && <p>{t('trade.noRequests')}</p>}
          {l.kind === 'release' && (
            <button
              type="button"
              disabled={busy}
              className={outlineButton}
              onClick={() => {
                actions.cancel(l.id);
              }}
            >
              {t('trade.cancel')}
            </button>
          )}
        </>
      ) : (
        <>
          {trade.myReport && (
            <>
              <h3 className="font-medium">{t('trade.yourChecks')}</h3>
              <RuleReport report={trade.myReport} names={names} />
            </>
          )}
          {mine ? (
            <>
              <p>{t(`trade.request.${mine.state}`)}</p>
              <button
                type="button"
                disabled={busy}
                className={outlineButton}
                onClick={() => {
                  actions.withdraw(mine.id);
                }}
              >
                {t('trade.withdraw')}
              </button>
            </>
          ) : (
            open && (
              <>
                <button
                  type="button"
                  disabled={busy || (!trade.canRequest && !unexplained)}
                  aria-disabled={unexplained || undefined}
                  aria-describedby={unexplained ? hintId : undefined}
                  className={outlineButton}
                  onClick={() => {
                    if (trade.canRequest) {
                      actions.ask(l.id);
                    }
                  }}
                >
                  {t('trade.ask')}
                </button>
                {unexplained && (
                  <p id={hintId} className="text-sm">
                    {t('trade.cannotRequest')}
                  </p>
                )}
              </>
            )
          )}
        </>
      )}
    </div>
  );
}
