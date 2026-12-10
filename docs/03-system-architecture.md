# 03 — System Architecture

**Status:** Draft for founder review. Items marked **[R]** are recommendations; **[D-xx]** are open decisions.

---

## 1. Principles (from handover §13.1, confirmed)

Multi-tenant from day one · shared database · design for later isolation of large tenants · tenant-aware data access plus RLS · fast mobile public menu · S3/CloudFront for images · three independently deployable frontends · backend modules separated by domain but one deployable · background processing only where needed · auditable changes · no Redis, queues or microservices without a concrete need.

## 2. System context

```mermaid
flowchart LR
  Customer((Customer<br/>mobile browser)) -->|QR / URL| CF_PUB[CloudFront<br/>*.menu-domain]
  Owner((Owner / Staff)) --> CF_APP[CloudFront<br/>app.domain]
  Team((Internal team)) --> CF_ADM[CloudFront<br/>admin.domain]

  CF_PUB -->|static app| S3_WEB[(S3: web bundles)]
  CF_PUB -->|/img/*| S3_PUB[(S3: public derivatives)]
  CF_PUB -->|/api/public/*  Host forwarded| ALB
  CF_APP -->|static| S3_WEB
  CF_APP -->|/api/*| ALB
  CF_ADM -->|static| S3_WEB
  CF_ADM -->|/api/*| ALB

  ALB --> API[Go API<br/>ECS Fargate]
  API --> PG[(RDS PostgreSQL)]
  WORKER[Go worker<br/>same image] --> PG
  API -->|presigned URLs| S3_PRIV[(S3: private<br/>originals, sources, evidence)]
  WORKER --> S3_PRIV
  WORKER --> S3_PUB
  WORKER -->|extraction / translation| LLM[[Vision LLM API]]
  API --> SES[[Amazon SES]]
  WORKER --> SES
```

## 3. Deployables

| Deployable | Tech | Hosting | Notes |
|---|---|---|---|
| `services/api` (mode `serve`) | Go | ECS Fargate behind ALB **[D-24]** | Stateless HTTP API; all three apps' APIs |
| `services/api` (mode `worker`) | Go, same image | ECS Fargate (separate service) | Background jobs (River on Postgres) |
| `apps/public-menu` | React + TS, Vite | S3 + CloudFront | Strict size budget; one template bundle per template, code-split |
| `apps/restaurant-dashboard` | React + TS, Vite | S3 + CloudFront | Mobile-first for price/availability screens |
| `apps/admin-dashboard` | React + TS, Vite | S3 + CloudFront | Desktop-first work queues |

The API and worker are one binary with two entry modes. This keeps the modular monolith while letting heavy jobs (image processing, LLM calls) scale and fail independently of request serving. **[R]**

## 4. Domains, hosts and routing **[R]**, final names **[D-01]**

| Host | Purpose | Routing |
|---|---|---|
| `{slug}.{menu-domain}` | Public menu | CloudFront wildcard distribution. `/*` → public-menu `index.html`; `/assets/*` → S3 (immutable); `/img/*` → public derivatives bucket; `/api/public/*` → ALB with `Host` in cache key and forwarded |
| `{menu-domain}/q/{code}` | Permanent QR entry **[D-03]** | API returns `302` to current `https://{slug}.{menu-domain}/?src=qr` |
| `app.{domain}` | Restaurant dashboard | `/api/*` → ALB (same origin: no CORS, host-only cookies) |
| `admin.{domain}` | Admin dashboard | Same pattern; optionally restricted by WAF/IP allow-list |

**Security recommendation:** use a **separate registrable domain** for public menus (e.g. `brandmenu.in` for menus vs `brand.com` for dashboards), so tenant subdomains can never share cookies or same-site context with dashboards. If one domain is used, cookies must be host-only and `SameSite=Lax/Strict`, and slugs `app`, `admin`, `api`, `www` etc. are reserved.

Wildcard TLS: ACM certificate `*.{menu-domain}` in `us-east-1` (required for CloudFront); Route 53 wildcard `ALIAS` to the distribution. Unknown subdomains reach the app and receive a "menu not found" response from the API.

## 5. Backend module structure (Go)

