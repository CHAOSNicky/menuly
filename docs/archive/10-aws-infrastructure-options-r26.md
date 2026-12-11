# 10 — AWS Infrastructure Options (Cost-Optimised Comparison)

> **Archived (R27, 2026-12-11).** This is the AWS infrastructure document as it stood after R26. It is **superseded by D-95** (lean phase-1 infrastructure below ₹4,000/month) and kept only as history. The current document is [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md); the decision record is [`../07-decision-register.md`](../07-decision-register.md). Relative links below point to their original locations and may no longer resolve.

**Status:** Updated 2026-12-11 after the founder's rounds R5–R8, and for the phase-1 cost reductions (R19, D-91: RDS `db.t4g.micro`, reduced observability, staging Elastic IP only while running; §0, §5 note). Revised again for the ₹6,000/month cost target (R22, D-92: Savings Plan and RDS reservation at launch, Lambda uptime check, page-weight budget, staging on demand; §0). **Confirmed:** the D-24 direction (§0), the gate sequence (D-24a), the infrastructure details (D-24b, origin certificate storage amended by D-24c), environment separation in one account (D-80), ECS on EC2 (D-81) with ECS service-update deploys (D-75a), and real S3 in AWS with SeaweedFS only locally (D-88). Cost verification and technical validation (gates V1–V7) are **mandatory**: V1 **passed** (R20), V2–V7 **not completed**. D-92 was decided under the founder's R22 delegation and **confirmed by the founder in R25**. The decisions are **not** permission to provision infrastructure; **T3 (staging) was authorized separately on 2026-12-11 (R23)**, was paused for the documentation review (R24) and resumed (R26), and waits for T1 (AWS account, domain); production stays unauthorized. §1–§10 keep the original comparison as history; §11–§13 record the confirmed operational decisions, environment separation and residual risks.
**Region:** AWS Mumbai `ap-south-1` (confirmed, D-59).

## 0. Confirmed direction (D-24) and current estimate

**Confirmed direction (R2):** AWS Mumbai; EC2 `t4g.small` initially, single-AZ, CloudFront → instance as a direct origin (no ALB initially); public application subnet with an Elastic IP; RDS PostgreSQL Single-AZ in a private database subnet; CloudFront in front of the application; private S3 buckets; OpenTofu; GitHub Actions with OIDC; AWS WAF deferred during the pilot; staging and production resources separated in one AWS account (D-80, confirmed R5, §12).

**Mandatory gates (confirmed; V1 passed in R20, the others not completed):** V1 Pricing Calculator verification · V2 technical validation (§6) · V3 application and image-processing benchmark · V4 EC2 replacement and recovery (incl. Elastic IP reassociation and origin HTTPS certificate handling) · V5 database recovery with measured RPO/RTO · V6 application rollback · V7 documented residual risks (§13). **Sequence (D-24a, confirmed R5):** V1 and a desk review of §6 before staging is built (T3); V2–V6 executed on staging during T3–T14; production only after all seven gates pass with evidence.

**Production estimate for the confirmed direction (revised for the ₹6,000/month cost target, D-92, R22; based on the R22 calculator run):**

| Line item | Estimate (USD/month) |
|---|---|
| EC2 `t4g.small` running API + worker, 1-year EC2 Instance Savings Plan, no upfront (0.0071/h; On-Demand 0.0112/h) | ≈ 5.2 |
| gp3 root volume 30 GB (ECS-optimized AMI default) | ≈ 2.7 |
| 1 Elastic IP | ≈ 3.65 |
| RDS PostgreSQL Single-AZ **`db.t4g.micro`** (D-91), 1-year reservation, no upfront (0.0165/h; On-Demand 0.021/h) + 20 GB gp3, 14-day PITR (D-27) | ≈ 14.7 |
| Common components (§2), WAF deferred: CloudFront ≈ 7.2 (36 GB with the D-92 page-weight budget), S3 ≈ 2.3, observability ≈ 6.4 (doc 09 §10), KMS, Route 53, SES, Secrets Manager, ECR (10 releases) | ≈ 19 |
| **Production total** | **≈ 45** (≈ 55–73 after D-91; ≈ 79–103 before it) |
| **Staging, on demand, 60 h/month (D-92)** | **≈ 5.5** |
| **Account total, Expected** | **≈ 50 USD before GST ≈ ₹5,900 with 18 % GST at ₹100/USD: below the ₹6,000 target (D-92)** |

