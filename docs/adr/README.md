# Architecture Decision Records

**Status:** written 2026-12-11 at the founder's request (R25, answer to review question Q9). Each ADR is short and links to the design section that holds the detail; it does not repeat it.

**How to read the status of an ADR.** Every ADR separates two kinds of content, following the approval scope in [`../12-prerequisites-and-launch-gates.md`](../12-prerequisites-and-launch-gates.md) §1.1:
- **Founder-confirmed** parts cite their decision in [`../07-decision-register.md`](../07-decision-register.md), which stays the authoritative source for decision status.
- **Technical recommendations (`[R]`)** are implementation details chosen by engineering. They are not founder decisions and can change through a new or superseding ADR without a founder round, unless they would change a confirmed decision.

An ADR is never edited to change its decision: a new ADR supersedes it and both stay in this folder.

| ADR | Title | Main decisions |
|---|---|---|
| [ADR-001](ADR-001-modular-monolith.md) | Modular monolith with API and worker modes (runtime part superseded by ADR-012) | D-57, D-81 |
| [ADR-002](ADR-002-tenant-isolation.md) | Tenant isolation | D-01, D-08, D-57 |
| [ADR-003](ADR-003-baselines-snapshots-fast-updates.md) | Published baselines, public snapshots and fast updates (caching part superseded by ADR-012) | D-13, D-42, D-44, D-62, D-63 |
| [ADR-004](ADR-004-governed-content-approvals.md) | Governed content and approvals, including external approvals | D-10, D-11, D-12, D-51 |
| [ADR-005](ADR-005-postgres-job-queue.md) | Postgres-backed job queue | D-60 |
| [ADR-006](ADR-006-sessions-cookies-csrf.md) | Sessions, cookies and CSRF on a shared parent domain | D-01, D-09, D-36 |
| [ADR-007](ADR-007-capability-authorization.md) | Capability-based authorization | D-07, D-08, D-41, D-41a |
| [ADR-008](ADR-008-media-storage-image-release.md) | Media storage and publish-time image release (delivery part superseded by ADR-012) | D-22, D-30, D-62, D-66 |
| [ADR-009](ADR-009-qr-redirect.md) | Permanent QR redirect (edge and fallback parts superseded by ADR-012) | D-02, D-03, D-86 |
| [ADR-010](ADR-010-infrastructure.md) | Infrastructure (**superseded** by ADR-012) | D-24, D-24a, D-24b, D-24c, D-80, D-81, D-91, D-92 |
| [ADR-011](ADR-011-openapi-contract-first.md) | OpenAPI contract-first API | — (technical) |
| [ADR-012](ADR-012-lean-phase1-infrastructure.md) | Lean phase-1 infrastructure (single instance, below ₹4,000/month) | D-95 (Delegated), D-27, D-46, D-86 |
