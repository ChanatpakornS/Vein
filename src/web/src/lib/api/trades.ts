import { type QueryKey, useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { isDate } from '@/lib/i18n/format';
import { api, ApiError, unwrap } from './client';
import type { OpenShift, Report } from './types';
import { noticeKeys, tradeKeys, tradeStaleMs, veinKeys } from './keys';
import { useChange } from './mutations';

// useApprovals is the approver's queue, a page at a time (AC-18, AC-33,
// AC-72): fetchNextPage reads the page after the last with the cursor it
// gave, and hasNextPage says whether one follows. A reload reads the pages
// again from the first, each after the one before. enabled waits for the
// session to say they approve.
export function useApprovals(enabled = true) {
  return useInfiniteQuery({
    queryKey: tradeKeys.approvals,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET('/approvals', {
          params: { query: pageParam === '' ? {} : { after: pageParam } },
        }),
      ),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
    enabled,
    staleTime: tradeStaleMs,
  });
}

// useOpenShifts is Open for me dated from from to to, YYYY-MM-DD,
// inclusive, at most six weeks: each open listing the person may see, with
// their results and whether they may request it (AC-18 to AC-20, AC-25).
// It waits for both dates. It names staff, so the cache drops it with its
// screen.
export function useOpenShifts(from: string, to: string, enabled = true) {
  return useQuery({
    queryKey: tradeKeys.open(from, to),
    queryFn: async () => unwrap(await api.GET('/open-shifts', { params: { query: { from, to } } })),
    enabled: enabled && isDate(from) && isDate(to),
    gcTime: 0,
    staleTime: tradeStaleMs,
  });
}

// reloadedByTrade are the keys a trade's change reloads beside
// tradeKeys.all. Only useTradeChange reads them, so a trade hook that uses
// it cannot leave them out.
const reloadedByTrade: readonly QueryKey[] = [veinKeys.all, noticeKeys.all];

// useTradeChange runs a trade's change, such as a release, a request or an
// approval, and then reloads every trade query, the listing views and the
// notices, whether the API made the change or refused it, so a refusal
// such as already_decided shows the view as it now is (AC-52).
export function useTradeChange<T, R>(call: (input: T) => Promise<R>) {
  return useChange(tradeKeys.all, call, reloadedByTrade);
}

// requestable are the open shifts the person may request now.
export function requestable(shifts: readonly OpenShift[] | undefined): OpenShift[] {
  return (shifts ?? []).filter((o) => o.canRequest);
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

// isResult reports whether x reads as one check's result: its rule, side
// and whether it passed, and its detail, actual, limit and measure, when
// present, as strings.
function isResult(x: unknown): boolean {
  return (
    typeof x === 'object' &&
    x !== null &&
    'rule' in x &&
    typeof x.rule === 'string' &&
    'side' in x &&
    typeof x.side === 'string' &&
    'passed' in x &&
    typeof x.passed === 'boolean' &&
    optionalString(x, 'detail') &&
    optionalString(x, 'actual') &&
    optionalString(x, 'limit') &&
    optionalString(x, 'measure')
  );
}

// optionalString reports whether x leaves key out or gives it as a string.
function optionalString(x: object, key: string): boolean {
  const value: unknown = Reflect.get(x, key);
  return value === undefined || typeof value === 'string';
}
