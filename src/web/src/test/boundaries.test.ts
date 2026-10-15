import { ESLint } from 'eslint';

// The folder boundaries of eslint.config.mjs: each case lints one import as
// if an existing file held it, and counts the boundary rule's refusals.
// Vitest runs from src/web, as every pnpm script does.
const eslint = new ESLint({ cwd: process.cwd() });

// refusals is how many times the boundary rule refuses an import of from
// written in file, or -1 when ESLint returns no result for it.
async function refusals(file: string, from: string): Promise<number> {
  const [result] = await eslint.lintText(`import * as m from '${from}';\nexport { m };\n`, {
    filePath: file,
  });
  return result?.messages.filter((m) => m.ruleId === 'no-restricted-imports').length ?? -1;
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
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api'],
    ['src/test/trades.ts', '@/features/shifts/api'],
    ['src/lib/api/trades.ts', '@/features/approvals/api'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport'],
  ])(
    '%s may not import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toBe(1);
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
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/VeinListScreen'],
  ])(
    '%s may import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toBe(0);
    },
    30_000,
  );
});
