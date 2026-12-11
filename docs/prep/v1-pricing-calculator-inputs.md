# V1 — AWS Pricing Calculator inputs (preparation draft)

**Status: DRAFT for founder review.** Prepared 2026-12-10 as preparation work authorized with T2; revised 2026-12-11 (R8: double counting removed, ECS and Secrets Manager rows; R9: CloudTrail data events decided; R10: temporary replacement capacity as its own lines P1b and S1b; R12: disk-usage metric and alarm for the image cache, so 31 custom metrics and 23 alarms in production, 11 metrics and 6 alarms in staging). **Awaiting the founder's review and explicit acceptance;** T3 stays blocked until then (D-24a). **V1 is not completed, and stays incomplete until the actual AWS Pricing Calculator estimate, its exports and the §7 comparison exist:** no figure here has been entered into or checked against the AWS Pricing Calculator, no AWS account was used, no resources were created and no costs were incurred. Quantities are planning assumptions taken from docs 09 and 10; they are not decisions. Unit prices are deliberately **not** stated: the calculator supplies them.

**Purpose:** give the person running V1 every input needed to build one AWS Pricing Calculator estimate for the confirmed infrastructure (D-24, D-24a, D-24b, D-80, D-27), so the result can be compared with the doc 10 §0 estimate (production ≈ 79–103 USD/month, revised in R8; staging ≈ 15–30 USD/month).

---

## 1. How to run V1

1. Open the AWS Pricing Calculator (`calculator.aws`), create an estimate named `Menuly V1 — <date>`.
2. Create three groups: **Production**, **Staging**, **Account-level**.
3. For every service, set **Region: Asia Pacific (Mumbai) `ap-south-1`** unless the row says otherwise (CloudFront and Route 53 are global; ACM certificates for CloudFront live in `us-east-1` and are free).
4. Pricing model: **On-Demand** everywhere. Do not apply Savings Plans or Reserved Instances in the baseline (§5 prices them as an option).
5. Hours per month: **730** for always-on resources.
6. Enter the **Expected** column first; then save copies of the estimate for **Low** and **High** (§4).
7. Record free-tier effects separately (§6): the calculator may not apply them, and they may not apply to this account.
8. Export the estimate (shareable link + CSV/PDF) and attach it to the D-24 decision record as V1 evidence, with the date and the person who ran it.
9. Fill in §7 (comparison) and return the sheet for founder review. V1 passes only when the founder accepts the verified figures (D-24a).

Exclusions from the AWS total (record separately): GST on the AWS invoice (check the billing entity and GST treatment on the account), domain registration for `menuly.co.in`, Google Workspace (D-48), GitHub, Sentry (free plan only, D-26).

---

## 2. Production group

