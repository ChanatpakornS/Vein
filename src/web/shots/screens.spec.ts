import { type Page, test } from '@playwright/test';
import { type Api, serveExport } from '../e2e/export';
import { api, date, decide, lineConnected, lockedRest, releasable, shift, ward } from './fixture';

// Screenshots of each screen at a 360 px phone and a 1280 px desktop, in
// Thai, against the mocked API, for reviewing a visual change: `pnpm shots`
// writes them to test-results/shots/<width>/<name>.png, a project per width. They assert nothing;
// the e2e checks do that.
const screens: [string, string][] = [
  ['sign-in', '/sign-in'],
  ['first-sign-in', '/first-sign-in'],
  ['set-password', '/set-password'],
  ['dashboard', '/'],
  ['calendar', '/calendar?month=2026-11'],
  ['shifts-mine', `/shifts?date=${date}`],
  ['shifts-unit', `/shifts?date=${date}&tab=unit`],
  ['shift-detail', `/shifts/detail?id=${shift.id}`],
  ['account', '/account'],
  ['approvals', '/approvals'],
  ['decide', decide],
  ['roster', `/roster?unit=${ward.id}&month=2026-11`],
  ['audit', '/audit'],
  ['link-line', '/link-line'],
  ['admin', '/admin'],
  ['units', '/admin/units'],
  ['tracks', '/admin/tracks'],
  ['shift-types', '/admin/shift-types'],
  ['people', '/admin/people'],
  ['roles', '/admin/roles'],
  ['rules', '/admin/rules'],
  ['settings', '/admin/settings'],
];

for (const [name, path] of screens) {
  test(name, async ({ page }, info) => {
    await page.clock.setFixedTime(new Date('2026-11-03T09:00:00+07:00'));
    await serveExport(page, api);
    await page.goto(path);
    await page.waitForLoadState('networkidle');
    await page.evaluate(async () => {
      await document.fonts.ready;
    });
    await page.screenshot({
      path: `test-results/shots/${info.project.name}/${name}.png`,
      fullPage: true,
    });
  });
}

// The states a screen reaches only by acting on it, each pictured once its
// steps are done, against api with the state's own replies: the three boxes
// that ask before a change, and a field sent invalid.
const states: { name: string; path: string; replies?: Api; act: (page: Page) => Promise<void> }[] =
  [
    {
      name: 'roles-confirm',
      path: '/admin/roles',
      act: async (page) => {
        await page.getByRole('button', { name: /^นำบทบาท/ }).click();
        await page.getByRole('button', { name: 'ใช่', exact: true }).waitFor();
      },
    },
    {
      name: 'settings-confirm',
      path: '/admin/settings',
      replies: lineConnected,
      act: async (page) => {
        await page.getByRole('button', { name: 'ยกเลิกการเชื่อมต่อ LINE', exact: true }).click();
        await page
          .getByRole('button', { name: 'ใช่ ยกเลิกการเชื่อมต่อ LINE', exact: true })
          .waitFor();
      },
    },
    {
      name: 'rules-confirm',
      path: `/admin/rules?unit=${ward.id}`,
      replies: lockedRest,
      act: async (page) => {
        await page
          .getByRole('button', { name: 'แก้ไข เวลาพักขั้นต่ำระหว่างเวร', exact: true })
          .click();
        await page.getByRole('button', { name: 'ใช้ค่าจากระดับบน', exact: true }).click();
        await page.getByRole('button', { name: 'ลบค่าและการล็อก', exact: true }).waitFor();
      },
    },
    {
      name: 'shift-detail-invalid',
      path: `/shifts/detail?id=${shift.id}`,
      replies: releasable,
      act: async (page) => {
        // Spaces pass the browser's own check of a required field; the
        // form's catches them.
        await page.getByRole('textbox', { name: 'เหตุผล', exact: true }).fill('   ');
        await page.getByRole('button', { name: 'ประกาศแลกเวรนี้', exact: true }).click();
        await page.getByRole('alert').filter({ hasText: 'โปรดระบุเหตุผล' }).waitFor();
      },
    },
  ];

for (const { name, path, replies, act } of states) {
  test(name, async ({ page }, info) => {
    // A colour fading in under the pointer the last step left behind would
    // picture a moment, not the state: no motion from the first paint, none
    // left running in the shot, and the pointer away.
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.clock.setFixedTime(new Date('2026-11-03T09:00:00+07:00'));
    await serveExport(page, { ...api, ...replies });
    await page.goto(path);
    await page.waitForLoadState('networkidle');
    await page.evaluate(async () => {
      await document.fonts.ready;
    });
    await act(page);
    await page.mouse.move(0, 0);
    await page.screenshot({
      path: `test-results/shots/${info.project.name}/${name}.png`,
      fullPage: true,
      animations: 'disabled',
    });
  });
}
