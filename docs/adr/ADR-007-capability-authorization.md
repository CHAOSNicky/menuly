# ADR-007 — Capability-based authorization

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** authorization by capabilities, never hard-coded role checks (D-07); internal access to all restaurants now, assignment later without endpoint changes (D-08); role permissions (D-41, amended R5 and R25; D-41a). **Technical recommendations [R]:** capability names, role assignments not fixed by a decision (for example item visibility for Owner and Manager, D-94), and the lint rule.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §6.1; [`../04-domain-model.md`](../04-domain-model.md) §6.

## Context
Roles will change (custom roles, assigned internal access), and the permission model must be testable endpoint by endpoint.

## Decision
- Capabilities are constants in a code registry (`catalog.price.update`, `content.approve`, `publishing.publish`, …); roles are data (`roles`, `role_capabilities`), seeded with Owner, Manager, Staff and the four internal roles.
- Handlers check capabilities, never role names; a lint rule rejects role-name comparisons **[R]**.
- Internal access policy is a platform setting (`all_restaurants` now; `assigned_restaurants` supported in the same middleware).
- Publishing is an internal capability only (D-13).

## Consequences
- Custom roles later are new rows, not code changes.
- The permission suite tests every endpoint against every role, including direct API calls by Staff.

## Alternatives considered
Role checks in handlers (rejected, D-07).
