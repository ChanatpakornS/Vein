'use client';

import { useSearchParams } from 'next/navigation';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import { ApiError } from '@/lib/api/client';
import { reportOf } from '@/lib/api/trades';
import { useCandidates, useReassign } from './api';
import type { Report } from '@/lib/api/types';
import { isID, useVein, veinLink } from '@/lib/api/veins';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { RuleReport, type Names } from '@/components/ui/RuleReport';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { ShiftTimes } from '@/components/ui/ShiftTimes';
import { Button } from '@/components/ui/Button';
import { Card, cardClass, cardTitleClass } from '@/components/ui/Card';
import { checkClass, controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { Screen } from '@/components/ui/Screen';
import { useFocusOnError } from '@/lib/useFocusOnError';
import { formatDate, isTimeZone } from '@/lib/i18n/format';

// maxReason is the API's limit on a reassignment's reason.
const maxReason = 500;

// reach are the eligibility checks no override passes: a person of
// another track, or one whose memberships do not reach the shift.
const reach = new Set(['track', 'boundary', 'level']);

// fixedBy is why no override lets report's person take the shift: an
// overlapping shift, or being out of reach; null when an override may.
function fixedBy(report: Report): 'overlap' | 'outOfReach' | null {
  const failing = report.results.filter((r) => !r.passed);
  if (failing.some((r) => r.rule === 'overlap')) {
    return 'overlap';
  }
  if (failing.some((r) => r.rule === 'eligibility' && reach.has(r.detail ?? ''))) {
    return 'outOfReach';
  }
  return null;
}

// ReassignScreen reassigns a shift inside its cutoff, which
// /shifts/reassign?id=… names (AC-40): the shift, and the people it may go
// to, best first, each with their results; the approver chooses one and
// gives a reason, which is asked for without asking the API when it is
// missing. A choice a check fails, Block included, is made with an
// override, which needs the Rule Override permission; one no override
// allows, such as a person on an overlapping shift, is greyed with a hint
// that says why. The screen owns the reassignment and its refusal, which
// shows with the checks it carries; done, focus moves to a line saying who
// holds the shift. It reads the query string, so its page renders it
// inside a Suspense boundary.
export function ReassignScreen() {
  const { t, i18n } = useTranslation();
  const shiftId = useSearchParams().get('id') ?? '';
  const vein = useVein(shiftId);
  const candidates = useCandidates(shiftId);
  const units = useUnits();
  const tracks = useTracks();
  const types = useShiftTypes();
  const reassign = useReassign();
  const [personId, setPersonId] = useState('');
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState<'person' | 'reason' | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const ids = {
    reason: useId(),
    missing: useId(),
    hint: useId(),
    person: useId(),
    report: useId(),
  };
  const reasonField = useRef<HTMLTextAreaElement>(null);
  const alert = useRef<HTMLParagraphElement>(null);
  useFocusOnError(reassign.error, () => alert.current);
  const status = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (done) {
      status.current?.focus();
    }
  }, [done]);
  const v = vein.data;
  const c = candidates.data;
  const chosen = c?.candidates.find((x) => x.person.id === personId);
  const fixed = chosen ? fixedBy(chosen.report) : null;
  const needsOverride =
    chosen !== undefined &&
    fixed === null &&
    (chosen.report.outcome === 'block' || chosen.report.outcome === 'override');
  const greyed = fixed !== null || (needsOverride && c?.mayOverride !== true);
  const hint = fixed ? t(`reassign.${fixed}`) : greyed ? t('decision.noOverride') : '';
  const failed = reportOf(reassign.error);
  const missingShift =
    !isID(shiftId) || (vein.error instanceof ApiError && vein.error.code === 'not_found');
  const zone = v?.timeZone ?? '';
  const names: Names = {
    units: units.data ?? [],
    tracks: tracks.data ?? [],
    trackId: v?.trackId ?? '',
  };
  return (
    <Screen
      back={{ href: isID(shiftId) ? veinLink(shiftId) : '/shifts', label: t('reassign.back') }}
      title={t('reassign.title')}
    >
      {missingShift ? (
        <p role="alert">{t('vein.notFound')}</p>
      ) : (
        !done && <ErrorMessage error={candidates.error ?? vein.error} />
      )}
      {candidates.isPending && candidates.fetchStatus !== 'idle' && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {v && isTimeZone(zone) && (
        <Card>
          <p className="flex flex-col gap-1">
            <span className="font-medium">{formatDate(v.date, i18n.language)}</span>
            <span className="flex flex-wrap items-center gap-2 tabular-nums">
              <ShiftBadge type={types.data?.find((st) => st.id === v.shiftTypeId)} />
              <ShiftTimes shift={v} zone={zone} />
            </span>
            <span>
              {v.holder ? t('reassign.holder', { name: v.holder.name }) : t('vein.vacancy')}
            </span>
          </p>
        </Card>
      )}
      {/* Empty, it takes no room; it stays in the page so what it says is read. */}
      <p
        ref={status}
        tabIndex={-1}
        role="status"
        className="rounded-control bg-success-soft px-4 py-3 text-success empty:sr-only"
      >
        {done && t('reassign.done', { name: done })}
      </p>
      {c && !done && (
        <form
          noValidate
          className={cardClass}
          onSubmit={(e) => {
            e.preventDefault();
            if (reassign.isPending || greyed) {
              return;
            }
            if (!chosen) {
              setMissing('person');
              return;
            }
            const given = reason.trim();
            if (given === '') {
              setMissing('reason');
              reasonField.current?.focus();
              return;
            }
            setMissing(null);
            reassign.reset();
            const name = chosen.person.name;
            reassign.mutate(
              { shiftId, personId, reason: given, ...(needsOverride ? { override: true } : {}) },
              {
                onSuccess: () => {
                  setDone(name);
                },
              },
            );
          }}
        >
          {/* A legend sits outside its fieldset's flex box, so the rows pad
              themselves away from it rather than take a gap. */}
          <fieldset className="flex flex-col">
            <legend className={cardTitleClass}>{t('reassign.choose')}</legend>
            {c.candidates.length === 0 && (
              <p className="py-2 text-muted-foreground">{t('reassign.none')}</p>
            )}
            {c.candidates.length > 0 && (
              <div className="flex flex-col divide-y divide-border">
                {c.candidates.map((x) => (
                  <div key={x.person.id} className="flex flex-col gap-1 py-2">
                    <label
                      htmlFor={`${ids.person}-${x.person.id}`}
                      className="flex min-h-11 items-center gap-3 font-medium"
                    >
                      <input
                        id={`${ids.person}-${x.person.id}`}
                        aria-describedby={`${ids.report}-${x.person.id}`}
                        type="radio"
                        name="person"
                        value={x.person.id}
                        checked={personId === x.person.id}
                        className={checkClass}
                        onChange={() => {
                          setPersonId(x.person.id);
                          if (missing === 'person') {
                            setMissing(null);
                          }
                        }}
                      />
                      <span className="min-w-0">{x.person.name}</span>
                    </label>
                    {/* ps-8 lines the checks up with the name, past the radio. */}
                    <div id={`${ids.report}-${x.person.id}`} className="ps-8">
                      <RuleReport report={x.report} names={names} theirs />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </fieldset>
          {missing === 'person' && (
            <p role="alert" className="font-medium text-danger">
              {t('reassign.choosePerson')}
            </p>
          )}
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.reason} className={labelClass}>
              {t('reassign.reason')}
            </label>
            <textarea
              id={ids.reason}
              ref={reasonField}
              required
              maxLength={maxReason}
              aria-invalid={missing === 'reason' || undefined}
              aria-describedby={missing === 'reason' ? ids.missing : undefined}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
                if (missing === 'reason') {
                  setMissing(null);
                }
              }}
              className={controlClass}
            />
            {missing === 'reason' && (
              <p id={ids.missing} role="alert" className="font-medium text-danger">
                {t('error.reason_required')}
              </p>
            )}
          </div>
          {needsOverride && !greyed && <Notice tone="warning">{t('reassign.override')}</Notice>}
          {hint && (
            <p id={ids.hint} className="text-sm">
              {hint}
            </p>
          )}
          <ErrorMessage
            error={reassign.error}
            ref={alert}
            {...(failed ? {} : { scope: 'trade.noReport' })}
          />
          {failed && <RuleReport report={failed} names={names} theirs />}
          <Button
            type="submit"
            disabled={reassign.isPending && !greyed}
            aria-disabled={greyed || undefined}
            aria-describedby={hint ? ids.hint : undefined}
            className="self-start"
          >
            {needsOverride ? t('reassign.submitOverride') : t('reassign.submit')}
          </Button>
        </form>
      )}
    </Screen>
  );
}
