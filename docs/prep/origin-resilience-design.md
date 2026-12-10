# Origin resilience design: health, replacement, error pages, menu fallback, origin certificate (draft)

**Status: DRAFT for founder review**, prepared 2026-12-10 after the founder's answers on the doc 10 §6 desk review (R6) and updated after the founder's answers on its open items (R7). Decided: F1–F3 (D-81–D-83), the error-page wording (D-85), Secrets Manager for the origin key (D-24c), the ECS deploy mechanism with a cost condition (D-75a) and QR behaviour during an outage (D-86). Designs still marked **[R]** (replacement steps, error-page hosting, menu fallback mechanism) are proposals until the founder reviews them; nothing here was provisioned or tested on AWS. The decision status of every item is in `07-decision-register.md` (D-81 to D-87, D-24c, D-75a).

**Built in the repository now (no infrastructure):** `/health/live` and `/health/ready` with `menuly healthcheck live|ready` (§3); the static error pages and their CI check (§4); a CI check that rejects private keys in the repository (§2.5).

---

## 1. Founder decisions applied

| Ref | Decision | Recorded as |
|---|---|---|
| F1 | API and worker run as two **ECS tasks on the EC2 instance** (ECS on EC2, no Fargate, no load balancer), each with its own IAM task role; the instance metadata hop limit is 1 so containers cannot use the instance role | D-81, Confirmed |
| F2 | Deploys may cause a **brief dashboard outage** (old task stopped, new task started) if the measured outage is **≤ 30 s**; if it is longer, a local switch is built (start new, check readiness, switch, keep old for rollback). Public menus are covered by §5 throughout | D-82, Confirmed |
| F3 | Replacement ≤ 10 min, 60-photo batch ≤ 15 min and API p95 < 1.5 s during the batch, measured under the conditions in §6 | D-83, Partly confirmed in R6; measurement conditions (§6) confirmed in R7, so the targets are now pass/fail |

**Inconsistency found in R6, decided in R7 (D-75a, Confirmed with a cost condition):** D-75 says production deployments go "through SSM Run Command". With ECS on EC2 (F1) the natural deploy is an **ECS service update** to a new task definition pinned by image digest, and migrations run as a one-off **ECS task**. Decision: GitHub Actions (OIDC, manual approval for production, unchanged) registers the task definition and updates the service; SSM Run Command remains for operations and for the readiness verification step (§3.3). Everything else in D-75 (no SSH, immutable digests, manual approval, separate migration job, expand/contract) is unchanged.

**Cost condition (R7): ECS must not cost more than plain EC2.** The AWS pricing page states there is no additional charge for the EC2 launch type; you pay for the EC2 instances, EBS volumes and public IPv4 addresses you create (checked 2026-12-10). To keep it that way:
- EC2 launch type only: no Fargate, no ECS Managed Instances (which add a fee on top of EC2), no load balancer.
- CloudWatch Container Insights **off**; the existing EMF metrics and logs (doc 09) are enough.
- ECS-optimized Amazon Linux AMI (no AMI charge); ECS Exec, if used, goes through Session Manager at no charge.
- **Bridge** network mode, not `awsvpc`: no extra network interfaces, and with hop limit 1 the containers cannot reach the instance metadata service (in `host` mode they could).
- The one real cost risk is capacity: the ECS agent uses some memory and CPU on a 2 GiB `t4g.small`. V3 measures it; if it would force a larger instance, the condition fails and the choice returns to the founder.

---

## 2. Origin certificate and private key: Secrets Manager evaluation (requirement D-87; Secrets Manager confirmed, D-24c)

### 2.1 Requirement

Store the origin TLS certificate and private key so that only the processes that need them can read them; never in GitHub, source code, images, OpenTofu state or logs.

### 2.2 Options compared

