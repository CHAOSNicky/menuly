# Doc 10 §6 — Infrastructure validation checklist: desk review (preparation draft)

> **Superseded by D-95 (R27, 2026-12-11; confirmed by the founder in R28).** The founder asked for a total AWS cost below ₹4,000 a month without staging. The infrastructure this document describes (staging, RDS, ECS, CloudFront, Secrets Manager, CloudWatch Logs) is replaced by the single-instance design in [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md). This file is kept unchanged below as history; its statuses describe the time they were written. The checklist for D-95 is doc 10 §6.

**Status: ACCEPTED by the founder on 2026-12-11 (R17) as the desk review that D-24a requires before T3,** in the content of commit `f218e00`; only this status line has changed since. Acceptance completes the desk-review step only: it does not complete V1 or any gate V2–V7, it is not staging evidence, and it does not authorize T3. Prepared 2026-12-10 as preparation work authorized with T2; revised 2026-12-11 (R8) so that no cell describes the pre-ECS design, (R15) for the approved origin-resilience designs (D-90), and (R16) so that the summary, the changed items and F1–F4 show the confirmed decisions. At acceptance, T3 was blocked until V1 was completed and accepted and T3 separately authorized (D-24a). **Since then (status note, R24):** V1 passed (R20) and T3 was authorized (R23), paused for the documentation review (R24) and resumed (R26). Design statuses in §1 and §2 are **current** (after R6–R9 and D-90); where a status changed since the review of 2026-12-10, the row says what it was, and §2a lists the changes. A design status, even **Covered**, never means validated: **no item has staging evidence; of gates V1–V7 only V1 has passed (R20, calculator evidence, not staging evidence).** This is the **desk review** that D-24a requires before staging is built (T3). It checks each item of the doc 10 §6 checklist against the current design documents, and lists gaps and the evidence each item needs on staging. **It is not technical validation:** nothing was provisioned, tested or measured, and no item of V2–V6 is completed. Recommendations marked **[R]** are proposals, not decisions; where one was adopted in the approved origin-resilience design, D-90 applies.

**Sources reviewed:** doc 03 (architecture), doc 05 §7 (backups), doc 06 (T3–T15), doc 07 (D-24, D-24a, D-24b, D-24c, D-27, D-46, D-75–D-90), `origin-resilience-design.md` (approved, D-90), doc 08 §4.8 (failure drills), doc 09 (observability), doc 10 §0, §6, §11–§13.

**Legend for "Design status":**
- **Covered** — the documents (including confirmed decisions) specify how the item is met; staging evidence is still needed.
- **Partly covered** — the direction is set, but a detail must be designed in T3.
- **Gap** — nothing in the documents meets the item yet.
- **Not applicable** — the item belonged to an option not chosen.

---

## 1. Summary

Current design status (after R6–R9 and D-90). Staging evidence: **none for any item.**

| Area | Items | Covered | Partly covered | Gap | Not applicable |
|---|---|---|---|---|---|
| 6.1 EC2 replacement | 7 | 1 | 5 | 0 | 1 |
| 6.2 Stateless deployment | 4 | 3 | 1 | 0 | 0 |
| 6.3 Persistent storage | 4 | 2 | 1 | 0 | 1 |
| 6.4 Photo processing | 5 | 2 | 3 | 0 | 0 |
| 6.5 Origin security | 5 | 3 | 2 | 0 | 0 |
| 6.6 Database availability | 6 | 3 | 3 | 0 | 0 |
| 6.7 Deployment rollback | 6 | 3 | 3 | 0 | 0 |
| **Total** | **37** | **17** | **18** | **0** | **2** |

At the review of 2026-12-10 the totals were 15 covered, 16 partly covered, 4 gaps, 2 not applicable; the five changes are listed in §2a.

**Points that needed a founder decision at review time — all now decided** (details in §3):
1. **IAM separation of API and worker on one instance** → ECS on EC2 with per-task roles, IMDSv2 hop limit 1 (**D-81, Confirmed**, R6).
2. **Deployment switch** → brief outage accepted only if measured ≤ 30 s, otherwise a local switch (**D-82, Confirmed**, R6; amended R9 for planned replacements); deploys by ECS service update (**D-75a, Confirmed**, R7, with the cost condition).
3. **Targets** → replacement ≤ 10 min, 60-photo batch ≤ 15 min, API p95 < 1.5 s during the batch, with measurement conditions (**D-83, Confirmed**, R6 targets; R7 conditions).

