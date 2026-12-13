# ADR-012 — Lean phase-1 infrastructure (single instance, below ₹4,000/month)

**Status:** Accepted (2026-12-11). **Founder-confirmed:** D-95, decided by Claude under the founder's R27 delegation and confirmed by the founder in R28 (2026-12-12). **Supersedes:** ADR-010 in full ([`../archive/adr/`](../archive/adr/ADR-010-infrastructure.md)); in ADR-003 the CDN cache headers (`s-maxage`, `stale-while-revalidate`, `stale-if-error`); in ADR-001 the packaging as a container image and the two ECS tasks with their own task roles; in ADR-008 the published-images bucket behind CloudFront; in ADR-009 the edge redirect map and the outage fallback. **Validation:** V1 reopened for this configuration; V2–V7 open. **Technical recommendations [R]:** resource details in the OpenTofu code and the instance files.
**Detail:** [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md); [`../03-system-architecture.md`](../03-system-architecture.md) §1–§4, §7.3, §8, §14; [`../../infra/README.md`](../../infra/README.md).

## Context
The founder's R27 instruction: the total AWS bill must stay below ₹4,000 a month; remove staging and everything a browse-only digital menu does not need in phase 1; downtime and very low latency are not concerns. The ADR-010 design (CloudFront, RDS, ECS, staging on demand, CloudWatch Logs) was estimated at about ₹5,900 a month.

## Decision
- **One environment:** production only. Development and tests run locally (docker compose, SeaweedFS) and in CI; the validation gates V2–V6 run in a pre-launch rehearsal on the production environment with test data.
- **One instance:** EC2 `t4g.small` (Amazon Linux 2023 arm64) in one Availability Zone with an Elastic IP, no load balancer and no CDN. It runs Caddy, the API and the worker as systemd services (one binary, separate Unix users), and PostgreSQL 17 on its local Unix socket.
- **HTTPS by Caddy:** Let's Encrypt certificates for the fixed hosts, on-demand certificates for restaurant subdomains only when the API confirms the slug; keys stay on the instance (D-87). Retired slugs are redirected `301` by the API through Caddy's `forward_auth` (D-02).
- **Storage:** one private S3 bucket (photos, published renditions, dumps, log archives, release packages, reports, CloudTrail files). Published renditions are also on the instance disk, served by Caddy.
- **Backups:** hourly `pg_dump` to S3 kept 14 days, a dump before each migration, daily EBS snapshots kept 7 days: RPO ≤ 1 h, RTO ≤ 4 h (D-27).
- **Deploys:** a release package with its SHA-256 in S3, installed by the SSM document `Menuly-Deploy` after the founder's approval; migrations, switch, readiness check and automatic switch-back; a few seconds of downtime accepted.
- **Recovery:** EC2 automatic recovery and a reboot alarm; a rebuild runbook with OpenTofu and restore from S3.
- **Monitoring:** the Lambda uptime check every 5 min (kept from D-92), 3 CloudWatch alarms, the on-instance check `menuly-watch`, AWS Budgets at 33 USD; logs in journald for 14 days and as daily archives in S3 for 180 days.
- **Commitment:** a 1-year EC2 Savings Plan at launch after V3; nothing else.

## Consequences
- Estimated bill about 18.5 USD (about ₹2,180 with GST) for 10 restaurants; about 20.8 USD (about ₹2,450) for 15 restaurants; the `t4g.medium` upgrade stays below the target.
- Any instance failure stops menus, QR links and dashboards until recovery; there is no stale menu or fallback. Accepted (D-95).
- A change reaches production after local and CI tests only; expand/contract migrations and automatic switch-back limit the risk.
- The API and worker share one narrow instance role.

## Alternatives considered
Keeping CloudFront (≈ 7 USD/month and the origin-certificate machinery, rejected for phase 1); RDS `db.t4g.micro` (≈ 15 USD/month, rejected; revisited when data volume or RPO needs it); Lightsail (cheaper bundles, but outside the OpenTofu/IAM setup already built and with less control over backups, rejected); staging on demand (rejected by R27).
