# Menuly

Branded, mobile-friendly digital menus in English, Kannada, Hindi and Tamil for restaurants in Bengaluru, with ordering from the table, a kitchen view and bills. It is software plus an optional managed content service; a photography service comes in the next phase (D-182).

**Status:** [`docs/STATUS.md`](docs/STATUS.md). The design documents in [`docs/`](docs/README.md) are the source of truth; the [decision register](docs/07-decision-register.md) is authoritative for decision status.

## Layout

| Path                        | Contents                                                                                                                                       |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `services/api`              | Go modular monolith: one binary with `serve`, `worker` and `migrate` modes and admin commands, embedded goose migrations, OpenAPI 3.1 contract |
| `apps/public-menu`          | Customer menu at `{slug}.menuly.co.in` (Vite + React + TypeScript)                                                                             |
| `apps/restaurant-dashboard` | Restaurant dashboard at `app.menuly.co.in`                                                                                                     |
| `apps/admin-dashboard`      | Internal dashboard at `admin.menuly.co.in`                                                                                                     |
| `packages/`                 | Shared front-end packages: `api-client`, `approvals`, `auth-ui`, `dashboard-shell`, `i18n`, `menu-editor`                                      |
| `e2e/`                      | Playwright journeys with axe (`make e2e`) and the cookie-tossing fixture page                                                                  |
| `dev/`                      | Local-only files: the HTTPS front `dev/Caddyfile` (`make dev-web`) and the SeaweedFS configuration                                             |
| `docker-compose.yml`        | Local Postgres, S3-compatible storage and mail capture (local only)                                                                            |
| `docs/`                     | Design documents                                                                                                                               |

## Local setup

Requirements: Go (version in `services/api/go.mod`; downloaded automatically by the Go command), Node 24 (`.nvmrc`), pnpm via `corepack enable`, Docker.

```bash
make dev-init     # creates .env and dev/seaweedfs/s3.json; replace the CHANGE_ME values
make dev-up       # starts Postgres, object storage, mail capture on 127.0.0.1
set -a; . ./.env; set +a
make migrate      # applies migrations to DATABASE_URL
make rlscheck     # verifies row-level security on every tenant table
scripts/seaweedfs.sh bucket menuly-local   # once: the local bucket for uploads
make check        # runs the CI checks that need no database
```

### Browser journeys

`make e2e` builds the apps and the API, creates a throwaway database on the server of `DATABASE_URL` (a superuser, as in `.env.example`), migrates and seeds it (`menuly seed e2e`), starts the API, the worker and Caddy, and runs the Playwright journeys in Chromium, Firefox and WebKit at a desktop and a 360 px viewport. It needs:

- `127.0.0.1 app.menuly.localhost admin.menuly.localhost test-a.menuly.localhost e2e-cafe.menuly.localhost e2e-bistro.menuly.localhost menuly.localhost` in `/etc/hosts`;
- `caddy` and `psql` on the PATH;
- object storage: a server on port 8333 (`make dev-up`) is used; otherwise `scripts/seaweedfs.sh` downloads the pinned SeaweedFS binary, checks it and runs it;
- Mailpit: `make dev-up` (the compose service), or a running instance on port 8025, or a `mailpit` binary on the PATH (`E2E_MAILPIT_BIN` names one);
- the browsers: `pnpm --filter @menuly/e2e exec playwright install --with-deps`. `E2E_BROWSERS=chromium` runs one browser only; `PLAYWRIGHT_CHROMIUM_EXECUTABLE=<path>` makes it use an existing Chromium (for a machine that cannot install browsers).

`make dev-web` serves the same HTTPS front (`https://app.menuly.localhost:8443`, `admin.`) for working by hand; run the API with `MENULY_ORIGIN_PORT=8443` and `caddy trust` once, or accept the certificate warning.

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
