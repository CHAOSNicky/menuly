# 03 — System Architecture

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision).
**Built and planned:** one Save, the onboarding approval, changes on request and role switches are built. Publishing, the public menu and the phase 2 features are described as designed; each task updates this document with its code (doc 06 §1.1).

---

## 1. Principles

**[C]** Go modular monolith (D-57) · React + TypeScript, PostgreSQL, S3 (D-58; CloudFront not used in phase 1, D-95) · AWS `ap-south-1` (D-59) · Redis only on demonstrated need (D-60) · monorepo (D-61) · multi-tenant from day one with a shared database · tenant-aware data access plus RLS · fast mobile public menu · three independently deployable frontends · background processing only where needed · auditable changes.

**Infrastructure (D-95):** production only, no staging. One EC2 `t4g.small` (single AZ, Elastic IP, no load balancer, no CDN) runs **Caddy** (Let's Encrypt HTTPS, static files, reverse proxy), the Go API and worker as systemd services, and **PostgreSQL 17** on its local Unix socket; one private S3 bucket; SSM Parameter Store for secrets; OpenTofu and GitHub Actions with OIDC. Downtime for deploys and recovery is accepted. Cost verification and technical validation are mandatory gates: V1 passed; V2–V7 **not completed** (V2–V6 in a pre-launch rehearsal); see [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md). This document describes the application architecture; it does not authorize provisioning.

## 2. System context

```mermaid
flowchart LR
  Customer((Customer<br/>mobile browser)) -->|scan| APEX[Caddy<br/>menuly.co.in]
  APEX -->|/q/code 302| PUB[Caddy<br/>*.menuly.co.in]
  Customer --> PUB
  Owner((Owner / Manager / Staff)) --> APP[Caddy<br/>app.menuly.co.in]
  Team((Internal team)) --> ADM[Caddy<br/>admin.menuly.co.in]

  PUB -->|static app| WEB[(Instance disk:<br/>web bundles)]
  PUB -->|/media/*| MED[(Instance disk:<br/>published renditions)]
  PUB -->|/api/public/*| API
  APEX -->|/q/*| API
  APEX -->|/*| WEB
  APP -->|static| WEB
  APP -->|/api/*| API
  ADM -->|static| WEB
  ADM -->|/api/*| API

  API[Go API<br/>EC2, D-95] --> PG[(PostgreSQL<br/>same instance, D-95)]
  WORKER[Go worker<br/>same binary] --> PG
  API -->|presigned uploads| S3V[(S3: private<br/>originals, renditions, evidence)]
  WORKER --> S3V
  WORKER -->|write at publish| MED
  WORKER -->|copy at publish| S3V
  API --> SES[[Amazon SES]]
  WORKER --> SES
```

All boxes labelled Caddy are one Caddy process on the same EC2 instance (D-95).

## 3. Deployables

| Deployable | Tech | Hosting | Notes |
|---|---|---|---|
| `services/api` mode `serve` | Go | systemd service `menuly-api` on the EC2 `t4g.small` instance, `127.0.0.1:8080` (D-95; V1 passed, V2–V7 not completed) | Stateless HTTP API for all apps; `/health/live` and `/health/ready` (**[C]** D-84) |
| `services/api` mode `worker` | Go, same binary | systemd service `menuly-worker` on the same instance, separate Unix user, memory-capped, low CPU priority (D-95; V3 benchmark not completed) | Background jobs on a Postgres-backed queue |
| `apps/public-menu` | React + TS, Vite | Files on the instance, served by Caddy | Strict size budget; SPA with pre-rendered fallback page (**[C]** D-32) |
| `apps/restaurant-dashboard` | React + TS, Vite | Files on the instance, served by Caddy | Mobile-first for price/availability and approvals; UI in English, Kannada, Hindi and Tamil (**[C]** D-139) |
| `apps/admin-dashboard` | React + TS, Vite | Files on the instance, served by Caddy | Work queues, publishing, dish photos; UI in English, Kannada, Hindi and Tamil (**[C]** D-139) |
| Main website | Static placeholder page | Files on the instance, served by Caddy | **[C]** D-54 |
| Static error pages (`static/error-pages/`) | Self-contained HTML, no scripts; each page says its message in English, Kannada, Hindi and Tamil (D-139) | Served by Caddy when the API does not answer (502/503/504) | **[C]** D-85 (English wording confirmed; a native speaker checks the other languages before launch) |

The API and worker are one binary with two modes. Every deploy ships one release package (`menuly-<sha>.tar.zst`: the binary, the web apps, the error pages, Caddy and the instance files) through S3 (doc 10 §4.1). There is no public-menu fallback copy: while the instance is down the menu is unavailable (D-95).

## 4. Domains, hosts, routing and cookie boundaries **[C]** D-01, D-03

| Host | Purpose | Caddy routing (`infra/instance/Caddyfile`) |
|---|---|---|
| `menuly.co.in` | Main website and permanent QR links | `/q/*` → API (no caching); `/*` → static site |
| `app.menuly.co.in` | Restaurant dashboard | `/api/*` → API; `/*` → dashboard bundle |
| `admin.menuly.co.in` | Internal dashboard | `/api/*` → API; `/*` → admin bundle; AWS WAF deferred (D-95) |
| `{slug}.menuly.co.in` | Public menus, and the page behind a table's QR code (`/t/{code}`) | `/api/public/*` → API; `/media/*` → published renditions on the instance disk; `/*` → public-menu bundle after a host check by the API (retired slugs get a `301`, D-02) |

There are no staging hostnames; `staging` stays a reserved slug. On every host, a `502`, `503` or `504` from the API is replaced by the matching static error page (D-85).

TLS **[R]** (D-95): Caddy obtains Let's Encrypt certificates by the HTTP challenge for `menuly.co.in`, `app.menuly.co.in` and `admin.menuly.co.in`, and **on demand** for each `{slug}.menuly.co.in` on its first visit, only after the API's internal endpoint `/internal/tls/allowed` confirms the slug exists (current or retired). Keys stay on the instance, readable only by the Caddy user (D-87). A CAA record limits issuance to Let's Encrypt and forbids wildcard certificates. Route 53 hosts the zone; `A` records for the apex, `app`, `admin` and `*` point at the Elastic IP. Caddy forwards the original `Host` header to the API; the API listens only on `127.0.0.1`, so no other path can reach it. `/internal/*` is never proxied from outside.

**Same-domain security model.** Public menus and dashboards share the registrable domain `menuly.co.in`, so they are "same-site" in browser terms. Mitigations **[R]** (implementing D-01):
1. Session cookies use the `__Host-` prefix (`__Host-menuly_app`, `__Host-menuly_admin`): `Secure`, `HttpOnly`, `Path=/`, **no `Domain` attribute**, so they are host-only and cannot be set or overwritten by any other subdomain.
2. `SameSite` is not relied on for CSRF protection, because restaurant subdomains are same-site. Every state-changing request needs an exact `Origin` match (`https://app.menuly.co.in` or `https://admin.menuly.co.in`) **and** a custom request header.
3. Admin and restaurant sessions are separate tables/scopes; an admin session is never valid on `app.` and vice versa.
3a. `SameSite` values are set deliberately; recommendation (not approved): `Strict` for the admin session, `Lax` for the restaurant session (Owners and Managers arrive from email links), never `None`.
3b. A request carrying duplicate session-cookie names is treated as unauthenticated; the server reads only the exact `__Host-` names, so cookies tossed from a restaurant subdomain (`Domain=.menuly.co.in` or narrower `Path`) cannot shadow the session.
3c. Strict CORS: dashboards call the API same-origin, so no `Access-Control-Allow-*` headers are sent by default; any exception is an exact-origin allowlist entry, never a wildcard or a reflected `Origin`.
3d. Host validation per route group (`admin.` → `/api/admin/*` and its `/api/auth/*`; `app.` → `/api/restaurants/*` and its `/api/auth/*`; `{slug}.` → `/api/public/*`; apex → `/q/*`), applied to the `Host` header that Caddy forwards (never `X-Forwarded-Host`). `httpx.GroupOf` lower-cases the host and strips a port and one trailing dot; nested labels, invalid slugs, IP addresses other than loopback and other domains belong to no group. Each group has its own route table (`authz.Routes`), and a path of another group, or a host in no group, is a `404` like an unknown path. The API listens only on `127.0.0.1`, so it receives traffic only through Caddy; the client IP is the single `X-Forwarded-For` value when the peer is loopback, otherwise the peer address.
4. Public menus never run restaurant-supplied HTML or scripts; all tenant text is escaped; strict CSP on every host.
5. Slugs are checked against a reserved-word list **[C]** D-02 (`staging` reserved). Proposed list **[R]**: `www`, `app`, `admin`, `api`, `q`, `static`, `assets`, `cdn`, `img`, `mail`, `email`, `smtp`, `status`, `help`, `support`, `docs`, `blog`, `staging`, `stage`, `dev`, `test`, `demo`, `beta`, `auth`, `login`, `account`, `billing`, `pay`, `menuly`, `security`, `legal`, `privacy`.

## 5. Backend module structure (Go)

```text
services/api/
├── cmd/menuly/                # main: serve, worker, migrate, db roles, event, healthcheck, seed (e2e), admin (invite-platform-owner, break-glass totp-reset); later report
├── cmd/rlscheck/              # RLS-coverage check run in CI
├── openapi/                   # OpenAPI 3.1 contract
├── migrations/                # goose SQL migrations
├── internal/
│   ├── platform/              # config, db (roles, pools, tx), dbtest, logging (slog JSON to journald), apperr, ids, buildinfo
│   ├── httpx/                 # router, middleware, problem+json, openapitest, host groups (GroupOf, Origin), client IP
│   ├── httpserver/            # the HTTP server, its timeouts and the route table (APIRoutes), mounted per host group
│   ├── health/                # liveness and readiness
│   ├── jobs/                  # River setup, worker loop, job failure events
│   ├── dbcheck/               # RLS-coverage rules
│   ├── authz/                 # capability registry, role→capability mapping, route rules (Routes), access middleware (session, second factor, CSRF, tenant, capability; Principal)
│   ├── identity/              # users, sessions, passwords, invitations, TOTP, recovery codes
│   ├── tenancy/               # restaurants, memberships, internal access, slugs
│   ├── catalog/               # menus, categories, items, price entries, fast-update fields
│   ├── content/               # revisions, the onboarding approval and other review requests, approvals, diet and allergen confirmation
│   ├── teamchange/            # may the team save now (the gate), change requests, the changes told to the Owner (D-143, D-144)
│   ├── branding/              # branding revisions and templates
│   ├── media/                 # assets, upload validation, derivatives, storage
│   ├── photos/                # the Photos page's Save and the private picture links (versions live in content/)
│   ├── publishing/            # baselines, public snapshots, fast update, rollback, preview
│   ├── publicmenu/            # host resolution, public snapshot read
│   ├── qr/                    # codes, redirect, PNG/SVG rendering
│   ├── billing/               # trial and subscription standing, Menuly's pause, leaving Menuly (D-04, D-31, D-198)
│   ├── notify/                # email
│   ├── audit/                 # event registry, audit writer
│   ├── opsjobs/               # probes, reconciliation, traffic rollup, reports
│   ├── media/                 # uploads, their check and the pictures of menu pages
│   ├── menuimport/            # AI menu reader; menuimport/sarvam is the provider
│   ├── ordering/              # tables, visits, phones and their PIN, orders, waiter calls, live screens (D-121 to D-126, D-170, D-171, D-187)
│   ├── translation/           # the menu's languages, translations and their approval, outdated marking, publishable (current) translations, vocabulary labels (thin release, D-53)
│   └── analytics/             # (later) customer-side analytics
└── (tests)                    # integration, isolation and permission tests live in each package, on internal/platform/dbtest
```

Rules **[R]**: a module never queries another module's tables; dependency direction enforced in CI; in-process calls only; async work is a job. Named exceptions **[R]**: `content` sets a catalog item's approved-revision and approved-photo pointers (`menu_items.approved_revision_id`, `approved_photo_version_id`) in the transaction that records the approval, locks the items whose photos it changes, and reads the item's price entries to check an offer against them; the `notify` workers read memberships, users, role capabilities and internal assignments, through `app_platform`, to choose who receives an email; `translation` reads approved revisions, category names and custom price labels as its English source, and inserts the `approvals` row of a translation in the transaction that approves it. `ordering` reads the restaurant, menu, approved revision, translation and vocabulary tables to price an order. `content` calls `translation` to decide the translations of a review request and to mark translations outdated when new English is approved; `translation` never imports `content`. `photos` reads which file a photo version shows (`photo_versions`) to sign its picture link. `catalog` calls `translation` when a category is renamed or archived; `content` and `notify` join `translations` to find, lock, set aside and announce the translation targets of review requests; `translation` locks the restaurant, menu, category and item rows its lock order needs; `billing` reads and writes the standing columns of `restaurants` (`status`, `dashboard_access` and its reason, Menuly's pause, leaving), which it alone writes after the first publication; `publishing` calls `billing.Start` in the render that makes the first public menu, and `identity` ends the sessions of a closed restaurant.

