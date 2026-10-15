'use client';

import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { Track, Unit } from '@/lib/api/types';
import type { Report, RuleResult } from '@/lib/api/types';

// Names is what turns an eligibility check's values into words: the
// organisation's units and tracks, and the track of the shift, whose ranks
// name its rank levels (AC-25).
export type Names = {
  units: readonly Unit[];
  tracks: readonly Track[];
  trackId: string;
};

// tones tint an outcome by what it means: green passes, amber passes with a
// warning or needs an override, red is refused. Its words and symbol say
// the same, so colour is never the only signal.
const tones: Record<Report['outcome'], string> = {
  pass: 'bg-success-soft text-success',
  warn: 'bg-warning-soft text-warning',
  override: 'bg-warning-soft text-warning',
  block: 'bg-danger-soft text-danger',
};

// RuleReport shows a check's outcome, its symbol and words (AC-29: pass,
// warnings, needs an override; AC-41: blocked), and, expandable, every
// failing check with its limit and actual value (AC-25, AC-42). A blocked
// or overridable report opens with its detail shown. An approver reads
// another person's report (theirs), whose eligibility checks name that
// person rather than the reader (AC-38, AC-40).
export function RuleReport({
  report,
  names,
  theirs = false,
}: {
  report: Report;
  names: Names;
  theirs?: boolean;
}) {
  const { t } = useTranslation();
  const failing = report.results.filter((r) => !r.passed);
  return (
    <div className="flex flex-col gap-1">
      <p
        className={`self-start rounded-control px-2 py-0.5 text-sm font-medium ${tones[report.outcome]}`}
      >
        {t(`trade.outcome.${report.outcome}`)}
      </p>
      {failing.length > 0 && (
        <details open={report.outcome === 'block' || report.outcome === 'override'}>
          <summary className="inline-flex min-h-11 cursor-pointer items-center gap-1 text-sm font-medium text-primary">
            {t('trade.detail')}
          </summary>
          <ul className="ms-5 flex list-disc flex-col gap-1 text-sm">
            {failing.map((r, i) => (
              <li key={i}>{failureText(t, r, names, theirs)}</li>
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
// it is the holder's (the quotas). An eligibility check of theirs reads
// trade.theirCheck rather than the reader's trade.check.
function failureText(t: TFunction, r: RuleResult, names: Names, theirs: boolean): string {
  const checks = theirs ? 'trade.theirCheck' : 'trade.check';
  const name = t(`trade.rule.${r.rule}`, { defaultValue: r.rule });
  const rule = r.rule === 'type_quota' && r.detail ? `${name} (${r.detail})` : name;
  const text =
    r.rule === 'eligibility'
      ? t('trade.failedCheck', {
          rule,
          check: t(`${checks}.${r.detail ?? 'other'}`, { defaultValue: t(`${checks}.other`) }),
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
