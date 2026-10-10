import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { overflow, serveExport, type Api } from './export';

// QA acceptance checks for VEIN-063. AC-12: every staff screen is usable on
// a low-end phone, down to 320 px, with no sideways scrolling anywhere, not
// only on the page itself, and with Thai text of realistic length. AC-11:
// Thai is the default and shows Buddhist-era years, with an English option.

const longUnit =
  'หอผู้ป่วยวิกฤตศัลยกรรมหัวใจและทรวงอกชั้นสิบสองอาคารเฉลิมพระเกียรติสมเด็จพระเทพรัตนราชสุดา (CVT-ICU)';
const ward = {
  id: '00000000-0000-4000-8000-000000000103',
  parentId: '00000000-0000-4000-8000-000000000102',
  name: longUnit,
  boundary: false,
};
const units = [
  { id: '00000000-0000-4000-8000-000000000101', name: 'โรงพยาบาลวัฒนา', boundary: true },
  {
    id: '00000000-0000-4000-8000-000000000102',
    parentId: '00000000-0000-4000-8000-000000000101',
    name: 'กลุ่มงานการพยาบาลผู้ป่วยศัลยกรรมหัวใจและทรวงอก',
    boundary: true,
  },
  ward,
];
const nursing = {
  id: '00000000-0000-4000-8000-000000000110',
  name: 'พยาบาลวิชาชีพ',
  ranks: [
    {
      id: '00000000-0000-4000-8000-000000000112',
      name: 'พยาบาลวิชาชีพชำนาญการพิเศษด้านการพยาบาลผู้ป่วยวิกฤต',
      level: 2,
    },
  ],
};
const night = {
  id: '00000000-0000-4000-8000-000000000121',
  code: 'ดบ',
  label: 'เวรดึกต่อบ่ายต่อเนื่องข้ามวัน',
  start: '16:00',
  lengthMinutes: 960,
  colour: '#1e3a8a',
  trackId: nursing.id,
};
const me = {
  id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e99',
  staffId: 'A0099',
  name: 'ประภัสสรศรีสุดาวรรณ ประเสริฐวงศ์ตระกูลไพบูลย์สุข',
};
const date = '2026-11-03';
const shift = {
  id: '00000000-0000-4000-8000-000000000162',
  unitId: ward.id,
  date,
  shiftTypeId: night.id,
  trackId: nursing.id,
  minRankId: nursing.ranks[0]?.id ?? '',
  startsAt: `${date}T16:00:00+07:00`,
  endsAt: '2026-11-04T08:00:00+07:00',
  holder: { id: me.id, name: me.name },
  status: 'rostered',
};
// Every day of the month carries a shift, so every calendar cell has a
// badge, the last column's included.
const month = Array.from({ length: 30 }, (_, i) => {
  const d = `2026-11-${String(i + 1).padStart(2, '0')}`;
  return {
    ...shift,
    id: `00000000-0000-4000-8000-${String(200 + i).padStart(12, '0')}`,
    date: d,
    startsAt: `${d}T16:00:00+07:00`,
  };
});