Libraries **[R]**: `net/http` + `chi`, `pgx/v5`, `sqlc`, `goose`, `riverqueue/river`, `kin-openapi` (tests only), `slog`, `github.com/gen2brain/webp` (libwebp translated to Go, no C code) and `golang.org/x/image/draw` (the small pictures of dish photos), `go-pdfium` on `wazero` and `golang.org/x/image` (menu pages), the AWS SDK for S3, `golang.org/x/crypto/argon2`, TOTP implemented to RFC 6238 in `identity` without a library, `github.com/boombuler/barcode` for the enrolment QR code (rendered as SVG in `internal/platform/qrsvg`). Go integration tests use the local stack or the CI service database named by `MENULY_TEST_DATABASE_URL`, with one fresh database per test (`internal/platform/dbtest`).

## 6. Request pipeline, authorization and tenant isolation

```text
request
 → request ID, structured log context, panic recovery
 → rate limit (per IP/route; per account on auth endpoints)
 → session authentication (host-specific cookie → session → user)
 → internal users: require completed TOTP for the session
 → restaurant users with an enrolled TOTP factor: require completed TOTP for the session (D-36)
 → CSRF: exact Origin match + custom header on unsafe methods
 → tenant resolution: /api/restaurants/{rid}/...
     · restaurant user: active membership(user, rid), and the restaurant's dashboard access not closed
       (recovery period ended or churned → paused notice only, D-04, D-31)
     · restaurant user, dashboard access read-only: unsafe methods answer 403 `restaurant_read_only`
       (every restaurant role is read-only, D-04), after the 404 check and before the capability check;
       routes that only finish what is open are excepted (§6.4)
     · internal user: internal access policy (currently "all restaurants"; "assigned only" supported)
     · no access → 404
 → capability check, e.g. catalog.price.update, content.approve, publishing.publish
 → handler → service (invariants, state machines) → store
     · stores require a db.Scope value (restaurant, user, internal access mode)
     · SET LOCAL app.restaurant_id, app.user_id and app.internal_access (each when set) inside the transaction; RLS enforces it
 → domain event written in the same transaction (doc 09)
```

### 6.1 Capability-based authorization **[C]** D-07, D-08
- Capabilities are constants in a code registry (`catalog.price.update`, `catalog.availability.update`, `content.draft.edit`, `content.approve`, `translation.languages.select`, `branding.draft.edit`, `restaurants.photos.upload`, `publishing.publish`, `publishing.rollback`, `members.manage`, …).
- Roles are rows in `roles` with `role_capabilities`; the predefined Owner/Manager/Staff and internal roles are seeded data. Handlers check capabilities, never role names. Custom roles later = new rows, no code change. A restaurant's role switches (D-115) take capabilities away from its Managers or Staff; a member's capabilities are read only through the view `member_capabilities`, which applies them, so a turned-off switch holds from the next request.
- Internal access policy is a platform setting (`all_restaurants` now). The `assigned_restaurants` mode uses `internal_restaurant_assignments`, enforced in the same middleware for every endpoint.
- Capability sets per role: **[C]** D-41 (Owner and Manager hold the same full restaurant access, except that only the Owner sets the role switches; Staff update availability and prices), D-115 (the seven switches, which can take a capability from Managers or Staff) and D-41a (four internal roles: Platform Owner, Menuly Admin, Photographer, Support); see `04-domain-model.md` §6.

