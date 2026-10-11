'use client';

import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import {
  reportOf,
  useCancelListing,
  usePick,
  useRelease,
  useRequestListing,
  useTrade,
  useWithdrawRequest,
  type Listing,
  type Trade,
} from '../api/trades';
import { formatInstant } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { RuleReport } from './RuleReport';
import { useFocusOnError } from './useFocusOnError';

const button = 'self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50';
const input = 'rounded border border-slate-400 px-2 py-1';

// maxOnTop and maxReason are the API's limits on a release (AC-26).
const maxOnTop = 100_000;
const maxReason = 500;

// TradePanel is a published shift's trading (AC-25 to AC-30): the holder
// releases it, with an on-top amount and a reason where its toggles ask
// (AC-26, AC-44), cancels the listing (AC-30), and picks a request from
// those shown with their results (AC-29); anyone else sees their own
// results before requesting it (AC-28), a greyed Request when a check
// blocks them (AC-25), and withdraws their request. A refusal shows in the
// reader's language, with the failing checks when it carries them (AC-41);
// the panel then shows the listing as it now is (AC-52). A shift whose
// panel the API does not answer, beyond the person's reach, shows none.
export function TradePanel({
  shiftId,
  zone,
  holder,
}: {
  shiftId: string;
  zone: string;
  holder: boolean;
}) {
  const { t, i18n } = useTranslation();
  const trade = useTrade(shiftId);
  const titleId = useId();
  if (trade.error instanceof ApiError && trade.error.code === 'not_found') {
    return null;
  }
  const tr = trade.data;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3">
      <h2 id={titleId} className="font-semibold">
        {t('trade.title')}
      </h2>
      <ErrorMessage error={trade.error} />
      {trade.isPending && trade.fetchStatus !== 'idle' && <p>{t('app.loading')}</p>}
      {tr && (
        <>
          <p className="text-sm text-slate-600">
            {t('trade.cutoff', { at: formatInstant(tr.cutoffAt, zone, i18n.language) })}
          </p>
          {tr.listing ? (
            <ListingView trade={tr} listing={tr.listing} holder={holder} />
          ) : tr.canRelease ? (
            <ReleaseForm trade={tr} />
          ) : (
            <p>{t('trade.notListed')}</p>
          )}
        </>
      )}
    </section>
  );
}

// ReleaseForm releases the holder's shift (AC-26): the on-top field only
// where it is on, and a reason that is required where the toggles say.
function ReleaseForm({ trade }: { trade: Trade }) {
  const { t } = useTranslation();
  const release = useRelease();
  const [onTop, setOnTop] = useState('');
  const [reason, setReason] = useState('');
  const ids = { onTop: useId(), reason: useId() };
  const alert = useRef<HTMLParagraphElement>(null);
  useFocusOnError(release.error, () => alert.current);
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        release.mutate({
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
            className={input}
          />
        </>
      )}
      <label htmlFor={ids.reason}>
        {trade.toggles.reasonRequired ? t('trade.reasonRequired') : t('trade.reason')}
      </label>
      <textarea
        id={ids.reason}
        maxLength={maxReason}
        required={trade.toggles.reasonRequired}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value);
        }}
        className={input}
      />
      <ErrorMessage error={release.error} ref={alert} />
      <button type="submit" disabled={release.isPending} className={button}>
        {t('trade.release')}
      </button>
    </form>
  );
}

// ListingView is a listed shift: its state and offer, then the holder's
// requests to pick from, or the person's own results and request.
function ListingView({
  trade,
  listing: l,
  holder,
}: {
  trade: Trade;
  listing: Listing;
  holder: boolean;
}) {
  const { t } = useTranslation();
  const cancel = useCancelListing();
  const pick = usePick();
  const ask = useRequestListing();
  const withdraw = useWithdrawRequest();
  const changes = [cancel, pick, ask, withdraw];
  const busy = changes.some((c) => c.isPending);
  const error = cancel.error ?? pick.error ?? ask.error ?? withdraw.error;
  const failed = reportOf(error);
  const alert = useRef<HTMLParagraphElement>(null);
  useFocusOnError(error, () => alert.current);
  // forget clears every change's last refusal, so only the newest shows.
  const forget = () => {
    for (const c of changes) {
      c.reset();
    }
  };
  const mine = trade.myRequest;
  const open = l.state === 'open';
  return (
    <div className="flex flex-col gap-3">
      <p>{t(`trade.state.${l.state}`)}</p>
      {l.onTop !== undefined && <p>{t('trade.offer', { amount: l.onTop })}</p>}
      {l.reason && <p className="text-sm">{t('trade.because', { reason: l.reason })}</p>}
      <ErrorMessage error={error} ref={alert} />
      {failed && <RuleReport report={failed} />}
      {holder ? (
        <>
          <h3 className="font-medium">{t('trade.requests')}</h3>
          <ul className="flex flex-col divide-y">
            {trade.requests.map((r) => (
              <li key={r.id} className="flex flex-col gap-1 py-2">
                <span className="font-medium">{r.requester.name}</span>
                {r.report && <RuleReport report={r.report} />}
                {r.state === 'picked' && <span className="text-sm">{t('trade.picked')}</span>}
                {open && (
                  <button
                    type="button"
                    disabled={busy || r.report?.outcome === 'block'}
                    className={button}
                    onClick={() => {
                      forget();
                      pick.mutate({ listingId: l.id, requestId: r.id });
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
              className={button}
              onClick={() => {
                forget();
                cancel.mutate(l.id);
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
              <RuleReport report={trade.myReport} />
            </>
          )}
          {mine ? (
            <>
              <p>{t(`trade.request.${mine.state}`)}</p>
              <button
                type="button"
                disabled={busy}
                className={button}
                onClick={() => {
                  forget();
                  withdraw.mutate(mine.id);
                }}
              >
                {t('trade.withdraw')}
              </button>
            </>
          ) : (
            open && (
              <button
                type="button"
                disabled={!trade.canRequest || busy}
                className={button}
                onClick={() => {
                  forget();
                  ask.mutate(l.id);
                }}
              >
                {t('trade.ask')}
              </button>
            )
          )}
        </>
      )}
    </div>
  );
}
