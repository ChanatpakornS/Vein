# Vein M1 requirements session — 2026-10-03

Record of a requirements-gathering session between the product owner (CSAP)
and Claude acting as business analyst. Questions are condensed; the product
owner's answers are quoted verbatim. `*` marks Claude's recommended option
("lean") at the time it was asked.

Research gathered during the session is in
[2026-10-03-shift-trade-rules-research.md](2026-10-03-shift-trade-rules-research.md).

## Input from the product owner

- Journey sketch, "1st milestone – simple listing":
  dashboard → calendar → vein list → vein detail → vein actions
  (release, booking) → "more journey…".
  See [2026-10-03-m1-journey-sketch.png](2026-10-03-m1-journey-sketch.png).
- "vein is the meaning of shift" (Thai เวร).
- Intention: a shift management system, sold B2B to hospitals; design first.
- Ask: act as BA, gather requirements relentlessly, focus on the overview story.

## Questions and answers

**Q1 — Who goes through the journey?**
Options: A hospital staff managing own shifts · B external/freelance
marketplace · C schedulers/head nurses · D a mix.
Answer: "D. hospital staff, and their hierachy let's say there's config of
the system to setup the hierachy who can approve and RBAC to make an action"
Recorded: hospital staff; a configurable hierarchy decides approvers; RBAC
gates actions.

**Q2 — How much hierarchy/RBAC is in M1?**
Options: A enforced, no config screen* · B enforced plus admin config
screens · C fixed built-in roles.
Answer: "B."
Recorded: admin configuration screens are in M1 (adds an admin journey).

**Q3 — What is the hierarchy made of?**
Options: A org units · B reporting lines · C both · D other.
Answer: "A."
Recorded: org-unit tree; a shift belongs to a unit; that unit's head approves.

**Q4 — How deep is the tree?**
Options: A fixed 3 levels · B any depth* · C fixed levels, custom names.
Answer: "B.."

**Q5 — Where can shifts live?**
Options: A leaf units only · B any unit* · C leaf by default, opt-in parents.
Answer: "let's say the people with the same level can do the shift for the
shift from under-level the system is built for like trading the shift for
internal people."
Recorded: Vein is an internal shift-trading marketplace; shifts exist at
various levels; eligibility depends on level (clarified in Q6).

**Q6 — Which bookings are allowed?** Tree: Surgery Department (Dee, float
nurse) → Ward 5A (Ann, Bee), Ward 5B (Cat).
1 Ann books 5A (own unit) · 2 Cat books 5A (sibling) · 3 Dee books 5A
(higher covers lower) · 4 Ann books a department-level shift (lower covers
higher) · 5 rank also matters.
Answer: "1 yes, 2 yes, 3 yes, 4 no, 5 yes"

**Q7 — Boundaries.** Tree adds Medicine Department → Ward 3A.
a Cat (5B) books 3A (cousin) · b Dee books 3A (lower, other branch) ·
c Dee books a team two levels below Surgery.
Answer: "a no, b no, c yes"

**Q8 — Rank structure?**
Options: A one ladder · B one ladder per profession track* · C B plus
cross-track equivalences.
Answer: "B. as you lean"

**Q9 — Where does a shift's rank requirement come from?**
Options: A stored on the shift* · B taken from the current holder.
Answer: "A. but the initial minimum should be first from the holder."
Recorded: the shift stores track + minimum rank; on creation the minimum
defaults to the first holder's rank; it does not change when traded.

**Q10 — How do shifts get into Vein in M1?**
Options: A roster builder · B Excel import · C HIS integration · D Excel
import plus single-shift add/edit*.
Answer: "D."

**Q11 — Which steps need approval?**
Options: A booking only* · B release only · C both · D configurable.
Answer: "A"
Recorded: release lists immediately; the holder stays responsible until a
booking is approved.

**Q12 — Several people request the same shift?**
Options first offered: A first come first served · B head picks* · C holder
picks, head approves.
Product owner: "research วิธีการขายเวร then apply to this question, before
answer tell me first." After research the lean changed to C; D added
(C plus direct handover to a named colleague).
Answer: "C"

