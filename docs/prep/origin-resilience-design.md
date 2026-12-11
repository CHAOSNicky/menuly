# Origin resilience design: health, ECS operations, error pages, menu fallback, origin certificate (draft)

**Status: DRAFT for founder review.** Prepared 2026-12-10 after the founder's answers on the doc 10 §6 desk review (R6) and its open items (R7); revised 2026-12-11 for the founder's review questions (R8) and decisions R9 (CloudTrail data events kept, D-89; D-82 extended to planned replacements). Nothing here was provisioned or tested on AWS; T3 has not started.

- **Decided** (register `07-decision-register.md`): F1–F3 (D-81–D-83), error-page wording (D-85), Secrets Manager for the origin certificate and key (D-24c), ECS service-update deploys with the cost condition (D-75a), QR behaviour during an outage (D-86), SeaweedFS for local development only (D-88), the ≤ 30 s limit for deploys **and planned replacements** with the old instance serving until the new one is ready (D-82, amended R9), scoped CloudTrail data events on the CDN and origin logs (D-89).
- **For founder approval** (marked **[R]**): the three mechanisms in this document: (1) ECS operations and readiness-gated replacement (§3), (2) error-page hosting (§4.2), (3) public menu fallback (§5). §8 lists what approval would and would not cover, and the assumptions still to verify.

**Built in the repository (no infrastructure):** `/health/live` and `/health/ready` with `menuly healthcheck live|ready` (§3.1); the static error pages and their CI check (§4.1); a CI check that rejects private keys (§2.5).

---

## 1. Founder decisions applied

