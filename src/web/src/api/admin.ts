import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from './client';
import type { components } from './schema';

export type SetupStepName = components['schemas']['SetupStepName'];
export type Setup = components['schemas']['Setup'];

// adminKeys are the query keys of the setup screens' data (Plan 3).
export const adminKeys = {
  setup: ['setup'] as const,
};

// stepPages are the screens of the setup checklist's steps (AC-07).
export const stepPages: Record<SetupStepName, string> = {
  tree: '/admin/units',
  tracks: '/admin/tracks',
  shift_types: '/admin/shift-types',
  people: '/admin/people',
  roles: '/admin/roles',
  rules: '/admin/rules',
  settings: '/admin/settings',
};

// useSetup is the setup checklist (AC-07).
export function useSetup() {
  return useQuery({
    queryKey: adminKeys.setup,
    queryFn: async () => unwrap(await api.GET('/setup')),
  });
}

// useMarkStep marks a step done or reopens it, and keeps the checklist the
// API answers. It cancels a read of the checklist still on its way first, so
// an older answer cannot overwrite this one.
export function useMarkStep() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({ step, done }: { step: SetupStepName; done: boolean }) =>
      unwrap(await api.PUT('/setup/steps/{step}', { params: { path: { step } }, body: { done } })),
    onSuccess: async (setup) => {
      await client.cancelQueries({ queryKey: adminKeys.setup });
      client.setQueryData(adminKeys.setup, setup);
    },
  });
}
