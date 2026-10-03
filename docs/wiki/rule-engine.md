# Rule engine

Checks every trade against configurable fatigue, quota and timing rules
before an approver sees it.

**Severities**
- **Block:** the shift can't be requested; it is shown greyed out with the
  reason.
- **Override:** needs an approver with the Rule Override permission and a
  reason; logged.
- **Warn:** ⚠️ shown to the holder and approver.
- **Off:** not checked.

These map to the Thai hospital categories banned / head permission /
discouraged.

**Configuration**
- Values are set per track at the org root.
- A unit can override them for its subtree, and a parent can lock a rule.

**Evaluation**
- Rules run on the taker's whole schedule after the trade, across all their
  units.
- They run at browse, request, pick and approval.
- Each result records the rule, the limit and the actual value.

**M1 rules** (defaults Nursing / Medicine)

| Rule | Default | Severity |
|---|---|---|
| Eligibility, no overlap, 24h trade cutoff | always on | Block |
| Min rest between shifts | 11h / 8h | Block |
| Max continuous duty | 12h / 24h | Block |
| Max hours in any 7 days | 60h / 80h | Override |
| Max consecutive working days | 7 (6 private) | Block |
| Monthly quota per shift type | ชบ ≤ 2 | Override |
| Monthly trade quota | 4 | Override |
| Reason required on release | off | toggle |
| On-top field visible | on | toggle |

**Later:** consecutive-night streaks, rest after nights, forbidden
sequences, shift debt (ค้างเวร), freeze window, exemptions.

**Differentiators:** no product benchmarked has trade quotas, org-tree
inheritance, or explanations of ineligibility.

## Sources

- [2026-10-03-shift-trade-rules-research.md](../raw/2026-10-03-shift-trade-rules-research.md)
- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
