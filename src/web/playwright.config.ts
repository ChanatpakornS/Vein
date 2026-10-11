import { defineConfig, devices } from '@playwright/test';

// Playwright checks the static export in out/ in a real browser, on a
// 360 px phone (AC-12). It needs no server: each test serves out/ and
// mocks the API through page.route (e2e/export.ts), so `pnpm build` first.
// The browsers are installed once with `pnpm exec playwright install
// chromium`, or found through PLAYWRIGHT_BROWSERS_PATH. Playwright empties
// its output folder when it starts, so it gets its own, which leaves
// Vitest's test-results/vitest.json alone.
export default defineConfig({
  testDir: 'e2e',
  outputDir: 'test-results/e2e',
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['json', { outputFile: 'test-results/playwright.json' }]],
  use: {
    ...devices['Pixel 5'],
    viewport: { width: 360, height: 740 },
    baseURL: 'http://vein.test',
    locale: 'th-TH',
    timezoneId: 'Asia/Bangkok',
    // Chromium on Linux names a download only in the file system's
    // encoding: under the C locale a Thai file name falls back to
    // "download". A phone runs in UTF-8, so the browser does too.
    launchOptions: { env: { ...process.env, LANG: 'C.UTF-8', LC_ALL: 'C.UTF-8' } },
  },
  projects: [{ name: 'phone', use: { browserName: 'chromium' } }],
});