**Q13 — Two-way swap (แลกเวร) in M1?**
Options: A one-way only* · B swap offered on a booking request · C swap as
a separate action.
Answer: "A."

**Q14 — Cross-unit booking (Cat from 5B takes a 5A shift): who approves?**
Options: A owner unit's head only · B owner unit's head approves, home head
notified* · C both approve · D configurable.
Answer: "B."

**Q15 — Who counts as an approver?**
Options: A exactly one head per unit · B a permission held by any number of
people, plus a conflict rule* · C one head plus dated delegation.
Answer: "B."
Recorded conflict rule: nobody approves a trade they are part of; it goes
to another approver in the unit, else to the parent unit's approvers.

**Q16 — As shift start approaches?**
Options: A admin-configured cutoff; unfinished trades expire; approver may
reassign directly in emergencies* · B no cutoff · C fixed cutoff.
Answer: "A."

**Q17 — When an approver rejects?** Stated assumptions: the holder can cancel
a release before approval (requests auto-declined); a requester can withdraw
before approval.
Options: A back to OPEN, other requests kept, rejected person cannot
re-request, optional reason* · B trade ends · C OPEN, requests cleared.
Answer: "A."

**Q18 — Which configurable rules ship in M1?**
Options: min rest, max consecutive shifts, monthly trade quota, no
cross-month trades, max hours per period. Lean: first three.
Product owner: "do the research various place, and suggest me to match in
to configure in general". Research ran; result became the rule catalogue
below (answered in Q30).

**Q19 — Where do staff use Vein?**
Options: A responsive web · B responsive web plus LINE Official Account
notifications and deep links, LIFF optional* · C native apps plus web.
Answer: "Q19 choose B."

**Q20 — How do staff sign in?**
Options: A Vein accounts keyed to staff ID, LINE linked for notifications* ·
B LINE Login · C hospital SSO.
Answer: "A."

**Q21 — What is one customer (tenant)?**
Options: A one hospital · B an organisation, a hospital or a group, at the
tree root* · C A now, groups later.
Answer: "B."

**Q22 — Can a person belong to more than one unit?**
Options: A one unit · B one home unit plus secondary memberships* · C several
equal memberships.
Answer: "B."
Recorded: booking scope is the union over memberships; track and rank stay
on the person.

**Q23 — Can Ann (5A) book a shift in Ward 5B's sub-team?**
Options: A no · B yes, "anywhere under your parent unit"*.
Answer: "B"
Claude then flagged that B contradicts Q7b (Dee → Ward 3A was "no").

**Q23b — Trading boundary.** Proposed rule: admins mark some units as
trading boundaries; you can book inside your nearest boundary, at your level
or below; the org root is always a boundary. Checked against every earlier
answer.
Options: A admin-marked boundary units* · B a fixed tree depth · C Dee → 3A
should be allowed.
Answer: "yes"
Recorded as A (interpretation stated to the product owner).

**Q24 — Does Vein touch money in M1?**
Options: A no money anywhere* · B optional "on-top" amount shown on a
released shift, never processed · C hospital-configurable on-top field.
Answer: "B"
Risk noted: hospitals that ban ขายเวร would see a price field. The rule
catalogue (accepted in Q30) adds an admin on/off toggle for this field.

**Q25 — What is the dashboard for?**
Options: A my shifts · B the market · C both, sections shown by role
(action items, my shifts and trades, eligible open shifts, approvals
queue)*.
Answer: "c"

**Q26 — What does the calendar show?**
Options: A my shifts · B open-shift counts · C day cell shows my shift badge
plus eligible open count; tapping a day opens the list with tabs Mine ·
Open for me · My unit's roster* · D unit roster grid.
Answer: "C"

**Q27 — How are shift types defined?** Stated assumption: a shift is one
person's slot (unit, date, type, holder).
Options: A fixed ช/บ/ด · B admin-defined types (code, label, start, end,
colour, track), mapped by the Excel import* · C no types.
Answer: "B"

