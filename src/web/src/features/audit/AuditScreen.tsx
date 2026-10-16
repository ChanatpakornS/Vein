'use client';

import type { TFunction } from 'i18next';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useUnits } from '@/lib/api/reference';
import { useAuditEvents } from './api';
import type { AuditEvent } from '@/lib/api/types';
import { useOrg, useSession } from '@/lib/api/queries';
import { holds } from '@/lib/api/permissions';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { Card, cardClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { Screen } from '@/components/ui/Screen';
import { formatInstant, isDate, isTimeZone } from '@/lib/i18n/format';
import { useQueryParams } from '@/lib/useQueryParams';

// AuditScreen is the audit log (AC-50): who did what, to what, from which
// values to which, and when, newest first, a page at a time. An Org Admin
// reads every event; an approver, those of the units where they hold
// audit.view, and the units below. The person narrows it to a unit, a
// range of days (the last 7 by default, at most 42) and an action or its
// family, such as listing; the choice lives in the URL. It reads the query
// string, so its page wraps it in <Suspense>. The events are a list, not a
// table, so a long Thai name or reason wraps on a phone rather than pushing
// the page sideways.
export function AuditScreen() {
  const { t } = useTranslation();
  const session = useSession();
  const reader = holds(session.data, 'audit.view');
  return (
    <Screen back={{ href: '/', label: t('audit.home') }} title={t('audit.title')}>
      <ErrorMessage error={session.error} />
      {session.isPending && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {session.data && (reader ? <Log /> : <Notice>{t('audit.notReader')}</Notice>)}
    </Screen>
  );
}

// Filter is what the reader narrows the log to: a unit, a range of days
// and an action, each '' when left out.
type Filter = { unit: string; from: string; to: string; action: string };

// backwards reports whether f's range ends before it starts.
function backwards(f: Filter): boolean {
  return f.from !== '' && f.to !== '' && f.from > f.to;
}

// Log is the filter and the events, which only a reader asks for. The
// form holds a draft of the filter, which Show applies whole, from the
// newest events; whenever the URL moves, the form shows what it applies.
function Log() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useQueryParams(['unit', 'from', 'to', 'action', 'before']);
  const applied: Filter = {
    unit: params.unit,
    from: isDate(params.from) ? params.from : '',
    to: isDate(params.to) ? params.to : '',
    action: params.action,
  };
  const url = [applied.unit, applied.from, applied.to, applied.action, params.before].join('\n');
  const [shown, setShown] = useState(url);
  const [draft, setDraft] = useState(applied);
  const [refused, setRefused] = useState(false);
  if (shown !== url) {
    setShown(url);
    setDraft(applied);
    setRefused(false);
  }
  const inverted = backwards(applied);
  const org = useOrg();
  const units = useUnits();
  const events = useAuditEvents({ ...applied, before: params.before }, !inverted);
  const zone = org.data?.timeZone ?? '';
  const ids = { from: useId(), to: useId(), action: useId() };
  const results = useRef<HTMLElement>(null);
  const list = events.data?.events ?? [];
  // page shows the page before the event before, or the newest with '',
  // and keeps the keyboard on the events rather than on a button that
  // may go.
  const page = (before: string) => {
    setParams({ before });
    results.current?.focus();
  };
  return (
    <>
      <form
        className={cardClass}
        onSubmit={(e) => {
          e.preventDefault();
          const next = {
            unit: draft.unit,
            from: isDate(draft.from) ? draft.from : '',
            to: isDate(draft.to) ? draft.to : '',
            action: draft.action.trim(),
          };
          if (backwards(next)) {
            setRefused(true);
            return;
          }
          setRefused(false);
          setParams({ ...next, before: '' });
        }}
      >
        {/* One column on a phone, two side by side on a wider screen. */}
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {units.data && (
            <UnitSelect
              label={t('audit.unit')}
              none={t('audit.allUnits')}
              units={units.data}
              value={draft.unit}
              onChange={(unit) => {
                setDraft({ ...draft, unit });
              }}
            />
          )}
          <div className="flex min-w-0 flex-col gap-1">
            <label htmlFor={ids.from} className={labelClass}>
              {t('audit.from')}
            </label>
            <input
              id={ids.from}
              type="date"
              value={draft.from}
              className={controlClass}
              onChange={(e) => {
                setDraft({ ...draft, from: e.target.value });
              }}
            />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <label htmlFor={ids.to} className={labelClass}>
              {t('audit.to')}
            </label>
            <input
              id={ids.to}
              type="date"
              value={draft.to}
              className={controlClass}
              onChange={(e) => {
                setDraft({ ...draft, to: e.target.value });
              }}
            />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <label htmlFor={ids.action} className={labelClass}>
              {t('audit.action')}
            </label>
            <input
              id={ids.action}
              value={draft.action}
              placeholder={t('audit.actionExample')}
              className={controlClass}
              onChange={(e) => {
                setDraft({ ...draft, action: e.target.value });
              }}
            />
          </div>
        </div>
        {(refused || inverted) && (
          <Notice tone="danger" role="alert">
            {t('audit.backwards')}
          </Notice>
        )}
        <Button type="submit" className="self-start">
          {t('audit.show')}
        </Button>
      </form>
      <ErrorMessage error={units.error} />
      <ErrorMessage error={events.error} />
      {(org.isError || (org.data && !isTimeZone(zone))) && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('audit.rawTimes')}
        </p>
      )}
      <section
        ref={results}
        tabIndex={-1}
        aria-label={t('audit.found')}
        className="flex flex-col gap-3"
      >
        {(events.isLoading || events.isPlaceholderData) && (
          <p role="status" className="text-muted-foreground">
            {t('app.loading')}
          </p>
        )}
        {events.data && !events.isPlaceholderData && list.length === 0 && (
          <p role="status" className="text-muted-foreground">
            {t('audit.none')}
          </p>
        )}
        {list.length > 0 && (
          <Card flush>
            <ol aria-label={t('audit.events')} className="flex flex-col divide-y divide-border">
              {list.map((e) => (
                <li key={e.id} className="flex min-w-0 flex-col gap-1 px-4 py-3">
                  <span className="text-sm text-muted-foreground tabular-nums">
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
          </Card>
        )}
        {/* The paging bar takes no room when it has no button. */}
        <div className="flex flex-wrap gap-3 empty:hidden">
          {params.before && (
            <Button
              variant="outline"
              size="tight"
              onClick={() => {
                page('');
              }}
            >
              {t('audit.newest')}
            </Button>
          )}
          {events.data?.more && list.length > 0 && (
            <Button
              variant="outline"
              size="tight"
              onClick={() => {
                const last = list[list.length - 1];
                if (last) {
                  page(last.id);
                }
              }}
            >
              {t('audit.older')}
            </Button>
          )}
        </div>
      </section>
    </>
  );
}

// actorName is who acted: a person by their name as it was, or Vein itself,
// or the server's operator.
function actorName(e: AuditEvent, t: TFunction): string {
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
// its value after, an override's reason among them (AC-37, AC-50). A field
// it knows it names in the reader's language, any other as the API sent it.
function Changes({ event }: { event: AuditEvent }) {
  const { t, i18n } = useTranslation();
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
          <dt className="text-muted-foreground">
            {i18n.exists(`audit.field.${f}`) ? t(`audit.field.${f}`) : f}
          </dt>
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
