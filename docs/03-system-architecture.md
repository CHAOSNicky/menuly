# 03 — System Architecture

**Last updated:** 2026-12-11, after the founder's answers to the R24 questions (R25; statuses per `07-decision-register.md`).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision) · **[D-xx]** open decision (`07-decision-register.md`; open: the D-33 entity name and the D-93 pilot terms, both inputs).

---

## 1. Principles

**[C]** Go modular monolith (D-57) · React + TypeScript, PostgreSQL, S3, CloudFront (D-58) · AWS `ap-south-1` (D-59) · Redis only on demonstrated need (D-60) · monorepo (D-61) · multi-tenant from day one with a shared database · tenant-aware data access plus RLS · fast mobile public menu · three independently deployable frontends · background processing only where needed · auditable changes.

**Infrastructure (D-24, D-24a, D-24b, D-80 confirmed):** EC2 `t4g.small` (single-AZ, direct CloudFront origin, no ALB initially), RDS PostgreSQL `db.t4g.micro` (D-91) Single-AZ, private S3, OpenTofu and GitHub Actions with OIDC, SSM Parameter Store for secrets, one AWS account with staging and production separated by VPC, IAM and tags. Cost verification and technical validation (V1–V7) are mandatory staged gates: V1 **passed** (R20), V2–V7 **not completed**; see [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md). This document describes the application architecture; it does not authorize provisioning.

## 2. System context

```mermaid
flowchart LR
  Customer((Customer<br/>mobile browser)) -->|scan| APEX[CloudFront<br/>menuly.co.in]
  APEX -->|/q/code 302| PUB[CloudFront<br/>*.menuly.co.in]
  Customer --> PUB
  Owner((Owner / Manager / Staff)) --> APP[CloudFront<br/>app.menuly.co.in]
  Team((Internal team)) --> ADM[CloudFront<br/>admin.menuly.co.in]

  PUB -->|static app| S3W[(S3: web bundles)]
  PUB -->|/img/*| S3P[(S3: published images)]
  PUB -->|/api/public/*| API
  APEX -->|/q/*| API
  APEX -->|/*| S3W
  APP -->|static| S3W
  APP -->|/api/*| API
  ADM -->|static| S3W
  ADM -->|/api/*| API

  API[Go API<br/>EC2, D-24] --> PG[(PostgreSQL<br/>RDS, D-24)]
  WORKER[Go worker<br/>same binary] --> PG
  API -->|presigned uploads| S3V[(S3: private<br/>originals, masters, evidence)]
  WORKER --> S3V
  WORKER -->|copy at publish| S3P
  API --> SES[[Amazon SES]]
  WORKER --> SES
```

## 3. Deployables

| Deployable | Tech | Hosting | Notes |
|---|---|---|---|
| `services/api` mode `serve` | Go | ECS task on the EC2 `t4g.small` instance (**[C]** D-24, D-81; V1 passed, V2–V7 not completed) | Stateless HTTP API for all apps; `/health/live` and `/health/ready` (**[C]** D-84) |
| `services/api` mode `worker` | Go, same artifact | Second ECS task on the same instance, own task role (**[C]** D-24, D-81; V3 benchmark not completed) | Background jobs on a Postgres-backed queue |
| `apps/public-menu` | React + TS, Vite | S3 + CloudFront | Strict size budget; SPA with pre-rendered fallback page (**[C]** D-32) |
| `apps/restaurant-dashboard` | React + TS, Vite | S3 + CloudFront | Mobile-first for price/availability and approvals; English and Kannada UI (**[C]** D-28) |
| `apps/admin-dashboard` | React + TS, Vite | S3 + CloudFront | Work queues, publishing, photography; English and Kannada UI (**[C]** D-28) |
| Main website | Static placeholder page | S3 + CloudFront | **[C]** D-54 |
| Static error pages (`static/error-pages/`) | Self-contained HTML, no scripts | S3 + CloudFront custom error responses, never EC2 | **[C]** D-85 (English wording confirmed, R7; translations to follow); hosting design approved (D-90), not built |
| Public menu fallback copy | Current public snapshot JSON per restaurant | Private S3 bucket, CloudFront origin-group secondary | **[C]** D-86 (requirement); design approved (D-90), not built |

