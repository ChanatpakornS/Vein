import { resolve } from 'node:path';
import { ESLint } from 'eslint';

// The folder boundaries of eslint.config.mjs: each case lints one sample as
// if an existing file held it, and gives the boundary rules' refusals.
// ESLint runs from src/web, found from this file's folder: in a test, Vite
// rewrites new URL('…', import.meta.url) as an asset address, which
// fileURLToPath refuses.
const eslint = new ESLint({ cwd: resolve(import.meta.dirname, '../..') });

// statements are the forms no-restricted-imports reads, each as a sample
// that names from; expressions are the forms no-restricted-syntax reads.
const statements = {
  import: (from: string) => `import * as m from '${from}';\nexport { m };\n`,
  'export … from': (from: string) => `export * from '${from}';\n`,
  'import type': (from: string) => `import type * as M from '${from}';\nexport type { M };\n`,
};
const expressions = {
  'import()': (from: string) => `export const load = () => import('${from}');\n`,
  'import(`…`)': (from: string) => `export const load = () => import(\`${from}\`);\n`,
  'typeof import()': (from: string) => `export type M = typeof import('${from}');\n`,
  'vi.mock': (from: string) => `vi.mock('${from}');\n`,
  'vi.mock(`…`)': (from: string) => `vi.mock(\`${from}\`);\n`,
  'vi.doMock': (from: string) => `vi.doMock('${from}');\n`,
  'vi.unmock': (from: string) => `vi.unmock('${from}');\n`,
  'vi.doUnmock': (from: string) => `vi.doUnmock('${from}');\n`,
  'vi.importActual': (from: string) => `export const m = vi.importActual('${from}');\n`,
  'vi.importMock': (from: string) => `export const m = vi.importMock('${from}');\n`,
  'vitest.mock': (from: string) => `vitest.mock('${from}');\n`,
  'vitest.doMock': (from: string) => `vitest.doMock('${from}');\n`,
  'vitest.unmock': (from: string) => `vitest.unmock('${from}');\n`,
  'vitest.doUnmock': (from: string) => `vitest.doUnmock('${from}');\n`,
  'vitest.importActual': (from: string) => `export const m = vitest.importActual('${from}');\n`,
  'vitest.importMock': (from: string) => `export const m = vitest.importMock('${from}');\n`,
};
const forms = { ...statements, ...expressions };
type Form = keyof typeof forms;
const isForm = (name: string): name is Form => name in forms;
const everyForm = Object.keys(forms).filter(isForm);

// ruleOf is the boundary rule that reads form.
const ruleOf = (form: Form) =>
  form in statements ? 'no-restricted-imports' : 'no-restricted-syntax';

// lookalikes write a path where a form does, in a call that names no module.
const lookalikes = {
  'server.mock': (from: string) =>
    `declare const server: { mock(path: string): void };\nserver.mock('${from}');\n`,
};
type Sample = Form | keyof typeof lookalikes;
const samples = { ...forms, ...lookalikes };

// said are the boundary rules' refusals, by the words each message begins
// with: one for the feature folders, one for src/components/ui and
// src/test, two for src/lib, and two, in every checked folder, for a path
// that cannot be checked.
const said = {
  feature: 'A feature never imports another feature: ',
  shared: 'src/components/ui and src/test serve every feature and import none: ',
  lib: 'src/lib serves every feature and imports none: ',
  component: 'src/lib holds plumbing and imports no component.',
  leaves: "Import from another folder as '@/…', ",
  normal: 'Write the path in normal form, ',
};
type Refusal = keyof typeof said;

// refusalOf names the refusal whose words begin message, once the words
// no-restricted-imports puts before a pattern's own are taken off; a
// message no refusal begins is given whole.
function refusalOf(message: string, from: string): string {
  const byPattern = `'${from}' import is restricted from being used by a pattern. `;
  const own = message.startsWith(byPattern) ? message.slice(byPattern.length) : message;
  return Object.entries(said).find(([, words]) => own.startsWith(words))?.[0] ?? message;
}

// refusals are the boundary rules' messages when file holds from, written
// as sample, each as '<rule>:<severity> <refusal>': none where the sample
// is allowed. A message from no rule, as when ESLint cannot parse the
// sample or ignores the file, fails the test.
async function refusals(file: string, from: string, sample: Sample = 'import'): Promise<string[]> {
  const [result] = await eslint.lintText(samples[sample](from), { filePath: file });
  if (result === undefined) {
    throw new Error(`ESLint gave no result for ${file}`);
  }
  expect(result.messages.filter((m) => m.ruleId === null)).toEqual([]);
  return result.messages.flatMap((m) =>
    m.ruleId === 'no-restricted-imports' || m.ruleId === 'no-restricted-syntax'
      ? [`${m.ruleId}:${String(m.severity)} ${refusalOf(m.message, from)}`]
      : [],
  );
}

