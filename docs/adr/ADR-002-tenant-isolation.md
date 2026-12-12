# ADR-002 — Tenant isolation

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** multi-tenant from day one with a shared database and tenant-aware data access plus row-level security (doc 03 §1); internal access to all restaurants now, with assigned-restaurant restriction supported later (D-08). **Technical recommendations [R]:** the isolation layers, database roles and the `app_public` role (R24).
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §6; [`../05-database-design.md`](../05-database-design.md) §2, §3.8.

## Context
Every restaurant's drafts, approvals, prices and users must stay invisible to every other restaurant and to the public, in one shared PostgreSQL database.

## Decision
Defence in depth, each layer tested:
1. Access middleware decides from database state, never from client-supplied IDs; no access returns 404.
2. Tenant stores require a typed `TenantScope` value.
3. PostgreSQL RLS with `FORCE ROW LEVEL SECURITY`, keyed on `app.restaurant_id` set with `SET LOCAL` inside each transaction.
4. Composite foreign keys `(restaurant_id, id)` so rows cannot point across tenants.
5. The public read path uses its own role `app_public` (no BYPASSRLS): column-restricted `SELECT` on restaurants, slug history, QR codes and current public snapshots only **[R]**.
6. Automated isolation and permission suites over every endpoint.

Database roles **[R]**: `app_migrator` (owns tables), `app_tenant` (RLS), `app_public` (public read path), `app_platform` (BYPASSRLS, narrow internal repositories only), `app_readonly` (support and reporting).

## Consequences
- A bug in one layer is caught by another; the public path cannot read drafts, approvals or users even if its code is wrong.
- Platform-wide internal screens need deliberate `app_platform` repositories, which are few and reviewed.

## Alternatives considered
Database per tenant (revisit only if a tenant needs contractual isolation, doc 03 §16); application-only filtering without RLS (rejected: a single missed filter would leak data).