| Criterion | SSM Parameter Store `SecureString` (current D-24b) | **AWS Secrets Manager** |
|---|---|---|
| Size | Standard 4 KB (chain + key may not fit); advanced 8 KB at a small monthly charge | 64 KB: chain and key in one JSON secret |
| Restricting readers | Identity policies only; no resource policy on the parameter | **Resource policy on the secret** can deny every principal except the named roles, in addition to identity policies and the KMS key policy |
| Versions and rollback | Parameter history | Staging labels `AWSCURRENT` / `AWSPREVIOUS`: atomic switch to a renewed certificate and one-step rollback |
| Renewal | Custom job on the instance (needs Route 53 write access on the instance) | **Rotation function** (Lambda) on a schedule: renewal runs outside the instance, so the instance never holds Route 53 permissions |
| Audit | CloudTrail | CloudTrail; alarms on reads by unexpected principals are straightforward |
| Cost | Standard free; advanced parameter small monthly charge | Per secret per month plus API calls (one secret per environment); price to verify in V1 |

ACM exportable public certificates are another option (ACM issues and renews; the certificate is exported to the instance). It is priced per certificate; check availability and price in V1 before considering it. Not recommended for the pilot unless cheaper.

### 2.3 Design (D-24c confirmed in R7; implementation details settled in T3)

1. **One secret per environment** (`menuly/<env>/origin-tls`), JSON `{ "certificate_chain": "...", "private_key": "..." }`, ECDSA P-256 key, encrypted with the environment's customer managed KMS key.
2. **Readers:** only the **API task role** (the Go server terminates origin TLS itself; no proxy). The application reads the secret at start through the SDK, keeps it in memory, never writes it to disk or logs, and re-reads it every few hours so a renewal needs no restart. It is **not** injected as an environment variable (environment variables are visible to anyone who can inspect the container on the host).
3. **Writer:** only the **rotation Lambda role**, which renews by ACME DNS-01 with Route 53 permission limited to TXT records for `_acme-challenge.<origin host>`, then writes a new version.
4. **Resource policy:** explicit deny of `GetSecretValue`, `PutSecretValue` and `UpdateSecret` for every principal other than those two roles; KMS key policy allows `Decrypt` for the same roles only through Secrets Manager. Changing the resource policy needs a Platform Owner role and raises an alarm (CloudTrail → EventBridge → SNS).
5. **No key in GitHub or OpenTofu state:** OpenTofu creates the secret **without a value**; the first version is written by the rotation Lambda. CI roles have no permission on the secret.
6. **Monitoring:** days-to-expiry metric from the API and an alarm at 20 days; rotation failure alarm.
7. **Scope:** only the origin certificate moves to Secrets Manager. Other application secrets stay in SSM Parameter Store per D-24b unless the founder decides otherwise.

**Decided (D-24c, R7):** Secrets Manager for the origin certificate and key, as above. This amends the "cached in SSM" part of D-24b.

### 2.4 Effect on V4

V4 then checks: a replacement task reads the current version; a forced rotation is picked up without restart; a role other than the API task role is denied (`AccessDenied`) when reading the secret.

### 2.5 Repository guard (built)

`make secrets-scan` (run in CI) fails if any tracked file contains a PEM private-key header. It complements, and does not replace, GitHub secret scanning push protection, which can be enabled with P9.

---

## 3. Health endpoints and readiness-gated replacement (requirement D-84)

### 3.1 Endpoints (built)

| Endpoint | Returns 200 when | Used by |
|---|---|---|
| `GET /health/live` | The process is running and serving HTTP. No dependency checks | ECS container health check (`menuly healthcheck live`): restarts a hung or crashed task. A database outage never causes restarts |
| `GET /health/ready` | Every critical dependency check passes (database ping, 2 s budget) **and** the process is not shutting down; otherwise 503 | Boot gating, deploy verification (§3.2–3.3). Never includes error details; failures are logged |

Both paths are outside `/api/*`, so CloudFront never routes public traffic to them. In staging and production `serve` refuses to start without a database URL, so readiness always covers the database there.

### 3.2 Instance replacement [R]

1. Auto Scaling group (min = max = desired = 1) with an ECS capacity provider; EC2 status checks replace a failed instance.
2. A launch lifecycle hook keeps the new instance in `Pending:Wait`.
3. Boot script: wait for the ECS agent and the API task, then poll `menuly healthcheck ready` inside the API container (up to 15 min).
4. **Only after readiness** the script associates the Elastic IP (moving CloudFront traffic to this instance) and completes the lifecycle action with `CONTINUE`. On timeout it completes with `ABANDON`; the group terminates the instance and tries again, and an alarm notifies the team.
5. Instance role permissions are limited to: ECS agent, SSM agent, CloudWatch agent, `ec2:AssociateAddress` on this Elastic IP, `autoscaling:CompleteLifecycleAction` on this group.
6. Planned replacements (patching, AMI updates) use instance refresh with launch-before-terminate, so traffic moves only to a ready instance.

