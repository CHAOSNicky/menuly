# 10 — AWS Infrastructure Options (Cost-Optimised Comparison)

**Status:** For founder review. **Decision D-24 is open.** ECS Fargate is **not** assumed. Nothing here is approved.
**Region:** AWS Mumbai `ap-south-1` (confirmed, D-59).

**Price caveat:** the figures are planning estimates, not quotes. A few were checked against third-party price trackers on 2026-12-10 (marked ✔ with sources at the end). The others are from general AWS pricing knowledge (marked ≈) and may differ in `ap-south-1` today. **Verify every figure in the AWS Pricing Calculator for `ap-south-1` before deciding.** All prices are USD per month, on-demand, excluding GST.

---

## 1. Workload assumptions (pilot, 5–10 restaurants)

| Item | Assumption |
|---|---|
| Public menu traffic | ~300 menu loads per restaurant per day, mostly served from CloudFront cache |
| Dashboard traffic | A few hundred API requests per restaurant per day |
| API | Go binary; ~0.25 vCPU / 512 MB is ample; 2 instances only if high availability is wanted |
| Worker | Image validation and renditions with libvips (HEIC up to 50 MP); ~0.5 vCPU / 1–2 GB |
| Database | < 2 GB data; low connection count; needs point-in-time recovery (confirmed, D-70) |
| Storage | ~20–30 GB of photos (originals, masters, renditions) |
| CDN egress | ~30–50 GB/month to India |

## 2. Components common to every option

| Component | Choice | Approx. monthly |
|---|---|---|
| CloudFront (4 distributions: apex, app, admin, wildcard menus) | Required | ≈ 4–8 (India egress + requests) |
| S3 (private, published images, web bundles, logs) | Required | ≈ 1–3 |
| Route 53 hosted zone + queries | Required | ≈ 1 |
| ACM certificates | Required | 0 |
| Amazon SES (invitations, resets, notifications) | Required | ≈ 0–1 |
| Secrets | SSM Parameter Store standard (recommended) vs Secrets Manager (~0.40/secret) | 0 (SSM) or ≈ 2 |
| KMS customer key (TOTP secret encryption) | Recommended | ≈ 1 |
| ECR (container images) | Required | ≈ 0.5 |
| CloudTrail (management events, first trail) | Required (D-70) | ≈ 0–2 (S3 storage + logs-bucket data events) |
| Observability (CloudWatch logs, metrics, alarms, dashboard, one 5-minute canary) | Required (doc 09) | ≈ 25–35 |
| AWS WAF (managed rules + rate-based rule) | Optional; in-app rate limiting is required either way | ≈ 8–12 if used |
| **Common subtotal** | | **≈ 35–50** (≈ 45–60 with WAF) |

## 3. Compute and database options

### Option A — ECS Fargate + Application Load Balancer + RDS PostgreSQL

| Item | Sizing | Approx. monthly |
|---|---|---|
| Fargate API | 2 tasks × 0.25 vCPU / 0.5 GB (ARM/Graviton) | ≈ 12–15 |
| Fargate worker | 1 task × 0.5 vCPU / 2 GB (ARM) | ≈ 16–20 |
| Public IPv4 for tasks (public subnets, no NAT gateway) | 3 addresses | ≈ 11 |
| Application Load Balancer | Required: CloudFront needs a stable origin in front of tasks | ≈ 25–32 (hours + LCUs + its public IPs) |
| RDS PostgreSQL single-AZ | db.t4g.small ✔ (~0.042/h) + 20 GB gp3 | ≈ 33–36 |
| **Option A production total (incl. common)** | | **≈ 135–165** |

Design notes: tasks in public subnets with security groups that accept traffic only from the ALB. This avoids a NAT gateway, which would add ≈ 40+/month (archived Mumbai rate ✔ $0.056/h + per-GB charge). The alternative, private subnets with VPC interface endpoints, costs ≈ 7/month per endpoint per AZ.

### Option B — Single EC2 instance (Auto Scaling group of 1) + RDS PostgreSQL

