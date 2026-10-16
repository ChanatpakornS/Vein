import { readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { ESLint } from 'eslint';

// QA, round 2, of the folder boundaries of eslint.config.mjs in every form a
// file names a module in: a static import, a dynamic import() (a string, a
// template with no ${…}, or the argument of vi.mock), an import type, and
// the Vitest helpers vi.mock, doMock, unmock, doUnmock, importActual and
// importMock. For every folder in src/features and each kind of file in it,
// for src/components/ui, the test helpers and src/lib: each refusal is one
// error with its folder's message, and each allowed path gives none.
const web = resolve(import.meta.dirname, '../..');
const eslint = new ESLint({ cwd: web });
const featureRoot = join(web, 'src/features');

// features are the folders in src/features, read as the config reads them,
// so a feature added later is checked here without an edit.
const features = readdirSync(featureRoot, { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)
  .sort();

// filesOf are the files of feature to lint as: its first .ts, its first
// .tsx and its first test, of those it has.
function filesOf(feature: string): string[] {
  const names = readdirSync(join(featureRoot, feature)).sort();
  return [
    names.find((n) => n.endsWith('.ts') && !n.includes('.test.')),
    names.find((n) => n.endsWith('.tsx') && !n.includes('.test.')),
    names.find((n) => /\.test\.tsx?$/.test(n)),
  ]
    .filter((n): n is string => n !== undefined)
    .map((n) => `src/features/${feature}/${n}`);
}

// declared numbers the names the samples declare, so none repeats.
let declared = 0;
const next = () => String(++declared);

// forms write one line that names from.
const forms: ((from: string) => string)[] = [
  (from) => `import '${from}';`,
  (from) => `export const m${next()} = () => import('${from}');`,
  (from) => `export const m${next()} = () => import(\`${from}\`);`,
  (from) => `export type M${next()} = typeof import('${from}');`,
  (from) => `export type M${next()} = import('${from}').T;`,
  (from) => `vi.mock('${from}');`,
  (from) => `vi.mock(\`${from}\`);`,
  (from) => `vi.mock(import('${from}'));`,
  (from) => `vi.doMock('${from}');`,
  (from) => `vi.doMock(\`${from}\`);`,
  (from) => `vi.unmock('${from}');`,
  (from) => `vi.doUnmock('${from}');`,
  (from) => `export const m${next()} = vi.importActual('${from}');`,
  (from) => `export const m${next()} = vi.importActual(\`${from}\`);`,
  (from) => `export const m${next()} = vi.importMock('${from}');`,
];

// inEveryForm writes each of paths in each form, one line each.
function inEveryForm(paths: readonly string[]): string[] {
  return paths.flatMap((from) => forms.map((form) => form(from)));
}

// refusals are the boundary rules' messages, by the words that tell them
// apart.
const refusals = [
  ['feature', 'A feature never imports another feature: '],
  ['shared', 'src/components/ui and src/test serve every feature and import none: '],
  ['lib', 'src/lib serves every feature and imports none: '],
  ['component', 'src/lib holds plumbing and imports no component.'],
  ['leaves', "Import from another folder as '@/…', so the folder boundaries can be checked."],
] as const;
type Refusal = (typeof refusals)[number][0];

function refusalOf(message: string): string {
  return refusals.find(([, words]) => message.includes(words))?.[0] ?? message;
}

// verdicts lints lines as if file held them and gives, line by line, the
// boundary rules' messages on it as "<severity> <refusal>". A file ESLint
// cannot parse fails the test.
async function verdicts(file: string, lines: readonly string[]): Promise<Record<string, string[]>> {
  const [result] = await eslint.lintText(`${lines.join('\n')}\n`, { filePath: file });
  if (result === undefined) {
    throw new Error(`ESLint gave no result for ${file}`);
  }
  expect(result.messages.filter((m) => m.fatal === true)).toEqual([]);
  return Object.fromEntries(
    lines.map((line, i) => [
      line,
      result.messages
        .filter(
          (m) =>
            (m.ruleId === 'no-restricted-imports' || m.ruleId === 'no-restricted-syntax') &&
            m.line === i + 1,
        )
        .map((m) => `${String(m.severity)} ${refusalOf(m.message)}`),
    ]),
  );
}

// verdictsOf is what verdicts should give: on each refused line one error
// with its refusal's message, on each allowed line nothing.
function verdictsOf(
  refused: readonly (readonly [Refusal, readonly string[]])[],
  allowed: readonly string[],
): Record<string, string[]> {
  const entries: [string, string[]][] = [
    ...refused.flatMap(([refusal, lines]) =>
      lines.map((line): [string, string[]] => [line, [`2 ${refusal}`]]),
    ),
    ...allowed.map((line): [string, string[]] => [line, []]),
  ];
  return Object.fromEntries(entries);
}

// leaving are paths that leave their folder by '..', one way or another.
const leaving = (other: string) => [
  '..',
  '../',
  './../x',
  '../../lib/routes',
  `../${other}/api`,
  './api/../../x',
];

describe('folder boundaries in every form (QA)', () => {
  // The first lint builds the type-aware program, which takes seconds.
  beforeAll(async () => {
    await eslint.lintText("import './api';\n", { filePath: 'src/features/home/HomeScreen.tsx' });
  }, 120_000);

  it('reads the feature folders', () => {
    expect(features).toEqual(expect.arrayContaining(['approvals', 'home', 'people', 'shifts']));
  });

  it.each(features.flatMap((feature) => filesOf(feature).map((file) => [file, feature])))(
    '%s may name no other feature and nothing by .. in any form, and may name its own',
    async (file, feature) => {
      const others = features.filter((g) => g !== feature);
      const other = others[0] ?? 'other';
      const intoOthers = inEveryForm(
        others.flatMap((g) => [`@/features/${g}/api`, `@/features/${g}`]),
      );
      const escapes = inEveryForm([...leaving(other), `@/features/${feature}/../${other}/api`]);
      const allowed = inEveryForm([
        './api',
        `@/features/${feature}/api`,
        `@/features/${feature}`,
        './sub/x',
        '@/lib/routes',
        '@/components/ui/Loading',
        '@/test/fetch',
      ]);
      expect(await verdicts(file, [...intoOthers, ...escapes, ...allowed])).toEqual(
        verdictsOf(
          [
            ['feature', intoOthers],
            ['leaves', escapes],
          ],
          allowed,
        ),
      );
    },
    30_000,
  );

  it.each([
    'src/components/ui/controls.ts',
    'src/components/ui/VeinRow.tsx',
    'src/components/ui/BadZone.test.tsx',
    'src/test/trades.ts',
    'src/test/render.tsx',
    'src/test/setup.ts',
  ])(
    '%s may name no feature and nothing by .. in any form',
    async (file) => {
      const intoFeatures = inEveryForm(
        features.flatMap((g) => [`@/features/${g}/api`, `@/features/${g}`]),
      );
      const escapes = inEveryForm(leaving('features/shifts'));
      const allowed = inEveryForm([
        '@/lib/routes',
        '@/components/ui/Loading',
        './Loading',
        '@/test/fetch',
      ]);
      expect(await verdicts(file, [...intoFeatures, ...escapes, ...allowed])).toEqual(
        verdictsOf(
          [
            ['shared', intoFeatures],
            ['leaves', escapes],
          ],
          allowed,
        ),
      );
    },
    30_000,
  );

  it.each(['src/lib/api/trades.ts', 'src/lib/Providers.tsx', 'src/lib/routes.test.ts'])(
    '%s may name no feature, no component and nothing by .. in any form',
    async (file) => {
      const intoFeatures = inEveryForm(
        features.flatMap((g) => [`@/features/${g}/api`, `@/features/${g}`]),
      );
      const intoComponents = inEveryForm(['@/components/ui/Loading', '@/components/ui']);
      const escapes = inEveryForm(leaving('features/shifts'));
      const allowed = inEveryForm([
        '@/lib/routes',
        './client',
        '@/lib/i18n/format',
        '@/test/fetch',
      ]);
      expect(
        await verdicts(file, [...intoFeatures, ...intoComponents, ...escapes, ...allowed]),
      ).toEqual(
        verdictsOf(
          [
            ['lib', intoFeatures],
            ['component', intoComponents],
            ['leaves', escapes],
          ],
          allowed,
        ),
      );
    },
    30_000,
  );

  it.each(['src/journeys/OpenForMe.test.tsx', 'app/(member)/shifts/page.tsx'])(
    '%s may name every feature in any form',
    async (file) => {
      const allowed = inEveryForm(
        features.flatMap((g) => [`@/features/${g}/api`, `@/features/${g}`]),
      );
      expect(await verdicts(file, allowed)).toEqual(verdictsOf([], allowed));
    },
    30_000,
  );

  // '@/./features/x', '@/features//x' and '@/features/./x' resolve, in tsc,
  // Vitest and next build, to the same module as '@/features/x'.
  it.each([
    ['src/features/home/HomeScreen.tsx', 'features', 'shifts/api'],
    ['src/features/home/Notices.test.tsx', 'features', 'shifts/api'],
    ['src/components/ui/VeinRow.tsx', 'features', 'shifts/api'],
    ['src/test/trades.ts', 'features', 'shifts/api'],
    ['src/lib/api/trades.ts', 'features', 'shifts/api'],
    ['src/lib/api/trades.ts', 'components', 'ui/Loading'],
  ])(
    '%s may not name @/%s/%s by a path with a . or an empty segment, in any form',
    async (file, folder, rest) => {
      const lines = inEveryForm([
        `@/./${folder}/${rest}`,
        `@//${folder}/${rest}`,
        `@/${folder}//${rest}`,
        `@/${folder}/./${rest}`,
      ]);
      const errors = Object.fromEntries(
        Object.entries(await verdicts(file, lines)).map(([line, found]) => [
          line,
          found.map((verdict) => verdict.split(' ')[0]),
        ]),
      );
      expect(errors).toEqual(Object.fromEntries(lines.map((line) => [line, ['2']])));
    },
    30_000,
  );

  // require() is refused everywhere, by typescript-eslint, not by the
  // boundary rules.
  it.each([
    'src/features/home/HomeScreen.tsx',
    'src/features/home/Notices.test.tsx',
    'src/components/ui/VeinRow.tsx',
    'src/test/trades.ts',
    'src/lib/api/trades.ts',
  ])(
    '%s may not require another folder',
    async (file) => {
      const [result] = await eslint.lintText(
        "export const m = require('@/features/shifts/api') as unknown;\n",
        { filePath: file },
      );
      expect(result?.messages.map((m) => `${String(m.severity)} ${m.ruleId ?? 'fatal'}`)).toEqual([
        '2 @typescript-eslint/no-require-imports',
      ]);
    },
    30_000,
  );

  it('src/features/home/HomeScreen.tsx may hold paths that name no module', async () => {
    const allowed = [
      "export const a = '@/features/shifts/api';",
      "export const b = { href: '/features/shifts', up: '..', rel: '../shifts/api' };",
      "export const c = ((key: string) => key)('features.shifts.title');",
      "export const d = vi.fn(() => '@/features/shifts/api');",
      "export const e = vi.spyOn(console, 'log');",
      "export const f = { mock: (path: string) => path }.mock('@/features/shifts/api');",
      "export const g = new URL('../shifts/api', 'https://vein.test/');",
      "const path = '@/features/shifts/api'; vi.mock(path);",
      'export const H = () => <a href="../shifts/api">@/features/shifts/api</a>;',
    ];
    expect(await verdicts('src/features/home/HomeScreen.tsx', allowed)).toEqual(
      verdictsOf([], allowed),
    );
  });
});
