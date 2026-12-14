---
paths:
  - "services/api/**"
  - "apps/**"
  - "packages/**"
  - "infra/**"
  - ".github/**"
---

# Security

Design: [doc 03](../../docs/03-system-architecture.md) §4, §6, §8, §10. Review checklist: [`REVIEW.md`](../../REVIEW.md).

- **Tenant isolation:** access comes from database state, never from client-supplied IDs. Unknown or foreign tenant → 404. RLS is the last layer, not the only one.
- **Capabilities** are checked on the server for every endpoint (D-41, D-41a). The UI hiding a button is not a control.
- **Sessions and cookies:** random 256-bit tokens stored as SHA-256; `__Host-` cookies, Secure, HttpOnly, host-only, separate per app; idle and absolute timeouts; revoke on password or 2FA change.
- **CSRF:** per-session token, exact Origin allow-list and a custom header on unsafe methods. SameSite is not relied on.
- **CORS and Host:** exact allow-lists; the public API resolves the restaurant from the slug, which must match the viewer host.
- **Input:** validate size, type and format at the edge; parameterised SQL only; bounded request bodies.
- **Uploads:** presigned only to `quarantine/`; the worker validates type, size and dimensions before anything is published (doc 03 §8).
- **Logs:** no passwords, tokens, cookies, links, request bodies or personal data.
- **Secrets:** none anywhere in the repository; production secrets live in SSM Parameter Store (D-87). Use obvious placeholders in tests and examples.
- **Passwords:** Argon2id, minimum length 10. TOTP per doc 03 §10.
