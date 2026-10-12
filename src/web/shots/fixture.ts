import type { Api } from '../e2e/export';

// The mocked API the screenshots are taken against: the phone checks'
// long Thai names (e2e/phone.spec.ts), with the person allowed to manage the
// organisation, its people and the ward's roster, so the dashboard and the
// setup screens show everything.

export const ward = {
  id: '00000000-0000-4000-8000-000000000003',
  parentId: '00000000-0000-4000-8000-000000000002',
  name: 'หอผู้ป่วยอายุรกรรมหญิงชั้นห้าตึกเฉลิมพระเกียรติ',
  boundary: false,
};
const units = [
  { id: '00000000-0000-4000-8000-000000000001', name: 'โรงพยาบาลวัฒนา', boundary: true },
  {
    id: '00000000-0000-4000-8000-000000000002',
    parentId: '00000000-0000-4000-8000-000000000001',
    name: 'กลุ่มงานการพยาบาลผู้ป่วยอายุรกรรม',
    boundary: true,
  },
  ward,
];
const nursing = {
  id: '00000000-0000-4000-8000-000000000010',
  name: 'พยาบาลวิชาชีพ',
  ranks: [
    { id: '00000000-0000-4000-8000-000000000012', name: 'พยาบาลวิชาชีพชำนาญการพิเศษ', level: 2 },
  ],
};
const night = {
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'เวรดึกต่อเนื่องข้ามวัน',
  start: '20:00',
  lengthMinutes: 720,
  colour: '#1e3a8a',
  trackId: nursing.id,
};
const me = {
  id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
  staffId: 'A0001',
  name: 'สมศรีสุดาวรรณ ประเสริฐวงศ์ตระกูลไพบูลย์',
};
export const date = '2026-11-03';
export const shift = {
  id: '00000000-0000-4000-8000-000000000062',
  unitId: ward.id,
  date,
  shiftTypeId: night.id,
  trackId: nursing.id,
  minRankId: nursing.ranks[0]?.id ?? '',
  startsAt: `${date}T20:00:00+07:00`,
  endsAt: '2026-11-04T08:00:00+07:00',
  holder: { id: me.id, name: me.name },
  status: 'rostered',
};
const veins = { timeZone: 'Asia/Bangkok', shifts: [shift] };

export const api: Api = {
  'GET /api/v1/session': {
    person: me,
    passwordSet: true,
    lineLinked: false,
    lineAvailable: true,
    grants: [
      {
        unitId: ward.id,
        permissions: [
          'org.manage',
          'trade.approve',
          'roster.view',
          'roster.manage',
          'people.manage',
        ],
      },
    ],
    units: [ward.id],
  },
  'GET /api/v1/org': {
    name: 'โรงพยาบาลวัฒนาเฉลิมพระเกียรติ',
    slug: 'wattana',
    defaultLanguage: 'th',
    timeZone: 'Asia/Bangkok',
  },
  'GET /api/v1/notifications': {
    unread: 1,
    notices: [
      {
        id: '00000000-0000-4000-8000-000000000071',
        kind: 'roster.published',
        createdAt: '2026-10-20T10:00:00+07:00',
        read: false,
        roster: {
          id: '00000000-0000-4000-8000-000000000050',
          unitId: ward.id,
          unitName: ward.name,
          month: '2026-11',
        },
      },
    ],
  },
  'GET /api/v1/units': units,
  'GET /api/v1/tracks': [nursing],
  'GET /api/v1/shift-types': [night],
  'GET /api/v1/my-shifts': veins,
  'GET /api/v1/unit-shifts': {
    timeZone: 'Asia/Bangkok',
    shifts: [
      shift,
      {
        ...shift,
        id: '00000000-0000-4000-8000-000000000064',
        holder: undefined,
        status: 'vacancy',
      },
    ],
  },
  [`GET /api/v1/shifts/${shift.id}`]: {
    ...shift,
    rosterStatus: 'published',
    timeZone: 'Asia/Bangkok',
    history: [
      {
        at: '2026-10-20T09:00:00+07:00',
        action: 'shift.created',
        actor: 'รัชนีพรรณ หัวหน้าหอผู้ป่วยอายุรกรรม',
        changes: [
          { field: 'date', to: date },
          { field: 'shiftType', to: night.id },
          { field: 'holder', to: me.name },
        ],
      },
      {
        at: '2026-10-20T10:00:00+07:00',
        action: 'roster.published',
        actor: 'รัชนีพรรณ',
        changes: [],
      },
    ],
  },
};

