import { QueryClient, QueryClientProvider, type UseMutationResult } from '@tanstack/react-query';
import { renderHook } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { ApiError } from '@/lib/api/client';
import { apiError, json, mockFetch } from '@/test/fetch';
import { useApprove, usePostVacancy, useReassign, useReject } from './api';

const shiftId = '00000000-0000-4000-8000-000000000311';
const listingId = '00000000-0000-4000-8000-000000000312';
const requestId = '00000000-0000-4000-8000-000000000313';
const unitId = '00000000-0000-4000-8000-000000000314';
const personId = '00000000-0000-4000-8000-000000000315';
const shiftTypeId = '00000000-0000-4000-8000-000000000316';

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

describe('an approver’s trade change (QA)', () => {
  it('an approval reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/listings/${listingId}/approve`;
    expect(await sendTwice(useApprove, path, { listingId, requestId })).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('a rejection reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/listings/${listingId}/reject`;
    expect(await sendTwice(useReject, path, { listingId, requestId })).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('posting a vacancy reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/units/${unitId}/vacancies`;
    expect(
      await sendTwice(usePostVacancy, path, { unitId, date: '2026-11-03', shiftTypeId }),
    ).toEqual({
      requests: [`POST ${path}`, `POST ${path}`],
      reloads: everyReload,
    });
  });

  it('a reassignment reloads every trade query, the listing views and the notices, made or refused', async () => {
    const path = `/api/v1/shifts/${shiftId}/reassign`;
    expect(await sendTwice(useReassign, path, { shiftId, personId, reason: 'Sick leave' })).toEqual(
      {
        requests: [`POST ${path}`, `POST ${path}`],
        reloads: everyReload,
      },
    );
  });
});