The API and worker are one binary with two modes, packaged as a container image so it can run on any option in doc 10.

## 4. Domains, hosts, routing and cookie boundaries **[C]** D-01, D-03

| Host | Purpose | CloudFront routing |
|---|---|---|
| `menuly.co.in` | Main website and permanent QR links | `/q/*` → origin group: API, then S3 fallback copy (no caching; D-86); `/errors/*` → S3; `/*` → static site |
| `app.menuly.co.in` | Restaurant dashboard | `/api/*` → API; `/*` → dashboard bundle |
| `admin.menuly.co.in` | Internal dashboard | `/api/*` → API; `/*` → admin bundle; AWS WAF deferred during the pilot (D-24) |
| `{slug}.menuly.co.in` | Public menus | `/api/public/menus/*` → origin group: API, then S3 fallback copy (D-86); path-only cache key, the slug/host match enforced at the edge; `/img/*` → published images; `/errors/*` → S3; `/*` → public-menu bundle |
| `{slug}.staging.menuly.co.in`, `app.staging.menuly.co.in`, `admin.staging.menuly.co.in` | Staging (**[C]** D-45) | Same routing as production |
| `staging.menuly.co.in` | Staging main site and QR links `staging.menuly.co.in/q/{code}` (**[C]** D-45) | Same routing as `menuly.co.in` |

TLS: ACM certificate in `us-east-1` for CloudFront covering `menuly.co.in` and `*.menuly.co.in` (the wildcard covers `app`, `admin` and slugs; apex needs its own name). CloudFront allows the specific `app.` and `admin.` names on separate distributions alongside the wildcard distribution. Route 53 hosts the zone. Staging has its own wildcard certificate `*.staging.menuly.co.in` (**[C]** D-45; it is not covered by `*.menuly.co.in`), plus the staging main-site name `staging.menuly.co.in`. Origin TLS (CloudFront → EC2): a Let's Encrypt certificate for the origin host name only (`origin.menuly.co.in`; staging `origin.staging.menuly.co.in`), obtained by DNS-01 validation through Route 53, stored in **Secrets Manager** and readable only by the API task role, renewed by a rotation function (**[C]** D-24b, D-24c). **The viewer `Host` is never forwarded to the API origin [R]:** CloudFront would then require the origin certificate to match every viewer host, and S3 fallback origins need their own `Host`. A viewer-request CloudFront Function passes the viewer host in `X-Menuly-Viewer-Host` instead, overwriting any value the viewer sent (`prep/origin-resilience-design.md` §5.4). Staging hosts are same-site with production, so the cookie and Host protections below apply to staging builds too, and the G3 cookie-tossing tests include a staging subdomain.

