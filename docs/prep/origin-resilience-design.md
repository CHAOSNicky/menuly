# Origin resilience design: health, ECS operations, error pages, menu fallback, origin certificate

> **Superseded by D-95 (R27, 2026-12-11; confirmed by the founder in R28).** The founder asked for a total AWS cost below ₹4,000 a month without staging. The infrastructure this document describes (staging, RDS, ECS, CloudFront, Secrets Manager, CloudWatch Logs) is replaced by the single-instance design in [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md). This file is kept unchanged below as history; its statuses describe the time they were written. D-90 (approval of this design) is superseded; nothing in it was built.

**Status: APPROVED DESIGN** (amended for the staging Elastic IP by D-91, R19, and for staging on demand and a 10-release ECR window by D-92, R22: §1, §3.4). The founder approved the three mechanisms on 2026-12-11 (R14, D-90), as written at commit `f29e4f870738ee92cc49d1de807793e75f2847e3`. Approval covers the design only: it does not authorize T3, provisioning, production deployment or application feature development; nothing here is built on AWS; every assumption in §8 and every validation gate remains open until its test has passed. Prepared 2026-12-10 after the founder's answers on the doc 10 §6 desk review (R6) and its open items (R7); revised 2026-12-11 for the founder's review questions (R8) and decisions R9 (CloudTrail data events kept, D-89; D-82 extended to planned replacements); planned-replacement guarantees added for the founder's final review (§3.8, R10); network-interface rule for the Elastic IP move and the deploy outage budget and its measurement clarified (§3.8.3, §3.9, R11); polling deadline for the old instance's new address, interruption formula N − L, overlapping probe requests, image cache and cleanup, and the required T4 shutdown change (R12); interruption endpoints defined by send and completion times, with out-of-order handling, invalid runs and the early-fail boundary (§3.8.2, R13). Nothing here was provisioned or tested on AWS. **T3 was authorized on 2026-12-11 (R23)**; its implementation of these designs is in `infra/` and waits for T1 (AWS account, domain) before anything is applied.

- **Decided** (register `07-decision-register.md`): F1–F3 (D-81–D-83), error-page wording (D-85), Secrets Manager for the origin certificate and key (D-24c), ECS service-update deploys with the cost condition (D-75a), QR behaviour during an outage (D-86), SeaweedFS for local development only (D-88), the ≤ 30 s limit for deploys **and planned replacements** with the old instance serving until the new one is ready (D-82, amended R9), scoped CloudTrail data events on the CDN and origin logs (D-89).
- **Approved by the founder (D-90, R14)**: the three mechanisms in this document. **[R]** now marks approved design that is not yet built or provisioned; values marked provisional or proposed (for example the step 9b polling deadline) are settled from staging evidence as the text describes. The mechanisms: (1) ECS operations and readiness-gated replacement (§3), (2) error-page hosting (§4.2), (3) public menu fallback (§5). §8 lists what approval would and would not cover, and the assumptions still to verify.

**Built in the repository (no infrastructure):** `/health/live` and `/health/ready` with `menuly healthcheck live|ready` (§3.1); the static error pages and their CI check (§4.1); a CI check that rejects private keys (§2.5).

---

## 1. Founder decisions applied

| Ref | Decision | Recorded as |
|---|---|---|
| F1 | API and worker run as two **ECS tasks on the EC2 instance** (ECS on EC2, no Fargate, no load balancer), each with its own IAM task role; IMDSv2 required with hop limit 1 so containers cannot use the instance role | D-81, Confirmed |
| F2 | Deploys may cause a **brief dashboard outage** if the measured outage is **≤ 30 s**; if longer, a local switch is built (§3.7). **R9:** the same ≤ 30 s limit applies to **planned instance replacements**; the old instance keeps serving until the replacement is healthy and ready, and a replacement that cannot meet the limit is rolled back, not completed (§3.5). Public menus are covered by §5 throughout | D-82, Confirmed (amended R9) |
| F3 | Replacement ≤ 10 min, 60-photo batch ≤ 15 min, API p95 < 1.5 s during the batch, measured under the conditions in §6 | D-83, Confirmed (pass/fail) |
| R7 #3 | Deploys by ECS service update to a digest-pinned task definition; migrations as a one-off ECS task; SSM Run Command only for operations and checks (§3.3). All other D-75 terms unchanged | D-75a, Confirmed with the cost condition below |
| R19 item 6 | **Staging only:** the staging Elastic IP is **allocated when staging starts and released when it stops**, so it is not billed while staging is stopped. The start step allocates the address, tags it (`menuly:env=staging`, `menuly:role=origin`), associates it with the running instance and updates the `origin.staging.` A record (short TTL, for example 60 s) before the readiness checks; the stop step releases it after the instance stops. Workflows and IAM policies find the staging address by these tags instead of a fixed allocation ID (IAM scoped by the tags; T3). While staging runs, the readiness-gated reassociation (§3.5 step 8, D-84) and the V4 rehearsals are unchanged. CloudFront reaches the new address once the DNS record's TTL has passed after a start. Production is unchanged: its Elastic IP stays allocated | D-91 (amends D-24b and, for staging, D-90) |
| R22 (D-92) | **Staging on demand:** staging's compute, root volume, RDS instance (restored from the latest staging snapshot), alarms and Elastic IP are created by OpenTofu when staging is needed and destroyed when idle after a final snapshot (last 2 kept). The R19 start and stop steps become the create and destroy steps; replacement rehearsals (V4) and deploy measurements (V6) run while staging exists, as before. **ECR keeps the last 10 release images** (§3.4) | D-92 (amends D-24b and D-90) |

**Cost condition (D-75a): ECS must not cost more than plain EC2.** The AWS ECS pricing page states there is no additional charge for the EC2 launch type; you pay for the EC2 instances, EBS volumes and public IPv4 addresses you create (checked 2026-12-10). To keep it that way:
- EC2 launch type only: no Fargate, no ECS Managed Instances (they add a fee on top of EC2), no load balancer, no capacity provider.
- CloudWatch Container Insights **off**; the doc 09 metrics and logs are enough.
- ECS-optimized Amazon Linux 2023 AMI (no AMI charge). Its default root volume is 30 GiB, so the root volume is 30 GiB in production and staging.
- **Bridge** network mode, not `awsvpc`: no extra network interfaces.
- The one real cost risk is capacity: the ECS agent uses memory and CPU on a 2 GiB `t4g.small`. V3 measures it; if it would force a larger instance, the condition fails and the choice returns to the founder.

---

## 2. Origin certificate and private key (D-87; Secrets Manager confirmed, D-24c)

### 2.1 Requirement

Store the origin TLS certificate and private key so that only the processes that need them can read them; never in GitHub, source code, images, OpenTofu state or logs.

### 2.2 Options compared (evaluation that led to D-24c)

| Criterion | SSM Parameter Store `SecureString` (D-24b before R7) | **AWS Secrets Manager** (chosen) |
|---|---|---|
| Size | Standard 4 KB (chain + key may not fit); advanced 8 KB at a small monthly charge | 64 KB: chain and key in one JSON secret |
| Restricting readers | Identity policies only; no resource policy on the parameter | **Resource policy on the secret** can deny every principal except the named roles, in addition to identity policies and the KMS key policy |
| Versions and rollback | Parameter history | Staging labels `AWSCURRENT` / `AWSPREVIOUS`: atomic switch to a renewed certificate and one-step rollback |
| Renewal | Custom job on the instance (needs Route 53 write access on the instance) | **Rotation function** (Lambda) on a schedule: the instance never holds Route 53 permissions |
| Audit | CloudTrail | CloudTrail; alarms on reads by unexpected principals are straightforward |
| Cost | Standard free; advanced parameter small monthly charge | Per secret per month plus API calls (one secret per environment); priced in V1 (P16) |

### 2.3 Design (D-24c; implementation details settled in T3)

1. **One secret per environment** (`menuly/<env>/origin-tls`), JSON `{ "certificate_chain": "...", "private_key": "..." }`, ECDSA P-256 key, encrypted with the environment's customer managed KMS key. The certificate names only the origin host (`origin.menuly.co.in`, `origin.staging.menuly.co.in`); §5.4 explains why the viewer `Host` is never forwarded, so no other name is needed.
2. **Reader:** only the **API task role** (the Go server terminates origin TLS itself; no proxy). The application reads the secret at start through the SDK, keeps it in memory, never writes it to disk or logs, and re-reads it every few hours so a renewal needs no restart. It is **not** injected as an environment variable (environment variables are visible to anyone who can inspect the container on the host).
3. **Writer:** only the **rotation function role**, which renews by ACME DNS-01 with Route 53 permission limited to TXT records for `_acme-challenge.<origin host>`, then writes a new version.
4. **Resource policy:** explicit deny of `GetSecretValue`, `PutSecretValue` and `UpdateSecret` for every principal other than those two roles; the KMS key policy allows `Decrypt` for the same roles only through Secrets Manager. Changing the resource policy needs a Platform Owner role and raises an alarm (CloudTrail → EventBridge → SNS).
5. **No key in GitHub or OpenTofu state:** OpenTofu creates the secret **without a value**; the first version is written by the rotation function. CI roles have no permission on the secret. The instance role has none either (§3.5).
6. **Monitoring:** days-to-expiry metric from the API and an alarm at 20 days; rotation failure alarm.
7. **Scope:** only the origin certificate and key are in Secrets Manager. Other application secrets and configuration stay in SSM Parameter Store (D-24b), read by each task with its own role.

