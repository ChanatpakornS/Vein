// The app's routes that cross a feature boundary: several features link to
// them, or one feature links to a screen another feature serves. A route
// only its own feature links to stays there.
//
// Two screens read their query through the parameter map their link
// builders write, veinListParams and rosterParams, so a rename that misses
// one side does not compile. veinLink and reassignLink do not: they write
// id as a literal, their screens read it as one, and the server writes
// veinLink's address into LINE messages too. Tests pin each side, but
// nothing ties the sides together.

// approvalsPath is the approver's queue of trades (AC-33).
export const approvalsPath = '/approvals';

// veinLink is the page of one shift.
export function veinLink(id: string): string {
  return `/shifts/detail?${new URLSearchParams({ id }).toString()}`;
}

// reassignLink is the page where an approver reassigns shift id.
export function reassignLink(id: string): string {
  return `/shifts/reassign?${new URLSearchParams({ id }).toString()}`;
}

// VeinTab is a tab of the vein list: the person's own shifts, the open
// shifts they may see, or their units' roster for the day (AC-20).
export type VeinTab = 'mine' | 'open' | 'unit';

// veinListParams name the vein list's query parameters, its day and its
// tab: the list reads them, and dayLink and openShiftsLink write them, so a
// rename that misses one does not compile.
export const veinListParams = ['date', 'tab'] as const;

// VeinListValues is what each of the vein list's query parameters holds,
// by name: the day, YYYY-MM-DD, and the tab.
type VeinListValues = { date: string; tab: VeinTab };

// VeinListQuery is a vein list's query, parameter by parameter, in the
// order a link writes them, each value of its parameter's type, so a link
// that writes a tab the list does not know does not compile.
type VeinListQuery = {
  [P in (typeof veinListParams)[number]]: [P, VeinListValues[P]];
}[(typeof veinListParams)[number]][];

// dayLink is the vein list of date, YYYY-MM-DD, at tab, by default the
// person's own shifts.
export function dayLink(date: string, tab: VeinTab = 'mine'): string {
  const query: VeinListQuery = [['date', date]];
  if (tab !== 'mine') {
    query.push(['tab', tab]);
  }
  return `/shifts?${new URLSearchParams(query).toString()}`;
}

// openShiftsLink is Open for me on the day the vein list opens at, today
// (AC-25).
export function openShiftsLink(): string {
  const query: VeinListQuery = [['tab', 'open']];
  return `/shifts?${new URLSearchParams(query).toString()}`;
}

// rosterParams name the roster screen's query parameters, its unit ID and
// its month, YYYY-MM: the screen reads them and rosterLink writes them, so
// a rename that misses one does not compile.
export const rosterParams = ['unit', 'month'] as const;

// rosterLink is the roster of the unit unitId for month, YYYY-MM.
export function rosterLink(unitId: string, month: string): string {
  const query: Record<(typeof rosterParams)[number], string> = { unit: unitId, month };
  return `/roster?${new URLSearchParams(query).toString()}`;
}
