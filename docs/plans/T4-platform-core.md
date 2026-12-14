# T4 Platform core and observability foundations: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (CLAUDE.md: T4 is not a subagent-driven step). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the platform layer every later step builds on: configuration, JSON logs for journald, errors, database roles and RLS helpers, the audit writer with the event registry, River jobs and the worker, the internal TLS endpoint, `restaurants.kind`, the `release.deployed` event and a 10 s shutdown deadline.

**Architecture:** one Go binary (`services/api/cmd/menuly`) with modes `serve`, `worker`, `migrate`, `db roles`, `event` and `healthcheck`. It connects to PostgreSQL through one `pgxpool` per database role (doc 05 §2). The roles come from an embedded, idempotent SQL file. On the instance, `pg_ident.conf` maps the OS user `menuly` to those roles (D-95). Domain events go to `audit_logs` in the caller's transaction, after validation against the registry's JSON schemas. Jobs use River in its own schema `river`.

**Tech stack:** Go 1.27.5, `net/http` + `chi` v5, `pgx/v5` (`pgxpool`), `goose` v3, `riverqueue/river` with `riverpgxv5`, `sqlc` (as a `go tool`), `github.com/google/uuid` (UUIDv7), `github.com/santhosh-tekuri/jsonschema/v6`, `github.com/getkin/kin-openapi` (tests only), `log/slog`.

**Spec:** doc 06 row T4; doc 03 §4, §5, §6, §9, §10; doc 05 §1, §2, §3.2, §3.8 (`app_public`), §3.11, §3.12; doc 09 §3, §4.1–4.3, §4.10, §5.2, §13.1 F1–F4, F11; doc 13 §2.7, §4 (T4 row); `infra/README.md` "Notes for T4 and later steps"; D-02, D-26, D-49, D-70, D-75, D-84, D-87, D-95; doc 09 §13 F7 (the `kind` part).

## Global Constraints