```text
services/api/
├── cmd/menuly/                # main: `serve`, `worker`, `migrate`, `seed`
├── openapi/                   # OpenAPI 3.1 contract (source of truth for HTTP)
├── migrations/                # goose SQL migrations
├── internal/
│   ├── platform/              # config, db pool, tx helper, logging, errors, ids, clock
│   ├── httpx/                 # router, middleware, problem+json, auth context
│   ├── identity/              # users, sessions, passwords, invitations, MFA
│   ├── tenancy/               # restaurants, memberships, roles, permission checks, slug rules
│   ├── catalog/               # menus, categories, items, live fields, revisions, featured sections
│   ├── importer/              # menu uploads, extraction runs, staged rows, apply
│   ├── content/               # review requests, approvals, decisions
│   ├── media/                 # assets, upload validation, derivatives, storage
│   ├── photography/           # jobs, photo tasks, photo versions
│   ├── translation/           # translation records, AI drafts, staleness
│   ├── publishing/            # snapshot builder, publications, preview
│   ├── publicmenu/            # host resolution, public snapshot read, QR redirect
│   ├── qr/                    # QR codes, image/PDF rendering
│   ├── analytics/             # event ingestion, rollups, reports
│   ├── billing/               # plans, subscriptions, service orders, payments
│   ├── notify/                # email templates and sending
│   ├── ai/                    # provider-agnostic LLM client, prompts (versioned)
│   └── audit/                 # audit writer and queries
└── test/                      # integration tests (testcontainers Postgres), isolation suite
```

Each module owns its tables and exposes a Go interface (service) to others. Rules **[R]**:
1. A module never queries another module's tables. Cross-module reads go through the owning service.
2. Dependency direction is enforced in CI (`depguard` or `go-arch-lint`).
3. Modules communicate synchronously in-process; asynchronous work is a job, not an event bus.
4. Each module has `service.go` (use cases, authorization checks), `store.go` (sqlc queries), `http.go` (handlers), `jobs.go` (if any).

Library choices **[R]**: `net/http` + `chi` (or stdlib routing), `pgx/v5`, `sqlc`, `goose`, `riverqueue/river`, `oapi-codegen` (server types), `slog`, `govips` (libvips, with libheif), `golang.org/x/crypto/argon2`, a maintained QR library, `testcontainers-go`.

## 6. Request pipeline and tenant isolation

```text
request
 → request ID, structured logging, panic recovery
 → rate limit (per IP/route; per user for auth endpoints)
 → session authentication (cookie → session row → user)
 → CSRF check for unsafe methods (Origin check + custom header)
 → route-level tenant resolution: /api/restaurants/{rid}/...
     · load membership(user, rid) or internal access(user, rid)
     · no access → 404
 → permission check (e.g. catalog.price.edit)
 → handler → service (re-checks invariants) → store
     · store functions require a `TenantScope` value (cannot be constructed from raw input)
     · transaction begins with SET LOCAL app.restaurant_id = rid
     · RLS enforces restaurant_id on every tenant table
 → audit write in same transaction
```

Isolation is defence in depth **[C]** intent, **[R]** design:

| Layer | Control |
|---|---|
| 1 | Authorization middleware: membership/role from DB, never from client-supplied IDs alone |
| 2 | Typed `TenantScope` required by every tenant store method |
| 3 | PostgreSQL RLS with `FORCE ROW LEVEL SECURITY`, keyed on `app.restaurant_id` |
| 4 | Composite foreign keys `(restaurant_id, id)` so a row cannot reference another tenant's row |
| 5 | Public API reads only `publications` (snapshots), resolved from the `Host` header |
| 6 | Automated isolation test suite: for every endpoint, user of restaurant A against IDs of restaurant B |

Database roles **[R]**:
- `app_tenant` — used for all tenant-scoped work; RLS enforced.
- `app_platform` — `BYPASSRLS`, used only by a small set of platform repositories (restaurant directory, job dispatch, analytics rollups, host resolution). Code review rule: new uses require justification.
- `app_migrator` — owns schema; used only by migrations.
- `app_readonly` — reporting/support queries.

## 7. Publishing and the public read path

```mermaid
sequenceDiagram
  participant O as Owner (dashboard)
  participant A as API
  participant DB as Postgres
  participant W as Worker
  participant CDN as CloudFront
  participant C as Customer
  O->>A: PATCH item price
  A->>DB: update live field + audit (tx)
  A->>DB: enqueue republish(restaurant) [debounced 5s]
  W->>DB: build snapshot (approved content + live fields)
  W->>DB: insert publication vN, set current_publication_id
  C->>CDN: GET /api/public/menu (Host: slug.menu-domain)
  CDN->>A: (cache miss / expired, s-maxage=30)
  A->>DB: SELECT snapshot WHERE restaurant = host(slug) AND current
  A-->>CDN: JSON + ETag
  CDN-->>C: JSON
```

