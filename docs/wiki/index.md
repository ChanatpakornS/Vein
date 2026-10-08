# Wiki Index

Entry point to the synthesized knowledge base. Each page is one concept.
Add pages here as raw material in `docs/raw/` is synthesized — see
[`../index.md`](../index.md).

## Concepts

- [Vein](vein.md) — B2B internal shift marketplace for hospitals; Vein = เวร (shift).
- [Thai shift trading](thai-shift-trading.md) — how ขายเวร / แลกเวร work today, formally and informally.
- [Org tree](org-tree.md) — any-depth unit tree rooted at the tenant; boundaries and memberships.
- [Tracks and ranks](tracks-and-ranks.md) — per-profession rank ladders; shifts carry a minimum rank.
- [Shift](shift.md) — one person's slot: unit, date, admin-defined type, holder.
- [Eligibility](eligibility.md) — who may book a shift: boundary, level, track/rank, rule checks.
- [RBAC](rbac.md) — permission-bundle roles assigned at a unit, applying to its subtree.

## Components

- [Rule engine](rule-engine.md) — configurable fatigue/quota/timing rules with Block/Override/Warn severities.
- [Platform](platform.md) — responsive web + LINE notifications, sign-in, audit, language, privacy.

## Decisions

- [M1 scope](m1-scope.md) — what milestone 1 includes, delivered in two stages.
- [Architecture](architecture.md) — modular monolith, row-level-security tenancy, subdomain per organisation, append-only audit, OpenAPI contract, the web app as a Next.js static export.
- [On-top amount](on-top-amount.md) — optional extra amount shown on a release; never processed.

## Processes

- [Trade lifecycle](trade-lifecycle.md) — release → requests → holder pick → checks → approval.
- [Roster lifecycle](roster-lifecycle.md) — Excel import → draft → publish → export.
- [Staff journey](staff-journey.md) — dashboard → calendar → vein list → vein detail → actions.
- [Delivery workflow](delivery-workflow.md) — design gate per plan, developer → QA → feedback per ticket, story gate per story.