- The repository is public: no secrets, keys or personal details; test values are obvious placeholders (`CHANGE_ME…`, `00000000-…`).
- Logs: JSON on stdout; every line has `ts`, `level`, `msg`, `app_version`, `env`, plus `request_id`, `restaurant_id`, `user_id`, `route`, `status`, `duration_ms` where known (doc 09 §5.2). Never logged: passwords, session tokens, cookies, reset or invite links, request bodies, full user agents (doc 03 §10). No Sentry (D-26).
- Errors: RFC 9457 problem details (`application/problem+json`), no internal detail in responses.
- IDs: UUIDv7 generated in the application; `audit_logs.id` is `bigint identity` (doc 05 §1).
- Tenant isolation: `SET LOCAL app.restaurant_id` inside the transaction. With no setting, tenant queries return zero rows. `FORCE ROW LEVEL SECURITY` on every tenant table (doc 05 §2).
- Roles: `app_migrator` owns all objects; `app_tenant` is subject to RLS; `app_platform` has `BYPASSRLS` and is used only by internal repositories; `app_public` gets column-level `SELECT` only; `app_readonly` gets `SELECT` (doc 05 §2).
- Event names follow `<entity>.<past_tense_action>`. Payload schemas are closed objects. An unregistered name fails (doc 09 §4.1).
- Shutdown deadline: API **10 s** (doc 06 T4), below the unit's `TimeoutStopSec=30`.
- Database on the instance: Unix socket, peer authentication only, no passwords (D-95). `max_connections = 40` (user data).
- Migrations: expand/contract, forward-only in production (D-75). `migrate up` runs before the switch, as a separate step.
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu apply`, no AWS commands, no deploy.
- New Go dependencies: reason in the commit message, latest release at build time, pinned in `go.mod`.

## Review Focus

1. **Caddy's `ask` with unusual names:** upper case, a trailing dot, a port, a nested label (`a.b.<domain>`), the bare domain, `app.`, `admin.`, punycode, an empty value, a 300-character value. Expected: 200 only for the exact `<slug>.<domain>` of an existing or retired slug; 404 for everything else; never a 500. Test: Task 8 `TestParseRestaurantHost` table and `FuzzParseRestaurantHost`.
2. **`/internal/tls/allowed` reached through Caddy by mistake** (a future Caddyfile change proxies it): a request with a public `Host` gets 404. Caddy's `ask` request carries `Host: 127.0.0.1:8080`. The guard is per route, because T12's `/internal/host-check` is called by `forward_auth` with the visitor's Host. Test: Task 8 `TestTLSAllowedRequiresLoopbackHost`.
3. **A pooled connection reused after a tenant transaction:** the next transaction on the same connection must not see the previous restaurant (`SET LOCAL` is transaction-scoped; `set_config(…, true)` is too). Test: Task 4 `TestTenantSettingDoesNotLeakAcrossTransactions`.
4. **A secret inside an error string or a nested log group** (a DSN with a password in a pgx error, an `authorization` key inside a group): the value never reaches the output. Test: Task 1 `TestRedactsNestedAndDSN`.
5. **SIGTERM while a job runs:** the job is not lost. It completes, or River retries it after restart, never in two places at once. Test: Task 7 `TestWorkerStopDoesNotLoseRunningJob`.

---

## Design notes

Decisions made with the founder on 2026-12-14 (plan phase):

1. **Minimal restaurants table in T4.** T4 creates `restaurants (id, slug, display_name, kind, status, created_at, updated_at, version)` and `restaurant_slug_history`, using doc 05's column definitions and checks for those columns. T5 and T6 add the remaining doc 05 columns, plus the slug no-reuse triggers, by expand migrations. `/internal/tls/allowed` uses these tables for real.
2. **Roles and mappings on each deploy.** A new idempotent instance script, `menuly-db-setup`, runs as root from `menuly-deploy` before the migrations, and from user data on a rebuild. It writes `pg_hba.conf` and `pg_ident.conf`, reloads PostgreSQL and runs `menuly db roles` as the `postgres` OS user. `deploy.yml` and the SSM document do not change.
3. **OpenAPI responses are validated in tests.** Handlers are written by hand on chi. `internal/httpx/openapitest` checks every response a handler test produces against `openapi/openapi.yaml` with kin-openapi. No `oapi-codegen` (the choice doc 13 §2.7 asks the T4 plan to record).
4. **`deployed_by` is a source label:** `deploy-workflow` (SSM deploy) or `instance-rebuild` (first-boot redeploy). GitHub's deployment history records who approved.

Technical choices **[R]** (recommendations, not founder decisions):

- **Connection per role.** `config.DatabaseURLFor(role)` returns `DATABASE_URL` with the user replaced by the role's name; the password, host and options stay. In production the URL has no password, and peer authentication with the `menuly` map allows the role. Locally and in CI, `menuly db roles` gives each login role the password of `DATABASE_URL`, if it has one.
- **Pool sizes** (`max_connections = 40`, 3 reserved for superusers, so 37 usable): API `app_tenant` 8, `app_platform` 4, `app_public` 6; worker `app_platform` 6 (River's listener included); `migrate` and `event` 2. The peak during a deploy is 26, which leaves 11 for backups and `psql`.
- **Separate Unix users** (doc 10 §0, doc 03 §3 and §10): `menuly` runs the API and is mapped to `app_tenant`, `app_platform` and `app_public`. `menuly-worker` runs the worker and is mapped to `app_platform`. `menuly-migrate` runs `menuly migrate up` in `menuly-deploy` and is mapped to `app_migrator` only, so no long-running process can connect as the owner of the tables. `menuly-db-setup` creates the two new users idempotently (system users, no shell, primary group `menuly`, so they can read `/etc/menuly/menuly.env`). The worker unit becomes `User=menuly-worker`, `Group=menuly`. `/var/lib/menuly` subdirectories that the worker writes are group-writable. A release from before T4 connects as role `menuly`, which no longer has a `pg_hba` line. Switching back to such a release is therefore impossible; this is moot because no release has been deployed yet (doc 00 §0).
- **Existing objects:** `ALTER DATABASE … OWNER` does not move objects that already exist. `EnsureRoles` therefore also runs `ALTER TABLE IF EXISTS goose_db_version OWNER TO app_migrator` (its sequence follows). Production has no release deployed, so its database holds only the `citext` extension. Local stacks from T2 are fixed by the same statement.
- **River in schema `river`.** It is created by River's migrator (`rivermigrate`) inside `menuly migrate up`, after goose (its policy uses `app_current_restaurant()`). `USAGE` on schema `river` goes to `app_tenant` and `app_platform`. Grants are given with `GRANT … ON ALL TABLES/SEQUENCES IN SCHEMA river` after the migration, and also with `ALTER DEFAULT PRIVILEGES` for tables a later River version adds. `app_platform` gets full DML. `app_tenant` gets `SELECT, INSERT, UPDATE` on `river.river_job` and `USAGE` on its sequence, so jobs are enqueued in the tenant's own transaction. That table has forced RLS with the policy `tenant_isolation TO app_tenant USING (river.job_restaurant(args) = app_current_restaurant()) WITH CHECK (same)` (`river.job_restaurant` returns NULL for a value that is not a UUID). So **every job enqueued in a tenant transaction carries `restaurant_id` in its args**, and a tenant transaction can neither read nor change another restaurant's jobs. `app_platform` (BYPASSRLS) is unaffected. Job args hold IDs only, never names, emails or text. `rlscheck` checks only `public`; Task 7 tests the `river_job` policy. A River upgrade is an expand change (D-75): its migration must keep the previous release working, and the plan of the step that upgrades River checks River's migration notes.
- **Jobs are idempotent** (doc 13 §4, REVIEW.md): a job handler is safe to run twice and concurrently. It derives its result from database state, uses unique jobs (`UniqueOpts`) where doc 03 §9 says "unique", and writes nothing outside the database before its transaction commits. Each job kind has a test that runs it twice and checks that the end state is the same.
- **Worker stop:** River `Stop` with a 90 s soft deadline, then `StopAndCancel`. That stays below the worker unit's `TimeoutStopSec=120`. Jobs that are cancelled are retried after the restart. A job that ignores cancellation and is killed stays `running` until River's rescuer frees it (default `RescueStuckJobsAfter`, 1 h). That delay is accepted for the pilot.
- **sqlc** in a separate tools module, `services/api/tools/go.mod`, run as `go tool -modfile=tools/go.mod sqlc generate`. That keeps sqlc's dependencies, cgo `pg_query_go` included, out of the application's `go.mod`. Generated code is committed, and CI fails when `sqlc diff` reports a change. Queries live next to their module (`internal/<module>/queries.sql`).
- **`migration.applied` is not in T4.** Doc 06 T4 does not list it, and goose runs each migration in its own transaction, so the event could not be written in the same transaction (doc 09 §3, class A). The founder assigned it to T13 (doc 06 row T13), which settles how it is recorded.
- **Events `job.failed` and `job.discarded`** (doc 09 §4.10, class B) are registered and logged by the River error handler. `job.queue_depth` and the `job-backlog` alert are left to T13.
- `MENULY_DOMAIN` (already in `menuly.env`) joins `Config`. It is required in production; locally it defaults to `menuly.localhost`.
- **Documents updated in the same commit as the code** (CLAUDE.md, docs rule): doc 03 §5 and §12 (no `oapi-codegen`; responses validated in tests; integration tests use the local stack instead of `testcontainers-go`); doc 05 §2 (roles: `app_readonly` NOLOGIN, login roles by peer mapping, passwords only locally), §3.2 (the T4 subset of `restaurants`), §3.11 (RLS and grants on `audit_logs`), §3.12 (schema `river`, its grants and policy); doc 06 §3 (integration tests against `MENULY_TEST_DATABASE_URL`); doc 10 §0 and `infra/README.md` (the three Unix users and their mappings).
- The `docker-compose.yml` comment "Production uses RDS PostgreSQL" is wrong under D-95 and is corrected in Task 3.

## File structure

| Path | Responsibility |
|---|---|
| `internal/platform/config/config.go` | + `Domain`, `Role`, `DatabaseURLFor` |
| `internal/platform/logging/` | JSON handler, redaction, context fields (`WithRequestID`, `WithRestaurantID`, `WithUserID`) |
| `internal/platform/ids/ids.go` | `New() uuid.UUID` (v7) |
| `internal/platform/apperr/apperr.go` | error kinds used by services; mapped to problem details by `httpx` |
| `internal/platform/db/` | `roles.sql` (embedded), `EnsureRoles`, `Open` (pool per role), `InTx`, `InTenantTx`, `TenantScope` |
| `internal/platform/dbtest/` | per-package test database: roles + migrations + pools; skips without `MENULY_TEST_DATABASE_URL` |
| `migrations/00002_platform_core.sql` | `app_current_restaurant()`, `audit_logs`, minimal `restaurants`, `restaurant_slug_history`, grants, policies |
| `migrations/river.go` | River migration in schema `river`, plus default privileges |
| `internal/audit/` | registry (+ `Platform`, `Version`, schema compile), `Record`, `Actor` from context |
| `internal/httpx/` | chi router, request ID, recovery, access log, problem details, loopback guard for `/internal/*` |
| `internal/httpx/openapitest/` | response validator for handler tests |
| `internal/tenancy/tlsallowed.go`, `queries.sql`, generated `*.sql.go` | host parsing and slug lookup through `app_public` |
| `internal/jobs/` | River client construction, error handler, worker run loop |
| `internal/health/` | unchanged API; used by the worker too |
| `cmd/menuly/main.go` | modes; shutdown constant 10 s |
| `infra/instance/bin/menuly-db-setup` | pg_hba, pg_ident, reload, `menuly db roles` |
| `infra/instance/bin/menuly-deploy`, `menuly-restore`, `stacks/production/user-data.sh.tftpl`, `infra/README.md` | call `menuly-db-setup`; record `release.deployed`; restore as `app_migrator` |
| `services/api/tools/go.mod`, `sqlc.yaml` | sqlc as a tool, outside the application's `go.mod` |
| `infra/instance/systemd/menuly-worker.service` | `User=menuly-worker`, `Group=menuly` |
| `infra/scripts/test-db-setup.sh` | shell test of `menuly-db-setup`, run by `check.sh` |
| `docs/03`, `05`, `06`, `10` | updated in the same commit as the code (design notes) |
| `.github/workflows/ci.yml`, `Makefile` | `db roles` before migrations; integration tests over all packages; `sqlc diff` |

---

### Task 1: Configuration and structured logging

**Files:**
- Modify: `services/api/internal/platform/config/config.go`, `config_test.go`
- Create: `services/api/internal/platform/logging/logging.go`, `logging_test.go`
- Modify: `services/api/cmd/menuly/main.go` (use `logging.New`)

**Interfaces:**
- Produces: `config.Config{Env, HTTPAddr, DatabaseURL, Domain string}`; `type Role string` with `RoleMigrator = "app_migrator"`, `RoleTenant = "app_tenant"`, `RolePlatform = "app_platform"`, `RolePublic = "app_public"`, `RoleReadonly = "app_readonly"`; `func (c Config) DatabaseURLFor(r Role) (string, error)`.
- Produces: `logging.New(w io.Writer, env, version string) *slog.Logger`; `logging.WithRequestID(ctx, id) context.Context`, `WithRestaurantID(ctx, uuid.UUID)`, `WithUserID(ctx, uuid.UUID)`; `logging.RequestID(ctx) string`. The handler adds context fields to every record logged with `*Context` methods.

- [ ] **Step 1: failing tests.**
  - `TestDomainRequiredInProduction`: `MENULY_ENV=production`, no `MENULY_DOMAIN` → error naming `MENULY_DOMAIN`; local with none → `menuly.localhost`.
  - `TestDatabaseURLFor`: `postgres://menuly:CHANGE_ME@127.0.0.1:5432/menuly?sslmode=disable` + `RoleTenant` → user `app_tenant`, the same password, host and query; `postgres:///menuly?host=/run/postgresql` + `RolePublic` → `postgres://app_public@/menuly?host=/run/postgresql` (compared as parsed URLs); empty `DATABASE_URL` → `ErrMissingDatabaseURL`; the error for an unparsable URL does not contain the URL.
  - `TestLogLineFields`: one `InfoContext` with request and restaurant IDs → a JSON object with keys `ts`, `level`, `msg`, `app_version`, `env`, `request_id`, `restaurant_id`; no `time` key.
  - `TestRedactsSensitiveKeys`: attributes `password`, `token`, `session`, `cookie`, `authorization`, `secret`, `link`, `body`, `user_agent`, `email` (key match case-insensitive, also as a suffix such as `reset_link`) → value `"[redacted]"`.
  - `TestRedactsNestedAndDSN`: `slog.Group("req", "Authorization", "Bearer x")` is redacted; an `error` value `connect postgres://menuly:CHANGE_ME@host/db: refused` is logged with `CHANGE_ME` replaced by `[redacted]`.
- [ ] **Step 2:** `cd services/api && go test -race ./internal/platform/config/ ./internal/platform/logging/` → FAIL (undefined).
- [ ] **Step 3:** implement. The handler is `slog.NewJSONHandler` with `ReplaceAttr` (rename `time` to `ts`; redaction by key; a `userinfo` password in URLs is replaced in string values), wrapped by a small handler that appends the context fields. `main.go` builds the logger with `logging.New(os.Stdout, cfg.Env, buildinfo.Version)`, after config is read; config errors before that go to a minimal logger.
- [ ] **Step 4:** run the tests → PASS; `make go-lint`.
- [ ] **Step 5:** commit `feat(api): JSON logging with redaction and per-role database URLs`; push.

### Task 2: Graceful-shutdown deadline 10 s

**Files:** modify `services/api/cmd/menuly/main.go`; create `services/api/cmd/menuly/serve_test.go`.

**Interfaces:**
- Produces: `const shutdownTimeout = 10 * time.Second`; `func serveUntil(ctx context.Context, srv *http.Server, ln net.Listener, h *health.Health, timeout time.Duration, logger *slog.Logger) error` (`serve` calls it with `shutdownTimeout`).

- [ ] **Step 1: failing tests.**
  - `TestShutdownTimeoutIs10s`: `shutdownTimeout == 10*time.Second`.
  - `TestServeUntilStopsAtDeadline`: a handler blocks for 5 s; cancel ctx while the request runs; `serveUntil` with timeout 200 ms returns `context.DeadlineExceeded` within 1 s; `/health/ready` answered 503 `draining` after cancel and before return.
  - `TestServeUntilDrainsQuickRequests`: a 50 ms request in flight at cancel completes with 200, and `serveUntil` returns nil.
- [ ] **Step 2:** `go test -race ./cmd/menuly/` → FAIL.
- [ ] **Step 3:** extract `serveUntil` from `serve` (listener passed in so tests use `127.0.0.1:0`); constant 10 s.
- [ ] **Step 4:** PASS. Also update the comment in `infra/instance/systemd/menuly-api.service` ("Graceful shutdown deadline is 10 s in the application") so it reads as fact, and the `infra/README.md` note.
- [ ] **Step 5:** commit `feat(api): graceful-shutdown deadline 10 s (doc 06 T4)`; push.

### Task 3: Database roles and connection pools

**Files:**
- Create: `services/api/internal/platform/db/roles.sql`, `roles.go`, `db.go`, `db_integration_test.go`
- Create: `services/api/internal/platform/dbtest/dbtest.go`
- Modify: `cmd/menuly/main.go` (mode `db roles`), `Makefile` (`migrate` runs `db roles` first), `.github/workflows/ci.yml` (migrations job: `go run ./cmd/menuly db roles`, then `migrate up`, then `go test -count=1 ./...` with `MENULY_TEST_DATABASE_URL`), `docker-compose.yml` (RDS comment → "PostgreSQL 17 on the instance (D-95)")

**Interfaces:**
- Produces: `db.EnsureRoles(ctx context.Context, admin *pgx.Conn, database, password string) error`, which runs `roles.sql` in one transaction. Role creation is cluster-wide and advisory locks are per database, so the lock `pg_advisory_xact_lock(hashtext('menuly_roles'))` is taken on a connection to the maintenance database `postgres`, held while the roles are created (`dbtest` uses the same helper). It creates `app_migrator, app_tenant, app_platform, app_public` with `LOGIN` and `app_readonly` with `NOLOGIN` if missing, sets `BYPASSRLS` on `app_platform` only, makes `app_migrator` the database owner, sets passwords when `password != ""`, revokes `CREATE` on schema `public` from `PUBLIC`, and makes `app_migrator` the owner of `goose_db_version` if it exists.
- Produces: `db.Pools{Tenant, Platform, Public *pgxpool.Pool}`; `db.Open(ctx, cfg config.Config, sizes Sizes) (*Pools, error)`; `db.Pools.Close()`.
- Produces: `type TenantScope struct{ RestaurantID uuid.UUID }`; `db.InTx(ctx, pool, fn func(pgx.Tx) error) error`; `db.InTenantTx(ctx, pool, scope TenantScope, fn func(pgx.Tx) error) error`, which runs `SELECT set_config('app.restaurant_id', $1, true)` first and rejects `uuid.Nil`.
- Produces: `dbtest.New(t *testing.T) *dbtest.DB{URL string; Pools *db.Pools; Admin *pgx.Conn}`: a fresh database `menuly_t_<random>` per call, roles ensured, migrations applied as `app_migrator`, dropped in `t.Cleanup`; `t.Skip` when `MENULY_TEST_DATABASE_URL` is unset.

- [ ] **Step 1: failing tests** (`db_integration_test.go`):
  - `TestEnsureRolesIsIdempotent`: run twice, then run concurrently from 4 goroutines → no error; `pg_roles` shows `rolbypassrls` true only for `app_platform`, and `rolcanlogin` false for `app_readonly`.
  - `TestRolesConnect`: each pool's `SELECT current_user` returns its role.
  - `TestEnsureRolesTakesOverGooseTable`: `goose_db_version` created by the admin user → after `EnsureRoles` its owner is `app_migrator`, and `migrate up` as `app_migrator` succeeds.
  - `TestInTenantTxRejectsNil`: `InTenantTx(…, TenantScope{}, …)` → error, `fn` not called.
- [ ] **Step 2:** `make dev-up`, then `MENULY_TEST_DATABASE_URL=… go test -count=1 ./internal/platform/db/` → FAIL.
- [ ] **Step 3:** implement; `menuly db roles` connects with `DATABASE_URL` as given (a superuser locally, in CI and as `postgres` on the instance) and passes the URL's password.
- [ ] **Step 4:** PASS; `make migrate` on the local stack succeeds (it now connects as `app_migrator`).
- [ ] **Step 5:** commit `feat(api): database roles, pools and tenant transactions`; push; CI green.

### Task 4: Platform-core migration and isolation tests

**Files:**
- Create: `services/api/migrations/00002_platform_core.sql`, `services/api/internal/platform/db/isolation_integration_test.go`
- Modify: `services/api/internal/dbcheck/rls.go` only if a new check is needed (none expected)

**Interfaces:**
- Produces (SQL): `app_current_restaurant() RETURNS uuid` (doc 05 §2, verbatim); `audit_logs` (doc 05 §3.11, verbatim, with indexes); `restaurants` with the 8 columns of design note 1 and doc 05's checks for `slug`, `display_name`, `kind`, `status`; `restaurant_slug_history` (doc 05 §3.2). Grants: `app_tenant` gets `SELECT` on `restaurants` and `restaurant_slug_history` (write grants come with the T6 endpoints that use them); `app_platform` gets `SELECT, INSERT, UPDATE` on both restaurant tables, `SELECT, INSERT` on `audit_logs` and `SELECT` on `goose_db_version`; `app_public` gets `SELECT (id, slug, status)` on `restaurants` and `SELECT (restaurant_id, slug)` on `restaurant_slug_history`; `app_readonly` gets `SELECT` on all three; `REVOKE UPDATE, DELETE ON audit_logs FROM app_tenant, app_platform`; `app_tenant` gets `INSERT` on `audit_logs` (tenant events are written in tenant transactions). Policies: `tenant_isolation` on `restaurants` (`id = app_current_restaurant()`) and `restaurant_slug_history` (`restaurant_id = …`) `TO app_tenant`; `public_read … FOR SELECT TO app_public USING (true)` on both; `audit_logs` RLS forced with `tenant_isolation TO app_tenant` (`restaurant_id = app_current_restaurant()`); no policy for `app_platform`, because BYPASSRLS skips RLS; `readonly_read … FOR SELECT TO app_readonly USING (true)` on all three tables (forced RLS would otherwise hide every row from it).

- [ ] **Step 1: failing tests** (two restaurants A and B inserted through `Platform`):
  - `TestTenantSeesOnlyOwnRestaurant`: `InTenantTx(A)` → `SELECT id FROM restaurants` returns only A.
  - `TestNoTenantSettingReturnsNothing`: `InTx(Tenant)` → zero rows.
  - `TestTenantSettingDoesNotLeakAcrossTransactions`: pool of size 1; `InTenantTx(A)` and then `InTx` on the same connection → zero rows.
  - `TestTenantCannotWriteOtherRestaurantsEvents`: inside `InTenantTx(A)`, inserting an `audit_logs` row with `restaurant_id = B` → RLS violation (SQLSTATE 42501); `UPDATE restaurants` → 42501 (no grant).
  - `TestPublicRoleColumns`: `Public`: `SELECT slug FROM restaurants` ok; `SELECT kind FROM restaurants` → permission denied (SQLSTATE 42501); `SELECT 1 FROM audit_logs` → 42501.
  - `TestAuditLogAppendOnly`: `UPDATE audit_logs` and `DELETE FROM audit_logs` as `Platform` and as `Tenant` → 42501.
  - `TestKindDefaultsToTest`: insert without `kind` → `test`; `kind='live'` → check violation 23514.
  - `TestSlugRule`: `ab`, `-abc`, `ab--c`, `Abc`, a 41-character slug rejected; `abc`, `a-b-c`, a 40-character slug accepted (D-02).
- [ ] **Step 2:** run → FAIL (relations missing).
- [ ] **Step 3:** write the migration (Up and Down).
- [ ] **Step 4:** PASS; `make migrate` and `make rlscheck` on the local stack → `rlscheck: schema "public" OK`.
- [ ] **Step 5:** commit `feat(db): audit_logs, minimal restaurants, RLS helper and role grants`; push.

### Task 5: Audit writer and event registry

**Files:**
- Modify: `services/api/internal/audit/registry.go`, `registry_test.go`
- Create: `services/api/internal/audit/record.go`, `record_integration_test.go`, `events.go` (the registered definitions)
- Create: `services/api/internal/platform/ids/ids.go`, `ids_test.go`

**Interfaces:**
- Consumes: `db.InTx`, `db.InTenantTx`, `logging.RequestID`.
- Produces: `Definition{Name string; Class Class; Platform bool; Version int; Schema string}`. `Validate` also compiles each schema with `jsonschema/v6` and requires `Version >= 1`.
- Produces: `type Actor struct{ Kind string /* internal|restaurant|system */; UserID uuid.UUID; Role string; DeviceClass string }`; `audit.WithActor(ctx, Actor) context.Context`; `audit.WithSource(ctx, app string) context.Context`.
- Produces: `type Event struct{ Name string; RestaurantID uuid.UUID; TargetType string; TargetID uuid.UUID; Channel string; CorrelationID uuid.UUID; Payload any }`; `func Record(ctx context.Context, tx pgx.Tx, e Event) (uuid.UUID, error)`. It rejects unregistered names, class-B names, `Platform` events with a restaurant ID and tenant events without one, and payloads that fail the schema. It fills `event_id` (v7), `event_version`, `app_version` (`buildinfo.Version`), `request_id`, the actor and `source_app` from the context (`system`/`cli` when absent).
- Produces: `func LogEvent(ctx context.Context, logger *slog.Logger, name string, attrs ...slog.Attr)` for class-B events: it panics in tests (`testing.Testing()`) on an unregistered or class-A name, and logs `event=<name>` otherwise.
- Registers: `release.deployed` (A, platform; `git_sha` 40-hex, `environment` enum `local|test|production`, `migration_version` integer ≥ 0, `deployed_by` enum `deploy-workflow|instance-rebuild`); `job.failed` and `job.discarded` (B; `kind`, `attempt`, `error_code`, `restaurant_id` nullable uuid).

- [ ] **Step 1: failing tests.**
  - Unit: `TestRegisteredEvents` lists the three names with their classes (F1); `TestValidateRejectsBadSchema` (draft 2020-12 compile error, `Version` 0); `TestNewIDIsV7`.
  - Integration: `TestRecordWritesEnvelope` (F3, for the one class-A event T4 registers: one `release.deployed` inside `InTx(Platform)`; every non-optional column non-null; `app_version`, `request_id` and `source_app` from the context); `TestRecordNoEventOnRollback` (fn returns an error → zero rows); `TestRecordExactlyOnce`; `TestRecordRejects` (subtests: unregistered name, class B name, extra payload field, platform event with a restaurant ID, wrong `deployed_by` value) → error, nothing written.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement; schemas compiled once at init (a compile failure panics, and `Validate` in CI reports it first).
- [ ] **Step 4:** PASS; `make go-lint`.
- [ ] **Step 5:** commit `feat(audit): event writer with schema validation; release and job events`; push.

### Task 6: HTTP foundation, problem details and OpenAPI response checks

**Files:**
- Create: `services/api/internal/httpx/router.go`, `middleware.go`, `problem.go`, `httpx_test.go`
- Create: `services/api/internal/httpx/openapitest/openapitest.go`
- Create: `services/api/internal/platform/apperr/apperr.go`
- Modify: `services/api/internal/httpserver/server.go` (uses `httpx.NewRouter`; the security headers stay), `server_test.go`, `internal/health/health_test.go` (responses validated)
- Modify: `services/api/openapi/openapi.yaml` (`components.schemas.Problem`)

**Interfaces:**
- Produces: `apperr.Kind` (`NotFound`, `Validation`, `Conflict`, `Forbidden`, `Unauthenticated`, `TooMany`); `apperr.New(kind Kind, code string, msg string) error`; `apperr.Invalid(code string, fields map[string]string) error`.
- Produces: `httpx.NewRouter(logger *slog.Logger) chi.Router` with middleware in this order: request ID (`X-Request-Id`, a v7 UUID generated per request, never taken from the client), context logger fields, panic recovery (500 problem, logs the stack, no detail in the response), access log line (`route` = chi route pattern, `status`, `duration_ms`, `method`; no query string).
- Produces: `httpx.WriteError(w http.ResponseWriter, r *http.Request, err error)` → `application/problem+json` with `type` `about:blank`, `title`, `status`, `code`, `request_id`, and `errors` (field → code) for `Invalid`. Unknown errors → 500 `internal`, with the error logged.
- Produces: `openapitest.Check(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder)`, which loads `openapi/openapi.yaml` once and fails the test when the route is missing from the contract or the response (status, content type, body) does not match.

- [ ] **Step 0: check that kin-openapi loads and validates the 3.1 contract** (`openapi: 3.1.0`): a throwaway test loads `openapi/openapi.yaml` and validates the `/health/live` response. If kin-openapi cannot do it, stop and ask the founder (design note 3 names this approach); do not switch libraries alone.
- [ ] **Step 1: failing tests.** `TestRequestIDIgnoresClientValue`; `TestPanicBecomesProblem` (500, problem JSON, no stack in the body, one `error` log line with `request_id`); `TestWriteErrorMapsKinds` (table: each kind → status 404/422/409/403/401/429 and its `code`); `TestAccessLogHasNoQueryString` (`/x?token=secret` → no `secret` in the logs); `TestHealthResponsesMatchContract` (live, ready ok, ready 503 through `openapitest.Check`).
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement; add `chi` and `kin-openapi` (test-only import) to `go.mod`.
- [ ] **Step 4:** PASS; `pnpm check` (the OpenAPI lint) passes.
- [ ] **Step 5:** commit `feat(api): router, problem details and OpenAPI response checks`; push.

### Task 7: River jobs and the worker

**Files:**
- Create: `services/api/migrations/river.go`, `services/api/internal/jobs/jobs.go`, `worker.go`, `jobs_integration_test.go`
- Modify: `cmd/menuly/main.go` (`migrate up` runs goose and then River's migration; new mode `worker`)

**Interfaces:**
- Consumes: `db.Pools`, `audit.LogEvent`, `health.New`, `httpserver`.
- Produces: `migrations.RiverUp(ctx, pool *pgxpool.Pool) error`. It creates schema `river` when missing, runs `rivermigrate` with `Schema: "river"`, and applies the default privileges of the design notes, idempotently.
- Produces: `jobs.Register(w *river.Workers)` (empty in T4 except in tests); `jobs.NewInsertClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error)` for the API (insert only, `InsertTx` inside the caller's transaction); `jobs.Run(ctx context.Context, pool *pgxpool.Pool, workers *river.Workers, logger *slog.Logger, softStop time.Duration) error`, with one queue `default`, `MaxWorkers: 1` (worker unit comment: one job at a time) and an error handler that logs `job.failed` (and `job.discarded` on the last attempt) with `kind`, `attempt`, `error_code` (a fixed `code` from the job error, or `unknown`), `restaurant_id` (from args that implement `RestaurantID() uuid.UUID`), and never the error text of the args.
- Produces: `type TenantArgs interface{ RestaurantID() uuid.UUID }`; job args enqueued in a tenant transaction implement it and serialize the ID as `restaurant_id`.
- `menuly worker`: `app_platform` pool, health on `MENULY_HTTP_ADDR` (the unit sets `127.0.0.1:8081`) with a readiness check on the database, `softStop = 90 * time.Second`.

- [ ] **Step 1: failing tests** (test-only job kinds registered in the test file):
  - `TestEnqueueInTenantTxRunsOnce`: `InsertTx` inside `InTenantTx(A)` and commit → the job runs exactly once (a counter in the test worker).
  - `TestEnqueueRolledBackRunsNothing`.
  - `TestFailingJobLogsJobFailed`: the job returns a coded error → log line `event=job.failed`, `attempt=1`, `error_code=<code>`, no args text.
  - `TestWorkerStopDoesNotLoseRunningJob`: the job blocks; `Run` ctx cancelled with `softStop` 100 ms → `Run` returns; the job row is `retryable` or `available`, not `running`; a second `Run` completes it.
  - `TestRiverUpIsIdempotent`: twice → no error; `app_tenant` can `INSERT` into `river.river_job`; `app_public` cannot (42501).
  - `TestTenantCannotTouchOtherRestaurantsJobs`: a job for B enqueued through `Platform`; inside `InTenantTx(A)`, `SELECT` sees no job of B, `UPDATE river.river_job SET priority = 4 WHERE id = <B's job>` affects 0 rows, and `InsertTx` of a job whose args name B fails.
  - `TestTenantJobRequiresRestaurantID`: `InsertTx` in a tenant transaction with args that do not carry `restaurant_id` → error.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement; add `riverqueue/river`, `riverdriver/riverpgxv5` and `rivermigrate`.