The Savings Plan and the reservation are bought at production launch (T15), after V3 confirms the sizes; a production month without them costs about 6.3 USD more. **V1 calculator figures:** [`prep/v1-calculator-results.md`](prep/v1-calculator-results.md) (R22 run for the D-92 configuration; V1 passed in R20 on the R19 figures, Expected 73.50; the R18 run, Expected 120.35, led to D-91).

The total was ≈ 82–102 before R8; §2 now counts CloudTrail, S3 log storage and database event storage once (they were also in the observability line) and adds the Secrets Manager secret (D-24c).

Burstable CPU: image processing on `t4g.small` (2 vCPU burstable, 2 GiB) may exhaust CPU credits or memory; V3 decides whether the size holds. Staging is extra (§5: same shape; ≈ 15–30 per month when stopped when idle, about 11–22 after D-91, **about 5.5 created on demand for 60 h a month, D-92**). Database sizing on `db.t4g.micro` (1 GiB): V3 also checks memory, connection count and CPU credits; the upgrade path is an instance-class change to `db.t4g.small`.

**Infrastructure details (D-24b, confirmed R5; amended by D-91 and D-92):** staging has the same shape as production and is **created on demand and destroyed when idle** (D-92, R22; it was stopped when idle, and RDS restarted automatically after 7 days stopped); production RDS class **`db.t4g.micro`** (D-91; was `db.t4g.small`); application secrets in **SSM Parameter Store** (`SecureString`, KMS); origin HTTPS certificate from **Let's Encrypt by DNS-01 validation through Route 53** on an origin hostname, stored so a replacement instance reuses it instead of re-issuing, with renewal monitored; **storage amended by D-24c (R7): Secrets Manager**, readable only by the API task role. V4 validates certificate reuse and renewal.

---

**All costs in this document are estimates.** They stay estimates until each line is verified in the AWS Pricing Calculator for `ap-south-1`. A few unit prices were checked against third-party price trackers on 2026-12-10 (marked ✔, sources at the end). The others (marked ≈) come from general AWS pricing knowledge and may differ in `ap-south-1` today. All figures are USD per month, on-demand, excluding GST. Approving the documents (P1) does not approve any figure here (doc 12 §1.1).

---

## 1. Workload assumptions (pilot, 5–10 restaurants)

| Item | Assumption |
|---|---|
| Public menu traffic | ~300 menu loads per restaurant per day, mostly served from CloudFront cache |
| Dashboard traffic | A few hundred API requests per restaurant per day |
| API | Go binary; ~0.25 vCPU / 512 MB is ample per instance |
| Worker | Image validation and renditions with libvips (HEIC up to 50 MP); ~0.5 vCPU / 1–2 GB |
| Database | < 2 GB data; low connection count; point-in-time recovery required (D-70) |
| Storage | ~20–30 GB of photos (originals, masters, renditions) |
| CDN egress | ~30–50 GB/month to India; 36 GB Expected with the D-92 page-weight budget |

## 2. Components common to every option (estimates)

| Component | Choice | Estimate |
|---|---|---|
| CloudFront (4 distributions: apex, app, admin, wildcard menus) | Required | ≈ 4–8 |
| S3 (private, published images, web bundles, menu fallback copy); log storage is in the observability line | Required | ≈ 1–3 |
| Route 53 hosted zone + queries | Required | ≈ 1 |
| ACM certificates (CloudFront; ALB if used) | Required | 0 |
| Amazon SES | Required | ≈ 0–1 |
| Secrets: SSM Parameter Store standard (`SecureString`) | Confirmed (D-24b) | 0 (KMS requests negligible) |
| Origin certificate secret (Secrets Manager, 1 secret) + renewal function (Lambda) | Confirmed (D-24c) | ≈ 0.5–1 |
| KMS customer key (TOTP secrets, SSM `SecureString`, the origin secret) | Recommended | ≈ 1 |
| ECR | Required | ≈ 0.5 |
| Observability (doc 09 §10): CloudWatch, uptime check (D-92; was a canary), CloudTrail, CDN/origin log storage in S3, monthly exports | Required (D-70) | ≈ 24–35 before D-91; ≈ 6–7 after D-92 |
| AWS WAF (managed rules + rate-based rule) | Optional (in-app rate limiting required either way) | ≈ 8–12 if used |
| **Common subtotal** | | **≈ 32–51** (≈ 40–63 with WAF). The history tables in §4 used the earlier ≈ 35–50, which counted CloudTrail and log storage twice |

