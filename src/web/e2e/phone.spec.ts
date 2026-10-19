import { expect, type Locator, type Page, test } from '@playwright/test';
import { missedCalls, overflow, serveExport, type Api } from './export';

// AC-12: the staff screens fit a 360 px phone in Thai, the longer of the
// two languages, with long names: no page scrolls sideways. AC-11: the
// dates are Thai, with Buddhist-era years.

const ward = {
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
const date = '2026-11-03';
const shift = {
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

const signedIn = {
  person: me,
  passwordSet: true,
  lineLinked: false,
  lineAvailable: true,
  grants: [],
  units: [ward.id],
};

const api: Api = {
  'GET /api/v1/session': signedIn,
  'GET /api/v1/org': {
    name: 'โรงพยาบาลวัฒนาเฉลิมพระเกียรติ',
    slug: 'wattana',
    defaultLanguage: 'th',
    timeZone: 'Asia/Bangkok',
  },
  // The roster notice, and the two LINE also carries (AC-47, AC-49), whose
  // Thai lines are long.
  'GET /api/v1/notifications': {
    unread: 3,
    notices: [
      {
        id: '00000000-0000-4000-8000-000000000072',
        kind: 'trade.reminder',
        createdAt: '2026-11-02T20:00:00+07:00',
        read: false,
        shiftId: shift.id,
      },
      {
        id: '00000000-0000-4000-8000-000000000073',
        kind: 'digest.daily',
        createdAt: '2026-11-02T18:00:00+07:00',
        read: false,
        count: 12,
      },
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
  // Plan 8's trades: the dashboard's trades and open shifts, and the
  // shift's trade panel, none of them listed.
  'GET /api/v1/my-trades': { timeZone: 'Asia/Bangkok', listings: [], requests: [] },
  'GET /api/v1/open-shifts': { timeZone: 'Asia/Bangkok', shifts: [] },
  [`GET /api/v1/shifts/${shift.id}/trade`]: {
    shiftId: shift.id,
    cutoffAt: '2026-11-03T08:00:00+07:00',
    toggles: { reasonRequired: false, onTop: false },
    canRelease: false,
    canRequest: false,
    requests: [],
  },
  // Plan 9's account: the daily digest, opted in.
  'GET /api/v1/digest': { subscribed: true, sendAt: '07:30' },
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

// A call the mocks do not answer gets a 599, so a screen could pass these
// checks on its error state: fail the test instead.
test.afterEach(({ page }) => {
  expect(missedCalls(page)).toEqual([]);
});

// The phone's clock reads 3 November 2026 in Bangkok, so the dashboard's
// next seven days and the calendar's today include the shift.
// extra replaces or adds mocked replies for one test.
async function open(page: Page, path: string, extra: Api = {}) {
  await page.clock.setFixedTime(new Date('2026-11-03T09:00:00+07:00'));
  await serveExport(page, { ...api, ...extra });
  await page.goto(path);
}

// settled waits for the web fonts, then for the page to stop being wider
// than the screen: a font that loads late can widen a line after the first
// text shows.
async function settled(page: Page) {
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await expect.poll(() => overflow(page)).toBe(0);
}

// Each page, the Thai date it must show, and a check that the mocked data,
// long names and all, rendered.
const pages: [string, string, RegExp, (page: Page) => Promise<void>][] = [
  [
    'the dashboard',
    '/',
    /3 พ\.ย\. 2569/,
    async (page) => {
      const row = page
        .getByRole('list')
        .getByRole('link')
        .filter({ hasText: '3 พ.ย. 2569' })
        .filter({ hasText: ward.name })
        .filter({ hasText: me.name });
      await expect(row).toHaveCount(1);
      await expect(row).toContainText(night.code);
      await expect(
        page.getByText('อีก 12 ชั่วโมงจะถึงเวลาปิดรับการแลกเวรที่รอคุณดำเนินการ'),
      ).toBeVisible();
      await expect(page.getByText('มีเวรว่างใหม่ 12 เวรที่คุณขอรับได้')).toBeVisible();
    },
  ],
  [
    'the calendar',
    '/calendar?month=2026-11',
    /พฤศจิกายน 2569/,
    async (page) => {
      await expect(page.getByRole('link', { name: /^\S+ 3 พ\.ย\. 2569: ด$/ })).toBeVisible();
    },
  ],
  [
    'the vein list',
    `/shifts?date=${date}`,
    /3 พฤศจิกายน พ\.ศ\. 2569/,
    async (page) => {
      await expect(page.getByText(`${ward.name} · ${me.name}`, { exact: true })).toBeVisible();
    },
  ],
  [
    'the unit’s vein list',
    `/shifts?date=${date}&tab=unit`,
    /3 พฤศจิกายน พ\.ศ\. 2569/,
    async (page) => {
      await expect(page.getByText(`${ward.name} · ${me.name}`, { exact: true })).toBeVisible();
      await expect(page.getByText(`${ward.name} · เวรว่าง`, { exact: true })).toBeVisible();
    },
  ],
  [
    'the shift',
    `/shifts/detail?id=${shift.id}`,
    /3 พ\.ย\. 2569/,
    async (page) => {
      await expect(page.getByText(nursing.ranks[0]?.name ?? '', { exact: true })).toBeVisible();
      await expect(page.getByText(me.name, { exact: true }).first()).toBeVisible();
      await expect(page.getByText(night.label).first()).toBeVisible();
    },
  ],
];

for (const [name, path, thai, rendered] of pages) {
  test(`AC-12 ${name} fits a 360 px phone in Thai (AC-11)`, async ({ page }) => {
    await open(page, path);
    await expect(page.getByText(thai).first()).toBeVisible();
    await rendered(page);
    await settled(page);
  });
}

// The person's account, the daily digest and their data (AC-49, AC-61),
// fits the phone too, and the dashboard leads to it.
test('AC-12 my account fits a 360 px phone in Thai (AC-49, AC-61)', async ({ page }) => {
  await open(page, '/');
  await page.getByRole('link', { name: 'บัญชีของฉัน', exact: true }).tap();
  await expect(page).toHaveURL(/\/account$/);
  await expect(page.getByRole('heading', { name: 'บัญชีของฉัน', level: 1 })).toBeVisible();
  await expect(page.getByLabel('รับสรุปประจำวัน')).toBeChecked();
  await expect(page.getByLabel('เวลาส่ง')).toHaveValue('07:30');
  await expect(page.getByRole('button', { name: 'ดาวน์โหลดข้อมูลของฉัน' })).toBeVisible();
  await settled(page);
});

// The audit log (AC-50) fits the phone too, with a long Thai actor, unit
// and target, an override's reason among the changes, and the dashboard
// leads a reader of the audit log to it.
const auditor = 'รัชนีพรรณ หัวหน้าหอผู้ป่วยอายุรกรรมหญิงชั้นห้า';
const audit: Api = {
  'GET /api/v1/session': {
    ...signedIn,
    grants: [{ unitId: ward.id, permissions: ['audit.view'] }],
  },
  'GET /api/v1/audit-events': {
    more: true,
    events: [
      {
        id: '00000000-0000-4000-8000-000000000091',
        at: '2026-11-02T09:30:00+07:00',
        actor: { kind: 'person', name: auditor },
        action: 'listing.approved',
        target: { type: 'shift', id: shift.id, label: `${ward.name} ${date} ${night.label}` },
        unitId: ward.id,
        unitName: ward.name,
        before: { holder: me.name },
        after: {
          holder: 'กาญจนาภรณ์ ศรีสุวรรณวิไลวงศ์',
          override: 'true',
          reason: 'ขาดพยาบาลเวรดึกเนื่องจากมีผู้ป่วยวิกฤตเพิ่มขึ้นในหอผู้ป่วยอย่างต่อเนื่อง',
        },
      },
      {
        id: '00000000-0000-4000-8000-000000000092',
        at: '2026-11-02T08:00:00+07:00',
        actor: { kind: 'system', name: 'Vein' },
        action: 'listing.expired',
        target: { type: 'shift', id: shift.id, label: `${ward.name} ${date}` },
        unitId: ward.id,
        unitName: ward.name,
        before: {},
        after: {},
      },
    ],
  },
};

test('AC-12 the audit log fits a 360 px phone in Thai (AC-50)', async ({ page }) => {
  await open(page, '/', audit);
  await page.getByRole('link', { name: 'บันทึกการตรวจสอบ', exact: true }).tap();
  await expect(page).toHaveURL(/\/audit$/);
  await expect(page.getByRole('heading', { name: 'บันทึกการตรวจสอบ', level: 1 })).toBeVisible();
  await expect(page.getByText(auditor, { exact: true })).toBeVisible();
  await expect(page.getByText(/^2 พ\.ย\. 2569/).first()).toBeVisible();
  await expect(page.getByText(/ขาดพยาบาลเวรดึก/)).toBeVisible();
  await expect(page.getByText('Vein', { exact: true })).toBeVisible();
  await expect(page.getByLabel('หน่วยงาน')).toBeVisible();
  await expect(page.getByRole('button', { name: 'เหตุการณ์ก่อนหน้า' })).toBeVisible();
  await settled(page);
});

// lines is how many lines the text of a button takes.
async function lines(button: Locator): Promise<number> {
  return button.evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
  });
}

// A button that breaks its label across two lines splits a Thai phrase, as
// "วัน / ก่อน" does, which reads badly on a phone; a button that keeps its
// label on one line must still fit the screen, in English too, whose labels
// are longer (AC-12, AC-11).
for (const width of [320, 360]) {
  for (const english of [false, true]) {
    for (const [name, path, nav, heading] of [
      ['the vein list', `/shifts?date=${date}`, english ? 'Days' : 'วัน', /3/],
      ['the calendar', '/calendar?month=2026-11', english ? 'Months' : 'เดือน', /2569|2026/],
    ] as const) {
      const language = english ? 'English' : 'Thai';
      test(`AC-12 the buttons of ${name} fit ${String(width)} px on one line in ${language}`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 640 });
        await open(page, path);
        if (english) {
          await expect(page.getByText(/2569/).first()).toBeVisible();
          await page.getByRole('button', { name: 'English', exact: true }).tap();
          await expect(page.locator('html')).toHaveAttribute('lang', 'en');
        }
        const bar = page.getByRole('navigation', { name: nav, exact: true });
        await expect(bar.getByRole('heading')).toHaveText(heading);
        const buttons = bar.getByRole('button');
        await expect(buttons).toHaveCount(2);
        await settled(page);
        for (let i = 0; i < 2; i++) {
          const button = buttons.nth(i);
          await expect.poll(() => lines(button)).toBe(1);
          const box = await button.boundingBox();
          expect(box).not.toBeNull();
          if (!box) return;
          expect(box.x).toBeGreaterThanOrEqual(0);
          expect(box.x + box.width).toBeLessThanOrEqual(width);
        }
      });
    }
  }
}