const api: Api = {
  'GET /api/v1/session': {
    person: me,
    passwordSet: true,
    lineLinked: false,
    lineAvailable: true,
    grants: [],
    units: [ward.id],
  },
  'GET /api/v1/org': {
    name: 'โรงพยาบาลวัฒนาเฉลิมพระเกียรติสมเด็จพระเทพรัตนราชสุดา',
    slug: 'wattana',
    defaultLanguage: 'th',
    timeZone: 'Asia/Bangkok',
  },
  'GET /api/v1/notifications': {
    unread: 1,
    notices: [
      {
        id: '00000000-0000-4000-8000-000000000171',
        kind: 'roster.published',
        createdAt: '2026-10-20T10:00:00+07:00',
        read: false,
        roster: {
          id: '00000000-0000-4000-8000-000000000150',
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
  'GET /api/v1/my-shifts': { timeZone: 'Asia/Bangkok', shifts: month },
  'GET /api/v1/unit-shifts': {
    timeZone: 'Asia/Bangkok',
    shifts: [
      shift,
      {
        ...shift,
        id: '00000000-0000-4000-8000-000000000164',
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
        actor: 'รัชนีพรรณวิไลลักษณ์ หัวหน้าหอผู้ป่วยวิกฤตศัลยกรรมหัวใจ',
        changes: [
          { field: 'date', to: date },
          { field: 'shiftType', to: night.id },
          { field: 'holder', to: me.name },
        ],
      },
    ],
  },
};

// The phone's clock reads 3 November 2026 in Bangkok, so the dashboard's
// next seven days and the calendar's today include the shift.
async function open(page: Page, path: string) {
  await page.clock.setFixedTime(new Date('2026-11-03T09:00:00+07:00'));
  await serveExport(page, api);
  await page.goto(path);
}

// sideways lists what would make a phone scroll or cut off sideways: an
// element that pokes out of the screen, or a box of its own that scrolls
// sideways. A single-line `truncate` (ellipsis) is a deliberate cut and
// is not counted.
async function sideways(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const found: string[] = [];
    const name = (el: Element) =>
      `<${el.tagName.toLowerCase()}> "${el.textContent.trim().slice(0, 40)}"`;
    for (const el of document.body.querySelectorAll('*')) {
      const r = el.getBoundingClientRect();
      if (r.width <= 1 || r.height <= 1) continue;
      const style = getComputedStyle(el);
      if (r.right > width + 0.5 || r.left < -0.5) {
        found.push(
          `${name(el)} spans ${r.left.toFixed(0)}..${r.right.toFixed(0)} of ${String(width)}`,
        );
      }
      const scrolls = style.overflowX === 'auto' || style.overflowX === 'scroll';
      if (scrolls && el.scrollWidth > el.clientWidth + 1) {
        found.push(`${name(el)} scrolls sideways by ${String(el.scrollWidth - el.clientWidth)}`);
      }
      const clips = style.overflowX === 'hidden' || style.overflowX === 'clip';
      if (clips && style.textOverflow !== 'ellipsis' && el.scrollWidth > el.clientWidth + 1) {
        found.push(`${name(el)} cuts off ${String(el.scrollWidth - el.clientWidth)} px`);
      }
    }
    return found;
  });
}

const pages: [string, string, RegExp][] = [
  ['the dashboard', '/', /3 พ\.ย\. 2569/],
  ['the calendar', '/calendar?month=2026-11', /พฤศจิกายน 2569/],
  ['the vein list', `/shifts?date=${date}`, /3 พฤศจิกายน พ\.ศ\. 2569/],
  ['the unit’s vein list', `/shifts?date=${date}&tab=unit`, /3 พฤศจิกายน พ\.ศ\. 2569/],
  ['the shift', `/shifts/detail?id=${shift.id}`, /3 พ\.ย\. 2569/],
];

for (const width of [320, 360]) {
  test.describe(`at ${String(width)} px`, () => {
    test.use({ viewport: { width, height: 640 } });

    for (const [screen, path, thai] of pages) {
      test(`AC-12 ${screen} has nothing sideways with a long unit name, in Thai with พ.ศ. dates (AC-11)`, async ({
        page,
      }) => {
        await open(page, path);
        await expect(page.getByText(thai).first()).toBeVisible();
        await expect(page.locator('html')).toHaveAttribute('lang', 'th');
        if (screen !== 'the calendar') {
          await expect(page.getByText(longUnit, { exact: false }).first()).toBeVisible();
        }
        // AC-11: Thai never shows the Common Era year.
        expect(await page.locator('body').innerText()).not.toContain('2026');
        expect(await overflow(page)).toBe(0);
        expect(await sideways(page)).toEqual([]);
      });
    }

    test('AC-12 the unit’s tab is the one shown, with its vacancy, on a phone', async ({
      page,
    }) => {
      await open(page, `/shifts?date=${date}&tab=unit`);
      await expect(page.getByRole('tab', { name: 'ตารางเวรหน่วยของฉัน' })).toHaveAttribute(
        'aria-selected',
        'true',
      );
      await expect(page.getByText(/เวรว่าง/).first()).toBeVisible();
      expect(await sideways(page)).toEqual([]);
    });

    for (const [screen, path, nav, before, after, moved] of [
      [
        'the vein list',
        `/shifts?date=${date}`,
        'วัน',
        'วันก่อน',
        'วันถัดไป',
        /4 พฤศจิกายน พ\.ศ\. 2569/,
      ],
      [
        'the calendar',
        '/calendar?month=2026-11',
        'เดือน',
        'เดือนก่อน',
        'เดือนถัดไป',
        /ธันวาคม 2569/,
      ],
    ] as const) {
      test(`AC-12 the buttons of ${screen} are whole, on one line, big enough to tap and work`, async ({
        page,
      }) => {
        await open(page, path);
        const bar = page.getByRole('navigation', { name: nav, exact: true });
        const heading = bar.getByRole('heading');
        await expect(heading).toBeVisible();
        const headBox = await heading.boundingBox();
        for (const label of [before, after]) {
          const button = bar.getByRole('button', { name: label, exact: true });
          await expect(button).toBeVisible();
          await expect(button).toBeEnabled();
          const box = await button.boundingBox();
          expect(box).not.toBeNull();
          if (!box || !headBox) return;
          // On screen, at least 24 px each way (WCAG 2.5.8), clear of the
          // heading between the buttons.
          expect(box.x).toBeGreaterThanOrEqual(0);
          expect(box.x + box.width).toBeLessThanOrEqual(width);
          expect(box.width).toBeGreaterThanOrEqual(24);
          expect(box.height).toBeGreaterThanOrEqual(24);
          const apart =
            box.x + box.width <= headBox.x + 0.5 || headBox.x + headBox.width <= box.x + 0.5;
          expect(apart).toBe(true);
          // The whole label shows on one line.
          const fits = await button.evaluate((el) => {
            const range = document.createRange();
            range.selectNodeContents(el);
            const tops = new Set([...range.getClientRects()].map((r) => Math.round(r.top)));
            return tops.size === 1 && el.scrollWidth <= el.clientWidth + 1;
          });
          expect(fits).toBe(true);
        }
        await bar.getByRole('button', { name: after, exact: true }).tap();
        await expect(heading).toHaveText(moved);
        expect(await sideways(page)).toEqual([]);
      });
    }

    test('AC-12 the calendar marks only today, in bold and with a ring, not by colour alone', async ({
      page,
    }) => {
      await open(page, '/calendar?month=2026-11');
      const today = page.locator('a[aria-current="date"]');
      await expect(today).toHaveCount(1);
      await expect(today).toHaveAccessibleName(/3 พ\.ย\. 2569/);
      const look = (el: Element) => {
        const s = getComputedStyle(el);
        return { weight: Number(s.fontWeight), ring: s.boxShadow };
      };
      const marked = await today.evaluate(look);
      expect(marked.weight).toBeGreaterThanOrEqual(600);
      expect(marked.ring).not.toBe('none');
      // Another day looks plain, so the mark tells today apart.
      const other = await page.getByRole('link', { name: /^\S+ 4 พ\.ย\. 2569/ }).evaluate(look);
      expect(other.weight).toBeLessThan(600);
      expect(other.ring).toBe('none');
      // The ring sits inside the cell, so it neither poke out nor hides.
      expect(await sideways(page)).toEqual([]);
    });

    // AC-11 offers English, and AC-12 covers any staff screen, so a staff
    // member who picks English must not scroll sideways either.
    for (const [screen, path, english] of [
      ['the dashboard', '/', /Nov 3, 2026/],
      ['the calendar', '/calendar?month=2026-11', /November 2026/],
      ['the vein list', `/shifts?date=${date}`, /November 3, 2026/],
      ['the unit’s vein list', `/shifts?date=${date}&tab=unit`, /November 3, 2026/],
      ['the shift', `/shifts/detail?id=${shift.id}`, /Nov 3, 2026/],
    ] as const) {
      test(`AC-12 ${screen} in English, the AC-11 option, has nothing sideways`, async ({
        page,
      }) => {
        await open(page, path);
        await expect(page.getByText(/2569/).first()).toBeVisible();
        await page.getByRole('button', { name: 'English', exact: true }).tap();
        await expect(page.getByText(english).first()).toBeVisible();
        expect(await sideways(page)).toEqual([]);
        expect(await overflow(page)).toBe(0);
      });
    }
  });
}
