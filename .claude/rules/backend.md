---
paths:
  - "services/api/**"
  - "infra/ops/**"
---

# Backend (Go) and migrations

Design: [doc 03](../../docs/03-system-architecture.md) §5–§9 and §12, [doc 05](../../docs/05-database-design.md). golangci-lint (`services/api/.golangci.yml`) enforces style; this file holds only what it cannot.

## Go

- Wrap errors with context: `fmt.Errorf("load menu %s: %w", id, err)`. Compare with `errors.Is`/`errors.As`. Never log and return the same error.
- `slog` with structured fields. Never log passwords, tokens, cookies, links, request bodies or personal data (doc 03 §10). Log IDs, not names or emails.
- Every request, query and outbound call takes a `context.Context` with a deadline. No `context.Background()` in request paths.
- Handler → service → store. Invariants and state machines live in the service, not the handler or the store.
- Every endpoint checks a **capability** (for example `catalog.price.update`), never a role name (D-41, D-41a, doc 03 §6.1).
- Tenant stores require a `db.Scope`. Inside the transaction: `SET LOCAL app.restaurant_id`; RLS enforces it. `app_platform` (BYPASSRLS) only in the worker and the `menuly admin` commands, never in the API (it reads across restaurants through RLS policies keyed on `app.user_id`: `self_read`, `member_read`, `internal_read`); the public read path only through `app_public` (doc 05 §2).
- A command that stops using `app_platform` gets a test that runs it as its new role against the migrated schema.
- An endpoint that must not reveal whether an account exists fails at startup, never per request, when a dependency it needs is missing.
- A domain event is written in the same transaction as the change it records, and is registered in the event registry (`internal/audit`).
- Background jobs are idempotent: safe to run twice and safe to run concurrently.
- Keep it simple: no interface with one implementation unless a test needs it; no new dependency without a reason in the commit message.

- Release every resource: `defer rows.Close()` and check `rows.Err()`, close response bodies, stop tickers and timers; every goroutine has a way to end (its context).
- No N+1: load a list with one query or a batch, not one query per row.

## Performance: measure, then optimize

- Do not optimize blindly. First find the bottleneck and a baseline: `EXPLAIN (ANALYZE, BUFFERS)` for a query (on realistic data, for example the 300-item test menu of QR-4), `go test -bench` with `-benchmem` for code, `pprof` for CPU and memory. k6 runs only in Testing and rehearsal (D-95, doc 06).
- Change one thing, measure again, keep the change only if it helps. Record in the plan file: problem, bottleneck, change, measured before and after, trade-offs.
- Caching follows doc 03's design (the public snapshot and its cache headers). Add another cache only with a measured benefit and a stated way to keep it correct.
- Never trade correctness, security or readability for a gain too small to measure. Passing tests do not show that code is fast.

## Migrations (goose, `services/api/migrations/`)

- One numbered SQL file per change with `-- +goose Up` and `-- +goose Down`.
- Every table with a `restaurant_id`: `ENABLE` and `FORCE ROW LEVEL SECURITY` plus a `tenant_isolation` policy on `app_current_restaurant()` and a `migrator_all` policy for `app_migrator` (doc 05 §2). `make rlscheck` and CI check it.
- Composite foreign keys `(restaurant_id, id)` between tenant tables (doc 03 §6.2 layer 4).
- An index for every new query path that filters or joins on a non-key column.
- Expand and contract: add, backfill, switch, then remove in a later release. No destructive change (drop, rename, type change) without a written plan in the task's plan file (D-75).
- Grant only what each role needs (`app_tenant`, `app_public`, `app_platform`, `app_readonly`).