### 3.3 Deploy verification [R]

ECS deploys with minimum healthy 0 % / maximum 100 % (one task per port on one instance). After the service is stable, the workflow runs `menuly healthcheck ready` in the new task through SSM Run Command; if it does not pass within the limit, the workflow redeploys the previous task definition. The measured outage decides F2 (≤ 30 s).

---

## 4. Static error pages (requirement D-85)

### 4.1 Built

`static/error-pages/menu-unavailable.html` (public menu and QR) and `service-unavailable.html` (dashboards, main site). Self-contained (no scripts, no external resources), `noindex`, under 8 KB, mobile-friendly. `pnpm error-pages:check` (CI) enforces this and prints each page's Content-Security-Policy with the style hash.

**Wording confirmed by the founder (R7)** as drafted (the original request was cut off after "should see a clear message:"):
- Menu: "This menu is temporarily unavailable. Please ask the restaurant staff for a menu. We are working to bring the menu back. Please try again in a few minutes."
- Dashboards: "Menuly is temporarily unavailable. We are working to restore the service. Please try again in a few minutes. If the problem continues, contact Menuly support."

Pages are English only for now; Kannada, Hindi and Tamil versions need reviewed translations (platform text, D-17/D-51) before they are added.

### 4.2 Hosting [R] (T3)