### 6.2 Isolation layers
| Layer | Control |
|---|---|
| 1 | Access middleware from DB state, never from client-supplied IDs |
| 2 | Typed `db.Scope` required by tenant stores |
| 3 | PostgreSQL RLS (`FORCE ROW LEVEL SECURITY`) keyed on `app.restaurant_id` |
| 4 | Composite foreign keys `(restaurant_id, id)` |
| 5 | The public menu path reads only the current public snapshot, QR codes and slug history, through the separate `app_public` role (RLS applies, no BYPASSRLS). The restaurant is resolved from the slug in the path, which must match the viewer host (§7.3) |
| 5a | A guest at a table: the restaurant comes from the host, the phone from a random key it keeps, the table from its QR code. The API then opens a restaurant transaction and switches to `app_diner` (`SET LOCAL ROLE`), which reaches only that restaurant's ordering tables and menu (§6.3) |
| 6 | Automated isolation and permission suites over every endpoint |

DB roles **[R]**: `app_tenant` (RLS), `app_public` (public read path only: column-restricted `SELECT` plus RLS policies that expose only current snapshots, non-revoked QR codes and slug history; no BYPASSRLS), `app_diner` (no login; the API switches to it for a guest at a table; RLS applies, column-restricted grants), `app_platform` (BYPASSRLS; only the worker and the `menuly admin` commands use it, never the API, which reads across restaurants only through RLS policies keyed on `app.user_id`: `self_read`, `member_read`, `internal_read`; later admin queues add their own `internal_read`-style policies), `app_migrator`, `app_readonly`.

### 6.3 Guests at a table and the live screens

- **The public menu** is read by anyone on the restaurant's host (rule `PublicMenu`: `GET` only, the slug of the path equal to the host's, through `app_public` only). **Guests** who order have no account and no cookie. Their routes under `/api/public/` check the host and the request's `Origin`, take the phone's key from the `Authorization: Bearer` header (the web server does not log it) and limit orders, calls and answers to 60 a minute per internet address (D-187).
- **The PIN** is never stored: it is worked out on the server from a secret, the phone's ID and a counter, so the same phone sees the same PIN after a reload.
- **Live screens ask again** every 3 seconds with the last change number they saw, and the server answers only what changed since (`order_feed`). A lost connection needs no special case. A guest's page asks the same way for its own state.
- **The server decides time limits** (5 and 15 minutes, 30 seconds, 1 minute) on every request. The worker's cleanup only tidies up, so a late job never lets an order through.

### 6.4 Restaurant standing: pausing and read-only **[C]** D-04, D-31, D-198

- **One rule** (`billing.Work`, doc 05 §3.10) turns the stored facts into the restaurant's status and dashboard access. A menu is paused when Menuly paused it or when the trial or subscription ended. `billing.Settle` is the only code that writes the two after the first publication; it holds the restaurant row (`FOR NO KEY UPDATE`, so table orders go on), so two changes at once keep both facts. It comes before the publish lock in the lock order.
- **Who writes.** The worker (`app_platform`) writes the columns itself. The API (`app_tenant`) may not update `status`, `dashboard_access` or `subscriptions`: the team's actions go through the `SECURITY DEFINER` function `set_restaurant_standing`, which checks that the transaction's restaurant is the one written and its user an active Platform Owner or Menuly Admin.
- **A read-only restaurant** keeps the routes that finish what is open (`Rule.WhileReadOnly`): confirm, serve and undo, cancel a dish, kitchen mark and seen, close a table, answer a waiter call. Nothing new starts: no order by hand, no table opened, no guest's order. A guest's phone is refused at any paused restaurant, also one paused by Menuly, whose dashboard stays open.
- **Closed access** ends, in the same transaction, the restaurant sessions of members who belong to no other open restaurant.

## 7. Approval, publishing and fast updates **[C]** D-62, D-63, D-116, D-143, D-144

### 7.1 Concepts
- **Approved revision** (doc 04 §5.1)**:** governed content that an Owner or Manager saved or approved, or that the team saved on the restaurant's request (D-116, D-143, D-144). Before the first publication (§7.2) nothing is public. On a live menu the change that approves something writes the next baseline in its own transaction, and diners see it within about a minute.
- **The team's changes** pass one gate, checked in the transaction of the change: free while the restaurant is in onboarding, refused while its approval waits, and after onboarding allowed only with a recorded change request, which the Owner is told about. Hiding needs none (D-144).
- **Published baseline** (`publications`): created by the first publication (an Owner's or Manager's Publish or onboarding approval), by a published menu upload, and by each Save on a live menu; the team's Save after onboarding needs a change request (D-116, D-143, D-144). It freezes, for every item, which approved revision, photo version and branding revision are published, plus basic fields (D-44). It is internal (never served directly) and immutable.
- **Public snapshot** (`public_snapshots`): the JSON document customers receive. Always rendered from exactly one baseline plus the current fast-update fields, by the worker alone (`publishing.render`, §9). Immutable and versioned. `public_menus` points to the live one.

### 7.2 Flows

```mermaid
sequenceDiagram
  participant O as Owner or Manager
  participant T as Menuly team
  participant A as API/Worker
  participant DB as Postgres
  participant C as Customer (via Caddy)
  T->>A: Send the prepared menu (onboarding)
  O->>A: Approve the menu
  A->>DB: approval, first baseline B1, snapshot S1; the trial starts
  O->>A: Save (description v3) on the live menu
  A->>DB: revision v3 approved, baseline B2 = B1 + v3, snapshot S2 = B2 + live fields
  T->>A: Save on request, with proof (who asked, how, when, screenshot or note)
  A->>DB: change request, new baseline B3 and snapshot S3; the Owner is told
  O->>A: Price Half 140 → 150 (fast update)
  A->>DB: update price entries + enqueue render
  A->>DB: render S4 = B3 + live fields (no drafts)
  C->>A: GET /api/public/menus/{slug} → S4
```

- **Fast update** (price, sold out, hidden, tax, address) writes no baseline and only asks for a render from the **current baseline**. Items absent from the baseline are ignored; their price/availability is stored and appears when the item goes live. It never reads `approved` revisions that are not in the baseline. This is the guarantee behind D-63. A price that falls to or below an offer is saved, so that it can be corrected during service: the answer names the dish in `offers_off`, and the offer is not shown until the price rises. The same answer names a dish whose offer is on a price that is gone (removed, or price on request).
- **Every change of a live menu** goes through `livemenu`, as the last step of its own transaction: it writes a new baseline when something approved changed (a Save, the order or names of dishes and categories, branding, photos, translations, the languages) and enqueues the render. A diet confirmation changes nothing of the baseline and only enqueues the render. A change that is refused or changes nothing does neither. A service that changes the menu without `livemenu` stops the start of the API.
- **The first publication** is the onboarding approval, or `POST …/publications` by an Owner or Manager (`content.approve`; the team has no route). Publish names the SHA-256 of the preview it showed, which also covers which dishes have their diet details confirmed; it is refused while a menu waits for approval and when a version exists, and runs under the restaurant's row lock, so only one of two succeeds. A menu on which a diner would see no dish (none approved, or every one hidden, in a hidden category, or sold out and set to hide) is `menu_empty`: it is not published, and the prepared menu is neither sent for approval nor approved. Both ways end onboarding and set aside the team's photos and branding that still wait; text drafts stay drafts. `content` reports the approval through `livemenu` and never imports `publishing`. The restaurant is `active` when the worker has made the first public menu.
- **First publication and a published menu upload** show the Owner or Manager the menu as diners will see it before they approve or publish **[C]**. They take all approved content together and leave out drafts; the live menu stays unchanged until the new publication succeeds **[C]** D-42. A **Save on a live menu** adds only its own change to the current baseline **[C]**.
- **Rollback** makes an earlier baseline current and renders a new public snapshot from it with current fast-update fields; the historical snapshots stay stored.
- **First successful publication** sets `public_menus.first_published_at` (never changed afterwards), sets the restaurant `active` and starts the 30-day trial (D-05).
- The snapshot builder has one allow-list of public fields, built field by field from types of its own, validates against a JSON schema kept beside the code and fails closed (current snapshot stays live). Unconfirmed diet and allergen details read as not provided (D-117); hidden and draft dishes, "pairs with" links to dishes that are not on the page, the source of a photo (D-119), file and person IDs and internal reasons are never in it. It holds each price label once (`price_labels`, which the prices name) and the diet and allergen words its dishes have, no others. The stored snapshot holds every language; a diner receives it in English plus one other (`?locale=`), which keeps it within the size limits (QR-4).
- **The render** copies the pictures the newest version names that have no public copy yet (§8), then takes a lock of its own for the restaurant (never the publish lock, so no Save waits for it), reads the newest version again and starts over if it moved, and builds with the prices and marks of that moment. An answer equal to the live one (same SHA-256) only updates `checked_at` and `version_no`; otherwise a new snapshot is stored and `public_menus` points to it. A failed attempt is recorded (`publication.failed`) and leaves the live snapshot; after the sixth, `public_menus.failed_at` and `failed_code` say so, unless a render succeeded since that attempt began.