### 2.4 Effect on V4

V4 checks: a replacement task reads the current version; a forced rotation is picked up without restart; any role other than the API task role (including the instance role and the worker task role) gets `AccessDenied`.

### 2.5 Repository guard (built)

`make secrets-scan` (run in CI) fails if any tracked file contains a PEM private-key header. It complements, and does not replace, GitHub secret scanning push protection, which can be enabled with P9.

---

## 3. Health endpoints, ECS operations and readiness verification (D-84, D-81, D-75a, D-82)

### 3.1 Endpoints (built)

| Endpoint | Returns 200 when | Used by |
|---|---|---|
| `GET /health/live` | The process is running and serving HTTP. No dependency checks | ECS container health check (`menuly healthcheck live`): ECS replaces a hung or crashed task. A database outage never causes restarts |
| `GET /health/ready` | Every critical dependency check passes (database ping, 2 s budget) **and** the process is not shutting down; otherwise 503 | Instance replacement and deploy verification (§3.6). Never includes error details; failures are logged |

In staging and production `serve` refuses to start without a database URL, so readiness always covers the database there.

**Listener [R] (T4):** in the T2 skeleton the endpoints share the only HTTP listener. When origin TLS is added, the public TLS listener (container port 8443, published as host port 443) serves only `/api/*` and `/q/*`, and the health endpoints move to a plain-HTTP listener bound to `127.0.0.1` inside the container and not published. `menuly healthcheck` already probes loopback only, so it keeps working, and nothing outside the container can reach the health endpoints.

### 3.2 ECS layout [R]

| Item | Setting |
|---|---|
| Cluster | `menuly-<env>`, one container instance |
| Instance | Auto Scaling group min = max = desired = 1, health check type EC2; launch template: ECS-optimized Amazon Linux 2023 arm64 AMI, `t4g.small`, IMDSv2 required, hop limit 1, gp3 30 GiB; exactly one network interface (the primary one) with one private IPv4 address and an auto-assigned public IPv4 address, no secondary interfaces or secondary private addresses (§3.8.3); user data joins the cluster, sets `ECS_IMAGE_PULL_BEHAVIOR=prefer-cached` for the ECS agent and runs the boot script (§3.5) |
| Placement | Launch type EC2; no capacity provider (managed scaling has nothing to do with one instance); no load balancer |
| `api` service | Desired count 1; bridge network mode; static port mapping host 443 → container 8443; task role `menuly-<env>-api`; memory hard limit 512 MiB; `stopTimeout` 30 s (the ceiling after which ECS kills the process, not the expected shutdown time: see the next row); container health check `menuly healthcheck live` every 10 s, timeout 3 s, 3 retries, start period 30 s |
| `api` graceful shutdown | On SIGTERM the process marks itself `draining` (readiness and `/api/ping` return 503), closes its listener so new connections are refused, closes idle keep-alive connections and lets requests in progress finish. Its own shutdown deadline is **10 s**; after it, remaining connections are closed and the process exits. **Required T4 change:** the T2 skeleton (`services/api/cmd/menuly/main.go`) waits up to **20 s** for `Shutdown`; T4 must change this to 10 s and add a test in which a request held past the deadline is closed at 10 s and the process exits by itself. V6 validates the implemented behaviour (§3.9). Expected shutdown time is **≤ 2 s**, because dashboard requests normally finish well within the 1.5 s p95 target (D-83). The 30 s `stopTimeout` is only reached if the process hangs, and a deploy that reached it would fail the 30 s limit by itself (§3.9) |
| `worker` service | Desired count 1; bridge, no published ports; task role `menuly-<env>-worker`; memory hard limit 1 GiB; `stopTimeout` 120 s (the ECS maximum) so a running image job can finish or be released for retry; liveness check through the same command (worker health listener added in T4) |
| `migrate` task definition | One-off task; command `menuly migrate up`; task role `menuly-<env>-migrator` (the only role that can read the migrator database credentials); memory 128 MiB |
| Deployment configuration (both services) | Minimum healthy 0 %, maximum 100 %: the old task stops before the new one starts (one instance cannot run two tasks on host port 443). Deployment circuit breaker **on, with rollback** |
| Logs | `awslogs` log driver to CloudWatch Logs (doc 09 §5.2) |
| Configuration and secrets | Each task reads its own SSM parameters (D-24b) and, for the API only, the origin secret (D-24c) at start with its task role; nothing is injected as an environment variable |
| Container credentials | Each task gets its role's temporary credentials from the ECS agent. IMDSv2-only with hop limit 1 stops bridge-mode containers from reaching the instance role; as a second layer the boot script adds the `DOCKER-USER` iptables rule that drops container traffic to `169.254.169.254` |

Memory: 512 + 1,024 + 128 MiB = 1,664 MiB must fit in what the instance registers with ECS (less than 2 GiB after the OS and the agent). V3 checks that the migration task can be placed while both services run; if not, the worker limit is lowered or the instance question goes back to the founder (cost condition).

### 3.3 Deployment of one release (D-75, D-75a, D-82)

1. A merge to `main` builds the image once and pushes it to ECR (scan on push, tag immutability); it is referenced only by digest.
2. Staging deploys automatically; production deploys the same digest after manual approval in the protected `production` environment (P9).
3. The workflow records the current `api` and `worker` task definition revisions (the rollback targets).
4. It registers new revisions of `api`, `worker` and `migrate` with the new digest.
5. **Pre-pull:** SSM Run Command runs the custom document `Menuly-PullImage` on the instance (digest parameter checked against a strict pattern), so the switch-over does not include the image download. Because the agent uses `prefer-cached` and images are referenced by digest, starting the new task makes no registry call; a digest cannot point to a different image. Before pulling, the document checks free space on the root file system and fails if less than 3 GiB is free, so the deploy stops here with the services untouched (image cache and cleanup below).
6. **Migration:** `ecs run-task` with `migrate`; the workflow waits for the task to stop and requires exit code 0. On failure the deploy stops and the services are untouched. Because migrations are expand/contract (D-75), the running version works with any migration that did apply.
7. **API switch:** `ecs update-service api` to the new revision. ECS stops the old task (SIGTERM: graceful shutdown as in §3.2, expected ≤ 2 s, bounded by the 10 s application deadline; `stopTimeout` 30 s is only the kill ceiling) and then starts the new task on host port 443. **The whole gap, from the old task's last ready answer to the new task's first ready answer through CloudFront, is the brief dashboard outage accepted by D-82** if it measures ≤ 30 s. Its components and how it is measured are in §3.9.
8. The workflow waits until ECS reports the service stable (task running, liveness healthy; the circuit breaker watches this phase).
9. **Readiness verification:** SSM Run Command runs `Menuly-ReadinessCheck` (§3.6) for the new task ARN, retrying for up to 60 s.
10. Only after the API is ready does the workflow update `worker` the same way (steps 7–8 with the worker's liveness check). A failed API deploy never touches the worker.
11. Smoke tests through CloudFront (staging: Playwright critical journeys, D-77; production: a short smoke set). The workflow records `release.deployed` with the interruption measured by the independent probe (§3.9) and its components, as V6 evidence for D-82.
12. **Image cleanup:** after a successful deploy the workflow runs `Menuly-PruneImages` (below).

**Image cache and disk [R].**
- `prefer-cached` only skips the registry when the image is already on the instance. **A new EC2 instance has no cached Menuly image and must still pull from ECR.** In an unplanned replacement that pull is part of the ≤ 10 min target (D-83, measured in V4). In a planned replacement, `Menuly-PullImage` pulls it at step 4, before the new instance takes any traffic. Deploys always pre-pull at step 5, so a pull is never inside the deploy outage.
- With `prefer-cached` the ECS agent's **automated image cleanup is disabled**, so images stay on the 30 GiB root volume (which also holds Docker's data) until something removes them.
- **Disk-usage monitoring:** the CloudWatch agent, already on the instance for memory metrics (doc 09 §6), publishes `disk_used_percent` for the root file system. Its only dimensions are the path and the Auto Scaling group name, so the metric continues across replacements (one custom metric per environment). An alarm at **75 % for 15 min** notifies through SNS. The free-space check in `Menuly-PullImage` (step 5) is the hard stop before a deploy could fill the disk.
- **Cleanup procedure (`Menuly-PruneImages`, custom SSM document):** run by the deploy workflow after step 11, and by an engineer through the same workflow when the disk alarm fires. It fails closed and removes nothing it cannot prove unused:
  1. The workflow builds the **keep list from ECS, not from the instance:** the image digests of the services' current `api`, `worker` and `migrate` revisions, and of the rollback targets recorded at step 3 of the latest successful deploy. Each digest is checked against `^sha256:[0-9a-f]{64}$`; at most 6 are passed. If ECS cannot be read or the list is empty, the run stops and nothing is removed.
  2. On the host, the document also keeps every image used by any container that exists, running or stopped (`docker ps -a`).
  3. It removes, one by one and without force, only images from the environment's Menuly ECR repository whose digest is in neither list. It never runs `docker system prune`, never uses `--force`, and never touches the ECS agent image, the `pause` image or images from other repositories.
  4. It reports the space freed and the images left; the workflow records them.
