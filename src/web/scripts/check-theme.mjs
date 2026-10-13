// Checks the theme in app/theme.css, the hospital's design tokens, two ways.
// Contrast: every pair of colour roles the components put together, text
// on its background, a control's border and the focus ring on theirs,
// against WCAG 2.2 AA (4.5:1 for text, 3:1 for the rest). A role names a
// palette step, var(--color-…), which this resolves down to a hex colour.
// Reach: no screen names a colour that is not a role, so a hospital's
// palette reaches every screen, and none names a colour the theme lacks. Prints each pair and exits 1, naming what
// fails, when a pair is below AA, a role cannot be read or a file names
// another colour, so a new CI cannot ship unreadable or half applied.
import { readFile, readdir } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const css = await readFile(join(root, 'app/theme.css'), 'utf8');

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
  ['foreground', 'accent', text],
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

// A colour class that is not a role: one of Tailwind's colours, which
// theme.css turns off, so the class would draw nothing (bg-slate-800,
// text-white), or a palette step, which a hospital's new palette would
// leave out of the roles' checks (bg-primary-700).
const tailwind =
  'slate|gray|zinc|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white';
const step = 'primary|secondary|neutral|danger|warning|success';
const offRole = new RegExp(
  `(?<![\\w-])(?:bg|text|border(?:-[trblxyse])?|ring(?:-offset)?|outline|divide|fill|stroke|from|via|to|decoration|placeholder|accent|caret|shadow)-(?:(?:${tailwind})(?:-\\d+)?|(?:${step})-\\d+)(?:/\\d+)?(?![\\w-])`,
  'g',
);

// A colour class naming a colour the theme does not have, such as
// shadcn/ui's bg-destructive, draws nothing too. The words each prefix
// takes that are not colours (text-sm, border-solid, ring-inset …) pass.
const roles = new Set([...vars].filter(([, value]) => value.startsWith('var(')).map(([n]) => n));
const named =
  /(?<![\w-])(bg|text|border(?:-[trblxyse])?|ring|outline|divide|fill|stroke)-([a-z][\w-]*?)(?:\/\d+)?(?![\w-])/g;
const notColour = {
  bg: /^(?:none|fixed|local|scroll|auto|cover|contain|center|top|bottom|left|right|repeat|no-repeat|clip|origin|linear|radial|conic|blend|size|position)\b/,
  text: /^(?:left|center|right|justify|start|end|wrap|nowrap|balance|pretty|ellipsis|clip|shadow|base|xs|sm|lg|xl)\b/,
  border:
    /^(?:[trblxyse](?:-\d+)?$|solid|dashed|dotted|double|hidden|none|collapse|separate|spacing)\b/,
  ring: /^(?:inset|offset)\b/,
  outline: /^(?:none|hidden|solid|dashed|dotted|double|offset)\b/,
  divide: /^(?:x|y|solid|dashed|dotted|double|none)\b/,
  fill: /^none$/,
  stroke: /^none$/,
};
const anywhere = /^(?:transparent|current|inherit)$/;

let reached = true;
for (const dir of ['app', 'src']) {
  for (const entry of await readdir(join(root, dir), { recursive: true })) {
    if (!/\.tsx?$/.test(entry)) continue;
    const file = join(dir, entry);
    const lines = (await readFile(join(root, file), 'utf8')).split('\n');
    lines.forEach((line, i) => {
      const at = `${file}:${String(i + 1)}`;
      const found = new Set();
      for (const [cls] of line.matchAll(offRole)) {
        found.add(cls);
        console.error(`FAIL ${at} uses ${cls}: use a colour role from app/theme.css`);
        reached = false;
      }
      for (const [cls, prefix = '', value = ''] of line.matchAll(named)) {
        const kind = /** @type {keyof typeof notColour} */ (prefix.replace(/-.$/, ''));
        if (found.has(cls) || roles.has(value) || anywhere.test(value)) continue;
        if (notColour[kind].test(value)) continue;
        console.error(`FAIL ${at} uses ${cls}: app/theme.css has no colour named ${value}`);
        reached = false;
      }
    });
  }
}
if (reached) console.log('ok   every screen uses the colour roles');
failed ||= !reached;
process.exit(failed ? 1 : 0);
