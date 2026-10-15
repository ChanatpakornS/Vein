import type { Roster, Shift } from '@/lib/api/types';
import { morning, nursing, ward } from './admin';
import { session } from './session';

// The roster screens' fixture: Ward 5's November 2026, with the signed-in
// person of session() and Ann, and a night type besides the morning one.
// Its month is plain data, given in the URL: no test of it reads the clock,
// so it never goes out of date.
export const month = '2026-11';
export const me = session().person;
export const ann = {
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N0001',
  name: 'Ann',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  member: true,
};
export const night = {
  ...morning,
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'Night',
  start: '20:00',
  lengthMinutes: 720,
};

// shift is holderId's shift of type on day of the month m, with its times
// at offset, as the API writes them in the organisation's zone.
export function shift(
  id: string,
  holderId: string,
  type: { id?: string; start: string; lengthMinutes: number },
  day: number,
  offset = '+07:00',
  m = month,
): Shift {
  const date = `${m}-${String(day).padStart(2, '0')}`;
  const startsAt = `${date}T${type.start}:00${offset}`;
  const endsAt = new Date(new Date(startsAt).getTime() + type.lengthMinutes * 60_000);
  return {
    id,
    date,
    shiftTypeId: type.id ?? '',
    holderId,
    minRankId: ann.rankId,
    startsAt,
    endsAt: iso(endsAt, offset),
    traded: false,
  };
}

// iso writes instant at as the API does, with the offset offset.
function iso(at: Date, offset: string): string {
  const sign = offset.startsWith('-') ? -1 : 1;
  const [h, m] = offset.slice(1).split(':').map(Number);
  const local = new Date(at.getTime() + sign * ((h ?? 0) * 60 + (m ?? 0)) * 60_000);
  return local.toISOString().slice(0, 19) + offset;
}

// roster is Ward 5's published November: the person's night on the 1st and
// Ann's morning on the 2nd, changed by overrides.
export function roster(overrides: Partial<Roster> = {}): Roster {
  return {
    id: '00000000-0000-4000-8000-000000000040',
    unitId: ward.id,
    month,
    status: 'published',
    revision: 3,
    publishedAt: '2026-10-20T10:00:00+07:00',
    timeZone: 'Asia/Bangkok',
    canManage: false,
    people: [
      {
        id: me.id,
        staffId: me.staffId,
        name: me.name,
        trackId: nursing.id,
        rankId: ann.rankId,
        member: true,
      },
      ann,
    ],
    shifts: [
      shift('00000000-0000-4000-8000-000000000051', me.id, night, 1),
      shift('00000000-0000-4000-8000-000000000052', ann.id, morning, 2),
    ],
    ...overrides,
  };
}

// rosterPath is the API path of unit unitId's roster for month m.
export function rosterPath(m = month, unitId = ward.id): string {
  return `/api/v1/units/${unitId}/rosters/${m}`;
}
