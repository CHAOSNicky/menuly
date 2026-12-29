# Local entry points. CI runs the same checks (.github/workflows/ci.yml).
# Requires: Go (version from services/api/go.mod), Node 24 (.nvmrc), pnpm via corepack,
# Docker for `make dev-up`.

API := services/api
# Go modules checked by go-lint, go-test and go-vuln (infra/ops: the uptime function, T3).
GO_MODULES := $(API) infra/ops
GOLANGCI_LINT_VERSION := v2.16.0
GOVULNCHECK_VERSION := v1.11.0
GITLEAKS_VERSION := v8.30.1
ZIZMOR_VERSION := 1.33.1
CHECKOV_VERSION := 3.4.15
GITLEAKS := go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
# Build tools with the same Go toolchain as the module (go.mod is the single source).
export GOTOOLCHAIN := go$(shell sed -n 's/^go //p' $(API)/go.mod)
# The WebP encoder is translated to Go; without this tag it would look for the
# machine's libwebp. Also set in ci.yml and infra/scripts/build-release.sh.
export GOFLAGS := -tags=nodynamic

.PHONY: help dev-init dev-up dev-down check secrets-scan security-check go-check go-lint go-test go-vuln sqlc sqlc-check web-check migrate rlscheck dev-web e2e texts-list infra-check uptime-lambda release

help:
	@echo "make dev-init   create .env and dev/seaweedfs/s3.json from the examples (never overwrites)"
	@echo "make dev-up     start local Postgres, object storage and mail capture"
	@echo "make dev-down   stop local services (data volumes are kept)"
	@echo "make check      run every CI check that does not need a database"
	@echo "make secrets-scan  fail on a private key in tracked files, or a secret in history or staged changes (gitleaks)"
	@echo "make security-check  zizmor, pnpm audit and Checkov, as security.yml (needs zizmor, checkov)"
	@echo "make migrate    create the database roles, then apply migrations to DATABASE_URL"
	@echo "make rlscheck   verify row-level security on DATABASE_URL"
	@echo "make dev-web    serve the built dashboards and proxy /api over local HTTPS (dev/Caddyfile, port 8443)"
	@echo "make e2e        run the Playwright journeys on a throwaway database (see the target)"
	@echo "make texts-list   texts-for-review.csv: every screen, email and error page text in four languages"
	@echo "make infra-check   OpenTofu format and validate, shellcheck, user data, SSM document, Caddyfile (needs tofu, shellcheck)"
	@echo "make uptime-lambda build infra/ops/dist/uptime-lambda.zip (arm64) for the uptime check"
	@echo "make release       build dist/menuly-<git sha>.tar.zst for the production instance (clean tree)"

dev-init:
	@test -f .env || (cp .env.example .env && echo "created .env: replace the CHANGE_ME values")
	@test -f dev/seaweedfs/s3.json || (cp dev/seaweedfs/s3.example.json dev/seaweedfs/s3.json && echo "created dev/seaweedfs/s3.json: replace the CHANGE_ME values")

dev-up:
	docker compose up -d --wait

dev-down:
	docker compose down

check: secrets-scan go-check web-check

# Private keys never live in the repository (D-87; TLS keys stay with Caddy on the
# instance, docs/10-aws-infrastructure-options.md §5). Fails on any tracked file with a PEM private-key header,
# then runs gitleaks over the git history and the staged changes (.gitleaksignore lists reviewed false positives).
secrets-scan:
	@if git grep -I -n -E -e '-----BEGIN ([A-Z0-9]+ )*PRIVATE KEY-----' -- . ; then \
		echo "secrets-scan: private key found in tracked files (listed above)"; exit 1; \
	else echo "secrets-scan: no private keys in tracked files"; fi
	@$(GITLEAKS) git --redact --no-banner --log-level warn .
	@$(GITLEAKS) git --pre-commit --staged --redact --no-banner --log-level warn .
	@echo "secrets-scan: gitleaks found no secrets in history or staged changes"

