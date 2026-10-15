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
// a component. A path that leaves its own folder is written '@/…': a '..'
// anywhere in it is refused, so the rules below see every crossing.
//
// A file names a module in an import or export statement, which
// no-restricted-imports reads, and in three places it does not, which
// no-restricted-syntax reads: a dynamic import(), as next/dynamic and
// React.lazy take; an import type, typeof import('…'); and the Vitest
// helpers that take a path, vi.mock, doMock, unmock, doUnmock,
// importActual and importMock. Each refusal holds in every one of them, for
// a path written as a string or as a template with no ${…}. A path built at
// run time, from a variable or a template with a ${…} such as
// import(`@/features/${name}/api`), cannot be checked. require() is refused
// everywhere, by typescript-eslint's no-require-imports.
const features = readdirSync(new URL('src/features', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name);

// Each refusal is the paths it refuses as one regular expression, test,
// which no-restricted-imports and no-restricted-syntax both read. esquery
// ends a regular expression at a '/', so test writes one as \x2f.
const leavesFolder = {
  test: String.raw`(?:^|\x2f)\.\.(?:\x2f|$)`,
  message: "Import from another folder as '@/…', so the folder boundaries can be checked.",
};
// '@/./features/x', '@//features/x' and '@/features/./x' resolve to the
// same module as '@/features/x': a '.' segment after the first and an empty
// segment are refused, '.' and './x' stay allowed. The refusals that name a
// folder skip such a path, through wellFormed, so it gets one error.
const wellFormed = String.raw`(?!.*(?:\x2f\.(?:\x2f|$)|\x2f\x2f))`;
const oddSegment = {
  test: String.raw`\x2f\.(?:\x2f|$)|\x2f\x2f`,
  message:
    "Write the path without a '.' segment after the first or an empty segment, so the folder boundaries can be checked.",
};
const intoComponents = {
  test: String.raw`^${wellFormed}@\x2fcomponents\x2f.`,
  message: 'src/lib holds plumbing and imports no component.',
};

// intoFeatures refuses the paths into each of names, or nothing when names
// is empty, as when src/features holds one folder: an empty alternation
// would refuse '@/features/' itself.
function intoFeatures(names, message) {
  if (names.length === 0) {
    return [];
  }
  return [
    {
      test: String.raw`^${wellFormed}@\x2ffeatures\x2f(?:${names.join('|')})(?:\x2f|$)`,
      message,
    },
  ];
}

// namedElsewhere selects the nodes no-restricted-imports does not read whose
// path matches the regular expression test. typescript-eslint 8 holds an
// import type's path in source, a string; import() and the vi helpers take
// a string or a template.
function namedElsewhere(test) {
  const re = `/${test}/`;
  const vi = `CallExpression[callee.object.name='vi'][callee.property.name=/^(?:mock|doMock|unmock|doUnmock|importActual|importMock)$/]`;
  const string = (node, path) => `${node}[${path}.value=${re}]`;
  const template = (node, path) =>
    `${node}[${path}.expressions.length=0][${path}.quasis.0.value.cooked=${re}]`;
  return [
    string('ImportExpression', 'source'),
    template('ImportExpression', 'source'),
    string('TSImportType', 'source'),
    string(vi, 'arguments.0'),
    template(vi, 'arguments.0'),
  ].join(', ');
}

// boundary refuses, as errors, each of refusals in files.
const boundary = (files, refusals) => ({
  files,
  rules: {
    'no-restricted-imports': [
      'error',
      { patterns: refusals.map(({ test, message }) => ({ regex: test, message })) },
    ],
    'no-restricted-syntax': [
      'error',
      ...refusals.map(({ test, message }) => ({ selector: namedElsewhere(test), message })),
    ],
  },
});

const boundaries = [
  ...features.map((name) =>
    boundary(
      [`src/features/${name}/**/*.{ts,tsx}`],
      [
        leavesFolder,
        oddSegment,
        ...intoFeatures(
          features.filter((other) => other !== name),
          'A feature never imports another feature: move what they share to src/lib or src/components/ui.',
        ),
      ],
    ),
  ),
  boundary(
    ['src/components/ui/**/*.{ts,tsx}', 'src/test/**/*.{ts,tsx}'],
    [
      leavesFolder,
      oddSegment,
      ...intoFeatures(
        features,
        'src/components/ui and src/test serve every feature and import none: move what they need from the feature to src/lib or src/components/ui.',
      ),
    ],
  ),
  boundary(
    ['src/lib/**/*.{ts,tsx}'],
    [
      leavesFolder,
      oddSegment,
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
  ...boundaries,
);
