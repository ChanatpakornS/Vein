// Checks the static export in out/ against the Content-Security-Policy
// vein-api sends with it (src/server/internal/httpapi/web.go): inline
// scripts are allowed by their hashes, which vein-api works out when it
// starts, but styles only from files. Exits 1, naming the page, if any
// exported page has a <style> element or a style attribute, which the
// browser would refuse to apply.
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';

const out = new URL('../out/', import.meta.url);
const inlineStyle = /<style[\s>]|\sstyle=/i;
let failed = false;
for (const name of await readdir(out, { recursive: true })) {
  if (!name.endsWith('.html')) continue;
  const html = await readFile(join(out.pathname, name), 'utf8');
  if (inlineStyle.test(html)) {
    console.error(`out/${name} has an inline style, which the CSP blocks; use Tailwind classes`);
    failed = true;
  }
}
process.exit(failed ? 1 : 0);
