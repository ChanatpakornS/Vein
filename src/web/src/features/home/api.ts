import { useQuery } from '@tanstack/react-query';
import { useChange } from '@/lib/api/mutations';
import { api, unwrap, unwrapEmpty } from '@/lib/api/client';
import { veinLink } from '@/lib/api/veins';
import type { Notice } from '@/lib/api/types';
import { noticeKeys, tradeKeys, tradeStaleMs } from '@/lib/api/keys';

// approvalsPath is the approver's queue of trades (AC-33).
export const approvalsPath = '/approvals';

// useNotices is the person's newest notices, newest first, and how many of
// all theirs are unread: the count may be more than the list shows.
export function useNotices() {
  return useQuery({
    queryKey: noticeKeys.all,
    queryFn: async () => unwrap(await api.GET('/notifications')),
  });
}

// useReadNotices marks the notices ids names as read, at most as many as
// one listing shows, and reloads them, whether the API marked them or not.
export function useReadNotices() {
  return useChange(noticeKeys.all, async (ids: string[]) => {
    unwrapEmpty(await api.POST('/notifications/read', { body: { ids } }));
  });
}

// openPath is today's Open for me (AC-25), where a daily digest leads
// (AC-49).
export const openPath = '/shifts?tab=open';

// noticeLink is the page a notice leads to: for a daily digest, Open for
// me; for a roster notice, the roster's unit and month; for a trade
// waiting for approval, the approvals queue when the reader approves trades
// (AC-33); for any other trade notice, such as a reminder before its cutoff
// (AC-47), its shift, unless the shift is gone. Every link is a path of the
// app itself, built here, never a URL the API sends.
export function noticeLink(n: Notice, approver = false): string | null {
  if (n.kind === 'trade.picked' && approver) {
    return approvalsPath;
  }
  if (n.kind === 'digest.daily') {
    return openPath;
  }
  if (n.shiftId) {
    return veinLink(n.shiftId);
  }
  if (!n.roster) {
    return null;
  }
  const query = new URLSearchParams({ unit: n.roster.unitId, month: n.roster.month });
  return `/roster?${query.toString()}`;
}

// useMyTrades is the person's trades in progress: their listings, each
// with how many requests wait, and their live requests (AC-18). It names
// staff, so the cache drops it with its screen.
export function useMyTrades() {
  return useQuery({
    queryKey: tradeKeys.mine,
    queryFn: async () => unwrap(await api.GET('/my-trades')),
    gcTime: 0,
    staleTime: tradeStaleMs,
  });
}
