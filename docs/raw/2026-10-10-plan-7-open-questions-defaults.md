# Plan 7 open questions: defaults and answers needed

Date: 2026-10-10. The orchestrator recorded these from the system designer's open questions. The Plan 7 design gate is waived (see the M1 gate waiver). No question changes an outside account, a cost or a supplier, so none is marked **User** and none holds up a ticket; each asks the product owner to confirm how the plan reads the story, and the recommended default stands until they answer. Plan: [`2026-10-10-vein-m1-plan-7-rule-engine.md`](../plans/2026-10-10-vein-m1-plan-7-rule-engine.md).

1. **How does a track pick Nursing's or Medicine's defaults?** AC-44 gives two columns, not the choice. Recommended: a per-track setting, `tracks.rule_defaults`, Nursing unless an Org Admin of the root switches it on the rules screen (D2). Alternative: a per-unit choice, which would need its own inheritance.
2. **What does "ชบ ≤ 2" count?** Recommended: days in a calendar month with both a ช and a บ shift, a double shift, at most 2. The rule holds lines of codes and a most days a month, so "ด ≤ 8" is one more line (D3). If it means at most 2 shifts of either type, the default becomes two lines, ช ≤ 2 and บ ≤ 2, with no change of code.
3. **What is the stricter value?** Recommended: severity and limit each on its own, so an 11-hour Warn and a 10-hour Block give an 11-hour Block (D4). Alternative: the whole setting that gives the worse outcome for this trade, which can be laxer on one part.
4. **Do the quota rules run for the holder only as the trade quota?** Recommended: yes. Giving a shift away cannot raise the holder's shift-type count, rest, duty, hours or days (D10).
5. **Is a trade exactly at the cutoff allowed?** Recommended: no. With a 24-hour cutoff, a trade needs more than 24 hours before the shift starts (D6).
6. **Does a schedule that already breaks a rule fail every trade?** Recommended: no. A check fails only where the trade adds to it, so a roster published with a violation does not block the month's trades (D8).
7. **Do Draft shifts count in the taker's schedule?** Recommended: no, only published ones. Plan 8 adds approved and pending trades (D9).
8. **The bounds of each value.** Recommended: rest and duty 1 minute to 48 hours; the 7-day maximum up to 168 hours; days in a row 1 to 31; 0 to 100 trades a month, where 0 forbids trading; the type quota 1 to 10 lines of 1 to 4 codes and 0 to 31 days (D16).
9. **"7 (6 for private hospitals)" for days in a row.** Recommended: AC-44's 7 for every organisation. A private hospital sets 6 at its root, since nothing in Vein says a hospital is private (D17).
10. **VEIN-040's read-only rules tests.** Recommended: replace them. Its developer and QA tests check that nothing on the rules page can edit; Plan 3 made the step read-only only until Plan 7 (D15). Tasks 7 and 8 check the same defaults and the editing.

No new Go or npm package is needed. All nine Plan 7 tickets proceed on these defaults. Questions 2 and 3 change only default values or one function (`rules.Stricter`), so a different answer later is a small ticket, not a redesign.