## 3. Shared networking assumptions (identical for Options A and B)

To compare like with like, both options use the same network design:

| Assumption | Value for both options |
|---|---|
| VPC | One VPC, two Availability Zones, public and private subnets |
| Application compute | Public subnets with public IPv4 addresses; inbound restricted by security groups; **no NAT gateway** (a NAT gateway would add ≈ 40+/month to either option) |
| Database | RDS PostgreSQL in private subnets; reachable only from the application security group |
| S3 access | S3 gateway VPC endpoint (no charge) |
| ECR, SSM, CloudWatch, SES access | Over the internet gateway from public subnets (no interface endpoints) |
| Origin access | Only CloudFront can reach the origin: CloudFront origin-facing managed prefix list in the security group + a secret origin header |
| TLS to origin | HTTPS from CloudFront to the origin in every option |
| Database | Same class (db.t4g.small ✔ ≈ 0.042/h) and storage (20 GB gp3) in every basis; Multi-AZ is a separate toggle applied equally |

## 4. Cost comparison on equivalent bases (estimates)

> **History:** §1–§10 are the comparison made while D-24 was open. The confirmed direction corresponds to **B1 (EC2 direct origin)**, now sized on `t4g.small` (§0) instead of `t4g.medium`.

The earlier comparison set Option A (two tasks across AZs behind a load balancer) against Option B (one instance, no load balancer). Those have **different availability**, so the cost gap overstated the difference. Two equivalent bases are shown instead.

### Basis 1 — Single compute instance, single-AZ compute (same availability in A and B)

| Line item | A1: Fargate | B1: EC2 direct origin | B1+LB: EC2 behind ALB |
|---|---|---|---|
| API compute | 1 task, 0.25 vCPU / 0.5 GB ARM ≈ 6–8 | t4g.medium ✔ (≈ 0.0224/h) runs API + worker ≈ 16 | Same as B1 ≈ 16 |
| Worker compute | 1 task, 0.5 vCPU / 2 GB ARM ≈ 16–20 | (included above) | (included) |
| Block storage | — | gp3 20–30 GB ≈ 2–3 | ≈ 2–3 |
| Public IPv4 | 2 task addresses ≈ 7 | 1 Elastic IP ≈ 3.65 | 1 ≈ 3.65 |
| Load balancer | ALB required for a stable origin ≈ 25–32 (incl. its addresses) | None: CloudFront → instance (Elastic IP + origin TLS) | ALB ≈ 25–32 |
| Compute + network subtotal | **≈ 54–67** | **≈ 22–23** | **≈ 47–55** |
| RDS single-AZ (same for all) | ≈ 33–36 | ≈ 33–36 | ≈ 33–36 |
| Common (§2, without WAF) | ≈ 35–50 | ≈ 35–50 | ≈ 35–50 |
| **Production total** | **≈ 122–153** | **≈ 90–109** | **≈ 115–141** |

### Basis 2 — Compute in two Availability Zones (same availability in A and B)

| Line item | A2: Fargate | B2: two EC2 instances |
|---|---|---|
| Compute | 2 API tasks (0.25/0.5 ARM) + 1 worker task (0.5/2 ARM) ≈ 28–35 | 2 × t4g.small ✔ (≈ 0.0112/h each; API on both, worker on one) ≈ 16–17, or 2 × t4g.medium ≈ 33 |
| Block storage | — | 2 × gp3 ≈ 4–6 |
| Public IPv4 | 3 ≈ 11 | 2 ≈ 7 |
| Load balancer | ALB ≈ 25–32 | ALB ≈ 25–32 (required to spread traffic across instances) |
| Compute + network subtotal | **≈ 64–78** | **≈ 52–62** (small) / **≈ 69–78** (medium) |
| RDS single-AZ | ≈ 33–36 | ≈ 33–36 |
| Common (§2, without WAF) | ≈ 35–50 | ≈ 35–50 |
| **Production total** | **≈ 132–164** | **≈ 120–148** (small) / **≈ 137–164** (medium) |

