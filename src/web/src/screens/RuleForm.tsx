'use client';

import type { TFunction } from 'i18next';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Rule, RuleChange, RuleSeverity } from '../api/rules';
import { ErrorMessage } from '../components/ErrorMessage';
import { useFocusOnOpen } from '../components/useFocusOnOpen';

const severities: RuleSeverity[] = ['block', 'override', 'warn', 'off'];

// The bounds of the shift-type quota, as the API checks them: how many
// lines, how many codes a line has, and its most days a month.
const maxQuotaLines = 10;
const maxQuotaCodes = 4;
const maxQuotaDays = 31;

// A QuotaLine is one line of the shift-type quota as the form edits it:
// its codes joined with +, and its most days a month. id keeps a line's
// fields its own when a line above it is removed.
type QuotaLine = { id: number; codes: string; max: number };

// LineErrors are what is wrong with a line of the quota, if anything.
type LineErrors = { codes?: string; max?: string };

// FormErrors are what the form refuses to send, by field.
type FormErrors = { limit?: string; noLines?: string; lines: Map<number, LineErrors> };

// hoursOf writes minutes as hours, and minutes when there are any.
export function hoursOf(t: TFunction, minutes: number): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0
    ? t('rules.value.hours', { hours })
    : t('rules.value.hoursMinutes', { hours, minutes: rest });
}

// codesOf splits a line's codes at +, trimmed, leaving out empty ones.
function codesOf(line: QuotaLine): string[] {
  return line.codes
    .split('+')
    .map((c) => c.trim())
    .filter((c) => c !== '');
}

