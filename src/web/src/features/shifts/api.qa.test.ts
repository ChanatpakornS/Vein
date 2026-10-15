import { QueryClient, QueryClientProvider, type UseMutationResult } from '@tanstack/react-query';
import { renderHook } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { ApiError } from '@/lib/api/client';
import { apiError, json, mockFetch } from '@/test/fetch';
import {
  useCancelListing,
  usePick,
  useRelease,
  useRequestListing,
  useWithdrawRequest,
} from './api';

const shiftId = '00000000-0000-4000-8000-000000000301';
const listingId = '00000000-0000-4000-8000-000000000302';
const requestId = '00000000-0000-4000-8000-000000000303';

// everyReload is what a trade's change reloads, once when the API makes it
// and once when it refuses it: every trade query, the listing views and
// the notices.
const everyReload = [
  ['trades'],
  ['veins'],
  ['notifications'],
  ['trades'],
  ['veins'],
  ['notifications'],
];

// sendTwice runs the change useChange gives with input twice, the first
// time made, the second refused as already decided, and returns the
// requests it sent and the query keys it reloaded, in order.
async function sendTwice<T>(
  useChange: () => UseMutationResult<unknown, Error, T>,
  path: string,
  input: T,
) {
  let sent = 0;
  const seen = mockFetch({
    [`POST ${path}`]: () => (sent++ === 0 ? json({}) : apiError(409, 'already_decided')),
  });
  const client = new QueryClient();
  const reloaded = vi.spyOn(client, 'invalidateQueries');
  const { result } = renderHook(() => useChange(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(QueryClientProvider, { client }, children),
  });
  await expect(result.current.mutateAsync(input)).resolves.toEqual({});
  await expect(result.current.mutateAsync(input)).rejects.toThrow(ApiError);
  return {
    requests: seen.map((r) => `${r.method} ${r.path}`),
    reloads: reloaded.mock.calls.map(([filters]) => filters?.queryKey),
  };
}

describe('a trade change on a shift’s page (QA)', () => {
  it('a release reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/shifts/${shiftId}/release`;
    expect(await sendTwice(useRelease, path, { shiftId, reason: 'Family' })).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('cancelling a listing reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/listings/${listingId}/cancel`;
    expect(await sendTwice(useCancelListing, path, listingId)).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('requesting a listing reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/listings/${listingId}/requests`;
    expect(await sendTwice(useRequestListing, path, listingId)).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('withdrawing a request reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/requests/${requestId}/withdraw`;
    expect(await sendTwice(useWithdrawRequest, path, requestId)).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('picking a request reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/listings/${listingId}/pick`;
    expect(await sendTwice(usePick, path, { listingId, requestId })).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });
});