### 7.3 Caching (D-95; D-46)
- `GET /api/public/menus/{slug}` **[R]** (the slug in the path must equal the slug of the request host, otherwise 404; checked by the API; the only query parameter is `locale`; default and fallback English): an `active` restaurant answers with its menu, a `paused` one with the state and its name only, and any other, or one without a live menu, with the same 404 (`no-store`). The menu and the paused answer have `Cache-Control: public, max-age=30`, so a resume shows as quickly as a change, and an `ETag` that covers the snapshot, the language and the state. There is no CDN and no shared cache: each browser revalidates after 30 s. Propagation target p95 ≤ 60 s (D-65): the worst case is the wait for the render job plus snapshot rendering plus the 30 s browser cache; the probe (`ops.propagation_probe`) measures it.
- **Emergency correction (D-46):** there is no CDN invalidation. The item is hidden or the menu paused at once, then the restaurant corrects it, or the team does on request (D-144); it reaches visitors within about a minute because of the 30 s browser cache. Harmful images: the publication without the image stops referencing it, and the worker removes renditions no published baseline references from the instance disk.
- **Restaurant emergency path [C] D-94:** at any hour a restaurant hides a wrong or harmful item at once with a fast update (item visibility, Owner and Manager; or unavailable with the `hide` display rule, all restaurant roles), which reaches the public menu within the propagation target; an Owner or Manager then corrects the content with a Save, or asks the team.
- **Slug change [C] D-02:** the old host permanently redirects to the new host. Mechanism **[R]** (D-95): before serving the public-menu app, Caddy asks the API's internal `/internal/host-check` (Caddy `forward_auth`); the API answers `200` for a current slug and `301` with the new host for a retired one, which Caddy returns to the visitor; any other host or an unknown slug is a `404`. Only a process on the instance may call it: the TCP peer must be a loopback address and the `Host` a restaurant host (`forward_auth` sends the visitor's `Host`, so `Loopback` does not fit), and Caddy never proxies `/internal/*` from outside (`make infra-check` checks both Caddyfiles). The redirect keeps the original path and query only when the path starts with a single `/` and holds printable ASCII; otherwise it goes to the root of the new host. Old slugs are never reused. Verified in V2.
- `/q/*`: `Cache-Control: no-store`; every open reaches the API and is logged.
- **Outage behaviour (D-95):** while the instance or the API is down, there is no fallback copy. If the API alone is down, Caddy returns the static error page (D-85); if the whole instance is down, the visitor's browser shows a connection error. Accepted (D-95).
- Images and bundles: content-hashed, immutable, one-year browser caching.
- Draft previews: authenticated, `no-store`, never on a public host.

## 8. Media and photography pipeline **[C]** D-66, D-99

```mermaid
flowchart LR
  U[Uploader] -->|1. request upload| API
  API -->|2. presigned POST, size-limited, quarantine/| U
  U -->|3. upload| Q[(S3 private: quarantine/)]
  U -->|4. confirm| API
  API -->|5. enqueue validate| W[Worker]
  W -->|6. sniff, decode, pixel limit, hash| Q
  W -->|7. valid → originals/| P1[(S3 private)]
  W -->|8. dish photo, when checked: small pictures → private renditions/| P1
  W -->|9. on publication: copy renditions of published versions| PUBIMG[(S3 media/published/ + instance disk copy)]
```

- Private bucket: `quarantine/` (1-day lifecycle), `originals/` (every checked file, edited photos included), `renditions/` (small pictures of checked dish photos, logos and covers), `menu-pages/` (pictures of printed menus), `evidence/` (screenshots of change requests). Versioning on.
- Published renditions (D-95): only renditions of photo versions referenced by a published baseline, and of its logo and cover, are copied to `media/published/` in the same private bucket and to `/var/lib/menuly/media/` on the instance (`MENULY_MEDIA_DIR`; `.local/media` outside production), where Caddy serves them at `/media/*`. The pictures of hidden dishes are copied too, so that showing a dish again needs no copy; no public answer names them, and a failed copy of one is logged and does not stop the render. The render copies them before anything points to them: the bucket first, then the disk through a temporary file and a rename, mode 0644. A file is `{name}-{width}.webp` or `.jpg`, where the name is the first 32 hex characters of SHA-256 over the upload's ID and its small pictures, so it cannot be guessed, never links two restaurants and never changes. S3 is the source of truth; after a rebuild the disk copy is restored from it, and a render copies again any file the disk lacks. The private-bucket prefixes above are under `media/` in the single bucket (doc 10 §0).
- On rollback, renditions needed by the restored baseline are copied (idempotent). Unpublished renditions are never copied, so approved-but-unpublished photos cannot be fetched.
- Accepted input: JPEG, PNG, WebP, and PDF for a printed menu; no SVG, no HEIC/HEIF (**[C]** D-181; the free HEIC decoder is AGPL or needs a paid licence). Limits **[R]**: 25 MB/file, 50 megapixels. **[C]** D-186: at most 400 dish photos in 24 hours for each restaurant, the team's included; every upload asked for counts, a refused file too (429 `photo_limit`). **[R]**: at most 40 logos and covers together in 24 hours for each restaurant (429 `branding_upload_limit`). WebP + JPEG renditions at 320/640/1280 px (**[C]** D-30); AVIF only by a later founder decision.
- Menu pages (built, D-137): `media.validate` tells the type from the first bytes, counts the pixels from the header before decoding (50 megapixels) and a PDF's pages before drawing (30). A photo becomes one page, a PDF one page each, drawn at 200 dpi: upright, at most 3,000 px on the longer side, JPEG without metadata, at `media/menu-pages/{restaurant}/{upload}/{n}.jpg`; the original moves to `media/originals/`. A refused file is recorded with `too_large`, `wrong_type`, `too_many_pixels`, `too_many_pages`, `password_protected`, `unreadable` or `heic_not_supported`. A refused file is deleted at once. A JPEG whose markers show more than 100 scans (`unreadable`) or more than 750 MB to decode (`too_many_pixels`; progressive CMYK from about 31 megapixels) is refused before decoding, because a decode cannot be stopped. A check that runs out of its 5 minutes, breaks on the file, or fails six times over about 15 minutes, refuses the file as `unreadable`. PDFs are drawn by PDFium compiled to WebAssembly, with no access to files or the network.
- Dish photos and screenshots (built): the same checks in `media.validate`, without PDF (`wrong_type`). A dish photo gets its small pictures when it is checked, before any approval, because the dashboards and the approval show them (FR-7.6): WebP (quality 80) and JPEG (quality 82) at widths 320, 640 and 1280 px where narrower than the upright picture, plus the picture's own width when that is at most 1280; never enlarged, without metadata, at `media/renditions/{restaurant}/{upload}/{width}.{webp,jpg}`, one row each in `media_renditions`. A screenshot becomes one clean picture like a menu page, at `media/evidence/{restaurant}/{upload}.jpg`. A logo gets the same pairs at widths 96, 192 and 384 px and keeps what is clear in it (the JPEG lies on white), a cover at 640 and 1280 px. The originals move to `media/originals/`.
- A photo version is saved only with its integrity checklist complete, and keeps it (doc 04 §7).
- AI-generated images (D-99) are created outside Menuly and uploaded through the same pipeline with the source `ai_generated`. Every photo version carries its source; it is stored and not shown in the dashboards for now (D-119); the published snapshot and renditions never carry it, so the public menu shows no AI label. In-app generation is phase 2.

## 9. Background jobs

Postgres-backed queue (River) **[R]**: transactional enqueue, retries, unique/debounced jobs, periodic jobs, no extra infrastructure.