**Same-domain security model.** Public menus and dashboards share the registrable domain `menuly.co.in`, so they are "same-site" in browser terms. Mitigations **[R]** (implementing D-01):
1. Session cookies use the `__Host-` prefix (`__Host-menuly_app`, `__Host-menuly_admin`): `Secure`, `HttpOnly`, `Path=/`, **no `Domain` attribute**, so they are host-only and cannot be set or overwritten by any other subdomain.
2. `SameSite` is not relied on for CSRF protection, because restaurant subdomains are same-site. Every state-changing request needs an exact `Origin` match (`https://app.menuly.co.in` or `https://admin.menuly.co.in`) **and** a custom request header.
3. Admin and restaurant sessions are separate tables/scopes; an admin session is never valid on `app.` and vice versa.
3a. `SameSite` values are set deliberately; recommendation (not approved): `Strict` for the admin session, `Lax` for the restaurant session (owners arrive from email links), never `None`.
3b. A request carrying duplicate session-cookie names is treated as unauthenticated; the server reads only the exact `__Host-` names, so cookies tossed from a restaurant subdomain (`Domain=.menuly.co.in` or narrower `Path`) cannot shadow the session.
3c. Strict CORS: dashboards call the API same-origin, so no `Access-Control-Allow-*` headers are sent by default; any exception is an exact-origin allowlist entry, never a wildcard or a reflected `Origin`.
3d. Host validation per route group (`admin.` → `/api/admin/*`; `app.` → restaurant APIs; `{slug}.` → `/api/public/*`; apex → `/q/*`), applied to the viewer host carried in `X-Menuly-Viewer-Host` (set only by the CloudFront Function); the origin accepts only CloudFront traffic carrying a secret header.
4. Public menus never run restaurant-supplied HTML or scripts; all tenant text is escaped; strict CSP on every host.
5. Slugs are checked against a reserved-word list **[C]** D-02 (`staging` reserved, D-45). Proposed list **[R]**: `www`, `app`, `admin`, `api`, `q`, `static`, `assets`, `cdn`, `img`, `mail`, `email`, `smtp`, `status`, `help`, `support`, `docs`, `blog`, `staging`, `stage`, `dev`, `test`, `demo`, `beta`, `auth`, `login`, `account`, `billing`, `pay`, `menuly`, `security`, `legal`, `privacy`.

## 5. Backend module structure (Go)

```text
services/api/
├── cmd/menuly/                # main: serve, worker, migrate, seed, report, admin (break-glass)
├── openapi/                   # OpenAPI 3.1 contract
├── migrations/                # goose SQL migrations
├── internal/
│   ├── platform/              # config, db, tx, logging (slog + EMF), errors, ids, clock
│   ├── httpx/                 # router, middleware, problem+json, auth context, CSRF
│   ├── authz/                 # capability registry, role→capability mapping, access checks
│   ├── identity/              # users, sessions, passwords, invitations, TOTP, recovery codes
│   ├── tenancy/               # restaurants, memberships, internal access, slugs
│   ├── catalog/               # menus, categories, items, price entries, fast-update fields
│   ├── content/               # revisions, review requests, approvals (incl. external)
│   ├── branding/              # branding revisions, templates, font catalog
│   ├── media/                 # assets, upload validation, derivatives, storage
│   ├── photography/           # jobs, photo tasks, photo versions
│   ├── publishing/            # baselines, public snapshots, fast update, rollback, preview
│   ├── publicmenu/            # host resolution, public snapshot read
│   ├── qr/                    # codes, redirect, PNG/SVG rendering
│   ├── billing/               # plans, trial dates, service records
│   ├── notify/                # email
│   ├── audit/                 # event registry, audit writer
│   ├── opsjobs/               # probes, reconciliation, CDN rollup, reports
│   ├── importer/              # (later) AI extraction
│   ├── translation/           # language approvers, translations, outdated marking, English fallback (thin release, D-53)
│   └── analytics/             # (later) customer-side analytics
└── test/                      # integration, isolation, permission suites
```

Rules **[R]**: a module never queries another module's tables; dependency direction enforced in CI; in-process calls only; async work is a job.

Libraries **[R]**: `net/http` + `chi`, `pgx/v5`, `sqlc`, `goose`, `riverqueue/river`, `oapi-codegen`, `slog`, `govips` (libvips with libheif), `golang.org/x/crypto/argon2`, a maintained TOTP library (RFC 6238), a maintained QR library, `testcontainers-go`.

## 6. Request pipeline, authorization and tenant isolation

