# Menuly

Branded, browse-only, multilingual digital menus for restaurants in Bengaluru, delivered as SaaS plus a managed photography and content service.

**Status:** repository and CI skeleton (step T2 in [`docs/06-implementation-plan.md`](docs/06-implementation-plan.md)). No product features yet; the lean production infrastructure code (T3, D-95) is in [`infra/`](infra/README.md) and has not been applied. The design documents in [`docs/`](docs/README.md) are the source of truth; the [decision register](docs/07-decision-register.md) is authoritative for decision status.

## Layout

| Path                        | Contents                                                                                                                                           |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `services/api`              | Go modular monolith: one binary with `serve` and `migrate` modes (worker and others arrive later), embedded goose migrations, OpenAPI 3.1 contract |
| `apps/public-menu`          | Customer menu at `{slug}.menuly.co.in` (Vite + React + TypeScript)                                                                                 |
| `apps/restaurant-dashboard` | Restaurant dashboard at `app.menuly.co.in`                                                                                                         |
| `apps/admin-dashboard`      | Internal dashboard at `admin.menuly.co.in`                                                                                                         |
| `packages/`                 | Shared front-end packages (added from T4 onward)                                                                                                   |
| `docker-compose.yml`        | Local Postgres, S3-compatible storage and mail capture (local only)                                                                                |
| `docs/`                     | Design documents                                                                                                                                   |

## Local setup

Requirements: Go (version in `services/api/go.mod`; downloaded automatically by the Go command), Node 24 (`.nvmrc`), pnpm via `corepack enable`, Docker.

```bash
make dev-init     # creates .env and dev/seaweedfs/s3.json; replace the CHANGE_ME values
make dev-up       # starts Postgres, object storage, mail capture on 127.0.0.1
set -a; . ./.env; set +a
make migrate      # applies migrations to DATABASE_URL
make rlscheck     # verifies row-level security on every tenant table
make check        # runs the CI checks that need no database
```

## Checks (CI and local)

- **Go:** `gofmt`, `go vet`, golangci-lint (incl. gosec), unit tests with the race detector, govulncheck.
- **Database:** migrations apply on PostgreSQL; RLS-coverage check (every table with `restaurant_id`, and `restaurants`, must have row-level security enabled, forced and with a policy); integration test of the check itself.
- **Event registry:** every registered domain event has a dotted name, a class and a closed JSON schema (`additionalProperties: false`).
- **Front end:** Prettier, ESLint (no `dangerouslySetInnerHTML`, `innerHTML` or `eval`), TypeScript strict typecheck, Vitest, Vite build.
- **OpenAPI:** Redocly lint (`recommended-strict`).

## Security rules for contributors

- Never commit secrets. `.env` and `dev/seaweedfs/s3.json` are git-ignored; production secrets live in SSM Parameter Store (D-95).
- Dependencies: pnpm installs only versions published at least one day ago and runs no dependency install scripts except reviewed ones (`pnpm-workspace.yaml`); Dependabot proposes updates weekly.
- CI has a read-only token and no cloud credentials; actions are pinned to commit SHAs.