| Job | Trigger |
|---|---|
| `media.validate` | Upload confirmed (built): checks the file and makes its pictures: menu pages, a screenshot's picture or the small pictures of a dish photo, logo or cover (§8). One priority below the emails, so that a batch of photos does not hold back a login code. Safe to run twice; 5 minutes at most |
| `menuimport.read` | A menu upload is started or its failed pages are tried again (built): sends one page to the reader, writes its rows and enqueues itself for the next page; 2 minutes and 4 attempts a page. Before every send the day's limit is checked and the page counted in one transaction (§11). Safe to run twice |
| `menuimport.translate` | A person asks for the translations of the accepted rows (built): translates one group of texts, writes the drafts and enqueues itself for the next; 2 minutes and 4 attempts a group. A row that gets a draft goes back to `pending`. A text a person changed or wrote meanwhile is kept. Safe to run twice |
| `publishing.render` | The first publication, and each later change of a live menu, enqueues `{restaurant_id, trigger, event_id}` in its own transaction: copies the pictures, builds the public answer and points the public menu at it (§7.2). Not unique, so a change that commits while a render runs has a job of its own and is never lost; equal answers store nothing. 6 attempts, one for a `scheduled` render (`publishing.due` asks again), 5 minutes each. Safe to run twice |
| `notify.auth_email` | A password reset request or an invitation (built): the API writes an `auth_tokens` row without a hash and enqueues `{token_id}` in the same transaction; the job mints the token, stores only its SHA-256 and commits, then sends the link (`https://app.<domain>/…` for restaurant users, `https://admin.<domain>/…` for internal users, the token in the fragment; an invitation link also carries `&lang=<code>` there) in the language of the account (D-139; English when it is unknown), sets `sent_at` and records `email.sent`. A retry mints a new token, so an earlier link stops working; a token already sent, used or expired is skipped. Unique by token. SMTP to Mailpit locally, SES through the instance role in production |
| `identity.expire_invitations` | Daily 02:30 IST (built): marks each unused invitation token past its expiry (`auth_tokens.expired_at`) and records `user.invitation_expired {invitation_id}` in the same transaction, once per token, also when two runs overlap (`FOR UPDATE SKIP LOCKED`). The invited memberships stay `invited`. No arguments |
| `identity.purge_expired` | Daily 03:00 IST (built): deletes sessions, auth tokens and `auth_failures` rows 30 days past expiry (doc 05 §6), in batches of 500. No arguments |
| `notify.changes_requested_email` | Changes are requested on a revision (built): the API enqueues `{restaurant_id, revision_id, user_id}` for each editor of the revision other than the decider, in the deciding transaction. Unique by args. The job sends only while the revision is `changes_requested`, the user is active and the user can still open the item: a restaurant user whose role in the restaurant holds `content.draft.edit`, or an internal user who holds `restaurants.draft.edit` and `restaurants.access_all` and sees the restaurant under the access mode (D-08); otherwise it logs the reason and ends without error. The email is in the editor's language (D-139) and links to the item in the dashboard of the user's kind; it records `email.sent` (`changes_requested`) |
| `notify.translation_changes_email` | Changes are requested on translations of a review request (built): the API enqueues `{restaurant_id, review_request_id, user_id, decided_at}` for each writer of a sent-back translation other than the decider, in the deciding transaction, so one email per decision and writer. Unique by args. The job sends only to an active internal user who holds `translation.review` and `restaurants.access_all` and sees the restaurant under the access mode (D-08), and only while one of their translations of that decision is still `changes_requested`; otherwise it logs the reason and ends without error. The email, in the writer's language (D-139), carries the restaurant's name, the translations' language, their number and the link `https://admin.<domain>/restaurants/{rid}/translations/{locale}`, never a translation or a comment; it records `email.sent` (`translation_changes_requested`) |
| `notify.menu_approval_email` | The team sends the whole menu for approval (built, D-143): one email to the Owner and each active Manager, in their language, with the link to the approval |
| `notify.menu_sent_back_email` | The restaurant sends the menu back with comments (built, D-143): one email per decision to each team member who edited it, never with a comment |
| `notify.team_changes_email` | The team changes something on the restaurant's request, or records its diet and allergen confirmation (built, D-144): the API enqueues `{restaurant_id, window}` in the change's transaction, `window` being the start of the 10 minutes the change falls in. Unique by args; it runs one minute after the window ends. The job emails the active Owner every change nobody was told about, in the Owner's language (else English): each dish, category or price label by name with the kind of change, at most 20 lines and then how many more, and the link `https://app.<domain>/r/{rid}`; never a price, the note or who asked. It marks the changes told and records `email.sent` (`team_changes`) in one transaction that holds them locked during the send, so two runs cannot send them twice; a failed send leaves them for the retry. Without an active Owner they stay for a later run |
| `notify.price_digest` | Daily 07:00 IST **[R]**: emails each Owner the previous day's price changes made by anyone else (Staff, Managers and the Menuly team: Support, Menuly Admin, Platform Owner), read from the audit log; nothing sent when there were none (**[C]** D-41) |
| `ordering.expire_waiting` | Every minute (built): drops phones that waited 15 minutes, with their orders. The server checks the time at every request too, so a late job lets nothing through. Safe to run twice |
| `ordering.cleanup` | Daily 03:30 IST (built): deletes customers' names past their date, and the phones and waiter calls of visits closed 30 days ago (doc 05 §6). Safe to run twice |
| `ops.propagation_probe` | Hourly |
| `ops.reconciliation` | Daily 04:00 IST |
| `ops.traffic_rollup` | Nightly: daily public-menu request counts from the Caddy access logs (D-95) |
| `ops.weekly_report` | Monday 06:00 IST |
| `billing.trial_dates` | On first publish: records trial dates. Daily: sends reminders before the trial ends; **pauses the public menu automatically at day 30** unless a subscription is recorded (no extensions), at 05:00 India time at a restaurant that takes orders, whose staff can still finish open bills; at the end of the recovery period closes restaurant users' dashboard access (sessions revoked, login shows a paused notice) and keeps the menu paused (a Menuly Admin can reactivate, which restores access; D-04); starts a 7-day grace period for a lapsed paid subscription (menu live, owner notices) and then pauses (**[C]** D-04). Each pause renders a paused-state snapshot and is audited |
| `publishing.due` | (built) Every minute: enqueues a render (trigger `scheduled`) for each live menu with an offer that starts or ends between its `checked_at` and now, so the offer appears or disappears (**[C]** D-20; mechanism **[R]**), or with a word of Menuly's lists approved since. Every 15 minutes: for each restaurant whose last render failed, or whose newest version is not live after 10 minutes. One such render waits per restaurant. Daily 03:45 IST: removes the public copies of pictures that no live menu has used for 24 hours, under the render lock and a lock of each picture, so that none is removed while it is copied (`media.renditions_removed`), and snapshots over 90 days old that are neither live nor the last of their version. Safe to run twice |

Failed jobs are visible in the admin dashboard with retry/discard actions. The worker stops with a 90 s soft deadline, then cancels the running jobs, which are retried after the restart (the unit allows 120 s). A job that was killed stays `running` until River frees it after an hour; accepted for the pilot **[R]**.

## 10. Security design