What these decisions do **not** settle: whether the targets are met. That needs the staging evidence in the last column of §2 (V2–V6), none of which exists yet.

**Inconsistency noted at review time, resolved:** doc 06 T2 named MinIO for local storage; SeaweedFS is now **Confirmed** for local development and integration tests, with real S3 in AWS (D-88, R8).

---

## 2. Item-by-item review

### 6.1 EC2 replacement (B)

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed (gate) |
|---|---|---|---|---|---|
| 1 | Auto Scaling group (min = max = desired = 1), health check type EC2; launch template with IMDSv2 required, hop limit 1, joins the ECS cluster | **Partly covered** | Doc 10 §13: Auto Scaling group of one | Without a load balancer, the Auto Scaling group uses EC2 status checks only (health check type EC2). *Updated R8:* application health is handled inside the instance by ECS (D-81): the container health check on `/health/live` (D-84) replaces a hung task. A launch lifecycle hook gates traffic on `/health/ready` before the Elastic IP moves (`origin-resilience-design.md` §3.5). The earlier watchdog idea is dropped; the canary alarm remains | V4: kill the app process; instance replaced without manual action |
| 2 | Terminate the instance during traffic; measure time to healthy (target ≤ 10 min) | **Covered** (at review: Partly covered, target was a proposal) | **D-83, Confirmed:** ≤ 10 min, pass/fail. Conditions: staging with production shape; image already in ECR; start = instance terminated (or failed status check); end = `/health/ready` 200 on the new instance **and** a dashboard API request through CloudFront returns 200; 3 runs, each and the maximum reported; pass if the maximum ≤ 10 min (`origin-resilience-design.md` §6) | None in design. Whether the target is met is unknown until measured | V4: timed termination drill, 3 runs (not run) |
| 3 | New instance needs no manual steps: joins the ECS cluster; ECS starts API and worker from the current task definitions (image by digest) | **Partly covered** | D-75: approved release digest recorded in SSM; never "latest" | *Updated R8* **[R]**: ECS-optimized Amazon Linux 2023 arm64 AMI; the instance joins the ECS cluster and ECS starts the `api` and `worker` services' current task definitions (image by digest); the boot script only gates readiness and moves the Elastic IP. Each task reads its configuration from SSM Parameter Store with its own task role; only the API task reads the origin certificate from Secrets Manager (D-24c). Design: `origin-resilience-design.md` §3.2, §3.5 | V4: ECS events show both services started from the current revisions; readiness passed before the Elastic IP moved |
| 4 | Stable origin address after replacement (Elastic IP re-associated or origin DNS updated) | **Partly covered** | D-24: Elastic IP; D-24b: origin hostname | CloudFront custom origins take a **domain name**, not an IP: an origin hostname (e.g. `origin.menuly.co.in` and `origin.staging.menuly.co.in`) points at the Elastic IP. Boot script re-associates the Elastic IP; IAM permission `ec2:AssociateAddress` scoped to that allocation **[R]** | V4: CloudFront reaches the new instance with no CloudFront change |
| 5 | Origin TLS survives replacement without rate-limit risk | **Partly covered** | D-24b: Let's Encrypt via DNS-01 through Route 53, renewal monitored; *storage amended by D-24c (R7): Secrets Manager* | *Updated R8:* (a) one Secrets Manager secret per environment holds chain and key (64 KB limit, so no size issue); readable only by the API task role, written only by the rotation function; resource policy denies everyone else; created by OpenTofu without a value. (b) The rotation function holds the Route 53 permission, limited to TXT records for `_acme-challenge.<origin host>`; the instance holds none. (c) Days-to-expiry metric and alarm; rotation-failure alarm. (d) Confirm CloudFront trusts the Let's Encrypt chain and validates the origin name; the viewer `Host` is not forwarded, so the certificate needs only the origin host name (`origin-resilience-design.md` §2.3, §5.4) | V4: replacement reads the current secret version; forced rotation picked up without restart; other roles denied; alarm fires on a near-expiry test certificate |
| 6 | During replacement, public menus keep serving (`stale-if-error`); dashboards show a clear error, not a hang | **Partly covered** (at review: Gap for dashboards; menus Covered by D-46). Error pages built; hosting and fallback designs approved (D-85, D-86, D-90), not built | D-46: 24 h `stale-if-error` on the menu API | (a) Dashboards: set CloudFront origin connection timeout and attempts low **[R]** (e.g. 5 s × 2) and custom error responses for 502/503/504 to a static "temporarily unavailable" page. (b) `stale-if-error` serves only objects still in the edge cache; rarely requested menus may have been evicted. The V2 drill must measure this for a low-traffic test restaurant. *Updated R8:* designed as D-85 (error pages) and D-86 (S3 fallback through an origin group), `origin-resilience-design.md` §4–§5 | V2: origin-down drill (doc 08 drill 3) for a busy and a quiet menu; dashboard error page shown within the timeout |
| 7 | (A) Task replacement behind an ALB | **Not applicable** | Fargate not chosen (D-24) | — | — |