// RuleForm changes one rule of a track at a unit, for the unit and the
// units below it, and can lock it so they cannot change it (AC-43). It
// starts from the unit's own value, or the value it has from above. A
// value of the unit's own can be removed, so the unit has the value from
// above again; when that value is locked, the form asks first, since the
// lock goes too. Hours are entered as hours and minutes, since a limit is
// exact to the minute (AC-46). The form refuses a blank field, a limit
// outside the rule's bounds and a quota the API would refuse, rather than
// send them. The screen owns the change, so a refusal outlives the form.
export function RuleForm(props: {
  rule: Rule;
  error: unknown;
  busy: boolean;
  onSave: (body: RuleChange) => void;
  onClear: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const { rule, busy } = props;
  const start = rule.own ?? rule;
  const [severity, setSeverity] = useState<RuleSeverity>(start.severity ?? 'block');
  const [hours, setHours] = useState(Math.floor((start.limit ?? 0) / 60));
  const [minutes, setMinutes] = useState((start.limit ?? 0) % 60);
  const [count, setCount] = useState(start.limit ?? 0);
  const [lines, setLines] = useState<QuotaLine[]>(
    (start.quotas ?? []).map((q, i) => ({ id: i, codes: q.codes.join('+'), max: q.max })),
  );
  const [on, setOn] = useState(start.on ?? false);
  const [locked, setLocked] = useState(rule.own?.locked ?? false);
  // tried is whether Save was pressed: what is wrong shows from then on.
  const [tried, setTried] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const ids = {
    title: useId(),
    severity: useId(),
    hours: useId(),
    minutes: useId(),
    count: useId(),
    limitError: useId(),
    inherit: useId(),
    lines: useId(),
  };
  const name = t(`rules.name.${rule.rule}`);
  const inHours = rule.rule === 'rest' || rule.rule === 'duty' || rule.rule === 'week';
  const inCount = rule.rule === 'days' || rule.rule === 'trade_quota';
  const toggle = rule.rule === 'reason' || rule.rule === 'on_top';
  const limit = inHours ? hours * 60 + minutes : count;

  // rangeText says the rule's bounds, or only that the value is outside
  // them when the API did not give both.
  const rangeText = () => {
    if (rule.min === undefined || rule.max === undefined) {
      return t('error.rule_limit_invalid');
    }
    const show = (n: number) => (inHours ? hoursOf(t, n) : String(n));
    return t('rules.form.limitRange', { min: show(rule.min), max: show(rule.max) });
  };

  // limitError is what is wrong with the limit the form holds, if anything.
  const limitError = (): string | undefined => {
    const fields = inHours ? [hours, minutes] : [count];
    if (fields.some((n) => Number.isNaN(n))) {
      return t('rules.form.required');
    }
    if (inHours && (minutes < 0 || minutes > 59)) {
      return t('rules.form.minutesRange');
    }
    const outside =
      !fields.every((n) => Number.isInteger(n) && n >= 0) ||
      (rule.min !== undefined && limit < rule.min) ||
      (rule.max !== undefined && limit > rule.max);
    return outside ? rangeText() : undefined;
  };

  // errorsOf is everything the form refuses to send.
  const errorsOf = (): FormErrors => {
    const errors: FormErrors = { lines: new Map() };
    if (inHours || inCount) {
      const e = limitError();
      if (e !== undefined) {
        errors.limit = e;
      }
    }
    if (rule.rule === 'type_quota') {
      if (lines.length === 0) {
        errors.noLines = t('rules.form.noLines');
      }
      lines.forEach((l, i) => {
        const n = i + 1;
        const codes = codesOf(l);
        const e: LineErrors = {};
        if (
          codes.length === 0 ||
          codes.length > maxQuotaCodes ||
          new Set(codes).size !== codes.length
        ) {
          e.codes = t('rules.form.codesInvalid', { n, codes: maxQuotaCodes });
        }
        if (!Number.isInteger(l.max) || l.max < 0 || l.max > maxQuotaDays) {
          e.max = t('rules.form.daysInvalid', { n, days: maxQuotaDays });
        }
        if (e.codes !== undefined || e.max !== undefined) {
          errors.lines.set(l.id, e);
        }
      });
    }
    return errors;
  };

  const errors: FormErrors = tried ? errorsOf() : { lines: new Map() };

  const body = (): RuleChange => {
    if (toggle) {
      return { on, locked };
    }
    if (rule.rule === 'type_quota') {
      return { severity, quotas: lines.map((l) => ({ codes: codesOf(l), max: l.max })), locked };
    }
    return { severity, limit, locked };
  };

  // firstInvalid is the id of the first field to fix.
  const firstInvalid = (e: FormErrors): string | undefined => {
    if (e.limit !== undefined) {
      if (!inHours) {
        return ids.count;
      }
      const minutesWrong = Number.isNaN(minutes) || minutes < 0 || minutes > 59;
      return !Number.isNaN(hours) && minutesWrong ? ids.minutes : ids.hours;
    }
    if (e.noLines !== undefined) {
      return `${ids.lines}-add`;
    }
    const [first] = e.lines;
    if (first === undefined) {
      return undefined;
    }
    const [id, line] = first;
    return `${ids.lines}-${line.codes === undefined ? 'max' : 'codes'}-${String(id)}`;
  };

  const number = (value: number) => (Number.isNaN(value) ? '' : value);
  const limitInvalid = errors.limit !== undefined;
  const describedBy = limitInvalid ? ids.limitError : undefined;
  return (
    <form
      aria-labelledby={ids.title}
      noValidate
      className="flex flex-col gap-3 rounded border border-border p-3"
      onSubmit={(e) => {
        e.preventDefault();
        setTried(true);
        const found = errorsOf();
        const invalid = firstInvalid(found);
        if (invalid !== undefined) {
          document.getElementById(invalid)?.focus();
          return;
        }
        props.onSave(body());
      }}
    >
      <h2 id={ids.title} ref={heading} tabIndex={-1} className="font-semibold">
        {t('rules.form.title', { rule: name })}
      </h2>
      {inHours && (
        <fieldset className="flex flex-col gap-2">
          <legend className="font-medium">{t('rules.form.limit')}</legend>
          <div className="flex gap-3">
            <div className="flex flex-col gap-1">
              <label htmlFor={ids.hours} className="font-medium">
                {t('rules.form.hours')}
              </label>
              <input
                id={ids.hours}
                type="number"
                min={0}
                max={rule.max === undefined ? undefined : Math.floor(rule.max / 60)}
                required
                aria-invalid={limitInvalid}
                aria-describedby={describedBy}
                value={number(hours)}
                className="w-24 rounded border border-input px-3 py-2"
                onChange={(e) => {
                  setHours(e.target.valueAsNumber);
                }}
              />
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor={ids.minutes} className="font-medium">
                {t('rules.form.minutes')}
              </label>
              <input
                id={ids.minutes}
                type="number"
                min={0}
                max={59}
                required
                aria-invalid={limitInvalid}
                aria-describedby={describedBy}
                value={number(minutes)}
                className="w-24 rounded border border-input px-3 py-2"
                onChange={(e) => {
                  setMinutes(e.target.valueAsNumber);
                }}
              />
            </div>
          </div>
          <FieldError id={ids.limitError} text={errors.limit} />
        </fieldset>
      )}
      {inCount && (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.count} className="font-medium">
            {t(rule.rule === 'days' ? 'rules.form.days' : 'rules.form.trades')}
          </label>
          <input
            id={ids.count}
            type="number"
            min={rule.min}
            max={rule.max}
            required
            aria-invalid={limitInvalid}
            aria-describedby={describedBy}
            value={number(count)}
            className="w-24 rounded border border-input px-3 py-2"
            onChange={(e) => {
              setCount(e.target.valueAsNumber);
            }}
          />
          <FieldError id={ids.limitError} text={errors.limit} />
        </div>
      )}
      {rule.rule === 'type_quota' && (
        <QuotaLines
          base={ids.lines}
          lines={lines}
          errors={errors}
          busy={busy}
          onChange={(next) => {
            setLines(next);
          }}
        />
      )}
      {toggle ? (
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={on}
            onChange={(e) => {
              setOn(e.target.checked);
            }}
          />
          {t('rules.form.on')}
        </label>
      ) : (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.severity} className="font-medium">
            {t('rules.severity')}
          </label>
          <select
            id={ids.severity}
            value={severity}
            className="rounded border border-input px-3 py-2"
            onChange={(e) => {
              const s = severities.find((x) => x === e.target.value);
              if (s) {
                setSeverity(s);
              }
            }}
          >
            {severities.map((s) => (
              <option key={s} value={s}>
                {t(`rules.severities.${s}`)}
              </option>
            ))}
          </select>
        </div>
      )}
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={locked}
          onChange={(e) => {
            setLocked(e.target.checked);
          }}
        />
        {t('rules.form.lock')}
      </label>
      <ErrorMessage error={props.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          disabled={busy}
          className="rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover"
        >
          {t('rules.form.save')}
        </button>
        {rule.own && (
          <button
            id={ids.inherit}
            type="button"
            disabled={busy}
            className="rounded border border-input px-4 py-2"
            onClick={() => {
              if (rule.own?.locked) {
                setConfirming(true);
              } else {
                props.onClear();
              }
            }}
          >
            {t('rules.form.inherit')}
          </button>
        )}
        <button
          type="button"
          disabled={busy}
          className="rounded border border-input px-4 py-2"
          onClick={props.onCancel}
        >
          {t('rules.form.cancel')}
        </button>
      </div>
      {confirming && (
        <ClearConfirm
          busy={busy}
          onAnswer={(yes) => {
            setConfirming(false);
            document.getElementById(ids.inherit)?.focus();
            if (yes) {
              props.onClear();
            }
          }}
        />
      )}
    </form>
  );
}

