# ADR-006 — Sessions, cookies and CSRF on a shared parent domain

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** host layout, host-only secure cookies, separate restaurant and internal authentication boundaries, dashboard cookies never shared with restaurant subdomains (D-01); mandatory TOTP for internal users (D-09); email and password login with **optional TOTP for Owners** (D-36, amended R25). **Technical recommendations [R]:** cookie names and attributes, CSRF mechanism, session timeouts, duplicate-cookie rejection.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §4, §6, §10.

## Context
Dashboards (`app.`, `admin.`) and public menus (`{slug}.`) share the registrable domain `menuly.co.in`, so they are same-site for browsers. A restaurant subdomain must never be able to read, set or shadow a dashboard session.

## Decision
- Server-side sessions; a random 256-bit token in a `__Host-` cookie (`Secure`, `HttpOnly`, `Path=/`, no `Domain`), one per app (`__Host-menuly_app`, `__Host-menuly_admin`); only the SHA-256 of the token is stored **[R]**.
- Admin and restaurant sessions are separate scopes; a session of one app is never valid on the other.
- CSRF: `SameSite` is not relied on; every state-changing request needs an exact `Origin` match and a custom header, plus a per-session CSRF token **[R]**. A request with duplicate session-cookie names is unauthenticated.
- Second factor: TOTP is required before any admin endpoint for internal users (D-09) and before any restaurant endpoint for an Owner who enrolled it (D-36, R25); recovery codes are hashed; recovery by a Platform Owner after an identity check revokes all sessions.
- Sessions of restaurant users are revoked when the restaurant's recovery period ends or it is marked `churned` (D-04b, D-31, R25).

## Consequences
- Tenant-controlled content on public menus cannot reach dashboard sessions; strict CSP and escaping remain required.
- Owners arriving from email links still work (`SameSite=Lax` recommended for the restaurant session, `Strict` for admin) **[R]**.

## Alternatives considered
A cookie scoped to `.menuly.co.in` (rejected, D-01); a separate registrable domain for dashboards (not needed with host-only cookies; revisit if a browser change weakens host-only isolation).