### Toggles applied equally to any basis

| Toggle | Estimated effect |
|---|---|
| RDS Multi-AZ | + ≈ 33–36 (roughly doubles the database line) |
| AWS WAF | + ≈ 8–12 |
| NAT gateway (only if private-subnet compute is required) | + ≈ 40+ |
| Staging always on vs stopped when idle (history; on demand since D-92) | See §5 |

### What the equivalent comparison shows
- At **equal availability**, A and B differ by roughly **0–30 per month** (estimate).
- B1's larger saving (≈ 30–45 per month versus A1) comes from **removing the load balancer**, using CloudFront → instance directly. That saving depends on the B-specific items in the validation checklist (§6) passing: stable origin address after replacement, origin TLS, and origin security.

## 5. Staging (estimates)

| Approach | A | B |
|---|---|---|
| Always on, same shape as production Basis 1 | ≈ 90–120 | ≈ 60–75 |
| Stopped when idle (tasks scaled to zero / instance stopped; RDS stopped up to 7 days at a time) | ≈ 30–60 | ≈ 15–30 |
| Database in a container on the staging compute; temporary RDS restored from a snapshot only for drills | n/a for Fargate without extra storage work | ≈ 10–20 |

## 6. Technical validation checklist (gate V2; also covers V3, V4 and V6) — not completed

Each check needs evidence (log, timing, screenshot) recorded in the D-24 decision record. Desk review: `prep/doc10-s6-desk-review.md` (accepted by the founder as the pre-T3 desk review, 2026-12-11, R17; not validation); founder answers R6 (D-81–D-87) and the designs in `prep/origin-resilience-design.md`, approved by the founder (D-90, R14; not built, checks below not completed). With the EC2 direction confirmed, checks marked **B** apply; checks marked **A** (Fargate) no longer apply and are kept as history. Sequence per D-24a (confirmed): desk review before T3; execution on staging during T3–T14.

### 6.1 EC2 replacement (B)
- [ ] Auto Scaling group (min = max = desired = 1) with health check type EC2 (no load balancer); launch template: ECS-optimized Amazon Linux 2023 arm64 AMI, IMDSv2 required with hop limit 1, user data that joins the ECS cluster. Application health inside the instance is handled by ECS: the API and worker run as ECS tasks (D-81) whose container health check on `/health/live` replaces a hung task (D-84). Design: `prep/origin-resilience-design.md` §3.2.
- [ ] Terminate the instance during working traffic: measure time until a new instance serves healthy requests (target ≤ 10 min under the D-83 conditions: 3 runs, end point `/health/ready` 200 and a dashboard API request through CloudFront 200; pass if the maximum ≤ 10 min).
- [ ] **Readiness gating (D-84):** a launch lifecycle hook holds the new instance in `Pending:Wait`; it receives the Elastic IP and is completed with `CONTINUE` only after `menuly healthcheck ready` passes in its API task; an instance that never becomes ready is completed with `ABANDON` and replaced, with an alarm (design §3.5).
- [ ] The new instance needs no manual steps: it joins the ECS cluster and ECS starts the `api` and `worker` tasks from the services' current task definitions (image pinned by digest, never "latest"). Each task reads its configuration from SSM Parameter Store with its own task role; only the API task reads the origin certificate from Secrets Manager (D-24c). The boot script does not start containers; it only gates readiness and moves the Elastic IP.
- [ ] **Stable origin address after replacement:** after readiness the boot script re-associates the Elastic IP; CloudFront's origin host name resolves to that address, so CloudFront needs no configuration change.
- [ ] **Origin TLS survives replacement (D-24b, D-24c):** the API task (the only reader) reads the Let's Encrypt certificate and key from Secrets Manager at start; the rotation function renews by DNS-01 only when near expiry, so replacements never hit issuance rate limits; renewal tested and alarmed; the instance role and the worker role are denied; CloudFront → origin stays HTTPS.
- [ ] **Planned replacement (D-82 as amended R9; design §3.5):** the `replace-instance` workflow raises the group to max 2 / desired 2, starts a second `api` task on the new instance while the old instance keeps serving, checks readiness, moves the Elastic IP under a probe and passes only if the measured cutover outage is ≤ 30 s; it then drains and terminates the old instance and returns the group to 1/1/1. A readiness failure or a cutover over 30 s moves the Elastic IP back, removes the new instance and marks the run failed. Guarantees (design §3.8): placement only on the new instance, the independent probe's interruption measure, the old instance kept ready and protected, and reconciliation of interrupted runs. Measured 3 times, plus one forced failure and one interrupted run per reconcile row. Instances use only their primary network interface with one private IPv4 address; after each move the old instance's new public address, agent connection, SSM access, ECR pull and log delivery are checked, and the time each took sets the evidence-based polling deadline for step 9b (design §3.8.3, A12).
- [ ] During replacement, public menus keep serving through `stale-if-error` and, for entries no longer cached, the S3 fallback copy through origin failover (D-86); dashboards show the static error page from S3 (D-85), not a hang. Tested with a warm, an expired and an evicted cache entry.
- [ ] (A) Task replacement: stop a task; ALB health checks route around it; a new task starts automatically; time measured.