- A rollback to an older revision than the recorded rollback target (the manual `rollback` workflow, §3.4) first pulls that image with `Menuly-PullImage`, as a deploy does, so its pull is not inside the outage.
- The deploy workflow role may run `Menuly-PruneImages` under the same restrictions as the other two documents (§3.6).
- **V6 checks** (A18): after a cleanup, the current and rollback images are still present and a rollback to the recorded target starts without a registry pull (the new task has no pull time); an older image is removed; the disk alarm fires when its threshold is lowered temporarily on staging; a pull with less than 3 GiB free stops the deploy before step 6.

### 3.4 Rollback

| Trigger | What happens | Who |
|---|---|---|
| New task fails to start or keeps failing its liveness check | The ECS deployment circuit breaker marks the deployment failed and returns the service to the last completed deployment | ECS, automatic |
| Readiness not passed within 60 s, or the smoke test fails | The workflow sets the service back to the revision recorded in step 3, waits for stability, runs the readiness check again, raises an alarm and opens an incident record | Deploy workflow, automatic |
| Problem found later | A `rollback` workflow (manual dispatch, same production approval) pre-pulls the chosen earlier revision's image and sets `api` and `worker` to it; target ≤ 15 min (doc 08 drill 5, V6) | Engineer |

- **Database:** never rolled back by a deploy. Expand/contract means the previous version runs on the current schema; a bad migration is fixed forward, and data damage uses the PITR runbook (D-27).
- **Retention:** task definition revisions are immutable and kept. ECR keeps the last 10 release images (D-92; was 20), so the rollback window is the last 10 releases; the lifecycle rule must not delete an image that one of those revisions references.
- **Approved release:** the service's current task definition revision **is** the approved release. A replacement instance receives it from ECS. There is no separate release-digest parameter in SSM (this replaces the earlier [R] note under D-75 in doc 10 §11).

### 3.5 Instance replacement (D-84)

**Unplanned (instance failure):**
1. A failed EC2 status check makes the Auto Scaling group terminate the instance and launch a new one. ECS deregisters the old container instance and marks its tasks stopped.
2. A launch lifecycle hook holds the new instance in `Pending:Wait` (heartbeat timeout 15 min). The instance runs normally; only the traffic switch waits.
3. The ECS agent registers the instance; ECS starts `api` and `worker` from the services' current revisions (image by digest).
4. The boot script (root, on the host) first checks the cluster: if another ACTIVE container instance is still registered, this is a planned replacement and the script stops here, leaving everything to the replacement workflow below. Otherwise it waits for the local `api` task, then runs the readiness check (§3.6) every 10 s for up to 12 min.
5. **Ready:** it moves the Elastic IP to this instance (`AssociateAddress` with reassociation allowed). CloudFront's origin host name resolves to that address, so CloudFront needs no change. It then completes the lifecycle action with `CONTINUE`.
6. **Not ready in time:** it completes with `ABANDON`; the group terminates the instance and launches another, and an alarm fires. During a database outage this repeats until the database is back; public menus are served from the fallback (§5) meanwhile.

Timing (D-83, ≤ 10 min) is EC2 detection + boot and agent registration + image pull + start + readiness, measured in V4. An unplanned failure has no old instance left to serve traffic, so the ≤ 30 s limit cannot apply to it; the D-83 target does.

**Planned (new AMI, OS patches that need a reboot, instance type change) — D-82 as amended in R9:**

Rule: the old instance keeps serving all traffic until the new instance is healthy and ready. The only traffic interruption is the Elastic IP move, which must measure **≤ 30 s** on the independent probe. Otherwise the replacement is rolled back and is **not** a successful replacement.

A `replace-instance` GitHub Actions workflow drives every step (manual dispatch; production requires approval in the protected environment, P9). It shares one concurrency group with the deploy workflow, so a deploy and a replacement never overlap. It runs in the patch window outside support hours. Auto Scaling instance refresh is **not** used, because it would terminate the old instance on its own schedule rather than after the cutover gate. The guarantees behind each step (placement, cutover measurement, rollback protection, recovery from an interrupted run) are in §3.8.

*Preparation and temporary capacity:*

| Step | Action | State afterwards |
|---|---|---|
| 0 | Refuse to start if a run record exists (§3.8.4), the group is not 1/1/1, or the old instance has more than one network interface or more than one private IPv4 address (§3.8.3). Write the run record: run ID, old instance ID, Elastic IP allocation and association, launch template default version, `api` and `worker` revisions. Tag the old instance `menuly:replacement-role=old`. Set scale-in protection on it | Group 1/1/1, old instance protected, run record `phase=prepared` |
| 1 | New launch template version (new AMI or instance type) becomes the default | Old instance unchanged |
| 2 | `UpdateAutoScalingGroup`: **max 2, desired 2** (min stays 1) | The group launches one new instance; the launch lifecycle hook holds it in `Pending:Wait` |
| 3 | Record the new instance ID from the scaling activity; tag it `menuly:replacement-role=new`. `SuspendProcesses`: `Launch`, `ReplaceUnhealthy`, `AZRebalance` for the rest of the run, so the group cannot add, swap or rebalance instances behind the workflow's back | Exactly two instances; the group cannot change them on its own |
| 4 | Check that the new instance has only its primary network interface with one private IPv4 address (otherwise roll back). Wait until the new instance's container instance is `ACTIVE` with the agent connected; its boot script sees the old instance and stays in planned mode. `Menuly-PullImage` pre-pulls the current images | Two container instances; tasks only on the old one |
| 5 | `api` desired count **2**. Placement is forced onto the new instance (§3.8.1); the workflow confirms the new task's container instance is the new instance | Old `api` serving; new `api` starting, no traffic |
| 6 | `Menuly-ReadinessCheck` on the new task, for up to 10 min; then the workflow completes the lifecycle action with `CONTINUE`. From step 2 until here the workflow sends `RecordLifecycleActionHeartbeat` every 5 min, so the hook's 15-minute timeout cannot expire during a slow boot or readiness wait; if the workflow dies, the timeout's default `ABANDON` removes the instance | New instance `InService`, ready, still no traffic |

*Cutover and the 30-second gate (sequence and measurement in §3.8.2):*

| Step | Action |
|---|---|
| 7 | Preconditions, checked within the 30 s before the move: both instances still have exactly one network interface and one private IPv4 address; both `api` tasks pass readiness; the Elastic IP is associated with the old instance; the `api` revision equals the recorded one; the probe has shown 60 consecutive seconds of success from the old node |
| 8 | Move the Elastic IP with one `AssociateAddress` call (allocation ID, new instance ID, reassociation allowed) |
| 9 | **Gate:** measured interruption **≤ 30 s** (§3.8.2), no old-node answer to any request sent after request N, a valid measurement, then 60 s of uninterrupted success from the new node; plus one dashboard request and one menu request that are answered by the new node (not by the menu fallback) |
| 9b | **Old instance outbound check** (every run, after the gate, before draining). The workflow polls every 10 s until all three hold, up to a **polling deadline**: `DescribeInstances` shows a new public IPv4 address on the old instance (not the Elastic IP); ECS reports its container instance `agentConnected`; `Menuly-ReadinessCheck` on the old `api` task succeeds through SSM. AWS documents the new address as assigned within a few minutes, with no guaranteed bound, so the deadline is **provisionally 10 min** and is replaced after V4 by a value justified by the staging evidence (§3.8.3). The time each condition took is recorded with the run (A12). Traffic is already on the new instance, so a failure does not roll back: cleanup continues, the old instance is terminated after at most 5 more minutes even if it cannot be drained gracefully (River releases a job it held after its rescue timeout), an alarm fires and the run is recorded as successful **with A12 failed**, which fails V4 |

*If the gate passes, cleanup:*

| Step | Action | State afterwards |
|---|---|---|
| 10 | Set the old container instance to `DRAINING`, then set `api` desired count back to **1**. ECS stops the old `api` task (the replacement it would try to place has no free port and is cancelled by the desired count), stops the old `worker` (up to 120 s; River releases or finishes its job) and starts `worker` on the new instance | All tasks on the new instance |
| 11 | Remove scale-in protection from the old instance; `TerminateInstanceInAutoScalingGroup` on the old instance ID **with desired capacity decremented** | Group desired 1 |
| 12 | `UpdateAutoScalingGroup`: **max 1**; `ResumeProcesses` | Group back to 1/1/1, no suspended processes |
| 13 | Verify the steady state (§3.8.4). Record `infra.instance_replaced` with the measured interruption (V4 evidence); delete the run record | Done |