| Item | Sizing | Approx. monthly |
|---|---|---|
| EC2 Graviton instance running API + worker containers (Docker Compose or systemd) | t4g.medium ✔ (~0.0224/h, 4 GB) or t4g.small ✔ (~0.0112/h, 2 GB) | ≈ 16 (medium) / ≈ 8 (small) |
| EBS gp3 root volume | 20–30 GB | ≈ 2–3 |
| Public IPv4 | 1 address | ≈ 3.65 |
| Origin TLS | Caddy (or similar) with a DNS-validated certificate via Route 53; security group allows only the CloudFront origin-facing prefix list | 0 |
| RDS PostgreSQL single-AZ | db.t4g.small ✔ + 20 GB gp3 (db.t4g.micro ✔ ≈ 15/month is possible for the pilot) | ≈ 33–36 (≈ 17–19 with micro) |
| **Option B production total (incl. common)** | | **≈ 90–115** (≈ 75–100 with db.t4g.micro) |

Design notes: an Auto Scaling group with min = max = 1 replaces a failed instance automatically (typically a few minutes). During that time, customers keep seeing the last published menu through `stale-if-error`; dashboards are unavailable. Zero-downtime deploys are possible on one host by starting the new container, switching the reverse proxy, then stopping the old one.

### Option C — Single EC2 instance with self-managed PostgreSQL (shown for completeness)

| Item | Approx. monthly |
|---|---|
| t4g.medium + 40 GB gp3 + IPv4, PostgreSQL on the same host, WAL archiving to S3 (e.g. WAL-G) | ≈ 25 |
| **Total incl. common** | **≈ 60–75** |

**Not recommended.** Point-in-time recovery, restore drills, upgrades, monitoring and failure handling all become manual. The application and database fail together. The saving (≈ 30–40/month over Option B) does not justify the risk to the confirmed backup and recovery requirements.

### Options considered and set aside

| Option | Why set aside |
|---|---|
| ECS on EC2 | Fargate's operational model with EC2's management work; no benefit at this size |
| Lightsail instance + Lightsail database | Cheap bundles, but weaker IAM (instance credentials as access keys), separate networking from the rest of AWS, fewer controls for the confirmed security requirements |
| Aurora Serverless v2 | Higher minimum cost than a small RDS instance for this load; cold-start trade-offs if scaled to zero |
| Multi-AZ RDS | Roughly doubles database cost; recommended before scaling beyond the pilot (D-27) |

## 4. Side-by-side comparison

| Criterion | A: Fargate + ALB + RDS | B: EC2 (ASG of 1) + RDS | C: EC2 + self-managed DB |
|---|---|---|---|
| Production cost (approx.) | 135–165 | 90–115 | 60–75 |
| Staging cost (approx.) | 40–70 (scale tasks to zero and stop RDS when idle) | 10–20 (t4g.small, database in a container; temporary RDS restored from snapshot only for drills) | 10–15 |
| OS patching | None (AWS-managed) | Yes: automate with SSM Patch Manager or unattended updates; monthly reboot outside support hours | Yes, plus database patching |
| Deploys | Rolling, zero downtime built in | Scripted swap on one host (GitHub Actions → SSM Run Command) | Same as B |
| Availability | Two tasks across AZs; ALB health checks | Single instance; automatic replacement in minutes; public menus survive via `stale-if-error` | Single point of failure including data |
| Scaling | Change task count/size | Resize instance (short restart) or move to A | Hard |
| Security surface | Smallest (no SSH, no host) | Host hardening needed (no SSH; SSM Session Manager only) | Largest |
| Backups/PITR | RDS | RDS | Manual |
| Operational skill needed | ECS, ALB, task roles | Linux host basics, Docker, SSM | Plus PostgreSQL administration |
| Migration path | — | Same container image runs on Fargate later: change IaC, not code | Needs data migration to RDS |

## 5. Recommendation (not approved)

