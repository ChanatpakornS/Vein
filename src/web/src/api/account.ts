import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type Digest = components['schemas']['Digest'];
export type PersonalData = components['schemas']['PersonalData'];
export type SetDigest = components['schemas']['SetDigest'];

// accountKeys are the query keys of the person's own settings (Plan 9).
// Signing out forgets them with all other member data.
export const accountKeys = {
  digest: ['digest'] as const,
};

// useDigest is whether the person gets the daily digest, and when (AC-49).
export function useDigest() {
  return useQuery({
    queryKey: accountKeys.digest,
    queryFn: async () => unwrap(await api.GET('/digest')),
  });
}

// useSetDigest opts the person in to the daily digest at a time, changes
// the time, or opts them out (AC-49).
export function useSetDigest() {
  return useChange(accountKeys.digest, async (body: SetDigest) =>
    unwrap(await api.PUT('/digest', { body })),
  );
}

// fetchMyData reads everything Vein holds about the person (AC-61), once,
// for them to save; it is never cached.
export async function fetchMyData(): Promise<PersonalData> {
  return unwrap(await api.GET('/my-data'));
}

// fetchPersonData reads everything Vein holds about person id (AC-61), for
// someone who manages people to hand them; it is never cached.
export async function fetchPersonData(id: string): Promise<PersonalData> {
  return unwrap(await api.GET('/people/{id}/data', { params: { path: { id } } }));
}

// dataFileName is the name a person's data is saved as: their staff ID and
// the day it was exported, such as vein-data-N0001-2026-11-12.json.
export function dataFileName(data: PersonalData): string {
  const id = data.person.staffId.replace(/[^\p{L}\p{N}_-]/gu, '-');
  return `vein-data-${id}-${data.exportedAt.slice(0, 10)}.json`;
}
