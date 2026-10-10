import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type RuleSettings = components['schemas']['RuleSettings'];
export type Rule = components['schemas']['Rule'];
export type RuleName = components['schemas']['RuleName'];
export type RuleSeverity = components['schemas']['RuleSeverity'];
export type RuleProfile = components['schemas']['RuleProfile'];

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