### 6.2 Stateless application deployment
- [ ] No application state on the instance or task: sessions, jobs, events in PostgreSQL; uploads go directly to S3; configuration from SSM Parameter Store; origin certificate from Secrets Manager.
- [ ] Temporary files only under a size-limited temp directory, cleaned after each job.
- [ ] Killing the instance/task mid-upload and mid-job loses nothing: the upload can be retried; the job is retried by the queue; no duplicate events (F2/F5 checks in doc 09).
- [ ] Overlaps do not conflict: deploys and planned replacements stop the old task before the new one starts (minimum healthy 0 %), but the migration task runs beside the old version (expand/contract) and an old worker may still be finishing a job while the new one starts; jobs are not processed twice; scheduled jobs run once.

### 6.3 Persistent storage
- [ ] No business data on instance disks or container volumes; root volume `DeleteOnTermination` is acceptable.
- [ ] Logs leave the host continuously (CloudWatch); nothing needed for audit is lost if a host disappears.
- [ ] S3 versioning on the private bucket; deletes require the platform-admin role.
- [ ] (B, staging only) if PostgreSQL runs in a container, its data is documented as disposable and never used for drills.

### 6.4 Photo-processing capacity
- [ ] (V3) Benchmark on `t4g.small` (D-24): a 50 MP HEIC and a 12 MP JPEG through validation and all renditions; record time and peak memory.
- [ ] Batch test: 60 photos uploaded together are fully processed within a recorded time (target ≤ 15 min, D-83) without the API slowing (target p95 under 1.5 s during the batch, D-83). Conditions (D-83): photo mix 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC; full and empty CPU credit balance; k6 at 5 requests/s on dashboard reads.
- [ ] ECS task memory hard limits set for API and worker separately (design §3.2: 512 MiB and 1 GiB, tuned here) so an image job cannot starve the API; the migration task (128 MiB) can still be placed.
- [ ] Worker concurrency limit set; oversized images rejected before decode (pixel limit).
- [ ] (B) Burstable CPU credits: credit balance monitored; behaviour under sustained processing understood (unlimited-mode surcharges or throttling) and alarmed.

### 6.5 Origin security
- [ ] Security group admits only the CloudFront origin-facing prefix list (and the ALB, where used); a direct request to the instance/ALB public address from the internet is refused.
- [ ] The origin rejects requests without the secret CloudFront header and requests with unexpected `Host` values (doc 12 G3).
- [ ] No SSH: port 22 closed; administrative access only through SSM Session Manager, logged.
- [ ] IMDSv2 required with hop limit 1; separate ECS task roles for API and worker (D-81), least privilege (API can presign only to `quarantine/`); a container cannot obtain the instance role's credentials.
- [ ] OS patching automated (B): Patch Manager baseline and schedule outside support hours for patches that need no reboot; patches that need a reboot are applied as a newer ECS-optimized AMI through a planned replacement, because an in-place reboot would exceed the 30 s limit (D-82).

