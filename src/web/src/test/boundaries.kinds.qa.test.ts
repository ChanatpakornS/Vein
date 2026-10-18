import { readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { ESLint } from 'eslint';

// QA, round 4, of the folder boundaries of eslint.config.mjs in the module
// file kinds ESLint parses without type information: .cts, .js, .jsx, .mjs
// and .cjs. boundaries.extensions.qa.test.ts proves these kinds get the
// options a .ts file gets; this file lints real samples in them, so each
// kind is proved to parse and each refusal to be one error with its
// folder's message, in every checked folder. The README says require() is
// refused everywhere: in a .cjs file of a feature, require('@/features/…')
// passes `pnpm lint` and `tsc`, and `next build` bundles the other feature
// into the screen that loads it.
const web = resolve(import.meta.dirname, '../..');
const eslint = new ESLint({ cwd: web });

// features are the folders in src/features, read as the config reads them.
const features = readdirSync(join(web, 'src/features'), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)
  .sort();

const featureMessage = 'A feature never imports another feature';
const sharedMessage = 'src/components/ui and src/test serve every feature and import none';
const libMessage = 'src/lib serves every feature and imports none';
const leaveMessage = "Import from another folder as '@/…'";
const normalMessage = 'Write the path in normal form';

// folders are each checked folder, with a feature it may not import and the
// message that refusal carries.
const folders = [
  ...features.map((name) => ({
    folder: `src/features/${name}`,
    other: features.find((f) => f !== name) ?? name,
    message: featureMessage,
  })),
  { folder: 'src/components/ui', other: features[0] ?? '', message: sharedMessage },
  { folder: 'src/test', other: features[0] ?? '', message: sharedMessage },
  { folder: 'src/lib/api', other: features[0] ?? '', message: libMessage },
];

// esmKinds parse import and export; .cjs is a script and takes import(),
// the Vitest helpers and require only.
const esmKinds = ['cts', 'js', 'jsx', 'mjs'];
const allKinds = [...esmKinds, 'cjs'];

// refusalsOf lints source as file and gives each error, as '<ruleId>
// <message>', failing on a message with no rule (a parse error or a file
// ESLint ignores). no-undef is left out: .mjs files get ESLint's recommended
// rules, which do not know Vitest's globals or CommonJS's module.
async function refusalsOf(source: string, file: string): Promise<string[]> {
  const [result] = await eslint.lintText(source, { filePath: file });
  if (result === undefined) {
    throw new Error(`no lint result for ${file}`);
  }
  expect(result.messages.filter((m) => m.ruleId === null).map((m) => m.message)).toEqual([]);
  return result.messages
    .filter((m) => m.severity === 2 && m.ruleId !== 'no-undef')
    .map((m) => `${m.ruleId ?? ''} ${m.message}`);
}

// refusal matches one error of either boundary rule that carries message.
function refusal(message: string): unknown {
  const escaped = message.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return expect.stringMatching(new RegExp(`^no-restricted-(?:imports|syntax) .*${escaped}`, 'u'));
}

// forms write one line naming from, valid in kind.
function formsOf(kind: string): ((from: string) => string)[] {
  const script = [
    (from: string) => `module.exports.m = () => import('${from}');`,
    (from: string) => `vi.mock('${from}');`,
    (from: string) => `module.exports.n = vitest.importActual(\`${from}\`);`,
  ];
  if (kind === 'cjs') {
    return script;
  }
  return [
    (from: string) => `import '${from}';`,
    (from: string) => `export { x } from '${from}';`,
    (from: string) => `export const m = () => import('${from}');`,
    (from: string) => `vi.doMock('${from}');`,
  ];
}

const cases = folders.flatMap(({ folder, other, message }) =>
  allKinds.map((kind) => ({ folder, other, message, kind })),
);

describe('folder boundaries, every kind ESLint parses without types (QA)', () => {
  it.each(cases)(
    'a .$kind file in $folder may not import $other, in every form',
    async ({ folder, other, message, kind }) => {
      for (const form of formsOf(kind)) {
        const line = form(`@/features/${other}/api`);
        const got = await refusalsOf(`${line}\n`, `${folder}/qa-sample.${kind}`);
        expect({ line, got }).toEqual({ line, got: [refusal(message)] });
      }
    },
    60_000,
  );

  it.each(cases)(
    'a .$kind file in $folder may not name a path with .. or out of normal form',
    async ({ folder, other, kind }) => {
      for (const form of formsOf(kind)) {
        for (const [path, message] of [
          [`../${other}/api`, leaveMessage],
          [`@/features//${other}/api`, normalMessage],
        ] as const) {
          const line = form(path);
          const got = await refusalsOf(`${line}\n`, `${folder}/qa-sample.${kind}`);
          expect({ line, got }).toEqual({ line, got: [refusal(message)] });
        }
      }
    },
    60_000,
  );

  it.each(cases)(
    'a .$kind file in $folder may import its own ./api and @/lib',
    async ({ folder, kind }) => {
      for (const form of formsOf(kind)) {
        for (const path of ['./api', '@/lib/routes']) {
          const line = form(path);
          expect({
            line,
            got: await refusalsOf(`${line}\n`, `${folder}/qa-sample.${kind}`),
          }).toEqual({
            line,
            got: [],
          });
        }
      }
    },
    60_000,
  );

  it.each(['src/features/home', 'src/components/ui'])(
    'a .jsx file in %s parses JSX and refuses a feature it renders',
    async (folder) => {
      const got = await refusalsOf(
        "import { X } from '@/features/shifts/api';\nexport const Y = () => <X a=\"1\">{'t'}</X>;\n",
        `${folder}/qa-sample.jsx`,
      );
      expect(got).toHaveLength(1);
      expect(got[0]).toMatch(/^no-restricted-imports /);
    },
    60_000,
  );

  it.each(allKinds)(
    'a .%s file in a feature may not require another feature',
    async (kind) => {
      const got = await refusalsOf(
        "const shifts = require('@/features/shifts/api');\nmodule.exports = { shifts };\n",
        `src/features/home/qa-sample.${kind}`,
      );
      expect(got).toHaveLength(1);
    },
    60_000,
  );
});
