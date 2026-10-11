import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api, unwrap } from './client';
import type { components } from './schema';

export type AuditEvents = components['schemas']['AuditEvents'];
export type AuditEvent = components['schemas']['AuditEvent'];

// AuditQuery is what the audit viewer asks for (AC-50): a unit and the
// units below it, a range of days, an action or the family it begins, and
// the page before an event; '' leaves each out, and the API fills in each
// bound of the range on its own.
export type AuditQuery = { unit: string; from: string; to: string; action: string; before: string };

// auditKeys are the query keys of the audit log. Signing out forgets them
// with all other member data.
export const auditKeys = {
  all: ['audit-events'] as const,
  page: (q: AuditQuery) => ['audit-events', q] as const,
};

// useAuditEvents is one page of the audit log the person may read, newest
// first (AC-50), asked for only when enabled. While another page of the
// same filter loads, it keeps the page shown, so the list and its paging
// buttons stay; a new filter starts empty. It names people, so the cache
// drops it as soon as no screen shows it.
export function useAuditEvents(q: AuditQuery, enabled: boolean) {
  return useQuery({
    queryKey: auditKeys.page(q),
    queryFn: async () => {
      const query = Object.fromEntries(Object.entries(q).filter(([, v]) => v !== ''));
      return unwrap(await api.GET('/audit-events', { params: { query } }));
    },
    enabled,
    gcTime: 0,
    placeholderData: (previous, query) => {
      const was = query?.queryKey[1];
      return was && sameFilter(was, q) ? keepPreviousData(previous) : undefined;
    },
  });
}

// sameFilter reports whether a and b ask for the same events, whatever
// their page.
function sameFilter(a: AuditQuery, b: AuditQuery): boolean {
  return a.unit === b.unit && a.from === b.from && a.to === b.to && a.action === b.action;
}
