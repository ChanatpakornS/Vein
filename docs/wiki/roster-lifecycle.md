# Roster lifecycle

How shifts enter Vein and become tradable.

1. **Import:** the Roster Manager uploads the monthly Excel roster. Cell
   codes map to [shift](shift.md) types.
2. **Draft:** validate, fix, or add and edit single shifts.
3. **Publish:** per unit, per month. Only published, future shifts before
   the cutoff can be traded.
4. **Re-import after publish:** only touches untraded shifts. Conflicts are
   flagged to the Roster Manager.
5. **Export:** the final monthly roster (who actually works each shift) to
   Excel, for ค่าเวร and payroll.

There is no roster builder or auto-scheduling in M1.

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