*If anything fails before or at the gate (readiness timeout, gate failure, precondition failure, any API error), rollback (guarantees in §3.8.3):*

| Step | Action |
|---|---|
| R1 | If the Elastic IP was moved, move it back to the old instance with one `AssociateAddress` call. The old `api` task never stopped, so it serves again as soon as packets arrive. The probe must show the old node again |
| R2 | Set the **new** container instance to `DRAINING`, then `api` desired count 1. Only tasks on the new instance stop |
| R3 | If the new instance's lifecycle action is still pending, complete it with `ABANDON`; otherwise `TerminateInstanceInAutoScalingGroup` on the **new instance ID** with desired capacity decremented |
| R4 | `UpdateAutoScalingGroup` max 1; `ResumeProcesses`; remove the old instance's scale-in protection; reset the launch template default to the recorded version |
| R5 | Verify the steady state on the old instance (§3.8.4). Mark the run **failed**, raise an alarm and open an incident record; delete the run record. A failed run never counts as a replacement |

*Temporary cost (priced in V1, line P1b):* a second `t4g.small` with a 30 GiB root volume for roughly 15–30 minutes per run (longer for a rolled-back run), its auto-assigned public IPv4 address, and the old instance's new auto-assigned address between the cutover and its termination. The account's On-Demand vCPU quota must allow two production instances plus staging at the same time (checked with P7).

**OS patching.** An in-place reboot of the only instance interrupts traffic for longer than 30 s, so it would break D-82. Patch Manager (D-76) therefore scans and installs patches that need **no reboot**. Patches that need a reboot (kernel, ECS agent, container runtime) arrive as a newer ECS-optimized AMI through the planned replacement above.

**Instance role (used only on the host; containers cannot reach it):**

| Permission | Why |
|---|---|
| ECS agent and ECR pull (`AmazonEC2ContainerServiceforEC2Role`, or a scoped equivalent written in T3) | Register, receive tasks, pull images, send container logs |
| `AmazonSSMManagedInstanceCore` | Run Command, Session Manager, Patch Manager (no SSH) |
| `ec2:AssociateAddress` on this Elastic IP allocation | Traffic switch after readiness (unplanned replacement only) |
| `autoscaling:CompleteLifecycleAction` on this group | `CONTINUE` / `ABANDON` (unplanned replacement only) |
| `ecs:ListContainerInstances` on this cluster | Detect a planned replacement (boot step 4) |

No Route 53 access and no secret access (D-24c). The instance role cannot change the group's capacity or drain instances; only the replacement workflow's role can (`autoscaling:UpdateAutoScalingGroup`, `SetInstanceProtection`, `SuspendProcesses`, `ResumeProcesses`, `TerminateInstanceInAutoScalingGroup`, `CompleteLifecycleAction`, `RecordLifecycleActionHeartbeat` on this group; `ecs:UpdateService`, `UpdateContainerInstancesState` on this cluster; `ec2:AssociateAddress` on this Elastic IP and `ec2:CreateTags` on instances of this group; `ssm:PutParameter`/`DeleteParameter` on its run record; `Menuly-PullImage` and `Menuly-ReadinessCheck`), limited to its environment.

### 3.6 Readiness verification

| When | Check | How | On failure |
|---|---|---|---|
| Always, every 10 s | live | ECS container health check inside each container | ECS replaces the task. Readiness is never used for restarts, so a database outage does not cause restart loops |
| Unplanned replacement | ready | Boot script on the host: `docker exec` into the local `api` container, `menuly healthcheck ready` | `ABANDON`, retry, alarm |
| Planned replacement | ready on both tasks, then the 30 s cutover gate | `Menuly-ReadinessCheck` on both `api` tasks; independent probe through `app.` (§3.8.2) | Rollback R1–R5; run marked failed |
| Deploy | live, then ready | ECS circuit breaker (live); then `Menuly-ReadinessCheck` | ECS rollback; workflow rollback (§3.4) |
| From outside | public paths | 5-minute Lambda uptime check through CloudFront (doc 09 F20, D-92) | Alarm |

`Menuly-ReadinessCheck` is a custom SSM Command document with one parameter, the task ARN, validated by an allowed pattern (`^arn:aws:ecs:ap-south-1:[0-9]{12}:task/menuly-(staging|production)/[0-9a-f]{32}$`). It runs only `docker exec <api container of that task> /menuly healthcheck ready` and returns the exit code. The deploy and replacement workflow roles may run this document and `Menuly-PullImage`, and the deploy workflow role also `Menuly-PruneImages` (§3.3), only on instances tagged for their environment; it cannot run `AWS-RunShellScript` or open sessions.

### 3.7 Local switch, only if the measured deploy outage exceeds 30 s (D-82) [R]

Two API services (`api-blue`, `api-green`) on host ports 8443 and 8444, and a host-level port redirect (nftables) from 443 to the active one. An SSM document flips the redirect after the new service passes readiness; the old service stays up for instant rollback. TLS stays inside the API task, so the origin key never leaves it. During the switch two API tasks run (extra 512 MiB), which V3 must show fits on `t4g.small` (cost condition, D-75a). Designed in detail only if V6 shows it is needed.

### 3.8 Planned replacement guarantees [R]

#### 3.8.1 Placement of the second `api` task on the new instance

Four independent conditions each exclude the old instance; together they leave the new instance as the only possible place:

| Mechanism | Effect |
|---|---|
| Static host port 443 in bridge mode | The old instance already has port 443 bound by the running `api` task, so ECS cannot place a second `api` task there. Placement fails with a port conflict rather than sharing the port |
| `distinctInstance` placement constraint on the `api` service (set permanently; it has no effect while there is one instance) | ECS never places two tasks of the service on the same container instance |
| Group shape during the run | Max 2 and `Launch` suspended (step 3), so the cluster has exactly two container instances: the old one and the new one. No third instance can appear and take the task |
| Order of steps | Desired count 2 is set only after the new container instance is `ACTIVE` with its agent connected (step 4), so the task is never left waiting for an instance that does not exist yet |

The service has `availabilityZoneRebalancing` explicitly **disabled**, so ECS never moves tasks between instances on its own. If the second task cannot be placed on the new instance (for example, not enough memory), it stays pending: it is never placed on the old instance. The workflow waits up to 5 min, then rolls back. After placement the workflow reads the task's container instance and compares its EC2 instance ID with the recorded new instance ID. A mismatch, which the conditions above should make impossible, also rolls back.

#### 3.8.2 Elastic IP cutover sequence and the independent probe

**Node identification.** `GET /api/ping` **[R]** (T4) is a cheap unauthenticated endpoint on the `app.` distribution. It returns `204` only while the process is ready, using the readiness result cached for at most 1 s, so the database is pinged at most once per second however many requests arrive; while starting or draining it returns `503`. Both carry the header `X-Menuly-Node`, the first 12 hex characters of SHA-256 of the task ARN, which the API reads from the ECS task metadata endpoint. It returns no data. The workflow knows both task ARNs, so it can tell which node answered. The S3 menu fallback never carries this header, so a menu answered from the fallback cannot be mistaken for the origin.

**The probe.** It runs on the GitHub-hosted runner, outside AWS and outside the instances. It goes through CloudFront exactly as users do. The `app.` distribution has no origin group, so no fallback can hide an outage.
- It sends one request every second on a fixed schedule, whether or not earlier requests have finished, with a 3 s timeout each and caching disabled (overlap handling below).
- For every request it records the sequence number, the send time, the completion time (when the full response was received), the result (success, timeout, status code) and `X-Menuly-Node`. All timestamps come from one monotonic clock on the runner.
- It starts at least 60 s before the cutover and stops after the gate decision.

**Overlapping requests.** With one request per second and a 3 s timeout, up to three requests (four at a boundary) can be in flight at once:
- Request *k* is sent at start + *k* seconds by a scheduler that never waits for earlier requests. The probe allows up to 4 concurrent requests.
- Every request opens its **own connection** (no keep-alive reuse, no HTTP/2 multiplexing), so a request stuck on a dead connection cannot delay or fail the requests after it.
- The 3 s timeout covers the whole request: DNS, connect, TLS and response. A request is a **success** only if a `204` with an `X-Menuly-Node` header arrives within 3 s of its send time; a timeout, connection error, any other status, or a response after the timeout is a **failure**.
- The probe sequence is ordered by **send time** (sequence number). Responses can complete out of order; completion times are used only for the end of the interruption (below).
- Response times of successful requests are recorded with the run.

**Sequence:**

