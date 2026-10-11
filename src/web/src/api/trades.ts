import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { ApiError, api, unwrap } from './client';
import { noticeKeys } from './notices';
import type { components } from './schema';
import { isID, veinKeys } from './veins';

export type Report = components['schemas']['Report'];
export type RuleResult = components['schemas']['RuleResult'];
export type Listing = components['schemas']['Listing'];
export type TradeRequest = components['schemas']['TradeRequest'];
export type Trade = components['schemas']['Trade'];

// tradeKeys are the query keys of trading's data (Plan 8). Every change
// reloads them all, with the listing views and the notices, so that a
// refusal such as already_decided shows the view as it now is (AC-52).
export const tradeKeys = {
  all: ['trades'] as const,
  panel: (shiftId: string) => ['trades', 'panel', shiftId] as const,
};

// changed are the keys a trade's change reloads beside tradeKeys.all.
const changed = [veinKeys.all, noticeKeys.all];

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
  return useChange(
    tradeKeys.all,
    async ({ shiftId, ...body }: { shiftId: string; onTop?: number; reason?: string }) =>
      unwrap(await api.POST('/shifts/{id}/release', { params: { path: { id: shiftId } }, body })),
    changed,
  );
}

// useCancelListing cancels the person's listing (AC-30).
export function useCancelListing() {
  return useChange(
    tradeKeys.all,
    async (listingId: string) =>
      unwrap(await api.POST('/listings/{id}/cancel', { params: { path: { id: listingId } } })),
    changed,
  );
}

// useRequestListing requests a listing for the person (AC-28).
export function useRequestListing() {
  return useChange(
    tradeKeys.all,
    async (listingId: string) =>
      unwrap(await api.POST('/listings/{id}/requests', { params: { path: { id: listingId } } })),
    changed,
  );
}

// useWithdrawRequest withdraws the person's request (AC-28).
export function useWithdrawRequest() {
  return useChange(
    tradeKeys.all,
    async (requestId: string) =>
      unwrap(await api.POST('/requests/{id}/withdraw', { params: { path: { id: requestId } } })),
    changed,
  );
}

// usePick picks a request of the person's listing (AC-29).
export function usePick() {
  return useChange(
    tradeKeys.all,
    async ({ listingId, requestId }: { listingId: string; requestId: string }) =>
      unwrap(
        await api.POST('/listings/{id}/pick', {
          params: { path: { id: listingId } },
          body: { requestId },
        }),
      ),
    changed,
  );
}

// reportOf is the report a refusal carries in its params, such as
// trade_blocked's (AC-38, AC-41), or undefined when it carries none that
// reads as one.
export function reportOf(error: unknown): Report | undefined {
  if (!(error instanceof ApiError)) {
    return undefined;
  }
  const report = error.params.report;
  return isReport(report) ? report : undefined;
}

const outcomes: readonly unknown[] = ['pass', 'warn', 'override', 'block'];

// isReport reports whether x reads as a Report: a known outcome and a list
// of results, each naming its rule and side and whether it passed.
function isReport(x: unknown): x is Report {
  return (
    typeof x === 'object' &&
    x !== null &&
    'outcome' in x &&
    outcomes.includes(x.outcome) &&
    'results' in x &&
    Array.isArray(x.results) &&
    x.results.every(isResult)
  );
}

function isResult(x: unknown): boolean {
  return (
    typeof x === 'object' &&
    x !== null &&
    'rule' in x &&
    typeof x.rule === 'string' &&
    'side' in x &&
    typeof x.side === 'string' &&
    'passed' in x &&
    typeof x.passed === 'boolean'
  );
}
