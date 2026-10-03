# RBAC

How Vein decides who can do what: roles are bundles of permissions,
assigned to a person at a unit.

- **Built-in roles:** Staff, Approver, Rule Override, Roster Manager,
  Org Admin. Admins can add custom roles.
- **Scope:** a role assigned at a unit applies to that unit's whole subtree.
- **Approver is a permission, not a person:** any number of people per unit
  can hold it, such as the head, a deputy or a charge nurse.
- **Conflict rule:** nobody approves a trade they are part of. It goes to
  another approver in the unit, or else to the parent unit's approvers.
- **Override:** approving a trade that hits an Override rule needs the Rule
  Override permission and a written reason
  ([rule-engine](rule-engine.md)).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