- **Snapshot builder** reads approved revisions, approved non-stale translations, approved photo versions' derivative URLs, live fields, featured sections, branding and template config, then writes one JSON document validated against a versioned schema. Field allow-list lives in one file with tests.
- **Caching** **[R]**: `Cache-Control: public, max-age=0, s-maxage=30, stale-while-revalidate=60` on the snapshot endpoint; `ETag` for revalidation. This gives ≤ ~60 s propagation without CloudFront invalidations (invalidations are path-based and cannot target one host cleanly when Host is in the cache key). Images and JS use content-hashed immutable URLs (`max-age=31536000, immutable`).
- **Preview**: authenticated dashboard endpoint builds a snapshot in memory in draft mode (including selected drafts) and the dashboard renders it with the same `menu-render` package. Draft snapshots are never stored as publications and never cached by CloudFront.
- **Rendering approach** **[R]**, decision **[D-32]**: the public menu is a static SPA shell from CloudFront that fetches one snapshot. The shell inlines a tiny loading skeleton and preloads the snapshot request. If measured LCP misses the budget, the fallback plan is pre-rendering HTML per publication and locale in the worker and storing it in S3 (no Node server required at runtime).

## 8. Media pipeline

```mermaid
flowchart LR
  U[Uploader] -->|1. request upload| API
  API -->|2. presigned POST<br/>size-limited, key in quarantine/| U
  U -->|3. upload| Q[(S3 private: quarantine/)]
  U -->|4. confirm upload| API
  API -->|5. enqueue validate| W[Worker]
  W -->|6. sniff, decode, pixel limit,<br/>strip metadata, hash| Q
  W -->|7a. valid: move| O[(S3 private: originals/)]
  W -->|7b. invalid: delete, mark rejected| Q
  W -->|8. on approval: derivatives<br/>WebP+JPEG, widths 320/640/1280| P[(S3 public: img/)]
```

- Buckets: `{env}-menuly-private` (block all public access, SSE-S3 or SSE-KMS, versioning on, lifecycle: delete `quarantine/` after 1 day) and `{env}-menuly-public` (only reachable via CloudFront OAC).
- Keys: `originals/{restaurant_id}/{asset_id}`, `img/{restaurant_id}/{asset_id}/{width}.{fmt}` — derivative keys are new for each approved version, so caching is immutable and no invalidation is needed.
- Accepted input: JPEG, PNG, WebP, HEIC/HEIF (photos); PDF (menu sources). No SVG in Phase 1. Limits **[R]**: 25 MB per file, 50 megapixels decode limit, 20 PDF pages.
- Derivatives generated with libvips (via `govips`); AVIF optional **[D-30]**.
- Edited masters are uploaded by the team as full-resolution files (private); only derivatives are public.

## 9. Background jobs

Postgres-backed queue (River) **[R]**: transactional enqueue (job is created in the same transaction as the change that needs it), retries with backoff, unique jobs (debounced republish), periodic jobs, no extra infrastructure.

| Job | Trigger |
|---|---|
| `media.validate` | Upload confirmed |
| `media.derivatives` | Photo version approved; logo/cover changed |
| `import.extract` | Import submitted |
| `translation.draft` | English revision approved / translation requested |
| `publishing.republish` | Live-field change, approval, branding change (unique per restaurant, 5 s debounce) |
| `analytics.rollup` | Hourly and nightly (IST) |
| `analytics.purge` | Nightly retention purge |
| `billing.trial_check` | Daily (IST): reminders, expiry |
| `notify.email` | Any notification |
| `audit.archive` (later) | Monthly |

Failed jobs are listed in the admin dashboard with retry/discard actions.

## 10. Security design

| Area | Design |
|---|---|
| Passwords | Argon2id, per-user salt; minimum length 10, breached-password check optional later |
| Sessions | Random 256-bit token, stored as SHA-256 hash; idle timeout (e.g. 7 days restaurant, 12 h admin) and absolute timeout; revocation on password change |
| Cookies | `__Host-` prefix, `Secure`, `HttpOnly`, `SameSite=Lax`, host-only |
| CSRF | Same-origin API + `Origin` header check + required custom header on unsafe methods |
| MFA | TOTP for internal accounts **[D-09]** |
| Rate limiting | CloudFront/WAF rate rules on public and auth endpoints **[R]**; in-process token buckets per instance; login failure counters in DB |
| Uploads | See §8 |
| Secrets | AWS Secrets Manager / SSM; injected as env at task start; never in repo |
| IAM | Separate task roles for API and worker; API can only presign to `quarantine/`; worker can read/write private and write public |
| Transport | HTTPS only, HSTS, TLS 1.2+ at CloudFront and ALB |
| Headers | CSP (strict on dashboards and public menu), `X-Content-Type-Options`, `Referrer-Policy`, `frame-ancestors 'none'` on dashboards |
| Logging | No passwords, tokens, full cookies or reset links in logs; IPs only in security logs with short retention |
| Admin | Admin host behind WAF; optional IP allow-list during pilot |
| Audit | Append-only table; app role has no UPDATE/DELETE grants on it |

