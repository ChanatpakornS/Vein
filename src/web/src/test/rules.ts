import type { RuleProfile, RuleSettings } from '@/lib/api/types';
import { nursing } from './admin';

// defaultRules is the Nursing track's rules at unitId when nothing is set:
// the defaults of AC-44 for profile, with the bounds the API gives.
export function defaultRules(unitId: string, profile: RuleProfile = 'nursing'): RuleSettings {
  const medicine = profile === 'medicine';
  return {
    trackId: nursing.id,
    unitId,
    defaults: profile,
    rules: [
      {
        rule: 'rest',
        severity: 'block',
        limit: medicine ? 480 : 660,
        locked: false,
        min: 1,
        max: 2880,
      },
      {
        rule: 'duty',
        severity: 'block',
        limit: medicine ? 1440 : 720,
        locked: false,
        min: 1,
        max: 2880,
      },
      {
        rule: 'week',
        severity: 'override',
        limit: medicine ? 4800 : 3600,
        locked: false,
        min: 1,
        max: 10080,
      },
      { rule: 'days', severity: 'block', limit: 7, locked: false, min: 1, max: 31 },
      {
        rule: 'type_quota',
        severity: 'override',
        quotas: [{ codes: ['ช', 'บ'], max: 2 }],
        locked: false,
      },
      { rule: 'trade_quota', severity: 'override', limit: 4, locked: false, min: 0, max: 100 },
      { rule: 'reason', on: false, locked: false },
      { rule: 'on_top', on: true, locked: false },
    ],
  };
}
