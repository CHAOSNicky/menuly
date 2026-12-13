# ADR-009 — Permanent QR redirect

**Status:** Accepted (2026-12-11); **partly superseded by [ADR-012](ADR-012-lean-phase1-infrastructure.md)** (D-95): retired slugs are redirected by the API through Caddy, not by a CloudFront Function, and there is no outage fallback; QR links fail while the instance is down. **Founder-confirmed:** permanent short QR links `menuly.co.in/q/{code}` that redirect to the current menu URL, visits counted when the link is opened (D-03); slug rules and permanent redirects for old slugs (D-02); public menu and QR fallback during an origin outage (D-86, design approved D-90). **Technical recommendations [R]:** code format, cache headers and the edge redirect map.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §4, §7.3; [`../archive/prep/origin-resilience-design.md`](../archive/prep/origin-resilience-design.md) (historical) §5.

## Context
A printed QR code must keep working for the life of the restaurant, even if its slug changes, and the team needs a count of QR opens without tracking customers.

## Decision
- One active QR code per restaurant: a short random code (about 8 base32 characters) that is never reassigned **[R]**.
- `GET /q/{code}` is served by the API with `Cache-Control: no-store` and answers `302` to `https://{slug}.menuly.co.in`; every open reaches the API and is logged as a restaurant-level count.
- A changed slug is redirected `301` at the edge by a CloudFront Function with a map of retired to current slugs; old slugs are never reused.
- During an origin outage CloudFront serves a fallback page from S3, and opens are counted from CloudFront logs (D-86).

## Consequences
- QR identity survives slug changes and restaurant pauses (a paused restaurant shows the neutral paused page).
- Every QR open costs one API request, which is small at pilot volumes.

## Alternatives considered
Encoding the menu URL directly in the QR (rejected: a slug change would break printed codes).
