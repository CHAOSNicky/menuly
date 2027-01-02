# 10 — AWS Infrastructure (Lean Phase 1, below ₹4,000/month)

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative). This document describes **D-95**: total AWS cost below ₹4,000 a month, production only, everything a browse-only digital menu does not need in phase 1 left out; downtime and very low latency are accepted. The founder accepted the QR-6 availability risk of §7.

**V1 passed** (AWS Pricing Calculator for this configuration: ≈ ₹2,380 a month with GST, [`../prep/v1-d95/`](../prep/v1-d95/README.md)). Results of the other gates: register §2.1. What runs in production: [`STATUS.md`](STATUS.md).

**Region:** AWS Mumbai `ap-south-1` (D-59). **All figures are estimates** (USD per month, on-demand unless stated, before 18 % GST); unit prices come from AWS Pricing Calculator runs for `ap-south-1` where available, otherwise from general AWS pricing knowledge, marked ≈.

## 0. Decision (D-95) and estimate

**What phase 1 runs:** one small server and one storage bucket.

| Part | Choice |
|---|---|
| Environments | **Production only** in AWS. No staging environment. Development and tests run locally (docker compose, SeaweedFS for S3, D-88) and in CI. Before the first restaurant goes live, the production environment is used for a **pre-launch rehearsal** with test data only; the validation gates V2–V6 run there (§6) |
| Compute | **One EC2 `t4g.small`** (2 vCPU burstable, 2 GiB, Graviton), Amazon Linux 2023 arm64, in a public subnet of one Availability Zone, with one **Elastic IP**. 30 GB gp3 root volume (encrypted) and a 2 GiB swap file. Upgrade path: `t4g.medium` (still below the target, §3) if V3 shows memory or CPU pressure |
| Processes on the instance | **Caddy** (HTTPS, static files, reverse proxy), the Go **API** and **worker** (one binary, two systemd services; Unix users `menuly` for the API, `menuly-worker` for the worker and `menuly-migrate` for the migration step, each mapped to its own database roles by peer authentication, runbook `infra/README.md`), **PostgreSQL 17** from the Amazon Linux repository (16 if 17 is not packaged; verified in V2), listening only on its local Unix socket. No containers, no ECS, no load balancer |
| HTTPS | **Caddy with Let's Encrypt.** Certificates for `menuly.co.in`, `app.` and `admin.` by the HTTP challenge; restaurant subdomains (`{slug}.menuly.co.in`) by Caddy's on-demand TLS, allowed only for slugs the API confirms (an internal `ask` endpoint). Certificates and keys stay on the instance disk, readable only by the Caddy user; never in GitHub (D-87). No CloudFront, no ACM |
| Database | PostgreSQL on the instance. **Hourly `pg_dump` to S3 kept 14 days** and a **daily EBS snapshot kept 7 days** (Data Lifecycle Manager). RPO ≤ 1 h, RTO ≤ 4 h (D-27) |
| Files | **One private S3 bucket** (block public access, versioning, SSE-S3) for photo originals, masters and renditions (`media/`, with unvalidated uploads in `media/quarantine/` for 1 day), database dumps, log archives, release packages, reports and CloudTrail files. Published renditions are also written to the instance disk, where Caddy serves them; S3 is the source of truth and the disk copy is rebuilt from it after a restore. S3 gateway endpoint (no charge) |
| Secrets | **SSM Parameter Store `SecureString`** with the AWS-managed key (no customer-managed KMS key, no Secrets Manager). The instance role reads only `/menuly/production/*` |
| Deploys | GitHub Actions (OIDC, manual approval in the protected `production` environment) builds an arm64 release package, uploads it with its SHA-256 to S3 and runs the SSM document `Menuly-Deploy` on the instance: download, verify, migrate (expand/contract), switch, restart, check `/health/ready`, switch back on failure. **A few seconds of downtime per deploy is accepted.** Rollback = deploy an earlier release (D-75) |
| Recovery | EC2 automatic recovery on a failed system status check, reboot on a failed instance status check (two CloudWatch alarms). Loss of the instance or its volume: rebuild with OpenTofu, restore the latest dump, re-sync the media copy, deploy the last release (runbook in `infra/README.md`). **Downtime during recovery is accepted** |
| Patching | `dnf-automatic` installs security updates daily; a weekly window (Sunday 03:30 IST) reboots only when an update needs it |
| Monitoring | The Lambda uptime check every 5 min (D-92 item 1, kept) with one metric and one alarm; two EC2 status alarms; an on-instance check every 15 min (disk, memory, failed services, backup age, certificate expiry) that emails through SNS; AWS Budgets. **No CloudWatch Logs for the application** (§4.4) |
| Logs | Application and Caddy access logs in journald and files on the instance (14 days), plus a **daily compressed upload to S3 kept 180 days** in `ap-south-1` (D-49, CERT-In). CloudTrail: one management-events trail and read-only `GetObject` data events on the `logs/` prefix only (D-89) |
| Infrastructure code | OpenTofu: a `bootstrap` stack (state bucket) and one `production` stack. State in S3 with SSE-S3 and versioning; it holds no secret (the database password is generated on the instance) |
| Commitment | A **1-year EC2 Instance Savings Plan, no upfront**, for the `t4g.small` at pilot launch, after V3 confirms the size (about 62 USD over 12 months). No other commitment |

