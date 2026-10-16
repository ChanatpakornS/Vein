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

// read is link's query as the screen it leads to reads it: the value of
// each of names, by name, or null where the link leaves one out.
function read(link: string, names: readonly string[]): Record<string, string | null> {
  const query = new URL(link, 'http://localhost').searchParams;
  return Object.fromEntries(names.map((name) => [name, query.get(name)]));
}

describe('the routes features share', () => {
  it('are each exactly this path and query, with the values escaped', () => {
    expect(approvalsPath).toBe('/approvals');
    expect(veinLink('00000000-0000-4000-8000-000000000062')).toBe(
      '/shifts/detail?id=00000000-0000-4000-8000-000000000062',
    );
    expect(veinLink('a&b c')).toBe('/shifts/detail?id=a%26b+c');
    expect(reassignLink('00000000-0000-4000-8000-000000000062')).toBe(
      '/shifts/reassign?id=00000000-0000-4000-8000-000000000062',
    );
    expect(reassignLink('a&b c')).toBe('/shifts/reassign?id=a%26b+c');
    expect(dayLink('2026-11-03')).toBe('/shifts?date=2026-11-03');
    expect(dayLink('2026-11-03', 'unit')).toBe('/shifts?date=2026-11-03&tab=unit');
    expect(dayLink('2026-11-03', 'open')).toBe('/shifts?date=2026-11-03&tab=open');
    expect(openShiftsLink()).toBe('/shifts?tab=open');
    expect(rosterLink('00000000-0000-4000-8000-000000000003', '2026-11')).toBe(
      '/roster?unit=00000000-0000-4000-8000-000000000003&month=2026-11',
    );
    expect(rosterLink('a&b c', '2026-11')).toBe('/roster?unit=a%26b+c&month=2026-11');
  });

  it('write each value under the name its screen reads it by', () => {
    expect(read(dayLink('2026-11-03', 'open'), veinListParams)).toEqual({
      date: '2026-11-03',
      tab: 'open',
    });
    expect(read(dayLink('2026-11-03'), veinListParams)).toEqual({ date: '2026-11-03', tab: null });
    expect(read(openShiftsLink(), veinListParams)).toEqual({ date: null, tab: 'open' });
    expect(read(rosterLink('a&b c', '2026-11'), rosterParams)).toEqual({
      unit: 'a&b c',
      month: '2026-11',
    });
  });
});
