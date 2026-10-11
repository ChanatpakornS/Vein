// Checks the theme in app/globals.css for contrast: every pair of colour
// roles the components put together, text on its background, a control's
// border and the focus ring on theirs, against WCAG 2.2 AA (4.5:1 for
// text, 3:1 for the rest). A role names a palette step, var(--color-…),
// which this resolves down to a hex colour. Prints each pair and exits 1,
// naming the pairs that fail, when any does, or when a role cannot be read,
// so a new CI palette cannot ship unreadable.
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';

const css = await readFile(fileURLToPath(new URL('../app/globals.css', import.meta.url)), 'utf8');

const vars = new Map();
for (const [, name, value] of css.matchAll(/--color-([\w-]+):\s*([^;]+);/g)) {
  vars.set(name, value.trim());
}

// hex resolves the role name to a #rrggbb colour, following var() references.
function hex(name, seen = new Set()) {
  if (seen.has(name)) throw new Error(`--color-${name} refers to itself`);
  seen.add(name);
  const value = vars.get(name);
  if (value === undefined) throw new Error(`--color-${name} is not defined`);
  const ref = /^var\(--color-([\w-]+)\)$/.exec(value);
  if (ref?.[1]) return hex(ref[1], seen);
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(value);
  if (short) return `#${short[1]}${short[1]}${short[2]}${short[2]}${short[3]}${short[3]}`;
  if (/^#[0-9a-f]{6}$/i.test(value)) return value;
  throw new Error(`--color-${name} is ${value}: write a palette step as #rrggbb to check it`);
}

// luminance is the relative luminance of a #rrggbb colour (WCAG 2.2).
function luminance(colour) {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(colour.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function ratio(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const text = 4.5;
const graphic = 3;

// pairs are [foreground role, background role, minimum ratio], one for
// each way the components combine the roles.
const pairs = [
  ['foreground', 'background', text],
  ['foreground', 'surface', text],
  ['foreground', 'muted', text],
  ['muted-foreground', 'background', text],
  ['muted-foreground', 'surface', text],
  ['muted-foreground', 'muted', text],
  ['primary', 'background', text],
  ['primary', 'surface', text],
  ['primary', 'accent', text],
  ['primary', 'secondary-soft', text],
  ['primary-foreground', 'primary', text],
  ['primary-foreground', 'primary-hover', text],
  ['accent-foreground', 'accent', text],
  ['secondary-foreground', 'secondary', text],
  ['secondary-foreground', 'secondary-hover', text],
  ['secondary-soft-foreground', 'secondary-soft', text],
  ['foreground', 'secondary-soft', text],
  ['danger', 'background', text],
  ['danger', 'surface', text],
  ['danger', 'danger-soft', text],
  ['danger-foreground', 'danger', text],
  ['warning', 'warning-soft', text],
  ['success', 'success-soft', text],
  ['input', 'surface', graphic],
  ['input', 'background', graphic],
  ['ring', 'background', graphic],
  ['ring', 'surface', graphic],
];

let failed = false;
for (const [fg, bg, min] of pairs) {
  let r;
  try {
    r = ratio(hex(fg), hex(bg));
  } catch (err) {
    console.error(err instanceof Error ? err.message : String(err));
    failed = true;
    continue;
  }
  const ok = r >= min;
  failed ||= !ok;
  const line = `${ok ? 'ok  ' : 'FAIL'} ${fg} on ${bg}: ${r.toFixed(2)}:1 (needs ${String(min)}:1)`;
  if (ok) console.log(line);
  else console.error(line);
}
process.exit(failed ? 1 : 0);