| # | Calculator service | Field | Expected input | Source / note |
|---|---|---|---|---|
| P1 | Amazon EC2 | Instance type | `t4g.small` (Linux, shared tenancy) | D-24 |
| | | Quantity / usage | 1 instance, 730 h/month (100%) | Auto Scaling group of one (no extra charge); temporary second instance in P1b |
| | | Pricing strategy | On-Demand | |
| | | CPU credits (T4g unlimited mode) | 0 surplus vCPU-hours (Low/Expected); 100 vCPU-hours (High) | Doc 10 §6.4: credit mode decided in T3; High covers sustained photo batches |
| | | EBS root volume | gp3, 30 GB, baseline IOPS/throughput (3,000 / 125 MB/s) | ECS-optimized AMI default root volume (D-81); no snapshots (D-79) |
| | | Data transfer out to internet | 1 GB/month | Origin → CloudFront is not internet egress; this covers OS/package traffic replies |
| P1b | Amazon EC2 (temporary replacement capacity) | `t4g.small` On-Demand, separate line | **Low 0.5 h, Expected 1 h, High 4 h per month** | D-82 as amended (R9); design §3.5, §3.8. Basis: about 2 planned replacements a month (new ECS-optimized AMIs and reboot-requiring patches), 15–30 min each with the second instance running; High adds rolled-back runs, reconcile runs and a slow readiness wait (up to 10 min each) |
| | | EBS gp3 for the same hours | 30 GB × the same hours (≈ 0.04 GB-month Expected; enter as GB-month) | Root volume of the temporary instance; deleted on termination |
| | | Public IPv4 for the same hours | 2 addresses × the same hours | The new instance's auto-assigned address while it boots, and the old instance's new auto-assigned address between the cutover and its termination |
| | | Probe | Outside AWS (GitHub-hosted runner, about 30 runner-minutes per run) | GitHub cost, not in the AWS total |
| P2 | Amazon VPC | Public IPv4 addresses (in use) | 1 address × 730 h | Elastic IP for the direct origin (D-24); no NAT gateway. Temporary addresses during replacements are in P1b |
| | | NAT gateway / interface endpoints | **0** | Doc 10 §3: public app subnet, S3 gateway endpoint (free) |
| P3 | Amazon RDS for PostgreSQL | Instance | `db.t4g.small`, Single-AZ, On-Demand, 730 h | D-24b, D-27 |
| | | Engine version | PostgreSQL 17 (keep in standard support; Extended Support is charged) | Matches local/CI image `postgres:17.12` |
| | | Storage | gp3, 20 GB | Doc 10 §3 |
| | | Backup storage beyond the free allowance | 0 GB (Expected); 20 GB (High) | PITR 14 days (D-27); pre-migration manual snapshots |
| | | CPU credits (T4g) | 0 (Expected); 20 vCPU-hours (High) | |
| | | Performance Insights / Enhanced Monitoring | Off / default free retention | Not required by doc 09 |
| P4 | Amazon CloudFront | Distributions | 4 (apex, `app.`, `admin.`, wildcard menus); no per-distribution charge | Doc 03 §4 |
| | | Data transfer out — region India | 50 GB/month | Doc 10 §1: 30–50 GB |
| | | HTTPS requests — India | 2.5 million/month | See §3 derivation |
| | | Origin shield | Off | |
| | | Invalidation paths | 50/month (within the free monthly allowance) | Targeted purge only (D-46) |
| | | CloudFront Functions invocations | 2.5 million/month (upper bound: every request) | Wildcard: retired-slug 301 and host/slug check; menu, QR and dashboard API behaviours: viewer host header (origin-resilience design §5.4) |
| | | CloudFront KeyValueStore reads | 2.5 million/month; 1 store, < 1 MB | Same function |
| | | Real-time logs | Off | Standard logs to S3 only (doc 09) |
| P5 | Amazon S3 Standard | Storage | 60 GB-month | All S3 storage of the environment; breakdown in §2b (counted once) |
| | | PUT/COPY/POST/LIST requests | 120,000/month | Uploads, renditions, publish copies, log delivery, ~20,000 fallback-copy writes (D-86) |
| | | GET/SELECT requests | 320,000/month | CloudFront cache misses for images and bundles, ~20,000 `HeadObject` before fallback writes, nightly log reads |
| | | Data transfer to CloudFront | 0 (no charge) | |
| | | Versioning | On for the private bucket (included in storage figure) | Doc 03 §8 |
| P6 | Amazon Route 53 | Hosted zones | 1 (`menuly.co.in`) | P8 |
| | | Standard queries | 3 million/month | Alias queries to CloudFront are free; still enter the total |
| | | Health checks | 0 | |
| P7 | Amazon SES | Outbound emails | 3,000/month | Invitations, resets, review notifications (D-35), trial reminders (D-04) |
| | | Attachments | 0 | |
| | | Dedicated IPs | 0 | |
| P8 | AWS KMS | Customer managed keys | 1 | TOTP secret encryption, SSM `SecureString` (D-24b), origin certificate secret (D-24c) |
| | | Requests | 50,000/month | |
| P9 | AWS Systems Manager | Parameter Store | Standard parameters, standard throughput only (the origin certificate is in Secrets Manager, P16) | D-24b, D-24c |
| | | Run Command (custom documents `Menuly-PullImage`, `Menuly-ReadinessCheck`), Session Manager, Patch Manager | No charge for EC2 | D-75a, D-76 |
| P10 | Amazon ECR | Storage | 3 GB-month (last 20 releases) | D-75; basic scanning (D-76) |
| | | Data transfer | 0 (same-region pull) | |
| P11 | Amazon CloudWatch | Logs ingested | 3 GB/month | Doc 09 §10 (1–3 GB) |
| | | Logs stored | 18 GB-month (180-day retention) | D-49 working value; an upper bound if stored size is billed compressed (check in the calculator) |
| | | Custom metrics | 31 | Doc 09 §10 (30) plus the disk-usage metric for the image cache (design §3.3) |
| | | Standard alarms | 23 | Includes the two interrupted-replacement alarms (design §3.8.4) and the disk-usage alarm (design §3.3) |
| | | Auto Scaling group metrics | Enabled on the production and staging groups (1-minute) | Drive the interrupted-replacement alarms; record any charge the calculator shows (expected none) |
| | | Dashboards | 1 | |
| | | Synthetics canary runs | 8,640/month (one canary every 5 min) | Doc 09 §10 |
| P12 | AWS CloudTrail | Management events | First trail (no charge) | D-70; trail files stored in the logs bucket are in P5 |
| P12b | AWS CloudTrail | S3 data events | **Included in the baseline.** Read-only `GetObject` on `cloudfront/` and `origin/` of the production and staging logs buckets only: Expected 50,000/month, High 500,000/month. No data events on any other bucket or prefix | **D-89, Confirmed (R9)**. Volume is mainly the nightly `analytics.cdn_rollup` reads (3 days of log files per night) |
| P13 | Amazon SNS | Email notifications | 500/month | Alarm emails |
| P14 | Amazon EventBridge Scheduler | Invocations | < 1,000/month | Scheduled jobs that need AWS triggers, if any |
| P15 | Amazon ECS (EC2 launch type) | Cluster, services, tasks | **No charge** for the EC2 launch type (AWS ECS pricing page, checked 2026-12-10); cost is the instance in P1. Keep Container Insights off; no Fargate, no ECS Managed Instances, no load balancer | D-81, D-75a: founder condition that ECS costs no more than plain EC2 (R7) |
| P16 | AWS Secrets Manager | Secrets / API calls | 1 secret; ~5,000 API calls/month (API reads every few hours plus restarts) | D-24c, confirmed R7 (origin certificate and key); `origin-resilience-design.md` §2 |
| P17 | AWS Lambda | Requests / duration | ~10 invocations/month, 512 MB, < 60 s each (certificate renewal) | D-24c (renewal function); expected within the free allowance (verify) |
| P18 | Amazon S3 (fallback copy and error pages) | — | **No separate entry:** storage, PUTs and HEADs are in P5 | D-85, D-86 |
| P19 | Amazon CloudFront (origin groups, custom error responses) | — | No separate charge expected (verify); failover requests count as normal requests in P4 | D-85, D-86 (R6) |

