import type { Vein, VeinDetail } from '@/lib/api/types';
import { morning, nursing, ward } from './admin';
import { ann, month, night } from './roster';

// The listing views' fixture: shifts of Ward 5 in the roster fixture's
// month, as the API gives them, in Bangkok's offset. Plain data: no test of
// it reads the clock.

// vein is holder's shift of type on day of the month, rostered to them.
export function vein(
  id: string,
  type: { id?: string; start: string; lengthMinutes: number },
  day: number,
  holder: { id: string; name: string } | null = ann,
  overrides: Partial<Vein> = {},
): Vein {
  const date = `${month}-${String(day).padStart(2, '0')}`;
  const startsAt = `${date}T${type.start}:00+07:00`;
  const end = new Date(new Date(startsAt).getTime() + type.lengthMinutes * 60_000 + 7 * 3_600_000);
  return {
    id,
    unitId: ward.id,
    date,
    shiftTypeId: type.id ?? '',
    trackId: nursing.id,
    minRankId: nursing.ranks[1]?.id ?? '',
    startsAt,
    endsAt: `${end.toISOString().slice(0, 19)}+07:00`,
    ...(holder ? { holder: { id: holder.id, name: holder.name } } : {}),
    status: holder ? 'rostered' : 'vacancy',
    ...overrides,
  };
}

export const annMorning = vein('00000000-0000-4000-8000-000000000061', morning, 2);
export const annNight = vein('00000000-0000-4000-8000-000000000062', night, 3);

// detail is base, by default annMorning, with its history: added on the
// 1st, moved to the 2nd, then published, changed by overrides.
export function detail(overrides: Partial<VeinDetail> = {}, base: Vein = annMorning): VeinDetail {
  return {
    ...base,
    rosterStatus: 'published',
    timeZone: 'Asia/Bangkok',
    history: [
      {
        at: '2026-10-20T09:00:00+07:00',
        action: 'shift.created',
        actor: 'Rosa',
        changes: [
          { field: 'date', to: `${month}-01` },
          { field: 'shiftType', to: morning.id ?? '' },
          { field: 'holder', to: ann.name },
          { field: 'minRank', to: nursing.ranks[1]?.id ?? '' },
        ],
      },
      {
        at: '2026-10-20T09:30:00+07:00',
        action: 'shift.updated',
        actor: 'Rosa',
        changes: [{ field: 'date', from: `${month}-01`, to: `${month}-02` }],
      },
      { at: '2026-10-20T10:00:00+07:00', action: 'roster.published', actor: 'Rosa', changes: [] },
    ],
    ...overrides,
  };
}

// veinPath is the API path of shift id.
export function veinPath(id = annMorning.id): string {
  return `/api/v1/shifts/${id}`;
}
