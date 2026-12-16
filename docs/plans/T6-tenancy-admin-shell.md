# T6 Tenancy and admin shell: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (CLAUDE.md: T6 is not a subagent-driven step). The founder runs the build on Sonnet 5.5 at `high` (doc 13 §6.6). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the Menuly team creates restaurants (with `kind`, slug, contacts, assignee and an optional Owner invitation), changes slugs with a permanent redirect and no reuse, manages a restaurant's members and the internal team from the admin dashboard; the Owner accepts and, with Managers, invites Managers and Staff from the restaurant dashboard. Both dashboards get their shell. The D-75 contract step removes the API's last path to `app_platform`.

**Architecture:** the Go module `tenancy` gains a `Restaurants` service (create, list, read, details, slug, profile, Owner invitation) beside the T5 `Members` service; every restaurant write runs in a tenant transaction scoped to that restaurant (`db.InRestaurantTx`), and cross-restaurant reads for the team go through the T5 `internal_read` policies, never `app_platform`. Slug rules live in the database (check constraint, reserved list, no-reuse triggers) and are mapped to field errors. The loopback endpoint `/internal/host-check` answers Caddy's `forward_auth` from `app_public`. The front ends share one new package `@menuly/dashboard-shell` (bootstrap, layout, navigation, account menu, member screens), so both apps are thin route tables.

**Tech stack:** as T5; no new dependency is expected. Go 1.27.5, `chi` v5, `pgx/v5`, `sqlc`, `goose`; React 19 + TypeScript, `react-router`, `@menuly/api-client`, `@menuly/i18n`, `@menuly/auth-ui`; Playwright with `@axe-core/playwright`.

**Spec:** doc 06 row T6 (with its "Required from T5" items) and row T12 (the host check moves to T6, founder 2026-12-16); doc 02 E2 (FR-2.1 to FR-2.5 and AC), FR-7.14; doc 03 §4 (hosts, reserved slugs), §7.3 (slug change), §12; doc 04 §6.1, §6.2, §7 invariants 12, 13, 21, 22; doc 05 §2, §3.2; doc 09 §4.3, §4.4, §13 (F7); doc 12 P13 and the slug-change item; D-02, D-08, D-40, D-41, D-41a, D-70, D-75, D-101 (e), D-28, D-104; the T5 plan's Handoff ("Carried by the review", R20).

## Global Constraints

- The repository is public: test values are placeholders (`owner@example.test`, `CHANGE_ME…`, `00000000-…`); no real names, emails or phone numbers, also not in seed data or journeys.
- **Slug (D-02 [C]):** doc 05's check `^[a-z0-9](?:[a-z0-9]|-(?=[a-z0-9])){2,39}$` stays in the database; Go reuses `tenancy.slugPattern` (`^[a-z0-9]+(?:-[a-z0-9]+)*$`, RE2 has no lookahead) with the 3–40 length bounds of `tlsallowed.go`; unique across current and retired slugs; never reused, also by the restaurant that retired it and after closure; checked against `reserved_slugs`, seeded with exactly doc 03 §4 item 5's list **[R]** (32 words, `staging` included). Input is trimmed and lower-cased before the check. Only `tenancy.slug.change` changes a slug; creation needs `restaurants.create` and `tenancy.slug.change` (doc 04 §6.1 "Create and change slugs").
- **Field errors** (PRD E2 AC): 422 with `errors: [{field: "slug", code}]`, `code` ∈ `slug_invalid`, `slug_reserved`, `slug_taken` (a current or retired slug, of any restaurant). The same codes for create and change.
- **Kind (founder, 2026-12-16; register D-105, which also records design notes 6–8):** `pilot`, `test`, `demo`, `internal`, default `test`; set at creation and changed later by holders of `restaurants.create` (Platform Owner, Menuly Admin); each change records `restaurant.kind_changed {from, to}`.
- **API database roles:** `serve` opens `app_tenant` and `app_public` only; after Task 1 the instance cannot map the OS user `menuly` to `app_platform` at all. A cross-restaurant read needs an RLS policy (REVIEW.md item 1).
- **Restaurant scope:** every store call that touches restaurant data runs in `db.InRestaurantTx` (a scope with `RestaurantID`); a missing restaurant is an error, never an unscoped transaction (t7-4).
- Restaurant routes answer 404 without access and 403 without the capability; admin restaurant routes use `InternalRestaurant` (D-08 access mode, then the capability). Unsafe methods on a restaurant with `dashboard_access = 'read_only'` answer 403 `restaurant_read_only` on the restaurant routes (T5 R2); the admin routes are not limited by it.
- Optimistic concurrency: every change of a restaurant, profile or slug carries `version`; a stale one → 409 `version_conflict`.
- Every new endpoint is in `openapi.yaml`, declared through `authz.Routes` with a rule, and every handler test checks responses with `openapitest.Check`.
- Every new event is registered in `internal/audit/events.go` with a closed schema and recorded in the transaction of the change; doc 09 §4.4 lists it.
- **Personal data:** contact fields (phone, WhatsApp, email, address) and invitee emails are never logged or put in event payloads; `profile.updated` carries field names only.
- Every new dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104). Emails stay English only (D-103). Every dashboard view has loading, empty and error states and uses the existing tokens (T10 replaces them).
- Migrations are expand-only (D-75); `menuly-db-setup` changes keep the T5 release (the switch-back target after T6) working.
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu`, no AWS command, no deploy.

## Review Focus

1. **A slug racing itself:** two creates or changes to the same new slug at once, or a change to slug X while another restaurant retires X: exactly one wins, the other gets 422 `slug_taken`, never a 500 or two owners of one host. Tests: Task 3 `TestConcurrentSlugClaimsOneWins`, `TestRetiredSlugNeverReused`.
2. **The host check as an open redirect:** a retired host with a crafted original URI (`//evil.example/`, `/\evil`, an absolute URL, a CR/LF) must redirect only to `https://{current-slug}.{domain}` with a path that starts with one `/`. Tests: Task 5 `TestHostCheckRedirectStaysOnDomain`.
3. **A second Owner through invitation:** the Owner invitation accepted after another Owner became active (transfer, an earlier accept, two invitations accepted at once) never leaves two active Owners. Tests: Task 6 `TestOwnerInvitationAcceptWithActiveOwnerRefused`, `TestConcurrentOwnerAcceptsOneOwner`.
4. **Team reads across restaurants:** Photographer (no `restaurants.access_all`) and an internal user under `assigned_restaurants` see only what D-08 allows in the list and detail; a restaurant user never reaches `/api/admin/*`. Tests: Task 4 `TestRestaurantListFollowsAccessMode`, `TestPhotographerCannotListRestaurants`.
5. **Restaurant picker with a removed membership:** a user removed from the restaurant they have open (or whose restaurant is closed) gets the T5 404 or 403 and the shell sends them to the picker, never a blank screen or another restaurant's data. Tests: Task 9 `shell returns to the picker on 404`, journey `restaurant-onboarding`.

---

## Design notes

Decisions of the founder in the plan phase (2026-12-16):

