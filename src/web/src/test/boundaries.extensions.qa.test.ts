import { resolve } from 'node:path';
import { ESLint } from 'eslint';

// QA, round 3, of the folder boundaries of eslint.config.mjs for every kind
// of module file a checked folder can hold. A .mts file in a feature that
// imports another feature passes `pnpm lint` and `tsc`, and a test of the
// feature loads it as './x.mjs'; a .js, .mjs or .cjs file there is loaded
// by Vitest as it is. So each file kind in src/features/<f>, src/components/ui,
// src/test and src/lib is linted with the same boundary options as a .ts
// file beside it.
const web = resolve(import.meta.dirname, '../..');
const eslint = new ESLint({ cwd: web });

// folders are one folder of each checked kind.
const folders = ['src/features/home', 'src/components/ui', 'src/test', 'src/lib/api'];
// kinds are the module files Vite and tsc load besides .ts; .tsx, which
// the config reads, shows the comparison holds where it should.
const kinds = ['tsx', 'mts', 'cts', 'js', 'mjs', 'cjs', 'jsx'];
const rules = ['no-restricted-imports', 'no-restricted-syntax'] as const;

// boundaryOf is the boundary rules' options for file, or undefined when
// ESLint does not lint it.
async function boundaryOf(file: string): Promise<unknown> {
  const config = (await eslint.calculateConfigForFile(file)) as
    { rules?: Record<string, unknown> } | undefined;
  if (config === undefined) {
    return undefined;
  }
  return Object.fromEntries(rules.map((rule) => [rule, config.rules?.[rule]]));
}

describe('folder boundaries, every file kind (QA)', () => {
  it.each(folders.flatMap((folder) => kinds.map((kind) => ({ folder, kind }))))(
    'a .$kind file in $folder has the boundaries of a .ts file there',
    async ({ folder, kind }) => {
      const ts = await boundaryOf(`${folder}/sample.ts`);
      expect(ts).toBeDefined();
      expect(await boundaryOf(`${folder}/sample.${kind}`)).toEqual(ts);
    },
  );

  it.each(['js', 'mjs'])(
    'a .%s file in a feature may not import another feature',
    async (kind) => {
      const [result] = await eslint.lintText(
        "export { useTrade } from '@/features/shifts/api';\n",
        { filePath: `src/features/home/cross.${kind}` },
      );
      expect(result).toBeDefined();
      const messages = result?.messages ?? [];
      expect(messages.filter((m) => m.ruleId === null)).toEqual([]);
      expect(
        messages
          .filter((m) => m.ruleId === 'no-restricted-imports')
          .map((m) => [m.severity, m.message.includes('A feature never imports another feature')]),
      ).toEqual([[2, true]]);
    },
    60_000,
  );
});
