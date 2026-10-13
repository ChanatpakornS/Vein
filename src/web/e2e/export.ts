import { readFile, stat } from 'node:fs/promises';
import { extname, isAbsolute, join, relative, resolve } from 'node:path';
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

// missing is true for a file error that means there is no such file.
function missing(err: unknown): boolean {
  return err instanceof Error && 'code' in err && err.code === 'ENOENT';
}

// inside resolves file against out/, or returns '' when it would land
// outside it: a path such as /..%2fpackage.json decodes to ../ only after
// the URL is normalised, so the URL alone does not keep it in.
function inside(file: string): string {
  const full = resolve(out, file);
  const rel = relative(out, full);
  return rel === '' || rel.startsWith('..') || isAbsolute(rel) ? '' : full;
}

const missed = new WeakMap<Page, string[]>();

// missedCalls lists the API calls of page that serveExport had no reply
// for, "METHOD path" each. A test asserts it is empty after it runs (in an
// afterEach), so a check cannot pass on an error state.
export function missedCalls(page: Page): string[] {
  return [...(missed.get(page) ?? [])];
}

// serveExport answers the page's requests: /api/v1/… from api, keyed by
// "METHOD path" with the query ignored, and everything else from out/.
// An API call api does not answer gets a 599 and is recorded for
// missedCalls. It fails at once when out/ holds no export.
export async function serveExport(page: Page, api: Api) {
  try {
    await stat(join(out, 'index.html'));
  } catch (err) {
    if (missing(err)) {
      throw new Error(`${out}index.html is missing: run \`pnpm build\` before the e2e tests`, {
        cause: err,
      });
    }
    throw err;
  }
  const misses: string[] = [];
  missed.set(page, misses);
  await page.route('**/*', async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.startsWith('/api/v1/')) {
      const key = `${route.request().method()} ${url.pathname}`;
      if (!(key in api)) {
        misses.push(key);
        await route.fulfill({ status: 599, body: `no reply for ${key}` });
        return;
      }
      await route.fulfill({ json: api[key] });
      return;
    }
    const file = fileOf(decodeURIComponent(url.pathname));
    const full = inside(file);
    if (!full) {
      await route.fulfill({ status: 403, body: 'outside the export' });
      return;
    }
    let body: Buffer;
    try {
      body = await readFile(full);
    } catch (err) {
      if (!missing(err)) throw err;
      await route.fulfill({ status: 404, body: 'not found' });
      return;
    }
    await route.fulfill({
      body,
      contentType: types[extname(file)] ?? 'application/octet-stream',
    });
  });
}

// overflow is how many CSS pixels the page is wider than the screen: 0
// when nothing makes a 360 px phone scroll sideways.
export async function overflow(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}