```text
request
 → request ID, structured log context, panic recovery
 → rate limit (per IP/route; per account on auth endpoints)
 → session authentication (host-specific cookie → session → user)
 → internal users: require completed TOTP for the session
 → Owners with an enrolled TOTP factor: require completed TOTP for the session (D-36, R25)
 → CSRF: exact Origin match + custom header on unsafe methods
 → tenant resolution: /api/restaurants/{rid}/...
     · restaurant user: active membership(user, rid), and the restaurant's dashboard access not closed
       (recovery period ended or churned → paused notice only, D-04b, D-31)
     · internal user: internal access policy (currently "all restaurants"; "assigned only" supported)
     · no access → 404
 → capability check, e.g. catalog.price.update, content.approve, publishing.publish
 → handler → service (invariants, state machines) → store
     · stores require a TenantScope value
     · SET LOCAL app.restaurant_id inside the transaction; RLS enforces it
 → domain event written in the same transaction (doc 09)
```

### 6.1 Capability-based authorization **[C]** D-07, D-08
- Capabilities are constants in a code registry (`catalog.price.update`, `catalog.availability.update`, `content.draft.edit`, `content.approve`, `content.external_approval.record`, `branding.draft.edit`, `photography.version.upload`, `publishing.publish`, `publishing.rollback`, `members.manage`, …).
- Roles are rows in `roles` with `role_capabilities`; the predefined Owner/Manager/Staff and internal roles are seeded data. Handlers check capabilities, never role names. Custom roles later = new rows, no code change.
- Internal access policy is a platform setting (`all_restaurants` now). The `assigned_restaurants` mode uses `internal_restaurant_assignments`, enforced in the same middleware for every endpoint.
- Capability sets per role: **[C]** D-41 (as amended in R5: Staff update availability and prices) and D-41a (four internal roles: Platform Owner, Menuly Admin, Photographer, Support); see `04-domain-model.md` §6.

### 6.2 Isolation layers
| Layer | Control |
|---|---|
| 1 | Access middleware from DB state, never from client-supplied IDs |
| 2 | Typed `TenantScope` required by tenant stores |
| 3 | PostgreSQL RLS (`FORCE ROW LEVEL SECURITY`) keyed on `app.restaurant_id` |
| 4 | Composite foreign keys `(restaurant_id, id)` |
| 5 | Public API reads only the current public snapshot, QR codes and slug history, through the separate `app_public` role (RLS applies, no BYPASSRLS). The restaurant is resolved from the slug in the path, which must match the viewer host (§7.3) |
| 6 | Automated isolation and permission suites over every endpoint |

DB roles **[R]**: `app_tenant` (RLS), `app_public` (public read path only: column-restricted `SELECT` plus RLS policies that expose only current snapshots, non-revoked QR codes and slug history; no BYPASSRLS), `app_platform` (BYPASSRLS, narrow internal repositories only), `app_migrator`, `app_readonly`.

## 7. Approval, publishing and fast updates **[C]** D-11, D-13, D-62, D-63

### 7.1 Concepts
- **Approved revision:** governed content the owner (or the Menuly team, for languages it approves) has approved. Approval never changes the public menu.
- **Published baseline** (`publications`): created only by an explicit **full publish** by an authorized internal user. It freezes, for every item, which approved revision, photo version and branding revision are published, plus basic fields (D-44). It is internal (never served directly) and immutable.
- **Public snapshot** (`public_snapshots`): the JSON document customers receive. Always rendered from exactly one baseline plus the current fast-update fields. Immutable and versioned. `restaurants.current_public_snapshot_id` points to the live one.

### 7.2 Flows

```mermaid
sequenceDiagram
  participant O as Owner
  participant T as Internal publisher
  participant A as API/Worker
  participant DB as Postgres
  participant C as Customer (via CloudFront)
  O->>A: Save Changes & Approve (description v3)
  A->>DB: revision v3 approved (approver, hash) — public unchanged
  T->>A: Review diff, Publish
  A->>DB: new baseline B7 (approved revisions, photos, branding) 
  A->>DB: render public snapshot S21 = B7 + live fields; set current
  O->>A: Price Half 140 → 150 (fast update)
  A->>DB: update price entries + enqueue render (debounced 5 s)
  A->>DB: render S22 = B7 + live fields (no drafts, no newer approvals)
  C->>A: GET /api/public/menus/{slug} → S22
```

