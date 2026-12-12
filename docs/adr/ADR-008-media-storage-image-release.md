# ADR-008 — Media storage and publish-time image release

**Status:** Accepted (2026-12-11, R25); **partly superseded by [ADR-012](ADR-012-lean-phase1-infrastructure.md)** (R27, D-95): published renditions go to `media/published/` in the single private bucket and to the instance disk, served by Caddy; there is no published-images bucket or CloudFront. The quarantine, validation and publish-time release rules are unchanged. **Founder-confirmed:** photography in the pilot, originals and edited images kept, real food only (D-66); agreement, payment and usage rights before publication (D-22); WebP with JPEG fallback, AVIF only by a later founder decision (D-30); immutable snapshots, unpublished content never public (D-62). **Technical recommendations [R]:** bucket layout, upload limits, rendition sizes and key scheme.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §8.

## Context
Photos are uploaded before approval and payment, but an approved-but-unpublished or unpaid photo must never be fetchable by the public.

## Decision
- Uploads go by size-limited presigned POST to a private quarantine prefix (1-day lifecycle); the worker validates type, decodes, checks the pixel limit and hashes before moving to `originals/` or `masters/` **[R]**.
- Renditions (WebP and JPEG, 320/640/1280 px **[R]**) are generated at approval into a private `renditions/` prefix.
- Only at a full publish (or rollback) are the renditions of published photo versions copied to the published-images bucket, reachable only through CloudFront origin access control, with content-addressed immutable keys.
- External-approval evidence is stored privately under `evidence/`.

## Consequences
- The public bucket holds only published images; there is nothing else to guess or leak.
- A harmful image is removed by publishing a correction and purging its `/img/{key}` path (D-46).

## Alternatives considered
Public renditions on approval (rejected: would expose approved-but-unpublished photos, earlier FR-7.6 superseded).
