# V1 — AWS Pricing Calculator inputs (preparation draft)

**Status: V1 PASSED (R20, 2026-12-11):** the founder accepted the R19-input figures in `v1-calculator-results.md` (§7). Input specification accepted (R18) and amended for the phase-1 cost reductions (R19, D-91). R19 changes, applied below: production and staging RDS `db.t4g.micro` (P3, S3); canary every 15 minutes, so 2,880 runs and 2,880 canary Lambda invocations (P11, P17b) and fewer artifact writes (P5); 12 production custom metrics and 12 alarms (§2d); no dashboard (P11); staging Elastic IP allocated only while staging runs (S2); staging metric-months follow the 9 non-canary metrics (S6). **Log retention:** the accepted figures assume 180 days in CloudWatch Logs; R20 decided 30 days there plus daily S3 exports kept 180 days (D-91 item 8), about 0.4 USD/month less in Expected; not re-run. The R18 calculator run (commit `bb2d167`) is superseded as evidence; the R19 run is in `v1-calculator-results.md`. History of the R18 acceptance: the founder accepted the input specification on 2026-12-11 (R18), as at commit `9a98d9e`: the quantities here are the accepted planning inputs for the calculator run, including 38 production custom metrics with the canary's 3 default Synthetics metrics and the canary costs as separate entries (runs, metrics, logs, Lambda in P17b, S3 artifacts). The implementation checks stay required: the canary's actual memory and duration (P17b), its artifact count (P5) and the metrics it actually publishes (§2d). **This acceptance covers the inputs only.** **Calculator evidence produced 2026-12-11** (Low, Expected and High estimates, share links, CSV/PDF/JSON exports and the §7 comparison; details in [`v1-calculator-results.md`](v1-calculator-results.md)); superseded by the R19 run, which the founder accepted (R20). Prepared 2026-12-10 as preparation work authorized with T2; revised 2026-12-11 (R8: double counting removed, ECS and Secrets Manager rows; R9: CloudTrail data events decided; R10: temporary replacement capacity as its own lines P1b and S1b; R12: disk-usage metric and alarm for the image cache, so 31 custom metrics and 23 alarms in production, 11 metrics and 6 alarms in staging; R16: CloudTrail data events split per environment, billable Route 53 queries separated from free alias queries, production and staging KMS keys explicit, and a monitoring and edge inventory (§2d) that replaces the earlier metric and alarm counts; R17: the canary's three default Synthetics metrics counted as custom metrics, so 38 in production, and canary artifact writes added to P5). **V1 passed when the founder accepted the R19 calculator figures (R20):** the quantities here were entered into the AWS Pricing Calculator on 2026-12-11 (results in `v1-calculator-results.md`, §7 below); no AWS account was used, no resources were created and no costs were incurred. Quantities are planning assumptions taken from docs 09 and 10; they are not decisions. Unit prices are deliberately **not** stated: the calculator supplies them.

**Purpose:** give the person running V1 every input needed to build one AWS Pricing Calculator estimate for the confirmed infrastructure (D-24, D-24a, D-24b, D-80, D-27), so the result can be compared with the doc 10 §0 estimate (production ≈ 79–103 USD/month, revised in R8; staging ≈ 15–30 USD/month).

---

## 1. How to run V1

1. Open the AWS Pricing Calculator (`calculator.aws`), create an estimate named `Menuly V1 — <date>`.
2. Create three groups: **Production**, **Staging**, **Account-level**.
3. For every service, set **Region: Asia Pacific (Mumbai) `ap-south-1`** unless the row says otherwise (CloudFront and Route 53 are global; ACM certificates for CloudFront live in `us-east-1` and are free).
4. Pricing model: **On-Demand** everywhere. Do not apply Savings Plans or Reserved Instances in the baseline (§5 prices them as an option).
5. Hours per month: **730** for always-on resources.
6. Enter the **Expected** column first; then save copies of the estimate for **Low** and **High** (§4).
7. **Enter full quantities; never subtract a free tier or credit in the baseline.** Free-tier effects and credits are recorded only in §6 and the "Free tier effect" row of §7, outside the baseline comparison: the calculator may not apply them, and they may not apply to this account. Items whose **published price** is zero (for example Route 53 alias queries to CloudFront) are not free-tier benefits; they are simply not entered (§6).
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
| P3 | Amazon RDS for PostgreSQL | Instance | **`db.t4g.micro`** (2 vCPU burstable, 1 GiB), Single-AZ, On-Demand, 730 h | D-24b as amended by D-91 (R19; was `db.t4g.small`), D-27. V3 checks memory, connections and CPU credits; upgrade path `db.t4g.small` |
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
| | | CloudFront Functions invocations | 2.5 million/month (upper bound) | A request runs at most one viewer-request function, so invocations ≤ requests (§2d): wildcard menu function (retired-slug 301 and host/slug check) ≤ 2.25 M; dashboard API behaviours on `app.` and `admin.` (viewer host header) ≈ 0.1 M; QR behaviour on the apex ≤ 0.09 M (origin-resilience design §5.4) |
| | | CloudFront KeyValueStore | 1 store (< 1 MB); reads ≤ **2.25 million/month** | Only the wildcard function reads the store (retired-slug map, D-02); the other functions do not, so reads follow wildcard invocations, not all invocations |
| | | Real-time logs | Off | Standard logs to S3 only (doc 09) |
| P5 | Amazon S3 Standard | Storage | 60 GB-month | All S3 storage of the environment; breakdown in §2b (counted once) |
| | | PUT/COPY/POST/LIST requests | 135,000/month | Uploads, renditions, publish copies, log delivery, ~20,000 fallback-copy writes (D-86), ~8,600 canary artifact writes (2,880 runs × about 3 objects; confirm the canary's actual artifact count). Was 150,000 with the 5-minute canary (R19) |
| | | GET/SELECT requests | 320,000/month | CloudFront cache misses for images and bundles, ~20,000 `HeadObject` before fallback writes, nightly log reads |
| | | Data transfer to CloudFront | 0 (no charge) | |
| | | Versioning | On for the private bucket (included in storage figure) | Doc 03 §8 |
| P6 | Amazon Route 53 | Hosted zones | 1 (`menuly.co.in`), **shared by production and staging; entered once, here** | P8. Staging host names are records in this zone (D-45), so staging adds no hosted zone (no Route 53 line in §2a) |
| | | **Standard queries (billable)** | **0.1 million/month** (Low 0.05 M, High 1 M) | Non-alias records only: the origin host names `origin.` and `origin.staging.` (A records to the Elastic IPs, resolved by CloudFront when it connects to the origin), mail records (MX, SPF and DMARC TXT, SES DKIM CNAMEs) queried by mail servers, and ACM and `_acme-challenge` validation records. Includes staging's few queries |
| | | Alias queries to CloudFront (no charge) | ~3 million/month — **do not enter** | Apex, `app.`, `admin.`, wildcard menus and the staging aliases are alias records to CloudFront distributions; AWS publishes no charge for alias queries to CloudFront. Recorded for information only: a zero published price, not a free-tier benefit |
| | | Health checks | 0 | |
| P7 | Amazon SES | Outbound emails | 3,000/month | Invitations, resets, review notifications (D-35), trial reminders (D-04) |
| | | Attachments | 0 | |
| | | Dedicated IPs | 0 | |
| P8 | AWS KMS (production) | Customer managed keys | **1 production key** (symmetric, e.g. `menuly-production`) | Separate keys per environment (D-80); the staging key is S7. Uses: TOTP secret encryption, SSM `SecureString` (D-24b), the origin certificate secret (D-24c). Other encryption at rest (RDS, EBS, S3, CloudWatch Logs) uses AWS managed or AWS owned keys as documented (doc 10 §2), with no monthly key charge; whether AWS charges requests made to AWS managed keys on your behalf: verify in the calculator |
| | | Requests | 50,000/month | Decrypts for SSM parameters and the origin secret at task start and on re-reads, and TOTP checks at sign-in; generous for the pilot |
| | | Automatic key rotation | Not entered | If enabled in T3, the monthly charge of a rotated key rises after each of its first two annual rotations (verify); no effect in the first pilot year |
| P9 | AWS Systems Manager | Parameter Store | Standard parameters, standard throughput only (the origin certificate is in Secrets Manager, P16) | D-24b, D-24c |
| | | Run Command (custom documents `Menuly-PullImage`, `Menuly-ReadinessCheck`), Session Manager, Patch Manager | No charge for EC2 | D-75a, D-76 |
| P10 | Amazon ECR | Storage | 3 GB-month (last 20 releases) | D-75; basic scanning (D-76) |
| | | Data transfer | 0 (same-region pull) | |
| P11 | Amazon CloudWatch | Logs ingested | 3 GB/month | Doc 09 §10 (1–3 GB) |
| | | Logs stored | 18 GB-month (180-day retention) | D-49 working value; an upper bound if stored size is billed compressed (check in the calculator) |
| | | Custom metrics | **12** | Inventory in §2d (D-91, R19; was 38): 4 EMF metrics, 2 CloudWatch agent metrics, 3 named metrics, and the canary's 3 default Synthetics metrics (`SuccessPercent`, `Duration`, `Failed`), which are charged as custom metrics |
| | | Standard alarms | **12** | Inventory in §2d (D-91; was 24) |
| | | Auto Scaling group metrics | Enabled on this group (1-minute); not entered | No published charge (verify); the staging group is the same (S6). Drive the interrupted-replacement alarm |
| | | Dashboards | **0** | No custom dashboard in phase 1 (D-91; doc 09 §6.1) |
| | | Synthetics canary runs | **2,880/month** (one canary every 15 min, D-91; was 8,640 at 5 min). Retries after a failed run add runs only on failure (not entered) | Doc 09 §10; production only. Each canary cost is entered once (§2d): runs here; its 3 default metrics in "Custom metrics"; its logs in "Logs ingested" and "Logs stored"; its Lambda in P17b; its artifacts in P5 (storage and PUTs) |
| P12 | AWS CloudTrail | Management events | First trail (no charge) | D-70; trail files stored in the logs bucket are in P5 |
| P12b | AWS CloudTrail (production) | S3 data events | **Included in the baseline. Production logs bucket only:** read-only `GetObject` on `cloudfront/` and `origin/` (and, from R21, `cloudwatch/`: read only during investigations, a few hundred events at most, not added): **Expected 45,000/month** (Low 20,000, High 450,000). Staging is S10; no data events on any other bucket or prefix | **D-89, Confirmed (R9)**. Volume is mainly the nightly `analytics.cdn_rollup` reads (3 days of log files per night). One trail in the account (D-70, D-80) records both environments, but each environment's events are entered once, on its own line; together 50,000/month Expected, as in doc 09 §10 |
| P13 | Amazon SNS | Email notifications | 500/month | Alarm emails |
| P14 | Amazon EventBridge Scheduler | Invocations | < 1,000/month | Scheduled jobs that need AWS triggers, if any |
| P15 | Amazon ECS (EC2 launch type) | Cluster, services, tasks | **No charge** for the EC2 launch type (AWS ECS pricing page, checked 2026-12-10); cost is the instance in P1. Keep Container Insights off; no Fargate, no ECS Managed Instances, no load balancer | D-81, D-75a: founder condition that ECS costs no more than plain EC2 (R7) |
| P16 | AWS Secrets Manager | Secrets / API calls | 1 secret; ~5,000 API calls/month (API reads every few hours plus restarts) | D-24c, confirmed R7 (origin certificate and key); `origin-resilience-design.md` §2 |
| P17 | AWS Lambda | Requests / duration | ~10 invocations/month, 512 MB, < 60 s each (certificate renewal) | D-24c (renewal function). Enter the full usage; a free allowance belongs only in §6 |
| P17b | AWS Lambda (canary runtime) | Requests / duration | **2,880** invocations/month (D-91; was 8,640), ~30 s each, at the canary's configured memory (about 1 GB; check) | Synthetics canaries run on Lambda in the account; AWS lists Lambda, S3 and CloudWatch Logs as charged in addition to canary runs (verify on the CloudWatch pricing page; enter only if charged separately). Basis: each run loads `/q/{code}` and the snapshot for 10 pilot restaurants (doc 09 §5.5) |
| P18 | Amazon S3 (fallback copy and error pages) | — | **No separate entry:** storage, PUTs and HEADs are in P5 | D-85, D-86 |
| P19 | Amazon CloudFront (origin groups, custom error responses) | — | No separate charge expected (verify); failover requests count as normal requests in P4 | D-85, D-86 (R6) |

## 2a. Staging group (D-24b: same shape as production, **stopped when idle**)

| # | Calculator service | Field | Expected input | Note |
|---|---|---|---|---|
| S1 | Amazon EC2 | `t4g.small`, On-Demand | **120 h/month** (Low 60 h, High 250 h) | Stopped outside test sessions |
| | | EBS gp3 | 30 GB (billed while stopped) | ECS-optimized AMI default root volume |
| S1b | Amazon EC2 (temporary replacement capacity) | `t4g.small`, 30 GB gp3, 2 public IPv4 addresses | **Expected 2 h/month** (Low 1 h, High 6 h) | Rehearsals on staging, including forced failures and interrupted-run reconciles (V4); staging rehearses every new AMI before production |
| S2 | Amazon VPC | Public IPv4 | 1 address × **the staging hours** (Low 60 h, Expected 120 h, High 250 h) | D-91 (R19): the staging Elastic IP is allocated when staging starts and released when it stops, and the `origin.staging.` record is updated at start (origin-resilience design §1, R19 row). The calculator's public IPv4 field has no hours, so this line is priced outside the calculator (results §3) |
| S3 | Amazon RDS for PostgreSQL | **`db.t4g.micro`**, Single-AZ (D-91; was `db.t4g.small`) | **120 h/month** (Low 60, High 250) | RDS restarts automatically after 7 days stopped; the schedule re-stops it |
| | | Storage gp3 | 20 GB (billed while stopped) | |
| | | Backup storage | 0 GB beyond free allowance | |
| S4 | Amazon CloudFront | Data transfer / requests | 1 GB, 50,000 requests | Staging distributions (`*.staging`, `app.staging`, `admin.staging`, `staging.`) |
| | | CloudFront Functions / KeyValueStore | ≤ 50,000 invocations; 1 staging store, reads ≤ 45,000 | Same rules as P4: one function per request at most; only the wildcard function reads the store |
| S5 | Amazon S3 | Storage / requests | 5 GB-month; 10,000 PUT; 20,000 GET | |
| S6 | Amazon CloudWatch | Logs / metrics / alarms | 0.5 GB logs; **2 metric-months** (the 9 non-canary metrics of §2d, sent only while staging runs: 9 × 120 h / 730 h = 1.5, rounded up; Low 1, High 4; was 6 with 35 metrics before D-91; staging has no canary, so no Synthetics metrics); **6 alarms** (§2d) | Metrics are charged pro rata by the hours they are sent (verify); alarms are charged whether or not data arrives. No canary on staging. Auto Scaling group metrics: no published charge (verify) |
| S7 | AWS KMS (staging) | Customer managed keys / requests | **1 staging key** (e.g. `menuly-staging`); 10,000 requests/month | Separate from the production key (D-80); same uses as P8. Requests while staging runs and during tests |
| S8 | Amazon SES | Emails | 200/month | |
| S9 | AWS Secrets Manager / Lambda | 1 secret; ~10 renewals/month | D-24c (separate staging secret and key, D-80) | |
| S10 | AWS CloudTrail (staging) | S3 data events | **Staging logs bucket only:** read-only `GetObject` on `cloudfront/` and `origin/` (and `cloudwatch/` from R21, negligible): **Expected 5,000/month** (Low 2,000, High 50,000) | D-89. Staging is stopped when idle, so its rollup runs and log volume are a fraction of production's. Not counted in P12b |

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

P5 60 GB-month (Expected) = photos 20–30 GB + noncurrent versions ≈ 5 GB + web bundles, error pages and fallback copy < 1 GB + CDN and origin logs 6–12 GB (1–2 GB/month kept 6 months) + CloudTrail files < 1 GB + canary artifacts < 1 GB (screenshots only on failure) + exports 3–10 GB ≈ 35–60 GB, rounded up.

In doc 10 §2 (corrected in R8) CloudTrail and log storage appear only in the observability line; before R8 they were also listed on their own rows.

## 2c. Account-level group

| # | Service | Input | Note |
|---|---|---|---|
| A1 | AWS Budgets | 2 budgets (production, staging), no budget actions | D-78; check whether budgets carry a charge |
| A2 | IAM Identity Center, IAM, GitHub OIDC | No charge | D-74 |
| A3 | AWS WAF, GuardDuty, Inspector, Config, Cost Anomaly Detection | **Not included** (deferred, D-24, D-76) | Priced only as toggles (§5) |

## 2d. Monitoring and edge inventory (counted once each)

**Custom metrics (production; each is one metric with the environment and Auto Scaling group as its only dimensions). Reduced from 38 to 12 by D-91 (R19):**

| Source | Metrics | Count |
|---|---|---|
| EMF (API and worker) | API 5xx count; API p95 latency; oldest job age; menu-consistency failures (publication failed without later success, propagation probe slow or failed, reconciliation mismatch) | 4 |
| CloudWatch agent | `mem_used_percent` (doc 09 §6); `disk_used_percent` (design §3.3) | 2 |
| Origin certificate days to expiry, emitted by the API (design §2.3) | | 1 |
| Menu fallback write failures (design §5.3; doc 09 `public_snapshot.fallback_write_failed`) | | 1 |
| Replacement run-record age (design §3.8.4) | Publisher not yet designed (see the note below) | 1 |
| CloudWatch Synthetics, one canary (doc 09 §5.5): default canary metrics, charged as custom metrics per the CloudWatch pricing page | `SuccessPercent`, `Duration`, `Failed` (dimension `CanaryName`) | 3 |
| **Total** | | **12** |

Dropped as metrics by D-91 and kept as structured log fields or ops-table rows (queried with saved Logs Insights queries or SQL, doc 09 §6.1): request counts and latency by route group, publications, job counts and failures, propagation probe timings, reconciliation results, logins and throttles. The EMF code publishes only the four metric names above; T4 checks the published metric count against this table.

**Canary metric configuration (to confirm when the canary is built):** the count of 3 assumes one canary that publishes only its default metrics. Synthetics can also publish optional metrics: per-step success and duration, HTTP 2xx/4xx/5xx and failed-request counts, and aggregated copies without the `CanaryName` dimension. Each one left on is another custom metric; per-step metrics for one step per pilot restaurant would add about 20. The canary's configuration therefore turns the optional metrics off, unless a later decision needs one, and the count is checked against the metrics the canary actually publishes.

Not entered as custom metrics (AWS-published metrics with no custom-metric charge): EC2, EBS, RDS, SES, CloudFront default metrics, Lambda (including the rotation function's errors), ECS service CPU and memory (Container Insights off), Auto Scaling group metrics (verify). Synthetics canary metrics **are** entered (above).

**Standard alarms (production): 12, per doc 09 §7.2 as amended by D-91 (R19; was 24):**

| Source | Alarms | Count |
|---|---|---|
| Doc 09 §7.2 | Public menu down (canary; missing data treated as failing, which replaces "canary no data"); API errors (replaces "public 5xx"); menu consistency (replaces propagation slow, reconciliation mismatch and publication failures); job backlog; RDS CPU; RDS free storage | 6 |
| Design §2.3 | Origin certificate days to expiry; rotation failure | 2 |
| Design §5.3 | Menu fallback write failed | 1 |
| Design §3.8.4 | Group capacity above 1 for 30 min; run record older than 60 min | 2 |
| Design §3.3 | Root disk above 75 % | 1 |
| **Total** | | **12** |

Removed as CloudWatch alarms by D-91 (handling in doc 09 §7.2): API latency, login failure spike, RDS connections, backups missing (now an RDS event notification to SNS), SES bounce and complaint, surplus CPU credit charges (AWS Budgets), log subscription errors (no subscription filter in phase 1).

Not CloudWatch alarms (counted as SNS messages in P13): notifications sent by the deploy and replacement workflows (failed or reconciled runs, A12 failure, deploy outage over 30 s or unmeasured), the boot script's `ABANDON` notice, RDS event notifications (backup category), and EventBridge rules on AWS events (for example a change to the origin secret's resource policy, design §2.3; no published charge for rules on AWS service events, verify). If T3 implements any of them as a CloudWatch alarm on a metric, add one alarm, and one custom metric if needed, per item.

**Staging alarms (6):** group capacity, run-record age, root disk, certificate days to expiry, rotation failure, fallback write failed. Staging has no canary and none of alarms 1–6 of doc 09 §7.2.

**Edge and other usage:**

| Item | Counted in | Rule that prevents double counting |
|---|---|---|
| CloudFront Functions invocations | P4 (production), S4 (staging) | At most one viewer-request function per request, so invocations ≤ requests of that environment |
| KeyValueStore reads | P4, S4 | Only the wildcard function reads the store, so reads ≤ wildcard invocations |
| Canary | Runs: P11 "Synthetics canary runs". Metrics: P11 "Custom metrics" (3 of 12). Logs: P11 "Logs ingested" and "Logs stored". Lambda: P17b. Artifacts: P5 storage and PUTs | Production only; each of the five costs in exactly one line. The canary alarm (public menu down, including missing data) is one of the 12 alarms; no other alarm is added |
| CloudTrail data events | P12b (production), S10 (staging) | Each environment's logs bucket in its own line; one trail |
| Route 53 | P6 only | One hosted zone for both environments; alias queries not entered |
| KMS | P8 (production key), S7 (staging key) | One key per environment |

**Inconsistency to resolve (reported, not decided):** the approved design (§3.8.4) alarms when the replacement run record exists for more than 60 min, but no component is designated to publish that age as a metric, and the deploy or replacement workflow cannot do it after it has been interrupted. Options for T3: a small scheduled function, or a periodic worker job, that reads the run record and publishes its age. The cost line here (one metric, one alarm, and for a scheduled function a few thousand invocations within P14 and P17) does not depend on the choice.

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
| KeyValueStore reads (wildcard share, ~90 %) | 1.1 M | 2.25 M | 7.2 M |
| Route 53 billable standard queries | 0.05 M | 0.1 M | 1 M |
| CloudTrail data events (production P12b / staging S10) | 20,000 / 2,000 | 45,000 / 5,000 | 450,000 / 50,000 |
| S3 storage | 35 GB | 60 GB | 120 GB |
| CloudWatch logs ingested | 1 GB | 3 GB | 10 GB |
| EC2 surplus CPU credits | 0 | 0 | 100 vCPU-h |
| RDS backup storage beyond free | 0 | 0 | 20 GB |
| Staging hours (EC2, RDS and the staging Elastic IP, D-91) | 60 h | 120 h | 250 h |
| Staging custom metric-months (S6) | 1 | 2 | 4 |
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
| CloudWatch free allowance | Whether the free custom metrics, alarms, logs and canary runs apply; the baseline still enters all 12 metrics, 12 alarms and 2,880 runs |
| KMS, Lambda, S3, SES, EventBridge free allowances | Whether each applies to this account and region; the baseline enters full requests and invocations (P8, S7, P17, P17b) |
| New-account credits or free plan | Whether the account has credits; record them but **exclude** them from the comparison, because they expire |
| Data transfer out to internet | Monthly free allowance across services |

**Zero published price (not free tier, not entered):** Route 53 alias queries to CloudFront; ECS on the EC2 launch type; the first copy of CloudTrail management events; ACM public certificates used with CloudFront; S3 gateway endpoint; S3 to CloudFront data transfer; Auto Scaling group metrics (verify). These are absent from the baseline because their price is zero, not because of a free allowance.

---

## 7. Result sheet (R19 inputs, 2026-12-11; accepted by the founder, R20)

Figures are USD/month: the calculator estimate plus the lines it cannot take or prices net of a free allowance, priced from the AWS Price List API (results §3). Line-level detail, the reconciliation and the deviations from §1 are in [`v1-calculator-results.md`](v1-calculator-results.md). The R18-input run (Expected total 120.35) is superseded (results §8).

| Group | Doc 10 estimate (USD/month) | Calculator Low | Calculator Expected | Calculator High | Notes |
|---|---|---|---|---|---|
| Production | ≈ 55–73 revised for D-91 (≈ 79–103 before R19) | 52.82 | 60.19 | 94.10 | Calculator alone 52.31 / 59.15 / 85.61. Expected inside; Low 4 % below; High 29 % above (stress scenario: 3× traffic, 10 GB logs, CPU credits) |
| Staging (stopped when idle) | about 11–22 revised for D-91 (≈ 15–30 before R19) | 10.76 | 13.31 | 18.91 | Calculator alone 10.35 / 12.60 / 17.50, plus the staging Elastic IP for the running hours (M13) |
| Account-level | ≈ 0 | 0.00 | 0.00 | 0.00 | Not entered (two budgets without actions assumed free; verify) |
| **Total** | **≈ 66–95** revised (≈ 94–133 before R19) | **63.58** | **73.50** | **113.00** | Calculator alone 62.66 / 71.76 / 103.12. Saving from D-91: 45.28 / 46.85 / 50.13 |
| Of which CloudTrail S3 data events (P12b production + S10 staging, D-89) | — | 0.02 | 0.05 | 0.50 | Shown for information; included in the group totals above, once each |
| Free tier effect (§6) | — | — | about −17 (indicative, unverified) | — | Outside the baseline; not used in the comparison with doc 10 (results §5) |

| Evidence | Value |
|---|---|
| Calculator shareable link | Low https://calculator.aws/#/estimate?id=07fb0c5e47da79aeaf7e76b0040b7b59c3d9d8af · Expected https://calculator.aws/#/estimate?id=5db7ce5703cd21173289981ee09ede2aa2b16857 · High https://calculator.aws/#/estimate?id=b6195c9f081476bed38690ae2aafd88af78235f0 (public links; expire after one year) |
| Export file (CSV/PDF) stored at | `docs/prep/v1-evidence/r19-inputs/Menuly-V1-{Low,Expected,High}.{csv,pdf,json}`, checksums in `docs/prep/v1-evidence/r19-inputs/SHA256SUMS` |
| Date run | 2026-12-11 |
| Run by | Claude, automated through the calculator's web interface, for the founder; no AWS account used |
| Differences > 20% from doc 10, with cause | Production High +29 % over the revised 73 (stress scenario); CloudFront High +237 % over 8 (traffic); Expected total 22 % below the pre-R19 lower bound 94 (intended effect of D-91); Route 53 −46 % and ECR −40 % (small absolute amounts). Results §4.1 |
| Founder decision on the result | **Accepted** on 2026-12-11 (R20): V1 passed. T3 still needs separate authorization |

The 20% line above is only a prompt for explanation, not an acceptance rule; the acceptance threshold is the founder's decision.
