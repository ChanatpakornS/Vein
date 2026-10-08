# Plan 3 open questions: defaults taken under the design-gate waiver

Date: 2026-10-08. Recorded by the orchestrator. The Plan 3 design gate is waived (see the M1 gate waiver); none of these has a product-owner answer yet. Each default below is the one Plan 3 is built on, and each is reversible.

1. **Staff ID case (plan D1).** Ignore A–Z case at sign-in and import; the stored ID keeps its case. Asked of the product owner on 2026-10-08, recommended "Ignore case"; no answer yet. Reversal: one migration dropping `staff_id_key`, and `StaffIDKey` returning its argument.
2. **LINE secrets at rest.** Stored in plaintext in `line_channels` for the pilot, never returned by the API or written to the audit log. Encryption with the host's key management is a Plan 6 (hosting) question.
3. **Environment LINE channel (plan D5).** `VEIN_LINE_CHANNEL_*` stays as a fallback while an organisation has no channel of its own.
4. **Unknown-address page status.** The app shows only the not-found notice; the static page keeps answering 200. A server-side host check is not planned.
5. **Import and active state (plan D4).** An import never reactivates or deactivates anyone; that is done per person on the people screen.
6. **LINE links after a channel change (VEIN-034 review).** When an organisation's login channel ID changes (connecting one where the environment channel was in use, replacing it with another ID, or disconnecting), its existing `line_links` are cleared in the same transaction and staff link again; the audit event records how many were cleared. LINE user IDs belong to a provider, so links made under another channel may not reach anyone. Replacing only the secret or token keeps the links. Reversal: drop the delete.
