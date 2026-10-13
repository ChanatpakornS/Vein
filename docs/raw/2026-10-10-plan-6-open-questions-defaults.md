# Plan 6 open questions: defaults and answers needed

Date: 2026-10-10. The orchestrator recorded these from the system designer's open questions. The Plan 6 design gate is waived (see the M1 gate waiver). Questions marked **User** change an outside account, a cost or a supplier, so they wait for the user's word and are not taken under the waiver. Plan: [`2026-10-10-vein-m1-plan-6-pilot-hosting.md`](../plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md).

1. **User. Provider and region.** Recommended: AWS Asia Pacific (Thailand), `ap-southeast-7`, Bangkok. VEIN-070 to VEIN-072 are written for AWS. **Decided 2026-10-10 (user): AWS, Bangkok.** The card answer was "Another provider", followed at once by "AWS is already correct"; read as keeping AWS. Revisit if the user names another provider.
2. **User. Budget.** Recommended: about US$40 a month (the designer's estimate, unverified): one `t4g.small` server and a single-zone `db.t4g.micro` database, with a budget alarm at US$60. A database in two zones roughly doubles the database cost. This is a parameter; it holds up only go-live.
3. **User. Domain.** The base domain for `<slug>.<base domain>`, and who controls its DNS. Go-live needs one wildcard A record. This is a parameter; it holds up only go-live.
4. **User. Credentials.** Recommended: the product owner holds the AWS root account and billing, one named operator deploys, and alerts go to a shared operations inbox. Also to name: GitHub admin, the DNS account and the LINE channel. The alert address is a parameter.
5. **User. Backup retention.** Recommended: 14 days of point-in-time recovery, 7 dumps on the server, and 35 days in the in-region bucket. Any PDPA or hospital rule on keeping deleted personal data in backups would shorten this. This is a parameter.
6. **User. Four GitHub Actions** for CI (VEIN-069), all GitHub's own and pinned by commit SHA: `checkout` v7.0.1, `setup-go` v7.0.0, `setup-node` v7.1.0, `upload-artifact` v7.0.2. **Approved by csap on 2026-10-13** ("Add it", in the project thread).
7. **User. The PostgreSQL project's apt repository** in CI, for the PostgreSQL 17 client tools (VEIN-069). **Approved by csap on 2026-10-13** ("Add it", in the project thread).
8. **User. Let's Encrypt** as the certificate provider. VEIN-067 builds without it; going live needs it.
9. **User. The AWS services** the stacks use: EC2, RDS, S3, Secrets Manager, CloudWatch, Systems Manager, Route 53 health checks, SNS and Budgets.
10. **AC-60 by tests now, measured monthly during the pilot.** Default: yes. The human records each month in `docs/raw/<YYYY-MM>-pilot-availability.md`, and the story review cites those records.

VEIN-064 to VEIN-068 need none of these answers and proceed now.
