# Org tree

The tree of units that models a customer organisation; shifts, people,
roles and rules all attach to it.

- **Root = tenant:** a single hospital, or a group with hospitals under it.
  Data is isolated between organisations.
- **Any depth:** e.g. Group → Hospital → Department → Ward → Team.
- **Shifts at any unit:** a ward owns nurse shifts, a department can own
  department-wide on-call.
- **Trading boundary:** a flag an admin sets on a unit (e.g. each
  department). The root is always a boundary. See
  [eligibility](eligibility.md).
- **Memberships:** each person has one **home unit** (reporting,
  notifications) and optional **secondary units** (floats, doctors covering
  sister hospitals).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