| Ref | Decision | Recorded as |
|---|---|---|
| F1 | API and worker run as two **ECS tasks on the EC2 instance** (ECS on EC2, no Fargate, no load balancer), each with its own IAM task role; IMDSv2 required with hop limit 1 so containers cannot use the instance role | D-81, Confirmed |
| F2 | Deploys may cause a **brief dashboard outage** if the measured outage is **≤ 30 s**; if longer, a local switch is built (§3.7). **R9:** the same ≤ 30 s limit applies to **planned instance replacements**; the old instance keeps serving until the replacement is healthy and ready, and a replacement that cannot meet the limit is rolled back, not completed (§3.5). Public menus are covered by §5 throughout | D-82, Confirmed (amended R9) |
| F3 | Replacement ≤ 10 min, 60-photo batch ≤ 15 min, API p95 < 1.5 s during the batch, measured under the conditions in §6 | D-83, Confirmed (pass/fail) |
| R7 #3 | Deploys by ECS service update to a digest-pinned task definition; migrations as a one-off ECS task; SSM Run Command only for operations and checks (§3.3). All other D-75 terms unchanged | D-75a, Confirmed with the cost condition below |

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
| Instance | Auto Scaling group min = max = desired = 1, health check type EC2; launch template: ECS-optimized Amazon Linux 2023 arm64 AMI, `t4g.small`, IMDSv2 required, hop limit 1, gp3 30 GiB; user data joins the cluster and runs the boot script (§3.5) |
| Placement | Launch type EC2; no capacity provider (managed scaling has nothing to do with one instance); no load balancer |
| `api` service | Desired count 1; bridge network mode; static port mapping host 443 → container 8443; task role `menuly-<env>-api`; memory hard limit 512 MiB; `stopTimeout` 30 s; container health check `menuly healthcheck live` every 10 s, timeout 3 s, 3 retries, start period 30 s |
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
5. **Pre-pull:** SSM Run Command runs the custom document `Menuly-PullImage` on the instance (digest parameter checked against a strict pattern), so the switch-over does not include the image download.
6. **Migration:** `ecs run-task` with `migrate`; the workflow waits for the task to stop and requires exit code 0. On failure the deploy stops and the services are untouched. Because migrations are expand/contract (D-75), the running version works with any migration that did apply.
7. **API switch:** `ecs update-service api` to the new revision. ECS stops the old task (SIGTERM: readiness turns to `draining`, in-flight requests finish within 30 s) and then starts the new task on host port 443. **This gap is the brief dashboard outage accepted by D-82** if it measures ≤ 30 s.
8. The workflow waits until ECS reports the service stable (task running, liveness healthy; the circuit breaker watches this phase).
9. **Readiness verification:** SSM Run Command runs `Menuly-ReadinessCheck` (§3.6) for the new task ARN, retrying for up to 60 s.
10. Only after the API is ready does the workflow update `worker` the same way (steps 7–8 with the worker's liveness check). A failed API deploy never touches the worker.
11. Smoke tests through CloudFront (staging: Playwright critical journeys, D-77; production: a short smoke set). The workflow records `release.deployed` and the measured outage (from the old task's stop to the first successful request through CloudFront) as V6 evidence for D-82.

### 3.4 Rollback

| Trigger | What happens | Who |
|---|---|---|
| New task fails to start or keeps failing its liveness check | The ECS deployment circuit breaker marks the deployment failed and returns the service to the last completed deployment | ECS, automatic |
| Readiness not passed within 60 s, or the smoke test fails | The workflow sets the service back to the revision recorded in step 3, waits for stability, runs the readiness check again, raises an alarm and opens an incident record | Deploy workflow, automatic |
| Problem found later | A `rollback` workflow (manual dispatch, same production approval) sets `api` and `worker` to a chosen earlier revision; target ≤ 15 min (doc 08 drill 5, V6) | Engineer |

- **Database:** never rolled back by a deploy. Expand/contract means the previous version runs on the current schema; a bad migration is fixed forward, and data damage uses the PITR runbook (D-27).
- **Retention:** task definition revisions are immutable and kept. ECR keeps the last 20 release images, so the rollback window is the last 20 releases; the lifecycle rule must not delete an image that one of those revisions references.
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

Rule: the old instance keeps serving all traffic until the new instance is healthy and ready; the only traffic interruption is the Elastic IP move, which must measure **≤ 30 s**; otherwise the replacement is rolled back and is **not** a successful replacement.

A `replace-instance` GitHub Actions workflow drives every step (manual dispatch; production requires approval in the protected environment, P9). It shares one concurrency group with the deploy workflow, so a deploy and a replacement never overlap. It runs in the patch window outside support hours. Auto Scaling instance refresh is **not** used, because it would terminate the old instance on its own schedule rather than after the cutover check.

*Temporary capacity:*

| Step | Action | State afterwards |
|---|---|---|
| 0 | Record the starting state: old instance ID, Elastic IP association, `api` and `worker` revisions; set scale-in protection on the old instance | Group 1/1/1, old instance protected |
| 1 | New launch template version (new AMI or instance type) becomes the default | Old instance unchanged |
| 2 | `UpdateAutoScalingGroup`: **max 2, desired 2** (min stays 1) | The group launches one new instance; the launch lifecycle hook holds it in `Pending:Wait` |
| 3 | The new instance joins the cluster; its boot script sees the old instance and stays in planned mode (step 4 of the unplanned list). `Menuly-PullImage` pre-pulls the current images on it | Two container instances; tasks only on the old one |
| 4 | `api` desired count **2**. Host port 443 is already taken on the old instance, so ECS can place the second task only on the new instance (a `distinctInstance` placement constraint makes this explicit) | Old `api` serving; new `api` starting, no traffic |
| 5 | `Menuly-ReadinessCheck` on the new task, for up to 10 min; then the workflow completes the lifecycle action with `CONTINUE` | New instance `InService`, ready, still no traffic |

*Cutover and the 30-second gate:*

| Step | Action |
|---|---|
| 6 | Start a probe from the workflow runner: one request per second to `GET https://app.menuly.co.in/api/ping` through CloudFront. The `app.` distribution has no origin group, so a fallback can never hide an outage. `/api/ping` **[R]** (T4) returns only an opaque boot identifier for the serving node, no data |
| 7 | Move the Elastic IP to the new instance (`AssociateAddress`, reassociation allowed) |
| 8 | **Gate:** the outage is the time from the first failed probe after step 7 to the first success that carries the new node's identifier (0 if no probe failed). Pass only if the outage is **≤ 30 s**, the new node answers within 30 s, and a menu request and a dashboard request through CloudFront succeed |

*If the gate passes, cleanup:*

| Step | Action | State afterwards |
|---|---|---|
| 9 | Set the old container instance to `DRAINING`, then set `api` desired count back to **1**. ECS stops the old `api` task (the replacement it would try to place has no free port and is cancelled by the desired count), stops the old `worker` (up to 120 s; River releases or finishes its job) and starts `worker` on the new instance | All tasks on the new instance |
| 10 | Remove scale-in protection from the old instance; `TerminateInstanceInAutoScalingGroup` on it **with desired capacity decremented** | Group desired 1 |
| 11 | `UpdateAutoScalingGroup`: **max 1** | Group back to 1/1/1 |
| 12 | Verify the end state: group 1/1/1; `api` 1 and `worker` 1 running on the new instance; Elastic IP on the new instance; old container instance deregistered; no instance outside the group. Record `infra.instance_replaced` with the measured outage (V4 evidence) | Done |

*If anything fails before or at the gate (readiness timeout, gate failure, any API error), rollback:*

| Step | Action |
|---|---|
| R1 | If the Elastic IP was moved, move it back to the old instance (the old `api` task never stopped, so it serves again immediately) |
| R2 | Set the **new** container instance to `DRAINING`, then `api` desired count 1 |
| R3 | If the lifecycle action is still pending, complete it with `ABANDON`; otherwise `TerminateInstanceInAutoScalingGroup` on the new instance with desired capacity decremented |
| R4 | `UpdateAutoScalingGroup` max 1; remove the old instance's scale-in protection; verify the end state as in step 12 (on the old instance) |
| R5 | Mark the run **failed**, raise an alarm and open an incident record. A failed run never counts as a replacement; the launch template default is reset to the previous version |

If the workflow itself dies mid-run, an hourly check alarms on any group whose desired or max is above 1, or any extra container instance, for more than 2 hours; the runbook applies R1–R5 by hand.

*Temporary cost:* a second `t4g.small` with a 30 GiB root volume for roughly 15–30 minutes per replacement, and its auto-assigned public IPv4 address during boot (no NAT gateway; the instance needs internet access before it holds the Elastic IP). Priced in V1 (P1). The account's On-Demand vCPU quota must allow two production instances plus staging at the same time (checked with P7).

**OS patching.** An in-place reboot of the only instance interrupts traffic for longer than 30 s, so it would break D-82. Patch Manager (D-76) therefore scans and installs patches that need **no reboot**. Patches that need a reboot (kernel, ECS agent, container runtime) arrive as a newer ECS-optimized AMI through the planned replacement above.

**Instance role (used only on the host; containers cannot reach it):**

| Permission | Why |
|---|---|
| ECS agent and ECR pull (`AmazonEC2ContainerServiceforEC2Role`, or a scoped equivalent written in T3) | Register, receive tasks, pull images, send container logs |
| `AmazonSSMManagedInstanceCore` | Run Command, Session Manager, Patch Manager (no SSH) |
| `ec2:AssociateAddress` on this Elastic IP allocation | Traffic switch after readiness (unplanned replacement only) |
| `autoscaling:CompleteLifecycleAction` on this group | `CONTINUE` / `ABANDON` (unplanned replacement only) |
| `ecs:ListContainerInstances` on this cluster | Detect a planned replacement (boot step 4) |

No Route 53 access and no secret access (D-24c). The instance role cannot change the group's capacity or drain instances; only the replacement workflow's role can (`autoscaling:UpdateAutoScalingGroup`, `SetInstanceProtection`, `TerminateInstanceInAutoScalingGroup`, `CompleteLifecycleAction` on this group; `ecs:UpdateService`, `UpdateContainerInstancesState` on this cluster; `ec2:AssociateAddress` on this Elastic IP; the two SSM documents), limited to its environment.

### 3.6 Readiness verification

| When | Check | How | On failure |
|---|---|---|---|
| Always, every 10 s | live | ECS container health check inside each container | ECS replaces the task. Readiness is never used for restarts, so a database outage does not cause restart loops |
| Unplanned replacement | ready | Boot script on the host: `docker exec` into the local `api` container, `menuly healthcheck ready` | `ABANDON`, retry, alarm |
| Planned replacement | ready, then the 30 s cutover gate | `Menuly-ReadinessCheck` on the new task; probe through `app.` during the Elastic IP move | Rollback R1–R5; run marked failed |
| Deploy | live, then ready | ECS circuit breaker (live); then `Menuly-ReadinessCheck` | ECS rollback; workflow rollback (§3.4) |
| From outside | public paths | 5-minute canary through CloudFront (doc 09 F20) | Alarm |

`Menuly-ReadinessCheck` is a custom SSM Command document with one parameter, the task ARN, validated by an allowed pattern (`^arn:aws:ecs:ap-south-1:[0-9]{12}:task/menuly-(staging|production)/[0-9a-f]{32}$`). It runs only `docker exec <api container of that task> /menuly healthcheck ready` and returns the exit code. The deploy and replacement workflow roles may run this document and `Menuly-PullImage`, only on instances tagged for their environment; it cannot run `AWS-RunShellScript` or open sessions.

### 3.7 Local switch, only if the measured deploy outage exceeds 30 s (D-82) [R]

Two API services (`api-blue`, `api-green`) on host ports 8443 and 8444, and a host-level port redirect (nftables) from 443 to the active one. An SSM document flips the redirect after the new service passes readiness; the old service stays up for instant rollback. TLS stays inside the API task, so the origin key never leaves it. During the switch two API tasks run (extra 512 MiB), which V3 must show fits on `t4g.small` (cost condition, D-75a). Designed in detail only if V6 shows it is needed.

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
- Each distribution has a cache behaviour `/errors/*` → that bucket, and **custom error responses** for 500, 502, 503 and 504 that return a page with the original status code and an error-caching TTL of 10 s.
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
| 2. Edge cache | Menu API response `s-maxage=30, stale-while-revalidate=60, stale-if-error=86400` (D-46) | Menus still in the edge cache |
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
- a second instance for about 15–30 minutes per planned replacement (§3.5);
- CloudTrail `GetObject` data events on the CDN and origin log prefixes (D-89).

Origin groups and custom error responses have no separate CloudFront charge to my knowledge (verify). All of these are rows in the V1 sheet. V1 remains **not completed** until the calculator estimate, its exports and the comparison exist.

---

## 8. What approval covers, and assumptions still to verify

**Approving this design would approve:**
- §3: the ECS layout, deploy, rollback, replacement and readiness mechanisms, including the planned-replacement workflow that implements D-82 as amended (temporary capacity, 30 s cutover gate, rollback and cleanup) and moving reboot-requiring patches to replacements.
- §4.2: the error-page hosting.
- §5: the menu and QR fallback, including the `X-Menuly-Viewer-Host` routing change.

It would not authorize T3 or any provisioning.

**Assumptions to verify (owner and gate):**

| # | Assumption | Verified in |
|---|---|---|
| A1 | The ECS agent, API (512 MiB), worker (1 GiB) and a migration task (128 MiB) fit on `t4g.small`; otherwise the cost condition is re-opened | V3 |
| A2 | Deploy outage (stop old task → new task serving) ≤ 30 s with pre-pull; otherwise §3.7 | V6 |
| A3 | A hung origin fails over within about 8 s with response timeout 4 s; connection failure within about 6 s | V2 / R2, R2b |
| A4 | S3 conditional `PutObject` (`If-Match`, `If-None-Match`) behaves as documented on the versioned fallback bucket | T11 integration test on staging |
| A5 | SeaweedFS may not implement conditional writes or presigned-POST limits like S3; such tests run on staging (D-88) | T9, T11 |
| A6 | The ECS-optimized AMI's 30 GiB root snapshot sets the minimum root volume size | T3 |
| A7 | The Elastic IP move plus CloudFront reconnecting takes well under 30 s, so planned replacements pass the gate | V4 (3 runs) |
| A8 | The account's On-Demand vCPU quota allows a second production instance during a replacement | T3 / P7 |
| A9 | ECS places the second `api` task only on the new instance (port 443 plus `distinctInstance`) and cancels the unplaceable replacement when the desired count returns to 1 | V4 |
| A10 | The menu endpoint takes no query parameters, and QR codes use one fixed alphabet | T11, T10 |
| A11 | Every issued QR code has a fallback object before it is printed | T10 reconciliation |
