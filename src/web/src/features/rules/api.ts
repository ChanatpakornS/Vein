import { useQuery } from '@tanstack/react-query';
import { useChange } from '@/lib/api/mutations';
import { api, unwrap } from '@/lib/api/client';
import type { RuleChange, RuleName, RuleProfile } from '@/lib/api/types';

// ruleKeys are the query keys of the rule settings (Plan 7): every view of
// a track's rules at a unit starts with all, so a change reloads them all.
export const ruleKeys = {
  all: ['rules'] as const,
  at: (trackId: string, unitId: string) => ['rules', trackId, unitId] as const,
};

// useRules is a track's rules at a unit (AC-43, AC-44); it waits for both.
export function useRules(trackId: string, unitId: string) {
  return useQuery({
    queryKey: ruleKeys.at(trackId, unitId),
    queryFn: async () =>
      unwrap(await api.GET('/rules', { params: { query: { trackId, unitId } } })),
    enabled: trackId !== '' && unitId !== '',
  });
}

// useSetRuleDefaults starts a track from the Nursing or the Medicine
// defaults (AC-44).
export function useSetRuleDefaults() {
  return useChange(
    ruleKeys.all,
    async ({ trackId, defaults }: { trackId: string; defaults: RuleProfile }) =>
      unwrap(
        await api.PUT('/rules/{trackId}/defaults', {
          params: { path: { trackId } },
          body: { defaults },
        }),
      ),
  );
}

// useSetRule sets a rule of a track at a unit, for the unit and its
// subtree, locked or not (AC-43).
export function useSetRule() {
  return useChange(
    ruleKeys.all,
    async ({
      trackId,
      unitId,
      rule,
      body,
    }: {
      trackId: string;
      unitId: string;
      rule: RuleName;
      body: RuleChange;
    }) =>
      unwrap(
        await api.PUT('/rules/{trackId}/{unitId}/{rule}', {
          params: { path: { trackId, unitId, rule } },
          body,
        }),
      ),
  );
}

// useClearRule removes a unit's own value for a rule, so the unit has the
// value from above again (AC-43).
export function useClearRule() {
  return useChange(
    ruleKeys.all,
    async ({ trackId, unitId, rule }: { trackId: string; unitId: string; rule: RuleName }) =>
      unwrap(
        await api.DELETE('/rules/{trackId}/{unitId}/{rule}', {
          params: { path: { trackId, unitId, rule } },
        }),
      ),
  );
}
