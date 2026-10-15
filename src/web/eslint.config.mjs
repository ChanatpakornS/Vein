import { readdirSync } from 'node:fs';
import js from '@eslint/js';
import nextPlugin from '@next/eslint-plugin-next';
import reactHooks from 'eslint-plugin-react-hooks';
import { defineConfig } from 'eslint/config';
import globals from 'globals';
import tseslint from 'typescript-eslint';

// The folders' boundaries (docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md,
// B5). A feature imports src/components/ui, src/lib and the test helpers,
// never another feature; ui and the test helpers import no feature; lib
// imports neither a feature nor a component. Every import that leaves its
// own folder is written '@/…', so these patterns see every one of them.
const features = readdirSync(new URL('src/features', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name);
const viaAlias = {
  group: ['../*'],
  message: "Import from another folder as '@/…', so the folder boundaries can be checked.",
};
const noFeature = (except) => ({
  group: features.filter((name) => name !== except).map((name) => `@/features/${name}`),
  message:
    'A feature never imports another feature: move what they share to src/lib or src/components/ui.',
});
const boundaries = [
  ...features.map((name) => ({
    files: [`src/features/${name}/**/*.{ts,tsx}`],
    rules: { 'no-restricted-imports': ['error', { patterns: [viaAlias, noFeature(name)] }] },
  })),
  {
    files: ['src/components/ui/**/*.{ts,tsx}', 'src/test/**/*.{ts,tsx}'],
    rules: { 'no-restricted-imports': ['error', { patterns: [viaAlias, noFeature()] }] },
  },
  {
    files: ['src/lib/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            viaAlias,
            noFeature(),
            {
              group: ['@/components/*'],
              message: 'src/lib holds plumbing and imports no component.',
            },
          ],
        },
      ],
    },
  },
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
