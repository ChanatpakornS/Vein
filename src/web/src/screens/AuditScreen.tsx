'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useUnits } from '../api/admin';
import { useAuditEvents, type AuditEvent } from '../api/audit';
import { useOrg, useSession } from '../api/queries';
import { holds } from '../api/trades';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';
import { formatInstant, isDate, isTimeZone } from '../i18n/format';
import { useQueryParams } from './useQueryParams';

// AuditScreen is the audit log (AC-50): who did what, to what, from which
// values to which, and when, newest first, a page at a time. An Org Admin
// reads every event; an approver, those of the units where they hold
// audit.view, and the units below. The person narrows it to a unit, a
// range of days (the last 7 by default, at most 42) and an action or its
// family, such as listing; the choice lives in the URL. It reads the query
// string, so its page wraps it in <Suspense>. Its colours are role classes
// only (primary, input, background, border, muted-foreground), never
// palette steps, so the hospital's colours set them in one place; it can
// take the shared Button and Card once those land.
export function AuditScreen() {
  const { t } = useTranslation();
  const session = useSession();
  const reader = holds(session.data, 'audit.view');
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('audit.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('audit.title')}</h1>
      <ErrorMessage error={session.error} />
      {session.isPending && <p role="status">{t('app.loading')}</p>}
      {session.data && (reader ? <Log /> : <p>{t('audit.notReader')}</p>)}
    </section>
  );
}

const fieldClass = 'self-start rounded border border-input bg-background px-2 py-1';

// Log is the filter and the events, which only a reader asks for.
function Log() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useQueryParams(['unit', 'from', 'to', 'action', 'before']);
  const [draft, setDraft] = useState({ from: params.from, to: params.to, action: params.action });
  const org = useOrg();
  const units = useUnits();
  const events = useAuditEvents(params);
  const zone = org.data?.timeZone ?? '';
  const ids = { from: useId(), to: useId(), action: useId() };
  const list = events.data?.events ?? [];
  return (
    <>
      <form
        className="flex flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setParams({
            from: isDate(draft.from) ? draft.from : '',
            to: isDate(draft.to) ? draft.to : '',
            action: draft.action.trim(),
            before: '',
          });
        }}
      >
        {units.data && (
          <UnitSelect
            label={t('audit.unit')}
            none={t('audit.allUnits')}
            units={units.data}
            value={params.unit}
            onChange={(unit) => {
              setParams({ unit, before: '' });
            }}
          />
        )}
        <label htmlFor={ids.from}>{t('audit.from')}</label>
        <input
          id={ids.from}
          type="date"
          value={draft.from}
          className={fieldClass}
          onChange={(e) => {
            setDraft({ ...draft, from: e.target.value });
          }}
        />
        <label htmlFor={ids.to}>{t('audit.to')}</label>
        <input
          id={ids.to}
          type="date"
          value={draft.to}
          className={fieldClass}
          onChange={(e) => {
            setDraft({ ...draft, to: e.target.value });
          }}
        />
        <label htmlFor={ids.action}>{t('audit.action')}</label>
        <input
          id={ids.action}
          value={draft.action}
          placeholder="listing"
          className={fieldClass}
          onChange={(e) => {
            setDraft({ ...draft, action: e.target.value });
          }}
        />
        <button
          type="submit"
          className="self-start rounded border border-primary bg-primary px-4 py-2 font-semibold text-primary-foreground"
        >
          {t('audit.show')}
        </button>
      </form>
      <ErrorMessage error={events.error ?? org.error ?? units.error} />
      {events.isPending && <p role="status">{t('app.loading')}</p>}
      {events.data && list.length === 0 && <p>{t('audit.none')}</p>}
      {list.length > 0 && (
        <ol aria-label={t('audit.events')} className="flex flex-col divide-y divide-border">
          {list.map((e) => (
            <li key={e.id} className="flex min-w-0 flex-col gap-1 py-2">
              <span className="text-sm text-muted-foreground">
                {isTimeZone(zone) ? formatInstant(e.at, zone, i18n.language) : e.at}
                {e.unitName ? ` · ${e.unitName}` : ''}
              </span>
              <span className="break-words">
                <span className="font-medium">{actorName(e, t)}</span>{' '}
                <code className="text-sm break-all">{e.action}</code> {e.target.label}
              </span>
              <Changes event={e} />
            </li>
          ))}
        </ol>
      )}
      <div className="flex flex-wrap gap-4">
        {params.before && (
          <button
            type="button"
            className="underline"
            onClick={() => {
              setParams({ before: '' });
            }}
          >
            {t('audit.newest')}
          </button>
        )}
        {events.data?.more && list.length > 0 && (
          <button
            type="button"
            className="underline"
            onClick={() => {
              setParams({ before: list[list.length - 1]?.id ?? '' });
            }}
          >
            {t('audit.older')}
          </button>
        )}
      </div>
    </>
  );
}

// actorName is who acted: a person by their name as it was, or Vein itself,
// or the server's operator.
function actorName(e: AuditEvent, t: (key: string) => string): string {
  switch (e.actor.kind) {
    case 'system':
      return t('audit.vein');
    case 'operator':
      return t('audit.operator');
    default:
      return e.actor.name;
  }
}

// Changes lists the fields an event changed, each from its value before to
// its value after, an override's reason among them (AC-37, AC-50).
function Changes({ event }: { event: AuditEvent }) {
  const before = event.before;
  const after = event.after;
  const fields = [...new Set([...Object.keys(before), ...Object.keys(after)])].sort();
  if (fields.length === 0) {
    return null;
  }
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 text-sm">
      {fields.map((f) => (
        <div key={f} className="contents">
          <dt className="text-muted-foreground">{f}</dt>
          <dd className="break-words">{change(before[f], after[f])}</dd>
        </div>
      ))}
    </dl>
  );
}

// change is a field's value before and after: "before → after" when it
// had both, the new value when it was set, and "before →" when cleared.
function change(before: string | undefined, after: string | undefined): string {
  if (before !== undefined && after !== undefined) {
    return `${before} → ${after}`;
  }
  return after ?? `${before ?? ''} →`;
}