### 6.6 Database availability
- [ ] RDS in private subnets; encryption at rest; automated backups and PITR enabled.
- [ ] Maintenance and backup windows set outside support hours (Mon–Sat 9 AM–9 PM IST).
- [ ] Reboot the database: measure application recovery time; connections retry with backoff; no data loss; job queue resumes.
- [ ] Point-in-time restore drill measures **actual RPO and RTO** (doc 12 G6).
- [ ] Storage autoscaling or free-storage alarm; connection count alarm.
- [ ] Restore results checked against D-27 (confirmed): RPO ≤ 15 min, RTO ≤ 4 h; Multi-AZ revisited after the pilot.

### 6.7 Deployment rollback
- [ ] Images tagged by git SHA and referenced by digest; the last N releases retained in ECR.
- [ ] Deploys run as an ECS service update to a digest-pinned task definition (D-75a), no SSH, with manual approval for production (D-75); ECS adds no cost compared with plain EC2 (cost condition, D-75a). Sequence (design §3.3): pre-pull, migration task, `api` update, readiness check through a restricted SSM document, then `worker`. With one instance and no ALB the old task stops before the new one starts: this brief dashboard outage is accepted if it measures ≤ 30 s; otherwise the local switch in design §3.7 is built (D-82). The outage is measured by an independent probe through CloudFront and includes old-task shutdown (expected ≤ 2 s, application deadline 10 s; `stopTimeout` 30 s is only the kill ceiling), ECS stop-to-start, startup, readiness and CloudFront reconnection (design §3.9; approved test requirements under D-90: 3 staging runs under k6 load, each ≤ 30 s; not yet run). Measured interruption is the completion time of the first stable new-task response minus the send time of the last old-task success (design §3.8.2); the old task must exit within the 10 s deadline that T4 implements (the T2 skeleton waits 20 s).
- [ ] Image cache: with `prefer-cached` the agent's image cleanup is off; disk usage alarmed and `Menuly-PruneImages` keeps the running and rollback images; a new instance pulls from ECR (design §3.3). Public menus are covered by `stale-if-error` and the fallback copy (D-86) either way.
- [ ] Automatic rollback: the ECS deployment circuit breaker (with rollback) handles tasks that fail to start or fail liveness; the workflow rolls back when readiness or the smoke test fails (design §3.4).
- [ ] Database migrations run as a separate, controlled migration job before the new version starts (D-75).
- [ ] Database migrations are expand/contract, so the previous application version runs against the new schema.
- [ ] Manual rollback drill: from the decision to the previous version serving traffic, timed (target ≤ 15 min, doc 08 drill 5).
- [ ] Instance and task replacement always use the approved release: the ECS service's current task definition revision (digest-pinned), never "latest"; there is no separate release-digest parameter in SSM.

## 7. Recommendation made while D-24 was open (history; superseded by the D-24 direction)

1. If the founder accepts **single-AZ compute** for the pilot: **B1 (EC2 direct origin)**, provided every B-specific check in §6 passes. Estimated saving versus A1: ≈ 30–45 per month.
2. If the founder wants **compute in two AZs** (Basis 2), or prefers never to manage an operating system: **A2 (Fargate)**. Estimated extra cost versus B2: ≈ 0–15 per month, with no host patching.
3. Database in both cases: RDS PostgreSQL single-AZ with PITR (Multi-AZ per D-27).
4. Whichever is chosen, keep one container image and the same IaC structure so a later move is a configuration change.
5. Verify every figure in the AWS Pricing Calculator for `ap-south-1` before deciding.

## 8. Infrastructure-as-code evaluation (history; **OpenTofu** confirmed, D-24)

| Criterion | Terraform / OpenTofu | AWS CDK (TypeScript) |
|---|---|---|
| Fit | Declarative, widely known, covers AWS and non-AWS providers | AWS-only; TypeScript matches the frontend stack |
| State | S3 backend with native lock file (recent Terraform versions) | No separate state (CloudFormation) |
| Review | `plan` output in pull requests | `cdk diff` in pull requests |
| Licensing | Terraform: Business Source License (fine for internal use); OpenTofu: open source | Apache 2.0 |
| Recommendation (not approved) | **Terraform or OpenTofu**, one state per environment, plan on every infrastructure pull request, apply only from CI with approval | Viable alternative |

