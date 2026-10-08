import { QueryClient, useQuery } from '@tanstack/react-query';
import { ApiError, api, unwrap } from './client';

// keys are the TanStack Query keys of the API's data, in one place.
export const keys = {
  org: ['org'] as const,
};

// newQueryClient returns the app's query cache: data is fresh for a minute,
// and a refusal (4xx) is never retried, since asking again changes nothing.
export function newQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 60_000,
        retry: (failures, error) =>
          !(error instanceof ApiError && error.status < 500) && failures < 3,
      },
    },
  });
}

// useOrg is the organisation this page's host names.
export function useOrg() {
  return useQuery({
    queryKey: keys.org,
    queryFn: async () => unwrap(await api.GET('/org')),
    staleTime: Infinity,
  });
}