### 6.2 Stateless application deployment

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | No application state on the instance: sessions, jobs, events in PostgreSQL; uploads direct to S3; config from SSM | **Covered** | Doc 03 §6–§9: sessions and River jobs in PostgreSQL; presigned uploads to `quarantine/`; D-24b SSM | — | V2: replace instance mid-session; users stay logged in |
| 2 | Temporary files only in a size-limited directory, cleaned after each job | **Partly covered** | Not specified | **[R]** worker container gets a size-limited tmpfs (e.g. 512 MB) for libvips temporary files; jobs delete their files on exit | V3: batch test shows tmpfs never full |
| 3 | Killing the instance mid-upload or mid-job loses nothing; no duplicate events | **Covered** | Doc 03 §12: idempotency keys on uploads and publish; River retries; doc 09 F2/F5 | — | V2: kill during a 60-photo batch and during a publish |
| 4 | Two instances/tasks at once do not conflict (jobs not processed twice; scheduled jobs run once) | **Covered** | River row locking and leader election for periodic jobs | With `max = 1` the Auto Scaling group does not overlap instances; overlap can only happen between two containers during a deploy (§6.7) | V6: deploy during a running batch; no duplicate processing |

### 6.3 Persistent storage

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | No business data on instance disks; root volume `DeleteOnTermination` acceptable | **Covered** | D-79 | — | V4: replacement loses no data |
| 2 | Logs leave the host continuously | **Partly covered** | Doc 09: CloudWatch Logs | Choose the shipping method **[R]**: the `awslogs` log driver in the ECS task definitions (no agent) for container logs; CloudWatch agent for system logs. A few seconds of buffered logs can be lost on abrupt termination: record as accepted | V4: logs up to termination visible |
| 3 | S3 versioning on the private bucket; deletes need the platform-admin role | **Covered** | Doc 03 §8: versioning on | Add **[R]**: Block Public Access on every bucket; bucket policies deny non-TLS requests; application roles have no `s3:DeleteObject` outside `quarantine/` (lifecycle handles expiry) | V2: policy review |
| 4 | (B, staging only) PostgreSQL in a container | **Not applicable** | D-24b: staging uses RDS (same shape as production) | — | — |

### 6.4 Photo-processing capacity

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | (V3) Benchmark on `t4g.small`: 50 MP HEIC and 12 MP JPEG through validation and all renditions; time and peak memory | **Partly covered** | Doc 03 §8: 50 MP limit; renditions 320/640/1280 WebP + JPEG (D-30) | Desk estimate: a fully decoded 50 MP image is ~200 MB in memory; HEIC decoding may need several times that. With 2 GiB shared with the API, one large image at a time is plausible; two may not be. Benchmark decides | V3 |
| 2 | Batch: 60 photos processed within a recorded time (≤ 15 min) without API p95 exceeding 1.5 s | **Covered** (at review: Gap, both targets were proposals) | **D-83, Confirmed:** batch ≤ 15 min and API p95 < 1.5 s, pass/fail. Conditions: 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC uploaded together by one user; start = last upload confirmed, end = last rendition stored; run once with a full and once with an empty CPU credit balance, both ≤ 15 min; k6 at 5 requests/s on dashboard read endpoints through CloudFront for the whole batch, p95 cross-checked in the API metrics (`origin-resilience-design.md` §6) | None in design. Whether `t4g.small` meets the targets is unknown until V3 | V3: both batch runs and the k6 p95 (not run) |
| 3 | Container memory limits for API and worker separately | **Partly covered** | Not specified | **[R]** ECS task memory hard limits: API 512 MiB, worker 1 GiB, migration task 128 MiB, leaving the rest for the OS and the ECS agent; tune after V3 (`origin-resilience-design.md` §3.2) | V3 |
| 4 | Worker concurrency limit; oversized images rejected before decode | **Covered** (pixel limit) / Partly (concurrency) | Doc 03 §8: pixel limit before decode | **[R]** worker concurrency 1 for images above 24 MP, 2 otherwise | V3 |
| 5 | Burstable CPU credits monitored; unlimited-mode surcharges or throttling understood and alarmed | **Partly covered** | Doc 10 §0 notes the risk | Choose credit mode **[R]**: unlimited (no throttling) with an alarm on surplus-credit charges; V1 High scenario prices 100 surplus vCPU-hours | V3; V1 |

