import {
  MutationCache,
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
// A refusal that says the session has ended or has no password, from a query
// or a mutation alike, is kept as the session, so SessionGate sends the
// person to sign in or to set a password.
export function newQueryClient(): QueryClient {
  const onError = (error: unknown) => {
    if (endsSession(error)) {
      client.setQueryData(keys.session, null);
    } else if (error instanceof ApiError && error.code === 'password_required') {
      client.setQueryData<Session | null>(keys.session, (s) =>
        s ? { ...s, passwordSet: false } : s,
      );
    }
  };
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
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

// endsSession reports whether error says there is no session: any 401 but a
// refused sign-in, which says only that the staff ID, password or code is
// wrong.
function endsSession(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401 && error.code !== 'invalid_credentials';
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
  return useQuery({ queryKey: keys.session, queryFn: sessionOf });
}

// useLoadedSession is the session as SessionGate loaded it, read from the
// cache without asking the API; undefined until it is loaded.
export function useLoadedSession() {
  return useQuery({ queryKey: keys.session, queryFn: sessionOf, enabled: false });
}

async function sessionOf(): Promise<Session | null> {
  const result = await api.GET('/session');
  if (result.response.status === 401) {
    return null;
  }
  return unwrap(result);
}

// useSessionMutation runs a call that answers the session, and keeps the
// answer as the session, so the next screen has it at once. When the answer
// is another person's, or the cache cannot say whose its data is, it first
// forgets everything the cache holds but the organisation and the session,
// so no one sees what was loaded for someone else.
function useSessionMutation<T>(call: (input: T) => Promise<Session>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSuccess: (session) => {
      const before = client.getQueryData<Session | null>(keys.session);
      if (before?.person.id !== session.person.id) {
        client.removeQueries({
          predicate: (q) => q.queryKey[0] !== keys.org[0] && q.queryKey[0] !== keys.session[0],
        });
      }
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

// useSignOut ends the session and forgets everything the cache holds but
// the organisation. A session that has already ended is signed out too.
export function useSignOut() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/session');
      if (result.response.status !== 401) {
        unwrapEmpty(result);
      }
    },
    onSuccess: () => {
      client.removeQueries({ predicate: (q) => q.queryKey[0] !== keys.org[0] });
      client.setQueryData(keys.session, null);
    },
  });
}

// useStartLineLink records the person's consent and returns LINE's consent
// screen to send them to (AC-09). An address that is not https is refused
// rather than followed.
export function useStartLineLink() {
  return useMutation({
    mutationFn: async () => {
      const result = await api.POST('/line/link', { body: { consent: true } });
      const link = unwrap(result);
      if (!isHttps(link.authorizeUrl)) {
        throw new ApiError(result.response.status, 'unknown');
      }
      return link;
    },
  });
}

function isHttps(url: string): boolean {
  try {
    return new URL(url).protocol === 'https:';
  } catch {
    return false;
  }
}