| Area | Design |
|---|---|
| Passwords **[R]** | Argon2id (19 MiB, t=2, p=1); minimum length 10 and maximum 128 **[R]**. At most 4 computations run at once in the API process (two per vCPU, 4 x 19 MiB; founder, 2026-12-15), covering login, password change, reset, invitation, enrolment and recovery codes; a request waits up to 5 s for a slot, then answers 503 `busy` with `Retry-After: 5`, and a busy answer never counts as a failed attempt |
| Internal 2FA **[C]** | TOTP (RFC 6238) mandatory for all internal users; secret encrypted at rest; 10 single-use recovery codes hashed; enrollment forced at first login; recovery by Platform Owner after out-of-band identity check, revoking all sessions; Platform Owner recovery **[C]** D-50 (≥ 2 Platform Owners, offline recovery codes, audited procedure) |
| Restaurant 2FA **[C]** D-36 | Optional TOTP for every restaurant user (Owner, Manager, Staff) with the same implementation and 10 recovery codes; once enrolled, required at every login of that user; recovery by a Platform Owner after an out-of-band identity check, revoking all sessions **[R]** |
| TOTP as built **[R]** | SHA-1, 6 digits, 30 s, 20-byte secret encrypted with AES-256-GCM under a key derived from `MENULY_TOTP_KEY`; a code is accepted within ±1 step and once per step (the step is claimed by a conditional `UPDATE` in the transaction of the session rotation); the enrolment QR is rendered server-side as a self-contained SVG and the secret is shown for manual entry; the enrolment is refused once a factor is enrolled, so a password alone never replaces one; confirming it rotates the session, revokes every other session and shows the 10 recovery codes once (Argon2id, each usable once, claimed by a conditional `UPDATE`); verification rotates the session; failed codes count towards the account limit of D-100, which only a completed login clears. Endpoints: `admin.` enrols from a session waiting for its second factor (D-09), `app.` from a complete session (D-36) after the user re-enters the current password (founder, 2026-12-15); a wrong password answers like the login and counts towards the account limit of D-100 |
| Sessions **[C]** D-100 | Random 256-bit token, SHA-256 stored; admin idle 2 h and absolute 12 h, restaurant idle 7 days and absolute 30 days; revocation on password/2FA change |
| Cookies **[C]** | `__Host-` prefix, Secure, HttpOnly, host-only, separate per app |
| CSRF | Per-session CSRF token + exact Origin allow-list + custom header (SameSite not relied on) |
| Rate limiting **[C]** | In-process token buckets + DB login-failure counters (limits D-100); the per-IP bucket on `/api/auth/*` (1 request a second, burst 10) counts only the unsafe methods (`POST`, `PUT`, `PATCH`, `DELETE`), so a page load's `GET /api/auth/session` never takes a token; AWS WAF deferred (D-95: no CDN to attach it to) |
| Uploads | §8 |
| Secrets D-87, D-95 | SSM Parameter Store `SecureString` (AWS-managed key); never in the repository (CI `make secrets-scan` rejects private keys). TLS keys: generated and kept by Caddy on the instance, readable only by the Caddy user (D-95) |
| IAM (D-95) | One narrow instance role shared by the API and worker (accepted risk, doc 10 §7); separate Unix users and systemd sandboxing; instance metadata hop limit 1; API presigns uploads only to `quarantine/`, and 15-minute read links only to the pictures of the restaurant's own uploads (`menu-pages/`, `renditions/`, `evidence/`); the bucket's CORS rule lets only the two dashboards post and read (`infra/README.md`); worker stores originals and menu pages, worker writes renditions, screenshot pictures and published images |
| Transport | HTTPS only, HSTS (`includeSubDomains` once all subdomains are HTTPS) |
| Headers | Strict CSP; `X-Content-Type-Options`; `Referrer-Policy`; `frame-ancestors 'none'` on dashboards |
| Password reset **[R]** | `POST /api/auth/password-reset` answers 202 whatever the email, and hashes no password on either path; for an active user of that dashboard it writes a reset token valid 60 minutes (D-100) and ends the user's earlier one; at most 3 reset emails per hour per account ([D-102](07-decision-register.md)), and a further request answers 202 as usual, writes no token and sends nothing. The raw token exists only in the email (§9 `notify.auth_email`). `POST /api/auth/password-reset/complete` takes the token in the body, works once (a conditional `UPDATE`), sets the password and revokes every session of the user; the account's failure count is kept |
| Logging | No passwords, tokens, cookies, links, request bodies |
| Audit | Append-only `audit_logs`; CloudTrail; PostgreSQL connection logs in journald; break-glass procedure (doc 09) |
| AWS account (D-95, D-98) | One account with one production environment; root account with hardware/app MFA, no root access keys; human access via IAM Identity Center with MFA; instance access only through Session Manager (no SSH) |

## 11. AI integration (AI menu reader and delivery order upload, D-25, D-137, D-145, D-154)
Provider-agnostic `Extractor` and `Translator` interfaces, so the provider can be replaced; a versioned JSON schema with its instructions; raw outputs stored; nothing applies or publishes itself. The provider is Sarvam AI **[C]** D-25. The points below were tried with the real account, except where they name the documentation as their source.

- **Reading:** `POST https://api.sarvam.ai/doc-ai/v1/job/extract` with the file, the JSON schema and the document's language. It runs as a job: the worker asks for its status and then its results. Every field comes with a confidence from 0 to 1 and its place on the page, which drive the highlighting and the view beside the source. The key goes in the `api-subscription-key` header, read from the parameter store.
- **English draft:** Extract does not document translation. For a dish or section without printed English, a second call, `POST /translate` with the model `sarvam-translate:v1`, turns the Kannada, Hindi or Tamil text into English, at most 2,000 characters a call. It gives no confidence, so every translated field is marked as a draft for the person who checks.
- **Menu languages (D-120, D-137):** the same translation call makes the drafts from English into the ticked languages only, never for text the paper already has in that language.
- **Order and checking (built):** only texts a person has accepted are sent. A dish without English gets its English draft first, from a ticked language when it has one; the other languages wait until that English is accepted. Text in a language that is not ticked is sent for one thing only, to make a missing English name; that language is not added to the menu and nothing is translated into it (D-137). Equal texts are sent once. Changing a text removes the drafts made from it (D-111).
- **Answers (built):** the client keeps each printed text with its confidence and place, and the raw answer without the signed link. A section heading can come back where it is not printed, without a place on the page, so a text without a place is checked whatever its confidence.
- **Limits:** the daily page limits per restaurant, 30 for menus and 20 for delivery orders, are counted in our own database before a page is sent. Sarvam's documentation gives different page limits for one request, so one page is sent per request. Translating has no daily limit; each call is recorded with its characters.
- **File types:** every page is sent as the JPEG picture made in the check of the file (§8).
- **What is read (built):** a page is read in the first ticked language of Kannada, Hindi and Tamil, else in English. Serving hours are not part of a section's name. An add-on goes to the description and marks the price as unclear. A price in another currency is never read as rupees. Page titles and tax notes are not dishes. The rough number of characters shown before the start is 300 to 2,000 a page.
- **Marks (built):** a confidence below 0.8 is marked. The provider gives a confidence of 1 to wrong names too, so every Kannada, Hindi and Tamil name and every draft is marked whatever its confidence.
- **Failures (built):** a page is counted when it is sent, so a short failure of the provider while it reads is waited out for up to 90 seconds before the page is sent again. A text that the provider refuses to translate is left out and the others go on; the page says so.
- **Result of the test:** five computer-made menu pictures (two English, one each in Kannada, Hindi and Tamil), 6 pages, 137 sections and dishes. All were found and none invented; 91 of 91 rupee prices right; 1 wrong vowel sign in a Kannada name; 16 of 77 English drafts wrong or poor. A page takes 12 to 31 seconds. The founder accepted this result (D-25). No photo of paper has been tested yet, and no native speaker has checked the texts.
- **Not found in the documentation:** how long Sarvam keeps an uploaded file and whether it trains on it. The founder checks the terms before the first real menu is sent (doc 12 §1.2a, X1). For menus, only menu pages are sent, never a phone number or a user's details.
- **Delivery orders (D-154):** Excel and CSV are read in our own worker and are not sent to Sarvam. A PDF or screenshot is sent, and may show a delivery app customer's name, phone number or address. So the page asks for files without them, the JSON schema asks only for the fields we save, everything else in the answer is dropped before it is stored, and our own copy is deleted after saving. What Sarvam keeps is part of the check of its terms (X1).

## 12. API conventions **[R]**
REST + JSON, contract-first OpenAPI 3.1 with a generated TS client; Go handlers are written by hand and every handler test validates its responses against the contract (`internal/httpx/openapitest`); RFC 9457 errors (a busy password-hashing pool is 503 `busy` with `Retry-After`, §10); `version`/`If-Match` optimistic concurrency; cursor pagination; idempotency keys on publish.

