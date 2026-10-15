import {
  approvalsPath,
  dayLink,
  openShiftsLink,
  reassignLink,
  rosterLink,
  rosterParams,
  veinListParams,
  veinLink,
} from './routes';

// query is link's query string, read the way the page it leads to reads it.
function query(link: string): URLSearchParams {
  return new URL(link, 'http://localhost').searchParams;
}

describe('links into the shift and roster screens', () => {
  it('writes each screen’s query under the names that screen reads', () => {
    expect(veinLink('00000000-0000-4000-8000-000000000062')).toBe(
      '/shifts/detail?id=00000000-0000-4000-8000-000000000062',
    );
    expect(dayLink('2026-11-03')).toBe('/shifts?date=2026-11-03');
    expect(dayLink('2026-11-03', 'unit')).toBe('/shifts?date=2026-11-03&tab=unit');
    expect(dayLink('2026-11-03', 'open')).toBe('/shifts?date=2026-11-03&tab=open');
    expect(openShiftsLink()).toBe('/shifts?tab=open');
    expect(veinListParams.map((name) => query(dayLink('2026-11-03', 'open')).get(name))).toEqual([
      '2026-11-03',
      'open',
    ]);
    expect(rosterLink('00000000-0000-4000-8000-000000000003', '2026-11')).toBe(
      '/roster?unit=00000000-0000-4000-8000-000000000003&month=2026-11',
    );
    expect(rosterLink('a&b c', '2026-11')).toBe('/roster?unit=a%26b+c&month=2026-11');
    expect(rosterParams.map((name) => query(rosterLink('a&b c', '2026-11')).get(name))).toEqual([
      'a&b c',
      '2026-11',
    ]);
    expect(reassignLink('00000000-0000-4000-8000-000000000062')).toBe(
      '/shifts/reassign?id=00000000-0000-4000-8000-000000000062',
    );
    expect(veinLink('a&b c')).toBe('/shifts/detail?id=a%26b+c');
    expect(reassignLink('a&b c')).toBe('/shifts/reassign?id=a%26b+c');
    expect(approvalsPath).toBe('/approvals');
  });
});