- [ ] **Step 4:** PASS; `make migrate` locally; `go run ./cmd/menuly worker` starts and `curl 127.0.0.1:8081/health/ready` → 200; SIGTERM → `stopped` within 1 s when idle.
- [ ] **Step 5:** commit `feat(jobs): River in schema river, worker mode and job failure events`; push.

### Task 8: `GET /internal/tls/allowed`

**Files:**
- Create: `services/api/internal/tenancy/tlsallowed.go`, `tlsallowed_test.go`, `tlsallowed_integration_test.go`, `queries.sql`, generated `db.go`/`models.go`/`queries.sql.go` (in `internal/tenancy/store/`)
- Create: `services/api/sqlc.yaml`, `services/api/tools/go.mod` (`tool github.com/sqlc-dev/sqlc/cmd/sqlc`); `Makefile` (`sqlc` and `sqlc-check` targets; `go-check` runs `sqlc-check`), `.github/workflows/ci.yml` only if `go-check` does not already cover it
- Modify: `internal/httpx/middleware.go` (`LoopbackOnly`), `internal/httpserver/server.go` (mount `GET /internal/tls/allowed` wrapped in `LoopbackOnly`; the guard is per route, not on all of `/internal`), `openapi/openapi.yaml` (path `/internal/tls/allowed`, tag `operations`, parameter `domain`, responses 200 and 404 without body, 503 problem)

