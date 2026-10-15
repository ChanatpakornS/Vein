import { useQuery } from '@tanstack/react-query';
import { useChange } from '@/lib/api/mutations';
import { api, unwrap } from '@/lib/api/client';
import { isID } from '@/lib/api/veins';
import { reloadedByTrade, tradeKeys } from '@/lib/api/keys';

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
    reloadedByTrade,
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
    reloadedByTrade,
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
    reloadedByTrade,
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
    reloadedByTrade,
  );
}

// decisionLink is the page where an approver decides listing id.
export function decisionLink(id: string): string {
  return `/approvals/decide?${new URLSearchParams({ listing: id }).toString()}`;
}
