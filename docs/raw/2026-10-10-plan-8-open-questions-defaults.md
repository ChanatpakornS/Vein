# Plan 8 open questions: defaults and answers needed

Date: 2026-10-10. The orchestrator recorded these from the system designer's open questions. The Plan 8 design gate is waived (see the M1 gate waiver). No question changes an outside account, a cost or a supplier, so none is marked **User** and none holds up a ticket; each asks the product owner to confirm how the plan reads the story, and the recommended default stands until they answer. Plan: [`2026-10-10-vein-m1-plan-8-trading.md`](../plans/2026-10-10-vein-m1-plan-8-trading.md).

1. **Do vacancies and emergency reassignments count in the trade quota?** Recommended: no. Only releases, approved or pending, count, for the holder and the taker (D7). If they should, `trade.Trades` counts two more kinds of decision; nothing else changes.
2. **Which recheck failures decline a request (AC-53)?** Recommended: only an inactive requester or an eligibility failure (track, rank, unit, boundary). A rule failure stays a result the holder and the approver see, since it may pass later or be overridden (D6). Alternative: decline on any Block failure too.
3. **Does Open for me show other tracks' shifts, or pending ones?** Recommended: neither. The person's own track only, and open listings only (D15). AC-25 asks for shifts "they cannot book" inside the boundary; another track's are never bookable and would fill the list.
4. **Is a listing at its cutoff expired by the minute?** Recommended: the sweep runs every minute, and every action checks the cutoff itself, so nothing succeeds after it; a listing may read open for up to a minute in a list (D9).
5. **May a vacancy be posted for a month whose roster is a Draft, or after its cutoff?** Recommended: no to both. A vacancy is traded, and only published shifts are (D12).
6. **Who may take an emergency reassignment?** Recommended: an active person of the shift's track within reach of its unit, not the approver; an overlap is never overridable, while any other failing check is, with the Rule Override permission (D13).
7. **What does deactivation do to the shifts the person holds?** Recommended: they keep their holder and are flagged in a notice to the nearest Roster Managers, who change them; Vein does not pick a cover (D14).
8. **Is a vacancy with requests in the approvals queue?** Recommended: yes, beside pending releases, since its approval is the pick (D17).
9. **Should the new screens wait for PR #7's components?** Recommended: no. They use today's primitives, and a later ticket adopts `Button`, `Card`, `MenuLink` and `Notice` once PR #7 merges (D18).
10. **Who load-tests AC-59's scale?** This plan proves a 50-person ward's month under a second on PostgreSQL in a test. No plan of the roadmap load-tests 5,000 staff and 200 units. Recommended: a ticket in Plan 9's Stage 2 pilot, against the pilot's hosting, once Plan 6's VEIN-069 (CI) is done.

No new Go or npm package is needed. All sixteen Plan 8 tickets proceed on these defaults. Questions 1 to 3 change one function each (`trade.Trades`, `trade.Review`'s decline rule, `trade.OpenFor`'s filter), so a different answer later is a small ticket, not a redesign. Question 10 asks for a ticket outside this plan.