// refused is what refusals gives for a path refused as refusal and written
// as form: one error, from the rule that reads form.
const refused = (refusal: Refusal, form: Form = 'import') => [`${ruleOf(form)}:2 ${refusal}`];

describe('folder boundaries', () => {
  // The first lint builds the type-aware program, which takes seconds.
  beforeAll(async () => {
    await refusals('src/features/home/HomeScreen.tsx', './api');
  }, 120_000);

  it.each<[string, string, Refusal]>([
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/api', 'feature'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts', 'feature'],
    ['src/features/approvals/DecisionScreen.tsx', '../shifts/TradePanel', 'leaves'],
    ['src/features/home/HomeScreen.tsx', '..', 'leaves'],
    ['src/features/home/HomeScreen.tsx', '../', 'leaves'],
    ['src/features/home/HomeScreen.tsx', './../shifts/api', 'leaves'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/../shifts/api', 'leaves'],
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api', 'shared'],
    ['src/test/trades.ts', '@/features/shifts/api', 'shared'],
    ['src/lib/api/trades.ts', '@/features/approvals/api', 'lib'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport', 'component'],
    ['src/lib/api/trades.ts', './../routes', 'leaves'],
  ])(
    '%s may not import %s',
    async (file, from, refusal) => {
      expect(await refusals(file, from)).toEqual(refused(refusal));
    },
    30_000,
  );

  it.each([
    ['src/features/home/HomeScreen.tsx', './api'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/api'],
    ['src/features/home/HomeScreen.tsx', '@/lib/api/trades'],
    ['src/features/home/HomeScreen.tsx', '@/components/ui/VeinRow'],
    ['src/features/home/Notices.test.tsx', '@/test/fetch'],
    ['src/components/ui/VeinRow.tsx', '@/lib/routes'],
    ['src/test/trades.ts', '@/lib/api/types'],
    ['src/lib/api/trades.ts', '@/lib/i18n/format'],
    ['src/lib/routes.ts', './api/trades'],
    ['src/lib/i18n/index.test.ts', '.'],
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/VeinListScreen'],
  ])(
    '%s may import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toEqual([]);
    },
    30_000,
  );

  it.each<[string, string, Form, Refusal]>([
    ...everyForm
      .filter((form) => form !== 'import')
      .map((form): [string, string, Form, Refusal] => [
        'src/features/home/HomeScreen.tsx',
        '@/features/shifts/api',
        form,
        'feature',
      ]),
    ['src/features/home/HomeScreen.tsx', '@/features/shifts', 'import()', 'feature'],
    ['src/features/home/HomeScreen.tsx', '../shifts/api', 'import()', 'leaves'],
    ['src/features/home/HomeScreen.tsx', './../shifts/api', 'import(`…`)', 'leaves'],
    [
      'src/features/home/HomeScreen.tsx',
      '@/features/home/../shifts/api',
      'typeof import()',
      'leaves',
    ],
    ['src/features/home/Notices.test.tsx', '..', 'vi.mock', 'leaves'],
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api', 'import()', 'shared'],
    ['src/test/setup.ts', '@/features/auth/SignInScreen', 'vi.mock', 'shared'],
    ['src/lib/api/trades.ts', '@/features/approvals/api', 'typeof import()', 'lib'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport', 'import()', 'component'],
    ['src/lib/routes.test.ts', '../i18n/format', 'vi.importActual', 'leaves'],
    ['src/lib/api/trades.ts', '@/components/ui/Loading', 'vitest.importMock', 'component'],
    // A path with an empty segment or a '.' segment, which tsc, Vitest and
    // next build resolve as the path without it, in every form and from
    // each checked folder.
    ...everyForm.map((form): [string, string, Form, Refusal] => [
      'src/features/home/HomeScreen.tsx',
      '@/features/./shifts/api',
      form,
      'normal',
    ]),
    ...['@/./features/shifts/api', '@//features/shifts/api', '@/features//shifts/api'].flatMap(
      (from) =>
        (['import', 'import()', 'vi.mock'] as const).map(
          (form): [string, string, Form, Refusal] => [
            'src/features/home/HomeScreen.tsx',
            from,
            form,
            'normal',
          ],
        ),
    ),
    ['src/components/ui/VeinRow.tsx', '@/./features/shifts/api', 'export … from', 'normal'],
    ['src/components/ui/VeinRow.tsx', '@/./features/shifts/api', 'vi.doMock', 'normal'],
    ['src/test/trades.ts', '@//features/shifts/api', 'import type', 'normal'],
    ['src/test/trades.ts', '@//features/shifts/api', 'vitest.mock', 'normal'],
    ['src/lib/api/trades.ts', '@/features//shifts/api', 'import', 'normal'],
    ['src/lib/api/trades.ts', '@/features//shifts/api', 'typeof import()', 'normal'],
    ['src/lib/api/trades.ts', '@/./components/ui/Loading', 'import', 'normal'],
    ['src/lib/api/trades.ts', '@/./components/ui/Loading', 'import()', 'normal'],
    ['src/lib/api/trades.ts', '@/components//ui/Loading', 'vi.importMock', 'normal'],
    // Not in normal form and into another feature or a component: one
    // error, that the path is not in normal form.
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/./api', 'import', 'normal'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/./api', 'import()', 'normal'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts//api', 'import', 'normal'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts//api', 'vi.mock', 'normal'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/', 'import', 'normal'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/', 'import()', 'normal'],
    ['src/lib/api/trades.ts', '@/components/ui/./Loading', 'import', 'normal'],
    ['src/lib/api/trades.ts', '@/components/ui/./Loading', 'vi.mock', 'normal'],
    // Into its own feature too, and from the root, as Vitest resolves '/src/…'.
    ['src/features/home/HomeScreen.tsx', '@/features/home/./api', 'import', 'normal'],
    ['src/features/home/HomeScreen.tsx', '/src/features/shifts/api', 'import()', 'normal'],
    ['src/features/home/HomeScreen.tsx', '/src/features/shifts/api', 'vi.mock', 'normal'],
    // A '..' with an empty or '.' segment, or into another feature: one
    // error, for the '..'.
    ['src/features/home/HomeScreen.tsx', '..//shifts/api', 'import', 'leaves'],
    ['src/features/home/HomeScreen.tsx', './api/.././../shifts/api', 'import()', 'leaves'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/../home/api', 'import', 'leaves'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/../home/api', 'vi.mock', 'leaves'],
    // In any letter case.
    ['src/features/home/HomeScreen.tsx', '@/features/Shifts/api', 'import', 'feature'],
    ['src/features/home/HomeScreen.tsx', '@/features/Shifts/api', 'vi.mock', 'feature'],
    ['src/features/home/HomeScreen.tsx', '@/Features/shifts/api', 'import()', 'feature'],
    ['src/lib/api/trades.ts', '@/Components/ui/Loading', 'vitest.mock', 'component'],
  ])(
    '%s may not import %s by %s',
    async (file, from, form, refusal) => {
      expect(await refusals(file, from, form)).toEqual(refused(refusal, form));
    },
    30_000,
  );

  it.each<[string, string, Sample]>([
    ['src/features/home/HomeScreen.tsx', './api', 'import()'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/api', 'import(`…`)'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/api', 'typeof import()'],
    ['src/features/home/HomeScreen.tsx', '@/components/ui/VeinRow', 'import()'],
    ['src/features/home/Notices.test.tsx', './api', 'vi.mock'],
    ['src/features/home/Notices.test.tsx', './api', 'vi.mock(`…`)'],
    ['src/features/home/Notices.test.tsx', '@/test/fetch', 'vi.importActual'],
    ['src/lib/routes.ts', './api/trades', 'import()'],
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/api', 'vi.mock'],
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/VeinListScreen', 'import()'],
    ['app/(member)/shifts/page.tsx', '@/features/shifts/VeinListScreen', 'import()'],
    ['src/features/home/HomeScreen.tsx', './sub/x', 'import'],
    ['src/features/home/HomeScreen.tsx', './sub/x', 'import()'],
    ['src/features/home/HomeScreen.tsx', './a..b', 'import()'],
    ['src/lib/i18n/index.test.ts', '.', 'vi.mock'],
    ['src/features/home/Notices.test.tsx', './api', 'vitest.mock'],
    ['src/features/home/Notices.test.tsx', '@/features/shifts/api', 'server.mock'],
    ['src/journeys/OpenForMe.test.tsx', '@/features/./shifts/api', 'import()'],
  ])(
    '%s may import %s by %s',
    async (file, from, sample) => {
      expect(await refusals(file, from, sample)).toEqual([]);
    },
    30_000,
  );
});