**First estimate (Expected pilot usage for 10 restaurants, §1).** The accepted AWS calculator figure is ≈ 20.2 USD ≈ ₹2,380 a month with GST (V1).

| Line item | USD/month |
|---|---|
| EC2 `t4g.small` with the 1-year Savings Plan (0.0071/h; On-Demand 0.0112/h = 8.2) | 5.2 |
| gp3 root volume 30 GB | 2.7 |
| Elastic IP (public IPv4, 730 h) | 3.65 |
| EBS snapshots, daily, 7 kept (incremental, ≈ 10 GB billed) | ≈ 0.5 |
| Data transfer out to the internet, 36 GB (10 restaurants, D-92 page-weight budget) at ≈ 0.109/GB | ≈ 3.9 |
| S3 Standard ≈ 34 GB (photos ≈ 25, dumps ≈ 2, logs ≈ 5, releases ≈ 2) + requests | ≈ 1.0 |
| Route 53 hosted zone + queries | ≈ 0.6 |
| SES | ≈ 0.1 |
| CloudWatch: 3 alarms, 1 custom metric, uptime function logs (7 days) | ≈ 0.7 |
| Lambda + EventBridge Scheduler (8,640 checks) | ≈ 0.05 |
| SNS email, SSM Parameter Store standard, AWS-managed KMS keys, Data Lifecycle Manager, CloudTrail management trail (first copy), Budgets (1) | ≈ 0 |
| CloudTrail `GetObject` data events on `logs/` | ≈ 0.01 |
| **Total, Expected (first estimate)** | **≈ 18.4 USD ≈ ₹2,170 with 18 % GST at ₹100/USD** |

| Case (first estimate) | USD before GST | ₹ with GST |
|---|---|---|
| Expected, Savings Plan (above) | ≈ 18.4 | ≈ 2,170 |
| Expected, On-Demand (before the Savings Plan) | ≈ 21.4 | ≈ 2,530 |
| High (double traffic and storage), Savings Plan | ≈ 23.3 | ≈ 2,750 |
| Upgrade to `t4g.medium` (Savings Plan ≈ 0.0142/h), Expected | ≈ 23.6 | ≈ 2,780 |
| **Target ceiling (D-95)** | **≤ 33.9** | **< 4,000** |

The planning rate is **₹100/USD** with **18 % GST** (D-95). Free tiers stay outside the baseline (the always-free 100 GB/month of data transfer out would remove the transfer line entirely).

