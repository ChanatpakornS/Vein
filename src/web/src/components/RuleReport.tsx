'use client';

import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { Track, Unit } from '../api/admin';
import type { Report, RuleResult } from '../api/trades';

// Names is what turns an eligibility check's values into words: the
// organisation's units and tracks, and the track of the shift, whose ranks
// name its rank levels (AC-25).
export type Names = {
  units: readonly Unit[];
  tracks: readonly Track[];
  trackId: string;
};

// RuleReport shows a check's outcome, its symbol and words (AC-29: pass,
// warnings, needs an override; AC-41: blocked), and, expandable, every
// failing check with its limit and actual value (AC-25, AC-42). A blocked
// or overridable report opens with its detail shown.
export function RuleReport({ report, names }: { report: Report; names: Names }) {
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
              <li key={i}>{failureText(t, r, names)}</li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

// failureText is one failing check in words, with its actual value and its
// limit: an eligibility check by what failed, its values named, any other
// by its rule, a shift-type quota with its codes, and for the holder when
// it is the holder's (the quotas).
function failureText(t: TFunction, r: RuleResult, names: Names): string {
  const name = t(`trade.rule.${r.rule}`, { defaultValue: r.rule });
  const rule = r.rule === 'type_quota' && r.detail ? `${name} (${r.detail})` : name;
  const text =
    r.rule === 'eligibility'
      ? t('trade.failedCheck', {
          rule,
          check: t(`trade.check.${r.detail ?? 'other'}`, { defaultValue: t('trade.check.other') }),
          actual: eligibilityValue(t, r.detail, r.actual, names),
          limit: eligibilityValue(t, r.detail, r.limit, names),
        })
      : t('trade.failed', {
          rule,
          actual: amount(t, r.actual, r.measure),
          limit: amount(t, r.limit, r.measure),
        });
  return r.side === 'holder' ? t('trade.forHolder', { text }) : text;
}

// eligibilityValue is one value of a failed eligibility check in words, as
// the API gives it for each check: a track by its name, a trading boundary
// and the shift's unit by their names, a rank level by the name of the
// shift's track's rank at that level, and a unit's depth as its level. A
// value the reader's data does not name reads as ?, and none as —.
function eligibilityValue(
  t: TFunction,
  check: string | undefined,
  value: string | undefined,
  names: Names,
): string {
  if (value === undefined || value === '') {
    return '—';
  }
  switch (check) {
    case 'track':
      return names.tracks.find((tr) => tr.id === value)?.name ?? '?';
    case 'boundary':
      return names.units.find((u) => u.id === value)?.name ?? '?';
    case 'rank': {
      const ranks = names.tracks.find((tr) => tr.id === names.trackId)?.ranks ?? [];
      return ranks.find((rk) => String(rk.level) === value)?.name ?? value;
    }
    case 'level':
      return t('trade.depth', { depth: value });
    default:
      return value;
  }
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