- **Fast update** renders from the **current baseline**. Items absent from the baseline are ignored; their price/availability is stored and appears only after a later full publish. It never reads `approved` revisions that are not in the baseline. This is the guarantee behind D-63.
- **Full publish** shows the publisher a diff (items added/removed, governed fields changed, photos changed, branding changed) and requires confirmation. Scope: all currently approved content, excluding content awaiting owner or Menuly approval **[C]** D-42.
- **Rollback** makes an earlier baseline current and renders a new public snapshot from it with current fast-update fields; the historical snapshots stay stored.
- **First successful full publish** sets `restaurants.first_published_at` (never changed afterwards) and starts the 30-day trial (D-05).
- The snapshot builder has one allow-list of public fields, validates against a JSON schema and fails closed (current snapshot stays live).

### 7.3 Caching **[C]** D-70, D-46 (24 h window, targeted purge)
- `GET /api/public/menus/{slug}` **[R]** (the slug in the path must equal the slug of the viewer host, otherwise 404; checked at the edge by the CloudFront Function and again by the API; no query parameters): `Cache-Control: public, max-age=0, s-maxage=30, stale-while-revalidate=15, stale-if-error=86400` (24 h, **[C]** D-46) and an `ETag`. Propagation target p95 ≤ 60 s without invalidations (D-65): the worst case is the fast-update debounce (5 s) plus snapshot rendering plus `s-maxage` (30 s) plus `stale-while-revalidate` (15 s), about 52 s; the probe (`ops.propagation_probe`) measures it. The former value `stale-while-revalidate=60` allowed about 95 s and was corrected in R24 (**[R]**). If the origin fails, CloudFront keeps serving the last published snapshot for up to the `stale-if-error` window. The cached response is always a published, public-safe snapshot, so it is safe to serve; the risk is staleness of prices/availability, which the bounded window limits.
- **Emergency purge [C] D-46:** a Menuly Admin triggers a **targeted** invalidation for one restaurant (incorrect prices, harmful content, serious compliance issues); the action is audited (`cdn.invalidation_requested` / `cdn.invalidation_completed`). Broad `/*` invalidation is not the normal process. Design **[R]**: CloudFront invalidates by path and cannot target a `Host` value, so the public menu API carries the slug in its path and the purge invalidates `/api/public/menus/{slug}*`; harmful images are purged by their content-addressed `/img/{key}` paths. Runbook: fix the content first (rollback or fast update), check the origin is healthy (a purge during an origin outage removes the stale copy customers would otherwise see), then purge. Feasibility is part of V2.
- **Restaurant emergency path [C] D-94:** publishing stays internal. Out of hours a restaurant hides a wrong or harmful item at once with a fast update (item visibility, Owner and Manager **[R]**; or unavailable with the `hide` display rule, all restaurant roles), which reaches the public menu within the propagation target; Menuly then corrects the content, publishes after Owner approval and purges if needed.
- **Slug change [C] D-02:** the old host permanently redirects to the new host. Mechanism **[R]**: a CloudFront Function with a key-value map of retired → current slugs returns `301` at the edge for the old public host; the map is updated when a slug changes; old slugs are never reused. Verified in V2.
- `/q/*`: `Cache-Control: no-store`; every open reaches the API and is logged.
- **Origin outage fallback [C] D-86 (requirement), design approved D-90 (not built)** (`prep/origin-resilience-design.md` §5): `stale-if-error` covers only objects still in the edge cache, and CloudFront may evict them before 24 h. The worker therefore writes each successfully rendered public snapshot to a private S3 fallback copy after the database commit (never before, so a failed render keeps the previous copy). A CloudFront origin group serves `/api/public/menus/*` and `/q/*` from that copy when the API origin fails (connection failure, timeout, 500/502/503/504). The slug/host check runs in the CloudFront Function at the edge so the fallback can never serve another restaurant's menu. Tested with a warm, an expired and an evicted cache entry (doc 12 G6).
- **Error pages [C] D-85:** when no menu can be served and on dashboard paths, CloudFront custom error responses return the static pages from S3 (§3).
- Images and bundles: content-hashed, immutable, one-year caching.
- Draft previews: authenticated, `no-store`, never through the public distribution.