## 1. Workload assumptions (pilot, 5–10 restaurants; sized for 10)

| Item | Assumption |
|---|---|
| Public menu traffic | ~300 menu visits per restaurant per day; ≤ 400 KB transferred per visit (D-92 item 3); 3.6 GB per restaurant a month, 36 GB/month Expected for 10 restaurants |
| Dashboard traffic | A few hundred API requests per restaurant per day |
| API | Go binary; ≈ 150–250 MB resident |
| Worker | Menu pages with Go decoders and PDFium, the small pictures of dish photos with Go decoders and libwebp translated to Go (photos up to 50 MP), one heavy job at a time and beside it one render of a live menu (doc 03 §9), memory-capped by systemd; the largest consumer. Measured peak for menu pages: 813 MB of the 900 MB, with `GOMEMLIMIT=700MiB`. A first render of 300 dishes in four languages that copies 300 photos added at most 28 MB to the process, on a development machine; a render beside a menu page is not measured on the server. A batch of 60 dish photos (40 of 12, 15 of 24 and 5 of 48 megapixels, storage left out) took 2 min 41 s and at most 498 MB on one CPU of a development machine, not the server |
| Database | < 2 GB data; `shared_buffers` 256 MB; ≤ 20 connections |
| Storage | ~20–25 GB of photos for 10 restaurants (originals, masters, renditions) in S3; renditions (≈ 3 GB) also on the instance disk |

Memory on `t4g.small` (2 GiB plus 2 GiB swap): PostgreSQL ≈ 400 MB, API ≈ 250 MB, Caddy ≈ 50 MB, OS ≈ 300 MB, worker capped at 900 MB. V3 measures it with the D-83 photo batch; if the batch or the API p95 fails, the instance moves to `t4g.medium` (§3, still below the target).

## 2. Architecture

```
Visitors and restaurant users ──HTTPS──► Elastic IP ─► EC2 t4g.small (ap-south-1a, public subnet)
                                                         ├─ Caddy :80/:443  (Let's Encrypt, static files, reverse proxy)
                                                         │    ├─ menuly.co.in        main site, /q/{code} → API
                                                         │    ├─ app. / admin.       dashboards (SPA files) + /api → API
                                                         │    ├─ {slug}.menuly.co.in public menu app + snapshot API
                                                         │    └─ /media/*            published renditions from disk
                                                         ├─ menuly serve   (API, 127.0.0.1:8080)
                                                         ├─ menuly worker  (jobs, 127.0.0.1:8081 health)
                                                         └─ PostgreSQL 17  (Unix socket only)
                                     S3 bucket (private) ◄── gateway endpoint: media, dumps, logs, releases
                                     SSM Parameter Store, SES, SNS ◄── over the internet gateway
GitHub Actions ──OIDC──► S3 releases/ + SSM Run Command (Menuly-Deploy)
EventBridge Scheduler ─► Lambda uptime check (every 5 min) ─► metric ─► alarm ─► SNS email
```

