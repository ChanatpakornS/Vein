# Vein web app

The staff and admin app: React and TypeScript on Next.js (App Router), built as a static export. It talks only to the Vein API on its own origin, under `/api/v1`; `vein-api` serves the build (see [`src/server/README.md`](../server/README.md)). No Node process runs in production. Standards: [`.claude/skills/typescript-standards/SKILL.md`](../../.claude/skills/typescript-standards/SKILL.md).

Each hospital builds the app from its own copy of this source, with its own colours, corners and typeface in `app/theme.css`: [`THEMING.md`](THEMING.md) says how to change them.

## Run it

Requires Node 22.13 or newer and pnpm 10 (`corepack enable` provides the version `package.json` names). Run every command from `src/web/`.

```sh
pnpm install
pnpm dev
```

`pnpm dev` runs `next dev` on port 3000. Open the app through `vein-api`, not port 3000, so the organisation, the session cookie and the API are on one origin as in production. In `src/server`, with the settings from its README's Run it and an organisation created by `vein-api create-org`:

```sh
VEIN_WEB_DEV_URL=http://127.0.0.1:3000 go run ./cmd/vein-api
```

Then open `http://wattana.localhost:8080`. `vein-api` passes every path the API does not take to `next dev`, with the host unchanged, and a saved edit shows at once. With `VEIN_WEB_DEV_URL` set, `vein-api` listens on `127.0.0.1:8080` unless `VEIN_ADDR` names another loopback address, and the dev server must be on this machine. In Safari, add the name to `/etc/hosts` first, as the server README says.

To serve the build, as in production:

```sh
pnpm build
cd ../server && VEIN_WEB_DIR=../web/out go run ./cmd/vein-api
```

`vein-api` reads `out/` when it starts, so restart it after every `pnpm build`.

## Check it

| Command             | Does                                                                                                                                                                                                                                                                                    |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pnpm test`         | Vitest with Testing Library, in jsdom                                                                                                                                                                                                                                                   |
| `pnpm test:json`    | the same, also writing `test-results/vitest.json` for `.claude/scripts/ac_coverage.py --results`                                                                                                                                                                                        |
| `pnpm typecheck`    | `next typegen`, then `tsc --noEmit`, strict                                                                                                                                                                                                                                             |
| `pnpm lint`         | ESLint: typescript-eslint strict type-checked rules, react-hooks and Next's rules                                                                                                                                                                                                       |
| `pnpm format:check` | Prettier; `pnpm format` fixes                                                                                                                                                                                                                                                           |
| `pnpm gen:api`      | writes `src/api/schema.ts` from `../server/internal/httpapi/openapi.json`                                                                                                                                                                                                               |
| `pnpm check:api`    | fails if `src/api/schema.ts` is out of date with the contract                                                                                                                                                                                                                           |
| `pnpm build`        | `scripts/check-theme.mjs` checks the theme, `next build` writes the static export to `out/`, then `scripts/check-export.mjs` fails on any inline style, which the Content-Security-Policy blocks                                                                                        |
| `pnpm check:theme`  | fails if a pair of the colour roles in `app/theme.css` is below WCAG AA contrast, or a screen names a colour that is not a role, naming each; run it after changing the theme                                                                                                           |
| `pnpm test:e2e`     | Playwright: the built `out/` in Chromium on a 360 px phone, the API mocked (`e2e/`), writing `test-results/e2e` and `test-results/playwright.json`; run `pnpm build` first, and `pnpm exec playwright install chromium` once, or point `PLAYWRIGHT_BROWSERS_PATH` at installed browsers |
| `pnpm shots`        | Playwright: screenshots of each screen at 360 and 1280 px against the mocked API (`shots/`), written to `test-results/shots/<width>/`, for reviewing a visual change; run `pnpm build` first                                                                                            |

A test that proves an acceptance criterion names it in its `describe` or `it` title, such as `describe('AC-09 first sign-in with a one-time code', …)`.

## Layout

| Path             | Holds                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page; `theme.css`, the hospital's design tokens, and `globals.css`, the base styles. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`, the roster at `(member)/roster`, the staff's views at `(member)/calendar`, `(member)/shifts` and `(member)/shifts/detail`. No dynamic segments: a static export has none; the unit and the month go in the query string |
| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `src/components` | The providers, the frame, the session gate and shared pieces; `ui/` holds the themed building blocks (`Screen`, `Button`, `Card`, `TableCard`, `MenuLink`, `Notice`, the form controls' styles), see `.claude/skills/frontend-design`                                                                                                                                                                                                                                                                              |
| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`, the roster's in `roster.ts`, the notices' in `notices.ts`, the staff's views' in `veins.ts`)                                                                                                                                                                                                                                                                      |
| `src/i18n`       | i18next setup, the texts, `th.json` (default) and `en.json`, and `format.ts`, which shows dates in Thai with Buddhist-era years and times in the organisation's time zone                                                                                                                                                                                                                                                                                                                                          |
| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen or saving a file, behind one object tests can watch                                                                                                                                                                                                                                                                                                                                                                             |
| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session, setup and roster fixtures, `browserZone` for a browser in another time zone, and the render helper                                                                                                                                                                                                                                                                                                                                      |
| `e2e`            | Playwright tests of the built export (`pnpm test:e2e`), with `export.ts`, which serves `out/` and mocks the API in the browser                                                                                                                                                                                                                                                                                                                                                                                     |
| `shots`          | The screenshots `pnpm shots` takes, and the mocked API they use (`fixture.ts`)                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs` and `check-theme.mjs`, which `build` runs                                                                                                                                                                                                                                                                                                                                                                                                 |

Never add a `src/pages` folder: beside `app`, Next reads it as the Pages Router and `next build` fails.