## 2a. Staging group (D-24b: same shape as production, **stopped when idle**)

| # | Calculator service | Field | Expected input | Note |
|---|---|---|---|---|
| S1 | Amazon EC2 | `t4g.small`, On-Demand | **120 h/month** (Low 60 h, High 250 h) | Stopped outside test sessions |
| | | EBS gp3 | 30 GB (billed while stopped) | ECS-optimized AMI default root volume |
| S1b | Amazon EC2 (temporary replacement capacity) | `t4g.small`, 30 GB gp3, 2 public IPv4 addresses | **Expected 2 h/month** (Low 1 h, High 6 h) | Rehearsals on staging, including forced failures and interrupted-run reconciles (V4); staging rehearses every new AMI before production |
| S2 | Amazon VPC | Public IPv4 | 1 address × **730 h** | An allocated Elastic IP is billed while the instance is stopped |
| S3 | Amazon RDS for PostgreSQL | `db.t4g.small`, Single-AZ | **120 h/month** (Low 60, High 250) | RDS restarts automatically after 7 days stopped; the schedule re-stops it |
| | | Storage gp3 | 20 GB (billed while stopped) | |
| | | Backup storage | 0 GB beyond free allowance | |
| S4 | Amazon CloudFront | Data transfer / requests | 1 GB, 50,000 requests | Staging distributions (`*.staging`, `app.staging`, `admin.staging`, `staging.`) |
| S5 | Amazon S3 | Storage / requests | 5 GB-month; 10,000 PUT; 20,000 GET | |
| S6 | Amazon CloudWatch | Logs / metrics / alarms | 0.5 GB; 11 metrics; 6 alarms | No canary on staging |
| S7 | AWS KMS | Keys | 1 (separate staging key, D-80) | |
| S8 | Amazon SES | Emails | 200/month | |
| S9 | AWS Secrets Manager / Lambda | 1 secret; ~10 renewals/month | D-24c (separate staging secret and key, D-80) | |

## 2b. Where each storage and logging cost is counted (no double counting)

| Cost | Counted in | Not counted again in |
|---|---|---|
| Photos (originals, masters, renditions) and published renditions | P5 | — |
| Web bundles, error pages, menu and QR fallback copy | P5 | P18 (no separate entry) |
| CloudFront and origin access logs in S3 (180 days) | P5 storage; delivery PUTs in P5 | P11 (CloudWatch Logs is a different store) |
| CloudTrail log files in S3 (1 year) | P5 storage | P12 / P12b (events only) |
| Monthly portable exports in S3 | P5 | P3 |
| Pre-migration manual RDS snapshots | P3 backup storage | P5 |
| Application, RDS and Session Manager logs | P11 | P5 |
| Database rows for events and ops tables | P3 storage (20 GB) | Doc 09 §10 (now 0 extra) |

P5 60 GB-month (Expected) = photos 20–30 GB + noncurrent versions ≈ 5 GB + web bundles, error pages and fallback copy < 1 GB + CDN and origin logs 6–12 GB (1–2 GB/month kept 6 months) + CloudTrail files < 1 GB + exports 3–10 GB ≈ 35–59 GB, rounded up.