| Time | Action |
|---|---|
| T−60 s → T0 | Probe baseline: every request must succeed from the old node. Otherwise the cutover is not attempted (rollback without any move) |
| T0 − 30 s → T0 | Preconditions of step 7 re-checked |
| T0 | One `AssociateAddress` call: allocation ID, new instance ID, `AllowReassociation`. EC2 moves the association in one operation; there is no separate disassociate call. The old instance keeps running and stays ready |
| T0 → +5 s | `DescribeAddresses` confirms the association is on the new instance |
| T0 → +30 s | The probe watches. CloudFront's connections to the old address now reach the new instance and reconnect |
| `L.s` + 30 s | **Early-fail boundary:** if, at probe-clock time `L.s` + 30 s, no new-node `204` that can still qualify as N has completed, `N.c` must exceed `L.s` + 30 s and the interruption must exceed 30 s. The gate fails at that moment and rollback R1 starts (rules below). The interruption therefore never runs past about 30 s plus the rollback move |
| N → N + 60 s | Stability window after the first success from the new node |

**What counts as interruption.** Each request has a send time `s` and, if it succeeds, a completion time `c`.
- `L` is the old-node `204` with the **latest send time**. Its send time `L.s` is used.
- `N` is the **first new-node `204` in send order** such that every request sent in the following 60 s is a `204` from the new node. Its completion time `N.c` is used. A `503` (starting or draining) counts as a failed request. If a request fails inside the window, N moves to the first new-node success sent after that failure.
- **Interruption = `N.c` − `L.s`.**

Why these two ends:
- The old node accepted request L at some moment no earlier than `L.s`, so it was still serving then. The new node had answered request N by `N.c`. Any gap the probe can see therefore lies between `L.s` and `N.c`, so the measure **never understates** it.
- The completion time of L would not give this guarantee. During graceful shutdown the old task finishes requests it already accepted while new connections are refused, so L can complete after the outage has begun. `N.c` − `L.s` is never smaller than `N.c` − `L.c`, so this definition is never more lenient than one using `L.c`.
- It overstates by up to about 1 s from the schedule, plus the response time of N and the outbound leg of L, each below the 3 s timeout and normally well under 1 s. Both response times are recorded, so the overstatement is visible. A cutover with no failed request measures about 1 s plus one response time.

**Out-of-order responses:**
- L, N and the stability window are chosen in send order; completion order is never used to choose them.
- An old-node `204` that completes after a new-node `204` is allowed if its request was **sent before N**: it was in flight across the move. It is recorded as out of order. It sets `L` only if it has the latest send time of all old-node successes, and then `N.c` − `L.s` is still well defined, because L was sent before N.
- An old-node `204` to a request **sent after N** fails the gate. That cannot happen through a single Elastic IP, so it means something is wrong.
- A new-node `204` sent before N that is followed by a failure within 60 s does not count; it is recorded.

**Invalid measurement.** The run is invalid if:
- two consecutive send times are more than 1.5 s apart (the runner fell behind);
- the probe could not send a request on schedule because 4 were in flight;
- the probe stopped before the gate decision; or
- the 60 s baseline of old-node successes was not complete before T0.

An invalid run is a **gate failure** for a planned replacement (rollback R1–R5). Errors on the runner itself (DNS, local network) cannot be told apart from an outage, so they count as failed requests, not as an invalid run.

**Early-fail rules:**
- The boundary uses the latest `L.s` received so far.
- A request still in flight at that moment was sent within the last 3 s. If it later returns an old-node `204`, that `204` is recorded but does not reverse the decision. Failing early is the safe direction, because the old instance is still there.
- A new-node `204` that completed before the boundary stops the early fail only while it can still qualify as N. If a failure inside its 60 s window disqualifies it, and no other candidate completed by `L.s` + 30 s, the gate fails as soon as that failure is seen.
- The decision is final: responses that arrive after it are recorded only.

**Gate pass:**
- Interruption ≤ 30 s.
- A dashboard request and a menu request through CloudFront are both answered by the new node.

The numbers are recorded with the run. CloudFront logs for `app.` in the same window are kept as a cross-check, but the gate uses the probe.

#### 3.8.3 Why the old instance stays ready and protected until cleanup

| Risk to the old instance | Guarantee |
|---|---|
| The group terminates it when capacity goes back to 1 | The workflow **never** lowers desired capacity with `UpdateAutoScalingGroup` while two instances exist. It always terminates a named instance with `TerminateInstanceInAutoScalingGroup`: the new one on rollback, the old one only after the gate passed. Scale-in protection on the old instance (step 0) is a second layer and is removed only immediately before that termination |
| The group replaces or rebalances it | `ReplaceUnhealthy` and `AZRebalance` are suspended for the run, so the group takes no action on either instance by itself |
| ECS stops its `api` task | Before the gate passes, the workflow never drains the old instance and never lowers `api` below 2. The only stop that can happen is a real liveness failure, which the next item covers. Deploys cannot run (shared concurrency group), and the recorded `api` revision is compared before the cutover |
| It loses readiness before or during the cutover | Readiness of the old task is checked within 30 s before the move. The probe shows the old node answering until T0. On rollback the probe must show the old node again |
| It loses its connection to AWS services after the Elastic IP leaves | Each instance has only its primary network interface with one private IPv4 address (rule below). When the Elastic IP is moved away, EC2 gives the old instance a new auto-assigned public address, within a few minutes according to AWS and without a guaranteed bound, after which the ECS and SSM agents and its outbound calls work again without a NAT gateway. Traffic does not depend on this, because the old instance serves nothing after the move. Step 9b checks it in every run with a polling deadline; V4 tests it in more depth (A12). Rollback does not depend on it: moving the Elastic IP back needs only the EC2 API, and recovery is checked through the probe, not through SSM |
| The old instance itself fails during the run (status check) | With `ReplaceUnhealthy` suspended, the group does not replace it. The workflow watches the old node's readiness. If the old instance is lost before cutover and the new instance is ready, the workflow moves the Elastic IP to the new instance as an **emergency promotion**: an incident, never counted as a successful planned replacement. Otherwise it resumes the processes and leaves recovery to the unplanned path |

**Network interface rule (A12).** Every instance in the group uses **only its primary network interface** (device index 0), with **one private IPv4 address**. No secondary network interface and no secondary private IPv4 address exists, so an Elastic IP is never associated with either.
- The launch template defines only device index 0, with `AssociatePublicIpAddress` set to true and no secondary private IPv4 addresses or IPv4 prefixes.
- Tasks use bridge network mode, so ECS attaches no task interfaces (`awsvpc` would attach one per task); ECS interface trunking stays off.
- Neither the instance role nor the replacement and deploy workflow roles can create or attach network interfaces or assign private IPv4 addresses.
- The Elastic IP is always associated **by instance ID**, which EC2 maps to the primary private IPv4 address of the primary interface. EC2 requires a network interface ID instead when an instance has more than one interface, so an extra interface would make the cutover call fail rather than change where the address goes.
- Steps 0, 4 and 7 check the interface count and the private address count on both instances.

Why it matters: EC2 releases an instance's auto-assigned public IPv4 address when an Elastic IP is associated, and assigns a new one when the Elastic IP is disassociated; AWS describes this as happening within a few minutes and gives no guaranteed time. EC2 documentation states that an instance whose public address was released does not receive a new one if more than one network interface is attached. The single primary interface is therefore a precondition for the old instance keeping outbound access after the move. The documentation statement is re-checked in T3 and the behaviour is tested in V4:
- In each of the 3 V4 runs, after the move: the time until the old instance shows a new public address; the old container instance staying or becoming `agentConnected`; `Menuly-ReadinessCheck` through SSM; `Menuly-PullImage` on the old instance (HTTPS to ECR and S3); and log events written by the old tasks after the move arriving in CloudWatch Logs.
- **Polling deadline from evidence:** V4 records, per run, the time from the move to each of these conditions. The step 9b deadline is then set to at least three times the longest observed time to all three conditions, and never below 5 min; the observed times and the chosen value are recorded with the V4 evidence and in this section. Until then the provisional 10 min applies. A run whose conditions are not all met within the deadline fails A12, as below.
- In the forced-failure run, the same checks on the new instance after the Elastic IP moves back.
- If any check fails, A12 fails, and the old instance's outbound path (VPC endpoints or a NAT gateway, with their cost) returns to the founder before production.

#### 3.8.4 Interrupted or partially failed runs: reconciliation

**State.** The run record is the SSM parameter `/menuly/<env>/replacement/run`, a JSON value with the run ID, phase, IDs, recorded versions and the gate result. It is written **before** each mutating step. Instance tags (`menuly:replacement-run`, `menuly:replacement-role`) carry the same IDs on the instances. AWS's observed state is always the source of truth; the record says what the run intended.

**Steady state (the only allowed end state):**
- The group is at min 1, max 1, desired 1, with no suspended processes and no scale-in protection.
- Exactly one `InService` instance (the survivor), which is also the only `ACTIVE` ECS container instance.
- `api` 1 and `worker` 1 running on the survivor.
- The Elastic IP is associated with the survivor, and the probe answers from the survivor's node.
- The launch template default matches the survivor's version.
- No run record.

**Detection.** CloudWatch alarms fire if the group's `GroupDesiredCapacity` or `GroupMaxSize` metric (Auto Scaling group metrics, enabled) stays above 1 for 30 min, or if the run record exists for more than 60 min. An interrupted workflow therefore always alerts. The lifecycle hook's default result is `ABANDON`, and `Launch` is suspended, so a new instance left in `Pending:Wait` is removed and not replaced.