// A phone's screen in sunlight washes out a pale background, so the
// calendar marks today in a way that does not rest on colour alone (AC-12).
test('AC-12 the calendar marks today in bold, not by colour alone', async ({ page }) => {
  await open(page, '/calendar?month=2026-11');
  const today = page.locator('a[aria-current="date"]');
  await expect(today).toHaveCount(1);
  const weight = await today.evaluate((el) => Number(getComputedStyle(el).fontWeight));
  expect(weight).toBeGreaterThanOrEqual(600);
});

// A Roster Manager's export of a published month (AC-51) fits the phone,
// and the button saves the month's Excel file the API names, in Thai.
const managerName = 'รัชนีพรรณ หัวหน้าหอผู้ป่วยอายุรกรรมหญิงชั้นห้า';
const rosterManager: Api = {
  'GET /api/v1/session': {
    ...signedIn,
    grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
  },
  [`GET /api/v1/units/${ward.id}/rosters/2026-11`]: {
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
  },
  [`GET /api/v1/units/${ward.id}/rosters/2026-11/export`]: {
    fileName: `${ward.name} 2026-11.xlsx`,
    file: 'UEsDBA==',
  },
};

test('AC-12 a published roster’s export fits a 360 px phone in Thai (AC-51)', async ({ page }) => {
  await open(page, `/roster?unit=${ward.id}&month=2026-11`, rosterManager);
  const button = page.getByRole('button', { name: 'ดาวน์โหลดตารางเวรเป็นไฟล์ Excel' });
  await expect(button).toBeVisible();
  await settled(page);
  const saved = page.waitForEvent('download');
  await button.tap();
  expect((await saved).suggestedFilename()).toBe(`${ward.name} 2026-11.xlsx`);
  await settled(page);
});

