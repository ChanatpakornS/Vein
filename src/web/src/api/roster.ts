import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { isMonth } from '../i18n/format';
import { base64Of, useChange, type Unit } from './admin';
import { api, unwrap, unwrapEmpty, type Session } from './client';
import type { components } from './schema';

export type Roster = components['schemas']['Roster'];
export type RosterPerson = components['schemas']['RosterPerson'];
export type Shift = components['schemas']['Shift'];
export type ShiftChange = components['schemas']['ShiftChange'];
export type ImportedShift = components['schemas']['ImportedShift'];
export type RosterImportResult = components['schemas']['RosterImportResult'];
export type RosterProblem = components['schemas']['RosterProblem'];

// rosterKeys are the query keys of the roster screens' data (Plan 4).
export const rosterKeys = {
  all: ['roster'] as const,
  roster: (unitId: string, month: string) => ['roster', unitId, month] as const,
};

// useRoster is unit unitId's roster for month, YYYY-MM, as the caller may
// see it (AC-14); it waits for both. A roster names staff, so the cache
// drops it as soon as no screen shows it (gcTime 0).
export function useRoster(unitId: string, month: string) {
  return useQuery({
    queryKey: rosterKeys.roster(unitId, month),
    queryFn: async () =>
      unwrap(
        await api.GET('/units/{id}/rosters/{month}', { params: { path: { id: unitId, month } } }),
      ),
    enabled: unitId !== '' && isMonth(month),
    gcTime: 0,
  });
}

// rosterUnits are the units of units whose rosters session's person sees:
// those they are a member of, and those where a grant of theirs, on the
// unit or one above it, holds roster.view or roster.manage. They keep the
// tree's order.
export function rosterUnits(units: Unit[], session: Session): Unit[] {
  const parentOf = new Map(units.map((u) => [u.id, u.parentId]));
  const granted = new Set(
    session.grants
      .filter(
        (g) => g.permissions.includes('roster.view') || g.permissions.includes('roster.manage'),
      )
      .map((g) => g.unitId),
  );
  const underGrant = (id: string): boolean => {
    for (let at: string | undefined = id; at !== undefined; at = parentOf.get(at)) {
      if (granted.has(at)) {
        return true;
      }
    }
    return false;
  };
  return units.filter((u) => session.units.includes(u.id) || underGrant(u.id));
}

// useSaveShift adds a shift to unit unitId's roster for month, making the
// roster a Draft if the month has none, or changes every field of the
// shift id names (AC-14, AC-15). Every roster is reloaded after, as it is
// when the API refuses: the roster may be out of date.
export function useSaveShift() {
  return useChange(
    rosterKeys.all,
    async ({
      id,
      unitId,
      month,
      body,
    }: {
      id?: string;
      unitId: string;
      month: string;
      body: ShiftChange;
    }) =>
      id
        ? unwrap(await api.PUT('/shifts/{id}', { params: { path: { id } }, body }))
        : unwrap(
            await api.POST('/units/{id}/rosters/{month}/shifts', {
              params: { path: { id: unitId, month } },
              body,
            }),
          ),
  );
}

// useRemoveShift removes a shift (AC-14).
export function useRemoveShift() {
  return useChange(rosterKeys.all, async (id: string) => {
    unwrapEmpty(await api.DELETE('/shifts/{id}', { params: { path: { id } } }));
  });
}

// usePublish publishes a Draft as the caller saw it, at revision (AC-14):
// the API refuses with roster_stale if it changed since, and the roster is
// reloaded either way, so the next try publishes what is then shown.
export function usePublish() {
  return useChange(rosterKeys.all, async ({ id, revision }: { id: string; revision: number }) =>
    unwrap(
      await api.POST('/rosters/{id}/publish', { params: { path: { id } }, body: { revision } }),
    ),
  );
}

// maxRosterFileBytes is the largest roster file the import takes: the API
// reads at most 4 MiB of body, the file in base64 inside the import's JSON
// with the longest revision and plan fingerprint it can carry.
export const maxRosterFileBytes =
  Math.floor(
    ((4 << 20) -
      `{"file":"","apply":false,"revision":-2147483648,"planFingerprint":"${'f'.repeat(64)}"}`
        .length) /
      4,
  ) * 3;

// RosterImportInput is a roster file for unit unitId's roster for month.
export type RosterImportInput = { unitId: string; month: string; file: Blob };

// usePreviewImport asks what a roster file would do to its roster (AC-13,
// AC-16): it writes nothing. The answer names the plan it shows, which
// useApplyImport sends back. The file and the answer name staff, so they
// are dropped from the cache as soon as no screen shows them (gcTime 0).
export function usePreviewImport() {
  return useMutation({
    gcTime: 0,
    mutationFn: async ({ unitId, month, file }: RosterImportInput) =>
      unwrap(
        await api.POST('/units/{id}/rosters/{month}/import', {
          params: { path: { id: unitId, month } },
          body: { file: await base64Of(file), apply: false, revision: 0 },
        }),
      ),
  });
}

// useApplyImport writes a roster file exactly as its preview showed it: at
// the preview's revision and planFingerprint. The API refuses with
// roster_stale if the roster, or the plan worked out again, changed since.
// Every roster is reloaded after, as useChange does, whether the API wrote
// the file or refused it. Like the preview, it is kept for no time.
export function useApplyImport() {
  const client = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: async ({
      unitId,
      month,
      file,
      revision,
      planFingerprint,
    }: RosterImportInput & { revision: number; planFingerprint: string }) =>
      unwrap(
        await api.POST('/units/{id}/rosters/{month}/import', {
          params: { path: { id: unitId, month } },
          body: { file: await base64Of(file), apply: true, revision, planFingerprint },
        }),
      ),
    onSettled: () => client.invalidateQueries({ queryKey: rosterKeys.all }),
  });
}

// useRosterTemplate fetches the template of unit unitId's roster for month
// (AC-13), as a file name and the file in base64. It names staff, so the
// screen resets it as soon as the file is saved, and gcTime 0 drops it from
// the cache at once.
export function useRosterTemplate() {
  return useMutation({
    gcTime: 0,
    mutationFn: async ({ unitId, month }: { unitId: string; month: string }) =>
      unwrap(
        await api.GET('/units/{id}/rosters/{month}/template', {
          params: { path: { id: unitId, month } },
        }),
      ),
  });
}

// useRosterExport fetches unit unitId's published roster for month as an
// Excel file in language lang (AC-51): each shift with the person who holds
// it after every approved trade. It names staff, so the screen resets it
// as soon as the file is saved, and gcTime 0 drops it from the cache at
// once.
export function useRosterExport() {
  return useMutation({
    gcTime: 0,
    mutationFn: async ({
      unitId,
      month,
      lang,
    }: {
      unitId: string;
      month: string;
      lang: 'th' | 'en';
    }) =>
      unwrap(
        await api.GET('/units/{id}/rosters/{month}/export', {
          params: { path: { id: unitId, month }, query: { lang } },
        }),
      ),
  });
}
