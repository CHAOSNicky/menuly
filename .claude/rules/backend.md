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
- Tenant stores require a `TenantScope`. Inside the transaction: `SET LOCAL app.restaurant_id`; RLS enforces it. `app_platform` (BYPASSRLS) only in narrow internal repositories; the public read path only through `app_public` (doc 05 §2).
- A domain event is written in the same transaction as the change it records, and is registered in the event registry (`internal/audit`).
- Background jobs are idempotent: safe to run twice and safe to run concurrently.
- Keep it simple: no interface with one implementation unless a test needs it; no new dependency without a reason in the commit message.

## Migrations (goose, `services/api/migrations/`)

- One numbered SQL file per change with `-- +goose Up` and `-- +goose Down`.
- Every table with a `restaurant_id`: `ENABLE` and `FORCE ROW LEVEL SECURITY` plus a `tenant_isolation` policy on `app_current_restaurant()`. `make rlscheck` and CI check it.
- Composite foreign keys `(restaurant_id, id)` between tenant tables (doc 03 §6.2 layer 4).
- An index for every new query path that filters or joins on a non-key column.
- Expand and contract: add, backfill, switch, then remove in a later release. No destructive change (drop, rename, type change) without a written plan in the step's plan file (D-75).
- Grant only what each role needs (`app_tenant`, `app_public`, `app_platform`, `app_readonly`).
