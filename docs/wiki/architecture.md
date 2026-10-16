# Architecture

Vein is one Go binary and one Next.js app, exported as static files, in one
repository, on one PostgreSQL database whose row-level security keeps each
organisation's data apart.

**Shape (A0).** A modular monolith: `src/server` (packages by domain: `org`,
`track`, `people`, `auth`, `audit`, `rbac`, `line`, `httpapi`) and `src/web`
(the app, a Next.js static export). One binary, `vein-api`, serves the API
and the app's files on the same origin, with the API under `/api/v1`. A package writes only its own tables.
Distributed services are out of scope: the single-transaction guarantees
need one process and one database.

**Tenancy.** Every tenant table carries `org_id` and the `tenant_isolation`
policy; code reaches tenant data only inside `db.InOrg`, as the app role
`vein_app`. The rules every migration and store follows are in
`src/server/README.md` (Tenancy rules), enforced in part by the tenant guard
test.

**Organisation before sign-in (A1, A2).** Each organisation has a subdomain
(`orgs.slug`). The one read across organisations is `org_by_slug`, a
`SECURITY DEFINER` function the guard pins exactly; any other definer
function fails the guard. Sessions are read inside the organisation's
transaction, so a token from one organisation finds nothing in another.

**Audit (A5).** `audit_events` is append-only for every role and is written
in the same transaction as the change. Events copy names and hold IDs and
display names only, so PDPA deletion anonymises the person and leaves the
log intact.

**Web app (Next.js static export).** `src/web` is React and TypeScript on
Next.js (App Router) with `output: 'export'`: `pnpm build` writes plain
files to `src/web/out`, and `vein-api` serves them from `VEIN_WEB_DIR`, so
no Node process runs in production. The export has one HTML file per
route; a path is served as its page (`<path>.html` or
`<path>/index.html`), else as the file it names, else as `404.html` with
status 404. The pages carry Next's inline bootstrap scripts and a static
export has no server to give them a nonce, so `vein-api` hashes each page's
inline scripts when it loads the build and sends that page a
Content-Security-Policy allowing exactly those hashes; inline styles are
refused at build time. In development, `next dev` runs behind `vein-api`
through `VEIN_WEB_DEV_URL`, a proxy on this machine that keeps the host, so
the organisation's subdomain and the session cookie work as in production.
Every page is a Client Component that gets its data from the API through
TanStack Query and the openapi-fetch client generated from `openapi.json`.
The session gate is the `(member)` route group's layout, which sends anyone
not signed in to sign in, and anyone still without a password to set one;
the API, not the gate, enforces access. Routes have no dynamic segments, which a static
export cannot serve for IDs unknown at build time: a detail screen takes
its ID in the query string. This is the product owner's decision of
2026-10-08, which replaced Vite and React Router; A0, A1, A2, A5 and A6
are unchanged.

**API (A6).** `openapi.json` is the contract; the app's types are generated
from it; errors are stable codes the app translates. Unmapped errors are
logged, never shown.

**Structure refactor (decided 2026-10-15, in progress).** The server is
moving to strict ports and adapters: business logic and port interfaces in
`core/<context>` (no pgx, `net/http` or excelize), all SQL in
`adapter/postgres/<context>`, the JSON API in `adapter/httpapi`, LINE in
`adapter/line`, `.xlsx` in `adapter/excel`, database plumbing in
`platform/db`; one organisation transaction per request through the
`tenant.UnitOfWork` port, which wraps `db.InOrg`, so the tenancy rules are
unchanged. The web app is moving to feature folders
(`src/features/<feature>`, shared `components/ui` and `lib`, no feature
importing another). Tickets VEIN-114 to VEIN-131; until VEIN-131 lands, the
paths above describe the target, not the tree.

**Status.** A0–A6 were open after the delivery workflow session; the Plan 2
answers were adopted under the M1 gate waiver on 2026-10-04 and can be
overridden by the product owner.

## Sources

- [2026-10-03-delivery-workflow-session.md](../raw/2026-10-03-delivery-workflow-session.md)
- [2026-10-04-plan-2-architecture-decisions.md](../raw/2026-10-04-plan-2-architecture-decisions.md)
- [2026-10-08-frontend-nextjs-decision.md](../raw/2026-10-08-frontend-nextjs-decision.md)
- [2026-10-15-structure-refactor-decisions.md](../raw/2026-10-15-structure-refactor-decisions.md)