In doc 10 §2 (corrected in R8) CloudTrail and log storage appear only in the observability line; before R8 they were also listed on their own rows.

## 2c. Account-level group

| # | Service | Input | Note |
|---|---|---|---|
| A1 | AWS Budgets | 2 budgets (production, staging), no budget actions | D-78; check whether budgets carry a charge |
| A2 | IAM Identity Center, IAM, GitHub OIDC | No charge | D-74 |
| A3 | AWS WAF, GuardDuty, Inspector, Config, Cost Anomaly Detection | **Not included** (deferred, D-24, D-76) | Priced only as toggles (§5) |

---

## 3. How the request volumes were derived (for review)

| Quantity | Derivation | Value |
|---|---|---|
| Menu page loads | 10 restaurants × ~300 loads/day × 30 days (doc 10 §1) | 90,000/month |
| CloudFront requests per menu load | HTML + JS/CSS bundles + snapshot JSON + ~15–20 images | ~25 |
| Public menu requests | 90,000 × 25 | ~2.25 million |
| Dashboard API requests | 10 restaurants × a few hundred/day × 30 | ~100,000 |
| QR redirects (`/q/*`, never cached) | ≈ QR opens, a subset of menu loads | < 90,000 |
| **Expected HTTPS requests** | rounded up | **2.5 million/month** |

---

## 4. Scenarios to save as separate copies

| Input | Low | Expected | High |
|---|---|---|---|
| Pilot restaurants | 5 | 10 | 10 (busy) |
| CloudFront data transfer out | 20 GB | 50 GB | 150 GB |
| CloudFront requests / Function invocations | 1.2 M | 2.5 M | 8 M |
| S3 storage | 35 GB | 60 GB | 120 GB |
| CloudWatch logs ingested | 1 GB | 3 GB | 10 GB |
| EC2 surplus CPU credits | 0 | 0 | 100 vCPU-h |
| RDS backup storage beyond free | 0 | 0 | 20 GB |
| Staging hours (EC2 and RDS) | 60 h | 120 h | 250 h |
| Temporary replacement capacity (P1b production / S1b staging) | 0.5 h / 1 h | 1 h / 2 h | 4 h / 6 h |

---

## 5. Toggles to price separately (not in the baseline; for information only)

| Toggle | Inputs | Why it might be needed |
|---|---|---|
| RDS Multi-AZ | Same instance, Multi-AZ deployment | D-27: revisited after the pilot |
| AWS WAF | 1 web ACL, ~5 rules (managed + rate-based), requests as P4 | Deferred during the pilot (D-24) |
| Application Load Balancer | 1 ALB, 730 h, low LCU | Fallback only if V4 shows the direct origin cannot be made stable |
| EC2 `t4g.medium` | Replace P1 instance type | Fallback only if V3 shows `t4g.small` is too small |
| Compute Savings Plan / RDS reserved instance (1 year, no upfront) | P1 and P3 | Possible saving after the pilot; not a pilot decision |
| CloudFront flat-rate pricing plan | Compare the plan price with P4 (+ any bundled services) | AWS offers flat-rate CloudFront plans; check whether one is cheaper for this traffic. Comparison only; no change to D-24 |

---

## 6. Free tiers and credits to record separately (verify; do not assume)

| Item | What to check |
|---|---|
| CloudFront always-free allowance | Whether a monthly data-transfer, request and CloudFront Functions allowance applies to this account; if so, P4 may be near zero at pilot volumes |
| S3, CloudWatch, KMS, SES, EventBridge free allowances | Whether each applies to this account and region |
| New-account credits or free plan | Whether the account has credits; record them but **exclude** them from the comparison, because they expire |
| Data transfer out to internet | Monthly free allowance across services |

---

## 7. Result sheet (to fill in after running the calculator)

| Group | Doc 10 estimate (USD/month) | Calculator Low | Calculator Expected | Calculator High | Notes |
|---|---|---|---|---|---|
| Production | ≈ 79–103 (≈ 82–102 before R8) | | | | |
| Staging (stopped when idle) | ≈ 15–30 | | | | |
| Account-level | ≈ 0 | | | | |
| **Total** | **≈ 94–133** | | | | |
| Of which CloudTrail S3 data events (P12b, D-89) | — | | | | Shown for information; included in the total |
| Free tier effect (§6) | — | | | | |

| Evidence | Value |
|---|---|
| Calculator shareable link | |
| Export file (CSV/PDF) stored at | |
| Date run | |
| Run by | |
| Differences > 20% from doc 10, with cause | |
| Founder decision on the result | |

The 20% line above is only a prompt for explanation, not an acceptance rule; the acceptance threshold is the founder's decision.
