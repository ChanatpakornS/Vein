# Eligibility

The rule that decides whether a person may book a shift.

You can book a shift only if all of these hold:

1. It is **inside your nearest trading boundary** ([org-tree](org-tree.md)).
2. It is **at your level or below** in the tree, never above.
3. It is in **your track**, and your rank is **at or above its minimum**
   ([tracks-and-ranks](tracks-and-ranks.md)).
4. It **passes the rule checks** ([rule-engine](rule-engine.md)).

With secondary memberships, each membership adds its own scope.

Worked example, with Surgery and Medicine marked as boundaries:

| Case | Allowed |
|---|---|
| Ward 5A nurse → own ward, or sibling ward 5B | yes |
| Department-level float → any ward or team under Surgery | yes |
| Ward nurse → a department-level shift | no (above her level) |
| Surgery staff → Medicine's Ward 3A | no (crosses a boundary) |

A shift you can't book is **shown greyed out with the exact reason**, not
hidden.

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