- Stored in the web-bundles S3 bucket under `errors/`, deployed by CI like the app bundles; served only through CloudFront with origin access control; never from EC2.
- Each distribution gets a cache behaviour `/errors/*` → S3 and **custom error responses** for 500, 502, 503 and 504 → the matching page, with the original status code kept and an error-caching TTL of 10 s (so recovery is visible quickly).
- CloudFront origin settings for the API origin: connection timeout 3 s, 2 attempts, so customers see a page or the fallback within about 6 s instead of hanging.
- The dashboard and public-menu apps (served from S3, unaffected by an API outage) show the same wording when an API call fails or returns an HTML error page.
- Response headers policy for `/errors/*`: the CSP printed by the check, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`.

---

## 5. Public menu fallback during an origin outage (requirement D-86)

### 5.1 Goal

Customers keep seeing the **last successfully published** menu of the restaurant they scanned, without depending on the EC2 origin, wherever CloudFront and S3 can serve it; otherwise a clear page (§4).

### 5.2 Layers [R]

| Layer | Mechanism | Covers |
|---|---|---|
| 1. Static app | Public-menu app, images and error pages come from S3 through CloudFront | Unaffected by an EC2/RDS outage |
| 2. Edge cache | Menu API response `s-maxage=30, stale-while-revalidate=60, stale-if-error=86400` (D-46) | Menus still in the edge cache |
| 3. **Origin failover** | CloudFront origin group for `/api/public/menus/*` and `/q/*`: primary = EC2 API, secondary = S3 fallback copy; fails over on connection failure, timeout, 500, 502, 503, 504 | Menus **evicted or expired** from the cache, or never cached at that edge location |
| 4. Error page | §4 custom error response | Restaurant never published, or both origins unavailable |

CloudFront does not guarantee that cached objects stay for the whole `stale-if-error` window, so layer 3 is what makes the fallback reliable for low-traffic menus.

### 5.3 The fallback copy

- **What:** the exact bytes of the restaurant's current public snapshot (already public-safe: built from the allow-list, D-62/D-63), stored at `fallback/api/public/menus/{slug}` in a private bucket with versioning, served only through CloudFront OAC. The origin path `/fallback` maps the request path to the key.
- **When written:** by the worker after every successful render (full publish, fast update, rollback, pause, resume, offer window), **after** the database commit. Never before, so a failed render never replaces the copy (the last successful snapshot is preserved).
- **Ordering:** object metadata carries `snapshot_no`; the worker writes with a conditional request on the previous ETag so an older render can never overwrite a newer one.
- **Paused restaurants:** the paused snapshot replaces the copy, so the fallback shows the paused state, not the old menu.
- **Slug change:** the new key is written; the old key is deleted (old hosts are redirected at the edge before any origin).
- **Headers:** `Content-Type: application/json`, `Cache-Control: public, max-age=0, s-maxage=30`.
- **Reconciliation:** a daily check `fallback_matches_current_snapshot` (doc 09 §4.7) compares each restaurant's fallback object with its current snapshot hash; a mismatch alarms.

### 5.4 QR codes during an outage

`/q/{code}` is never cached (D-03). Its fallback object `fallback/q/{code}` is a small static HTML page (no scripts) that links to and refreshes to `https://{slug}.menuly.co.in/`, written whenever a QR code's target changes. During an outage a scan therefore still reaches the menu, with a page instead of the usual 302. These opens are counted from CloudFront logs (status 200 on `/q/*` instead of 302), not from the API log. **Accepted by the founder (R7)** as degraded outage behaviour, an exception to the 302 logged by the API in D-03.

### 5.5 Security

- The CloudFront Function on the menu host (already used for old-slug redirects) rejects `/api/public/menus/{slug}` when `{slug}` is not the host's slug, **at the edge**, so the S3 fallback can never serve another restaurant's menu on a forged host (PB-2 holds during an outage).
- Only GET and HEAD fail over (CloudFront origin groups support only read methods); every write fails with the service-unavailable response.
- The fallback bucket holds only data that is already public; no drafts, revisions or approvals ever reach it.

### 5.6 What cannot be covered

- A CloudFront-wide failure, or S3 and EC2 failing together.
- Writes (price updates, approvals) during an EC2/RDS outage.
- A menu whose latest fallback write failed: the previous copy is served until reconciliation detects the mismatch.

### 5.7 Tests on staging (added to doc 12 G6 and doc 09 F23)

| # | Scenario | Expected |
|---|---|---|
| R1 | Warm menu in cache; stop the API task | Menu served (stale-if-error); no error page |
| R2 | **Evicted entry:** invalidate `/api/public/menus/{slug}*`; stop the API | Menu served from the S3 fallback within ~6 s |
| R3 | **Expired entry:** wait past `s-maxage`; stop the API | Menu served (stale or fallback) |
| R4 | Menu never requested at that edge (new test restaurant, published once) | Menu served from the S3 fallback |
| R5 | Paused restaurant during the outage | Paused page, not the old menu |
| R6 | Forged host (`a.` host, `b` slug in path) during the outage | 404 at the edge |
| R7 | QR scan during the outage | Fallback page leads to the menu; counted in CDN logs |
| R8 | Dashboard during the outage | App loads; clear service-unavailable message within ~6 s; no hang |
| R9 | Unpublished restaurant during the outage | Menu-unavailable page |
| R10 | Recovery | Fresh content within the 60 s propagation target |

---

## 6. Measurement conditions for D-83 (confirmed in R7)

| Target | Conditions |
|---|---|
| Instance replacement ≤ 10 min | Staging with production shape; image already in ECR; start = instance terminated (or failed status check); end = `/health/ready` 200 on the new instance **and** a dashboard API request through CloudFront returns 200; 3 runs, report each and the maximum; pass if the maximum ≤ 10 min |
| 60-photo batch ≤ 15 min | 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC, uploaded together by one user; start = last upload confirmed; end = last rendition stored; CPU credit balance at the start recorded; run once with a full and once with an empty credit balance; pass if both ≤ 15 min |
| API p95 < 1.5 s during the batch | k6 at 5 requests/s on dashboard read endpoints through CloudFront for the whole batch; uploads excluded; p95 measured by k6 and cross-checked in the API metrics; pass if p95 < 1.5 s |

---

## 7. Cost notes for V1

ECS on the EC2 launch type has no separate charge (§1). Secrets Manager (one secret per environment), a rotation Lambda and the fallback objects are small; origin groups and custom error responses have no separate CloudFront charge to my knowledge (verify). Added to the V1 sheet as rows to price.