## 8. Media and photography pipeline **[C]** D-66

```mermaid
flowchart LR
  U[Uploader] -->|1. request upload| API
  API -->|2. presigned POST, size-limited, quarantine/| U
  U -->|3. upload| Q[(S3 private: quarantine/)]
  U -->|4. confirm| API
  API -->|5. enqueue validate| W[Worker]
  W -->|6. sniff, decode, pixel limit, hash| Q
  W -->|7. valid → originals/ or masters/| P1[(S3 private)]
  W -->|8. on approval: derivatives → private renditions/| P1
  W -->|9. on full publish: copy renditions of published versions| PUBIMG[(S3 published images)]
```

- Private bucket: `quarantine/` (1-day lifecycle), `originals/`, `masters/` (edited), `renditions/` (derivatives of approved versions), `evidence/` (external-approval evidence). Versioning on.
- Published-images bucket: only renditions of photo versions referenced by a published baseline, reachable only via CloudFront OAC. Keys are content-addressed and immutable.
- On rollback, renditions needed by the restored baseline are copied (idempotent). Unpublished renditions are never copied, so approved-but-unpublished photos cannot be fetched.
- Accepted input: JPEG, PNG, WebP, HEIC/HEIF; no SVG. Limits **[R]**: 25 MB/file, 50 megapixels. WebP + JPEG renditions at 320/640/1280 px (**[C]** D-30); AVIF only by a later founder decision.
- Integrity checklist stored on each photo version; publishing a version without a completed checklist is blocked.

## 9. Background jobs

Postgres-backed queue (River) **[R]**: transactional enqueue, retries, unique/debounced jobs, periodic jobs, no extra infrastructure.

| Job | Trigger |
|---|---|
| `media.validate` | Upload confirmed |
| `media.renditions` | Photo version approved; branding image approved |
| `publishing.full_publish` | Publisher confirms (runs build + copy + render) |
| `publishing.fast_render` | Price/availability change (unique per restaurant, 5 s debounce) |
| `notify.email` | Invitations, resets, review requests |
| `notify.price_digest` | Daily 07:00 IST **[R]**: emails each Owner the previous day's price changes made by Staff and Managers, read from the audit log; nothing sent when there were none (**[C]** D-41, R25) |
| `ops.propagation_probe` | Hourly |
| `ops.reconciliation` | Daily 04:00 IST |
| `ops.cdn_rollup` | Nightly |
| `ops.weekly_report` | Monday 06:00 IST |
| `billing.trial_dates` | On first publish: records trial dates. Daily: sends reminders before the trial ends; **pauses the public menu automatically at day 30** unless a subscription is recorded (no extensions); at the end of the recovery period closes restaurant users' dashboard access (sessions revoked, login shows a paused notice) and keeps the menu paused (Menuly Admin can reactivate, which restores access; D-04b amended R25); starts a 7-day grace period for a lapsed paid subscription (menu live, owner notices) and then pauses (**[C]** D-04). Each pause renders a paused-state snapshot and is audited |
| `publishing.offer_window` | An offer's `valid_from` or `valid_to` passes: renders a new public snapshot from the current baseline so the offer appears or disappears (**[C]** D-20; mechanism **[R]**) |

Failed jobs are visible in the admin dashboard with retry/discard actions.

## 10. Security design