const steps = ['tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings'] as const;
api['GET /api/v1/setup'] = { steps: steps.map((step, i) => ({ step, done: i < 3 })) };

// The trades: the person's own shift offered with two requests waiting for
// them to pick one, and a colleague's shift they asked for; an open shift
// with baht on top; one trade waiting for the person to approve.
const colleague = { id: '00000000-0000-4000-8000-000000000033', name: 'วิไลวรรณ ศรีสุข' };
const listing = {
  id: '00000000-0000-4000-8000-000000000081',
  shiftId: shift.id,
  kind: 'release',
  state: 'open',
  listedBy: shift.holder.id,
  onTop: 500,
  createdAt: '2026-10-28T09:00:00+07:00',
};
const later = {
  ...shift,
  id: '00000000-0000-4000-8000-000000000065',
  date: '2026-11-07',
  startsAt: '2026-11-07T20:00:00+07:00',
  endsAt: '2026-11-08T08:00:00+07:00',
  holder: colleague,
};
api['GET /api/v1/my-trades'] = {
  timeZone: 'Asia/Bangkok',
  listings: [{ listing, shift: { ...shift, listing }, requests: 2 }],
  requests: [
    {
      request: {
        id: '00000000-0000-4000-8000-000000000091',
        listingId: '00000000-0000-4000-8000-000000000082',
        requester: { id: shift.holder.id, name: shift.holder.name },
        state: 'active',
        createdAt: '2026-10-29T10:00:00+07:00',
      },
      shift: later,
    },
  ],
};
api['GET /api/v1/open-shifts'] = {
  timeZone: 'Asia/Bangkok',
  shifts: [
    {
      shift: {
        ...later,
        id: '00000000-0000-4000-8000-000000000066',
        holder: undefined,
        status: 'vacancy',
        listing: {
          id: '00000000-0000-4000-8000-000000000083',
          kind: 'vacancy',
          state: 'open',
          onTop: 800,
        },
      },
      report: { outcome: 'pass', results: [] },
      canRequest: true,
      requested: false,
    },
  ],
};
api['GET /api/v1/approvals'] = {
  timeZone: 'Asia/Bangkok',
  approvals: [{ listing, shift: { ...shift, listing }, picked: colleague, requests: 2 }],
};
api[`GET /api/v1/shifts/${shift.id}/trade`] = {
  shiftId: shift.id,
  cutoffAt: '2026-11-02T20:00:00+07:00',
  toggles: { reasonRequired: false, onTop: true },
  canRelease: false,
  listing,
  canRequest: false,
  requests: [
    {
      id: '00000000-0000-4000-8000-000000000092',
      listingId: listing.id,
      requester: colleague,
      state: 'active',
      createdAt: '2026-10-29T08:00:00+07:00',
      report: { outcome: 'pass', results: [] },
    },
  ],
};

// The setup screens: the ward's published November, its people, one of
// them inactive, and the hospital's settings with LINE not yet connected.
const leaver = {
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N0001',
  name: 'กาญจนาภรณ์ ศรีสุวรรณวิไลวงศ์',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: false,
  erased: false,
};
api['GET /api/v1/people'] = [{ ...leaver, ...me, active: true }, leaver];
api[`GET /api/v1/units/${ward.id}/rosters/2026-11`] = {
  id: '00000000-0000-4000-8000-000000000050',
  unitId: ward.id,
  month: '2026-11',
  status: 'published',
  revision: 3,
  publishedAt: '2026-10-20T10:00:00+07:00',
  timeZone: 'Asia/Bangkok',
  canManage: true,
  people: [
    {
      id: me.id,
      staffId: me.staffId,
      name: me.name,
      trackId: nursing.id,
      rankId: nursing.ranks[0]?.id ?? '',
      member: true,
    },
  ],
  shifts: [
    {
      id: shift.id,
      date,
      shiftTypeId: night.id,
      holderId: me.id,
      minRankId: shift.minRankId,
      startsAt: shift.startsAt,
      endsAt: shift.endsAt,
      traded: false,
    },
  ],
};
api['GET /api/v1/settings'] = {
  tradeCutoffHours: 48,
  defaultLanguage: 'th',
  line: { connected: false },
};
