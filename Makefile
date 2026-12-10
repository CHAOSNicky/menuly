# Local entry points. CI runs the same checks (.github/workflows/ci.yml).
# Requires: Go (version from services/api/go.mod), Node 24 (.nvmrc), pnpm via corepack,
# Docker for `make dev-up`.

API := services/api
GOLANGCI_LINT_VERSION := v2.16.0
GOVULNCHECK_VERSION := v1.11.0
# Build tools with the same Go toolchain as the module (go.mod is the single source).
export GOTOOLCHAIN := go$(shell sed -n 's/^go //p' $(API)/go.mod)

.PHONY: help dev-init dev-up dev-down check secrets-scan go-check go-lint go-test go-vuln web-check migrate rlscheck

help:
	@echo "make dev-init   create .env and dev/seaweedfs/s3.json from the examples (never overwrites)"
	@echo "make dev-up     start local Postgres, object storage and mail capture"
	@echo "make dev-down   stop local services (data volumes are kept)"
	@echo "make check      run every CI check that does not need a database"
	@echo "make secrets-scan  fail if a tracked file contains a private key"
	@echo "make migrate    apply migrations to DATABASE_URL"
	@echo "make rlscheck   verify row-level security on DATABASE_URL"

dev-init:
	@test -f .env || (cp .env.example .env && echo "created .env: replace the CHANGE_ME values")
	@test -f dev/seaweedfs/s3.json || (cp dev/seaweedfs/s3.example.json dev/seaweedfs/s3.json && echo "created dev/seaweedfs/s3.json: replace the CHANGE_ME values")

dev-up:
	docker compose up -d --wait

dev-down:
	docker compose down

check: secrets-scan go-check web-check

# Private keys never live in the repository (origin TLS key: Secrets Manager, see
# docs/prep/origin-resilience-design.md §2). Fails on any tracked file with a PEM private-key header.
secrets-scan:
	@if git grep -I -n -E -e '-----BEGIN ([A-Z0-9]+ )*PRIVATE KEY-----' -- . ; then \
		echo "secrets-scan: private key found in tracked files (listed above)"; exit 1; \
	else echo "secrets-scan: no private keys in tracked files"; fi

go-check: go-lint go-test

go-lint:
	cd $(API) && test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	cd $(API) && go vet ./...
	cd $(API) && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

go-test:
	cd $(API) && go test -race ./...

go-vuln:
	cd $(API) && go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

web-check:
	pnpm install --frozen-lockfile
	pnpm check

migrate:
	cd $(API) && go run ./cmd/menuly migrate up

rlscheck:
	cd $(API) && go run ./cmd/rlscheck
