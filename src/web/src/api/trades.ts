import { useQuery } from '@tanstack/react-query';
import { isDate } from '../i18n/format';
import { useChange } from './admin';
import { ApiError, api, unwrap } from './client';
import { noticeKeys } from './notices';
import type { Session } from './client';
import type { components } from './schema';
import { isID, veinKeys } from './veins';

export type Report = components['schemas']['Report'];
export type RuleResult = components['schemas']['RuleResult'];
export type Listing = components['schemas']['Listing'];
export type TradeRequest = components['schemas']['TradeRequest'];
export type Trade = components['schemas']['Trade'];
export type Approval = components['schemas']['Approval'];
export type Decision = components['schemas']['Decision'];
export type Candidate = components['schemas']['Candidate'];
export type OpenShift = components['schemas']['OpenShift'];
export type MyTrades = components['schemas']['MyTrades'];
type Permission = components['schemas']['Permission'];

// listed is how long the dashboard's trade queries stay fresh: remounting
// it or returning to its window does not rerun the rules over six weeks of
// open shifts, and every trade action still reloads them at once.
const listed = 30_000;

// tradeKeys are the query keys of trading's data (Plan 8). Every change
// reloads them all, with the listing views and the notices, so that a
// refusal such as already_decided shows the view as it now is (AC-52).
export const tradeKeys = {
  all: ['trades'] as const,
  panel: (shiftId: string) => ['trades', 'panel', shiftId] as const,
  approvals: ['trades', 'approvals'] as const,
  decision: (listingId: string) => ['trades', 'decision', listingId] as const,
  candidates: (shiftId: string) => ['trades', 'candidates', shiftId] as const,
  open: (from: string, to: string) => ['trades', 'open', from, to] as const,
  mine: ['trades', 'mine'] as const,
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

// useApprovals is the approver's queue (AC-18, AC-33); enabled waits for
// the session to say they approve.
export function useApprovals(enabled = true) {
  return useQuery({
    queryKey: tradeKeys.approvals,
    queryFn: async () => unwrap(await api.GET('/approvals')),
    enabled,
    staleTime: listed,
  });
}

// useDecision is a listing as its approver decides it, each request routed
// to them rechecked (AC-36 to AC-39). Asking declines a request no longer
// eligible, and it names staff, so the cache drops it with its screen.
export function useDecision(listingId: string) {
  return useQuery({
    queryKey: tradeKeys.decision(listingId),
    queryFn: async () =>
      unwrap(await api.GET('/listings/{id}/decision', { params: { path: { id: listingId } } })),
    enabled: isID(listingId),
    gcTime: 0,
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
    staleTime: listed,
  });
}

// useMyTrades is the person's trades in progress: their listings, each
// with how many requests wait, and their live requests (AC-18). It names
// staff, so the cache drops it with its screen.
export function useMyTrades() {
  return useQuery({
    queryKey: tradeKeys.mine,
    queryFn: async () => unwrap(await api.GET('/my-trades')),
    gcTime: 0,
    staleTime: listed,
  });
}

// requestable are the open shifts the person may request now.
export function requestable(shifts: readonly OpenShift[] | undefined): OpenShift[] {
  return (shifts ?? []).filter((o) => o.canRequest);
}

// Approve is an approval of a listing's request, with an override and its
// reason where a check needs one (AC-36, AC-37).
export type Approve = { listingId: string; requestId: string; override?: boolean; reason?: string };

// useApprove approves a request (AC-32, AC-36, AC-37).
export function useApprove() {
  return useChange(
    tradeKeys.all,
    async ({ listingId, ...body }: Approve) =>
      unwrap(
        await api.POST('/listings/{id}/approve', { params: { path: { id: listingId } }, body }),
      ),
    changed,
  );
}

// Reject is a rejection of a pending release's picked request (AC-39).
export type Reject = { listingId: string; requestId: string; reason?: string };

// useReject rejects a pending release's picked request (AC-39).
export function useReject() {
  return useChange(
    tradeKeys.all,
    async ({ listingId, ...body }: Reject) =>
      unwrap(
        await api.POST('/listings/{id}/reject', { params: { path: { id: listingId } }, body }),
      ),
    changed,
  );
}

// NewVacancy is an unassigned shift to post at a unit; its minimum rank is
// the track's lowest when left out (AC-32).
export type NewVacancy = { unitId: string; date: string; shiftTypeId: string; minRankId?: string };

// usePostVacancy posts an unassigned shift at a unit, listed open (AC-32).
export function usePostVacancy() {
  return useChange(
    tradeKeys.all,
    async ({ unitId, ...body }: NewVacancy) =>
      unwrap(await api.POST('/units/{id}/vacancies', { params: { path: { id: unitId } }, body })),
    changed,
  );
}

// useCandidates is who a shift inside its cutoff may be reassigned to,
// each with their results (AC-40). It names staff, so the cache drops it
// with its screen.
export function useCandidates(shiftId: string) {
  return useQuery({
    queryKey: tradeKeys.candidates(shiftId),
    queryFn: async () =>
      unwrap(await api.GET('/shifts/{id}/candidates', { params: { path: { id: shiftId } } })),
    enabled: isID(shiftId),
    gcTime: 0,
  });
}

// Reassign is a shift's emergency reassignment to a person, with a reason
// (AC-40).
export type Reassign = { shiftId: string; personId: string; reason: string; override?: boolean };

// useReassign reassigns a shift inside its cutoff (AC-40).
export function useReassign() {
  return useChange(
    tradeKeys.all,
    async ({ shiftId, ...body }: Reassign) =>
      unwrap(await api.POST('/shifts/{id}/reassign', { params: { path: { id: shiftId } }, body })),
    changed,
  );
}

// holds reports whether the session's person holds permission at some
// unit, which decides what the app offers them; the API decides what they
// may do.
export function holds(session: Session | null | undefined, permission: Permission): boolean {
  return session?.grants.some((g) => g.permissions.includes(permission)) ?? false;
}

// holdsAt reports whether the session's person holds permission at the
// unit whose path from the root is path: a grant at a unit holds for its
// whole subtree, and IDs compare regardless of case, as the API's do.
export function holdsAt(
  session: Session | null | undefined,
  permission: Permission,
  path: readonly { id: string }[],
): boolean {
  const ids = new Set(path.map((u) => u.id.toLowerCase()));
  return (
    session?.grants.some(
      (g) => g.permissions.includes(permission) && ids.has(g.unitId.toLowerCase()),
    ) ?? false
  );
}

// decisionLink is the page where an approver decides listing id.
export function decisionLink(id: string): string {
  return `/approvals/decide?${new URLSearchParams({ listing: id }).toString()}`;
}

// reassignLink is the page where an approver reassigns shift id.
export function reassignLink(id: string): string {
  return `/shifts/reassign?${new URLSearchParams({ id }).toString()}`;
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