# The checks of .github/workflows/security.yml. Locally the tools come from the
# cloud setup script; CI runs the same pinned versions with pipx.
security-check:
	zizmor --offline --persona regular .github/
	pnpm audit --audit-level low
	checkov --quiet --compact --skip-download --framework terraform --directory infra/

go-check: go-lint go-test sqlc-check

go-lint:
	@for m in $(GO_MODULES); do \
		echo "== $$m"; \
		(cd $$m && test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)) || exit 1; \
		(cd $$m && go vet ./...) || exit 1; \
		(cd $$m && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...) || exit 1; \
	done

go-test:
	@for m in $(GO_MODULES); do (cd $$m && go test -race ./...) || exit 1; done

# sqlc runs as a Go tool from services/api/tools (its own module, so its
# dependencies stay out of the application's go.mod). Generated code is committed.
sqlc:
	cd $(API) && go tool -modfile=tools/go.mod sqlc generate

sqlc-check:
	cd $(API) && go tool -modfile=tools/go.mod sqlc diff

go-vuln:
	@for m in $(GO_MODULES); do (cd $$m && go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...) || exit 1; done

web-check:
	pnpm install --frozen-lockfile
	pnpm check

# `db roles` needs a superuser DATABASE_URL (the local stack's user); `migrate up`
# then connects as app_migrator.
migrate:
	cd $(API) && go run ./cmd/menuly db roles && go run ./cmd/menuly migrate up

rlscheck:
	cd $(API) && go run ./cmd/rlscheck

# The texts of the screens, emails and error pages in the four languages, for the
# native speakers (D-139).
texts-list:
	pnpm run texts:list

# Local HTTPS front (dev/Caddyfile): app., admin. and test-a.menuly.localhost on
# port 8443, serving the built apps (pnpm build) and proxying /api/* to the API on
# 127.0.0.1:8080, which needs MENULY_ORIGIN_PORT=8443. Needs caddy.
dev-web:
	MENULY_MEDIA_DIR=$${MENULY_MEDIA_DIR:-$(CURDIR)/.local/media} MENULY_DEV_ROOT=$(CURDIR) caddy run --config dev/Caddyfile --adapter caddyfile

# Browser journeys (doc 13 §2.7): Playwright with axe in Chromium, Firefox and
# WebKit at a desktop and a 360 px viewport. Global setup creates a throwaway
# database on DATABASE_URL's server (a superuser, see .env.example), migrates and
# seeds it, starts the API, the worker, Mailpit (a running one, a mailpit binary
# on PATH, or docker compose) and Caddy, and drops the database afterwards.
# Needs the hosts of the README in /etc/hosts, psql and caddy. E2E_BROWSERS=chromium
# narrows the browsers; `pnpm --filter @menuly/e2e exec playwright install` installs them.
e2e:
	pnpm install --frozen-lockfile
	pnpm --filter @menuly/public-menu --filter @menuly/restaurant-dashboard --filter @menuly/admin-dashboard build
	cd $(API) && go build -o bin/menuly ./cmd/menuly
	# Moves the clock of the trial for one journey; in no release.
	cd $(API) && go build -o bin/e2etick ./cmd/e2etick
	pnpm --filter @menuly/e2e run e2e

infra-check:
	@infra/scripts/check.sh

# The uptime check Lambda (infra/ops): one arm64 binary named bootstrap for
# the provided.al2023 runtime; the production stack deploys this zip
# (variable uptime_lambda_zip).
uptime-lambda:
	@mkdir -p infra/ops/dist
	@cd infra/ops && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -tags lambda.norpc -ldflags='-s -w' -o dist/bootstrap ./cmd/uptime
	@cd infra/ops/dist && rm -f uptime-lambda.zip && touch -d 1980-01-01T00:00:00Z bootstrap && zip -q -X uptime-lambda.zip bootstrap && rm bootstrap
	@echo "infra/ops/dist/uptime-lambda.zip"

# Release package for the production instance (doc 10 §4.1).
release:
	@infra/scripts/build-release.sh