**Reconcile.** `replace-instance` in `reconcile` mode, with the same approval in production. It is idempotent: every action first checks the current state, so it can run any number of times.
1. **Read the observed state:** group, instances, protection, suspended processes, lifecycle states; ECS container instances and the tasks on each; the Elastic IP association; readiness of each `api` task; the probe.
2. **Choose the survivor:**

   | Observed situation | Survivor |
   |---|---|
   | The gate result in the record is **pass**, and the Elastic IP is on a ready new instance | The new instance (finish cleanup; the run counts as successful) |
   | Anything else, and the old instance is ready | The **old** instance. An unproven cutover is never treated as successful (D-82). If the Elastic IP is on the new instance, it moves back, and that move is measured too |
   | The old instance is not ready, and the new instance is ready | The new instance, as an emergency promotion (incident, not a successful replacement) |
   | Neither is ready | No promotion. Resume processes and leave recovery to the unplanned path; incident |
3. **Converge**, in this order:
   - Elastic IP to the survivor if needed.
   - Drain the other container instance, then `api` desired 1 and `worker` desired 1.
   - Complete any pending lifecycle action of the other instance with `ABANDON`, or terminate it by ID with the desired capacity decremented.
   - Max 1; resume processes; remove protection; set the launch template default to the survivor's version.
4. **Verify the steady state**, record the outcome (success, failed or incident) and delete the run record.

| Interrupted after | Observed | Reconcile result |
|---|---|---|
| Step 0–1 | 1 instance, protected, maybe a new template default | Remove protection, reset template default; nothing else |
| Step 2–4 | 2 instances (new one pending or ready), processes suspended, no new task | Abandon or terminate the new instance; old survives |
| Step 5–6 | 2 `api` tasks, Elastic IP on the old instance | Drain the new instance, `api` 1, terminate the new instance; old survives |
| Step 7–9 (gate not recorded) | Elastic IP on either instance | Old survives if ready (Elastic IP moved back if needed); the run is failed |
| Step 10–12 (gate passed) | Old draining or gone, capacity possibly still 2 | Finish cleanup; new survives; the run is successful |

---

### 3.9 Deploy outage: budget and measurement (D-82, V6) [R]

With one instance and a static host port, the old `api` task must stop before the new one can bind port 443 (§3.2, minimum healthy 0 %). The interruption is the sum of the phases below. The expected values are **estimates, not measurements**; V6 measures them (A2, A16, A17).

| Phase | From → to | What happens | Expected | Bound |
|---|---|---|---|---|
| 1. Old-task shutdown | SIGTERM → old container exited | Graceful shutdown (§3.2): `draining`, listener closed, requests in progress finish, process exits | ≤ 2 s | Application deadline 10 s; `stopTimeout` 30 s is only the kill ceiling |
| 2. ECS stop-to-start | Old container exited → new container started | The agent reports the stop, ECS places the new task (port 443 now free) and the agent starts it from the image pre-pulled at §3.3 step 5, without a registry call (`prefer-cached`; a new instance would have to pull, but deploys never run on an instance without the pre-pull) | 3–10 s | The least certain phase; measured |
| 3. Startup | Container started → listener open | The process reads its SSM parameters and the origin secret, opens the database pool, then opens the TLS listener **[R] (T4: listener only after the certificate and configuration are loaded)** | 1–3 s | Start period of the liveness check 30 s |
| 4. Readiness | Listener open → first ready answer | `/api/ping` answers `204` only when ready, so the first success already includes the database check. The workflow's readiness check (§3.3 step 9) runs after this and adds nothing unless it fails (then the rollback is measured too) | < 1 s | Workflow readiness timeout 60 s |
| 5. CloudFront reconnection | First ready answer → first success through CloudFront | During phases 1–4 nothing listens on host port 443, so the host refuses connections and CloudFront returns 502 at once instead of waiting for its connection timeout. CloudFront's pooled connections to the old task were closed during shutdown, so its next request opens a new TCP and TLS connection. The `app.` and `admin.` distributions cache error responses for **0 s** (§4.2), so no cached 502 outlives the outage | ≤ 1 s | — |

Expected measured interruption (`N.c` − `L.s`): approximately **6–18 s**, against the **30 s** limit. The low end is the sum of the phase lows plus up to 1 s from the 1 s probe schedule. The high end is the sum of the phase highs (17 s) plus the response time of request N, normally well under 1 s, which the completion-time end now includes. A2 and the stop-to-start time (A16) stay open until V6 has measured them.

**Measurement (V6 and every production deploy).**
- The deploy workflow runs the same independent probe as §3.8.2: a GitHub-hosted runner, one request per second to `app./api/ping` on a fixed schedule, 3 s timeout each, through CloudFront, on a distribution without an origin group. It adds no cache-busting parameter, so a cached error would count against the deploy.
- It starts at least 60 s before step 7 and stops 60 s after the first ready answer from the new node.
- `L`, `N` and **interruption = `N.c` − `L.s`** are defined exactly as in §3.8.2 (send time of the last old-node success, completion time of the first stable new-node success), with the same handling of overlapping and out-of-order responses and the same invalid-run rules. A deploy has no early-fail boundary, because it is not rolled back for its outage: it is measured to the end. An invalid V6 run is repeated; an invalid production measurement is recorded as unmeasured and raises an alarm. Because `/api/ping` returns 503 while the old task drains and until the new task is ready, every phase above is inside the interval: old-task shutdown, ECS stop-to-start, startup, readiness and CloudFront reconnection. Nothing is subtracted.
- In the stability window, one dashboard request must also be answered by the new node.
- For diagnosis only, the workflow records each phase from the ECS task timestamps (`stoppingAt` and `executionStoppedAt` of the old task, `createdAt` and `startedAt` of the new task) and the application's `shutdown started`, `stopped` and `listening` log lines **[R] (T4)**. These come from AWS and container clocks; pass or fail uses only the probe, which runs on one clock.
- A rollback deploy (§3.4) is measured the same way.
- **Shutdown as implemented (T4):** in each V6 run, phase 1 must end within the 10 s application deadline, and the old container must exit by itself (exit code 0, not killed at `stopTimeout`). One additional staging run holds a dashboard request open past 10 s and shows the process closing it at 10 s and exiting. A deploy image still carrying the 20 s wait fails this check.

**V6 test requirements (approved with this design, D-90; not yet run, V6 open):** staging with production shape; image pre-pulled; dashboard load from k6 at 5 requests/s through CloudFront during the deploy, so the shutdown includes requests in progress; 3 runs; each run and its phases reported. **Pass only if every run measures ≤ 30 s.** Otherwise D-82 requires the local switch (§3.7).

**Production:** every deploy records its measured interruption with `release.deployed`. A deploy over 30 s raises an alarm and an incident and is reported against D-82.

---

## 4. Static error pages (D-85)

### 4.1 Built

`static/error-pages/menu-unavailable.html` (public menus and QR links) and `service-unavailable.html` (dashboards). Self-contained (no scripts, no external resources), `noindex`, under 8 KB, mobile-friendly. `pnpm error-pages:check` (CI) enforces this and prints each page's Content-Security-Policy with the style hash.

**Wording confirmed by the founder (R7)** as drafted:
- Menu: "This menu is temporarily unavailable. Please ask the restaurant staff for a menu. We are working to bring the menu back. Please try again in a few minutes."
- Dashboards: "Menuly is temporarily unavailable. We are working to restore the service. Please try again in a few minutes. If the problem continues, contact Menuly support."

Pages are English only for now; Kannada, Hindi and Tamil versions need reviewed translations (D-17/D-51) before the pilot.

### 4.2 Hosting [R] (T3)