| Area | Design |
|---|---|
| Passwords | Argon2id; minimum length 10 |
| Internal 2FA **[C]** | TOTP (RFC 6238) mandatory for all internal users; secret encrypted at rest; 10 single-use recovery codes hashed; enrollment forced at first login; recovery by Platform Owner after out-of-band identity check, revoking all sessions; Platform Owner recovery **[C]** D-50 (≥ 2 Platform Owners, offline recovery codes, audited procedure) |
| Owner 2FA **[C]** D-36 (R25) | Optional TOTP for Owners with the same implementation and 10 recovery codes; once enrolled, required at every Owner login; recovery by a Platform Owner after an out-of-band identity check, revoking all sessions **[R]** |
| Sessions | Random 256-bit token, SHA-256 stored; idle and absolute timeouts (admin 12 h absolute); revocation on password/2FA change |
| Cookies **[C]** | `__Host-` prefix, Secure, HttpOnly, host-only, separate per app |
| CSRF | Per-session CSRF token + exact Origin allow-list + custom header (SameSite not relied on) |
| Rate limiting **[C]** | In-process token buckets + DB login-failure counters; AWS WAF deferred during the pilot (D-24) |
| Uploads | §8 |
| Secrets **[C]** D-24b, D-87 | SSM Parameter Store `SecureString` (KMS-encrypted); never in the repository (CI `make secrets-scan` rejects private keys). Origin certificate and key: **[C]** D-24c Secrets Manager, readable only by the API task role, written only by the renewal function |
| IAM **[C]** D-81 | Separate ECS task roles for API and worker; instance metadata hop limit 1 so containers cannot use the instance role; API presigns only to `quarantine/`; worker writes renditions, published images and the menu fallback copy |
| Transport | HTTPS only, HSTS (`includeSubDomains` once all subdomains are HTTPS) |
| Headers | Strict CSP; `X-Content-Type-Options`; `Referrer-Policy`; `frame-ancestors 'none'` on dashboards |
| Logging | No passwords, tokens, cookies, links, request bodies |
| Audit | Append-only `audit_logs`; CloudTrail; RDS connection logs; break-glass procedure (doc 09) |
| AWS account **[C]** D-80 | One account; staging and production separated by VPC, IAM roles and tags (accepted risk, doc 10 §12); root account with hardware/app MFA, no root access keys; human access via IAM Identity Center with MFA |

## 11. AI integration (later stage)
Unchanged design: provider-agnostic `Extractor`/`Translator` interfaces, versioned prompts, raw outputs stored, nothing auto-applies or auto-publishes. Not part of the thin release (D-29). The provider is chosen by a bake-off on real menus (**[C]** D-25); until then the team drafts translations.

## 12. API conventions **[R]**
REST + JSON, contract-first OpenAPI 3.1 with generated TS client and Go types; RFC 9457 errors; `version`/`If-Match` optimistic concurrency; cursor pagination; idempotency keys on uploads and publish.

| Area | Example endpoints (thin release) |
|---|---|
| Auth | `POST /api/auth/login`, `POST /api/auth/totp/verify`, `POST /api/auth/logout`, `POST /api/auth/password-reset`, `POST /api/auth/invitations/{token}/accept` |
| Restaurant | `GET/PATCH /api/restaurants/{rid}` |
| Members | `GET/POST /api/restaurants/{rid}/members` |
| Catalog | `.../categories`, `.../items`, `PUT .../items/{id}/prices`, `PATCH .../items/{id}/availability`, `.../items/{id}/offers` (governed revisions, D-20) |
| Content | `POST .../items/{id}/revisions` (`action`: `save_draft` or `save_and_approve`), `POST .../review-requests`, `POST .../review-requests/{id}/decisions`, `POST /api/admin/.../external-approvals` |
| Branding | `POST .../branding/revisions` |
| Media/photos | `POST .../uploads`, `POST .../uploads/{id}/complete`, `/api/admin/.../photo-jobs`, `.../photo-tasks/{id}/versions` |
| Publishing (admin) | `GET /api/admin/restaurants/{rid}/publish-preview` (diff), `POST .../publications`, `POST .../publications/{id}/rollback` |
| Public | `GET /api/public/menus/{slug}` **[R]**, `GET /q/{code}` |
| Emergency purge (admin) | `POST /api/admin/restaurants/{rid}/cdn-invalidations` (targeted, audited; D-46) |
| Languages | `PUT .../language-approvers` (owner-selected languages, audited; D-51), translation CRUD and approvals |
| QR | `GET .../qr?format=png` or `?format=svg` |

