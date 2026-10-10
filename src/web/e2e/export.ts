import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Page } from '@playwright/test';

const out = fileURLToPath(new URL('../out/', import.meta.url));

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.txt': 'text/plain; charset=utf-8',
  '.json': 'application/json',
  '.woff2': 'font/woff2',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
};

// fileOf maps a page's path to its file in the export, as vein-api does:
// / is index.html, /shifts is shifts.html, and any other file is itself.
function fileOf(path: string): string {
  if (path === '/') return 'index.html';
  return extname(path) ? path.slice(1) : `${path.slice(1)}.html`;
}

export type Api = Record<string, unknown>;

// serveExport answers the page's requests: /api/v1/… from api, keyed by
// "METHOD path" with the query ignored, and everything else from out/.
// An API call api does not answer fails the test with a 599.
export async function serveExport(page: Page, api: Api) {
  await page.route('**/*', async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.startsWith('/api/v1/')) {
      const key = `${route.request().method()} ${url.pathname}`;
      if (!(key in api)) {
        await route.fulfill({ status: 599, body: `no reply for ${key}` });
        return;
      }
      await route.fulfill({ json: api[key] });
      return;
    }
    try {
      const file = fileOf(decodeURIComponent(url.pathname));
      const body = await readFile(join(out, file));
      await route.fulfill({
        body,
        contentType: types[extname(file)] ?? 'application/octet-stream',
      });
    } catch {
      await route.fulfill({ status: 404, body: 'not found' });
    }
  });
}

// overflow is how many CSS pixels the page is wider than the screen: 0
// when nothing makes a 360 px phone scroll sideways.
export async function overflow(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}