## 9. GitHub Actions evaluation

- **Authentication:** OpenID Connect to an AWS IAM role per environment; no long-lived AWS keys in GitHub.
- **Pipelines:** pull request → lint, unit and integration tests, OpenAPI and event-registry checks, Lighthouse CI (public-menu changes only), OpenTofu plan, Dependabot updates (D-76). Merge to `main` → build once, push to ECR (image scanning on, referenced by immutable digest), deploy to staging by ECS service update (D-75a; design §3.3), staging smoke tests; Playwright critical journeys and k6 load/stress tests on staging (D-75, D-77). Production → same image, manual approval through a protected environment, migrations as a one-off ECS task before the service update, readiness check, `release.deployed` event.
- **Cost (estimate):** ≈ 1,500–2,500 CI minutes/month during active development; check the account plan's included minutes and per-minute price.
- GitHub Actions with OIDC and separate staging and production roles: **confirmed** (D-24, D-74).

## 10. Decision checklist for D-24 (status 2026-12-10)

Resolved by the D-24 direction: items 1, 2, 5 (WAF deferred) and 6 (OpenTofu, GitHub Actions). Resolved in R5: item 3 (stopped when idle, D-24b) and item 4 (`db.t4g.small`, D-24b; Multi-AZ after the pilot, D-27). Gates not completed: item 7 (V1) and item 8 (V2). Original list:

1. Availability basis: single-AZ compute (Basis 1) or two-AZ compute (Basis 2).
2. Option A or B on that basis.
3. Staging approach (§5).
4. RDS instance class; Multi-AZ timing (D-27).
5. WAF now or later.
6. Terraform/OpenTofu or CDK; GitHub Actions.
7. Every price verified in the AWS Pricing Calculator for `ap-south-1`.
8. Technical validation checklist (§6) passed for the chosen option, with evidence.

## 11. Confirmed AWS operational decisions (D-74–D-79)

Recorded from R2; the founder described them as previously agreed. Implementation notes marked **[R]** are recommendations.

| ID | Decision | Implementation notes |
|---|---|---|
| D-74 | IAM Identity Center, individual identities, mandatory MFA; no shared human credentials; GitHub OIDC with separate staging and production roles | Root user MFA, no root keys (P7) |
| D-75 | SSM Run Command for production deployments; no SSH; immutable ECR image digests; manual production deployment approval; separate, controlled migration job; expand/contract migrations | **Amended by D-75a (R7):** ECS service update to a digest-pinned task definition, migrations as a one-off ECS task, SSM Run Command only for operations and the readiness check; ECS must cost no more than plain EC2. The approved release is the services' current task definition revision, which a replacement instance receives from ECS **[R]** (replaces the earlier release-digest parameter in SSM) |
| D-76 | ECR image scanning; Dependabot; Systems Manager Patch Manager. GuardDuty, Inspector, AWS Config and Cost Anomaly Detection deferred | Patch window outside support hours (Mon–Sat 9 AM–9 PM IST) **[R]** |
| D-77 | Staging smoke tests, Playwright critical journeys, k6 load and stress tests | k6 runs against staging only **[R]** |
| D-78 | CloudWatch monitoring and alerting; incident response and recovery procedures; cost tagging, monthly cost review, AWS Budgets | Tags `env`, `app`, `component` **[R]** |
| D-79 | No routine EBS snapshots for application instances; rebuild from infrastructure definitions and versioned images; persistent data only in RDS and S3 | Root volume `DeleteOnTermination` (§6.3) |

## 12. Environment separation (D-80, confirmed R5)

**Decision:** staging and production in **one AWS account**, separated by VPCs, resources, tags, IAM roles and permission boundaries, separate OpenTofu state and separate GitHub OIDC roles. The residual risk is recorded (§13).

| Option | Description | Risk | Status |
|---|---|---|---|
| One account | As above | An IAM or OpenTofu mistake can reach production data; account-level quotas (SES, CloudFront) are shared | **Chosen** (D-80) |
| Separate accounts in one AWS Organization | Staging and production accounts; IAM Identity Center across both | Slightly more setup; strongest isolation | Not chosen; can be revisited after the pilot |