| Topic | Design |
|---|---|
| Network | One VPC (`10.20.0.0/16`), one public subnet in `ap-south-1a`, internet gateway, S3 gateway endpoint. No NAT gateway, no private subnets, no interface endpoints. Security group: inbound TCP 80 and 443 from anywhere (IPv4); nothing else; no SSH (Session Manager instead) |
| Instance hardening | IMDSv2 required with hop limit 1; encrypted root volume; SSM agent; SELinux as shipped; automatic security updates; services run as dedicated non-root users with systemd sandboxing (`ProtectSystem`, `NoNewPrivileges`, `PrivateTmp`) |
| Instance role | Read `/menuly/production/*` parameters; read/write only the bucket prefixes it needs (`media/`, `backups/db/`, `reports/`, write `logs/`, read `releases/`); `ses:SendEmail` from the verified domain; `sns:Publish` to the alerts topic; SSM managed-instance permissions. API and worker share it (no per-process roles without containers): accepted risk §7 |
| Hostnames (D-01) | `menuly.co.in` (main site and `/q/{code}`), `app.menuly.co.in`, `admin.menuly.co.in`, `{slug}.menuly.co.in`. Route 53 `A` records for the apex, `app`, `admin` and the wildcard `*` all point to the Elastic IP. No staging hostnames (none). Retired slugs: before serving the public-menu app, Caddy asks the API (`/internal/host-check`, `forward_auth`), which answers `301` to the current host (D-02) |
| Caching | No CDN. Hashed static assets and content-addressed renditions: `Cache-Control: public, max-age=31536000, immutable`. Menu snapshot JSON: `public, max-age=30` with an `ETag`, so a publish or fast update reaches visitors within the 60 s target (doc 08) without any purge. Compression by Caddy (zstd, gzip) |
| Error page (D-85) | When the API does not answer, Caddy serves the static error pages (`static/error-pages`) for dashboard and menu hosts. When the whole instance is down, visitors see a browser connection error: accepted |
| Email | SES in `ap-south-1`, domain identity with DKIM, SPF and DMARC in Route 53 |
| Uptime check | The Lambda function from D-92 item 1 (Go, `provided.al2023`, arm64): every 5 min it requests `/q/{code}` (expects a 302 to the restaurant's host) and the menu snapshot (expects the restaurant name) for every pilot restaurant, retries once, and publishes `UptimeFailingRestaurants`. Alarm: ≥ 1 in 2 of 3 periods, missing data breaching |

## 3. Cost notes

- **Target (D-95):** the whole AWS bill, including GST, stays **below ₹4,000 a month** at Expected usage, at ₹100/USD: **≤ 33.9 USD before GST**. The accepted AWS calculator figure (≈ 20.2 for 10 restaurants; first estimate ≈ 18.4) leaves room for traffic growth and the `t4g.medium` upgrade.
- **AWS Budgets:** one monthly cost budget of **33 USD** (pre-tax amounts), alerts at 50 % actual (≈ the Expected bill, early warning), 80 % actual and 100 % forecast, to the alert address (D-47).
- **Savings Plan:** bought at pilot launch after V3; if V3 moves the instance to `t4g.medium`, the plan is bought for that size instead.
- **What would raise the bill:** traffic far above the page-weight budget (≈ 0.11 USD per extra GB), photo storage growth (0.025 USD/GB), a second instance, or re-adding a CDN, a managed database or staging. Each is a phase-2 decision (§8).

## 4. Operations

### 4.1 Deploy and rollback

1. A merge to `main` passes CI. The *Release* workflow builds the Go binary (`GOOS=linux GOARCH=arm64`), the three web apps and the static pages into `menuly-<git sha>.tar.zst`, writes its SHA-256 and uploads both to `s3://<bucket>/releases/`.
2. *Deploy* (manual dispatch, protected `production` environment with the founder's approval, P9) runs `Menuly-Deploy` with the release ID through SSM Run Command.
3. On the instance: download, verify the SHA-256, unpack to `/opt/menuly/releases/<id>`, take a database dump, run `menuly-db-setup` (database roles and peer mappings, D-95), run `menuly migrate up` as the OS user `menuly-migrate` (expand/contract, D-75), point `/opt/menuly/current` at the new release, restart `menuly-api` and `menuly-worker`, and require `/health/ready` within 60 s. On failure it points back to the previous release, installs that release's Caddyfile, restarts and fails the run.
4. Downtime is the restart (expected a few seconds), accepted (D-95). After readiness the deploy records the `release.deployed` event (doc 09 §4.10, F4); the command connects as `app_tenant`, so the API and the deploy never use the BYPASSRLS role `app_platform` (only the worker and the `menuly admin` commands do); if recording fails, the run logs it and alerts, and the release stays live. The deploy records the release ID and duration in the run summary. Details: [`../infra/README.md`](../infra/README.md).
5. **Rollback:** *Deploy* with an earlier release ID (from T6 on, the T5 release or later: a release from before T5 opens `app_platform` in the API, which the D-75 contract step removed; [`../infra/README.md`](../infra/README.md)). The last 5 releases stay on disk; packages stay in S3 for 180 days. The database is never rolled back; a bad migration is fixed forward.

### 4.2 Backups and restore (D-27)

| What | How | Kept |
|---|---|---|
| Database | `pg_dump -Fc` every hour by a systemd timer and before every migration, uploaded to `backups/db/`; failure emails through SNS; the on-instance check alerts if the newest dump is older than 2 h | 14 days (S3 lifecycle); monthly long-term copy under `reports/archive/db/` (doc 09 §8.2) |
| Whole volume | Daily EBS snapshot by Data Lifecycle Manager | 7 snapshots |
| Photos | S3 versioning; previous versions expire after 30 days | Current versions indefinitely (D-31) |
| Release packages | `releases/` | 180 days |

**Restore drill (V5):** restore the latest dump into a scratch database on the instance (or locally), check row counts and the `rlscheck`, record measured RPO and RTO; before launch and then quarterly.

### 4.3 Recovery

| Failure | What happens | Expected time |
|---|---|---|
| Process crash | systemd restarts it (`Restart=on-failure`) | Seconds |
| Instance status check fails | CloudWatch alarm reboots the instance and emails | ≈ 5 min |
| Hardware or system status check fails | EC2 automatic recovery moves the instance to new hardware with the same volume and Elastic IP | ≈ 10 min |
| Volume or instance lost | Rebuild with OpenTofu (`-replace`), restore the newest dump, `aws s3 sync` the renditions, deploy the last release, Caddy re-issues certificates | ≤ 4 h (RTO) |
| Data corruption | Restore an earlier hourly dump (14 days) or an EBS snapshot (7 days) | ≤ 4 h |

### 4.4 Logs, alerts and audit

- Application logs are structured JSON to journald; Caddy writes JSON access logs without client IP addresses, ports, `X-Forwarded-For` or query strings, those of a redirect's address included (a `format filter`). Both are kept 14 days on the instance and uploaded daily, compressed, to `logs/` (180-day lifecycle) for D-49. Searching: `journalctl` and `jq` on the instance through Session Manager; for older days, download from S3. No CloudWatch Logs, no Logs Insights (phase 2).
- **Alerts (5):** uptime alarm; instance status alarm (reboot); system status alarm (recover); the on-instance check (`menuly-watch`, every 15 min: disk > 80 %, available memory < 10 % for 15 min, a failed systemd unit, newest dump older than 2 h, a certificate expiring within 14 days, API 5xx above 1 % in 15 min, and application log lines carrying an `alert` field such as `menu-consistency` or `job-backlog`; each problem emailed at most once every 6 h; doc 09 §7.2); AWS Budgets. All go to the dedicated alert address with high-priority push (D-47).
- **Audit:** CloudTrail event history (90 days, management events) plus one trail to S3 for management events and `GetObject` on `logs/` (D-89: the archives contain the IP addresses of dashboard users from the authentication logs); trail files kept 1 year under `cloudtrail/`. Application audit trails stay in PostgreSQL (`audit_logs`).

### 4.5 Patching and access

- `dnf-automatic` applies security updates daily; a weekly timer reboots on Sunday at 03:30 IST only when `needs-restarting -r` says so. Caddy and PostgreSQL minor updates come from the same repository; PostgreSQL major upgrades are a planned task.
- People reach the instance only through **SSM Session Manager** (IAM Identity Center users with MFA, D-74); no SSH keys, port 22 closed.
- Dependencies: Dependabot and `govulncheck` in CI (D-76).

### 4.6 Setup facts

- The GitHub OIDC trust names the owner and the repository with their IDs, the subject GitHub sends (`infra/stacks/`).
- `menuly-db-setup` and the user data install `postgresql17-contrib` (`citext`).
- `app.` and `admin.` use `tls force_automate`; the on-demand wildcard `*.menuly.co.in` covers them too.
- The smoke test retries for about two minutes.
- The uptime function package is reproducible (`-buildvcs=false`), and the provider lock files carry the checksums for every platform.
- SES has production access.

## 5. Security summary

| Area | Control |
|---|---|
| Exposure | Only ports 80 and 443; HTTP redirects to HTTPS; HSTS on all hosts; database not on the network |
| TLS keys | Generated and kept by Caddy on the instance (`/var/lib/caddy`, mode 0700); never in GitHub, OpenTofu state or S3 (D-87) |
| On-demand TLS abuse | Caddy asks the API before issuing a certificate; only existing restaurant slugs (and retired slugs that redirect) are allowed; Let's Encrypt rate limits (50 certificates per registered domain per week) cover 5–10 restaurants with wide margin |
| Secrets | SSM `SecureString`; the database password is generated on the instance at first boot and stored there and in SSM, never in OpenTofu state |
| Tenant isolation | PostgreSQL row-level security (doc 05) |
| Identity | IAM Identity Center with MFA for people; GitHub OIDC role limited to the release prefix and the `Menuly-Deploy` document on the production instance (D-74) |
| Rate limiting | In the application; WAF deferred (no edge) |

## 6. Technical validation checklist (gate V2; also V3–V6) — not completed

Executed during the **pre-launch rehearsal** on the production environment with test data, before the first restaurant goes live. Each check needs evidence (log, timing, screenshot) recorded with the gate.

| # | Check | Gate |
|---|---|---|
| 6.1 | OpenTofu creates the environment from scratch; user data installs Caddy, PostgreSQL, the services and timers; a second `tofu plan` is empty | V2 |
| 6.2 | Caddy obtains certificates for the apex, `app.` and `admin.`, and on demand for a test restaurant slug; refuses an unknown slug; renews (forced) without a restart | V2 |
| 6.3 | Only 80/443 reachable from outside; PostgreSQL not reachable; IMDS hop limit 1; Session Manager works and SSH does not | V2 |
| 6.4 | Deploy, rollback to the previous release, and a deliberately failing release that switches back by itself; deploy downtime recorded (no pass limit) | V6 |
| 6.5 | D-83 photo batch ≤ 15 min and API p95 < 1.5 s during the batch (k6 at 5 requests/s against the instance), with PostgreSQL on the same instance; memory and swap recorded | V3 |
| 6.6 | QR-4 page budget on the public menu (150 and 300 items) served by Caddy | V3 |
| 6.7 | Reboot, a forced instance-status alarm (reboot action) and a full rebuild from OpenTofu with restore from S3; rebuild time within the 4 h RTO | V4 |
| 6.8 | Hourly dump and daily snapshot exist; restore drill measures RPO ≤ 1 h and RTO ≤ 4 h | V5 |
| 6.9 | Uptime check detects a stopped API, a broken snapshot and a wrong restaurant name; alarm fires on missing data; `menuly-watch` alerts on a filled disk and a stale dump | V2 |
| 6.10 | Daily log upload reaches `logs/`; CloudTrail records a `GetObject` on `logs/` and nothing for other prefixes | V2 |
| 6.11 | The first month's bill (Cost Explorer) stays below the ₹4,000 target | Pilot |

## 7. Residual risks (input to gate V7; not completed)

| Risk | Effect | Mitigation |
|---|---|---|
| One instance, one AZ, everything on it | Any instance failure stops menus, QR links and dashboards until recovery (minutes for reboot or recovery, up to 4 h for a rebuild) | Accepted (D-95: downtime is not a concern for phase 1); automatic recovery, reboot alarm, rebuild runbook, uptime alarm |
| Database on the instance | Volume loss loses data since the last hourly dump; the database competes with the worker for memory and CPU | Hourly dumps and daily snapshots (RPO ≤ 1 h); worker memory cap; V3; `t4g.medium` upgrade path; RDS is the phase-2 option |
| No staging | A change reaches production after local and CI tests only | Expand/contract migrations, automatic switch-back on a failed readiness check, quick rollback, deploys outside support hours for risky changes; a restored dump can be used locally to rehearse migrations |
| No CDN | Visitors far from Mumbai see more latency; no edge caching or shielding | Accepted (D-95); pilot is in Bengaluru; long-lived caching of static files and renditions; compression |
| No menu fallback during an outage | A public menu and its QR link fail while the instance is down | Accepted (D-95) |
| Availability target QR-6 (≥ 99.5 % a month, D-65) | About 3.6 h of downtime a month is allowed; one full rebuild (up to 4 h) would miss it. The 4 h is the RTO ceiling, not the expected work: the technical steps (OpenTofu replace, first-boot installs, deploy, restore of a < 2 GB dump, photo re-sync, certificates) take roughly 30–60 min; the rest is a margin for noticing the alert (for example at night), diagnosing and deciding | **Accepted by the founder.** Reboot and automatic recovery take minutes; a miss is recorded and reviewed with the founder (doc 08) |
| API and worker share the instance role | A compromised process could use the other's AWS permissions | The role is narrow (one bucket's prefixes, one parameter path, SES, SNS); separate Unix users and systemd sandboxing |
| On-demand TLS | Certificate issuance depends on Let's Encrypt being reachable on first visit to a new restaurant subdomain | Caddy issues the certificate when the restaurant is created (warm-up request in the onboarding checklist) |
| Burstable CPU | Credit exhaustion during photo batches slows everything | Worker runs one heavy job at a time, and beside it one render, at low priority (`Nice=10`); V3 with an empty credit balance |
| 1-year Savings Plan | Paid for 12 months even if the pilot stops | Small (≈ 62 USD); bought only after V3 |
| WAF deferred | No managed rules | In-app rate limiting; revisit after the pilot |

## 8. Not in phase 1, and the phase-2 path

| Not in phase 1 | Instead | Phase-2 trigger |
|---|---|---|
| Staging environment | Local and CI tests; pre-launch rehearsal | More engineers or frequent risky migrations |
| Managed database (RDS) | PostgreSQL on the instance, hourly dumps | Data volume, RPO below 1 h, or more than one instance |
| Containers (ECS, ECR, per-task roles) | systemd services, release packages in S3 | Several services or instances |
| CDN (CloudFront, ACM) | Caddy on the instance | Traffic outside India, or bandwidth cost above CloudFront's |
| Origin certificate in Secrets Manager | Caddy-managed Let's Encrypt certificates | Returns with a CDN |
| Zero-downtime instance replacement (Auto Scaling, cutover gate) | Automatic recovery, reboot alarm, rebuild runbook | A second instance |
| Public-menu fallback copy during outages | — (downtime accepted) | Returns with a CDN |
| Customer-managed KMS keys, Secrets Manager | AWS-managed keys, SSM Parameter Store | Compliance need |
| CloudWatch Logs and a larger metric and alarm set | journald + daily S3 upload; 1 metric, 3 alarms, on-instance check | Team size or incident volume |

## Sources

- Unit prices for EC2 `t4g.small`/`t4g.medium`, gp3, public IPv4, S3, Route 53, CloudWatch and Lambda in `ap-south-1`: from AWS Pricing Calculator runs; data transfer out and EBS snapshot prices from the AWS pricing pages (≈). The accepted calculator result is in [`../prep/v1-d95/`](../prep/v1-d95/README.md) (V1, passed).
- Caddy on-demand TLS: Caddy documentation (`on_demand_tls`, `ask`).
- Let's Encrypt rate limits: letsencrypt.org/docs/rate-limits.
- EC2 automatic recovery and the `recover`/`reboot` alarm actions: Amazon EC2 user guide.