**Interfaces:**
- Consumes: `db.Pools.Public`, `config.Config.Domain`, `httpx`.
- Produces: `tenancy.ParseRestaurantHost(domain, base string) (slug string, ok bool)`. It lower-cases the value, strips one trailing dot, rejects any port, requires exactly one label before `.` + `base`, and requires the label to match the D-02 slug pattern `^[a-z0-9](?:[a-z0-9]|-(?=[a-z0-9])){2,39}$` (written without the lookahead for Go's RE2, with the same accepted set) and not to be `app` or `admin`.
- Produces: `httpx.LoopbackOnly(next http.Handler) http.Handler`, which gives 404 unless the request `Host` is a loopback IP, with or without a port.
- Produces: SQL `-- name: SlugKnown :one SELECT EXISTS (SELECT 1 FROM restaurants WHERE slug = $1) OR EXISTS (SELECT 1 FROM restaurant_slug_history WHERE slug = $1)`, run on the `app_public` pool; the handler answers 200 or 404 (503 problem on a database error, which Caddy treats as "no").

- [ ] **Step 1: failing tests.**
  - `TestParseRestaurantHost`: a table covering Review Focus item 1. `cafe.menuly.co.in` → `cafe`; `CAFE.menuly.co.in.` → `cafe`; `cafe.menuly.co.in:443`, `a.b.menuly.co.in`, `menuly.co.in`, `app.menuly.co.in`, `admin.menuly.co.in`, `xn--caf-dma.menuly.co.in`, `ca.menuly.co.in`, an empty value and 300 × `a` all → not ok.
  - `FuzzParseRestaurantHost`: never panics; any ok result matches the slug pattern and `slug + "." + base` equals the normalized input.
  - `TestTLSAllowedRequiresLoopbackHost`: `Host: cafe.menuly.co.in` → 404; `Host: 127.0.0.1:8080` → handler reached.
  - Integration `TestTLSAllowed`: current slug → 200; retired slug → 200; unknown → 404; a reserved word → 404; database closed → 503 problem; each response checked with `openapitest.Check`.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement; `go tool -modfile=tools/go.mod sqlc generate`.
- [ ] **Step 4:** PASS; `make sqlc-check` clean; `go test -fuzz FuzzParseRestaurantHost -fuzztime 30s ./internal/tenancy/` finds nothing.
- [ ] **Step 5:** commit `feat(tenancy): on-demand TLS ask endpoint for restaurant hosts (D-95)`; push.

### Task 9: `release.deployed`

**Files:**
- Modify: `cmd/menuly/main.go` (new mode `event release-deployed --deployed-by <label>`); create `cmd/menuly/event_integration_test.go`

**Interfaces:**
- Consumes: `audit.Record`, `db.InTx`, `goose` provider `GetDBVersion`.
- Produces: `menuly event release-deployed --deployed-by deploy-workflow|instance-rebuild`. It connects as `app_platform`, reads the goose version, records the event (`git_sha` = `buildinfo.Version`, `environment` = `cfg.Env`), prints `release.deployed <event_id> <git_sha>`, and exits 64 for a bad label. `source_app` = `cli`, `actor_kind` = `system`.

- [ ] **Step 1: failing tests.** `TestReleaseDeployedRecorded` (one row, payload as given, `migration_version` = latest goose version); `TestReleaseDeployedRejectsLabel` (`--deployed-by founder` → error, no row).
- [ ] **Step 2:** run → FAIL. `buildinfo.Version` in tests is set with `-ldflags` or a test hook, so the 40-hex rule is exercised: the default `dev` value is not 40-hex, so the command maps `dev` to `0000000000000000000000000000000000000000` locally and fails in production.
- [ ] **Step 3:** implement.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** commit `feat(ops): release.deployed event (doc 09 §4.10, F4)`; push.

### Task 10: Instance wiring: roles, mappings, deploy and restore

**Files:**
- Create: `infra/instance/bin/menuly-db-setup`
- Modify: `infra/instance/bin/menuly-deploy` (order per D-75: verify, back up, then `menuly-db-setup "$dir/bin/menuly"`, then `migrate up` run as `menuly-migrate`; after readiness, `menuly event release-deployed --deployed-by "${2:-deploy-workflow}"` as user `menuly` with the env file; on failure, log `release.deployed not recorded` and call `menuly-alert`, then continue, because the release is live), `infra/instance/bin/menuly-restore` (`menuly-db-setup` first; `createdb -O app_migrator`; `pg_restore --no-owner --role=app_migrator`), `infra/instance/systemd/menuly-worker.service` (`User=menuly-worker`, `Group=menuly`), `infra/stacks/production/user-data.sh.tftpl` (the rebuild path calls `menuly-deploy <id> instance-rebuild`; no bootstrap copy of `menuly-db-setup` is needed, because `menuly-deploy` installs `instance/bin/*` from the release first), `infra/README.md` (roles, users, mappings, `release.deployed`, no switch-back to a pre-T4 release, the pre-launch checklist line)
- Create: `infra/scripts/test-db-setup.sh` (new shell test harness, run by `infra/scripts/check.sh`)

**Interfaces:**
- `menuly-db-setup <path to menuly binary>`: creates the OS users `menuly-worker` and `menuly-migrate` if missing; writes `/var/lib/pgsql/data/pg_hba.conf` (`local all postgres peer` and `local menuly app_migrator,app_tenant,app_platform,app_public peer map=menuly`) and `pg_ident.conf` (`menuly menuly app_tenant`, `menuly menuly app_platform`, `menuly menuly app_public`, `menuly menuly-worker app_platform`, `menuly menuly-migrate app_migrator`) only when the content differs; then `systemctl reload postgresql`; then `runuser -u postgres -- env DATABASE_URL='postgres:///menuly?host=/run/postgresql' <binary> db roles`. The old `menuly` database role gets no `pg_hba` line: `db roles` (run as `postgres`) makes `app_migrator` the database owner, so `menuly` owns nothing afterwards.
- `app_readonly` has no mapping in T4; the break-glass and support access paths come with T13.

- [ ] **Step 1: failing check.** `infra/scripts/test-db-setup.sh`, called from `check.sh`: a test that runs `menuly-db-setup` against a temporary `PGDATA` directory with `systemctl`, `runuser` and the binary stubbed: the first run writes both files and calls reload once; the second run writes nothing and does not reload.
- [ ] **Step 2:** `make infra-check` → FAIL.
- [ ] **Step 3:** implement the scripts (ShellCheck clean, `set -euo pipefail`).
- [ ] **Step 4:** `make infra-check` → `infra checks passed`. Local end to end: on the docker stack, `menuly db roles`, `migrate up` and `event release-deployed --deployed-by deploy-workflow` print the event.
- [ ] **Step 5:** commit `feat(infra): database roles and peer mappings on each deploy; record release.deployed`; push. Then run `/security-review` on Tasks 3, 4, 8 and 10 (roles, RLS, internal endpoint, instance scripts) before the build-phase checks.

### Build-phase end checks

- [x] `make check` passes (exit 0, includes `sqlc diff`, gitleaks, Go lint and tests, `pnpm check`).
- [x] Database checks on a local PostgreSQL **16.15** cluster (the cloud session has no Docker; CI and the instance use 17): `make migrate`, `make rlscheck` (`schema "public" OK`), `go test -race -count=1 ./...` in `services/api` with `MENULY_TEST_DATABASE_URL`: all packages `ok`. Not run on PostgreSQL 17.
- [x] `make release` builds; `tar -tf` shows `./bin/menuly`, `./instance/bin/menuly-db-setup` and the worker unit.
- [ ] CI green on the last push: **not run**. `ci.yml` runs on pull requests and on `main`, not on pushes to this branch, and no pull request exists (opened only when the founder asks).

## Exit check (doc 06 T4) and evidence

| Item | Evidence (filled in during the build) |
|---|---|
| Config | `TestDomainRequiredInProduction`, `TestDatabaseURLFor` (`internal/platform/config`) |
| Structured JSON logging to journald (stdout), redaction | `TestLogLineFields`, `TestRedactsSensitiveKeys`, `TestRedactsNestedAndDSN` (`internal/platform/logging`); River's job error text scrubbed: `TestFailingJobLogsJobFailed` |
| Error handling | `TestPanicBecomesProblem`, `TestWriteErrorMapsKinds`, `TestNotFoundAndMethodNotAllowedAreProblems`, `TestRequestIDIgnoresClientValue`, `TestAccessLogHasNoQueryString` (`internal/httpx`) |
| River jobs | `TestEnqueueInTenantTxRunsOnce`, `TestEnqueueRolledBackRunsNothing`, `TestFailingJobLogsJobFailed`, `TestWorkerStopDoesNotLoseRunningJob`, `TestRiverUpIsIdempotent`, `TestTenantCannotTouchOtherRestaurantsJobs`, `TestTenantJobRequiresRestaurantID` (`internal/jobs`); `menuly worker` health 200 and stop in about 5 ms when idle |
| `audit_logs` event registry with schema validation | `TestRegistryIsValid`, `TestRegisteredEvents` (F1), `TestValidateRejectsBadSchema`; `TestRecordWritesEnvelope` (F3), `TestRecordNoEventOnRollback`, `TestRecordExactlyOnce`, `TestRecordRejects`, `TestRecordTenantEvents` (`internal/audit`) |
| DB roles + RLS helpers, `pg_ident.conf` mappings (D-95) | `TestEnsureRolesIsIdempotent`, `TestRolesConnect`, `TestEnsureRolesTakesOverGooseTable`, `TestTenantSeesOnlyOwnRestaurant`, `TestNoTenantSettingReturnsNothing`, `TestTenantSettingDoesNotLeakAcrossTransactions`, `TestTenantCannotWriteOtherRestaurantsEvents`, `TestPublicRoleColumns`, `TestAuditLogAppendOnly` (`internal/platform/db`); mappings: `infra/scripts/test-db-setup.sh` (run by `make infra-check`) |
| `restaurants.kind` | `TestKindDefaultsToTest`, `TestSlugRule`; F7's permission test and `restaurant.kind_changed` come with T6 |
| `release.deployed` | `TestReleaseDeployedRecorded`, `TestReleaseDeployedRejectsLabel`, `TestReleaseDeployedDevVersion` (`cmd/menuly`); F4 "deploy log shows the event" is verified at the first deploy (T14 rehearsal) |
| `GET /internal/tls/allowed` | `TestParseRestaurantHost`, `FuzzParseRestaurantHost` (30 s, nothing found), `TestTLSAllowedRequiresLoopbackHost`, `TestTLSAllowed` |
| Shutdown deadline 10 s with a test | `TestShutdownTimeoutIs10s`, `TestServeUntilStopsAtDeadline`, `TestServeUntilDrainsQuickRequests` |
| OpenAPI response checks from the first endpoint (doc 13 §2.7) | `TestHealthResponsesMatchContract`, `TestTLSAllowed` (`openapitest.Check`); `openapitest_test.go` shows `Check` rejects bad responses |

Not verifiable without the instance (reported as "not run" until the T14 rehearsal): the peer mappings on the real PostgreSQL 17, Caddy's on-demand issuance through `ask`, and the deploy log line of `release.deployed`.

## Progress

| Task | State | Commit |
|---|---|---|
| 0 Release build fix (`build-release.sh` read `GOMODCACHE` under the temporary `GOPATH`) | done | `0964a96` |
| 1 Config and logging | done (`go test -race` config + logging, `make go-lint`, `make go-test` pass) | see git log |
| 2 Shutdown 10 s | done (`go test -race ./cmd/menuly/`, lint) | see git log |
| 3 Roles and pools | done (`go test -race ./...` with a local PostgreSQL 16 cluster; `make migrate`, `make rlscheck` OK; CI to confirm) | see git log |
| 4 Migration and isolation | done (9 isolation tests + down/up; `make migrate`, `make rlscheck` OK) | see git log |
| 5 Audit writer | done (audit + ids tests incl. integration; lint clean) | see git log |
| 6 HTTP foundation | done (httpx, apperr, openapitest, httpserver tests; kin-openapi 3.1 check passed; lint, `pnpm openapi:lint`) | see git log |
| 7 River and worker | done (7 jobs tests; worker health 200, SIGTERM stop ~5 ms idle; lint) | see git log |
| 8 TLS ask endpoint | done (tenancy + httpserver tests, fuzz 30 s clean, `make sqlc-check`, lint, `pnpm openapi:lint`) | see git log |
| 9 Release events | done (3 cmd tests, exit 64 checked by hand, lint) | see git log |
| 10 Instance wiring | done (`make infra-check` passes incl. test-db-setup.sh; local end to end: db roles, migrate up, event release-deployed) | see git log |

## Handoff

- **Goal:** T4 platform core (doc 06 row T4).
- **Status:** build and review phases complete. Build: Tasks 0–10 (see Progress). Review: `security-reviewer` (no critical or high finding; fixes in `4ed2c5c`), `/code-review low` (1 finding, fixed in `8f13161`: the worker stops when River or its health server ends early), `spec-reviewer` (no blocker; fixes in `3c50266`, `f705ddf`, `bd8662f`). Final full run: `make check` passes; `go test -race ./...` with `MENULY_TEST_DATABASE_URL` passes with no test skipped; `menuly db roles`, `migrate up` and `rlscheck` pass on a fresh local database.
- **Founder decisions in the review:**
  1. Every tenant table has a `migrator_all` policy for `app_migrator` (FORCE subjects the owner to RLS; without it a backfill changed no row). Migration `00003_migrator_policies.sql`; `rlscheck` requires the policy; doc 05 §2 updated.
  2. `migration.applied` is built in T13 (doc 06 row T13, doc 09 §4.10).
  3. The required items the T4 security review added to doc 06 rows T5 and T12 are confirmed.
- **Other review fixes:** every 404 of `/internal/tls/allowed` is a problem response, as declared in the contract; class B event attributes are checked against their schema under test; doc 10 §4.1 deploy sequence, doc 03 §5 module tree, doc 06 Contract row, stale comments, and this plan's River order and `apperr` kind.
- **For the T5 plan (from the spec review):**
  - The log redaction keys `email` (fragment) and `ip` (exact) would hide `email_hash` (doc 09 §4.4) and the IP logged on authentication routes (doc 09 §5.2): allow-list hashed fields and give the auth IP an explicit key.
  - `.claude/rules/testing.md` still offers `testcontainers-go`, which doc 03 §5 replaced with the local stack and `MENULY_TEST_DATABASE_URL`; `.claude/rules/backend.md` does not yet name the `migrator_all` policy. Both are project rules for the founder to edit.
  - The step that upgrades River tests a deploy of the previous release ID against the upgraded River schema (unconfirmed whether an older `rivermigrate` refuses a newer schema).
- **Carried (written into doc 06 rows T5 and T12 as required work):** the Caddy access-log filter, the smaller env file for the worker and the migration step, the API holding `app_platform` (T5 plan puts it to the founder), and `/internal/host-check` outside `LoopbackOnly` (T12).
- **Not run (report as such):** CI (`ci.yml` does not run on branch pushes; it runs on the pull request); PostgreSQL 17 (tests ran on a local 16 cluster, no Docker here); `make infra-check` after the review (no infrastructure file changed in the review; it passed in the build); the peer mappings on the real instance, Caddy's `ask` call and the deploy-log line of `release.deployed` (T14 rehearsal); `make dev-up`.
- **Rulings made during the build:**
  1. River's migration and access rules run **after** goose in `menuly migrate up` (the policy uses `app_current_restaurant()`).
  2. Recovery middleware is innermost (request ID, access log, recovery), so the access log records a panic's 500.
  3. `jobs.Register` returns the number of workers registered; with zero, `menuly worker` idles because River refuses to start without a worker.
  4. `app_migrator` has its own policy on `river.river_job` and, by the founder's decision in the review, on every `public` tenant table.
  5. `TestTLSAllowedRequiresLoopbackHost` lives in `internal/httpserver` with a fake store; `/internal/tls/allowed` is mounted through `httpserver.Routes`.
  6. `ParseRestaurantHost` rejects non-ASCII input and uses `slugPattern` plus a length check instead of doc 05's lookahead.
  7. `Down` of migration 2 uses `DROP FUNCTION ... CASCADE` (it removes the River policy that uses it).
  8. The graceful-shutdown test checks `Ready` through the health object after cancel, because the listener closes at once.
- **First deploy:** run _Deploy_ **twice** for the first T4 release (the instance's bootstrap `menuly-deploy` predates `menuly-db-setup`; the first run stops at the migration, switches nothing; documented in `infra/README.md`).
- **Founder:** open a pull request when ready so CI runs; edit `.claude/rules/testing.md` and `backend.md` (above) if wanted. Kannada strings: none (no dashboard screens in T4).
- **Next action:** close phase on Opus at `medium` (doc 13 §6.6): `/clear`, `/start T4`; then update doc 00 §0 and doc 06 (T4 done, with the exit-check evidence), push.
