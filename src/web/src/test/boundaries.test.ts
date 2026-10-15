import { resolve } from 'node:path';
import { ESLint } from 'eslint';

// The folder boundaries of eslint.config.mjs: each case lints one sample as
// if an existing file held it, and gives the boundary rules' refusals.
// ESLint runs from src/web, found from this file's folder: in a test, Vite
// rewrites new URL('…', import.meta.url) as an asset address, which
// fileURLToPath refuses.
const eslint = new ESLint({ cwd: resolve(import.meta.dirname, '../..') });

// forms are the ways a file names another module, each as a sample that
// names from: a static import, which no-restricted-imports reads, and the
// rest, which no-restricted-syntax reads.
const forms = {
  import: (from: string) => `import * as m from '${from}';\nexport { m };\n`,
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
};
type Form = keyof typeof forms;

// refusals are the severities of the boundary rules' messages when file
// holds from, written as form: [2] where `pnpm lint` fails, [] where the
// sample is allowed. A sample ESLint cannot parse fails the test, so no
// case passes by a parse error.
async function refusals(file: string, from: string, form: Form = 'import'): Promise<number[]> {
  const [result] = await eslint.lintText(forms[form](from), { filePath: file });
  if (result === undefined) {
    throw new Error(`ESLint gave no result for ${file}`);
  }
  expect(result.messages.filter((m) => m.fatal === true)).toEqual([]);
  return result.messages
    .filter((m) => m.ruleId === 'no-restricted-imports' || m.ruleId === 'no-restricted-syntax')
    .map((m) => m.severity);
}

describe('folder boundaries', () => {
  // The first lint builds the type-aware program, which takes seconds.
  beforeAll(async () => {
    await refusals('src/features/home/HomeScreen.tsx', './api');
  }, 120_000);

  it.each([
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/api'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts'],
    ['src/features/approvals/DecisionScreen.tsx', '../shifts/TradePanel'],
    ['src/features/home/HomeScreen.tsx', '..'],
    ['src/features/home/HomeScreen.tsx', '../'],
    ['src/features/home/HomeScreen.tsx', './../shifts/api'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/../shifts/api'],
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api'],
    ['src/test/trades.ts', '@/features/shifts/api'],
    ['src/lib/api/trades.ts', '@/features/approvals/api'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport'],
    ['src/lib/api/trades.ts', './../routes'],
  ])(
    '%s may not import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toEqual([2]);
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
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/VeinListScreen'],
  ])(
    '%s may import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toEqual([]);
    },
    30_000,
  );

  it.each<[string, string, Form]>([
    ...Object.keys(forms)
      .filter((form): form is Form => form !== 'import')
      .map((form): [string, string, Form] => [
        'src/features/home/HomeScreen.tsx',
        '@/features/shifts/api',
        form,
      ]),
    ['src/features/home/HomeScreen.tsx', '@/features/shifts', 'import()'],
    ['src/features/home/HomeScreen.tsx', '../shifts/api', 'import()'],
    ['src/features/home/HomeScreen.tsx', './../shifts/api', 'import(`…`)'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/../shifts/api', 'typeof import()'],
    ['src/features/home/Notices.test.tsx', '..', 'vi.mock'],
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api', 'import()'],
    ['src/test/setup.ts', '@/features/auth/SignInScreen', 'vi.mock'],
    ['src/lib/api/trades.ts', '@/features/approvals/api', 'typeof import()'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport', 'import()'],
    ['src/lib/routes.test.ts', '../i18n/format', 'vi.importActual'],
  ])(
    '%s may not import %s by %s',
    async (file, from, form) => {
      expect(await refusals(file, from, form)).toEqual([2]);
    },
    30_000,
  );

  it.each<[string, string, Form]>([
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
  ])(
    '%s may import %s by %s',
    async (file, from, form) => {
      expect(await refusals(file, from, form)).toEqual([]);
    },
    30_000,
  );
});
