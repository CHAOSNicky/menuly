# T5 Identity, 2FA and capability authorization: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:subagent-driven-development (CLAUDE.md: T5 is a subagent-driven step). The session builds on Opus at `medium`; implementer subagents use Sonnet 5.5 or better, never Haiku; `security-reviewer` and `spec-reviewer` start **without** a model. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** email and password login for both dashboards, with server-side sessions in separate host-only cookies, CSRF and Host checks, password reset, invitations, TOTP (mandatory for the Menuly team, optional for restaurant users), the seeded roles and capabilities, the Owner protected from Managers, the Platform Owner recovery procedure, the `i18n` package and the first Playwright journeys. The API stops holding `app_platform`.

**Architecture:** the Go modules `identity` (users, sessions, passwords, tokens, TOTP, recovery codes, invitations), `authz` (capability registry, system roles, the route table and access checks), `tenancy` (memberships, internal access) and `notify` (email by River job). Every request is classified by its Host into a route group; the session cookie of that group authenticates it; unsafe methods need the exact Origin, the custom header and the CSRF token; restaurant routes resolve the tenant from the database and check one capability. The API connects as `app_tenant` and `app_public` only: lookups that span restaurants have their own RLS policies keyed on `app.user_id`. The front ends share `@menuly/i18n`, `@menuly/api-client` and `@menuly/auth-ui`.

**Tech stack:** Go 1.27.5, `chi` v5, `pgx/v5`, `sqlc`, `goose`, River; new Go dependencies: `golang.org/x/crypto` (argon2id, HKDF), a maintained RFC 6238 TOTP library, a maintained QR library (SVG output; T12 reuses it), `github.com/aws/aws-sdk-go-v2/service/sesv2` with its `config`; React 19 + TypeScript, `react-router` (both dashboards), `openapi-typescript` and `openapi-fetch` (generated client), Playwright with `@axe-core/playwright`; Caddy (the binary `make infra-check` already uses) as the local HTTPS front.

**Spec:** doc 06 row T5; doc 03 §4 (hosts, cookies, CSRF, CORS, Host validation), §5, §6, §6.1, §6.2, §10 (security design), §12 (auth endpoints), §13 (i18n); doc 04 §6 (permission matrix), §7 invariants 12, 17, 21, 22; doc 05 §2, §3.1, §3.2 (`restaurant_memberships`, `internal_restaurant_assignments`), §6 (sessions and tokens purged 30 days after expiry); doc 09 §4.4 (onboarding and access events), §5.2 (logs); doc 12 §2 security checklist (TOTP, sessions, cookies, CSRF, duplicate cookies, cookie tossing); doc 13 §2.7 (T5 row), §3.10, §4 (T5 row); PRD E1 (FR-1.1 to FR-1.12 and its acceptance criteria); D-01, D-06, D-07, D-08, D-09, D-28, D-36, D-41, D-41a, D-50, **D-100**; the T4 handoff ("For the T5 plan", "Carried").

## Global Constraints