// FieldError says what is wrong with a field, when anything is.
function FieldError(props: { id: string; text: string | undefined }) {
  if (props.text === undefined) {
    return null;
  }
  return (
    <p id={props.id} role="alert" className="text-danger">
      {props.text}
    </p>
  );
}

// ClearConfirm asks whether to remove the unit's own value when it is
// locked, since the lock goes with it and the units below can change the
// rule again. It takes focus when it appears.
function ClearConfirm(props: { busy: boolean; onAnswer: (yes: boolean) => void }) {
  const { t } = useTranslation();
  const question = useFocusOnOpen<HTMLParagraphElement>();
  return (
    <div className="flex flex-col gap-2">
      <p ref={question} tabIndex={-1}>
        {t('rules.form.clearLocked')}
      </p>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          disabled={props.busy}
          className="rounded border border-input px-3 py-1"
          onClick={() => {
            props.onAnswer(true);
          }}
        >
          {t('rules.form.clearYes')}
        </button>
        <button
          type="button"
          className="rounded border border-input px-3 py-1"
          onClick={() => {
            props.onAnswer(false);
          }}
        >
          {t('rules.form.clearNo')}
        </button>
      </div>
    </div>
  );
}

// QuotaLines edits the lines of the shift-type quota: each line's codes,
// joined with +, and its most days a month. Removing a line moves focus to
// the line that takes its place, or to Add a line when none does.
function QuotaLines(props: {
  base: string;
  lines: QuotaLine[];
  errors: FormErrors;
  busy: boolean;
  onChange: (lines: QuotaLine[]) => void;
}) {
  const { t } = useTranslation();
  const { base } = props;
  const addId = `${base}-add`;
  const noLinesId = `${base}-none`;
  const change = (id: number, line: Partial<QuotaLine>) => {
    props.onChange(props.lines.map((l) => (l.id === id ? { ...l, ...line } : l)));
  };
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="font-medium">{t('rules.form.quota')}</legend>
      {props.lines.map((l, i) => {
        const n = i + 1;
        const id = String(l.id);
        const e = props.errors.lines.get(l.id) ?? {};
        return (
          <div key={l.id} className="flex flex-col gap-1">
            <div className="flex flex-wrap items-end gap-2">
              <div className="flex flex-col gap-1">
                <label htmlFor={`${base}-codes-${id}`}>{t('rules.form.codes', { n })}</label>
                <input
                  id={`${base}-codes-${id}`}
                  required
                  aria-invalid={e.codes !== undefined}
                  aria-describedby={e.codes === undefined ? undefined : `${base}-codes-${id}-error`}
                  value={l.codes}
                  className="w-32 rounded border border-input px-3 py-2"
                  onChange={(ev) => {
                    change(l.id, { codes: ev.target.value });
                  }}
                />
              </div>
              <div className="flex flex-col gap-1">
                <label htmlFor={`${base}-max-${id}`}>{t('rules.form.max', { n })}</label>
                <input
                  id={`${base}-max-${id}`}
                  type="number"
                  min={0}
                  max={maxQuotaDays}
                  required
                  aria-invalid={e.max !== undefined}
                  aria-describedby={e.max === undefined ? undefined : `${base}-max-${id}-error`}
                  value={Number.isNaN(l.max) ? '' : l.max}
                  className="w-24 rounded border border-input px-3 py-2"
                  onChange={(ev) => {
                    change(l.id, { max: ev.target.valueAsNumber });
                  }}
                />
              </div>
              <button
                type="button"
                disabled={props.busy}
                className="rounded border border-input px-3 py-2"
                onClick={() => {
                  const next = props.lines[i + 1];
                  props.onChange(props.lines.filter((x) => x.id !== l.id));
                  document
                    .getElementById(next ? `${base}-codes-${String(next.id)}` : addId)
                    ?.focus();
                }}
              >
                {t('rules.form.removeLine', { n })}
              </button>
            </div>
            <FieldError id={`${base}-codes-${id}-error`} text={e.codes} />
            <FieldError id={`${base}-max-${id}-error`} text={e.max} />
          </div>
        );
      })}
      <button
        id={addId}
        type="button"
        disabled={props.busy || props.lines.length >= maxQuotaLines}
        aria-describedby={props.errors.noLines === undefined ? undefined : noLinesId}
        className="self-start rounded border border-input px-3 py-2"
        onClick={() => {
          const id = Math.max(-1, ...props.lines.map((l) => l.id)) + 1;
          props.onChange([...props.lines, { id, codes: '', max: 0 }]);
        }}
      >
        {t('rules.form.addLine')}
      </button>
      <FieldError id={noLinesId} text={props.errors.noLines} />
    </fieldset>
  );
}