## 11. AI integration

- `internal/ai` exposes `Extractor` and `Translator` interfaces; one provider implementation chosen in D-25. Requirements on the provider: image and PDF input, JSON-schema-constrained output, data-processing terms acceptable for business documents, and reachable from `ap-south-1`.
- Prompts are versioned files in the repo; each run stores provider, model id, prompt version, inputs (asset ids), raw output, parsed output, latency and token usage.
- Extraction output schema keeps verbatim source strings (e.g. `price_raw: "140/240"`) next to parsed values, plus per-field `uncertain` flags.
- Translation prompts include a glossary (dish-name transliteration policy, D-18) and never translate platform vocabulary codes.
- Timeouts and retry limits; a failed AI job leaves the draft area untouched and shows an error to the team.
- Cost guardrails: per-restaurant and daily caps configurable by admin.

## 12. API design conventions **[R]**

- REST + JSON, contract-first in `services/api/openapi/*.yaml`. Generated TypeScript client (`openapi-typescript` + small fetch wrapper) in `packages/api-client`; generated Go types/interfaces via `oapi-codegen`.
- Paths: `/api/auth/*`, `/api/me`, `/api/restaurants/{rid}/...` (restaurant dashboard), `/api/admin/...` (internal), `/api/public/...` (public menu), `/q/{code}`.
- Errors: RFC 9457 `application/problem+json` with stable `type` codes and field errors.
- Concurrency: resources carry `version`; updates send `If-Match` (or `version` in body); mismatch → `409`.
- Pagination: cursor-based for lists that grow (audit, events, imports).
- Idempotency: upload confirmation and import apply accept an `Idempotency-Key`.
- Public analytics ingestion: `POST /api/public/events` accepting batched events via `navigator.sendBeacon`, rate-limited, always `204`.

Initial API area map (detailed contract is a Stage 0 deliverable after decisions close):

| Area | Example endpoints |
|---|---|
| Auth | `POST /api/auth/login`, `POST /api/auth/logout`, `POST /api/auth/password-reset`, `POST /api/auth/invitations/{token}/accept` |
| Restaurant | `GET/PATCH /api/restaurants/{rid}`, `GET/PATCH /api/restaurants/{rid}/branding` |
| Members | `GET/POST /api/restaurants/{rid}/members`, `PATCH/DELETE .../members/{mid}` |
| Catalog | `GET/POST .../categories`, `GET/POST .../items`, `PATCH .../items/{id}/live`, `POST .../items/{id}/revisions` |
| Import | `POST .../imports`, `GET .../imports/{id}/rows`, `PATCH .../rows/{rowId}`, `POST .../imports/{id}/apply` |
| Media | `POST .../uploads` (presign), `POST .../uploads/{id}/complete` |
| Photography | `POST /api/admin/restaurants/{rid}/photo-jobs`, `POST .../photo-tasks/{id}/versions` |
| Content | `POST .../review-requests`, `POST .../review-requests/{id}/decisions` |
| Translation | `POST .../translations/generate`, `PATCH .../translations/{id}` |
| Publishing | `POST .../publications`, `GET .../publications`, `POST .../preview` |
| Public | `GET /api/public/menu`, `POST /api/public/events`, `GET /q/{code}` |
| QR | `GET .../qr?format=png|svg|pdf` |
| Analytics | `GET .../analytics/summary?range=...` |
| Billing | `GET .../subscription`, admin: `POST /api/admin/.../service-orders`, `.../payments` |
| Admin | `/api/admin/restaurants`, `/api/admin/queues/*`, `/api/admin/jobs/*`, `/api/admin/audit` |

## 13. Frontend architecture

