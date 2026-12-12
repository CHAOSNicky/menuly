# ADR-011 — OpenAPI contract-first API

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** none specific; React + TypeScript frontends and a Go backend (D-57, D-58). **Technical recommendation [R]** in full: an engineering choice that can change through a superseding ADR.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §12.

## Context
Three frontends (public menu, restaurant dashboard, admin dashboard) call one Go API. Hand-written clients drift from the server and hide breaking changes.

## Decision
- The API is described first in OpenAPI 3.1 (`services/api/openapi/`); Go types and server interfaces are generated (`oapi-codegen`) and so is the TypeScript client (the shared `api-client` package, doc 03 §13).
- REST and JSON; errors as RFC 9457 problem documents; optimistic concurrency with `version` / `If-Match`; cursor pagination; idempotency keys on uploads and publishing.
- CI fails when generated code is out of date with the contract.

## Consequences
- Frontend and backend changes meet at a reviewed contract; breaking changes show up in the diff.
- Generation adds a build step and constrains some Go handler shapes.

## Alternatives considered
Code-first with generated documentation (rejected: the contract would follow the code instead of guiding it); GraphQL (not needed for these screens).