### 6.5 Origin security

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | Security group admits only the CloudFront origin-facing prefix list; direct requests refused | **Partly covered** | Doc 10 §3 | The CloudFront managed prefix list counts as many rules against the security-group rule quota; allow only port 443 from it and check the quota in T3 | V2: direct request to the Elastic IP refused |
| 2 | Origin rejects requests without the secret CloudFront header and with unexpected `Host` | **Covered** | Doc 03 §4 item 3d; doc 12 G3 | Add **[R]**: secret header value in SSM; rotation accepts two values during the switch-over | V2 + G3 tests |
| 3 | No SSH; port 22 closed; admin access only through SSM Session Manager, logged | **Covered** | D-75 | Session Manager logging destination (CloudWatch Logs) to be configured | V2 |
| 4 | IMDSv2 required; least-privilege roles (API presigns only to `quarantine/`) | **Partly covered** (at review: Gap) | **D-81, Confirmed (R6):** API and worker run as ECS tasks on the EC2 instance, each with its own IAM task role; IMDSv2 required with hop limit 1; bridge network mode; the boot script's `DOCKER-USER` rule drops container traffic to the instance metadata address (`origin-resilience-design.md` §3.2). At review the inconsistency was that one instance has one instance profile, so both containers would share a role; D-81 resolves it | The role policies themselves (API presigns only to `quarantine/`, worker writes renditions) are written in T3 | V2: from the API container a write to `renditions/` is denied, and no container can obtain the instance role (not run) |
| 5 | OS patching automated (patch baseline, schedule outside support hours; reboot-requiring patches by planned replacement) | **Covered** | D-76 Patch Manager; patch window outside Mon–Sat 9 AM–9 PM IST | Alternatively replace the instance with a newer AMI; either way a reboot drill is needed. *Updated R9:* an in-place reboot would exceed the 30 s limit (D-82 amended), so reboot-requiring patches go through a planned replacement and Patch Manager installs only no-reboot patches (`origin-resilience-design.md` §3.5) | V2: patch run without reboot; V4: planned replacement with a new AMI |

### 6.6 Database availability

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | RDS in private subnets; encryption at rest; automated backups and PITR | **Covered** | D-24, D-27 (14-day PITR) | Add **[R]**: TLS required (`rds.force_ssl`), application connects with `sslmode=verify-full` using the RDS CA bundle | V2 |
| 2 | Maintenance and backup windows outside support hours | **Partly covered** | Support hours D-67 | **[R]** backup window 02:30–03:30 IST, maintenance Monday 01:00–02:00 IST; keep clear of the 04:00 IST reconciliation job (doc 03 §9) | V2: settings review |
| 3 | Database reboot: measured app recovery; retries with backoff; no data loss; queue resumes | **Partly covered** | pgx pool reconnects | Connection retry and backoff settings to be defined in T4 | V2: reboot drill |
| 4 | PITR drill measures actual RPO and RTO | **Covered** | D-27 targets: RPO ≤ 15 min, RTO ≤ 4 h; doc 12 G6 method | — | V5 |
| 5 | Storage autoscaling or free-storage alarm; connection-count alarm | **Partly covered** | Doc 09 alarms | **[R]** storage autoscaling with a maximum (e.g. 50 GB) plus alarms | V2 |
| 6 | Documented decision on when Multi-AZ is required | **Covered** | D-27: Single-AZ in the pilot; revisited after the pilot | — | Register entry is the evidence |

### 6.7 Deployment rollback

