# ADR-003 — Published baselines, public snapshots and fast updates

**Status:** Accepted (2026-12-11, R25); **caching part superseded by [ADR-012](ADR-012-lean-phase1-infrastructure.md)** (R27, D-95): with no CDN, the snapshot response is `Cache-Control: public, max-age=30` with an `ETag`; there is no `stale-if-error` window and no purge. Baselines, snapshots and fast updates are unchanged. **Founder-confirmed:** approval and publishing are separate and only Menuly publishes, after Owner approval (D-13); publication scope (D-42); immutable, versioned snapshots and rollback (D-62); fast updates for prices, availability and the other fast-update fields without leaking drafts (D-63, D-44); restaurant emergency path by hiding an item (D-94). **Technical recommendations [R]:** the baseline/snapshot split, the debounce, cache header values and retention.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §7; [`../05-database-design.md`](../05-database-design.md) §3.8.

## Context
Governed content (names, descriptions, allergens, photos, translations, branding, offers) must reach the public only through an explicit internal publish, while prices and availability must change within a minute and without anyone publishing.

## Decision
- **Published baseline** (`publications`): an explicit full publish by an internal user freezes which approved revision, photo version and branding revision each item has, plus basic fields. Internal and immutable.
- **Public snapshot** (`public_snapshots`): the JSON customers receive, always rendered from exactly one baseline plus the current fast-update fields; immutable and versioned; `restaurants.current_public_snapshot_id` points to the live one. Triggers: `full_publish`, `fast_update`, `offer_window`, `rollback`, `pause`, `resume`.
- **Fast update** **[R]**: a price or availability change enqueues a render, debounced 5 s per restaurant, from the current baseline; it never reads drafts or approved-but-unpublished revisions. Price entries keep their IDs across updates, so offers stay attached to the right price (R24).
- **Caching** **[R]**: `s-maxage=30, stale-while-revalidate=15, stale-if-error=86400` (24 h window confirmed in D-46), so the worst-case propagation is about 52 s against the 60 s target (D-65).
- **Rollback**: re-activates an earlier baseline, rendered with current fast-update fields.

## Consequences
- What customers see is always a complete, schema-validated, allow-listed document; a render failure leaves the previous snapshot live.
- Each snapshot is reproducible from its baseline and the audit log, so `fast_update` and `offer_window` snapshots can be pruned after 90 days **[R]**.
- A wrong governed field needs Menuly to publish a correction; until then the restaurant hides the item (D-94).

## Alternatives considered
Rendering the public menu directly from live tables (rejected: one query mistake could expose drafts); invalidating the CDN on every change (rejected: cost and rate limits; targeted purge is for emergencies only, D-46). *Note (R27, D-95): phase 1 has no CDN; snapshots are cached by browsers for at most 30 s and there is no purge.*