1. **Pilot: Option B** (EC2 Graviton, Auto Scaling group of 1, containers, RDS PostgreSQL single-AZ with PITR), with the same container image and IaC structure so moving to Option A later is a configuration change. It meets the confirmed requirements (PITR, restore drills, HTTPS everywhere, least privilege, logs in `ap-south-1`) for about 40–50 USD/month less than Option A.
2. **Database:** RDS single-AZ. Start production at db.t4g.small for headroom (db.t4g.micro is viable; watch CPU credits). Multi-AZ before scaling beyond the pilot.
3. **Move to Option A when any of these is true:** more than one engineer deploys regularly; dashboard downtime of a few minutes during an instance replacement becomes unacceptable; sustained CPU above ~60% on t4g.medium; or roughly 30–50+ restaurants.
4. **Choose Option A now instead if** you prefer to never manage an operating system and accept ≈ 40–50 USD/month more.

## 6. Terraform evaluation

| Criterion | Terraform / OpenTofu | AWS CDK (TypeScript) |
|---|---|---|
| Fit | Declarative, widely known, covers AWS and non-AWS providers (GitHub, optionally Sentry) | AWS-only; TypeScript matches the frontend stack |
| State | S3 backend with native lock file (supported in recent Terraform versions) | No separate state (CloudFormation) |
| Review | `plan` output in pull requests | `cdk diff` in pull requests |
| Licensing | Terraform: Business Source License (fine for internal use); OpenTofu: open-source fork | Apache 2.0 |
| Recommendation | **Terraform or OpenTofu**, one state per environment, plan on every infrastructure pull request, apply only from CI with approval | Viable alternative if you prefer TypeScript |

## 7. GitHub Actions evaluation

- **Authentication:** OpenID Connect to an AWS IAM role per environment; no long-lived AWS keys in GitHub.
- **Pipelines:** pull request → lint, unit and integration tests (Postgres service container), OpenAPI and event-registry checks, Lighthouse CI on the public menu, Terraform plan. Merge to main → build the image once, push to ECR, deploy to staging, run smoke tests. Production → same image, manual approval through a protected GitHub environment, migrations as a separate step, `release.deployed` event.
- **Cost:** GitHub's private-repository plans include a monthly allowance of Linux minutes; heavy CI can exceed it. Estimate ≈ 1,500–2,500 minutes/month during active development. Check the current allowance and per-minute price for the account's plan before relying on it. Keep builds cached and run Lighthouse only when public-menu code changes.
- **Recommendation:** GitHub Actions; the repository is already on GitHub (D-68).

## 8. Decision checklist for D-24

1. Option A or B (or other) for production.
2. Staging approach (always on vs. stopped when idle; database in a container vs. RDS).
3. RDS instance class for production.
4. Use AWS WAF now, or rely on in-app rate limiting plus CloudFront until needed.
5. Terraform or OpenTofu (or CDK).
6. Confirm the prices above in the AWS Pricing Calculator.

## Sources checked (2026-12-10)

- EC2 t4g.small / t4g.medium Mumbai on-demand rates: [aws-pricing.com t4g.small](https://aws-pricing.com/t4g.small.html), [aws-pricing.com t4g.medium](https://aws-pricing.com/t4g.medium.html), [cloudchipr t4g.small](https://instances.cloudchipr.com/aws/ec2/t4g.small)
- RDS db.t4g.small / micro Mumbai: [sparecores db.t4g.small](https://sparecores.com/database/aws/db.t4g.small), [bytebase db.t4g.micro](https://www.bytebase.com/dbcost/rds/instance/db.t4g.micro/), [AWS RDS for PostgreSQL pricing](https://aws.amazon.com/rds/postgresql/pricing/)
- NAT gateway (archived Mumbai rate; current rate unverified): [AWS VPC pricing](https://aws.amazon.com/vpc/pricing/), [NAT gateway pricing docs](https://docs.aws.amazon.com/vpc/latest/userguide/nat-gateway-pricing.html)
- Fargate (Mumbai rate **not** confirmed by search; estimates are approximate): [AWS Fargate pricing](https://aws.amazon.com/fargate/pricing/)
