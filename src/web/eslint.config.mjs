import { readdirSync } from 'node:fs';
import js from '@eslint/js';
import nextPlugin from '@next/eslint-plugin-next';
import reactHooks from 'eslint-plugin-react-hooks';
import { defineConfig } from 'eslint/config';
import globals from 'globals';
import tseslint from 'typescript-eslint';

// The folders' boundaries (docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md,
// B5), built from the folders in src/features. A feature names
// src/components/ui, src/lib and the test helpers, never another feature;
// ui and the test helpers name no feature; lib names neither a feature nor
// a component. A path that leaves its own folder is written '@/…', and
// every path in normal form: one with a '..' segment, an empty segment or
// a '.' segment after the first is refused for that alone.
//
// What is read, for a path written as a string or as a template with no
// ${…}: no-restricted-imports reads import, import type, export … from and
// import … = require('…'); no-restricted-syntax reads a dynamic import(),
// as next/dynamic and React.lazy take, an import type such as
// typeof import('…'), and the Vitest helpers that take a path, mock,
// doMock, unmock, doUnmock, importActual and importMock, called on vi or on
// vitest, its other global name. require() is refused, whatever it names,
// by typescript-eslint's no-require-imports: in .ts, .tsx and .mts files
// everywhere, and in every kind of file in the checked folders, where
// boundary turns it on. It is not a boundary rule: in a .ts file it already
// refuses a require(), so a boundary selector there would give it a second
// error.
//
// What is not read: a path built at run time, from a variable or from a
// template with a ${…} such as import(`@/features/${name}/api`);
// import.meta.glob and import.meta.resolve; a helper called as vi['mock'],
// as globalThis.vi.mock, or on vi or vitest under another name; and
// declare module '…'.
const features = readdirSync(new URL('src/features', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name);

// A feature's name goes into the regular expressions below as it is, so it
// must read there as itself: lower-case letters, digits and '-', starting
// with a letter. Any other name stops the config, and with it `pnpm lint`.
const misnamed = features.filter((name) => !/^[a-z][a-z0-9-]*$/.test(name));
if (misnamed.length > 0) {
  throw new Error(
    `src/features: rename ${misnamed.join(', ')}: a feature folder's name is lower-case letters, digits and '-', starting with a letter, so the folder boundaries can name it.`,
  );
}

// Each refusal is one regular expression, regex, which both rules test a
// path against with the flags i and u: no-restricted-imports compiles a
// pattern's regex so (and trims the path first), and dynamicSelector
// writes it so for esquery. No path matches two refusals, so each refused
// path is one error: a path with a '..' segment is refused for that alone,
// then a path not in normal form, and only a path in normal form with no
// '..' is checked against the folders. A path's segments are what its '/'s
// separate, each [^/]* in a regular expression. esquery ends a regular
// expression at an unescaped '/' outside a character class, so every
// other '/' is written \/.

// dotDot is, from the start of a path, whole segments and then a '..' one.
const dotDot = String.raw`(?:[^/]*\/)*\.\.(?:\/|$)`;
// plainSegment is a '/' and a segment that is not empty, '.' or '..'.
const plainSegment = String.raw`\/(?!\.\.?(?:\/|$))[^/]+`;

const leavesFolder = {
  regex: String.raw`^${dotDot}`,
  message: "Import from another folder as '@/…', so the folder boundaries can be checked.",
};
// notNormal refuses a path with no '..' segment and an empty segment ('//',
// or a '/' at either end) or a '.' segment after the first: tsc, Vitest
// and next build resolve '@/./features/x', '@//features/x', '@/features//x'
// and '@/features/./x' as '@/features/x', and Vitest resolves
// '/src/features/x' too. '.', './x' and './sub/x' are in normal form.
const notNormal = {
  regex: String.raw`^(?!${dotDot})(?:\/|(?:[^/]*\/)+(?:\/|\.\/|\.?$))`,
  message:
    "Write the path in normal form, with no '//', no '/' at either end and no '.' segment after the first, so the folder boundaries can be checked.",
};
const intoComponents = {
  regex: String.raw`^@\/components(?:${plainSegment})+$`,
  message: 'src/lib holds plumbing and imports no component.',
};

// intoFeatures refuses the paths into each of names, or nothing when names
// is empty, as when src/features holds one folder: with no name its regex
// would match paths such as '@/features/', which notNormal refuses, and
// give them two errors.
function intoFeatures(names, message) {
  if (names.length === 0) {
    return [];
  }
  return [
    {
      regex: String.raw`^@\/features\/(?:${names.join('|')})(?:${plainSegment})*$`,
      message,
    },
  ];
}

// dynamicSelector selects the nodes no-restricted-imports does not read
// whose path matches regex. typescript-eslint 8 holds an import type's path
// in source, a string; import() and the Vitest helpers take a string or a
// template.
function dynamicSelector(regex) {
  const regexp = `/${regex}/iu`;
  const viCall = `CallExpression[callee.object.name=/^(?:vi|vitest)$/][callee.property.name=/^(?:mock|doMock|unmock|doUnmock|importActual|importMock)$/]`;
  const literalAt = (node, path) => `${node}[${path}.value=${regexp}]`;
  const templateAt = (node, path) =>
    `${node}[${path}.expressions.length=0][${path}.quasis.0.value.cooked=${regexp}]`;
  return [
    literalAt('ImportExpression', 'source'),
    templateAt('ImportExpression', 'source'),
    literalAt('TSImportType', 'source'),
    literalAt(viCall, 'arguments.0'),
    templateAt(viCall, 'arguments.0'),
  ].join(', ');
}

// moduleFiles are the kinds of module file Vite, tsc and Node load, each
// bound by the boundaries in a checked folder.
const moduleFiles = '**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs}';

// The folders the boundaries bind: each feature's, the shared ones and
// lib's; checkedFolders lists them all once.
const featureFolder = (name) => `src/features/${name}`;
const sharedFolders = ['src/components/ui', 'src/test'];
const libFolder = 'src/lib';
const checkedFolders = [...features.map(featureFolder), ...sharedFolders, libFolder];

// boundary refuses, as errors, each of refusals in the module files of
// folders, and any require().
const boundary = (folders, refusals) => ({
  files: folders.map((folder) => `${folder}/${moduleFiles}`),
  plugins: { '@typescript-eslint': tseslint.plugin },
  rules: {
    '@typescript-eslint/no-require-imports': 'error',
    'no-restricted-imports': ['error', { patterns: refusals }],
    'no-restricted-syntax': [
      'error',
      ...refusals.map(({ regex, message }) => ({ selector: dynamicSelector(regex), message })),
    ],
  },
});

const boundaries = [
  ...features.map((name) =>
    boundary(
      [featureFolder(name)],
      [
        leavesFolder,
        notNormal,
        ...intoFeatures(
          features.filter((other) => other !== name),
          'A feature never imports another feature: move what they share to src/lib or src/components/ui.',
        ),
      ],
    ),
  ),
  boundary(sharedFolders, [
    leavesFolder,
    notNormal,
    ...intoFeatures(
      features,
      'src/components/ui and src/test serve every feature and import none: move what they need from the feature to src/lib or src/components/ui.',
    ),
  ]),
  boundary(
    [libFolder],
    [
      leavesFolder,
      notNormal,
      ...intoFeatures(
        features,
        'src/lib serves every feature and imports none: move what it needs from the feature to src/lib.',
      ),
      intoComponents,
    ],
  ),
];

// `next lint` is gone in Next 16, so ESLint runs directly: typescript-eslint's
// strict type-checked rules, the rules of hooks, and Next's own rules.
export default defineConfig(
  {
    ignores: ['.next', 'out', 'coverage', 'test-results', 'next-env.d.ts', 'src/lib/api/schema.ts'],
  },
  {
    files: ['**/*.mjs'],
    extends: [js.configs.recommended],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['**/*.{ts,tsx,mts}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.strictTypeChecked,
      reactHooks.configs.flat.recommended,
      nextPlugin.configs['core-web-vitals'],
    ],
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
  },
  // ESLint lints .cts and .jsx only when a block names them: the boundary
  // blocks below name them in the checked folders, and these two blocks,
  // for those folders only, parse them. .cts gets the typescript-eslint
  // parser without type information, on purpose: tsconfig.json does not
  // include .cts files, so the project service could not type them.
  {
    files: checkedFolders.map((folder) => `${folder}/**/*.cts`),
    languageOptions: { parser: tseslint.parser },
  },
  {
    files: checkedFolders.map((folder) => `${folder}/**/*.jsx`),
    languageOptions: { parserOptions: { ecmaFeatures: { jsx: true } } },
  },
  // Last: a later block that sets no-restricted-imports or
  // no-restricted-syntax for these files replaces these options, or, with a
  // severity alone, keeps them at its severity.
  ...boundaries,
);
