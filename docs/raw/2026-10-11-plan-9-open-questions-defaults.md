# Plan 9 open questions: defaults and answers needed

Date: 2026-10-11. The orchestrator recorded these from the system designer's open questions. The Plan 9 design gate is waived (see the M1 gate waiver).

- Questions 2 and 5 are marked **User**: they involve an outside account, a cost or a legal role. Their answers are needed only at the (human) steps of the Task 14 runbook, so they do not hold up any ticket.
- Every other question uses the recommended default until the product owner says otherwise.

Plan: [`2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md`](../plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md).

1. **No new package.** The Excel export uses `github.com/xuri/excelize/v2` v2.11.0, already in go.mod since plan 3, and the plan changes no lockfile. Default: keep excelize. If it were ever dropped, the fallback is a UTF-8 CSV with a byte-order mark.
2. **User. Which LINE Official Account plan, and who pays?** Pushes count against the hospital's message quota, and going past the free quota means a paid plan. Default until answered: the hospital holds and pays for the account. `VEIN_LINE_PUSH` stays off until the choice is recorded in the runbook.
3. **An override sends no separate notice (D2).** The approval's LINE message does not mention the override; the override shows in the vein history and the audit log.
4. **The digest is sent once per local day,** at or after the chosen time. Nothing is sent when there is nothing new, and it names at most 10 shifts with a count of all of them.
5. **User. Erasure and backups, and who takes PDPA requests.**
   - Default: erasure is immediate in the database.
   - Earlier dumps keep the data until they age out under plan 6's retention.
   - After any restore, the operator erases every person in the PDPA record again.
   - The hospital names who receives requests.
6. **`trade.BackToDraft` has no caller.** Default: leave it until some plan adds unpublishing. It is listed for the story review.
7. **LINE messages use the organisation's default language (D5).** There is no per-person setting.
8. **Clearing expired sessions and LINE link requests.** Default: a small later ticket, outside this plan.
9. **Load-testing AC-59's scale.** Default: a ticket against the pilot's hosting after VEIN-069 (CI).
10. **The flaky planner test** `TestAC21Migration0017AuditTargetsIndex`. It became ticket VEIN-098, which runs first, so later full-suite runs stay green.

Tickets:
- VEIN-098 is the flaky-test fix.
- VEIN-099 to VEIN-112 are plan tasks 1 to 14, in order.
- The chain is linear, because the tasks change the same files.
