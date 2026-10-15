import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '@/lib/api/client';
import type { PersonalData, SetDigest } from '@/lib/api/types';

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
