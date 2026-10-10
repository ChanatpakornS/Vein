import { defineConfig, devices } from '@playwright/test';

// `pnpm shots` screenshots the built export in out/ (shots/), so
// `pnpm build` first: each screen on a 360 px phone and a 1280 px desktop.
// It is apart from `pnpm test:e2e`, which checks rather than pictures.
const common = { baseURL: 'http://vein.test', locale: 'th-TH', timezoneId: 'Asia/Bangkok' };

export default defineConfig({
  testDir: 'shots',
  outputDir: 'test-results/shots-run',
  reporter: 'list',
  projects: [
    {
      name: '360',
      use: { ...devices['Pixel 5'], ...common, viewport: { width: 360, height: 740 } },
    },
    {
      name: '1280',
      use: { ...devices['Desktop Chrome'], ...common, viewport: { width: 1280, height: 800 } },
    },
  ],
});