| # | Checklist item | Design status | What the documents say | Gap / T3 design work | Evidence needed |
|---|---|---|---|---|---|
| 1 | Images tagged by git SHA, referenced by digest; last N releases kept in ECR | **Partly covered** | D-75 digests | **[R]** ECR lifecycle policy: keep the last 20 release images; tag immutability on | V6 |
| 2 | SSM Run Command deploys with manual production approval; local container switch **or** accepted brief outage | **Partly covered** (at review: Gap, a choice was needed) | D-75; doc 10 §6.7; **D-82 and D-75a, Confirmed** | Options at review time: (a) a local switch with the old version kept for instant rollback, or (b) accept a brief dashboard outage per deploy. *Decided:* D-82 (b if measured ≤ 30 s, else a) and D-75a (ECS service update, not SSM Run Command). Under ECS, (a) means two API services and a host port redirect (`origin-resilience-design.md` §3.7); the deploy and rollback sequence is in §3.3–3.4 and the outage measurement in §3.9 (D-90). Still open: the measured outage | V6: 3 timed deploys under k6 load, each ≤ 30 s (approved test requirement, D-90; not run) |
| 3 | Migrations as a separate controlled job before the new version | **Covered** | D-75; T2 ships `menuly migrate up` | Migration job uses separate migrator credentials from SSM (doc 03 §6.2 DB roles) | V6 |
| 4 | Expand/contract migrations | **Covered** | D-75 | **[R]** later CI check: previous release's tests run against the new schema | V6 |
| 5 | Manual rollback drill ≤ 15 min | **Covered** | Doc 08 failure drill 5 (accepted, D-65) | — | V6 |
| 6 | Replacement always uses the approved release (the ECS service's current task definition revision) | **Partly covered** | D-75, D-75a | *Updated R8:* the approved release is the ECS service's current task definition revision (digest-pinned); a replacement instance receives it from ECS; no separate digest parameter in SSM (`origin-resilience-design.md` §3.4) | V4 + V6 |

### 2a. Status changes since the review (R6–R9, D-90)

| Item | At review (2026-12-10) | Now | Basis |
|---|---|---|---|
| 6.1-2 Replacement time target | Partly covered | **Covered** (target and conditions confirmed) | D-83 |
| 6.1-6 Dashboards during replacement | Gap | **Partly covered** (pages built; hosting and fallback designs approved, not built) | D-85, D-86, D-90 |
| 6.4-2 Batch targets | Gap | **Covered** (targets and conditions confirmed) | D-83 |
| 6.5-4 IAM separation | Gap | **Partly covered** (ECS task roles confirmed; hop limit 1 and bridge mode designed) | D-81 |
| 6.7-2 Deploy switch | Gap | **Partly covered** (threshold and mechanism confirmed; sequence designed) | D-82, D-75a |

Totals now: 17 covered, 18 partly covered, 0 gaps, 2 not applicable (37 items), as in §1. "Covered" still means design only; no staging evidence exists for any item.

---

## 3. Points for founder decision or confirmation

| # | Point | Options at review | Recommendation at review [R] | Founder decision (current status) | Still open |
|---|---|---|---|---|---|
| F1 | IAM separation of API and worker on one instance (§6.5 item 4) | (a) ECS on EC2 with per-task roles; (b) one shared role, record risk; (c) custom credential brokering | (a) | **D-81, Confirmed** (R6): option (a), with IMDSv2 hop limit 1 | Role policies in T3; V2 evidence |
| F2 | Deployment switch (§6.7 item 2) | (a) local container switch; (b) brief outage accepted and recorded | (b) if measured ≤ 30 s, else (a) | **D-82, Confirmed** (R6; amended R9 for planned replacements) and **D-75a, Confirmed** (R7: ECS service-update deploys, on the condition that ECS costs no more than plain EC2) | Measured outage (V6); cost condition (V1, V3) |
| F3 | Targets in §6 | Confirm or change: replacement ≤ 10 min; 60-photo batch ≤ 15 min; API p95 < 1.5 s during the batch | Confirm as proposed | **D-83, Confirmed** (targets R6; measurement conditions R7): pass/fail criteria for V3 and V4 | Whether the targets are met (V3, V4) |
| F4 | Local object storage in docker compose (development only) | SeaweedFS (as in T2) or another S3-compatible emulator | Keep SeaweedFS | **D-88, Confirmed** (R8): SeaweedFS for local development and integration tests; real S3 in AWS | Nothing in AWS; S3 behaviours proven on staging (V2, G6) |

The answers below are kept as history; the table above gives the current status.

**Founder answers (R6, 2026-12-10), recorded in the register:**
- **F1:** recommendation accepted, ECS on EC2 with per-task roles and IMDS hop limit 1 → **D-81, Confirmed**. This raised an inconsistency with D-75 ("SSM Run Command" deploys), recorded as **open D-75a**. *(D-75a Confirmed in R7.)*
- **F2:** recommendation accepted, brief outage if measured ≤ 30 s, else local switch → **D-82, Confirmed** (measurement in V6).
- **F3:** "reasonable initial targets to test", but measurement conditions must be confirmed before they become pass/fail → **D-83, Partly confirmed**; proposed conditions in `origin-resilience-design.md` §6. *(Conditions confirmed in R7: D-83 Confirmed.)*
- **F4:** no answer recorded in R6. *(Superseded: SeaweedFS confirmed in R8, D-88.)*
- The founder also set four requirements on the gaps found here: health endpoints and readiness-gated replacement (D-84), static error pages hosted outside EC2 (D-85, item 6.1-6), a public menu fallback that survives cache eviction (D-86), and restricted origin-key storage evaluated in Secrets Manager (D-87, open D-24c). Designs: `origin-resilience-design.md`. *(D-24c Confirmed in R7; designs approved as D-90.)*

**Founder answers (R7, 2026-12-10):** error-page wording as drafted (D-85); Secrets Manager (D-24c, Confirmed); ECS service-update deploys on condition that ECS costs no more than plain EC2 (D-75a, Confirmed; checked in V1 and V3); measurement conditions as proposed (D-83, Confirmed); QR fallback page during outages accepted (D-86). On F4 the founder asked which option is best; the comparison is below.

**F4 comparison (local development and integration tests only; AWS uses real S3):**

| Option | Status (checked 2026-12-10) | Fit |
|---|---|---|
| MinIO community edition | No longer maintained, no security fixes; official images gone from Docker Hub | Not recommended |
| LocalStack | Current images need an account and auth token; free tier is for non-commercial use | Not recommended (account and likely cost) |
| Garage | Maintained, light; no bucket versioning or bucket policies | Not recommended (Menuly uses versioning) |
| RustFS | Broadest S3 coverage on paper; young, maturity reports differ | Reconsider after the pilot |
| **SeaweedFS** | Maintained, Apache-2.0, official image pinned by digest in T2; broad S3 API with some limits | **Confirmed (D-88, R8)** |

**Founder answer (R8, 2026-12-11): SeaweedFS confirmed** for local development and integration tests; AWS staging and production use real S3 (D-88). Whatever the emulator, S3 behaviours that matter for security (presigned upload size limits, versioning, origin access control, origin failover) are proven against real S3 on staging (V2, G6), never only locally. When upload code exists (T9), a local test checks whether SeaweedFS rejects an oversized presigned upload; if it does not, that test runs on staging only. The same applies to S3 conditional writes used by the menu fallback (D-86).

**Founder decisions R9 (2026-12-11):** CloudTrail `GetObject` data events kept, scoped to the CDN and origin log prefixes (D-89); D-82 extended to planned instance replacements, with the old instance serving until the new one is ready (design §3.5).

**Founder approval R14 (2026-12-11):** the three origin-resilience designs approved as design (D-90); not built, not validated.

## 4. Gate mapping after this desk review

| Gate | Desk-review input | Status |
|---|---|---|
| V1 | `v1-pricing-calculator-inputs.md` | **Not completed at review time** (inputs prepared and revised in R8; no calculator estimate, export or comparison yet; CloudTrail data events decided, D-89). **Passed since (R20)**: `v1-calculator-results.md` |
| V2 | §6.1 items 4–6, §6.2, §6.3, §6.5, §6.6 items 1–3, 5 | **Not completed** |
| V3 | §6.4 | **Not completed**; targets and conditions confirmed (D-83); ECS agent overhead still to be measured (D-75a cost condition) |
| V4 | §6.1 items 1–5, §6.3 items 1–2; readiness gating (D-84), menu fallback (D-86) | **Not completed**; target and conditions confirmed (D-83); certificate in Secrets Manager (D-24c); replacement, cutover gate and fallback designs approved (D-90) |
| V5 | §6.6 item 4 | **Not completed** |
| V6 | §6.2 item 4, §6.7 | **Not completed**; outage threshold set (D-82); ECS service-update deploys (D-75a); test requirements approved with the design (D-90, design §3.9: 3 staging runs under k6 load, each ≤ 30 s), not run |
| V7 | Doc 10 §13, including the risks added with D-82 and D-86 | **Not completed** |

Per D-24a, T3 may start only after the founder has reviewed and **explicitly accepted** the V1 evidence and this desk review. **This desk review was accepted on 2026-12-11 (R17).** At review time V1 was not completed and T3 needed a separate authorization. **Since then:** V1 passed (R20); T3 was authorized (R23), paused for the documentation review (R24) and resumed (R26).
