import { readdirSync } from 'node:fs';
import { join } from 'node:path';
import { ESLint } from 'eslint';

// QA of the folder boundaries of eslint.config.mjs, beyond the samples of
// boundaries.test.ts: every folder in src/features and each kind of file in
// it (a .ts, a .tsx, a test), every other feature by subpath and bare, a
// relative import leaving the folder in each folder kind, the import and
// export forms, and that each refusal is an error, so `pnpm lint` fails on
// it rather than warning. Vitest runs from src/web, as every pnpm script
// does.
const eslint = new ESLint({ cwd: process.cwd() });

const featureRoot = join(process.cwd(), 'src/features');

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

// everyFeature imports each feature, by a subpath and bare.
function everyFeature(except?: string): string[] {
  return features
    .filter((g) => g !== except)
    .flatMap((g) => [`import '@/features/${g}/api';`, `import '@/features/${g}';`]);
}

// verdicts lints lines, one import or export each, as if file held them,
// and gives, line by line, the severities of the boundary rule's messages
// on it: [2] where `pnpm lint` fails, [] where the line is allowed. A file
// ESLint cannot parse fails the test, so no line passes by a parse error.
async function verdicts(file: string, lines: readonly string[]): Promise<Record<string, number[]>> {
  const [result] = await eslint.lintText(`${lines.join('\n')}\n`, { filePath: file });
  expect(result?.messages.filter((m) => m.fatal === true)).toEqual([]);
  return Object.fromEntries(
    lines.map((line, i) => [
      line,
      (result?.messages ?? [])
        .filter((m) => m.ruleId === 'no-restricted-imports' && m.line === i + 1)
        .map((m) => m.severity),
    ]),
  );
}

// verdictsOf is what verdicts should give: one error on each refused
// line, nothing on each allowed one.
function verdictsOf(
  refused: readonly string[],
  allowed: readonly string[],
): Record<string, number[]> {
  const entries: [string, number[]][] = [
    ...refused.map((line): [string, number[]] => [line, [2]]),
    ...allowed.map((line): [string, number[]] => [line, []]),
  ];
  return Object.fromEntries(entries);
}

const leaving = ["import '../lib/routes';", "import '../../lib/routes';"];

describe('folder boundaries (QA)', () => {
  // The first lint builds the type-aware program, which takes seconds.
  beforeAll(async () => {
    await eslint.lintText("import './api';\n", { filePath: 'src/features/home/HomeScreen.tsx' });
  }, 120_000);

  it('reads the feature folders', () => {
    expect(features).toEqual(expect.arrayContaining(['approvals', 'home', 'shifts']));
  });

  it.each(features.flatMap((feature) => filesOf(feature).map((file) => [file, feature])))(
    '%s may import no other feature, by subpath, bare or by ../, and may import its own',
    async (file, feature) => {
      const refused = [
        ...everyFeature(feature),
        ...features.filter((g) => g !== feature).map((g) => `import '../${g}/api';`),
        ...leaving,
      ];
      const allowed = [
        `import '@/features/${feature}/api';`,
        `import '@/features/${feature}';`,
        "import './api';",
        "import '@/lib/routes';",
        "import '@/components/ui/Loading';",
        "import '@/test/fetch';",
      ];
      expect(await verdicts(file, [...refused, ...allowed])).toEqual(verdictsOf(refused, allowed));
    },
    30_000,
  );

  it.each([
    'src/components/ui/controls.ts',
    'src/components/ui/VeinRow.tsx',
    'src/components/ui/BadZone.test.tsx',
    'src/test/trades.ts',
    'src/test/render.tsx',
  ])(
    '%s may import no feature and nothing by ../',
    async (file) => {
      const refused = [...everyFeature(), ...leaving];
      const allowed = [
        "import '@/lib/routes';",
        "import '@/components/ui/Loading';",
        "import './Loading';",
        "import '@/test/fetch';",
      ];
      expect(await verdicts(file, [...refused, ...allowed])).toEqual(verdictsOf(refused, allowed));
    },
    30_000,
  );

  it.each(['src/lib/api/trades.ts', 'src/lib/Providers.tsx', 'src/lib/routes.test.ts'])(
    '%s may import no feature, no component and nothing by ../',
    async (file) => {
      const refused = [
        ...everyFeature(),
        "import '@/components/ui/Loading';",
        "import '@/components/ui';",
        ...leaving,
      ];
      const allowed = [
        "import '@/lib/routes';",
        "import './client';",
        "import '@/lib/i18n/format';",
      ];
      expect(await verdicts(file, [...refused, ...allowed])).toEqual(verdictsOf(refused, allowed));
    },
    30_000,
  );

  it.each([
    'src/features/home/api.ts',
    'src/components/ui/controls.ts',
    'src/test/trades.ts',
    'src/lib/api/trades.ts',
  ])(
    '%s may not take a feature in by a type import or pass it on by a re-export',
    async (file) => {
      const refused = [
        "import type { Approve } from '@/features/approvals/api';",
        "import { type Reject } from '@/features/approvals/api';",
        "export * from '@/features/shifts/api';",
        "export * as shifts from '@/features/shifts/api';",
        "export { useRelease } from '@/features/shifts/api';",
        "export type { NewVacancy } from '@/features/approvals/api';",
      ];
      expect(await verdicts(file, refused)).toEqual(verdictsOf(refused, []));
    },
    30_000,
  );

  it.each(['src/journeys/OpenForMe.test.tsx', 'app/(member)/shifts/page.tsx'])(
    '%s may import every feature',
    async (file) => {
      const allowed = everyFeature();
      expect(await verdicts(file, allowed)).toEqual(verdictsOf([], allowed));
    },
    30_000,
  );
});
