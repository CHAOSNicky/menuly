# ADR-001 — Modular monolith with API and worker modes

**Status:** Accepted (2026-12-11, R25); **partly superseded by [ADR-012](ADR-012-lean-phase1-infrastructure.md)** (R27, D-95): the binary is no longer packaged as a container image, and the API and worker run as two systemd services sharing one instance role instead of two ECS tasks with their own task roles. **Founder-confirmed:** Go modular monolith, no premature microservices (D-57); monorepo (D-61); API and worker as two ECS tasks on the EC2 instance, each with its own task role (D-81). **Technical recommendations [R]:** the module layout and dependency rules.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §3, §5.

## Context
A small team builds and runs a multi-tenant product with one database, one instance and a handful of background jobs. Separate services would add deployment, networking and consistency work without a scaling need.

## Decision
- One Go binary (`services/api`, `cmd/menuly`) with modes: `serve` (HTTP API), `worker` (background jobs), plus `migrate`, `seed`, `report` and a break-glass `admin` command.
- The binary is packaged once as a container image and runs as two ECS tasks (API and worker) on the instance (D-81).
- Code is split into domain modules under `internal/` (identity, tenancy, catalog, content, publishing, media, billing, …) **[R]**. A module never queries another module's tables; calls between modules are in-process; asynchronous work is a job; the dependency direction is checked in CI **[R]**.

## Consequences
- One artifact to build, scan and deploy; one migration history.
- A slow job cannot block HTTP requests, because the worker runs in its own task; both still share one instance (V3 checks the sizing).
- Splitting a module out later stays possible because module boundaries are enforced from the start (revisit trigger in doc 03 §16).

## Alternatives considered
Microservices (rejected by D-57); a single process serving HTTP and jobs (rejected: job load would affect API latency).
