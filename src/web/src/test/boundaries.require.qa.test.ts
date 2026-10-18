import { readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { ESLint } from 'eslint';

// QA, round 5, of eslint.config.mjs: require() is refused, whatever it
// names, in every kind of module file of every checked folder, by
// typescript-eslint's no-require-imports, as exactly one error; and the
// blocks that parse .cts and .jsx bind the checked folders only, so a file
// outside them is linted as it was before the boundaries.
const web = resolve(import.meta.dirname, '../..');
const eslint = new ESLint({ cwd: web });

const features = readdirSync(join(web, 'src/features'), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)
  .sort();

// checked are every checked folder, a subfolder of one, with a feature its
// files may not name.
const checked = [
  ...features.map((name) => ({
    folder: `src/features/${name}`,
    other: features.find((f) => f !== name) ?? name,
  })),
  { folder: 'src/features/home/sub', other: 'shifts' },
  { folder: 'src/components/ui', other: features[0] ?? '' },
  { folder: 'src/test', other: features[0] ?? '' },
  { folder: 'src/lib', other: features[0] ?? '' },
  { folder: 'src/lib/api', other: features[0] ?? '' },
];
const unchecked = ['src/journeys', 'app', 'app/(member)', 'e2e', 'shots', 'scripts', 'src', '.'];

// kinds are the module files parsed without type information.
const kinds = ['cts', 'js', 'jsx', 'mjs', 'cjs'];

const requires = [
  (path: string) => `module.exports = require('${path}');\n`,
  (path: string) => `module.exports = require(\`${path}\`);\n`,
  (path: string) => `require('${path}');\n`,
  (path: string) => `module.exports = require?.('${path}');\n`,
];

// errorsOf lints source as file and gives each error as '<ruleId>', with
// no-undef left out (.mjs files do not know CommonJS's globals), failing on
// a message with no rule (a parse error or a file ESLint ignores).
async function errorsOf(source: string, file: string): Promise<string[]> {
  const [result] = await eslint.lintText(source, { filePath: file });
  if (result === undefined) {
    throw new Error(`no lint result for ${file}`);
  }
  expect(result.messages.filter((m) => m.ruleId === null).map((m) => m.message)).toEqual([]);
  return result.messages
    .filter((m) => m.severity === 2 && m.ruleId !== 'no-undef')
    .map((m) => m.ruleId ?? '');
}

// realFile is a .ts or .tsx file in folder, so the typed rules can lint it.
function realFile(folder: string): string {
  const name = readdirSync(join(web, folder)).find((f) => /\.tsx?$/.test(f));
  if (name === undefined) {
    throw new Error(`no .ts or .tsx file in ${folder}`);
  }
  return `${folder}/${name}`;
}

describe('folder boundaries: require()', () => {
  for (const { folder, other } of checked) {
    it.each(kinds)(
      `a .%s file in ${folder} may not require anything, ${other} included, by one error each`,
      async (kind) => {
        for (const path of [`@/features/${other}/api`, './x', 'node:fs']) {
          for (const write of requires) {
            const got = await errorsOf(write(path), `${folder}/qa-require.${kind}`);
            expect(got, write(path)).toEqual(['@typescript-eslint/no-require-imports']);
          }
        }
      },
      60_000,
    );
  }

  it.each(checked.filter(({ folder }) => !folder.endsWith('/sub')))(
    'a .ts or .tsx file in $folder may not require $other',
    async ({ folder, other }) => {
      const got = await errorsOf(
        `export const qa: unknown = require('@/features/${other}/api');\n`,
        realFile(folder),
      );
      expect(got.filter((rule) => rule === '@typescript-eslint/no-require-imports')).toHaveLength(
        1,
      );
    },
    60_000,
  );

  it.each(checked)('ESLint parses .cts and .jsx in $folder', async ({ folder }) => {
    for (const kind of ['cts', 'jsx']) {
      expect(await eslint.calculateConfigForFile(`${folder}/qa.${kind}`)).toBeDefined();
    }
  });

  it.each(unchecked)(
    'ESLint leaves .cts and .jsx in %s alone, as before the boundaries',
    async (folder) => {
      for (const kind of ['cts', 'jsx']) {
        expect(await eslint.calculateConfigForFile(`${folder}/qa.${kind}`)).toBeUndefined();
      }
    },
  );

  it.each(unchecked)(
    'a .js, .mjs or .cjs file in %s gets neither the boundaries nor no-require-imports',
    async (folder) => {
      for (const kind of ['js', 'mjs', 'cjs']) {
        const config = (await eslint.calculateConfigForFile(`${folder}/qa.${kind}`)) as
          { rules?: Record<string, unknown> } | undefined;
        const rules = config?.rules ?? {};
        expect(rules['@typescript-eslint/no-require-imports'], kind).toBeUndefined();
        expect(rules['no-restricted-imports'], kind).toBeUndefined();
      }
    },
  );
});