## 13. Residual risks (input to gate V7; V7 not completed)

The one-account risk is recorded by founder decision (D-80). The other risks are documented here for gate V7, which needs the founder's sign-off on this list with V2–V6 evidence.

| Risk | Effect | Mitigation in the plan |
|---|---|---|
| Single EC2 instance, single AZ, no ALB | Instance or AZ failure stops dashboards and API until replacement | Auto Scaling group of one with readiness-gated Elastic IP move (D-84); public menus served from cache (`stale-if-error`, 24 h, D-46) and, for evicted entries, from the S3 fallback copy (D-86); static error pages from S3 (D-85); V4 measures replacement time |
| Single-AZ RDS | AZ failure needs a restore | PITR; restore drills measure RPO/RTO (V5, D-27) |
| Burstable `t4g.small` | CPU credit exhaustion or memory pressure during photo batches slows the API; the ECS agent also uses memory | Worker concurrency and memory limits; credit alarms; V3 benchmark incl. ECS agent overhead (a larger instance would break the D-75a cost condition and returns to the founder) |
| Deploys and planned replacements on one instance | Brief dashboard outage per deploy and per planned replacement; accepted only if measured ≤ 30 s: deploys otherwise get a local switch, replacements otherwise roll back (D-82) | §6.1, §6.7; V4, V6 |
| Origin TLS on the instance | Certificate renewal or loss on replacement breaks CloudFront → origin | Let's Encrypt DNS-01, stored in Secrets Manager, renewal function and alarm (D-24b, D-24c); V4 |
| Staging on demand (D-92) | Staging unavailable until created (target ≤ 30 min, RDS restored from the latest snapshot); a failed restore blocks testing | OpenTofu create/destroy workflow and runbook; snapshot kept (last 2); drills create staging first; the rebuild itself rehearses recovery |
| 1-year commitments (D-92) | The Savings Plan and RDS reservation are paid for 12 months even if the pilot stops or the size changes | Bought only at production launch after V3; size flexibility within the family (verify) |
| WAF deferred | No managed edge rules | In-app rate limiting; revisit after the pilot |
| Staging same-site with production | Staging builds on `*.staging.menuly.co.in` could toss cookies on `.menuly.co.in` | `__Host-` cookies, duplicate-cookie rejection, G3 tests incl. staging |
| Public menu fallback copy out of date | During an outage the fallback serves an older snapshot if the last fallback write failed | Written after every successful render; write-failure alarm; daily reconciliation `fallback_matches_current_snapshot` (D-86) |
| QR during an outage | Scans get a fallback page instead of the logged 302 (D-03); counts come from CDN logs | Accepted by the founder as outage behaviour (D-86, R7) |
| Environment separation in one account (chosen, D-80) | Mistakes can reach production | Separate OpenTofu state and OIDC roles, permission boundaries, production apply only with manual approval (§12); risk recorded by founder decision |

## Sources checked (2026-12-10)

- EC2 t4g.small / t4g.medium Mumbai on-demand rates: [aws-pricing.com t4g.small](https://aws-pricing.com/t4g.small.html), [aws-pricing.com t4g.medium](https://aws-pricing.com/t4g.medium.html), [cloudchipr t4g.small](https://instances.cloudchipr.com/aws/ec2/t4g.small)
- RDS db.t4g.small / micro Mumbai: [sparecores db.t4g.small](https://sparecores.com/database/aws/db.t4g.small), [bytebase db.t4g.micro](https://www.bytebase.com/dbcost/rds/instance/db.t4g.micro/), [AWS RDS for PostgreSQL pricing](https://aws.amazon.com/rds/postgresql/pricing/)
- NAT gateway (archived Mumbai rate; current rate unverified): [AWS VPC pricing](https://aws.amazon.com/vpc/pricing/), [NAT gateway pricing docs](https://docs.aws.amazon.com/vpc/latest/userguide/nat-gateway-pricing.html)
- Fargate (Mumbai rate **not** confirmed; estimates are approximate): [AWS Fargate pricing](https://aws.amazon.com/fargate/pricing/)
