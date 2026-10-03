# Vein

Vein (from Thai เวร, "shift") is a B2B internal shift marketplace for
hospitals: staff release and pick up shifts, the hospital's own rules check
every trade, and the right approver signs off.

- **Problem:** shift trades ([thai-shift-trading](thai-shift-trading.md))
  happen in LINE groups and on paper, rules are checked by eye, and some
  trades never reach the roster.
- **Customer:** an organisation, either one hospital or a hospital group
  ([org-tree](org-tree.md)). Multi-tenant SaaS.
- **Actors:** Staff, Approver, Roster Manager, Org Admin
  ([rbac](rbac.md)). One person can hold several roles.
- **Value:** staff cover shifts fast and see why they can't take one;
  approvers only see valid requests; the hospital gets every trade
  visible, rule-checked and auditable.
- **Proposed pilot metrics (not validated):** ≥80% of pilot-unit trades
  via Vein in 3 months; median release-to-approval under 24h; zero approved
  Block-rule breaches; vacancy fill rate above baseline.

Scope of the first milestone: [m1-scope](m1-scope.md).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