**Q28 — Can approvers post unassigned shifts (vacancies)?**
Options: A no · B yes; staff request; with no holder, the approver picks* ·
C yes, first come first served.
Answer: "B"

**Q29 — Shifts inside your boundary that you cannot book?**
Options: A hidden · B shown greyed with the exact reason* · C hidden with a
toggle.
Answer: "B"

**Q30 — Accept the rule model and M1 cut?**
Options: A accept* · B adjust · C simplify to Block/Warn only.
Answer: "follow all your lean"
Recorded: A, and Claude's leans applied to all remaining open items (below).

## Rule model accepted in Q30

Severities per rule: **Block** (cannot request; greyed with reason) ·
**Override** (approver with an override permission must approve and give a
reason; logged) · **Warn** (⚠️ to holder and approver) · **Off**.
Values set per track at the org root, overridable per unit for its subtree,
lockable by a parent unit. Checked on the taker's whole post-trade schedule
across all units, at browse, request, pick and approval; every result
records rule, limit and actual value.

| # | Rule | Default Nursing / Medicine | Severity | M1 |
|---|---|---|---|---|
| — | Eligibility (boundary, level, track, rank) | as decided | Block | always on |
| — | No overlapping shifts | — | Block | always on |
| — | Trade cutoff before shift start | 24h | Block | always on |
| 1 | Minimum rest between shifts | 11h / 8h | Block | yes |
| 2 | Maximum continuous duty | 12h / 24h | Block | yes |
| 3 | Maximum hours in any 7 days | 60h / 80h | Override | yes |
| 4 | Maximum consecutive working days | 7 (6 for private hospitals) | Block | yes |
| 5 | Monthly quota per shift type | ชบ ≤ 2 | Override | yes |
| 6 | Monthly trade quota (giving + taking) | 4 | Override | yes |
| 7 | Reason required on release | off | toggle | yes |
| 8 | On-top field visible | on | toggle | yes |
| 9 | Consecutive streak of selected types | 3 | Warn | later |
| 10 | Rest after a night block | — | — | later |
| 11 | Forbidden shift sequences | — | — | later |
| 12 | Shift debt (ค้างเวร) | — | — | later, with swap |
| 13 | Freeze window after roster publish | — | — | later |
| 14 | Exemptions (age, pregnancy) | — | — | later |

## Leans applied after "follow all your lean"

- Roster lifecycle: import → Draft → Publish per unit per month. Only
  published, future shifts before the cutoff can be traded. Re-import after
  publish touches only untraded shifts; conflicts are flagged.
- Notifications (LINE + in-app): holder on new request; approver on
  approval/override needed; holder and taker on approved/rejected/expired;
  home head FYI on cross-unit trades; opt-in daily digest of new
  releases/vacancies.
- RBAC: roles are permission bundles (Staff, Approver, Rule Override,
  Roster Manager, Org Admin, plus custom), assigned at a unit and applying to
  its subtree.
- Audit log of trade events, overrides with reasons, roster and config
  changes; visible to admins and to approvers in scope.
- Export of the final monthly roster to Excel. No payroll integration.
- Thai and English UI, Thai default.
- PDPA-aware, minimal personal data, regional hosting.
- Out of M1: swap, payment processing, roster builder/auto-scheduling, SSO,
  HIS/payroll integration, native apps, leave management, rules 9–14.
- Delivery: two stages inside M1. Stage 1 foundation and listing (admin
  setup, roster import/publish, sign-in + LINE link, read-only dashboard →
  calendar → list → detail). Stage 2 trading (release, vacancies, requests,
  holder pick, rule engine, approval/override, cutoff, notifications, audit,
  export).

## Design status at end of session

- Section 1 (overview story: problem, vision, customer, actors, value,
  proposed pilot metrics) was presented. The product owner asked to save the
  session before approving it.
- Sections 2–4 (domain model, journeys, notifications/NFRs/scope) not yet
  presented.
- Proposed pilot metrics, not yet validated: ≥80% of pilot-unit trades
  through Vein within 3 months; median release-to-approval under 24h; zero
  approved trades breaking a Block rule; vacancy fill rate above baseline.
