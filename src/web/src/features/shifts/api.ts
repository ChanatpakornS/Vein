import { useQuery } from '@tanstack/react-query';
import { isDate } from '@/lib/i18n/format';
import { api, unwrap } from '@/lib/api/client';
import { tradeKeys, veinKeys } from '@/lib/api/keys';
import { isID } from '@/lib/api/veins';
import { useTradeChange } from '@/lib/api/trades';

// useUnitShifts is the shifts of the person's units on date, YYYY-MM-DD, in
// published rosters (AC-20). They name staff, so the cache drops them as
// soon as no screen shows them (gcTime 0).
export function useUnitShifts(date: string, enabled = true) {
  return useQuery({
    queryKey: veinKeys.unit(date),
    queryFn: async () => unwrap(await api.GET('/unit-shifts', { params: { query: { date } } })),
    enabled: enabled && isDate(date),
    gcTime: 0,
  });
}

// useTrade is a shift's trade panel for the person (AC-25 to AC-29). It
// names staff, so the cache drops it as soon as no screen shows it.
export function useTrade(shiftId: string, enabled = true) {
  return useQuery({
    queryKey: tradeKeys.panel(shiftId),
    queryFn: async () =>
      unwrap(await api.GET('/shifts/{id}/trade', { params: { path: { id: shiftId } } })),
    enabled: enabled && isID(shiftId),
    gcTime: 0,
  });
}

// useRelease lists the person's shift, with an on-top amount and a reason
// (AC-26).
export function useRelease() {
  return useTradeChange(
    async ({ shiftId, ...body }: { shiftId: string; onTop?: number; reason?: string }) =>
      unwrap(await api.POST('/shifts/{id}/release', { params: { path: { id: shiftId } }, body })),
  );
}

// useCancelListing cancels the person's listing (AC-30).
export function useCancelListing() {
  return useTradeChange(async (listingId: string) =>
    unwrap(await api.POST('/listings/{id}/cancel', { params: { path: { id: listingId } } })),
  );
}

// useRequestListing requests a listing for the person (AC-28).
export function useRequestListing() {
  return useTradeChange(async (listingId: string) =>
    unwrap(await api.POST('/listings/{id}/requests', { params: { path: { id: listingId } } })),
  );
}

// useWithdrawRequest withdraws the person's request (AC-28).
export function useWithdrawRequest() {
  return useTradeChange(async (requestId: string) =>
    unwrap(await api.POST('/requests/{id}/withdraw', { params: { path: { id: requestId } } })),
  );
}

// usePick picks a request of the person's listing (AC-29).
export function usePick() {
  return useTradeChange(
    async ({ listingId, requestId }: { listingId: string; requestId: string }) =>
      unwrap(
        await api.POST('/listings/{id}/pick', {
          params: { path: { id: listingId } },
          body: { requestId },
        }),
      ),
  );
}
