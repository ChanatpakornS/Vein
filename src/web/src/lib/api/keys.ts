// adminKeys are the query keys of the setup screens' data (Plan 3).
export const adminKeys = {
  setup: ['setup'] as const,
  units: ['units'] as const,
  tracks: ['tracks'] as const,
  shiftTypes: ['shift-types'] as const,
  people: ['people'] as const,
  roles: ['roles'] as const,
  assignments: ['role-assignments'] as const,
  settings: ['settings'] as const,
};

// noticeKeys are the query keys of the person's in-app notices (AC-14).
// Signing out forgets them with all other member data.
export const noticeKeys = {
  all: ['notifications'] as const,
};

// veinKeys are the query keys of the listing views' data (Plan 5).
export const veinKeys = {
  all: ['veins'] as const,
  mine: (from: string, to: string) => ['veins', 'mine', from, to] as const,
  unit: (date: string) => ['veins', 'unit', date] as const,
  detail: (id: string) => ['veins', 'detail', id] as const,
};

// listed is how long the dashboard's trade queries stay fresh: remounting
// it or returning to its window does not rerun the rules over six weeks of
// open shifts, and every trade action still reloads them at once.
export const listed = 30_000;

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
export const changed = [veinKeys.all, noticeKeys.all];
