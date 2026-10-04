# Architecture

Vein is one Go binary and one React app in one repository, on one
PostgreSQL database whose row-level security keeps each organisation's data
apart.

**Shape (A0).** A modular monolith: `src/server` (packages by domain: `org`,
`track`, `people`, `auth`, `audit`, `rbac`, `line`, `httpapi`) and `src/web`
(the SPA). One binary, `vein-api`, serves the API and the SPA on the same
origin, with the API under `/api/v1`. A package writes only its own tables.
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

**API (A6).** `openapi.json` is the contract; the SPA's types are generated
from it; errors are stable codes the SPA translates. Unmapped errors are
logged, never shown.

**Status.** A0–A6 were open after the delivery workflow session; the Plan 2
answers were adopted under the M1 gate waiver on 2026-10-04 and can be
overridden by the product owner.

## Sources

- [2026-10-03-delivery-workflow-session.md](../raw/2026-10-03-delivery-workflow-session.md)
- [2026-10-04-plan-2-architecture-decisions.md](../raw/2026-10-04-plan-2-architecture-decisions.md)
