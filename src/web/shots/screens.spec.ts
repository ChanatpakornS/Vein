import { test } from '@playwright/test';
import { serveExport } from '../e2e/export';
import { api, date, decide, shift, ward } from './fixture';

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