1. **Kind:** the Platform Owner and Menuly Admin set and change `kind` under `restaurants.create`; no new capability. Recorded as D-105 and in doc 09 §4.3 (which said "a platform admin").
2. **The host check moves from T12 to T6:** `GET /internal/host-check` (loopback) answers Caddy's `forward_auth` on restaurant hosts: `200` for a current slug, `301` with `Location: https://{current}.{domain}{original URI}` for a retired one, `404` otherwise. T12 keeps the not-found page, the paused page and the public menu. Doc 06 rows T6 and T12 and doc 03 §7.3 are updated.
3. **The Owner invitation is optional in the create form.** The restaurant's admin page offers "Invite Owner" while the restaurant has neither an active nor a pending Owner invitation, and "Send again" while the pending one has expired.
4. **The admin shell includes the team screens** (Platform Owner only) on the T5 internal-user endpoints, unchanged.
5. **R6 holds for every inviter:** an invitation from the team (Owner invitation, admin member invitation) to a team or disabled email answers like any other and writes nothing, as for restaurant users (T5 R6, doc 03 §12).
6. **The display name is governed** (like branding, D-10): the team sets it at creation; T6 offers no change of it. Its change with Owner or Manager approval is built with branding in T10 (doc 06 row T10). Recorded in D-105.
7. **Phone and WhatsApp accept Indian mobile numbers only:** `^\+91[6-9][0-9]{9}$`; the form accepts 10 digits and adds `+91`. Recorded in D-105.
8. **Owners and Managers edit their restaurant's contacts in T6** (D-41, D-44 basic fields): new restaurant capability `profile.contacts.edit` (Owner, Manager; doc 04 §6.2 row "Edit contact details, address and maps link (basic fields, D-44)") and, per D-101 (c), the internal capability `restaurants.profile.edit` (Platform Owner, Menuly Admin; doc 04 §6.1 row of the same name). Recorded in D-105 with the kind rule.

Calls made in the plan **[R]** (the founder may override):

