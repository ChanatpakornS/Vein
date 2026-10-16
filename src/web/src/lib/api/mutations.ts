import { type QueryKey, useMutation, useQueryClient } from '@tanstack/react-query';

// useChange runs a change and then reloads the data under key, and under
// also, whether the API made the change or refused it, so every screen shows
// what the API holds: a refusal often means the list is out of date. The
// change stays pending until the reloads are done.
export function useChange<T, R>(
  key: QueryKey,
  call: (input: T) => Promise<R>,
  also: readonly QueryKey[] = [],
) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSettled: () =>
      Promise.all([key, ...also].map((k) => client.invalidateQueries({ queryKey: k }))),
  });
}