// A person's data (AC-61) fits the phone on the people screen: the
// download, the confirmation and the erase button of an inactive person
// with a long Thai name, and an erased person in the list.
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
const peopleManager: Api = {
  'GET /api/v1/session': {
    ...signedIn,
    person: { ...me, name: managerName },
    grants: [{ unitId: ward.id, permissions: ['people.manage'] }],
  },
  'GET /api/v1/people': {
    people: [
      leaver,
      {
        ...leaver,
        id: '00000000-0000-4000-8000-000000000032',
        staffId: 'erased-00000000400080000000000000000032',
        name: '(erased)',
        erased: true,
      },
    ],
  },
  [`GET /api/v1/people/${leaver.id}/data`]: {
    exportedAt: '2026-11-02T18:00:00Z',
    person: {
      id: leaver.id,
      staffId: leaver.staffId,
      name: leaver.name,
      track: nursing.name,
      rank: nursing.ranks[0]?.name ?? '',
      active: false,
      createdAt: '2026-10-01T03:00:00Z',
      deactivatedAt: '2026-11-01T03:00:00Z',
      hasPassword: true,
    },
    units: [{ name: ward.name, home: true }],
    roles: [],
    shifts: [],
    listings: [],
    requests: [],
    decisions: [],
    notices: [],
    actions: [],
  },
};

test('AC-12 a person’s data and erasure fit a 360 px phone in Thai (AC-61)', async ({ page }) => {
  await open(page, '/admin/people', peopleManager);
  await expect(page.getByRole('cell', { name: '(ลบข้อมูลแล้ว)', exact: true })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'ลบข้อมูลแล้ว', exact: true })).toBeVisible();
  await page
    .getByRole('button', { name: `หน่วยงานและคำเชิญของ ${leaver.name}`, exact: true })
    .tap();
  const download = page.getByRole('button', { name: 'ดาวน์โหลดข้อมูลของบุคคลนี้' });
  await expect(download).toBeVisible();
  const erase = page.getByRole('button', { name: 'ลบข้อมูล', exact: true });
  await expect(erase).toBeDisabled();
  await page
    .getByLabel('ฉันเข้าใจว่าการลบข้อมูลย้อนกลับไม่ได้ บันทึกการตรวจสอบจะยังเก็บชื่อไว้')
    .tap();
  await expect(erase).toBeEnabled();
  await settled(page);
  // The file is named for the day it was exported in Bangkok: 3 November.
  const saved = page.waitForEvent('download');
  await download.tap();
  expect((await saved).suggestedFilename()).toBe('vein-data-N0001-2026-11-03.json');
  await settled(page);
});