```text
apps/
  public-menu/            # Vite + React (or Preact compat if budget requires) — tiny
  restaurant-dashboard/   # Vite + React + TanStack Query + React Router
  admin-dashboard/        # same stack
packages/
  api-client/             # generated types + fetch client
  menu-render/            # templates + snapshot types; used by public-menu AND dashboard previews
  ui/                     # dashboard component library (accessible primitives)
  i18n/                   # UI strings for public menu in en/kn/hi/ta; platform vocabulary labels
  validation/             # shared client-side validation (mirrors OpenAPI constraints)
  config/                 # tsconfig, eslint, prettier presets
```

- `menu-render` guarantees "what you preview is what you publish": the same template components render the public menu and the dashboard preview.
- Public menu: no UI framework heavy dependencies; CSS per template; images with `srcset`/`sizes`; fonts loaded per active script; language choice in `localStorage`.
- Dashboards: TanStack Query for server state; forms with schema validation; optimistic UI only for live toggles (availability).

## 14. Infrastructure **[R]**, final choice **[D-24]**

| Component | Pilot configuration |
|---|---|
| Compute | ECS Fargate: `api` service (2 tasks across AZs), `worker` service (1 task) |
| Load balancer | ALB, HTTPS only, accepts traffic only from CloudFront (prefix list + secret header) |
| Database | RDS PostgreSQL (current major), automated backups + PITR; single-AZ for pilot, Multi-AZ before scale **[D-27]** |
| Storage | S3 private + public buckets, versioning on private |
| CDN | CloudFront: public-menu distribution (wildcard), app distribution, admin distribution |
| DNS/TLS | Route 53, ACM (`us-east-1` for CloudFront, `ap-south-1` for ALB) |
| Email | Amazon SES (`ap-south-1`), DKIM/SPF/DMARC |
| Secrets | Secrets Manager / SSM Parameter Store |
| Registry | ECR |
| WAF | AWS WAF on CloudFront: managed common rules + rate-based rules |
| Logs/metrics | CloudWatch Logs + metrics; error tracking vendor **[D-26]** |
| IaC | Terraform/OpenTofu **[R]** |
| CI/CD | GitHub Actions with OIDC to AWS (no long-lived keys) **[R]** |

Environments: `local` (docker compose: Postgres, MinIO, Mailpit), `staging` (same as prod, smaller), `production`. Deploy: build once, promote the same image/bundle from staging to production; migrations run as a one-off task before rollout; migrations must be backward-compatible with the previous app version (expand/contract).

Alternatives considered for compute: EC2 + Docker Compose (cheapest, more ops work, single point of failure); Lightsail containers (simple, limited networking/IAM). ECS Fargate is recommended as the best balance of low ops and production-grade isolation.

## 15. Observability and operations

Pilot-specific detail (event catalogue, alerts, dashboards, retention) is in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

- `slog` JSON logs with `request_id`, `restaurant_id`, `user_id`, `route`, `status`, `duration`.
- Metrics: request rate/latency/error by route; job queue depth, failures; publication latency (change → live); snapshot size.
- Uptime checks: a synthetic restaurant's public menu and `/healthz`.
- Runbooks (Stage 6): restore from backup, roll back a deploy, roll back a publication, rotate secrets, handle a compromised account, take a menu offline.

## 16. Deliberately not built in Phase 1 (and the trigger to revisit)

| Not built | Revisit when |
|---|---|
| Redis | DB CPU from sessions/rate-limit lookups is material, or multi-instance rate limits need shared state beyond WAF |
| SQS / external queue | Job throughput or isolation exceeds what Postgres jobs handle comfortably |
| Search engine | Menus exceed ~1,000 items or cross-restaurant search is needed |
| Microservices | A module needs independent scaling or a separate team owns it |
| SSR server | Public menu misses the performance budget with SPA + pre-render fallback |
| Per-tenant database | A large tenant requires contractual isolation |

## 17. Proposed Architecture Decision Records (ADRs) for Stage 0

1. ADR-001 Modular monolith with API/worker modes.
2. ADR-002 Tenant isolation: scope types + RLS + composite FKs.
3. ADR-003 Publication snapshots as the only public data source.
4. ADR-004 Live fields vs governed content and revision model.
5. ADR-005 Postgres-backed job queue (River).
6. ADR-006 Server-side sessions over JWT.
7. ADR-007 Public menu rendering (SPA + snapshot, pre-render fallback).
8. ADR-008 Media storage, derivatives and upload validation.
9. ADR-009 QR URL strategy (after D-03).
10. ADR-010 Analytics identifiers and retention (after D-23).
11. ADR-011 Contract-first OpenAPI with generated clients.