| Area | Example endpoints (thin release) |
|---|---|
| Auth | `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/session`, `POST /api/auth/password`, `PUT /api/auth/me/ui-locale`, `POST /api/auth/totp/enrolment` (at `app.` the current password in the body), `POST /api/auth/totp/enrolment/confirm`, `POST /api/auth/totp/verify`, `POST /api/auth/password-reset`, `POST /api/auth/password-reset/complete` (token in the body), `POST /api/auth/invitations/accept` (token in the body; a new user also sends a password; an internal invitation is accepted at `admin.`, a restaurant invitation at `app.`) (built) |
| Internal users | `GET/POST /api/admin/internal-users` (invite with `email`, `full_name`, `role`; link at `admin.`), `PUT /api/admin/internal-users/{id}/roles`, `POST /api/admin/internal-users/{id}/disable` (every session revoked; both refused with 409 `platform_owner_minimum` when fewer than two active Platform Owners would remain, D-50), `POST /api/admin/users/{id}/totp-reset` (`verification_method`; revokes every session, the next login enrols a new factor; never one's own factor); Platform Owner only (built). Commands for recovery: `menuly admin invite-platform-owner` and `menuly admin break-glass totp-reset` (D-50, `infra/README.md`) |
| Restaurant | `GET /api/restaurants/{rid}`, `GET/PUT /api/restaurants/{rid}/profile` (contact details, D-44 basic fields; `PUT` replaces every field and needs `version`; Owner and Manager, D-105) |
| Restaurants (admin) | `GET/POST /api/admin/restaurants` (`POST`: `display_name`, `slug`, `kind`, `assigned_to`, `profile`; needs `restaurants.create` and `tenancy.slug.change`; `GET`: `kind`, `assignee` (`me`, `none` or a user ID), `q` and `cursor`, 50 to a page, the restaurants the access mode shows, D-08), `GET/PATCH /api/admin/restaurants/{rid}` (`PATCH`: `kind`, `assigned_to`, `version`; the display name is refused), `GET/PUT /api/admin/restaurants/{rid}/profile`, `POST /api/admin/restaurants/{rid}/slug` (`slug`, `version`; the old slug is retired for good, D-02), `GET /api/admin/assignees` (D-40). Field errors are 422 `validation` with `errors` naming the field (`slug_invalid`, `slug_reserved`, `slug_taken`, `slug_unchanged`, `kind_invalid`, `display_name_invalid`, `assignee_invalid`, `field_not_editable`, `invalid`) |
| Members | `GET/POST /api/restaurants/{rid}/members`, `PATCH/DELETE /api/restaurants/{rid}/members/{mid}` (the Owner is never changed or removed here, D-41; roles `manager` and `staff` only), `POST /api/admin/restaurants/{rid}/ownership-transfer` (`new_owner_user_id`, `evidence`, `version`; Platform Owner and Menuly Admin; 409 `no_active_owner` without an Owner to hand over from, 409 `not_active_member` unless the new Owner is an active member and an active restaurant user). An invitation to an email of an internal or disabled user is answered as a success (201, random IDs) and writes nothing, so the response does not reveal such accounts. The outcome is not fully hidden (accepted by the founder, 2026-12-15): the member list never shows the invitee and the returned membership ID answers 404 on the remove and change-role endpoints, so an inviter who looks can see that nothing was created. Every invitation route takes an optional `ui_locale`, the language the inviter picks for the email (founder, 2026-12-23): a new or not yet accepted account takes it (English when a new one has none), except while another restaurant's invitation of that person is still open, an accepted account keeps its own, and the invitation page opens in it. Only an Owner, a Manager, a Platform Owner or a Menuly Admin can try it, each try writes the `user.invite_suppressed` log line, and an internal account also needs its second factor; an invited member is listed with the name the inviter typed; a role change to the member's current role succeeds without a change; unsafe methods on a read-only restaurant answer 403 `restaurant_read_only` (built). The Platform Owner and Menuly Admin manage a restaurant's members with the same four endpoints under `/api/admin/restaurants/{rid}/members` (capability `restaurants.members.manage`, D-101 (e); the Owner only by transfer, though the team may end a pending Owner invitation, for example one left behind once another Owner became active; Support and Photographer have none) and invite its Owner with `POST /api/admin/restaurants/{rid}/owner-invitation` (`email`, `full_name`; capability `restaurants.create`; 409 `owner_exists` while an active Owner exists, 409 `already_member` for an active member; a pending Owner invitation of another person is replaced and recorded as `membership.removed`, of the same person gets a new link; the same answer for an internal or disabled email as above). `POST /api/admin/restaurants` takes the same Owner as `owner` and invites it in the creating transaction. Accepting an Owner invitation takes the restaurant's member lock and answers 409 `owner_exists` (membership still invited, token unused, no failed attempt) when an active Owner exists |
| Catalog | `GET .../menu` (settings, categories and items in one read for every role; each item's `name` for every role (the open revision's name, else the approved revision's, else `null`), the open revision (`draft`, with its `state`, `review_comment`, `content_sha256` and `content` including `offers`) and the approved revision (`approved`) only for holders of `content.draft.edit` (restaurant routes) or `restaurants.draft.edit` (admin routes), others read `draft: null` and `approved: null`; each version carries its `dietary_state`, and the read says where onboarding stands: `open`, `waiting` or `ended`, and where the live menu stands: `live_state`, one of `not_published`, `going_live`, `live`, `paused`), `POST .../categories`, `PATCH .../categories/{cid}` (`name`, `version`), `PUT .../categories/order` (`ids`: the full set, 409 `order_stale` otherwise), `PUT .../categories/{cid}/visibility` (fast update, D-106), `POST .../categories/{cid}/archive` (409 `category_not_empty`), `POST .../items` (structure, price entries and the first version in one step, approved at once for the restaurant and a draft for the team during onboarding; restaurant users need `catalog.item.create`, `content.draft.edit` and `content.approve`), `PATCH .../items/{iid}` (`category_id`, `version`; the item goes to the end of the category), `PUT .../categories/{cid}/items/order` (`ids`: the full set, 409 `order_stale` otherwise), `POST .../items/{iid}/archive`, `PUT .../items/{iid}/prices` (`price_mode`, `prices`, `version`; an entry with an `id` is updated in place, one without is new, one not listed is deleted; 422 `entry_unknown` for an ID that is not the item's; the answer's `offers_off` names the dish when an offer of it is not below its price), `PATCH .../items/{iid}/availability`, `PUT .../items/{iid}/unavailable-display` (`null` follows the restaurant default), `PUT .../items/{iid}/visibility`, `PUT .../menu-settings/tax-display` and `PUT .../menu-settings/unavailable-default` (both held with `catalog.tax_display.update`, so not for Staff, D-107; guarded by the restaurant's `version`, which `GET .../menu` returns in `settings`) |
| Content | `POST .../items/{iid}/revisions` is the one Save (D-116, D-143, D-144; `content.approve` in the restaurant, `restaurants.draft.edit` in the team): approved at once for the restaurant; for the team a draft during onboarding and, after it, approved on the recorded request. With an open version the body carries its `draft_id` and `version`, otherwise `approved_id`, the approved version the form was opened on; a stale one is 409 `version_conflict`. `content` carries `offers` (`price_entry_id`, `amount_paise`) and `offer_valid_from`/`offer_valid_to` (D-20); `dietary_confirmed` is the restaurant's tick on the diet and allergen details (D-117). `POST .../revisions/{rev}/withdraw` discards a draft. Review requests of the previous release: `GET .../review-requests` and `.../{id}`, `POST /api/restaurants/{rid}/review-requests/{id}/decisions` (`content.approve`), `POST /api/admin/restaurants/{rid}/review-requests/{id}/cancel` (`review.request.send`); across restaurants `GET /api/admin/review-requests` (`content.review`) and `GET /api/admin/review-assignees` (`review.request.send`) |
| Onboarding approval | `GET .../onboarding-approvals/current` (the whole menu; a read by the restaurant records that it was viewed), `POST /api/restaurants/{rid}/onboarding-approvals/{id}/approve` and `.../request-changes` (`content.approve`); the team sends with `POST /api/admin/restaurants/{rid}/onboarding-approvals`, and uses `.../{id}/cancel` and `PUT .../{id}/assignee` (`review.request.send`); no internal role decides (D-143, D-162) |
| Diet details | `GET/POST .../dietary-confirmations`: the versions that wait, and up to 300 confirmed at once, all or none; the team records a confirmation given by phone or WhatsApp and never replaces one that stands (D-117) |
| Changes on request | `POST /api/admin/restaurants/{rid}/change-requests` (a note, the `screenshot_asset_id` of a checked screenshot, or both), `GET .../change-requests/current` and `GET .../change-requests/{id}/screenshot/image` (302 to a link that works for 15 minutes, never cached) (`restaurants.change_requests.record`). After onboarding every menu change by the team names its request in the `X-Menuly-Change-Request` header, except hiding: 409 `change_request_required` or `change_request_invalid` (D-144). `GET /api/restaurants/{rid}/notices` lists what the team changed |
| Role switches | `GET .../role-switches` and `PUT .../role-switches/{key}` (`from`, `to`): the Owner, and the Platform Owner on the admin routes (D-115) |
| Branding | `GET`, `PUT .../branding`; uploads `POST .../branding/uploads`, `POST .../branding/uploads/{aid}/complete`, `GET .../branding/uploads/{aid}`; `GET .../branding/pictures/{aid}/image`; `GET .../branding/preview`, `GET .../branding/preview/photos/{pid}/image`. Reading `.../branding`, with the restaurant's comment to the team, needs the capability that edits it (`branding.draft.edit`, `restaurants.branding.prepare`); the preview and the pictures need `dashboard.view` or `restaurants.access_all`. A restaurant's Save also needs `branding.approve`, and with a new logo or cover `photos.approve`, `photos.rights.confirm` and the tick; a picture the team ticked is new until the restaurant approved it |
| Media/photos | Uploads: `POST` the path, `POST .../{aid}/complete` (a repeated call changes nothing), `GET .../{aid}`. One path per purpose, each needs its own capability and reads only its own uploads (404 for another): `/api/admin/restaurants/{rid}/uploads` (menu pages, `restaurants.draft.edit`), `/api/restaurants/{rid}/photos/uploads` (dish photos, `photos.supplied.upload`), `/api/admin/restaurants/{rid}/photos/uploads` (dish photos, `restaurants.photos.upload`), `/api/admin/restaurants/{rid}/change-requests/uploads` (the screenshot of a request, `restaurants.change_requests.record`), `/api/restaurants/{rid}/branding/uploads` (logo and cover, `branding.draft.edit`) and `/api/admin/restaurants/{rid}/branding/uploads` (`restaurants.branding.prepare`). `POST .../photos` saves the photos of 1 to 60 dishes, all or none, and the dish's Save (`POST .../items`, `POST .../items/{iid}/revisions`) takes one `photo` with its content, in one transaction (`photos.approve`, `photos.supplied.upload` and `photos.rights.confirm`; the team `restaurants.photos.upload` and `restaurants.photos.rights_record`). `GET .../menu` gives each dish's `photo` (`id`, `state`, `comment`; never the source, D-119), null for Staff. `GET .../photo-versions/{pid}/image?w=320|640|1280` redirects to a link that works for 15 minutes (`private, max-age=600`; `content.draft.edit`, the team `restaurants.access_all`; D-184). Photo jobs (next phase, D-182): `/api/admin/.../photo-jobs`, `.../photo-tasks/{id}/versions` |
| Menu upload (admin) | `POST/GET /api/admin/restaurants/{rid}/menu-imports` (`asset_ids`, `locales`), `GET .../menu-imports/estimate?asset_ids=`, `GET .../menu-imports/{mid}`, `POST .../menu-imports/{mid}/retry` and `/discard`, `POST .../menu-imports/{mid}/rows`, `PATCH .../rows/{row}` (`version`; 409 `version_conflict`), `GET .../menu-imports/{mid}/translation-estimate`, `POST .../menu-imports/{mid}/translate`, `POST .../menu-imports/{mid}/apply` (after onboarding with `X-Menuly-Change-Request`); 409 `daily_page_limit` (`errors.pages_left`), `upload_not_ready`, `nothing_to_retry`, `import_closed`, `import_not_ready`, `import_translating`, `nothing_to_add`, and the change-request codes on apply; 422 `upload_rejected`, and on apply the row and field the menu refuses (built) |
| Publishing | `GET /api/admin/restaurants/{rid}/publications` (versions), `GET .../publications/current`, `GET .../publications/{no}/preview`, `POST .../publications/{no}/restore` (D-197; a large menu takes long, so this route alone has 3 minutes to answer); the restaurant's Publish and approval routes are named in the plan of Publishing (D-116, D-143) |
| Public | `GET /api/public/menus/{slug}` **[R]**, `GET /q/{code}` |
| Tables and ordering (built) | Restaurant and team: `GET/POST .../tables`, `PATCH/DELETE .../tables/{tid}`, `GET .../tables/{tid}/qr`, `GET/PUT .../ordering-settings`, `PUT .../ordering-settings/cancel-rule`. Restaurant only: `GET .../orders/live?since=`, `GET .../orders/menu`, `POST .../orders`, `POST .../orders/{oid}/confirm`, `PUT .../orders/{oid}/served`, `PUT .../orders/{oid}/lines/{lid}/takeaway`, `POST .../orders/{oid}/lines/{lid}/cancel`, `POST .../tables/{tid}/pin` (and `/clear-waiting`, `/on-my-way`, `/close`, `/remove-phones`), `POST .../table-phones/{pid}/make-main` and `/remove`, `POST .../waiter-calls/{cid}/on-my-way`, `GET .../counter-access`, `PUT .../counter-access/{mid}`. Guest, on the restaurant's host: `GET /api/public/tables/{code}`, `POST /api/public/orders`, `POST /api/public/waiter-calls`, `GET /api/public/table-phones/me`, `POST .../me/call-staff`, `POST /api/public/table-phones/{pid}/answer` and `/make-main`. Orders carry an ID made on the device, so a repeated send creates one order (D-127) |
| Languages | `GET .../languages` (each of `kn`, `hi`, `ta` with `enabled`, whether the menu shows it, and the counts `total`, `approved`, `outdated`, `waiting`, `missing`), `PUT .../languages` (`enabled` holds `en` and any of the three, `from` the selection it replaces; 409 `version_conflict` when `from` is not the current one; a language switched off keeps its translations; D-120; `translation.languages.select`, for the team `restaurants.access_all` to read and `restaurants.languages.select` to select, and after onboarding with the restaurant's recorded request) |
| Notices | `GET /api/restaurants/{rid}/notices` (the team's changes, newest first, 20 to a page with `cursor` and `next_cursor`: the kind, the subject and its name as it is now, what changed, when, and who asked, how and when; never the request's note; `audit.restaurant.view`; D-144) |
| Vocabulary (admin) | `GET /api/admin/vocabulary` (every fixed public word with its English label and, per language, the label and whether it is approved), `POST /api/admin/vocabulary/{locale}/approve` (`labels[]` of `kind`, `code`, `seen`, `label`; all or none; 409 `content_changed` when `seen` is not the stored label; D-114; `platform.settings.manage`) |
| Translations (team) | under `/api/admin/restaurants/{rid}/translations/{locale}`: `GET` the sheet (per subject the English and its hash, the approved translation and the one in progress), `PUT` one draft (the English's hash and the row written over; D-11), `POST .../check`, `.../discard`, `.../confirm` ("Still correct", D-111). Batches take 1 to 300 translations, all or none, each naming its content hash. Until onboarding ends the English is the open version of a dish, else the approved one, and only a language the menu shows is written (409 `language_not_picked`). After onboarding the English is the approved one, a write needs the restaurant's recorded request and is approved and told to the Owner at once (D-161). Review requests of one language sent before are still read and decided through the review request endpoints, which then also need `translation.approve` |
| QR | `GET .../qr?format=png` or `?format=svg` |

## 13. Frontend architecture
Vite + React + TS apps; shared packages `api-client`, `auth-ui` (`@menuly/auth-ui`: the login, second-factor, password reset and invitation screens both dashboards share), `dashboard-shell` (`@menuly/dashboard-shell`: the one `main` (`startDashboard`), `App` and `Home` of both dashboards, the layout with navigation by capability, the account screen and the member screens; each app keeps only its route table), `menu-render` (the menu designs, drawn from one plain value and fetching nothing, for the public menu and the dashboards' preview), `branding` (the Branding page and the menu preview of both dashboards), `ui`, `i18n`, `validation`, `config`. A visitor sent to the login screen returns, after login and the second factor, to the page they asked for: the path travels only in router state (never in the address, never to the server) and is accepted only as a same-app relative path that is not an auth screen (`safeReturnPath` in `auth-ui`); otherwise the visitor lands on the dashboard home **[R]**. The restaurant dashboard has one Save button on governed forms for Owners and Managers (**[C]** D-116); Staff see only availability and price screens (**[C]** D-41). Both dashboards ship English, Kannada, Hindi and Tamil UI strings through the `i18n` package, with a language switch per user (**[C]** D-139). The language is kept in the browser for the screens before login and on the account. The login sends it only when the person picked it on those screens since the last login, so one person's language never moves to another account on a shared browser; an invitation gives it only to a new or not yet accepted account, and the invitation page opens in the language of its link without counting as the person's pick. The public menu has a manual language selector for English, Kannada, Hindi and Tamil (D-53), an offers section (D-20) and a footer "Powered by Menuly" mark (D-38); indexing follows the per-restaurant setting, and paused or unpublished menus send `noindex` (D-34).

## 14. Infrastructure
D-95 and the AWS operations decisions D-74–D-78 are in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md), with the mandatory validation gates V1–V7 (V1 passed, V2–V7 not completed). Environments: `local` (docker compose: Postgres, SeaweedFS as S3-compatible storage for local development and integration tests only, **[C]** D-88; Mailpit) and `production`; no staging (D-95). Recovery: hourly `pg_dump` to S3 kept 14 days and daily EBS snapshots kept 7, RPO ≤ 1 h, RTO ≤ 4 h (D-27). Deployment: a release package with its SHA-256 in S3, run by the SSM document `Menuly-Deploy` after manual production approval; migrations (expand/contract, D-75) run before the switch; readiness is required within 60 s, otherwise the previous release is restored automatically; a few seconds of downtime per deploy is accepted. Recovery from instance failure: EC2 automatic recovery, a reboot alarm and a rebuild runbook (`infra/README.md`).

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