- The repository is public: no secrets, keys or personal details. Test values are obvious placeholders (`CHANGE_ME…`, `owner@example.test`, `00000000-…`). Never the names or emails of real people, the second Platform Owner included (D-50).
- **D-100 limits:** admin session idle 2 h, absolute 12 h; restaurant session idle 7 days, absolute 30 days; password reset link 60 min; invitation link 7 days; per account 5 failed logins in 15 min → refused for 15 min; per IP 30 failed logins in 15 min → refused for 15 min; failed TOTP and recovery codes count towards the same per-account limit. They are constants in one file (`identity/limits.go`) with doc references, never scattered literals.
- **Cookies:** `__Host-menuly_app` (restaurant) and `__Host-menuly_admin` (internal); `Secure`, `HttpOnly`, `Path=/`, no `Domain`; `SameSite=Lax` for `app`, `SameSite=Strict` for `admin` (doc 03 §4 item 3a **[R]**); never `SameSite=None`. A request with more than one cookie of a `__Host-menuly_*` name is unauthenticated and logged (doc 12).
- **CSRF on every unsafe method** (`POST`, `PUT`, `PATCH`, `DELETE`): exact `Origin` equal to the group's origin (`https://app.<domain>`, `https://admin.<domain>`; locally with the dev port), header `X-Menuly-CSRF` present and equal to the session's token, compared in constant time. Pre-session unsafe endpoints (login, reset, invitation accept) check Origin and the header (value `1`), since no session exists yet. No `Access-Control-Allow-*` header is ever sent (doc 03 §4 item 3c).
- **No token in a URL** query or path (doc 06 T5 row). Email links carry the token in the fragment (`https://app.<domain>/invite#token=…`, `/reset#token=…`); the page posts it in the JSON body. Doc 03 §12's `POST /api/auth/invitations/{token}/accept` becomes `POST /api/auth/invitations/accept` with the token in the body.
- **Never logged** (doc 03 §10, doc 09 §5.2): passwords, session and CSRF tokens, TOTP secrets and codes, recovery codes, cookies, links, request bodies, full user agents. The client IP is logged only by authentication handlers, under the key `client_ip`. Emails appear in logs and events only as `email_hash` (HMAC-SHA256 with a key derived from `session-key`, hex).
- **API database roles:** `serve` opens `app_tenant` and `app_public` only (founder decision, plan phase). Only the worker and the `menuly admin` commands use `app_platform`. A cross-restaurant read in the API needs an RLS policy, never a bypass.
- Capabilities are checked by name, never by role (doc 04 §7 invariant 12). Roles are data; the system roles' capability sets are code (`authz.SystemRoles`) synced into `roles` and `role_capabilities` by `menuly migrate up`.
- Restaurant routes answer **404** when the user has no access to the restaurant and **403** when the user has access but lacks the capability (PRD E1 AC). Unauthenticated → 401; a session waiting for its second factor → 401 with code `mfa_required` (except the TOTP and session endpoints).
- Every new endpoint is in `services/api/openapi/openapi.yaml`, and every handler test checks its responses with `openapitest.Check`.
- Every new domain event is registered in `internal/audit/events.go` with a closed schema (doc 09 §4.1) and recorded in the transaction of the change it describes.
- Every new dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104). Emails are in English only (D-103).
- Job args hold IDs only (T4 design notes). Jobs are idempotent: a test runs each job twice.
- Migrations are expand-only and keep the T4 release working until the switch (D-75).
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu apply`, no AWS commands, no deploy. The new `.github/workflows/browser.yml` pins every action to a commit SHA.
- New dependencies: the reason in the commit message, the latest release at build time that is at least one day old (pnpm `minimumReleaseAge`), pinned. If a dependency update upgrades River, its task also tests the T4 release ID against the upgraded River schema (T4 handoff).

## Review Focus

1. **A cookie set from a restaurant subdomain** (`Domain=.menuly.co.in`, a narrower `Path=/api`, a second cookie of the same name): the request is unauthenticated, never the first or last value, and no session fixation or forced logout follows. Tests: Task 6 `TestDuplicateSessionCookieIsUnauthenticated`, `TestOnlyExactHostCookieNameIsRead`; Task 18 journey `cookie-tossing` in Chromium, Firefox and WebKit.
2. **A session waiting for its second factor** used on any protected route, or kept after verification: 401 `mfa_required` everywhere except the TOTP and session endpoints; the session endpoint returns only `{mfa, csrf_token}`; enrolment is refused once a factor is enrolled, so a password alone never replaces a factor; verification issues a new token and the old one stops working. Tests: Task 9 `TestPreMFASessionReachesOnlyTOTPEndpoints`, `TestEnrolmentRefusedWhenFactorEnrolled`, `TestVerifyRotatesSession`.
3. **Account discovery through login and reset:** an unknown email, a disabled user and a wrong password give the same response and status, and the unknown-email path does the same Argon2id work. Tests: Task 8 `TestLoginFailuresLookAlike`; Task 10 `TestResetRequestSameForUnknownEmail`.
4. **Two concurrent requests that change the Owner** (a Manager's demotion racing an ownership transfer, two transfers at once): the restaurant ends with exactly one active Owner and no Manager action touches the Owner. Tests: Task 12 `TestConcurrentOwnerChangesKeepOneOwner`, `TestManagerCannotChangeOwner`.
5. **TOTP code replay and clock skew:** a code is accepted once per time step, within ±1 step, also under two concurrent uses (the step is claimed by one conditional `UPDATE`); a recovery code works once, also concurrently; a correct password never resets the second-factor failure count. Tests: Task 5 `TestTOTPRejectsReplayInSameStep`, `TestTOTPAcceptsOneStepSkew`; Task 9 `TestTOTPCodeWorksOnceConcurrently`, `TestRecoveryCodeWorksOnceConcurrently`, `TestPasswordSuccessDoesNotResetTOTPFailures`.

---

## Design notes

Decisions made with the founder on 2026-12-15 (plan phase):

1. **The API stops holding `app_platform`** (option C). `serve` opens `app_tenant` and `app_public`; `pg_ident.conf` drops the line `menuly → app_platform`. The identity tables have no `restaurant_id` and are granted to `app_tenant` without RLS. Three RLS policies cover the reads that span restaurants:
   - `restaurant_memberships.self_read` (`FOR SELECT TO app_tenant USING (user_id = app_current_user())`): the user's own memberships at login and in `GET /api/auth/session`;
   - `restaurants.member_read` (`FOR SELECT TO app_tenant USING (EXISTS (SELECT 1 FROM restaurant_memberships m WHERE m.restaurant_id = restaurants.id AND m.user_id = app_current_user() AND m.status = 'active'))`): the names of the user's restaurants;
   - `restaurants.internal_read` (`FOR SELECT TO app_tenant USING (app_internal_user_sees(id))`): for internal users, the function returns true when `app.internal_access` is `all_restaurants`, or when it is `assigned_restaurants` and `internal_restaurant_assignments` holds `(app_current_user(), id)`. The access middleware sets `app.internal_access` only after it has loaded an internal user's session with completed TOTP **and** the user holds `restaurants.access_all` (Platform Owner, Menuly Admin, Support; doc 04 §6.1). Photographer does not hold it: their reach is the jobs assigned to them, built in T9.
   - `internal_restaurant_assignments.self_read` (`FOR SELECT TO app_tenant USING (user_id = app_current_user())`), so `app_internal_user_sees` can read the user's assignments.
   - `audit_logs.platform_insert` (`FOR INSERT TO app_tenant WITH CHECK (restaurant_id IS NULL)`): platform events from the API and from `menuly event release-deployed`, which moves to `app_tenant` (doc 05 §3.11 is updated: a tenant transaction may now write platform events, never another restaurant's).
   `app_current_user()` reads `app.user_id` like `app_current_restaurant()` reads `app.restaurant_id`; with no setting it is NULL and these policies return no rows. Later admin queues (T8, T9) add their own `internal_read` policies. The worker and the `menuly admin` commands keep `app_platform`.

   **Expand, then contract (D-75):** the T5 release no longer opens `app_platform` from `serve` or `event`, but `pg_ident.conf` keeps the line `menuly → app_platform` so that the automatic switch-back to the T4 release still becomes ready. The line is removed in the first release after T5 is live (a T6 task), once no release that needs it can be switched back to. The founder chose this order (Handoff, question 1).
2. **D-100 limits** (founder, 2026-12-15): the figures in Global Constraints. Recorded in the register and doc 03 §10.
3. **CSRF token** = base64url(HMAC-SHA256(k_csrf, session ID)), where k_csrf is derived from `MENULY_SESSION_KEY` with HKDF (info `menuly csrf v1`). Nothing is stored; a new session (login, rotation) gets a new token. Returned by `POST /api/auth/login`, `POST /api/auth/totp/verify` and `GET /api/auth/session`.
4. **Emails are sent by a worker job that mints the link.** The API writes an `auth_tokens` row with `token_hash` NULL and enqueues `notify.auth_email {token_id}` in the same transaction. The job generates the token, stores its hash, commits, then sends; a retry mints a new token, which invalidates an earlier one. The raw token is never in the database, the job table or a log. Locally SMTP to Mailpit; in production SES through the instance role (`ses:SendEmail` already granted). SES has production access (2026-12-15), so mail reaches any address.
5. **Shared front end:** `@menuly/auth-ui` holds the login, TOTP, reset, invitation and language screens for both dashboards; `@menuly/api-client` is generated from the OpenAPI contract; `@menuly/i18n` types the Kannada dictionary from the English one, so a missing key fails `pnpm typecheck`.
6. **Permission-matrix completeness test:** every route is declared through `authz.Routes` with an access rule (a capability, or a recorded reason for being public, session-only or loopback). A test walks the mounted chi router and fails on any route without a rule; every capability names its row in doc 04 §6, and a test checks that each row exists there. The permission suite is generated from the route table, so a new endpoint is covered without new test code.

Calls made in the plan **[R]** (the founder may override):

- **T5 and T6 split:** T5 builds the member API (list, invite, change role, remove, Owner protection, ownership transfer by a Menuly Admin with evidence) and the internal-user API; its tests use restaurants inserted by fixtures. T6 adds creating restaurants, inviting the Owner from the admin dashboard, the member screens and the dashboard shells.
- **First Platform Owner:** `menuly admin invite-platform-owner --email <e> --name <n>`, run on the instance through Session Manager with `systemd-run --uid=menuly-worker --gid=menuly -p EnvironmentFile=/etc/menuly/worker.env` (it needs `app_platform`); it creates the invited internal user with the `platform_owner` role, enqueues the invitation email and records `user.invited` with `actor_kind = system`, `source_app = cli`. The second Platform Owner is invited the same way or from the admin API.
- **Platform Owner recovery (D-50):** each user's 10 recovery codes are shown once; Platform Owners keep theirs offline. A Platform Owner resets another user's TOTP through `POST /api/admin/users/{id}/totp-reset` (internal and restaurant users alike) with `verification_method` (`video_call`, `in_person`, `phone_known_number`), which deletes the factor and recovery codes, revokes every session and records `auth.totp_reset`; the user enrols again at the next login. When no Platform Owner can log in, `menuly admin break-glass totp-reset --email <e> --issue <GitHub issue number> --reason <text>` on the instance does the same reset and records `auth.break_glass_used` and `auth.totp_reset`. Removing or demoting a Platform Owner is refused when it would leave fewer than two active Platform Owners, once two exist. Changing an internal user's roles records `user.internal_roles_changed {from, to}`; disabling a user records `user.disabled` and revokes every session (both added to doc 09 §4.4). The procedure goes into `infra/README.md` and is rehearsed in T14 (doc 12).
- **Restaurant users cannot remove their own TOTP factor** in T5 (D-36 says "required at every login once enrolled"); recovery goes through a Platform Owner. Regenerating recovery codes is not built.
- **Login per app:** internal users log in only at `admin.`, restaurant users only at `app.`; the other app answers like an unknown user. Email links follow the same rule: `https://admin.<domain>/…` for internal users, `https://app.<domain>/…` for restaurant users.
- **Internal routes on a restaurant:** every `/api/admin/restaurants/{rid}/*` route uses the access type `InternalRestaurant`: `{rid}` is resolved through `app_internal_user_sees` (404 otherwise), then the capability is checked, so the internal access mode (D-08) applies to every such endpoint.
- **UI language before login** is kept in `localStorage` (`menuly.ui_locale`) and sent as `ui_locale` with login and invitation acceptance, which store it on the user; after login the user's setting wins.
- **Closed dashboard access:** migration 00004 adds doc 05 §3.2's `restaurants.dashboard_access`, `dashboard_access_reason`, `churned_at` and `churn_reason`. A restaurant user whose every active membership belongs to a restaurant with `dashboard_access = 'closed'` gets `403 restaurant_access_closed` at login and no session; an existing session gets the same answer from `GET /api/auth/session` and from restaurant routes, so the UI shows the paused notice (D-04, D-31, invariant 21). T11 sets the column (recovery-period end, `churned`) and revokes the sessions when it does.
- **Sessions:** a random 256-bit token (base64url) in the cookie, SHA-256 stored; `last_seen_at` and `idle_expires_at` are updated at most once a minute; rotation at login and at second-factor completion (doc 12); logout revokes the session; a password change, a TOTP enrolment and a TOTP reset revoke every other session of the user.
- **Passwords:** Argon2id, memory 19 MiB, 2 iterations, parallelism 1 (the OWASP minimum, sized for `t4g.small`), 16-byte salt, PHC string format; at least 10 characters (doc 03 §10) and at most 128 **[R]**; no other composition rule. A signed-in user changes their password with the current one (`POST /api/auth/password`); every other session is revoked. Recovery codes: 10 per enrolment, 12 characters from a 32-letter alphabet shown as `xxxx-xxxx-xxxx`, hashed with Argon2id (doc 05 §3.1).
- **TOTP:** SHA-1, 6 digits, 30 s (the authenticator-app default), secret 20 bytes; secret encrypted with AES-256-GCM under a key derived from `MENULY_TOTP_KEY` (HKDF, info `menuly totp v1`), the ciphertext prefixed with a key version byte. The enrolment QR is rendered server-side as SVG; the screen also shows the secret for manual entry.
- **Enrolment for restaurant users** (founder, 2026-12-15): starting enrolment at `app.` takes the current password; a wrong password counts towards the account limit. Internal users enrol in the pre-MFA session right after the password.
- **Throttling:** `auth_failures` rows keyed `user:<user_id>` for an existing user or `email:<email_hash>` for an unknown email (`EmailHash` lower-cases and trims), and `ip:<HMAC of the full IPv4 address, or of the IPv6 /64>` in 15-minute windows (D-100 "per IP"; an IPv6 /64 is one subscriber's network, so it counts as one address **[R]**). Password and second-factor failures share the account counter; the counter is never cleared by a correct password, only by a completed login (password and, where required, second factor); plus an in-process token bucket per client IP on `/api/auth/*` of 1 request per second with a burst of 10 **[R]**. The client IP is `X-Forwarded-For`'s single value when the peer is loopback (Caddy replaces, does not append, the header; Task 1 checks it), else the peer address.
- **Device class** (`mobile`, `tablet`, `desktop`) is derived from the user agent at login and stored on the session; the raw user agent is not kept.
- **`internal.restaurant_accessed`** is recorded once per session and restaurant (an in-process set; a restart may record it again).
- **Invitations:** a new email creates a `users` row (`status = 'invited'`, no password) and an `invited` membership or internal role; an existing active user gets an `invited` membership and accepts without a new password. Accepting activates the user (password and name set) and the invited memberships named by the token. A daily job `identity.expire_invitations` records `user.invitation_expired` for tokens past their expiry. Sessions, tokens and `auth_failures` rows are purged 30 days after expiry by the daily job `identity.purge_expired` (doc 05 §6).
- **Ownership transfer** (D-41): `POST /api/admin/restaurants/{rid}/ownership-transfer {new_owner_user_id, evidence}` by a Menuly Admin or Platform Owner (capability `members.ownership_transfer`); `evidence` is a text note of at most 2,000 characters **[R]** (who asked, how, when). The old Owner becomes a Manager **[R]**. New event `membership.ownership_transferred {from_user_id, to_user_id}` (added to doc 09 §4.4).
- **Local HTTPS front:** `make dev-web` runs Caddy with `dev/Caddyfile` (`tls internal`) on `127.0.0.1:8443` for `app.menuly.localhost`, `admin.menuly.localhost` and `*.menuly.localhost`, proxying `/api/*` to the API and the rest to the Vite servers; Playwright runs against the built bundles through the same file. `MENULY_ORIGIN_PORT=8443` (refused in production) adds the port to the expected Origins.
- **Caddy access log** (T4 security review): every `log` directive that receives `http.log.access.*` (the per-site `log` in the `(common)` snippet, and the global one) keeps its JSON format behind a `format filter` that deletes `request>remote_ip`, `request>client_ip`, `request>remote_port` and `request>headers>X-Forwarded-For`, and replaces `request>uri` with its path (query string removed). Docs 08, 09 (§5.2, §5.4, §8.1, §9.1, §9.2) and 10 (§4.4) are updated: the access log no longer holds visitor IP addresses; the API's authentication logs still hold dashboard users' IPs. Task 1 rewords D-89's reason in the register, approved by the founder (Handoff, question 2).
- **Env files** (T4 security review): `menuly-env` renders three files, each `root:root 0600` (systemd reads them as root before it drops privileges): `/etc/menuly/api.env` (everything, as `menuly.env` today), `/etc/menuly/worker.env` (`MENULY_ENV`, `DATABASE_URL`, `MENULY_DOMAIN`, `MENULY_S3_BUCKET`, `MENULY_MEDIA_DIR`, `AWS_REGION`, and the SSM keys on the worker's allow-list, which in T5 is `mail-from`; never `session-key` or `totp-key`) and `/etc/menuly/migrate.env` (`MENULY_ENV`, `DATABASE_URL`, `MENULY_DOMAIN`). The units and each `systemd-run` in `menuly-deploy` name the file their command needs (`migrate up` and `event release-deployed`: `migrate.env`; `event` runs as `menuly` with `app_tenant`); `menuly.env` is kept until the switch back to the T4 release is no longer possible, then removed in the same later release as the ident line. Comments that say the group `menuly` reads `menuly.env` (`menuly-db-setup`, `infra/README.md`, the `config` package) are updated.
- **Log redaction** (T4 spec review): `email_hash` and `client_ip` are allow-listed exact keys; every other key containing `email` stays redacted, and `ip` stays redacted.
- **Documents updated in the same commit as the code:** doc 03 §4 (route groups as built), §5 (`cmd/menuly`: `seed`, `admin`; `httpx`: auth context, CSRF), §6 (pipeline: `app.user_id`, `app.internal_access`), §6.2 (the API's roles), §9 (`notify.auth_email`, `identity.expire_invitations`, `identity.purge_expired`), §10 (sessions per D-100, CSRF, throttling, the password and token **[R]** figures), §12 (auth endpoints, token in the body), §13 (`auth-ui`); doc 04 §6.1 (the Menuly Admin platform-settings cell **[R]**: not granted; ownership transfer; internal users) and §6.2; doc 05 §2 (the API's roles), §3.1 (the built schema: `auth_tokens.token_hash` nullable, `membership_ids`, `sent_at`; `recovery_codes.code_hash` as a PHC string `text`; `app_current_user()`), §3.2 (membership and assignment policies, `dashboard_access`), §3.11 (`platform_insert`); doc 08 and doc 09 (§4.4 new events, `auth.login_failed` reasons `wrong_app` and `access_closed`, the scope of each auth event for restaurant users, `operator` as `issue-<n>`; §5.2, §5.4, §8.1, §9.1, §9.2); doc 10 (§4.1, §4.4) and `infra/README.md` (env files, mappings, role table, the recovery procedure); doc 12 (the T5 checklist items with their evidence); `REVIEW.md`, `.claude/rules/backend.md` and `.claude/rules/security.md` (`app_platform` is the worker's and the admin commands', never the API's); `CLAUDE.md` (`make dev-web`, `make e2e`).

## File structure

```text
services/api/
├── cmd/menuly/admin.go                    # menuly admin invite-platform-owner | break-glass totp-reset
├── cmd/menuly/seed.go                     # menuly seed e2e (local and test only)
├── migrations/00004_identity.sql          # identity tables, memberships, policies, grants
├── migrations/roles.go                    # SyncSystemRoles after goose (like river.go)
├── internal/authz/capabilities.go         # Capability constants, each with its doc 04 §6 row
├── internal/authz/roles.go                # SystemRoles: role key → capabilities, scope
├── internal/authz/routes.go               # Rule, Routes: declared routes and their access rules
├── internal/authz/access.go               # middleware: session → MFA → CSRF → tenant → capability
├── internal/identity/limits.go            # D-100 constants
├── internal/identity/password.go          # Argon2id hash and verify
├── internal/identity/token.go             # random tokens, SHA-256, keyed hashes (email_hash, IP prefix)
├── internal/identity/totp.go              # TOTP verify with replay guard, secret encryption, recovery codes
├── internal/identity/session.go           # sessions: create, rotate, touch, revoke; cookies
├── internal/identity/throttle.go          # auth_failures windows, token bucket
├── internal/identity/handlers_*.go        # /api/auth/* handlers
├── internal/identity/queries.sql, store/  # sqlc
├── internal/tenancy/members.go            # memberships service: invite, role change, remove, transfer
├── internal/tenancy/handlers_members.go   # /api/restaurants/{rid}/members, ownership transfer
├── internal/identity/internalusers.go     # internal users, roles, TOTP reset
├── internal/notify/                       # Sender (smtp, ses), English templates, auth_email job
├── internal/httpx/hostgroup.go            # Host → route group; client IP
└── internal/httpserver/server.go          # mounts the groups
packages/i18n/        # @menuly/i18n: en.ts, kn.ts, LocaleProvider, useT
packages/api-client/  # @menuly/api-client: generated schema.d.ts, client.ts
packages/auth-ui/     # @menuly/auth-ui: screens shared by both dashboards
apps/restaurant-dashboard/, apps/admin-dashboard/  # router + auth-ui wiring
e2e/                  # Playwright: playwright.config.ts, journeys/*.spec.ts
dev/Caddyfile         # local HTTPS front
.github/workflows/browser.yml
infra/instance/Caddyfile, bin/menuly-env, bin/menuly-deploy, bin/menuly-db-setup, systemd/*.service
```

## Tasks

Rounds for the build (one round per session context, `/handoff` between rounds): **A** Tasks 1–4, **B** Tasks 5–10, **C** Tasks 11–15, **D** Tasks 16–18, then the build-phase end checks.

### Task 1: Caddy access-log filter and env files

**Files:**
- Modify: `docs/07-decision-register.md` (D-89's reason, founder-approved), `docs/08-pilot-success-criteria.md`, `infra/instance/Caddyfile`, `infra/instance/bin/menuly-env`, `infra/instance/bin/menuly-deploy`, `infra/instance/systemd/menuly-api.service`, `menuly-worker.service`, `infra/scripts/check.sh`, `infra/README.md`, `docs/10-aws-infrastructure-options.md`, `docs/09-pilot-observability-plan.md` (§5.2, §5.4, §8.1, §9.1, §9.2)
- Test: `infra/scripts/test-menuly-env.sh` (new; run by `make infra-check`)

**Interfaces:**
- Produces: `/etc/menuly/api.env`, `/etc/menuly/worker.env`, `/etc/menuly/migrate.env`, each `root:root 0600`. Every later task that adds a setting names the file it goes into.

- [x] **Step 1: failing tests.**
  - `check.sh`: after `caddy adapt`, `jq` asserts that every logger that includes `http.log.access.*` has the encoder `filter` and its fields delete `request>remote_ip`, `request>client_ip`, `request>remote_port`, `request>headers>X-Forwarded-For` and strip the query from `request>uri`; and asserts that `reverse_proxy` handlers keep Caddy's default `X-Forwarded-For` behaviour (no `trusted_proxies`, so the header holds the single client address).
  - `test-menuly-env.sh`: runs `menuly-env` with a stub `aws` that prints `session-key`, `totp-key` and `mail-from`; asserts `api.env` holds all three, `worker.env` holds `MENULY_MAIL_FROM` and neither key, `migrate.env` holds none of the three, and all three files are mode `0600`, owner root.
- [x] **Step 2:** `make infra-check` → FAIL.
- [x] **Step 3:** implement. `menuly-env` takes the worker's allowed SSM names from a list in the script (`mail-from` in T5) and still writes `menuly.env` for the switch-back to the T4 release (design notes, env files). `menuly-deploy` passes `migrate.env` to `menuly migrate up` and to `menuly event release-deployed`. The units use `api.env` and `worker.env`.
- [x] **Step 4:** `make infra-check` → PASS.
- [x] **Step 5:** commit `fix(infra): access log without IPs or query strings; separate env files for API, worker and migration`; push.

### Task 2: Log redaction for hashed fields and the auth IP

**Files:**
- Modify: `services/api/internal/platform/logging/logging.go`, `logging_test.go`

- [x] **Step 1: failing test** `TestRedactionAllowsHashedEmailAndClientIP`: `email_hash` and `client_ip` keep their values; `email`, `owner_email`, `ip` stay `[redacted]`.
- [x] **Step 2:** `make go-test` → FAIL.
- [x] **Step 3:** add an exact allow-list checked before the fragments.
- [x] **Step 4:** `make go-test`, `make go-lint` → PASS.
- [x] **Step 5:** commit `fix(api): log email_hash and client_ip`; push.

### Task 3: Identity migration and RLS policies

**Files:**
- Create: `services/api/migrations/00004_identity.sql`
- Modify: `services/api/internal/dbcheck/rls.go` (if needed), `docs/05-database-design.md` (§2, §3.1, §3.2)
- Test: `services/api/internal/platform/db/identity_isolation_integration_test.go`

**Interfaces:**
- Produces: tables of doc 05 §3.1 and `restaurant_memberships`, `internal_restaurant_assignments` of §3.2, with these differences: `auth_tokens.token_hash bytea UNIQUE` (nullable until minted), `auth_tokens.membership_ids uuid[] NOT NULL DEFAULT '{}'` (the invited memberships an invitation activates), `auth_tokens.sent_at timestamptz`; `recovery_codes.code_hash text` (an Argon2id PHC string); `restaurant_memberships` gains `UNIQUE (restaurant_id, id)` and `updated_at`, `version`. `restaurants` gains doc 05 §3.2's `dashboard_access`, `dashboard_access_reason`, `churned_at`, `churn_reason` with their checks. Functions `app_current_user() RETURNS uuid` and `app_internal_user_sees(rid uuid) RETURNS boolean` (`STABLE`, `SECURITY INVOKER`). Policies of design note 1 (including `internal_restaurant_assignments.self_read`), plus `tenant_isolation` and `migrator_all` on `restaurant_memberships` and `internal_restaurant_assignments`. Trigger `restaurant_memberships_role_scope` rejects a role whose `scope` is not `restaurant`. The migration inserts the single `platform_settings` row (`internal_access_mode = 'all_restaurants'`, D-08).
- Grants: `app_tenant` gets `SELECT, INSERT, UPDATE` on the identity tables and `DELETE` on `recovery_codes`, `totp_factors`, `auth_failures`; `SELECT, INSERT, UPDATE` on `restaurant_memberships`; `SELECT` on `roles`, `role_capabilities`, `platform_settings`, `internal_restaurant_assignments`; `INSERT, UPDATE, DELETE` on `internal_role_assignments`. `app_platform` (worker, admin commands) gets the same plus `DELETE` on `sessions`, `auth_tokens`, `auth_failures` (purge). `app_readonly` gets `SELECT` on every new table except `sessions`, `auth_tokens`, `totp_factors`, `recovery_codes`.

- [x] **Step 1: failing tests** (dbtest, one fresh database each):
  - `TestSelfReadSeesOnlyOwnMemberships`: user A with `app.user_id = A` and no restaurant set sees A's memberships in two restaurants and none of B's.
  - `TestMemberReadSeesOnlyMemberRestaurants`: A sees the names of A's two restaurants, not a third; a `removed` membership hides its restaurant.
  - `TestInternalReadFollowsAccessMode`: `app.internal_access = 'all_restaurants'` sees every restaurant; `'assigned_restaurants'` sees only the user's assigned ones (through `self_read` on the assignments); unset sees none.
  - `TestTenantInsertsPlatformEvent`: `app_tenant` inserts an `audit_logs` row with `restaurant_id` NULL; cannot insert one for another restaurant.
  - `TestOneActiveOwnerPerRestaurant`: a second active `is_owner` row fails; a `removed` owner row does not count.
  - `TestMembershipRoleMustBeRestaurantScope`: an internal role on a membership fails.
  - `TestNoUserSettingSeesNothing`: no `app.user_id` → no memberships through `self_read`.
- [x] **Step 2:** `go test -race ./internal/platform/db/` with `MENULY_TEST_DATABASE_URL` → the new tests FAIL.
- [x] **Step 3:** write the migration (Up and Down).
- [x] **Step 4:** tests → PASS; `make migrate`, `make rlscheck` on the local database → OK.
- [x] **Step 5:** commit `feat(api): identity schema with per-user and internal-access policies`; push.

### Task 4: Capability registry and system roles

**Files:**
- Create: `services/api/internal/authz/capabilities.go`, `roles.go`, `authz_test.go`, `matrix_test.go`, `rolename_lint_test.go`
- Create: `services/api/migrations/roles.go`; Modify: `services/api/cmd/menuly/main.go` (`migrate up` runs it after River)
- Test: `services/api/migrations/roles_integration_test.go`

**Interfaces:**
- Produces: `type Capability string`; constants for every capability of doc 04 §6 (restaurant and internal), for example `CatalogPriceUpdate = "catalog.price.update"`, `CatalogAvailabilityUpdate`, `CatalogUnavailableRuleUpdate`, `MembersManage = "members.manage"`, `MembersOwnershipTransfer`, `InternalUsersManage`, `AuthTOTPReset`, `RestaurantsAccessAll = "restaurants.access_all"`, `AuditView`, …; `func All() []CapabilityInfo` with `CapabilityInfo{Name Capability; Scope string; MatrixRow string}`.
- Produces: `type SystemRole struct{ Key, Name, Scope string; Capabilities []Capability }`; `var SystemRoles []SystemRole` for `owner`, `manager`, `staff`, `platform_owner`, `menuly_admin`, `photographer`, `support` per doc 04 §6.1 and §6.2 (Menuly Admin's "Templates, vocabularies, plans, platform settings" cell **[R]**: not granted in T5).
- Produces: `migrations.SyncSystemRoles(ctx, tx pgx.Tx) error` (upserts `roles` with `is_system`, replaces their `role_capabilities`, never touches non-system roles); `authz.CheckStored(ctx, q) []string` used by `serve` at startup: stored capabilities missing from the registry are logged with `alert = "unknown-capability"` and ignored (they grant nothing), so a switch back to an older release still starts (D-75).

- [x] **Step 1: failing tests.**
  - `TestStaffWriteCapabilities` (invariant 17): Staff's write capabilities are exactly price, availability and unavailable-display rule.
  - `TestPhotographerAndSupportNeverPublishOrApprove` (invariant 17).
  - `TestOwnerAndManagerSame` (D-41): equal sets.
  - `TestEveryCapabilityHasMatrixRow`: each `MatrixRow` text appears in a table row of `docs/04-domain-model.md` §6 (read from `../../../docs/`).
  - `TestNoRoleNameComparisons` (invariant 12): an AST scan of `internal/**` (outside `authz` and tests) finds no string literal equal to a system role key compared with `==`, `!=` or used in `switch`.
  - `TestSyncSystemRolesIsIdempotent`: twice → same rows; a removed capability disappears; a custom role row is untouched.
  - `TestUnknownStoredCapabilityIsLoggedAndIgnored`.
  - `TestPhotographerLacksAccessAll`: Photographer does not hold `restaurants.access_all`; Platform Owner, Menuly Admin and Support do (doc 04 §6.1).
- [x] **Step 2:** `make go-test` (and the integration test with the database) → FAIL.
- [x] **Step 3:** implement.
- [x] **Step 4:** → PASS; `make go-lint`; `make migrate` twice → no change the second time.
- [x] **Step 5:** commit `feat(api): capability registry and system roles (D-41, D-41a)`; push.

### Task 5: Passwords, tokens, TOTP and keys

**Files:**
- Create: `services/api/internal/identity/limits.go`, `password.go`, `token.go`, `totp.go` and their tests
- Modify: `services/api/internal/platform/config/config.go`, `config_test.go`, `.env.example`

**Interfaces:**
- Produces: `config.Config` gains `SessionKey, TOTPKey string` (`MENULY_SESSION_KEY`, `MENULY_TOTP_KEY`; checked by `cfg.RequireAPIKeys() error`, which only `serve` calls: in production both are required, ≥ 32 characters; local and test default to fixed `CHANGE_ME` values; the worker, `migrate` and `event` start without them), `OriginPort string` (`MENULY_ORIGIN_PORT`; refused in production), `MailFrom string` (`MENULY_MAIL_FROM`, default `Menuly <noreply@<domain>>`), `MailTransport string` (`smtp` default outside production, `ses` required in production), `SMTPAddr string` (`SMTP_HOST:SMTP_PORT`).
- Produces: `identity.Keys{CSRF, Lookup, TOTP []byte}` from `identity.DeriveKeys(sessionKey, totpKey string) Keys` (HKDF-SHA256, infos `menuly csrf v1`, `menuly lookup v1`, `menuly totp v1`).
- Produces: `HashPassword(pw string) (string, error)`, `VerifyPassword(hash, pw string) (bool, error)`, `DummyVerify()` (equal work for unknown users), `ValidatePassword(pw string) error` (10–128 characters).
- Produces: `NewToken() (raw string, hash []byte)`, `HashToken(raw string) []byte`, `EmailHash(k Keys, email string) string` (lower-cases and trims first), `IPPrefixHash(k Keys, ip netip.Addr) string`.
- Produces: `NewTOTPSecret() ([]byte, error)`, `EncryptSecret(k Keys, s []byte) ([]byte, error)`, `DecryptSecret(k Keys, c []byte) ([]byte, error)`, `VerifyTOTP(secret []byte, code string, now time.Time, lastStep *int64) (step int64, ok bool)`, `OTPAuthURI(secret []byte, account string) string`, `NewRecoveryCodes() (codes []string, hashes []string, err error)`, `NormalizeRecoveryCode(s string) string`.

- [ ] **Step 1: failing tests.**
  - `TestPasswordRoundTrip`, `TestPasswordParameters` (PHC string has `m=19456,t=2,p=1`), `TestValidatePasswordLength` (9 → error, 10 → ok, 129 → error).
  - `TestTOTPRFC6238Vectors` (RFC 6238 SHA-1 vectors, 6 digits), `TestTOTPAcceptsOneStepSkew`, `TestTOTPRejectsTwoStepSkew`, `TestTOTPRejectsReplayInSameStep` (`lastStep` equal → rejected), `TestTOTPCodeFormat` (non-digits, 5 or 7 digits → rejected).
  - `TestSecretEncryptionRoundTripAndTamper` (a flipped byte fails; the version byte is checked).
  - `TestRecoveryCodes` (10 codes, unique, format `xxxx-xxxx-xxxx`, normalization accepts lower case and missing hyphens).
  - `TestKeysRequiredOnlyForServe` (production `worker` and `migrate` configs load without the keys), `TestEmailHashNormalizes`, `TestOriginPortRefusedInProduction`, `TestMailTransportSESInProduction`.
  - `FuzzVerifyTOTPCode` (never panics).
- [ ] **Step 2:** `make go-test` → FAIL.
- [ ] **Step 3:** implement with `golang.org/x/crypto/argon2`, `golang.org/x/crypto/hkdf`, `crypto/aes` + `cipher.NewGCM`; the TOTP library for code generation (or the RFC algorithm directly if no maintained library fits; the commit message says which and why).
- [ ] **Step 4:** → PASS; fuzz 30 s; `make go-lint`.
- [ ] **Step 5:** commit `feat(api): passwords, tokens and TOTP primitives`; push.

### Task 6: Sessions and cookies

**Files:**
- Create: `services/api/internal/identity/session.go`, `session_test.go`, `session_integration_test.go`, `deviceclass.go`, `queries.sql` (sessions part), `store/` (sqlc)

**Interfaces:**
- Produces: `type App string` (`AppAdmin = "admin"`, `AppRestaurant = "restaurant"`); `CookieName(App) string`; `type Session struct{ ID, UserID uuid.UUID; App App; MFAVerified bool; DeviceClass string; IdleExpiresAt, AbsoluteExpiresAt time.Time }`.
- Produces: `Sessions` with `Create(ctx, tx, userID, app, deviceClass) (raw string, Session, error)`, `Rotate(ctx, tx, old Session, mfaVerified bool) (raw string, Session, error)`, `Lookup(ctx, q, raw string, now time.Time) (Session, error)` (`ErrNoSession` for unknown, revoked or expired), `Touch(ctx, q, s, now)` (at most once a minute), `Revoke(ctx, tx, id, reason)`, `RevokeAllForUser(ctx, tx, userID, except uuid.UUID, reason)`.
- Produces: `ReadSessionCookie(r *http.Request, app App) (raw string, ok bool, duplicate bool)`, `SetSessionCookie(w, app, raw, absoluteExpiry)`, `ClearSessionCookie(w, app)`; `DeviceClass(userAgent string) string`.
- Produces: `CSRFToken(k Keys, sessionID uuid.UUID) string`, `CheckCSRF(k Keys, sessionID uuid.UUID, got string) bool`.

- [ ] **Step 1: failing tests.**
  - `TestSessionLimitsFollowD100`: admin idle 2 h, absolute 12 h; restaurant idle 7 days, absolute 30 days; a touched session's idle expiry moves, its absolute expiry never does.
  - `TestExpiredOrRevokedSessionIsGone`, `TestRotateRevokesOld`, `TestRevokeAllForUserKeepsExcept`.
  - `TestCookieAttributes`: `__Host-menuly_app` with `Secure; HttpOnly; Path=/; SameSite=Lax`, no `Domain`; `__Host-menuly_admin` with `SameSite=Strict`.
  - `TestDuplicateSessionCookieIsUnauthenticated`: two `__Host-menuly_app` values → `duplicate = true`, `ok = false`.
  - `TestOnlyExactHostCookieNameIsRead`: `menuly_app`, `__Secure-menuly_app`, `__host-menuly_app` are ignored.
  - `TestTokenStoredHashed`: the database holds SHA-256 of the cookie value, never the value.
  - `TestDeviceClass` (a phone, a tablet, a desktop user agent; empty → `desktop`).
  - `TestCSRFTokenBoundToSession`.
- [ ] **Step 2:** → FAIL.
- [ ] **Step 3:** implement.
- [ ] **Step 4:** → PASS; `make sqlc-check`, `make go-lint`.
- [ ] **Step 5:** commit `feat(api): server-side sessions with host-only cookies (D-01, D-100)`; push.

### Task 7: Host groups, client IP, CSRF and access middleware

**Files:**
- Create: `services/api/internal/httpx/hostgroup.go`, `hostgroup_test.go`, `clientip.go`, `clientip_test.go`
- Create: `services/api/internal/authz/routes.go`, `access.go`, `access_test.go`, `completeness_test.go`
- Modify: `services/api/internal/httpserver/server.go`, `server_test.go`

**Interfaces:**
- Produces: `type Group string` (`GroupApp`, `GroupAdmin`, `GroupRestaurantHost`, `GroupApex`, `GroupLoopback`); `httpx.GroupOf(host, domain string) (Group, bool)` (lower-cases, strips a port and one trailing dot; nested labels, IPs other than loopback and unknown hosts → false); `httpx.ClientIP(r *http.Request) netip.Addr`; `httpx.Origin(group, domain, port string) string`.
- Produces: `authz.Access` values `Public` (pre-session, CSRF without token), `PreMFA` (any session of the group), `Session` (session with MFA where required), `Restaurant` (session + tenant + capability, app group), `Internal` (internal session + capability, no restaurant), `InternalRestaurant` (internal session + `{rid}` through `app_internal_user_sees` + capability, admin group), `Loopback`. `type Rule struct{ Access Access; Capability Capability; Reason string }`. `type Routes` with `Handle(method, pattern string, rule Rule, h http.Handler)` and `Rules() map[string]Rule` (key `METHOD pattern`); it refuses a `Public`, `PreMFA` or `Loopback` rule without a `Reason` and a `Restaurant` or `Internal` rule without a capability.
- Produces: the access middleware, in this order (doc 03 §6): duplicate-cookie check → session lookup (group's cookie) → `PreMFA` stop or MFA requirement (internal: always; restaurant: when an enrolled factor exists) → CSRF on unsafe methods → for `Restaurant`: `{rid}` from the path, membership through `self_read`, restaurant `dashboard_access` not `closed` (`403 restaurant_access_closed` when closed); 404 otherwise. For `InternalRestaurant`: `app.internal_access` set only for a holder of `restaurants.access_all`, `{rid}` visible through `app_internal_user_sees`; 404 otherwise → capability from the membership's role or the user's internal roles; 403 `forbidden_capability` otherwise. It puts `authz.Principal{UserID, Kind, App, RoleKeys, Capabilities, RestaurantID, SessionID}` in the context and sets `logging.WithUserID`, `WithRestaurantID` and `audit.WithActor`.
- Produces: `httpserver.Routes` gains `App, Admin *authz.Routes`; `Handler` mounts `/api/*` per group and answers 404 for a path outside the request's group.

- [ ] **Step 1: failing tests.**
  - `TestGroupOf`: `app.menuly.co.in`, `APP.menuly.co.in.`, `app.menuly.co.in:443` → app; `admin.` → admin; `abc.` → restaurant host; `menuly.co.in` → apex; `a.b.menuly.co.in`, `evil.com`, `app.menuly.co.in.evil.com`, `xn--…` invalid slug, empty → false; `127.0.0.1:8080` → loopback.
  - `TestRouteOutsideGroupIs404`: `/api/admin/…` on `app.` and `/api/restaurants/…` on `admin.` → 404.
  - `TestClientIP`: loopback peer with `X-Forwarded-For: 203.0.113.7` → that address; a non-loopback peer's header is ignored; two values → the peer address; `X-Forwarded-Host` never changes the group.
  - `TestAdminAPIFromRestaurantHostOrApexIs404`.
  - `TestUnsafeMethodNeedsOriginHeaderAndToken`: missing Origin, `null`, `https://abc.menuly.co.in`, `http://app…`, missing `X-Menuly-CSRF`, a wrong token → 403 `csrf`; all correct → passes; `GET` needs none.
  - `TestNoCORSHeaders`: `OPTIONS` and `GET` with `Origin` set to a restaurant host, the apex, `null` and `https://evil.example` carry no `Access-Control-Allow-*`.
  - `TestPreMFASessionReachesOnlyTOTPEndpoints` (the middleware part; the endpoints come in Task 9).
  - `TestRestaurantAccess`: no membership → 404; another restaurant's ID → 404; closed dashboard access → 403 `restaurant_access_closed`; member without the capability → 403 `forbidden_capability`. `TestInternalRestaurantAccess`: `all_restaurants` → passes; `assigned_restaurants` without an assignment → 404; Photographer → 404.
  - `TestDuplicateCookieIsLogged`: the line has `msg = "duplicate session cookie"` and no cookie value.
  - `TestEveryRouteHasARule` (completeness, doc 13 §2.7): walks the mounted router; a route registered without `authz.Routes` fails the test (checked with a deliberately bad router in the test).
  - `TestPermissionSuite`: for every `Restaurant`, `Internal` and `InternalRestaurant` rule in the table, for every system role of the matching scope, a fixture user with that role calls the route; the response is a `forbidden_capability` problem exactly when the role lacks the capability (other refusals such as `owner_protected` do not count). New routes join the suite automatically.
  - `TestIsolationSuite`: for every `Restaurant` and `InternalRestaurant` rule, a user with full access to restaurant A only calls it with restaurant B's ID → 404, and no row of B changes.
- [ ] **Step 2:** → FAIL.
- [ ] **Step 3:** implement. Tenant transactions use `db.InTenantTx` with a new `db.Scope{RestaurantID, UserID uuid.UUID; InternalAccess string}` that sets `app.restaurant_id`, `app.user_id` and `app.internal_access` with `set_config(…, true)`.
- [ ] **Step 4:** → PASS; `make go-lint`.
- [ ] **Step 5:** commit `feat(api): host groups, CSRF and capability access middleware`; push.

### Task 8: Login, logout, session and UI language

**Files:**
- Create: `services/api/internal/identity/throttle.go`, `throttle_test.go`, `handlers_auth.go`, `handlers_auth_test.go`
- Modify: `services/api/openapi/openapi.yaml`, `services/api/internal/audit/events.go`

**Interfaces:**
- Produces endpoints (both `app.` and `admin.` unless stated):
  - `POST /api/auth/login {email, password}` → `200 {user, mfa: "none"|"required"|"enrolment_required", csrf_token}` and the cookie; failures `401 invalid_credentials` (identical body for every cause), `429 throttled`, `403 restaurant_access_closed`.
  - `POST /api/auth/logout` → `204`, cookie cleared, session revoked (`auth.session_revoked {reason: "logout"}`).
  - `POST /api/auth/login` also accepts `ui_locale` (the choice made before login) and stores it when given.
  - `GET /api/auth/session` → `200 {user: {id, full_name, email, kind, ui_locale}, mfa, csrf_token, memberships: [{restaurant_id, display_name, role, capabilities}], internal_roles: [..], internal_capabilities: [..]}`; a session waiting for its second factor gets only `{mfa, csrf_token}`; `401` without a session; `403 restaurant_access_closed` when every membership's restaurant has closed dashboard access.
  - `POST /api/auth/password {current_password, new_password}` (`Session`) → `204`; every other session revoked; `auth.password_changed` (new event, doc 09 §4.4).
  - `PUT /api/auth/me/ui-locale {ui_locale: "en"|"kn"}` → `204` (D-28).
- Produces: `Throttle.Check(ctx, q, emailHash, ipHash, now) error` (`ErrThrottled`), `Throttle.Fail(ctx, q, emailHash, ipHash, now)`, `Throttle.Clear(ctx, q, accountKey)`, called only after a completed login (password and, where required, second factor); the per-IP token bucket `NewBucket(rate float64, burst int)` used as middleware on `/api/auth/*`.
- Events: `auth.login_succeeded {app, session_id_hash}`: a platform event for an internal user; for a restaurant user one tenant event per restaurant with an active membership (doc 09: "A (platform when internal)"); `auth.login_failed {reason, email_hash}` (class B log line with `client_ip`); `auth.session_revoked {reason}`.

- [ ] **Step 1: failing tests** (handler tests through `httpserver.Handler`, `openapitest.Check` on every response):
  - `TestLoginSetsRotatedCookie`: a pre-existing session cookie is not reused; a new one is set.
  - `TestLoginFailuresLookAlike`: unknown email, wrong password, disabled user, a restaurant user at `admin.` → the same status and body; the unknown-email path calls `DummyVerify`.
  - `TestAccountThrottle`: the 6th attempt within 15 min → 429 even with the right password; after 15 min → allowed. `TestAccountThrottleIgnoresEmailCase`: `Owner@Example.test` and `owner@example.test ` share the counter.
  - `TestIPThrottle`: 30 failures across different emails from one IP → 429 for a 31st email.
  - `TestLogoutRevokes`, `TestSessionEndpoint` (memberships through `self_read`; a `removed` membership absent), `TestUILocale` (`fr` → 400).
  - `TestClosedAccessUserCannotLogIn` and `TestClosedAccessEndsExistingSession` (a user signed in before `dashboard_access` is set to `closed` gets 403 `restaurant_access_closed` on the next request; D-04, D-31, PRD E1 AC).
  - `TestPasswordChangeRevokesOtherSessions` (wrong current password → 401 and counts towards the throttle).
  - `TestLoginLogsHaveNoSecrets`: the captured log lines of a login contain neither the password, the email, the cookie value nor the CSRF token; `client_ip` is present.
- [ ] **Step 2:** → FAIL.
- [ ] **Step 3:** implement; register the events with closed schemas.
- [ ] **Step 4:** → PASS; `pnpm openapi:lint`; `make go-lint`, `make sqlc-check`.
- [ ] **Step 5:** commit `feat(api): login, logout and session endpoints with throttling (D-100)`; push.

### Task 9: TOTP enrolment, verification and recovery codes

**Files:**
- Create: `services/api/internal/identity/handlers_totp.go`, `handlers_totp_test.go`
- Modify: `openapi.yaml`, `internal/audit/events.go`

**Interfaces:**
- Produces endpoints:
  - `POST /api/auth/totp/enrolment` (`PreMFA` for internal users; `Session` for restaurant users) → `200 {secret_base32, otpauth_uri, qr_svg}`; a pending (unconfirmed) factor is replaced; **refused with 409 `factor_enrolled` when an enrolled factor exists**, so a password alone never replaces a factor (only a TOTP reset removes one).
  - `POST /api/auth/totp/enrolment/confirm {code}` → `200 {recovery_codes: [10]}`, the session rotated and marked verified, every other session revoked; `auth.totp_enrolled {user_kind, role}`.
  - `POST /api/auth/totp/verify {code}` or `{recovery_code}` → `200 {csrf_token}`, session rotated with `mfa_verified_at`; failures count towards the account throttle (`auth.totp_failed`, class B); a used recovery code records `auth.recovery_code_used {remaining_codes}`.
- [ ] **Step 1: failing tests.**
  - `TestInternalLoginForcesEnrolment` (D-09; PRD AC "cannot reach any admin endpoint except enrollment").
  - `TestPreMFASessionReachesOnlyTOTPEndpoints` (end to end over the route table: every `Session`, `Restaurant` and `Internal` route → 401 `mfa_required`).
  - `TestEnrolledRestaurantUserNeedsCodeAtEveryLogin` (D-36, invariant 22); `TestNotEnrolledRestaurantUserLogsInWithPassword`.
  - `TestEnrolmentRefusedWhenFactorEnrolled` (both apps, also with a verified restaurant session).
  - `TestVerifyRotatesSession`: the pre-MFA cookie fails afterwards.
  - `TestTOTPCodeWorksOnceConcurrently`: two parallel verifications with the same code → one 200; the step is claimed by `UPDATE totp_factors SET last_used_step = $1 WHERE user_id = $2 AND (last_used_step IS NULL OR last_used_step < $1)`.
  - `TestPasswordSuccessDoesNotResetTOTPFailures`: 4 wrong codes, a new password login, 1 more wrong code → locked.
  - `TestRecoveryCodeWorksOnceConcurrently`: two parallel verifications with the same code → one 200, one 401.
  - `TestTOTPFailuresThrottle`: 5 failed TOTP or recovery codes (mixed) within 15 min lock the account for the password too.
  - `TestRecoveryCodesShownOnce`: no endpoint returns them again; the database holds Argon2id hashes.
- [ ] **Step 2–4:** as above → PASS; lint; OpenAPI lint.
- [ ] **Step 5:** commit `feat(api): TOTP enrolment and verification with recovery codes (D-09, D-36)`; push.

### Task 10: Email sending and password reset

**Files:**
- Create: `services/api/internal/notify/sender.go`, `smtp.go`, `ses.go`, `templates.go`, `templates/{invitation,password_reset}.txt`, `authemail_job.go` and tests
- Create: `services/api/internal/identity/handlers_reset.go`, `handlers_reset_test.go`
- Modify: `services/api/cmd/menuly/main.go` (register the job in `worker`), `openapi.yaml`, `events.go`, `.env.example`

**Interfaces:**
- Produces: `notify.Sender` interface `Send(ctx, Message) (providerMessageID string, err error)`, `Message{To, Subject, Text string}` (plain text only); `notify.NewSMTP(addr, from)`, `notify.NewSES(ctx, region, from)`; `notify.AuthEmailArgs{TokenID uuid.UUID}` (kind `notify.auth_email`, unique by `TokenID`); the job mints the token (design note 4), renders the English template (D-103), builds the link on `admin.<domain>` for an internal user and `app.<domain>` for a restaurant user, sends, sets `sent_at` and records `email.sent {template, provider_message_id}` (platform event). A run that finds `sent_at` set, or the token used or expired, does nothing.
- Produces endpoints: `POST /api/auth/password-reset {email}` → `202` always (`auth.password_reset_requested`: class A for a known user, class B log with `email_hash` otherwise); `POST /api/auth/password-reset/complete {token, password}` → `204`, every session of the user revoked, the token used, `auth.password_reset_completed`.
- [ ] **Step 1: failing tests.**
  - `TestResetRequestSameForUnknownEmail`: the same status and body for a known and an unknown email; neither path hashes a password.
  - `TestResetTokenExpiresAfter60Minutes`, `TestResetTokenWorksOnce`, `TestResetRevokesAllSessions`, `TestResetPasswordLength`.
  - `TestAuthEmailJobMintsTokenAndSends` (a fake Sender gets a link `https://app.<domain>/reset#token=…`; the database holds only the hash); `TestInternalLinksUseAdminHost` (an internal invitation and reset link start with `https://admin.<domain>/`); `TestAuthEmailJobTwice` (a second run after `sent_at` sends nothing; a retry after a failed send mints a new token and the earlier one no longer works); `TestAuthEmailJobLogsNoLink`.
  - `TestTemplatesComplete`: every template exists, is non-empty and carries the link; `TestEmailsAreEnglishOnly`: an invitation has no second-language part (D-103).
  - `TestSMTPToMailpit` (integration, skipped only when `SMTP_HOST` is unset, reported as not run then).
- [ ] **Step 2–4:** → PASS; lint; `make sqlc-check`.
- [ ] **Step 5:** commit `feat(api): email by worker job and password reset`; push.

### Task 11: API without `app_platform`

**Files:**
- Modify: `services/api/cmd/menuly/main.go` (`serverPoolSizes` drops `Platform`; `serve` opens Tenant and Public only), `services/api/cmd/menuly/event.go` (`release-deployed` writes with `app_tenant` through `platform_insert`), `services/api/internal/platform/db/db.go` (`Open` opens only the pools with a size; `Ping` pings only those), `docs/05-database-design.md` §2, `docs/10-aws-infrastructure-options.md` §4.1, `infra/README.md` (role table)
- Test: `services/api/cmd/menuly/serve_test.go`

- [ ] **Step 1: failing tests.** `TestServeDoesNotOpenPlatformPool` (the pools opened by `serve` are `app_tenant` and `app_public`); `TestReleaseDeployedUsesTenantRole`. The `pg_ident.conf` line `menuly → app_platform` stays in this release (design note 1, expand then contract); it is removed in the first release after T5 (founder decision).
- [ ] **Step 2–4:** → PASS; `make infra-check`; `go test -race ./...` with the database.
- [ ] **Step 5:** commit `fix(api,infra): the API connects without BYPASSRLS`; push.

### Task 12: Restaurant members and Owner protection

**Files:**
- Create: `services/api/internal/tenancy/members.go`, `members_test.go`, `members_integration_test.go`, `handlers_members.go`, `handlers_members_test.go`
- Create: `services/api/internal/identity/handlers_invitation.go`, `handlers_invitation_test.go`
- Modify: `services/api/internal/tenancy/queries.sql`, `store/`, `openapi.yaml`, `events.go`

**Interfaces:**
- Produces endpoints:
  - `GET /api/restaurants/{rid}/members` (`members.manage`) → members with role and status.
  - `POST /api/restaurants/{rid}/members {email, full_name, role: "manager"|"staff"}` (`members.manage`) → `201`; `user.invited {invited_role, expires_at, invitation_id}`; an Owner role is never invited here.
  - `PATCH /api/restaurants/{rid}/members/{mid} {role: "manager"|"staff", version}` → `200`; `membership.role_changed {from, to}`; `owner` is refused (400), so a Manager can never make anyone Owner.
  - `DELETE /api/restaurants/{rid}/members/{mid}` → `204`; the user's sessions for this restaurant end at their next request (the membership check), `membership.removed {membership_id}`.
  - `POST /api/admin/restaurants/{rid}/ownership-transfer {new_owner_user_id, evidence, version}` (`members.ownership_transfer`, Internal) → `200`; `membership.ownership_transferred`.
  - `POST /api/auth/invitations/accept {token, password?, full_name?}` (Public) → `200`, user and invited memberships active, `user.invitation_accepted {invitation_id, seconds_since_invite}`; the user then logs in.
- Produces: `tenancy.Members` service methods `Invite`, `ChangeRole`, `Remove`, `TransferOwnership`; each locks the restaurant's memberships (`SELECT … FOR UPDATE` on the Owner row) and enforces: the Owner's membership is never changed or removed through `ChangeRole` or `Remove`, by anyone; nobody removes their own Owner role; `TransferOwnership` makes the old Owner a Manager in the same transaction.
- [ ] **Step 1: failing tests.**
  - `TestManagerCannotChangeOwner`: a Manager's `PATCH` or `DELETE` on the Owner → 403 `owner_protected`; the Owner's own demotion → 403; `PATCH {role: "owner"}` → 400.
  - `TestOwnerAndManagerManageStaffAndManagers`; `TestStaffCannotManageMembers` (403; also covered by the permission suite).
  - `TestConcurrentOwnerChangesKeepOneOwner`: 20 parallel transfers and demotions → exactly one active Owner.
  - `TestTransferNeedsEvidenceAndInternalCapability` (empty evidence → 400; Support → 403).
  - `TestInvitationAcceptActivates`, `TestInvitationExpiresAfter7Days`, `TestInvitationTokenWorksOnce`, `TestExistingUserAcceptsWithoutPassword`, `TestOtherRestaurantMemberIs404` (isolation).
- [ ] **Step 2–4:** → PASS; lint; sqlc; OpenAPI lint.
- [ ] **Step 5:** commit `feat(api): restaurant members, invitations and Owner protection (D-41)`; push.

### Task 13: Internal users, TOTP reset and Platform Owner recovery

**Files:**
- Create: `services/api/internal/identity/internalusers.go`, `handlers_internal.go` and tests; `services/api/cmd/menuly/admin.go`, `admin_test.go`
- Modify: `openapi.yaml`, `events.go`, `infra/README.md` (recovery procedure), `docs/12-prerequisites-and-launch-gates.md` (evidence pointers)

**Interfaces:**
- Produces endpoints (admin group, `Internal`):
  - `GET /api/admin/internal-users`, `POST /api/admin/internal-users {email, full_name, role}`, `PUT /api/admin/internal-users/{id}/roles {roles}` (`user.internal_roles_changed {from, to}`), `POST /api/admin/internal-users/{id}/disable` (every session revoked, `user.disabled`) (`internal_users.manage`, Platform Owner only).
  - `POST /api/admin/users/{id}/totp-reset {verification_method}` (`auth.totp_reset`, Platform Owner only); a user cannot reset their own factor.
- Produces commands: `menuly admin invite-platform-owner --email --name`; `menuly admin break-glass totp-reset --email --issue --reason` (both refuse in `local` unless `--force-local`; both write with `app_platform`).
- Events: `auth.totp_reset {reset_by, verification_method}` (`reset_by` is a user ID or `break_glass`), `auth.break_glass_used {operator, reason}` (`operator` is the issue number label `issue-<n>`, never a name), `user.invited` for internal users.
- [ ] **Step 1: failing tests.**
  - `TestOnlyPlatformOwnerManagesInternalUsers` (Menuly Admin → 403).
  - `TestCannotLeaveFewerThanTwoPlatformOwners` (D-50): with two, demoting or disabling one → 409 `platform_owner_minimum`; with three → allowed.
  - `TestRoleChangeAndDisableRecordEvents` (disable revokes every session).
  - `TestTOTPResetRevokesSessionsAndForcesEnrolment`, `TestCannotResetOwnFactor`, `TestTOTPResetNeedsVerificationMethod`.
  - `TestInvitePlatformOwnerCommand` (creates the user, the role and the email job; records `user.invited` with `source_app = cli`).
  - `TestBreakGlassRecordsEvents` (needs `--issue` and `--reason`; records both events).
- [ ] **Step 2–4:** → PASS; lint; OpenAPI lint.
- [ ] **Step 5:** commit `feat(api): internal users and Platform Owner recovery (D-50)`; push.

### Task 14: Identity jobs and `internal.restaurant_accessed`

**Files:**
- Create: `services/api/internal/identity/jobs.go`, `jobs_integration_test.go`
- Modify: `services/api/internal/authz/access.go` (the access event), `services/api/cmd/menuly/main.go` (periodic jobs in `worker`), `events.go`

**Interfaces:**
- Produces: periodic River jobs `identity.expire_invitations` (daily 02:30 IST; records `user.invitation_expired {invitation_id}` once per token, then marks the token) and `identity.purge_expired` (daily 03:00 IST; deletes sessions, tokens and `auth_failures` 30 days past expiry, doc 05 §6).
- Produces: `internal.restaurant_accessed {reason}` recorded by the access middleware on an internal user's first access per session and restaurant.
- [ ] **Step 1: failing tests.** `TestExpireInvitationsOnce` (twice → one event), `TestPurgeKeepsRecentRows`, `TestPurgeTwiceSameState`, `TestInternalAccessRecordedOncePerSession`.
- [ ] **Step 2–4:** → PASS; lint.
- [ ] **Step 5:** commit `feat(api): invitation expiry, purge jobs and internal access events`; push.

### Task 15: Seed command for tests and journeys

**Files:**
- Create: `services/api/cmd/menuly/seed.go`, `seed_test.go`

**Interfaces:**
- Produces: `menuly seed e2e` (refused unless `MENULY_ENV` is `local` or `test`): two restaurants (`kind = 'test'`), an Owner, a Manager and a Staff user in the first, one user in the second, a Platform Owner (two, for D-50), a Menuly Admin, a Photographer and a Support user, all with the password `CHANGE_ME_E2E_PASSWORD`, internal users without a factor; prints nothing secret; idempotent.
- [ ] **Step 1: failing tests.** `TestSeedRefusedInProduction`, `TestSeedIdempotent`.
- [ ] **Step 2–4:** → PASS.
- [ ] **Step 5:** commit `feat(api): e2e seed data (local and test only)`; push.

### Task 16: `@menuly/i18n` and `@menuly/api-client`

**Files:**
- Create: `packages/i18n/{package.json,tsconfig.json,src/en.ts,src/kn.ts,src/index.tsx,src/i18n.test.tsx}`
- Create: `packages/api-client/{package.json,tsconfig.json,src/schema.d.ts (generated),src/client.ts,src/client.test.ts}`
- Modify: `package.json` (scripts `api-client:generate`, `api-client:check`; `check` runs the check), `knip` config, `pnpm-lock.yaml`

**Interfaces:**
- Produces: `en` (an object of string constants), `kn: Record<keyof typeof en, string>`; `LocaleProvider({locale, children})`, `useT(): (key: keyof typeof en, vars?: Record<string,string>) => string`, `useLocale(): {locale, setLocale}`; `type UILocale = "en" | "kn"`. The `<html lang>` attribute follows the locale.
- Produces: `createClient(): Client` (openapi-fetch, `credentials: "same-origin"`, adds `X-Menuly-CSRF` from the last session or login response on unsafe methods, and `X-Menuly-CSRF: 1` before a session exists).
- [ ] **Step 1: failing tests.** `missing Kannada key fails typecheck` (a `// @ts-expect-error` fixture), `useT interpolates`, `setLocale changes html lang`; `client adds CSRF header on POST only`, `client never sends a token in the URL`; `api-client:check` fails when `schema.d.ts` differs from a fresh generation.
- [ ] **Step 2–4:** `pnpm check` → PASS.
- [ ] **Step 5:** commit `feat(web): i18n and generated API client packages (D-28)`; push.

### Task 17: `@menuly/auth-ui` and the dashboards

**Files:**
- Create: `packages/auth-ui/src/{LoginScreen,TOTPVerifyScreen,TOTPEnrolScreen,RecoveryCodesScreen,ResetRequestScreen,ResetCompleteScreen,InvitationAcceptScreen,LanguageSwitch,AuthGate}.tsx` and tests; `packages/auth-ui/src/strings.ts` (keys into `@menuly/i18n`)
- Modify: `apps/restaurant-dashboard/src/*`, `apps/admin-dashboard/src/*` (react-router: `/login`, `/totp`, `/totp/enrol`, `/reset`, `/invite`, and a placeholder home that T6 replaces), `packages/i18n/src/en.ts`, `kn.ts`
- Create: `packages/i18n/src/kannada.test.ts`

**Interfaces:**
- Produces: `AuthGate({app, children})`: reads `GET /api/auth/session`; routes to login, TOTP verify or enrolment as `mfa` says; renders children when signed in. The screens read the token from `location.hash` and clear it from the address bar with `history.replaceState` before the request.
- [ ] **Step 1: failing tests** (Vitest + Testing Library): login error shows one generic message; the throttled message; TOTP enrolment shows the QR and the secret and requires a confirmed code; recovery codes are shown once with a "I have stored them" confirmation; the invitation screen asks for a password only for a new user; the reset screen enforces 10–128 characters before sending; the language switch calls `PUT /api/auth/me/ui-locale` and re-renders in Kannada; `the token is removed from the URL hash`.
  - `kannada.test.ts`: every `kn` value differs from its `en` value, except an allow-list of brand and format strings (`Menuly`, codes) (emails are English only, D-103, so there is no Kannada email test). It is added with the Kannada that Claude writes (D-28, D-104).
- [ ] **Step 2–4:** `pnpm check` → PASS. Claude writes the Kannada in this task.
- [ ] **Step 5:** commit `feat(web): login, 2FA, reset and invitation screens in both dashboards`; push.

### Task 18: Local HTTPS front, Playwright journeys and the browser workflow

**Files:**
- Create: `dev/Caddyfile`, `e2e/{package.json,playwright.config.ts,global-setup.ts,journeys/*.spec.ts,fixtures/tosser/index.html}`, `.github/workflows/browser.yml`
- Modify: `Makefile` (`dev-web`, `e2e`), `docker-compose.yml` (none expected), `README.md`, `docs/13-development-workflow-and-tooling.md` (§2.7 as built), `CLAUDE.md` (the `make e2e` command)

**Interfaces:**
- Produces: `make e2e`: builds the apps, runs `menuly migrate up` and `menuly seed e2e` on a fresh local database, starts the API, the worker, Mailpit and Caddy (`dev/Caddyfile`), and runs Playwright (`--trace off`) in Chromium, Firefox and WebKit at desktop and a mobile viewport. Hosts `app.menuly.localhost`, `admin.menuly.localhost`, `test-a.menuly.localhost` resolve to 127.0.0.1 (`/etc/hosts` in CI).
- Journeys (each screen also runs `@axe-core/playwright` with no violation of WCAG 2.1 A and AA):
  - `internal-first-login`: Platform Owner logs in → forced enrolment → TOTP from the secret → recovery codes → admin home; logout; log in again with a recovery code; that code fails the next time.
  - `restaurant-invitation`: the Owner invites a Staff user (API call from the test, T6 builds the screen) → Mailpit holds the English email → the link opens `/invite#token=…` → password set → login → no TOTP asked.
  - `restaurant-optional-totp`: a Staff user enrols TOTP → logout → login asks for the code.
  - `password-reset`: reset email from Mailpit → new password → the old session is gone.
  - `ui-language`: switch to Kannada on the login screen (kept in `localStorage`, sent with login) → the home renders the Kannada strings; the choice survives a new login in a fresh browser context.
  - `cookie-tossing` (doc 12): a page on `test-a.menuly.localhost` sets `menuly_app` with `Domain=.menuly.localhost`, `__Host-menuly_app` with `Path=/api`, and a `__Host-` cookie with a `Domain` attribute; the browser refuses the third; the signed-in user stays signed in as themselves and is never signed in as another session. The duplicate-name case is a crafted request from the test (`Cookie` header with two `__Host-menuly_app` values) → 401, since a browser cannot hold two such cookies.
  - `admin-cookie-not-on-app`: the admin cookie is never sent to `app.` or a restaurant host.
- Produces: `.github/workflows/browser.yml`, check name `Browser tests`, on pull requests and pushes to `main`, PostgreSQL 17 service, pinned action SHAs, Playwright browsers cached, the HTML report uploaded only on failure.
- [ ] **Step 1:** write the journeys; `make e2e` → FAIL where the front end or the wiring is missing.
- [ ] **Step 2:** wire the front, the config and the workflow until `make e2e` passes locally (Chromium at least; Firefox and WebKit where the container has them, otherwise in CI, reported as such).
- [ ] **Step 3:** `zizmor .github/` and `make security-check` → clean.
- [ ] **Step 4:** commit `test(e2e): Playwright journeys for login, invitation, TOTP and cookie boundaries`; push. The founder adds `Browser tests` to the ruleset (doc 13 §3.9).

### Build-phase end checks

- [x] `make check` passes (on `f526a7e`).
- [x] `make migrate` and `make rlscheck` on the local stack (PostgreSQL 16); `go test -race -count=1 ./...` with `MENULY_TEST_DATABASE_URL`: all packages ok; `TestSMTPToMailpit` skips without `SMTP_HOST` and passed when run against a local Mailpit.
- [x] `make infra-check` passes.
- [x] `make e2e` through `dev/Caddyfile`: Chromium desktop and mobile 14 of 14 passed here; Firefox and WebKit not run here (not installed), 42 of 42 in CI (`Browser tests` on `f526a7e`). `make dev-web` not started on its own; `make e2e` serves the built dashboards through the same Caddyfile.
- [x] `make release` builds (after installing `zstd` in the container); the package holds `menuly-env` (api, worker and migrate env files) and `menuly-deploy`.

## Exit check (doc 06 T5) and evidence

| Item | Evidence (filled in during the build) |
|---|---|
| Email/password login and logout | Task 8 tests; journey `internal-first-login` |
| Sessions with `__Host-` cookies per app | `TestCookieAttributes`, `TestSessionLimitsFollowD100`; journey `admin-cookie-not-on-app` |
| CSRF (token + Origin + header) | `TestUnsafeMethodNeedsOriginHeaderAndToken`, `TestCSRFTokenBoundToSession` |
| Strict CORS | `TestNoCORSHeaders` |
| Host validation per route group | `TestGroupOf`, `TestRouteOutsideGroupIs404` |
| Duplicate-cookie rejection | `TestDuplicateSessionCookieIsUnauthenticated`; journey `cookie-tossing` |
| Password reset | Task 10 tests; journey `password-reset` |
| Invitations | Task 12 tests; journey `restaurant-invitation` |
| Mandatory internal TOTP with recovery codes | `TestInternalLoginForcesEnrolment`, `TestRecoveryCodeWorksOnceConcurrently`; journey `internal-first-login` |
| Optional TOTP for every restaurant user (D-36) | `TestEnrolledRestaurantUserNeedsCodeAtEveryLogin`; journey `restaurant-optional-totp` |
| Owner protected (D-41) | `TestManagerCannotChangeOwner`, `TestConcurrentOwnerChangesKeepOneOwner` |
| Platform Owner recovery (D-50) | Task 13 tests; procedure in `infra/README.md`; rehearsal in T14 (not run) |
| Roles and capabilities seeded (D-41, D-41a) | Task 4 tests |
| Internal access policy `all_restaurants` | `TestInternalReadFollowsAccessMode`, `TestRestaurantAccess` |
| `i18n` with English and Kannada and a per-user UI language | Task 16 and 17 tests, `kannada.test.ts` with Claude's Kannada; journey `ui-language` |
| Isolation and permission suites green | `TestPermissionSuite`, `TestIsolationSuite`, `TestEveryRouteHasARule`, Task 3 isolation tests, `TestOtherRestaurantMemberIs404` |
| Caddy log without query string and client IP | `check.sh` assertions (Task 1) |
| Worker and migration env files without the API's keys | `test-menuly-env.sh` (Task 1) |
| API without `app_platform` (founder decision) | `TestServeDoesNotOpenPlatformPool`, `TestReleaseDeployedUsesTenantRole`; the `pg_ident.conf` line stays until the release after T5 (founder, Handoff) |
| Playwright with axe in CI; completeness test (doc 13 §2.7) | `browser.yml` run; `TestEveryRouteHasARule` |

Not verifiable without the instance (reported as "not run" until the T14 rehearsal): SES delivery from the instance, the three env files on the real instance, the access-log filter on live traffic, the break-glass command through Session Manager.

## Progress

| Task | State | Commit |
|---|---|---|
| Plan | approved by the founder (2026-12-15); spec review done, findings applied | see git log |
| 1 Caddy access-log filter, env files | done; task review clean (5 minor, for the final review); `make infra-check` passed | `7128b01` |
| 2 Log redaction for `email_hash`, `client_ip` | done; task review clean (2 minor, for the final review); `make go-test`, `make go-lint` passed | `4c6b13b` |
| 3 Identity migration and RLS policies | done; task review clean (5 minor, for the final review); `make migrate`, `make rlscheck`, `go test -race ./...` with the local database (PostgreSQL 16) passed | `df6ffdd` |
| 4 Capability registry and system roles | done; founder decisions D-101 (internal capabilities, approval on behalf with evidence); task review clean after 3 fix rounds; `go test -race ./...`, `make go-lint`, `make migrate` twice (no change) passed | `6f29f95`, `f93a92f`, `c4a9d53`, `caa2062`, `0842c7a` |
| Founder follow-ups | `app_readonly` without `password_hash`; D-16, PRD and D-101 items g, h; review clean; `make check` passed on `d3b22d0` | `3fbe22d`, `33e0c3b`, `44ff49f`, `d3b22d0`, `582588d` |
| 5 Passwords, tokens, TOTP and keys | done; TOTP per RFC 6238 without a library; recovery codes Argon2id; task review clean after 1 fix round (6 minor, for the final review); `make check` and a 30 s fuzz passed | `8003d2d`, `9058f6a` |
| 6 Sessions and cookies | done; `Lookup` bound to the app, `Rotate` only on a live session; the revoke reason goes in `auth.session_revoked`, not a column; task review clean after 1 fix round (4 minor, for the final review); `make check` passed | `7cbc3df`, `ab9f7e0` |
| 7 Host groups, client IP, CSRF and access middleware | done; `db.Scope` replaces `TenantScope`; `dashboard_access = 'none'` refuses, `read_only` passes; permission and isolation suites run over the route table plus test-only probe routes; task review clean after 1 fix round (8 minor, for the final review); `make check` passed | `82fe852`, `6cc99f7` |
| 8 Login, logout, session and UI language | done; D-100 lock lasts 15 min from the failure that reaches the limit; each attempt is reserved under a per-key advisory lock before Argon2id; task review clean after 1 fix round (6 minor, for the final review); `make check` and `make rlscheck` passed | `122580f`, `7ade460` |
| 9 TOTP enrolment, verification and recovery codes | done; QR as server-side SVG (`internal/platform/qrsvg`, `boombuler/barcode` v1.1.1); confirm also returns `csrf_token`; task review clean (6 minor, for the final review; one question for the founder in the handoff); `make check` passed | `28796c0` |
| 10 Email sending and password reset | done; `app_tenant` enqueues only its own `notify.auth_email` job through the RLS policy `auth_email` on `river.river_job`; task review clean (5 minor; two fixed in the follow-up); `make check`, `make migrate`, `make rlscheck`, `make go-vuln` passed; `TestSMTPToMailpit` not run (no Mailpit here) | `1c05e9a` |
| Round B follow-ups | the founder's password at enrolment for restaurant users; `serve` fails without the auth email queue; `tenant_isolation` on `river.river_job` excludes `notify.auth_email`; review clean (4 minor, for the final review); `make check`, `make migrate`, `make rlscheck` passed; CI green on `2a0e85e` | `1055411`, `7136502`, `2a0e85e` |
| Reset email limit (D-102) | the founder's limit: at most 3 password reset emails per hour per account, the same `202` over the limit; review clean (4 minor, for the final review); `make check` passed | `2d622ac` |
| 11 API without `app_platform` | done; `serve` opens `app_tenant` and `app_public`; `release-deployed` writes with `app_tenant` through `platform_insert`; migration `00005` grants `app_tenant` `SELECT` on `goose_db_version` (expand-only); the `pg_ident.conf` line `menuly → app_platform` stays in this release; task review clean (4 minor, for the final review); `make check`, `make migrate`, `make rlscheck`, `make infra-check` passed | `230f39c` |
| 12 Restaurant members and Owner protection | done; member changes serialized by a per-restaurant advisory transaction lock; the transfer request's `version` is the current Owner's membership version; failed invitation accepts count only towards the D-100 per-IP limit, body validation first; transfer evidence at most 2,000 characters **[R]**; `ui_locale` on accept; shared JSON helpers in `httpx`; no migration; task review clean after 1 fix round (11 minor, for the final review); `make check` passed | `4073032`, `f0e5e08` |
| 13 Internal users, TOTP reset and Platform Owner recovery | done; internal invitations accepted only at `admin.`, restaurant ones only at `app.`; the D-50 minimum counts active holders of `internal.users.manage` under a per-transaction advisory lock (concurrency test); `verification_method` is `video_call`, `in_person` or `phone_known_number`, `break_glass` for the command; one email validator (`identity.ValidateEmail`); break-glass runbook in `infra/README.md`, rehearsed in T14; no migration; task review clean after 1 fix round (10 minor, for the final review); `make check` passed | `760b42f`, `b31debb` |
| 14 Identity jobs and `internal.restaurant_accessed` | done; `identity.expire_invitations` (02:30 IST) and `identity.purge_expired` (03:00 IST) in the worker, a fixed +05:30 zone; migration `00006` adds `auth_tokens.expired_at`, also set by every path that cuts an invitation short; invited memberships stay `invited`; a failed access event fails the request; the in-process access set is bounded by session expiry and 10,000 entries; task review clean after 1 fix round (6 minor, for the final review); `make check`, `make migrate`, `make rlscheck` passed; wall-clock firing not run (T14) | `0a2c277`, `4f7a3fd` |
| 15 Seed command for tests and journeys | done; `menuly seed e2e` refused unless `MENULY_ENV` is `local` or `test`, before any connection; fixtures without domain events; idempotent (state compared after one and two runs); task review clean (5 minor, for the final review); `make check` passed; the binary not run end to end (from Task 18) | `0e94a0a` |
| Email language (D-103) | the founder's decision: every email in English only; the Kannada email templates and the bilingual invitation removed; review clean (2 minor, for the final review); `make check` passed | `c7f6aad` |
| Kannada by Claude (D-104) | the founder's decision: Claude writes the Kannada dashboard strings, no founder review; register, `CLAUDE.md`, rules, docs 00, 06, 13 and this plan updated; `make check` passed | `d6bfb6a` |
| 16 `@menuly/i18n` and `@menuly/api-client` | done; `kn` typed from `en`; client adds `X-Menuly-CSRF` on unsafe methods, resets it to `1` after logout and on a 401 `unauthenticated` only; `api-client:check` in `pnpm check` with an automated drift test; task review clean after 2 fix rounds (5 minor, for the final review); `pnpm check`, `make check` passed | `06d0c6b`, `dc0fd05`, `96c6dec` |
| 17 `@menuly/auth-ui` and the dashboards | done; screens for login, TOTP verify and enrolment, recovery codes, reset, invitation, language; react-router 8.5.4; QR as `<img>` data URI; paused notice at login; the 403 `restaurant_access_closed` of `GET /api/auth/session` carries `csrf_token` so logout works from the paused screen; invitation guidance on 400; task review clean after 1 fix round (10 minor, for the final review); `pnpm check`, `make check` passed | `6a1478e`, `e39618b` |
| 18 Local HTTPS front, Playwright journeys, browser workflow | done; 7 journeys with axe (WCAG 2.1 A and AA); `dev/Caddyfile` gives each API request its own `X-Forwarded-For` (local only) so journeys pass the auth bucket; `@playwright/test` 1.66.0; `browser.yml` (`Browser tests`, PostgreSQL 17), added to the `main` ruleset by the founder; task review clean after 1 fix round (7 minor, for the final review); `make e2e` Chromium 14/14, CI 42/42; `make check`, `make security-check` passed | `7032ed6`, `f526a7e` |
| Review phase | done; `/code-review high`, `security-reviewer`, `spec-reviewer`, the build's 73 open minors, claude-security "scan changes" (1 finding) and `/run` (3 bugs); fix batches A1–E and controller fixes; CodeQL alert R29 fixed; every finding fixed, carried or accepted (Review phase section); final run passed; CI green on `7a5b390` | `9c2c575` … `7a5b390` (Review phase section) |
| Close phase | done; doc 06 (T5 completed; items carried to T6, T8, T10, T11, T14) and doc 00 §0 updated | see git log |

## Review phase

Reviews run on `66d9dc1` against `main` (merge base `2e5c94e`): `/code-review high`, `security-reviewer`, `spec-reviewer`, and a check of every Minor finding left by the build's task reviews (109 items: 73 present, 24 already fixed, 12 process notes). No Critical or High finding. After the fixes: claude-security "scan changes" (medium, on `2eb411b`: 1 finding, Medium, verified 3 of 3; F1) and `/run` (the real stack in Chromium; R26–R28). The scan's report folder is git-ignored and stays on the machine; F1 is recorded below.

**Founder decisions (2026-12-15):** R1: at most 4 Argon2id computations at once in the API, a request waits up to 5 s, then 503 `busy` with `Retry-After`, and `GOMEMLIMIT` in the API unit. R4: the reset request does the same database work for every email. R6: an invitation to a Menuly team member's or a disabled user's email answers like any other and does nothing; an invited member is listed with the name the inviter typed until they accept; no invitation limit. R26: the per-IP auth bucket counts only unsafe methods. F1: accepted and recorded in doc 03 §12. Workflows turned on in `.claude/settings.json` for the scan. Documents (left to Claude): the register cells state the current rule with a reference to D-101; the D-89 wording stays; `REVIEW.md`, the reviewer agents and `.claude/rules/backend.md` are updated.

Disposition: **fix** (with a test where behaviour changes), **carry** (step named, recorded at close in doc 06), **accept** (reason given). Batches: A1, A2 identity; B tenancy and authz; C front end and journeys; D infrastructure and documents; E the findings of the scan and `/run`. Commits: A1 `9c2c575`, `b0eba28`, `e93032e`, `e0ba6f2`; A2 `be1fdef`, `9bec130`, `1963cec`, `c175512`; B `e80a93e`, `9c66852`, `e944686`, `8b29e51`; C `16a6ca2`, `0525443`; D `ead5439`, `84628d1`, `24220e5`, `14b945f`; E `2bc71f7`, `bda0273`. Controller fixes: `4604604` (axe waits for transitions; a flaky `color-contrast` on `/totp`), `67eb9e2` (a Menuly-team actor keeps its role on tenant events; found reviewing A2's R12), `61884c8` (doc 09 lists the filtered headers), `2eb411b` (workflows), `01d6d9a` (report folders ignored).

### Whole-branch findings

| ID | Sev. | Finding (source) | Disposition |
|---|---|---|---|
| R1 | Medium | Unbounded concurrent Argon2id (19 MiB each) can push the API past `MemoryMax=512M` without a login (sec) | fix A1 |
| R2 | Medium | A paused restaurant (`dashboard_access = 'read_only'`) can still invite, change and remove members; D-04 makes every restaurant role read-only (code-review) | fix B: unsafe methods on restaurant routes answer 403 `restaurant_read_only` |
| R3 | Medium | "Ask for a new link" after a dead reset link leaves the same form on screen (code-review) | fix C |
| R4 | Low | Reset request: an active account answers a few ms later (code-review, sec) | fix A1 (founder) |
| R5 | Low | Caddy access log keeps `X-Menuly-CSRF` (and `Referer`) (sec, spec) | fix D |
| R6 | Low | Invite answers 409 `email_unavailable` for team and disabled emails; lists an existing user's own name to the inviter (code-review, sec) | fix B (founder) |
| R7 | Low | Invitation accept and member remove or re-invite lock rows in opposite orders; a removal mid-accept gives 500 (sec, known #3) | fix B |
| R8 | Low | Two concurrent accepts for one new user: the second password is silently dropped (sec, known #2) | fix B |
| R9 | Low | Transfer with no active Owner answers 500; a disabled user can become Owner (code-review, sec, known #4) | fix B: 409 `no_active_owner`; the new Owner must be an active restaurant user |
| R10 | Low | Empty `InternalUsers.Capability` turns the D-50 guard off (sec, known #1) | fix A2: fail closed |
| R11 | Low | Either-scope `user.invited` and `user.invitation_accepted` let a restaurant invitation be recorded as a platform event (sec, known #5) | fix B |
| R12 | Low | A restaurant user's TOTP reset records `auth.session_revoked` as a platform event (sec, spec, known #6) | fix A2: per active membership, as `recordAs` |
| R13 | Low | Two first invitations of one new email at once: one answers 500 (code-review; task 13 #8) | fix B (members) and A2 (internal users): lock on the email |
| R14 | Low | `accessSet.once` holds the process-wide mutex during the event write (code-review; task 14 #1) | fix B |
| R15 | Low | `identity.expire_invitations` runs one query per token (code-review) | fix B |
| R16 | Low | Register cells D-12, D-13, D-16, D-41, D-41a carry "Amended by D-101 … no longer holds" history wording (code-review, spec) | fix D (founder left it to Claude) |
| R17 | Low | D-89 (Confirmed) wording changed in the build (code-review) | accept: the founder keeps it; it describes the current logs |
| R18 | Medium | Docs 00, 08, 12, 13 and `spec-reviewer.md` still say dietary and allergen data are approved in the app only (D-101 f) (spec) | fix D |
| R19 | Medium | Doc 03 §6.2, doc 05 §2 and §4, doc 10, `REVIEW.md`, `.claude/rules/backend.md` and `security-reviewer.md` describe `app_platform` as if the API used it (spec) | fix D |
| R20 | Medium | Carry-overs only in the plan file: the D-75 contract step (`pg_ident.conf` line, `menuly.env`), D-101 (e) member management by the Menuly team, the T8 approval values (spec) | close: doc 06 rows T6, T8 and doc 00 §0 |
| R21 | Low | Doc 05 `auth_failures.key` comment out of date (spec; task 3 #4) | fix D |
| R22 | Low | Doc 03 §5 (commands, TOTP library), §10 (password maximum, Argon2id parameters), §13 (`auth-ui`) out of date (spec) | fix D |
| R23 | Low | PRD FR-1.6 and doc 12 G3 do not reflect D-101 (g, f, h) (spec) | fix D |
| R24 | Low | A `Session` route rule needs no recorded reason, against design note 6 and doc 13 §2.7 (spec) | fix B: `Session` rules need a reason |
| R25 | Low | Doc 12 G3 items without evidence pointers (spec) | fix D |
| R26 | Medium | The per-IP bucket on `/api/auth/*` counted every request, the session read of each page load included: people behind one shared address got 429 in normal use (`/run`) | fixed E (founder): unsafe methods only |
| R27 | Low | A link opened in a tab that already shows `/reset` or `/invite` changes only the hash: the token was not read and stayed in the address (`/run`; a round D minor) | fixed E |
| R28 | Medium | A signed-in browser sent the session's CSRF token to the pre-session routes, which want `1`: a signed-in user could not accept an invitation to a second restaurant (`/run`) | fixed E: the client sends `1` on those four routes; journey |
| F1 | Medium | The suppressed invitation (R6) still shows in the member list (absent) and on remove or change-role (404), so a Manager can learn that an email is a team or disabled account (claude-security) | accept (founder): only an Owner or Manager can try, each try is logged, an internal account also needs its second factor; doc 03 §12 |
| R29 | High (CodeQL) | `e2e/global-setup.ts` turned certificate verification off in the Caddy readiness probe added in batch C (`rejectUnauthorized: false`; test code only) | fixed `91a3a22`: the probe trusts Caddy's local root; `make e2e` 16/16 |

### Build minors still present

| IDs | Disposition |
|---|---|
| t5-1 TOTP modulus from `TOTPDigits`; t5-2 invalid IP address shares one bucket; t5-3 production refuses `CHANGE_ME` and equal keys; t5-4 recovery code checked as ASCII first; t9-1 one `recordPlatform` helper; t9-2 decrypt the TOTP secret before reserving an attempt; t9-3 neutral log key for the factor; t9-5 walk an enrolled internal user; t9-6 document `enrolFactor`; fb-1 enrolment 401 wording; fc-a job count in the concurrency test; fc-b `user_id` on the limited log line; fc-d full header equality | fix A1 |
| t6-1 one `now` per session insert; t6-2 test errors checked; t6-3 drop the unused `reason` parameter; t6-4 `Rotate` comment; t13-4 `auth.session_revoked` only when a session was revoked; t13-5 issue number at most 9 digits; t13-6 `TargetID` on `auth.break_glass_used`; t13-7 `errors.Is` in the refusal test; t14-2 purge keeps unrecorded expired invitations; t14-3 zone named `IST`; t14-5 idle-expiry purge case; t15-1, t15-2 seed checks state; t15-4 refusal test per environment; fd-1 template comment check; t2-b key case variants; t11-a, t11-b, t11-c comments | fix A2 |
| t12-4b same-role change is a no-op; t12-5 audit order in the Owner race test; t3-1 schema-qualified names in the two functions (migration 00007); t3-2 test with both settings; t3-4 test comment; t7-3 snapshot includes assignments; t7-5 single-connection settings test; t7-6 HEAD comment; t7-8 `[::1]` | fix B |
| t17-2 spaced suffix in `kannada.test.ts`; t17-4 `/reset` and `/invite` usable while the session read fails or access is closed; t17-5 `LogoutButton` rejection; t17-6 422 mapped by field; t17-7 `@testing-library/react` declared; t17-9 Kannada polish; t18-1 `X-Forwarded-For` override only for `make e2e`; t18-3 axe on both login screens and the success states; t18-4 global setup waits for the worker and an HTTPS answer; t18-5 comment asserted; t18-6 tosser dead code | fix C |
| t1-2 `menuly-env` before the unit install; t1-3 `Referer` filtered; t1-5 README wording; fr-1 doc 05 role comment; fd-2 plan parenthetical | fix D |
| t1-1 the four `mv` are not atomic as a set | accept: the next deploy renders them again; one-time window |
| t7-2 isolation suite proves reachability of A only on probe routes | accept: probes cover every access kind; handler tests reach A on the real routes |
| t7-4 a `Scope` with only `UserID` passes `InTenantTx` | carry T6: restaurant stores take a scope with `RestaurantID` (RLS fails closed meanwhile) |
| t7-7 four or five round trips before a handler | carry T14: measure in the load rehearsal |
| t9-4 a recovery attempt runs up to 10 Argon2id checks | carry T14 (bounded by R1's cap and the throttles) |
| t11-d `TestServeDoesNotOpenPlatformPool` checks `db.Open`, not `serve` | accept: `serve` has one pool-opening path, covered by the release-deployed test |
| t13-9 `ListInternalUsers` without a cursor | accept: a team of a few users (D-50); revisit if it passes 100 |
| t14-4 pool parameter types | accept: cosmetic |
| t14-6 no index for the session purge | carry T14: measure at pilot size |
| t15-3 seed writes no slug history | carry T6 (already in the handoff) |
| t15-5 `MENULY_ENV` defaults to `local` | accept: the instance env files set `production` |
| t16-e `LocaleProvider` ignores later prop changes | accept: `setLocale` is the only way to change it |
| t16-f second JSON parse per response | accept until measured (performance rule) |
| t16-g "never in a URL" test uses parameter-less URLs | accept: the generated types allow no token parameter |
| t17-3 the language switch reads "Kannada" in Latin script | carry T10 (product choice, in the handoff) |
| t18-7 Caddy built on every browser run | accept: CI time only |

### Final run (after the review fixes, on `01d6d9a`)

- `make check` passed (Go tests with `MENULY_TEST_DATABASE_URL`, `pnpm check`).
- `make migrate` (migrations 1–7) and `make rlscheck` (`schema "public" OK`) on the local PostgreSQL 16; `make infra-check` passed.
- `make e2e` Chromium desktop and mobile: 16 of 16 (8 journeys); Firefox and WebKit run in CI only.
- `/run`: login and logout, admin first login with TOTP enrolment and recovery codes, reset by email link and a dead link, an invitation listed under the typed name, a suppressed invitation, accept and first login, admin second login with a recovery code. Not run: the 503 `busy` path (needs more concurrent password checks than a browser sends; covered by handler tests).
- CI on the last push: see the Handoff.

## Handoff

- **Goal:** T5 identity, 2FA and capability authorization (doc 06 row T5).
- **Status:** build, review and close phases done. Review commits are listed per batch in the Review phase section (`9c2c575` to `7a5b390`, 31 commits on `66d9dc1`). Close: the carried items are in doc 06 rows T6, T8, T10, T11 and T14, the state and the founder's steps after the merge in doc 00 §0.
- **Files changed (review phase):** `services/api/internal/` (identity, tenancy, authz, platform config, db and logging, httpx, audit, notify, httpserver), `services/api/cmd/menuly/` (admin, seed, main), `services/api/migrations/00005` (comment) and `00007` (new: `restaurant_memberships.invited_name`, schema-qualified function bodies), `services/api/openapi/openapi.yaml`, `packages/` (api-client, auth-ui, i18n), `e2e/` (global setup, journeys, fixture), `dev/Caddyfile`, `dev/e2e-client-ip.caddy` (new), `infra/instance/` (Caddyfile, `menuly-deploy`, `menuly-env`, `menuly-db-setup`, `menuly-api.service`), `infra/scripts/check.sh`, `infra/README.md`, docs 00, 02, 03, 05, 07, 08, 09, 10, 12, 13, this plan, `REVIEW.md`, `.claude/agents/security-reviewer.md` and `spec-reviewer.md`, `.claude/rules/backend.md`, `.claude/settings.json` (`enableWorkflows`), `.gitignore`, `.prettierignore`.
- **Decisions made (founder, 2026-12-15), all recorded in the Review phase section:** R1 Argon2id cap (4 at once, 5 s wait, 503 `busy`, `GOMEMLIMIT=400MiB`); R4 the same database work for every reset request; R6 invitations to team or disabled emails answer like any other and do nothing, an invited member is listed under the typed name, no invitation limit; documents and reviewer configuration left to Claude (register cells in current-state wording, D-89 kept, `REVIEW.md`, agents and backend rule updated); workflows on for claude-security; the scan run; R26 the auth bucket counts only unsafe methods; F1 accepted and recorded in doc 03 §12.
- **Questions for the founder:** none open. Suggested, not a gate: a Kannada speaker reads the dashboard strings once before the pilot.
- **Commands and tests run (final run, `01d6d9a`, then `91a3a22`):** `make check` passed (Go tests with `MENULY_TEST_DATABASE_URL`); `make migrate` (1–7) and `make rlscheck` (`schema "public" OK`) on PostgreSQL 16; `make infra-check` passed; `make e2e` Chromium 16/16 (also after the R29 fix); `/run` on the real stack in Chromium (login and logout, admin enrolment and recovery codes, reset by email and a dead link, invitation, suppressed invitation, accept, recovery-code login) passed after the R26–R28 fixes. CI on `7a5b390`: every check green, CodeQL and `Browser tests` (all six projects) included. Not run: the 503 `busy` path end to end (handler tests cover it), Firefox and WebKit locally, PostgreSQL 17 locally, anything on the instance.
- **Review results:** no Critical finding. Highest: R29 (CodeQL High, test code), R1 (Medium), F1 (Medium, accepted), R2, R3, R18–R20, R26, R28 (Medium). Every finding is fixed, carried with its step, or accepted with a reason (Review phase section). No open finding. claude-security: 1 finding, verified 3 of 3; its report (`CLAUDE-SECURITY-20261215-165010/`) is git-ignored and stays on this machine.
- **Open issues and known limits (for the close, into doc 06 and doc 00):**
  - **R20:** carry to doc 06 and doc 00 §0: the D-75 contract step in T6 (remove the `pg_ident.conf` line `menuly → app_platform` and `/etc/menuly/menuly.env`); D-101 (e) member management by the Platform Owner and Menuly Admin (`restaurants.members.manage` is seeded, no route); the T8 values for `approvals.approver_capacity` and the evidence rule.
  - **Carried by the review:** T6: restaurant stores take a scope with `RestaurantID` (t7-4), the seed's slug history (t15-3), the dashboards' near-duplicate `App`, `Home` and `main`, a link to `/totp/enrol` from Home. T10: the language switch label in Latin script (t17-3), placeholder design tokens. T11: the dashboard's read-only state (the API already refuses with 403 `restaurant_read_only`). T14: request round trips before a handler (t7-7), recovery-code Argon2id cost (t9-4), the session purge index (t14-6), the break-glass runbook and daily jobs across restarts, the 503 `busy` path under load.
  - **After the merge (founder):** the Release run on the merge commit, then _Deploy_ with its full SHA; then two Platform Owners invited with `menuly admin invite-platform-owner` (runbook "Platform Owner recovery and break-glass"), each enrolling the second factor and storing recovery codes offline.
  - F1: a Manager can still tell from the member list that an invited email is a team or disabled account (accepted).
  - `internal.restaurant_accessed` may be recorded again after a restart (in-process set).
  - Whether access logs without visitor IPs meet the CERT-In log rule is a counsel question before scaling (D-96).
  - The founder reports when the cost-allocation tags `project` and `environment` are active.
- **Traps found:**
  - A worker restart of this container stops PostgreSQL (`sudo pg_ctlcluster 16 main start`) and drops the `*.menuly.localhost` lines from `/etc/hosts`.
  - Running the stack by hand behind `dev/Caddyfile` without the e2e client address shares one bucket for all requests; scripted flows outrun 1 request a second.
  - A link opened in the same tab as `/reset` changes only the hash; drive email links in a fresh page, as a mail client does.
  - Prettier does not read a nested `.gitignore`: a claude-security report folder failed `pnpm check` until it was ignored at the root.
  - An implementer subagent can stop mid-task (an expired sign-in): its uncommitted work stays in the tree; read the whole diff, run the checks, then commit.
  - `recordScoped` set the actor's role from the target's membership; an internal actor now keeps its own role.
- **Lessons (proposed, for the founder's approval):**
  - `REVIEW.md` line: an anti-enumeration answer is checked against every follow-up endpoint (lists, removes, updates), not only the first response (F1).
  - `REVIEW.md` line: a rate limit on a path prefix states which methods it counts; reads that every page load makes are never limited with credential checks (R26).
  - `.claude/rules/frontend.md`: the client's CSRF value per route follows the server's rule for that route (pre-session routes always send `1`), with a test that holds a session token (R28).
  - `.claude/rules/testing.md`: test helpers never turn certificate verification off; they trust the local CA (R29).
  - `/run` on the real stack before the claude-security scan in each review phase: it found three bugs the reviews missed.
  - The earlier lessons (rounds B, C and D) still wait for the founder.
- **Next action:** T5 is closed (doc 00 §0 and doc 06 updated). The pull request is opened when the founder asks; T6 starts with `/start T6` after the merge and the founder's go-ahead.
