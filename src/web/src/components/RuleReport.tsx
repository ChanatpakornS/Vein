'use client';

import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { Report, RuleResult } from '../api/trades';

// RuleReport shows a check's outcome, its symbol and words (AC-29: pass,
// warnings, needs an override; AC-41: blocked), and, expandable, every
// failing check with its limit and actual value (AC-25, AC-42). A blocked
// or overridable report opens with its detail shown.
export function RuleReport({ report }: { report: Report }) {
  const { t } = useTranslation();
  const failing = report.results.filter((r) => !r.passed);
  return (
    <div className="flex flex-col gap-1">
      <p>{t(`trade.outcome.${report.outcome}`)}</p>
      {failing.length > 0 && (
        <details open={report.outcome === 'block' || report.outcome === 'override'}>
          <summary className="cursor-pointer text-sm">{t('trade.detail')}</summary>
          <ul className="ms-4 list-disc text-sm">
            {failing.map((r, i) => (
              <li key={i}>{failureText(t, r)}</li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

// failureText is one failing check in words: an eligibility check by what
// failed, any other by its limit and the actual value, a shift-type quota
// with its codes, and for the holder when it is the holder's (the quotas).
function failureText(t: TFunction, r: RuleResult): string {
  const name = t(`trade.rule.${r.rule}`, { defaultValue: r.rule });
  const rule = r.rule === 'type_quota' && r.detail ? `${name} (${r.detail})` : name;
  const text =
    r.rule === 'eligibility'
      ? t('trade.failedCheck', {
          rule,
          check: t(`trade.check.${r.detail ?? 'other'}`, { defaultValue: t('trade.check.other') }),
        })
      : t('trade.failed', {
          rule,
          actual: amount(t, r.actual, r.measure),
          limit: amount(t, r.limit, r.measure),
        });
  return r.side === 'holder' ? t('trade.forHolder', { text }) : text;
}

// amount is a limit or an actual value in words: minutes as hours, to a
// tenth, a count as it is.
function amount(t: TFunction, value: string | undefined, measure: RuleResult['measure']): string {
  const n = Number(value);
  if (value === undefined || value === '' || Number.isNaN(n)) {
    return '—';
  }
  if (measure === 'minutes') {
    return t('trade.hours', { count: Math.round((n / 60) * 10) / 10 });
  }
  return String(n);
}
