import {
  QueryCache,
  QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { ApiError, api, unwrap, unwrapEmpty, type Session } from './client';

// keys are the TanStack Query keys of the API's data, in one place.
export const keys = {
  org: ['org'] as const,
  session: ['session'] as const,
};

// newQueryClient returns the app's query cache: data is fresh for a minute,
// and a refusal (4xx) is never retried, since asking again changes nothing.
// A 401 from any query means the session has ended, so the cached session
// becomes null and SessionGate sends the person to sign in.
export function newQueryClient(): QueryClient {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      onError: (error) => {
        if (error instanceof ApiError && error.status === 401) {
          client.setQueryData(keys.session, null);
        }
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 60_000,
        retry: (failures, error) =>
          !(error instanceof ApiError && error.status < 500) && failures < 3,
      },
    },
  });
  return client;
}

// useOrg is the organisation this page's host names.
export function useOrg() {
  return useQuery({
    queryKey: keys.org,
    queryFn: async () => unwrap(await api.GET('/org')),
    staleTime: Infinity,
  });
}

// useSession is the signed-in person, or null when no one is signed in.
export function useSession() {
  return useQuery({
    queryKey: keys.session,
    queryFn: async (): Promise<Session | null> => {
      const result = await api.GET('/session');
      if (result.response.status === 401) {
        return null;
      }
      return unwrap(result);
    },
  });
}

// useSessionMutation runs a call that answers the session, and keeps the
// answer as the session, so the next screen has it at once.
function useSessionMutation<T>(call: (input: T) => Promise<Session>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSuccess: (session) => {
      client.setQueryData(keys.session, session);
    },
  });
}

export function useSignIn() {
  return useSessionMutation(async (body: { staffId: string; password: string }) =>
    unwrap(await api.POST('/session', { body })),
  );
}

export function useSignInWithCode() {
  return useSessionMutation(async (body: { staffId: string; code: string }) =>
    unwrap(await api.POST('/session/code', { body })),
  );
}

export function useSetPassword() {
  return useSessionMutation(async (body: { currentPassword?: string; password: string }) =>
    unwrap(await api.PUT('/session/password', { body })),
  );
}

// useSignOut ends the session and forgets everything the cache holds.
export function useSignOut() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      unwrapEmpty(await api.DELETE('/session'));
    },
    onSuccess: () => {
      client.removeQueries({ predicate: (q) => q.queryKey[0] !== keys.org[0] });
      client.setQueryData(keys.session, null);
    },
  });
}

// useStartLineLink records the person's consent and returns LINE's consent
// screen to send them to (AC-09).
export function useStartLineLink() {
  return useMutation({
    mutationFn: async () => unwrap(await api.POST('/line/link', { body: { consent: true } })),
  });
}
