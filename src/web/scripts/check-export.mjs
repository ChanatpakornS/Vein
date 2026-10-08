// Checks the static export in out/ against the Content-Security-Policy
// vein-api sends with it (src/server/internal/httpapi/web.go): inline
// scripts are allowed by their hashes, which vein-api works out when it
// starts, but styles only from files. Exits 1, naming the page, if any
// exported page has a <style> element or a style attribute, which the
// browser would refuse to apply, and exits 1 if out/ has no page at all.
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

// out is a file path, decoded from the module's URL, so a checkout under a
// directory with a space or another escaped character works.
const out = fileURLToPath(new URL('../out/', import.meta.url));
const inlineStyle = /<style[\s>]|\sstyle=/i;
let failed = false;
let checked = 0;
for (const name of await readdir(out, { recursive: true })) {
  if (!name.endsWith('.html')) continue;
  checked++;
  const html = await readFile(join(out, name), 'utf8');
  if (inlineStyle.test(html)) {
    console.error(`out/${name} has an inline style, which the CSP blocks; use Tailwind classes`);
    failed = true;
  }
}
if (checked === 0) {
  console.error('out/ has no page to check; did next build write the export?');
  failed = true;
}
process.exit(failed ? 1 : 0);