- **Capabilities per endpoint** (no new capability): create → `restaurants.create` in the route rule plus `tenancy.slug.change` checked by the handler; details (`kind`, assignee) and the Owner invitation → `restaurants.create`; contacts → `restaurants.profile.edit` (team) and `profile.contacts.edit` (restaurant) (doc 04 §6.1 "Create restaurants, invite owners"; D-41a "restaurant setup"); slug change → `tenancy.slug.change`; list, detail and `GET /api/admin/assignees` → `restaurants.access_all`; members by the team → `restaurants.members.manage` (D-101 (e)); the restaurant's own read `GET /api/restaurants/{rid}` → `dashboard.view`.
- **Restaurant creation under RLS:** the API picks the new ID, opens `db.InRestaurantTx` with that ID and the actor, and inserts `restaurants`, `restaurant_profiles` and, when given, the Owner's invited membership in one transaction; `tenant_isolation`'s `WITH CHECK` passes because `app.restaurant_id` is the new ID. No bypass.
- **Slug rules in the database:** the existing check constraint; `reserved_slugs` (doc 05 §3.2); `BEFORE INSERT OR UPDATE OF slug` trigger on `restaurants` raising `slug_reserved` or `slug_taken` (a retired slug, any restaurant, its own included) with distinct `SQLSTATE` `P0001` messages mapped by `tenancy`; a trigger on `restaurant_slug_history` refusing a slug that **another** restaurant currently holds (doc 05 §3.2), so a restaurant can retire its own slug. Both triggers first take `pg_advisory_xact_lock(hashtextextended('slug:' || slug, 0))` on the slug they check, so two transactions claiming or retiring one slug run one after the other under READ COMMITTED; both trigger functions are `SECURITY DEFINER` with `search_path = pg_catalog, public`, owned by `app_migrator`, so they see across RLS. A `UNIQUE` violation on `restaurants.slug` maps to `slug_taken`. The service checks the regex first (`slug_invalid`) so the database message never reaches a user.
- **Slug change:** in one transaction, insert the old slug into `restaurant_slug_history`, update `restaurants.slug`, record `restaurant.slug_changed {from, to}`. A change to the current slug is 422 `slug_unchanged`. Retired slugs stay retired: `/internal/tls/allowed` already answers for them, so their certificate renews and the redirect keeps working.
- **Assignee (D-40):** `restaurants.assigned_to`, an active internal user holding `restaurants.access_all` (Platform Owner, Menuly Admin, Support), or none. `GET /api/admin/assignees` lists those users (id, name) for the picker, since the internal-user list is Platform Owner only. The list filters by `assignee=me|none|<user id>`. A change records the new event `restaurant.assignee_changed {from, to}` (user IDs or null; doc 09 §4.4). `internal_restaurant_assignments` (D-08 access) is a different thing and stays unused while the mode is `all_restaurants`.
- **Display name** (≤ 120 characters, trimmed, not empty) is set at creation only (design note 6). Restaurant users edit contacts only; the description and branding come in T10.
- **Contacts (FR-2.1, D-44 basic fields):** migration adds doc 05 §3.2 `restaurant_profiles` without `social_links` (T10). Validation: `phone` and `whatsapp` per design note 7; `email` through `identity.ValidateEmail`; `address_line1`, `address_line2`, `locality` ≤ 200 characters; `city` ≤ 80, default `Bengaluru`; `pincode` `^[1-9][0-9]{5}$`; `maps_url` `https://` only, ≤ 500 characters. Every field optional. A change records `profile.updated {fields_changed}`; none of the values reaches a log or an event.
- **Columns:** migration 00008 adds `restaurants.assigned_to` and `created_by` only; each later column of doc 05 §3.2 arrives with the step that first uses it (doc 05's comment is updated to say so).
- **Owner invitation:** `POST /api/admin/restaurants/{rid}/owner-invitation {email, full_name}` creates an invited membership with the `owner` role and `is_owner = true`, a token and the email job, records `user.invited {invited_role: "owner", …}`; a pending one is replaced (its token expires, `auth_tokens.expired_at` set) when sent again; 409 `owner_exists` when an active Owner exists. An Owner invitation to a team or disabled email is suppressed like any other (design note 5). Accepting an Owner invitation takes the member lock and answers 409 `owner_exists` (membership stays invited) when an active Owner exists, so the unique index `one_owner_per_restaurant` is never the guard that fires.
- **Admin member endpoints** reuse `tenancy.Members` with an internal actor: `GET/POST /api/admin/restaurants/{rid}/members`, `PATCH/DELETE /api/admin/restaurants/{rid}/members/{mid}`; the Owner is changed only by the T5 ownership transfer.
- **Restaurant list:** `GET /api/admin/restaurants?assignee=&kind=&q=&cursor=` (q matches name or slug, case-insensitive, ≤ 100 characters), 50 per page, ordered by `created_at DESC, id`; cursor = base64url of `(created_at, id)`.
- **Shared front end:** `@menuly/dashboard-shell` exports `startDashboard({app, routes})` (the one `main`), `DashboardApp` (router + `AuthGate` + layout; replaces both `App.tsx`), `ShellLayout` (header with the app name, the restaurant name where one is open, navigation from the route table, account menu: language, "Set up two-step verification" → `/totp/enrol` for a restaurant user without a factor, logout) and `MembersPanel({rid, client: "restaurant" | "admin", canTransfer})`. The apps keep only their route tables and screens.
- **Restaurant dashboard routes:** `/` → the only restaurant, or the picker when there are several active memberships, or an empty state with no restaurant; `/r/:rid` → home (name, public address `https://{slug}.{domain}`, status); `/r/:rid/members` (shown with `members.manage`); `/r/:rid/contacts` (read for every role, editable with `profile.contacts.edit`); `/account`. A 404 or 403 `restaurant_access_closed` on a restaurant route returns to `/` with a notice.
- **Admin dashboard routes:** `/restaurants` (list with the filters; "Assigned to me" by default), `/restaurants/new`, `/restaurants/:rid` (sections: details and kind, slug with the history, contacts, assignee, Owner invitation and transfer, members), `/team` (Platform Owner), `/account`. A slug change asks for confirmation that names both hosts and says the old one redirects forever and can never be used again.
- **Seed (t15-3):** `menuly seed e2e` adds the retired slug `e2e-bistro-old` for E2E Bistro, sets E2E Cafe's assignee to the seeded Menuly Admin and gives both restaurants a profile row; idempotent as before.

## File structure

```text
infra/instance/bin/menuly-db-setup, menuly-env, menuly-deploy   # D-75 contract (Task 1)
infra/scripts/check.sh, test-menuly-env.sh, infra/README.md
services/api/internal/platform/db/db.go          # InRestaurantTx (Task 2)
services/api/migrations/00008_tenancy.sql        # columns, reserved_slugs, triggers, profiles, grants, policies
services/api/internal/tenancy/slug.go            # ValidateSlug, slug error mapping
services/api/internal/tenancy/restaurants.go     # Restaurants service
services/api/internal/tenancy/handlers_restaurants.go
services/api/internal/tenancy/hostcheck.go       # GET /internal/host-check
services/api/internal/tenancy/owner.go           # Owner invitation; accept guard hook
services/api/internal/tenancy/queries.sql, store/
services/api/internal/httpserver/server.go       # new routes
services/api/internal/audit/events.go            # restaurant.* , profile.updated
services/api/cmd/menuly/seed.go
services/api/openapi/openapi.yaml
packages/dashboard-shell/                        # startDashboard, DashboardApp, ShellLayout, MembersPanel
apps/admin-dashboard/src/{routes.tsx,restaurants/*,team/*,main.tsx}
apps/restaurant-dashboard/src/{routes.tsx,RestaurantHome.tsx,Picker.tsx,main.tsx}
packages/i18n/src/en.ts, kn.ts
dev/Caddyfile                                    # forward_auth to /internal/host-check, as production
e2e/journeys/{restaurant-onboarding,slug-change,admin-members,team}.spec.ts
docs 03, 04, 05, 06, 07 (D-105), 09, 12; infra/README.md
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1–3, **B** Tasks 4–6, **C** Tasks 7–8, **D** Tasks 9–11, then the build-phase end checks.

### Task 1: D-75 contract step

**Files:** Modify `infra/instance/bin/menuly-db-setup`, `menuly-env`, `menuly-deploy` (comment), `infra/scripts/check.sh`, `infra/scripts/test-menuly-env.sh`, `infra/README.md`, doc 05 §2, doc 10 (where they mention the line or `menuly.env`).

**Interfaces:** Produces: `pg_ident.conf` without `menuly menuly app_platform`; `pg_hba.conf` unchanged (the worker still maps to `app_platform`); `menuly-env` no longer writes `menuly.env` and deletes `/etc/menuly/menuly.env` when present.

Precondition (checked, recorded in Progress): production runs the T5 release (`5bfbc7b`, deployed 2026-12-16 per its check runs), so the switch-back target after T6 is a release whose API does not open `app_platform`.

- [ ] **Step 1: failing tests.** `check.sh`: the rendered `pg_ident.conf` of `menuly-db-setup` has no line mapping `menuly` to `app_platform` and still maps `menuly-worker` to it; `test-menuly-env.sh`: after a run, `menuly.env` does not exist, also when a stale one was there before, and `api.env`, `worker.env`, `migrate.env` are as before.
- [ ] **Step 2:** change the scripts → `make infra-check` PASS.
- [ ] **Step 3:** update `infra/README.md` (env files, switch-back note), doc 05 §2, doc 10.
- [ ] **Step 4:** commit `chore(infra): remove the API's app_platform mapping and menuly.env (D-75 contract)`; push.

### Task 2: Restaurant-scoped transactions

**Files:** Modify `services/api/internal/platform/db/db.go`, `db_test.go`; `services/api/internal/tenancy/members.go` (and every restaurant store call in `tenancy`).

**Interfaces:** Produces: `func InRestaurantTx(ctx context.Context, pool Beginner, scope Scope, fn func(pgx.Tx) error) error` — `ErrNoRestaurant` when `scope.RestaurantID == uuid.Nil`, otherwise `InTenantTx`. `var ErrNoRestaurant = errors.New("db: restaurant transaction needs a restaurant")`.

- [ ] **Step 1: failing tests.** `TestInRestaurantTxNeedsRestaurant` (a scope with only `UserID` → `ErrNoRestaurant`, fn not called; with `RestaurantID` → fn runs with `app.restaurant_id` set); `TestTenancyUsesRestaurantTx` (a source test: no `db.InTenantTx` call in `internal/tenancy` outside the functions listed as cross-restaurant reads, with the list in the test).
- [ ] **Step 2–3:** implement; switch `Members` to it → `make go-test` PASS.
- [ ] **Step 4:** commit `refactor(api): restaurant stores need a restaurant scope (t7-4)`; push.

### Task 3: Tenancy migration and slug rules

**Files:** Create `services/api/migrations/00008_tenancy.sql`, `services/api/internal/tenancy/slug.go`, `slug_test.go`, `slug_integration_test.go`. Modify `docs/05-database-design.md` §2, §3.2.

**Interfaces:**
- Produces (SQL): `restaurants.assigned_to uuid REFERENCES users(id)`, `restaurants.created_by uuid REFERENCES users(id)`; `reserved_slugs (slug text PRIMARY KEY, reason text)` seeded with doc 03 §4's 32 words (reason `doc 03 §4`); triggers `restaurants_slug_rules` and `restaurant_slug_history_no_reuse`; `restaurant_profiles` (doc 05 §3.2 without `social_links`, plus the column limits of the design notes) with RLS enabled, forced, `tenant_isolation`, `internal_read` (`app_internal_user_sees(restaurant_id)`), `migrator_all`, `readonly_read`; `internal_read` on `restaurant_slug_history`; grants to `app_tenant`: `INSERT` on `restaurants` and `UPDATE` only on its columns `display_name`, `slug`, `kind`, `assigned_to`, `updated_at`, `version` (doc 05 §2: never `status` or `dashboard_access`), `INSERT` on `restaurant_slug_history`, `SELECT, INSERT, UPDATE` on `restaurant_profiles`; `SELECT` on `reserved_slugs` to `app_tenant` and `app_readonly`. `make rlscheck` covers the new table.
- Produces (Go): `func ValidateSlug(s string) (string, error)` (trim, lower-case, `slugPattern` and 3–40; `ErrSlugInvalid`); `ErrSlugInvalid`, `ErrSlugReserved`, `ErrSlugTaken`, `ErrSlugUnchanged`; `func slugError(err error) error` mapping the trigger messages and the unique violation.
- [ ] **Step 1: failing tests.**
  - `TestValidateSlug`: table over `ab` (invalid), `abc`, 40 and 41 characters, `-ab`, `ab-`, `a--b`, `Ab C` → invalid, ` Cafe-1 ` → `cafe-1`, Unicode digits invalid.
  - `TestReservedSlugsMatchDoc03`: the seeded set equals the list parsed from doc 03 §4 item 5.
  - `TestRetiredSlugNeverReused`: restaurant A retires `old-a`; inserting or renaming B to `old-a` → `slug_taken`; renaming A back to `old-a` → `slug_taken`.
  - `TestConcurrentSlugClaimsOneWins`: 10 parallel creates of one slug → 1 success, 9 `ErrSlugTaken`; B renaming to X racing A retiring X, 20 rounds → never both committed.
  - `TestTenantCannotUpdateStatus`: `UPDATE restaurants SET status` or `dashboard_access` as `app_tenant` → permission denied.
  - `TestProfilesIsolation`: a tenant transaction for B reads no profile of A; `internal_read` follows the access mode.
- [ ] **Step 2–4:** `make migrate`, `make rlscheck`, `go test -race ./internal/tenancy/...` PASS; `make check`.
- [ ] **Step 5:** commit `feat(db): slug rules, reserved slugs and restaurant profiles (D-02)`; push.

### Task 4: Restaurants service and admin endpoints

**Files:** Create `services/api/internal/tenancy/restaurants.go`, `restaurants_integration_test.go`, `handlers_restaurants.go`, `handlers_restaurants_test.go`. Modify `authz/capabilities.go`, `roles.go`, `queries.sql`, `store/`, `httpserver/server.go`, `openapi.yaml`, `audit/events.go`, doc 04 §6.1 and §6.2 (the two rows), doc 09 §4.3, §4.4, §13 (F7), doc 03 §12, doc 06 row T10 (display name approval), doc 07 (D-105).

**Interfaces:**
- Consumes: `InRestaurantTx` (Task 2), `ValidateSlug`, `slugError` (Task 3).
- Produces `tenancy.Restaurants{Pool, Members *Members, Now}` with: `Create(ctx, actor uuid.UUID, in CreateInput) (Restaurant, error)`; `List(ctx, actor uuid.UUID, access string, f ListFilter) (page []RestaurantSummary, next string, err error)`; `Get(ctx, rid, actor uuid.UUID) (RestaurantDetail, error)`; `UpdateDetails(ctx, rid, actor uuid.UUID, in DetailsInput) (int32, error)`; `UpdateProfile(ctx, rid, actor uuid.UUID, in ProfileInput) (int32, error)`; `ChangeSlug(ctx, rid, actor uuid.UUID, slug string, version int32) (int32, error)`; `Assignees(ctx, actor uuid.UUID) ([]Assignee, error)`. `CreateInput{DisplayName, Slug, Kind string; AssignedTo *uuid.UUID; Profile ProfileInput; Owner *OwnerInput}`.
- Produces endpoints (admin group): `GET /api/admin/restaurants`, `POST /api/admin/restaurants` → 201, `GET /api/admin/restaurants/{rid}`, `PATCH /api/admin/restaurants/{rid}` `{kind?, assigned_to?, version}` (`display_name` refused: 422 `field_not_editable`), `PUT /api/admin/restaurants/{rid}/profile` (`restaurants.profile.edit`), `POST /api/admin/restaurants/{rid}/slug {slug, version}`, `GET /api/admin/assignees` — rules as in the design notes. Restaurant group: `GET /api/restaurants/{rid}` (`dashboard.view`) → `{id, display_name, slug, status, dashboard_access, public_url}`; `GET` and `PUT /api/restaurants/{rid}/profile` (`dashboard.view` to read, `profile.contacts.edit` to change; 403 `restaurant_read_only` on a read-only restaurant).
- Produces capabilities `profile.contacts.edit` (restaurant scope: Owner, Manager) and `restaurants.profile.edit` (internal: Platform Owner, Menuly Admin) in `authz` with their doc 04 §6 rows; `menuly migrate up` syncs them.
- Events: `restaurant.created {slug, kind}`, `restaurant.kind_changed {from, to}`, `restaurant.slug_changed {from, to}`, `restaurant.assignee_changed {from, to}`, `profile.updated {fields_changed}`; all restaurant events, actor kind `internal`, `source_app = admin`.
- [ ] **Step 1: failing tests.**
  - `TestCreateRestaurant`: name, slug, kind, contacts, assignee stored; `restaurant.created` recorded; `created_by` is the actor; reserved, taken, invalid slugs → 422 with the field codes; `kind` outside the four → 422.
  - `TestOnlyCreatorsCreate` (Support, Photographer → 403; a role with `restaurants.create` but not `tenancy.slug.change` → 403, through a test role; a restaurant user at `app.` → 404 for the path).
  - `TestChangeSlug`: history row, event, old slug refused afterwards; Menuly Admin allowed, Support → 403; stale `version` → 409.
  - `TestKindChangeRecordsEvent`, `TestAssigneeMustHoldAccessAll` (a Photographer or disabled user as assignee → 422 `assignee_invalid`), `TestProfileValidation` (each rule of the design notes; `fields_changed` lists only changed fields; no value in the event or the log line).
  - `TestRestaurantListFollowsAccessMode` (`all_restaurants`: every restaurant; `assigned_restaurants`: only assignments), `TestPhotographerCannotListRestaurants`, `TestListFiltersAndCursor` (assignee me/none/id, kind, `q`, 120 rows over 3 pages without repeats).
  - `TestRestaurantReadForMembers` (`GET /api/restaurants/{rid}`: Staff 200; a user of B → 404).
  - `TestContactsEditByRole`: Owner and Manager change contacts, Staff → 403, Menuly Admin through the admin route, Support → 403; `profile.updated` actor kind follows the actor; `TestDisplayNameNotEditable`; `TestNewCapabilitiesHaveMatrixRows` (the existing matrix test covers them).
- [ ] **Step 2–4:** PASS; `make go-lint`; sqlc; OpenAPI lint; the permission and isolation suites pick up the new routes.
- [ ] **Step 5:** commit `feat(api): restaurants, slugs, contacts and assignee for the team (D-02, D-40, D-105)`; push.

### Task 5: Host check

**Files:** Create `services/api/internal/tenancy/hostcheck.go`, `hostcheck_test.go`, `hostcheck_integration_test.go`. Modify `internal/authz/routes.go`, `access.go`, `access_test.go`, `queries.sql` (`app_public` read of current slug by retired slug), `httpserver/server.go`, `openapi.yaml`, `dev/Caddyfile`, `infra/scripts/check.sh`, `infra/README.md` (host check built in T6), doc 03 §7.3, doc 06 rows T6 and T12.

**Interfaces:** Produces a new access kind `authz.HostCheck` (with a required Reason): the peer (`RemoteAddr`) is loopback and the `Host` is a restaurant host (`httpx.GroupOf` → the slug group); `authz.Loopback` cannot serve it, since it checks that the `Host` is a loopback address and `forward_auth` sends the visitor's Host (doc 06 T12, T4 review). Produces `func NewHostCheck(domain string, q HostQuerier, log *slog.Logger) http.Handler` mounted at `GET /internal/host-check` with `authz.HostCheck`. Reads `Host` (the restaurant host Caddy forwards) and `X-Menuly-Original-URI`. Answers `200` (current slug), `301` with `Location` (retired), `404` (unknown, invalid host, or a host outside the domain); `Cache-Control: no-store`; logs `public.host_not_found {host_label, status}` on 404 (doc 09).

- [ ] **Step 1: failing tests.**
  - `TestHostCheck`: current → 200; retired → 301 `https://new.menuly.co.in/menu?x=1` for URI `/menu?x=1`; unknown → 404; `app.`, `admin.`, apex, a nested label → 404.
  - `TestHostCheckRedirectStaysOnDomain`: URIs `//evil.example/`, `/\evil`, `https://evil.example/`, `/%0d%0aSet-Cookie:x`, empty → `Location` is `https://new.menuly.co.in/` (or the path with one leading `/` and no control characters), never another host.
  - `TestHostCheckAccess`: a slug Host from a loopback peer → 200; a non-loopback peer → 404; Host `127.0.0.1`, `app.` or `admin.` → 404; `access_test.go` covers the new kind.
  - `check.sh`: no site of `infra/instance/Caddyfile` or `dev/Caddyfile` proxies `/internal/*`.
- [ ] **Step 2:** implement; `dev/Caddyfile` gets the same `forward_auth` block as `infra/instance/Caddyfile` → PASS; `make infra-check`.
- [ ] **Step 3:** commit `feat(api): host check redirects retired slugs permanently (D-02)`; push.

### Task 6: Owner invitation and the team's member management

**Files:** Create `services/api/internal/tenancy/owner.go`, `owner_integration_test.go`. Modify `members.go`, `handlers_members.go`, `handlers_members_test.go`, `internal/identity/` (the accept path, `jobs_integration_test.go`), `httpserver/server.go`, `openapi.yaml`, doc 03 §12.

**Interfaces:**
- Produces: `func (m *Members) InviteOwner(ctx, rid, actor uuid.UUID, in InviteInput) (Invitation, error)` (R6 suppression as `Invite`); endpoints `POST /api/admin/restaurants/{rid}/owner-invitation` (`restaurants.create`) and `GET/POST /api/admin/restaurants/{rid}/members`, `PATCH/DELETE /api/admin/restaurants/{rid}/members/{mid}` (`restaurants.members.manage`); `Create` (Task 4) calls `InviteOwner` in its transaction when `Owner` is set.
- Produces: the accept path locks the restaurant's members before activating an invited Owner membership and refuses with 409 `owner_exists` when an active Owner exists.
- [ ] **Step 1: failing tests.** `TestInviteOwnerCreatesInvitedOwner`, `TestInviteOwnerRefusedWithActiveOwner`, `TestInviteOwnerAgainReplacesToken` (the old token stops working, `expired_at` set; the case is added to `identity/jobs_integration_test.go`'s list of paths that end a token early, REVIEW.md item 6), `TestOwnerInvitationAcceptWithActiveOwnerRefused`, `TestConcurrentOwnerAcceptsOneOwner`, `TestTeamManagesMembers` (Menuly Admin invites, changes and removes Managers and Staff; never the Owner: 403 `owner_protected`), `TestTeamInviteToTeamEmailSuppressed` (Owner and admin member invitations: 201, nothing written, `user.invite_suppressed` logged), `TestSupportCannotManageMembers` (403), `TestCreateWithOwnerOneTransaction` (a failing email enqueue leaves no restaurant).
- [ ] **Step 2–4:** PASS; lint; OpenAPI lint.
- [ ] **Step 5:** commit `feat(api): Owner invitation and member management by the team (D-41, D-101 e)`; push.

### Task 7: Seed data

**Files:** Modify `services/api/cmd/menuly/seed.go`, `seed_test.go`.

**Interfaces:** Produces the seed additions of the design notes (retired slug `e2e-bistro-old`, assignee, profiles).

- [ ] **Step 1: failing test.** `TestSeedIdempotent` extended: the history row, the assignee and both profiles exist once after two runs.
- [ ] **Step 2–3:** PASS; commit `feat(api): seed slug history, assignee and profiles (t15-3)`; push.

### Task 8: `@menuly/dashboard-shell`

**Files:** Create `packages/dashboard-shell/{package.json,tsconfig.json,src/index.ts,src/startDashboard.tsx,src/DashboardApp.tsx,src/ShellLayout.tsx,src/AccountScreen.tsx,src/MembersPanel.tsx,src/shell.test.tsx,src/members.test.tsx}`. Modify `apps/*/src/{main.tsx,App.tsx→routes.tsx,Home.tsx}`, `packages/api-client` (regenerate), `packages/i18n/src/en.ts`, `kn.ts`, knip config.

**Interfaces:**
- Produces: `startDashboard(opts: {app: "admin" | "restaurant"; routes: ShellRoute[]}): void`; `type ShellRoute = {path: string; element: ReactNode; navKey?: keyof typeof en; capability?: string; scope?: "restaurant" | "internal"}` (nav shows a route only when the session holds the capability, for the open restaurant when `scope` is `restaurant`); `MembersPanel({rid, api: "restaurant" | "admin", canTransfer})`: list with invited members under the typed name, invite form (role Manager or Staff), role change, remove with confirmation, and for `canTransfer` the ownership transfer form (evidence ≤ 2,000 characters).
- [ ] **Step 1: failing tests.** `one main for both apps` (both `main.tsx` call only `startDashboard`; neither app has its own `App.tsx` or `Home.tsx`); `nav hides a route without its capability`; `account menu links to /totp/enrol only for a restaurant user without a factor`; `members panel shows the Owner without change or remove controls`; `invite errors map by field`; `members panel renders loading, empty and error states`; `kannada.test.ts` covers the new keys.
- [ ] **Step 2–4:** `pnpm check` PASS. Claude writes the Kannada in this task.
- [ ] **Step 5:** commit `feat(web): shared dashboard shell and member screens`; push.

### Task 9: Restaurant dashboard shell

**Files:** Create `apps/restaurant-dashboard/src/{routes.tsx,Picker.tsx,RestaurantHome.tsx,MembersRoute.tsx,ContactsRoute.tsx,*.test.tsx}` (the contacts form is a shared `ContactsForm` in `@menuly/dashboard-shell`, used by the admin page too). Modify `en.ts`, `kn.ts`.

**Interfaces:** Consumes `startDashboard`, `MembersPanel` (Task 8), `GET /api/restaurants/{rid}` (Task 4). Routes as in the design notes.

- [ ] **Step 1: failing tests.** `restaurant home links to /totp/enrol for a user without a factor` (doc 06: "a link from Home"); `single membership opens its restaurant`; `several memberships show the picker`; `no membership shows the empty state`; `shell returns to the picker on 404` (with a notice); `Staff sees no Members link`; `home shows the public address`; `Staff sees contacts read-only`; `contacts form adds +91 and shows field errors`.
- [ ] **Step 2–4:** `pnpm check` PASS; Kannada by Claude.
- [ ] **Step 5:** commit `feat(web): restaurant dashboard shell`; push.

### Task 10: Admin dashboard shell

**Files:** Create `apps/admin-dashboard/src/{routes.tsx,restaurants/{List,Create,Detail,SlugSection,ContactsSection,OwnerSection}.tsx,team/{TeamList,TeamInvite}.tsx,*.test.tsx}`. Modify `en.ts`, `kn.ts`.

**Interfaces:** Consumes the Task 4 and Task 6 endpoints, T5's internal-user endpoints, `MembersPanel`.

- [ ] **Step 1: failing tests.** `list defaults to assigned to me and filters by kind`; `create shows slug field errors` (`slug_reserved`, `slug_taken`, `slug_invalid`); `create with and without an Owner`; `display name is shown, not editable`; `slug change needs confirmation naming both hosts`; `version conflict shows reload guidance`; `Owner section offers Invite, then Send again after expiry, none with an active Owner`; `team screens only for holders of internal.users.manage`; `team: 409 platform_owner_minimum shown`; `TOTP reset asks for the verification method`.
- [ ] **Step 2–4:** `pnpm check` PASS; Kannada by Claude.
- [ ] **Step 5:** commit `feat(web): admin dashboard shell: restaurants, slugs, members and team`; push.

### Task 11: Journeys

**Files:** Create `e2e/journeys/{restaurant-onboarding,slug-change,admin-members,team}.spec.ts`. Modify `e2e/global-setup.ts` if hosts are added (`new-cafe.menuly.localhost`, `e2e-bistro-old.menuly.localhost` in `/etc/hosts` and `browser.yml`'s hosts step — not a release or deploy workflow).

Journeys (axe on every screen, WCAG 2.1 A and AA):
- `restaurant-onboarding`: a Menuly Admin creates `new-cafe` with an Owner → Mailpit → the Owner accepts and lands on the restaurant home → invites a Manager in the UI → the Manager accepts and invites Staff and changes the restaurant's phone → the Staff user sees no Members link and the new phone read-only.
- `slug-change`: the Menuly Admin renames E2E Bistro; `https://e2e-bistro-old.menuly.localhost/` and the previous slug both answer 301 to the new host through Caddy; creating a restaurant with the old slug shows `slug_taken` on the field.
- `admin-members`: the Menuly Admin invites Staff to E2E Cafe from the admin page; the Owner row has no controls; Support sees no member controls.
- `team`: the Platform Owner invites a Support user, changes the role, disables a user; the second Platform Owner cannot be disabled when only two exist.
- [ ] **Step 1:** write the journeys → `make e2e` FAIL where wiring is missing.
- [ ] **Step 2:** wire until `make e2e` passes (Chromium here; Firefox and WebKit in CI, reported as such).
- [ ] **Step 3:** commit `test(e2e): onboarding, slug change, member and team journeys`; push.

### Build-phase end checks

- [x] `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16): passed after Task 11.
- [x] `make migrate` and `make rlscheck` on a fresh local database (migrations 1–8 and River applied, `rlscheck: schema "public" OK`); `go test -race -count=1 ./...` with `MENULY_TEST_DATABASE_URL` ran inside `make check`.
- [x] `make infra-check`: passed ("infra checks passed").
- [x] `make e2e` equivalent: 24 passed on Chromium (desktop and 360 px), T5's journeys included; Firefox and WebKit not run here.
- [ ] Doc 00 §0 untouched until the close; docs 03, 04, 05, 06, 07, 09, 12 updated in the tasks that change the behaviour.

## Exit check (doc 06 T6) and evidence

| Item | Evidence (filled in during the build) |
|---|---|
| Admin creates a restaurant with `kind` and slug (Menuly Admin) | `TestCreateRestaurant`, `TestOnlyCreatorsCreate`; journey `restaurant-onboarding` |
| Slug change with permanent redirect and no reuse | `TestChangeSlug`, `TestRetiredSlugNeverReused`, `TestHostCheck`; journey `slug-change` |
| Reserved-word check | `TestReservedSlugsMatchDoc03`, `TestCreateRestaurant` |
| Invites Owner; Owner accepts | Task 6 tests; journey `restaurant-onboarding` |
| Owner or Manager invites Managers and Staff | T5 Task 12 tests; journey `restaurant-onboarding` |
| Contacts edited by the team, the Owner and Managers (founder, D-105) | `TestContactsEditByRole`; journey `restaurant-onboarding` |
| Restaurant assignee (D-40) | `TestAssigneeMustHoldAccessAll`, `TestListFiltersAndCursor` |
| Admin and restaurant dashboard shells | Task 8–10 tests; journeys |
| D-75 contract step | `check.sh`, `test-menuly-env.sh` (Task 1); the deploy itself not run (founder) |
| Member management by the Platform Owner and Menuly Admin (D-101 (e)) | `TestTeamManagesMembers`; journey `admin-members` |
| Restaurant stores take a scope with `RestaurantID` | `TestInRestaurantTxNeedsRestaurant`, `TestTenancyUsesRestaurantTx` |
| Seed writes slug history | `TestSeedIdempotent` |
| One shared `App`, `Home` and `main` | `one main for both apps` |
| Link from Home to `/totp/enrol` | `restaurant home links to /totp/enrol …`, `account menu links to /totp/enrol …` |
| Isolation and permission suites green | `TestPermissionSuite`, `TestIsolationSuite`, `TestEveryRouteHasARule`, `TestProfilesIsolation` |

Not verifiable here: the `pg_ident.conf` change and the deleted `menuly.env` on the instance, the redirect on a real restaurant host with an on-demand certificate (T14 rehearsal).

## Progress

| Task | State | Commit |
|---|---|---|
| Plan | approved by the founder (2026-12-16); spec review done (1 High, 3 Medium, 6 Low: applied or answered, design notes 5–8) | `a1ccdb9`, `2989d60` |
| 1 D-75 contract step | done; precondition checked: the T5 release `5bfbc7b` was deployed (Deploy check run, 2026-12-15 18:03 UTC); `test-db-setup.sh` and `test-menuly-env.sh` failed first, now pass; `make infra-check` and `make check` pass; the instance-side effect is not run (founder deploys) | `5278f87` |
| 2 Restaurant-scoped transactions | done; `TestInRestaurantTxNeedsRestaurant` and `TestTenancyUsesRestaurantTx` failed first, now pass; `go test -race -count=1 ./...` (local PostgreSQL 16) and `make check` pass | `1b8ebf3` |
| 3 Tenancy migration and slug rules | done; every Task 3 test failed first (missing migration and functions), now pass; `make migrate`, `make rlscheck`, `go test -race -count=1 ./...` (local PostgreSQL 16) and `make check` pass. Rulings: `INSERT` on `restaurants` is column-level (`id, slug, display_name, kind, assigned_to, created_by`) so a tenant never inserts `status` or `dashboard_access`; the T4 test `TestTenantCannotWriteOtherRestaurantsEvents` now tries `status` for its "no UPDATE grant" case, because `display_name` is now granted; `restaurants_slug_rules` also refuses a slug another restaurant holds now (`slug_taken`), so a rename racing a retirement fails cleanly instead of deadlocking on the unique index | `2ae25e5` |
| 4 Restaurants service and admin endpoints | done; the Task 4 tests failed first (routes missing from the contract, undefined capabilities and `ProfileInput`, unregistered events), now pass; `TestSlugErrorMapping` and `TestConcurrentSlugSwapIsRefusedNotAnError` were seen failing with the deadlock mapping off (a 500 and an unmapped `40P01`); `FuzzValidateProfile` ran 15 s clean; `go test -race -count=1 ./...` (local PostgreSQL 16), `make go-lint` and `pnpm openapi:lint` pass. Rulings: (1) field errors use the existing `errors` map of the `Problem` schema (`errors.slug = slug_taken`) under the problem code `validation`, not the array of the plan text, so the contract stays one shape; (2) `Restaurants.List` reads the access mode itself (no `access` parameter), so a caller cannot pass a wrong one; (3) `CreateInput` has no `Owner` field yet: Task 6 adds it with `InviteOwner`, so Task 4 holds no dead code; (4) a deadlock (`40P01`) between two slug changes that swap slugs is mapped to `slug_taken`, the answer either would get when run alone; (5) the first save of a profile counts every non-empty field as changed, `city` included; (6) `PUT` of a profile and `PATCH` of details answer `{version}` (and `id`), not the new body; the dashboard reloads; (7) `List` and `Assignees` are listed in `crossRestaurantReads` (scope test) with reasons; (8) D-105 is written in the register as Confirmed (founder, 2026-12-16, design notes 1, 6, 7, 8); the host check (note 2) is a Task 5 doc change | `5ce7b50` |
| 5 Host check | done; the Task 5 tests failed first (`NewHostCheck`, `HostStore`, `authz.HostCheck` and `WithDomain` undefined); `FuzzHostCheckLocation` found a backslash late in the path (kept as a regression in `testdata`, backslashes now refused) and ran 25 s clean after; the new jq check of `check.sh` was seen catching a proxy of `/internal/*` and a catch-all `reverse_proxy`; real Caddy (`dev/Caddyfile`) in front of the built API and a migrated, seeded database: retired slug 301 with path, query and port kept, current slug 200, unknown 404, `//evil.example/` redirected to the root, `test-a` still served (manual smoke, not `make e2e`); `make infra-check`, `make go-lint`, `go test -race -count=1 ./...` and `pnpm openapi:lint` pass. Rulings: (1) the guard is `httpx.HostCheckOnly(domain, h)` beside `LoopbackOnly`; `Routes.WithDomain` gives a host-independent table its domain; (2) a port in the `Host` (local development) is kept in the redirect, digits only; (3) no cache: a slug change must redirect at once and the lookup is one indexed query; (4) a path with a backslash anywhere, a space, a control or non-ASCII byte, or over 2048 bytes redirects to the root; (5) `public.host_not_found` is registered as a class B event (the plan did not list `audit/events.go`); (6) `dev/Caddyfile` gets a wildcard site `*.menuly.localhost:8443` that answers a current slug with a one-line page until T12; (7) the access tests are in `hostcheck_access_test.go`, not `access_test.go`; (8) doc 03 §7.3, doc 06 rows T6 and T12 and `infra/README.md` say the host check is built in T6 | `3b6c27b` |
| 6 Owner invitation and the team's member management | done; the Task 6 tests failed first (`Restaurants.Members`, `OwnerInput` undefined, then missing routes); the accept guard and the invite guard were each switched off and the tests then failed (a 500 from the unique index `one_owner_per_restaurant`, and a 201); `go test -race -count=1 ./...` (local PostgreSQL 16), `make go-lint`, `pnpm openapi:lint` pass. Rulings: (1) `Members.Invite` and `InviteOwner` share one body, `inviteIn`, which `Restaurants.Create` calls inside its own transaction, so a failing email queue leaves no restaurant (`TestCreateWithOwnerRollsBackWhenTheEmailCannotBeQueued`); (2) `owner_exists` is checked before the email is looked at, so its answer says nothing about the address; the replacement of a pending Owner invitation of another person (membership removed, Owner flag cleared, link ended) happens after the suppression check, so a suppressed invitation writes nothing; (3) an active member invited as Owner is `already_member`: ownership moves only by transfer; (4) the accept of an Owner invitation answers 409 `owner_exists` and releases its attempt, so a right token that is refused is not a failed attempt; (5) a bad Owner email or name at creation is 422 `owner_email` or `owner_full_name` `invalid`; (6) the test that cut-short Owner invitations are not recorded as lapsed is in `owner_integration_test.go` (only the tenancy service creates an Owner invitation), next to the member-invitation cases of `handlers_members_test.go`; (7) doc 04 §7 gets invariant 25 (an Owner invitation never makes a second Owner, at most one pending) | `d37edd3` |
| 7 Seed data | done; the extended `TestSeedIdempotent` failed first (no history row, assignee or profiles), now passes; `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16) passes. Ruling: the assignee is set only while `assigned_to` is empty, so a second run never overwrites a change made in the dashboard | `8ca5138` |
| 8 `@menuly/dashboard-shell` | done: the shell and members tests (19) failed first (modules missing), now pass; `pnpm check` passes (one run failed on an existing auth-ui invitation test that reads `window.location.hash`; it passed 6 of 6 alone and on the rerun, so it looks like a timing flake). The full `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16) passes after the Go change (run again after the founder stopped the first one). Not run: `make e2e` (Task 11). Rulings: (1) `Session` gains a required `totp_enrolled` (Go test `TestSessionReportsTOTPEnrolment` failed first) because the account menu and Home must know whether a restaurant user has a factor; (2) the member endpoints answer 400 without a field, so the invite form checks email and name itself and maps only `already_member` to the email field; (3) `@menuly/auth-ui` exports `Field` (with an `error` prop), `FormError` and `./testing`; (4) the shared `Home` shows the two-step link, so Task 9's Home test only has to render it | `3866310` |
| 9 Restaurant dashboard shell | done; the 15 route tests of the app and the 6 `ContactsForm` tests failed first (the app still showed the shared Home, `ContactsForm` missing), now pass; `pnpm check` and the full `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16) pass. Not run: `make e2e` (Task 11); the screens were not opened in a browser at 360 px, tablet and desktop widths or in Kannada yet (the Task 11 journeys run axe on them; the visual check of both dashboards is made once, with Task 10's screens, before the build-phase end checks). Rulings: (1) every `/r/:rid` screen is wrapped in `RestaurantRoute`, which reads `GET /api/restaurants/{rid}` first; on 404 or 403 `restaurant_access_closed` it reads the session again and then goes to `/` with `state.closed`, and `Start` never opens a restaurant by itself while `closed` is set, so a stale session cannot loop (`a single remaining membership is not opened again after a 404`); the wrapper is keyed by `rid`, so a switch never shows the previous restaurant; (2) `ContactsForm` is in `@menuly/dashboard-shell` with `api: "restaurant" | "admin"` for Task 10; a number is shown without `+91` and sent with it (an input that already starts with `+91` is kept), the country code is never doubled; (3) the form is offered only with `profile.contacts.edit` and a restaurant with `dashboard_access = full`, otherwise the details are read-only (the server still refuses); (4) field errors come from the `errors` map of a 422 (`invalid` per field) and map to one message per field kind, a stale `version` reloads the details and says so; (5) `Outcome` gained `errors` and `outcome` is exported from `membersApi.ts` for `contactsApi.ts`; `NavLink` has `end`, so Home is not marked current on every page; (6) `@menuly/dashboard-shell/testing` exports the test kit (`sessionOf`, `membership`, …) for the apps' tests; the app got `@menuly/auth-ui` and `@testing-library/react` as dev dependencies | `848bba2` |
| 10 Admin dashboard shell | done; the 29 new admin tests (restaurants, create, owner section, team) and the shell test `a page without its capability shows the forbidden page` failed first (screens and guard missing), now pass (admin app 30, shell 26 tests); `pnpm check` and the full `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16) pass. Not run: `make e2e` (Task 11); the screens were not opened in a browser at 360 px, tablet and desktop widths or in Kannada (to do with the journeys in Task 11, before the build-phase end checks). Rulings: (1) the member list carries no invitation expiry, so the Owner section offers "Send again" for every pending Owner invitation, not only an expired one (the API starts a new link and ends the earlier one, so it is always safe); the form is prefilled with the pending invitee and a changed address invites someone else; (2) the create form takes name, slug, kind, assignee and the optional Owner; the contacts are edited on the restaurant page right after creation with the shared `ContactsForm` (the API accepts them at creation, the screen does not ask twice); (3) `DashboardApp` now guards every route that has a capability (`Guarded`, `holds` moved to `access.ts`): a user without it sees "You are not allowed to open this page" instead of a screen whose requests the server refuses; for a restaurant route the capability is the one of the restaurant in the path; (4) the team list changes a role by replacing the roles with the one chosen, shows a blank choice for a user with several roles, and hides Disable and Reset on the user's own row (the server refuses both for oneself); (5) the Owner and member sections show only with `restaurants.members.manage`, the Owner form also needs `restaurants.create`; after an Owner transfer in the member panel the Owner line updates on the next load of the page; (6) the list's search runs on submit, the assignee filter defaults to `me` and `Everyone` sends no `assignee`; (7) `seen.search` was added to the auth-ui test helper so tests can check query strings; the admin app got `@menuly/auth-ui` and `@testing-library/react` as dev dependencies | `31f3a46` |
| 11 Journeys | done; the four new journeys (`restaurant-onboarding`, `slug-change`, `admin-members`, `team`) were written first and failed where wiring was missing (a mailbox cleared too early, hosts named with the local port, an ambiguous `Role` label: my errors, fixed); `make e2e` equivalent on this container (Chromium, desktop and 360 px, every journey including T5's, axe WCAG 2.0/2.1 A and AA on every screen): **24 passed** (12 journeys × 2 viewports). Not run: Firefox and WebKit (not installed here; CI `browser.yml` runs them on the pull request). Mailpit v1.34.1 came from the GitHub release (no docker daemon here; its checksum was not verified: the release has no `checksums.txt` at the URL tried); hosts were added to this container's `/etc/hosts`. What the run found and fixed: (1) T5's journeys expected the old start heading and `/` after login: `expectHome` now checks the shell (navigation, account link) and the landing heading (the restaurant's name, the picker, or `Restaurants`); the identity check of `cookie-tossing` and `ui-language` moved from "Signed in as" to the account screen and the Kannada shell; (2) axe `scrollable-region-focusable` on 360 px: tables scroll inside `TableRegion`, a focusable region with a name (unit test `the table scrolls inside a named region…`, seen failing without it); (3) an empty `<nav>` on `/account`: the landmark is rendered only with links (unit test, seen failing without it); (4) `resetState` now also restores restaurants, slugs and slug history, kinds, assignees, contacts and internal role assignments (the `team` journey changes a role; the next journey saw it), with the slug triggers off only while the slugs are put back. Rulings: (1) the journeys reach the restaurant hosts with the browser, which resolves `*.localhost` itself, and check the first answer is a 301 and the final URL keeps path and query; `browser.yml`'s hosts step lists the three slugs for WebKit; (2) `global-setup.ts` is unchanged (its host check stays at the three hosts). Seen: screenshots of the restaurant home, contacts, members, admin list, restaurant page and team at 360 px and desktop, English and Kannada (not committed); no overflow of the page, wide tables scroll inside their region; the tablet width and Firefox and WebKit not looked at | `d78c083` |

## Handoff

- **Goal:** T6 tenancy and admin shell (doc 06 row T6).
- **Status:** build rounds A, B and C done. Round A: Task 1 `5278f87`, Task 2 `1b8ebf3`, Task 3 `2ae25e5`. Round B: Task 4 `5ce7b50`, Task 5 `3b6c27b`, Task 6 `d37edd3`. Round C: Task 7 `8ca5138`, Task 8 `3866310` (each followed by a docs commit that records its hash; Task 8's end-of-task check is recorded in `bcd8d10`). Tasks 9–11 not started (round D); the review phase comes after Task 11.
- **Files changed (round C):** Task 7: `services/api/cmd/menuly/{seed.go,seed_test.go}`. Task 8: `services/api/internal/identity/{handlers_auth.go,handlers_auth_test.go}` and `services/api/openapi/openapi.yaml` (the session answers `totp_enrolled`), `packages/api-client/src/schema.d.ts` (regenerated), `packages/auth-ui/{package.json,src/Field.tsx,src/index.ts,src/testing.tsx}`, `packages/i18n/src/{en.ts,kn.ts}` (the `shell.*` and `members.*` keys, Kannada written by Claude), new `packages/dashboard-shell/` (`startDashboard`, `DashboardApp`, `ShellLayout`, `AccountScreen`, `Home`, `TwoStepLink`, `MembersPanel`, `TransferForm`, `membersApi`, `session`, `routes`, `shell.css`, tests, `testkit.tsx`), both apps (`main.tsx` and `routes.tsx` only; `App.tsx`, `Home.tsx`, `App.test.tsx` deleted; each has a small `routes.test.tsx`), `docs/03-system-architecture.md` (package list), this plan.
- **What Tasks 9 to 11 get from round C:** `ShellRoute = {path, element, navKey?, capability?, scope?}` (a path with `:rid` is restaurant scope unless `scope` says otherwise; the nav lists a route only when the open restaurant's membership, or the internal capabilities, hold the capability); `DashboardApp` already routes `/account` and a not-found page, so the apps do not; the apps' `routes.tsx` is `[{path: "/", element: <Home />}]` for Tasks 9 and 10 to replace; the shared `Home` already shows the `/totp/enrol` link through `TwoStepLink` (Task 9's `RestaurantHome` renders `TwoStepLink` too); `MembersPanel({rid, api, canTransfer})` takes its client from `useAuth()` and has the loading, empty and error states, invite form, role change, removal with confirmation and the ownership transfer; `useSession()` gives `{session, client}`; `@menuly/auth-ui` exports `Field` (with an `error` prop that sets `aria-invalid` and `aria-describedby`), `FormError`, `useAuth` and, from `@menuly/auth-ui/testing`, `scripted`, `problem`, `renderAt`, `signedIn`; `ContactsForm` is not built yet (Task 9 creates it in the shell package, Task 10 reuses it).
- **Decisions made:** none by the founder this round. Rulings are in the Progress table, rows 7 and 8. The ones Tasks 9 to 11 depend on: the session response has a required `totp_enrolled`; the member endpoints answer 400 without a field name, so forms check input themselves and only `already_member` is mapped to a field (email); the seed sets an assignee only while `assigned_to` is empty.
- **Questions for the founder:** none.
- **Commands and tests run:** Task 7: `TestSeedIdempotent` failed first, then passed; `make check` passed. Task 8: the Go test `TestSessionReportsTOTPEnrolment` and the 19 shell and member tests were seen failing first; one deliberate break of the Owner guard made `members panel shows the Owner without change or remove controls` fail; `go test ./internal/identity/` passed; `pnpm check` passed; the full `make check` (with `MENULY_TEST_DATABASE_URL`, local PostgreSQL 16, the database tests with `-race`) passed on the second run (the founder stopped the first one; two leftover `menuly_t_*` databases were dropped before it). Not run: `make e2e`, `make migrate` and `make rlscheck` (no migration changed), `make infra-check` (no infra change this round), Firefox and WebKit, PostgreSQL 17.
- **Review results:** none yet (the review phase comes after Task 11).
- **Open issues and known limits:** CI is not checked: GitHub shows no workflow runs for pushes to this branch (they run on a pull request), so the first CI result comes with the founder's pull request. After the next deploy, a switch back to the T4 release is impossible (its API opens `app_platform`). The plan's Task 1 text gives the T5 deploy date as 2026-12-16; it was 2026-12-15 18:03 UTC (fix when the plan is next edited). Known limits of Task 4: the first save of a profile lists every non-empty field, `city` included, in `profile.updated`; an `Owner` invitation to an active member of the restaurant is 409 `already_member`. `dev/Caddyfile` answers a current slug with a one-line page until T12. One existing test, `invitation > asks for a password only for a new user, and posts the token and language` in `packages/auth-ui/src/auth.test.tsx`, failed once under `pnpm check` (it expects `window.location.hash` to be empty at once) and passed in six isolated runs and on the rerun: a timing flake that predates this round; if it fails again, make the test wait for the hash instead of reading it at once. Task 8 added no end-to-end run: the shell has not been seen in a browser or under axe yet (Task 11).
- **Traps found:**
  - A helper that calls `t.Fatalf` (such as `e.send`, through `openapitest.Check`) ends only the goroutine that called it; a test that waits for that goroutine's result then hangs. In goroutines, report a sentinel with a `defer` (see `TestConcurrentSlugSwapIsRefusedNotAnError`) or use `acceptRaw`.
  - A background `go test` run reads the tree while it is edited: a half-finished edit gave failures in three packages that were not real. Do not edit Go files while a background run is going.
  - A killed or interrupted test run leaves `menuly_t_*` databases; drop them (`DROP DATABASE … WITH (FORCE)`) before the next run.
  - Two restaurants that swap slugs at once deadlock on the slug advisory locks (SQLSTATE `40P01`); `slugError` maps it to `slug_taken`.
  - `forward_auth` sends the visitor's `Host`, with the port in local development, and Caddy decodes `//evil.example/` in the original URI before the API sees it.
  - `sqlc` rewrites `''` in a query comment to a typographic quote in the generated Go; write "empty" instead.
  - This container's local PostgreSQL 16 needs a superuser role for `MENULY_TEST_DATABASE_URL`; a new container needs one created again (`sudo -u postgres psql`, a random password, nothing committed; this session kept the URL in a file in the scratchpad). A worker restart stops PostgreSQL (`sudo pg_ctlcluster 16 main start`).
  - `pnpm install --offline` fails for a new workspace package; run `pnpm install` (the registry is allowed). A new package's exports that nothing uses are reported by knip, so keep helpers unexported or consumed.
  - A test that must read an app's source files uses `import.meta.glob(..., {query: "?raw"})`; there is no `@types/node`.
  - `menuly seed e2e` assumes a throwaway database: after the slug-change journey renames E2E Bistro, a second seed on the same database fails on the retired slug. `make e2e` builds a fresh database each run.
- **Lessons:** proposed for the founder's approval, none applied. (1) A `REVIEW.md` line: a test helper that can call `t.Fatalf` is never called from a goroutine the test waits on without a sentinel. (2) A `REVIEW.md` line: an internal route that must answer only the instance checks the TCP peer (`RemoteAddr`) and the `Host` together; neither a forwarded header nor the `Host` alone proves the caller. (3) `make infra-check` now fails when a Caddyfile site would proxy `/internal/*`; no further rule needed. (4) A contract field that a screen needs (here `totp_enrolled`) is found while writing that screen's tests; a plan for a screen step could list "what the screen must know" against the session and endpoint schemas before the tasks start.
- **Next action:** build round D (Tasks 9–11: restaurant shell, admin shell, journeys with `make e2e`) on Sonnet at `high`: `/clear`, `/start T6`.
