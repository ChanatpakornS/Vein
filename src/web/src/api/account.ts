import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { dateAt } from '../i18n/format';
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
// the time, or opts them out (AC-49). The API answers with the setting it
// now holds, which becomes the digest at once, with no reload to wait on;
// a refusal reloads it, as it may mean the screen is out of date.
export function useSetDigest() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (body: SetDigest) => unwrap(await api.PUT('/digest', { body })),
    onSuccess: (digest) => {
      client.setQueryData(accountKeys.digest, digest);
    },
    onError: () => client.invalidateQueries({ queryKey: accountKeys.digest }),
  });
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

// exportZone is the time zone a data file is named in, the hospital's, so
// an export just after midnight there is named for that day.
export const exportZone = 'Asia/Bangkok';

// dataFileName is the name a person's data is saved as: their staff ID and
// the day it was exported in Bangkok, such as
// vein-data-N0001-2026-11-12.json.
export function dataFileName(data: PersonalData): string {
  const id = data.person.staffId.replace(/[^\p{L}\p{N}_-]/gu, '-');
  return `vein-data-${id}-${dateAt(data.exportedAt, exportZone)}.json`;
}
