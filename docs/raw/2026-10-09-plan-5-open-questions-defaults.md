# Plan 5 open questions: defaults taken under the design-gate waiver

Date: 2026-10-09. The orchestrator recorded these from the system designer's open questions. The Plan 5 design gate is waived (see the M1 gate waiver), and none of these has a product-owner answer yet. Plan 5 ([`2026-10-09-vein-m1-plan-5-listing-line.md`](../plans/2026-10-09-vein-m1-plan-5-listing-line.md)) is built on each default below.

1. **`@playwright/test` 1.56.1 as a devDependency (VEIN-063).** This is a new package, so it is **not** taken under the waiver: it waits for the user's word. VEIN-053 to VEIN-062 do not need it. If the user declines, VEIN-063 closes as won't do, QA checks the pages by hand at 360 px, and AC-12 stays partial.
2. **Staff see a shift's history with the actors' names (D5).** Yes. Anyone who can see the shift sees its own events and its roster's publishing.
3. **Calendar weeks start on Sunday (D8).** Yes, as Thai wall calendars do.
4. **The LINE banner shows only where LINE can be linked (D11).** Yes. It is hidden when neither the hospital nor the server has a LINE channel.
5. **Plan 5 owns VEIN-051's follow-up on unread notices past the newest 50 (D12).** Yes. Listing unread first, with the cap kept at 50, makes every unread notice reachable. Paging through all notices stays with Plan 9.
6. **On-top amounts, the Open for me tab and Stage 2 statuses go to Plan 8 (D4).** Yes. No contract field is added now.
7. **VEIN-058 edits `.claude/skills/typescript-standards/SKILL.md` to replace "through nuqs" with `useQueryParams` (D10).** Yes. nuqs was never approved, so the standard follows the code.