- Stored in the web-bundles bucket under `errors/`, deployed by CI like the app bundles; served only through CloudFront with origin access control; never from EC2.
- Each distribution has a cache behaviour `/errors/*` → that bucket, and **custom error responses** for 500, 502, 503 and 504 that return a page with the original status code. Error-caching TTL: **10 s** on the menu and apex distributions; **0 s** on `app.` and `admin.` (R11), because dashboard API errors are cached per URL and a cached 502 would otherwise outlast a deploy or cutover by up to 10 s (§3.9).
- Page per distribution (custom error responses are per distribution, not per path): wildcard menus and apex (QR links) → `menu-unavailable.html`; `app.` and `admin.` → `service-unavailable.html`. The apex main site is static on S3, so it reaches this page only if S3 or CloudFront itself fails.
- 403 and 404 are **not** mapped, so the API's own JSON errors (for example an unknown slug) reach the apps unchanged.
- API origin timeouts: menu and QR behaviours use the short values in §5.4. Dashboards: connection timeout 3 s × 2 attempts, response timeout 30 s (some dashboard requests, such as a publish preview, can take longer).
- The dashboard and public-menu apps (loaded from S3, unaffected by an API outage) show the same wording when an API call fails or returns a non-JSON response.
- Response headers policy for `/errors/*`: the CSP printed by the check, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`.

---

## 5. Public menu fallback during an origin outage (D-86)

### 5.1 Goal

Customers keep seeing the **last successfully published** menu of the restaurant they scanned, without depending on the EC2 origin or the database, wherever CloudFront and S3 can serve it; otherwise a clear page (§4).

### 5.2 Layers [R]

| Layer | Mechanism | Covers |
|---|---|---|
| 1. Static app | Public-menu app, images and error pages come from S3 through CloudFront | Unaffected by an EC2 or RDS outage |
| 2. Edge cache | Menu API response `s-maxage=30, stale-while-revalidate=15, stale-if-error=86400` (D-46; `stale-while-revalidate` corrected from 60 to 15 in R24 so the 60 s propagation target holds, doc 03 §7.3) | Menus still in the edge cache |
| 3. **Origin failover** | CloudFront origin group (§5.4): primary EC2 API, secondary S3 fallback copy | Menus **evicted or expired** from the cache or never cached at that edge, and RDS outages (the API answers 503, which fails over) |
| 4. Error page | §4 custom error response | Both origins unavailable |

CloudFront does not guarantee that cached objects stay for the whole `stale-if-error` window, so layer 3 is what makes the fallback reliable for low-traffic menus.

### 5.3 The fallback copy and its write guarantees

**Object:** the exact bytes of the restaurant's current public snapshot (already public-safe: built from the allow-list, D-62/D-63), at `fallback/api/public/menus/{slug}` in the private, versioned bucket `menuly-<env>-fallback`, with SSE-S3 encryption (the content is public; SSE-KMS would need CloudFront in the key policy for no benefit). Headers: `Content-Type: application/json`, `Cache-Control: public, max-age=0, s-maxage=30`. Metadata: `snapshot-no`, `restaurant-id`, `sha256`.

**How a write happens:**
1. Every render that produces a new public snapshot (full publish, fast update, rollback, pause, resume, offer window) inserts the snapshot row **and** enqueues a `fallback.write(restaurant_id)` job **in the same database transaction** (River `InsertTx`). The job does not exist unless the snapshot is committed, and it cannot run before the commit.
2. The job is unique per restaurant while it waits (River unique jobs), so a burst of renders produces one pending write.
3. When it runs, the job reads the restaurant's **current** snapshot (highest `snapshot_no`) and current slug from the database, not the snapshot that enqueued it.
4. It reads the object's state with `HeadObject` (ETag and `snapshot-no`).
5. If the stored `snapshot-no` is greater than or equal to the current one, it stops: there is nothing newer to write.
6. Otherwise it writes with a **conditional** `PutObject`: `If-Match: <ETag from step 4>` when the object exists, `If-None-Match: *` when it does not.
7. `412 Precondition Failed` or `409 Conflict` means another write landed between steps 4 and 6; the job repeats from step 3, a bounded number of times. Other errors use River's retries with backoff; after the last attempt, `public_snapshot.fallback_write_failed` raises the alarm.

**Guarantees:**

| Guarantee | Why it holds |
|---|---|
| Never ahead of the database: the fallback never shows a snapshot that was not committed | Step 1: the job is created in the snapshot's own transaction |
| Never moves backwards: an older snapshot never replaces a newer one | Steps 4–7: compare-and-swap on the ETag plus the monotonic `snapshot_no`. S3 lets only the first of two concurrent conditional writes on a key succeed and fails the others with 412 (versioned buckets included: the condition is checked against the current version) |
| Never partial | One `PutObject` is atomic: readers see the old object or the new one |
| Retries and duplicate jobs are harmless | The job always writes the current snapshot or nothing |
| A failed render never replaces the copy | A failed render commits no snapshot, so no job exists (the builder fails closed, doc 03 §7.2) |
| A new object is visible immediately | S3 reads are strongly consistent after a successful write; CloudFront may serve the previous fallback response for up to `s-maxage` (30 s) |

**Not guaranteed (bounded and monitored):**
- **Lag:** the fallback trails the database by the job delay, normally seconds. An outage that starts inside that gap serves the previous snapshot. The job records `fallback_lag_ms`; an alarm fires above 60 s, the same target as publication propagation (PB-6).
- **Repeated write failures:** the previous copy stays until the alarm or the daily reconciliation (`fallback_matches_current_snapshot`, doc 09 §4.7) is handled.
- **Pause:** pausing renders a paused snapshot with a new `snapshot_no`, so the normal path replaces the menu with the paused state.
- **Slug change:** the job writes the new key, then deletes the old key only if its `restaurant-id` metadata matches; old slugs are never reused (D-02). Reconciliation deletes any object whose slug is not a current slug. Old keys are unreachable in any case: old hosts get a 301 at the edge (D-02), and the host/slug check (§5.5) rejects every other host.
- **Writers and deletes:** only the worker task role can write or delete under `fallback/`; noncurrent versions expire after 30 days.

**QR fallback objects** (`fallback/q/{code}`) use the same pattern. The job is enqueued in the transaction that creates a QR code or changes its target, including a slug change. Its compare-and-swap is ordered by the restaurant's slug version instead of `snapshot_no`.

### 5.4 CloudFront routing and S3 key mapping

Checked against AWS documentation (2026-12-10). To be proven on staging by tests R1–R11 (§5.7).

**Three corrections to the earlier routing (doc 03 §4 is updated to match):**
1. **The viewer `Host` is not forwarded to these origins.** Doc 03 §4 forwarded `Host` on `/api/public/*` ("Host in cache key") and checked it at the origin. That breaks the origin group twice:
   - S3 needs its own bucket host name in `Host`.
   - When CloudFront forwards the viewer `Host` to a custom origin over HTTPS, it requires the origin certificate to match that `Host`. The origin certificate names only the origin host (§2.3), so CloudFront would return 502.

   Instead, the viewer-request CloudFront Function copies the viewer host into `X-Menuly-Viewer-Host`, overwriting any value the viewer sent. The origin request policy forwards that header and not `Host`. The API checks it (doc 03 §4 item 3d) together with the secret origin header. That secret header is a custom header of the API origin only, so S3 never receives it.
2. **The cache key is the path alone.** The slug in the path must equal the host's slug, and the function enforces this at the edge, so the host adds nothing to the key. Query strings and cookies are neither in the cache key nor forwarded. The menu endpoint takes no query parameters (confirm in T11).
3. **Failover codes include 503 and 504 on purpose.** CloudFront fails over on a connection failure only if 503 is selected, and on a response timeout only if 504 is selected.

| | Public menu | QR link |
|---|---|---|
| Viewer request | `GET https://{slug}.menuly.co.in/api/public/menus/{slug}` | `GET https://menuly.co.in/q/{code}` |
| Distribution | Wildcard `*.menuly.co.in` (staging: `*.staging.menuly.co.in`) | Apex `menuly.co.in` (staging: `staging.menuly.co.in`) |
| Cache behaviour | `/api/public/menus/*`, GET and HEAD only | `/q/*`, GET and HEAD only |
| Viewer-request function | Host/slug check (404 at the edge on mismatch); retired-slug 301 (D-02); sets `X-Menuly-Viewer-Host` | Rejects codes outside the code alphabet, strips a trailing slash; sets `X-Menuly-Viewer-Host` |
| Cache policy | Path only; TTLs from the response (`s-maxage=30`, `stale-if-error` 24 h, D-46) | Caching disabled (`no-store`, D-03) |
| Origin request policy | `X-Menuly-Viewer-Host` only; no `Host`, cookies or query strings | Same |
| Primary origin | API origin `origin.menuly.co.in`, HTTPS; connection timeout 3 s × 2 attempts; response timeout 4 s | Same |
| Failover status codes | 500, 502, 503, 504 | Same |
| Secondary origin | Fallback bucket, origin path `/fallback`, origin access control | Same bucket and origin path |
| Request sent to S3 | `/fallback` + `/api/public/menus/{slug}` | `/fallback` + `/q/{code}` |
| S3 key read | `fallback/api/public/menus/{slug}` | `fallback/q/{code}` |
| Object served | Snapshot JSON (§5.3) | Small HTML page, `text/html; charset=utf-8`, `Cache-Control: no-store`; `<meta http-equiv="refresh">` and a visible link to `https://{slug}.menuly.co.in/`; no script |
| Key missing | 404 (CloudFront may list `fallback/` only, so a missing key returns 404, not 403). The public-menu app shows the menu-unavailable wording | 404 only for codes never issued; every issued code has an object (reconciliation `qr_fallback_present`) |
| S3 also failing | 5xx → custom error response → `menu-unavailable.html` | Same |

**Timing:**
- Unreachable origin: failover after at most 3 s × 2 attempts = 6 s.
- Hung origin: failover after the response timeout. CloudFront may retry GET and HEAD, so the worst case is about 8 s. Measured in R2.

**What does not fail over:**
- An API 404, such as an unknown slug.
- An API 403, which means a missing secret header (a misconfiguration). It raises an alarm instead.

**Staging:** the function strips `.staging.menuly.co.in` instead of `.menuly.co.in` to get the slug, and staging has its own fallback bucket.

### 5.5 Security

- The host/slug check runs **at the edge**, before the cache and before either origin. The S3 fallback therefore can never serve another restaurant's menu on a forged host (PB-2 holds during an outage). The API repeats the check using `X-Menuly-Viewer-Host`.
- The viewer cannot forge `X-Menuly-Viewer-Host`: the function always overwrites it. The viewer cannot reach the origin without CloudFront, because of the security group prefix list and the secret origin header.
- The origin-group behaviours allow only GET and HEAD. Writes go through the dashboard distributions, which have no fallback, so during an outage they fail with the service-unavailable response.
- **Bucket policy:**
  - `s3:GetObject` on `fallback/*` and `s3:ListBucket` limited to the `fallback/` prefix, only for the environment's wildcard and apex distributions (`AWS:SourceArn`).
  - Writes only by the worker task role.
  - Block Public Access on; TLS-only requests.
- The fallback bucket holds only data that is already public; no drafts, revisions or approvals ever reach it.

### 5.6 What cannot be covered

- A CloudFront-wide failure, or S3 and EC2 failing together.
- Writes (price updates, approvals) during an EC2 or RDS outage.
- A menu whose latest fallback write failed: the previous copy is served until the alarm or reconciliation is handled (§5.3).

### 5.7 Tests on staging (doc 12 G6, doc 09 F23)

| # | Scenario | Expected |
|---|---|---|
| R1 | Warm menu in cache; stop the API task | Menu served (stale-if-error); no error page |
| R2 | **Evicted entry:** invalidate `/api/public/menus/{slug}`; stop the API | Menu served from the S3 fallback within about 6 s (connection failure) |
| R2b | **Hung origin:** API accepts connections but does not answer | Menu served from the S3 fallback within about 8 s |
| R3 | **Expired entry:** wait past `s-maxage`; stop the API | Menu served (stale or fallback) |
| R4 | Menu never requested at that edge (new test restaurant, published once) | Menu served from the S3 fallback |
| R4b | **Database down, API up** (API returns 503) | Menu served from the S3 fallback |
| R5 | Paused restaurant during the outage | Paused state, not the old menu |
| R6 | Forged host (`a.` host, `b` slug in the path) during the outage | 404 at the edge; no S3 request in the logs |
| R7 | QR scan during the outage | Fallback page leads to the menu; counted in CloudFront logs |
| R8 | Dashboard during the outage | App loads; clear service-unavailable message; no hang |
| R9 | Unpublished restaurant during the outage | Menu-unavailable message in the app (S3 404) |
| R10 | Recovery | Fresh content within the 60 s propagation target |
| R11 | Concurrent renders: two fast updates and a pause for one restaurant within 1 s | Fallback object ends at the highest `snapshot_no`; no 412 left unresolved |

---

## 6. Measurement conditions for D-83 (confirmed in R7)

| Target | Conditions |
|---|---|
| Instance replacement ≤ 10 min | Staging with production shape; image already in ECR; start = instance terminated (or failed status check); end = `/health/ready` 200 on the new instance **and** a dashboard API request through CloudFront returns 200; 3 runs, report each and the maximum; pass if the maximum ≤ 10 min |
| 60-photo batch ≤ 15 min | 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC, uploaded together by one user; start = last upload confirmed; end = last rendition stored; CPU credit balance at the start recorded; run once with a full and once with an empty credit balance; pass if both ≤ 15 min |
| API p95 < 1.5 s during the batch | k6 at 5 requests/s on dashboard read endpoints through CloudFront for the whole batch; uploads excluded; p95 measured by k6 and cross-checked in the API metrics; pass if p95 < 1.5 s |

---

## 7. Cost notes for V1

ECS on the EC2 launch type has no separate charge (§1). The design adds:
- one Secrets Manager secret per environment and a rotation function;
- one small fallback bucket per environment, with its PUT and HEAD requests;
- CloudFront Function invocations on the dashboard and QR behaviours;
- temporary replacement capacity per planned replacement (§3.5): a second instance with its root volume and public IPv4 address for about 15–30 minutes, longer for a rolled-back run (V1 P1b, S1b);
- two CloudWatch alarms for interrupted runs, Auto Scaling group metrics, and one standard SSM parameter (§3.8.4);
- one disk-usage custom metric and one alarm per environment for the image cache (§3.3);
- **R19 (D-91):** the staging Elastic IP is billed only while staging runs (§1); the design's alarms (§2.3, §3.3, §3.8.4, §5.3) are all kept among the 12 production alarms of doc 09 §7.2;
- **R22 (D-92):** staging exists only while it is used (§1), so its root volume, RDS instance, alarms and Elastic IP are billed only for those hours; ECR holds the last 10 releases;
- CloudTrail `GetObject` data events on the CDN and origin log prefixes and, from R21, the CloudWatch Logs export prefix (D-89).

Origin groups and custom error responses have no separate CloudFront charge to my knowledge (verify). All of these are rows in the V1 sheet. V1 **passed** when the founder accepted the calculator figures for the R19 inputs (R20).

---

## 8. What the approval covers, and assumptions still to verify

**Approved by the founder on 2026-12-11 (D-90):**
- §3: the ECS layout, deploy, rollback, replacement and readiness mechanisms, including the planned-replacement workflow that implements D-82 as amended (temporary capacity, 30 s cutover gate, rollback and cleanup), its guarantees and reconciliation (§3.8), the network interface rule (§3.8.3), the deploy outage budget and its measurement (§3.9), the image cache and cleanup (§3.3), and moving reboot-requiring patches to replacements.
- §4.2: the error-page hosting.
- §5: the menu and QR fallback, including the `X-Menuly-Viewer-Host` routing change.

It does not authorize T3, provisioning, production deployment or application feature development (T3 was authorized separately in R23). All assumptions below remain open until their tests pass.

**Assumptions to verify (owner and gate):**

| # | Assumption | Verified in |
|---|---|---|
| A1 | The ECS agent, API (512 MiB), worker (1 GiB) and a migration task (128 MiB) fit on `t4g.small`; otherwise the cost condition is re-opened | V3 |
| A2 | Deploy interruption `N.c` − `L.s` measured by the probe (§3.8.2, §3.9) ≤ 30 s, including old-task shutdown, ECS stop-to-start, startup, readiness and CloudFront reconnection; estimated approximately 6–18 s; otherwise §3.7 | V6 |
| A3 | A hung origin fails over within about 8 s with response timeout 4 s; connection failure within about 6 s | V2 / R2, R2b |
| A4 | S3 conditional `PutObject` (`If-Match`, `If-None-Match`) behaves as documented on the versioned fallback bucket | T11 integration test on staging |
| A5 | SeaweedFS may not implement conditional writes or presigned-POST limits like S3; such tests run on staging (D-88) | T9, T11 |
| A6 | The ECS-optimized AMI's 30 GiB root snapshot sets the minimum root volume size | T3 |
| A7 | The Elastic IP move plus CloudFront reconnecting takes well under 30 s, so planned replacements pass the gate | V4 (3 runs) |
| A8 | The account's On-Demand vCPU quota allows a second production instance during a replacement | T3 / P7 |
| A9 | ECS places the second `api` task only on the new instance (port 443, `distinctInstance`, two instances only) and cancels the unplaceable replacement when the desired count returns to 1 | V4 |
| A12 | Each instance has only its primary network interface with one private IPv4 address; when the Elastic IP moves away, EC2 assigns the old instance a new public IPv4 address within the step 9b polling deadline (provisionally 10 min, then set from V4 evidence), its ECS and SSM agents stay or become connected, and outbound HTTPS to AWS services works (ECR pull and CloudWatch Logs checked in V4, §3.8.3) | V4 |
| A13 | Auto Scaling group metrics can be enabled at no extra charge and drive the interrupted-run alarms | T3 / V1 |
| A14 | The probe on a GitHub-hosted runner gives 1 s resolution through CloudFront without rate limiting by the in-app limiter (the probe path is exempt or within limits) | V4 |
| A15 | Each reconcile row in §3.8.4 is exercised by interrupting a staging run at that step | V4 |
| A16 | ECS starts the new `api` task within about 10 s after the old container exits, with the image pre-pulled and `prefer-cached` | V6 |
| A17 | With an error-caching TTL of 0 s on `app.` and `admin.`, CloudFront serves no cached 5xx once the origin answers, and refused connections fail at once rather than after the connection timeout | V6, V4 |
| A18 | With `prefer-cached`, a cached image starts without a registry call and a new instance pulls from ECR; with the agent's image cleanup disabled, `Menuly-PruneImages` keeps the running and rollback images and the disk alarm and 3 GiB free-space check work | V6 |
| A19 | The T4 shutdown change is implemented: the API exits within its 10 s deadline (not 20 s, not at `stopTimeout`) | T4 test, V6 |
| A10 | The menu endpoint takes no query parameters, and QR codes use one fixed alphabet | T11, T10 |
| A11 | Every issued QR code has a fallback object before it is printed | T10 reconciliation |
