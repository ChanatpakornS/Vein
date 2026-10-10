'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useClearRule,
  useSetRule,
  type Rule,
  type RuleChange,
  type RuleSeverity,
} from '../api/rules';
import { ErrorMessage } from '../components/ErrorMessage';
import { useFocusOnOpen } from '../components/useFocusOnOpen';

const severities: RuleSeverity[] = ['block', 'override', 'warn', 'off'];

// maxQuotaLines is the most lines a shift-type quota has, as the API
// allows.
const maxQuotaLines = 10;

// A QuotaLine is one line of the shift-type quota as the form edits it:
// its codes joined with +, and its most days a month.
type QuotaLine = { codes: string; max: number };

// RuleForm changes one rule of a track at a unit, for the unit and the
// units below it, and can lock it so they cannot change it (AC-43). It
// starts from the unit's own value, or the value it has from above. A
// value of the unit's own can be removed, so the unit has the value from
// above again. Hours are entered as hours and minutes, since a limit is
// exact to the minute (AC-46).
export function RuleForm(props: {
  trackId: string;
  unitId: string;
  rule: Rule;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const set = useSetRule();
  const clear = useClearRule();
  const { rule } = props;
  const start = rule.own ?? rule;
  const [severity, setSeverity] = useState<RuleSeverity>(start.severity ?? 'block');
  const [hours, setHours] = useState(Math.floor((start.limit ?? 0) / 60));
  const [minutes, setMinutes] = useState((start.limit ?? 0) % 60);
  const [count, setCount] = useState(start.limit ?? 0);
  const [lines, setLines] = useState<QuotaLine[]>(
    (start.quotas ?? []).map((q) => ({ codes: q.codes.join('+'), max: q.max })),
  );
  const [on, setOn] = useState(start.on ?? false);
  const [locked, setLocked] = useState(rule.own?.locked ?? false);
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const ids = { severity: useId(), hours: useId(), minutes: useId(), count: useId() };
  const name = t(`rules.name.${rule.rule}`);
  const inHours = rule.rule === 'rest' || rule.rule === 'duty' || rule.rule === 'week';
  const toggle = rule.rule === 'reason' || rule.rule === 'on_top';
  const whole = (n: number) => (Number.isNaN(n) ? 0 : n);
  const body = (): RuleChange => {
    if (toggle) {
      return { on, locked };
    }
    if (rule.rule === 'type_quota') {
      const quotas = lines.map((l) => ({
        codes: l.codes.split('+').map((c) => c.trim()),
        max: whole(l.max),
      }));
      return { severity, quotas, locked };
    }
    const limit = inHours ? whole(hours) * 60 + whole(minutes) : whole(count);
    return { severity, limit, locked };
  };
  const target = { trackId: props.trackId, unitId: props.unitId, rule: rule.rule };
  const busy = set.isPending || clear.isPending;
  const number = (value: number) => (Number.isNaN(value) ? '' : value);
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        clear.reset();
        set.mutate({ ...target, body: body() }, { onSuccess: props.onDone });
      }}
    >
      <h2 ref={heading} tabIndex={-1} className="font-semibold">
        {t('rules.form.title', { rule: name })}
      </h2>
      {inHours && (
        <div className="flex gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.hours} className="font-medium">
              {t('rules.form.hours')}
            </label>
            <input
              id={ids.hours}
              type="number"
              min={0}
              max={Math.floor((rule.max ?? 0) / 60)}
              required
              value={number(hours)}
              className="w-24 rounded border border-slate-400 px-3 py-2"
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
              value={number(minutes)}
              className="w-24 rounded border border-slate-400 px-3 py-2"
              onChange={(e) => {
                setMinutes(e.target.valueAsNumber);
              }}
            />
          </div>
        </div>
      )}
      {(rule.rule === 'days' || rule.rule === 'trade_quota') && (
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
            value={number(count)}
            className="w-24 rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              setCount(e.target.valueAsNumber);
            }}
          />
        </div>
      )}
      {rule.rule === 'type_quota' && (
        <QuotaLines
          lines={lines}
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
            className="rounded border border-slate-400 px-3 py-2"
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
      <ErrorMessage error={set.error ?? clear.error} />
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={busy} className="rounded bg-slate-800 px-4 py-2 text-white">
          {t('rules.form.save')}
        </button>
        {rule.own && (
          <button
            type="button"
            disabled={busy}
            className="rounded border border-slate-400 px-4 py-2"
            onClick={() => {
              set.reset();
              clear.mutate(target, { onSuccess: props.onDone });
            }}
          >
            {t('rules.form.inherit')}
          </button>
        )}
        <button
          type="button"
          className="rounded border border-slate-400 px-4 py-2"
          onClick={props.onDone}
        >
          {t('rules.form.cancel')}
        </button>
      </div>
    </form>
  );
}

// QuotaLines edits the lines of the shift-type quota: each line's codes,
// joined with +, and its most days a month.
function QuotaLines(props: { lines: QuotaLine[]; onChange: (lines: QuotaLine[]) => void }) {
  const { t } = useTranslation();
  const base = useId();
  const change = (i: number, line: Partial<QuotaLine>) => {
    props.onChange(props.lines.map((l, j) => (i === j ? { ...l, ...line } : l)));
  };
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="font-medium">{t('rules.form.quota')}</legend>
      {props.lines.map((l, i) => {
        const n = i + 1;
        return (
          <div key={i} className="flex flex-wrap items-end gap-2">
            <div className="flex flex-col gap-1">
              <label htmlFor={`${base}-codes-${String(n)}`}>{t('rules.form.codes', { n })}</label>
              <input
                id={`${base}-codes-${String(n)}`}
                required
                value={l.codes}
                className="w-32 rounded border border-slate-400 px-3 py-2"
                onChange={(e) => {
                  change(i, { codes: e.target.value });
                }}
              />
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor={`${base}-max-${String(n)}`}>{t('rules.form.max', { n })}</label>
              <input
                id={`${base}-max-${String(n)}`}
                type="number"
                min={0}
                max={31}
                required
                value={Number.isNaN(l.max) ? '' : l.max}
                className="w-24 rounded border border-slate-400 px-3 py-2"
                onChange={(e) => {
                  change(i, { max: e.target.valueAsNumber });
                }}
              />
            </div>
            <button
              type="button"
              className="rounded border border-slate-400 px-3 py-2"
              onClick={() => {
                props.onChange(props.lines.filter((_, j) => j !== i));
              }}
            >
              {t('rules.form.removeLine', { n })}
            </button>
          </div>
        );
      })}
      <button
        type="button"
        disabled={props.lines.length >= maxQuotaLines}
        className="self-start rounded border border-slate-400 px-3 py-2"
        onClick={() => {
          props.onChange([...props.lines, { codes: '', max: 0 }]);
        }}
      >
        {t('rules.form.addLine')}
      </button>
    </fieldset>
  );
}