## 13. Frontend architecture
Unchanged: Vite + React + TS apps; shared packages `api-client`, `menu-render` (templates used by the public menu and by dashboard previews), `ui`, `i18n`, `validation`, `config`. The restaurant dashboard offers "Save Changes & Approve" and "Save as Draft" on governed forms for owners; managers see "Submit for approval"; Staff see only availability and price screens (**[C]** D-41). Both dashboards ship English and Kannada UI strings through the `i18n` package, with a language switch per user (**[C]** D-28). The public menu has a manual language selector for English, Kannada, Hindi and Tamil (D-53), an offers section (D-20) and a footer "Powered by Menuly" mark (D-38); indexing follows the per-restaurant setting, and paused or unpublished menus send `noindex` (D-34).

## 14. Infrastructure
D-24, D-24a, D-24b, D-80 and the AWS operations decisions D-74–D-79 (all confirmed) are in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md), with the mandatory staged validation gates V1–V7 (V1 passed in R20; V2–V7 not completed). Environments: `local` (docker compose: Postgres, SeaweedFS as S3-compatible storage for local development and integration tests only, **[C]** D-88; Mailpit), `staging` (hostnames D-45; same AWS account, separate VPC and IAM, D-80; created on demand and destroyed when idle, D-24b as amended by D-92), `production`. Recovery: 14-day PITR, RPO ≤ 15 min, RTO ≤ 4 h (**[C]** D-27). Deployment: immutable ECR image digests, ECS service update to a digest-pinned task definition with migrations as a one-off ECS task, SSM Run Command only for operations and the readiness check, manual production approval, expand/contract migrations (**[C]** D-75, D-75a; ECS must cost no more than plain EC2; sequence and rollback **[R]** in `prep/origin-resilience-design.md` §3.3–3.4); brief dashboard outage accepted if measured ≤ 30 s (**[C]** D-82). Instance replacement is readiness-gated: the Elastic IP moves to a new instance only after `/health/ready` passes (**[C]** D-84; design **[R]**).

## 15. Observability and operations
See [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

## 16. Deliberately not built (and the trigger to revisit)

| Not built | Revisit when |
|---|---|
| Redis | Demonstrated need (D-60) |
| External queue | Postgres jobs insufficient |
| Search engine | Menus > ~1,000 items |
| Microservices | A module needs independent scaling or ownership |
| SSR server | Public menu misses the performance budget |
| Per-tenant database | A tenant requires contractual isolation |

## 17. Architecture decision records
**Status:** written (R25) in [`adr/`](adr/README.md). Each ADR records which parts are founder-confirmed and which are technical recommendations (**[R]**).

[ADR-001](adr/ADR-001-modular-monolith.md) modular monolith (API/worker modes) · [ADR-002](adr/ADR-002-tenant-isolation.md) tenant isolation · [ADR-003](adr/ADR-003-baselines-snapshots-fast-updates.md) baselines, public snapshots and fast updates · [ADR-004](adr/ADR-004-governed-content-approvals.md) governed content and approvals (incl. external) · [ADR-005](adr/ADR-005-postgres-job-queue.md) Postgres job queue · [ADR-006](adr/ADR-006-sessions-cookies-csrf.md) sessions, cookies and CSRF on a shared parent domain · [ADR-007](adr/ADR-007-capability-authorization.md) capability authorization · [ADR-008](adr/ADR-008-media-storage-image-release.md) media storage and publish-time image release · [ADR-009](adr/ADR-009-qr-redirect.md) QR redirect · [ADR-010](adr/ADR-010-infrastructure.md) infrastructure · [ADR-011](adr/ADR-011-openapi-contract-first.md) OpenAPI contract-first.
