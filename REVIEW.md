# Review priorities

Read by `/code-review`, the `security-reviewer` and `spec-reviewer` subagents, and the managed Code Review app if it is used.

## Flag, in priority order

1. **Tenant isolation and RLS:** a tenant table without RLS enabled, forced and with a policy; a store that does not take a `db.Scope`; a missing `SET LOCAL app.restaurant_id`; `app_platform` (BYPASSRLS) used by the API (only the worker and the `menuly admin` commands may use it; the API reads across restaurants only through RLS policies keyed on `app.user_id`: `self_read`, `member_read`, `internal_read`); the public path using anything but `app_public` (doc 05 §2, doc 03 §6.2). A change to database roles or mappings that runs at deploy must keep the switch-back release ready (D-75).
2. **Missing capability checks** on an endpoint, or a check on a role name instead of a capability (D-41, D-41a, doc 03 §6.1); a change that names a role or grants a capability without citing its register entry (D-41, D-41a, D-101), or that leaves doc 04 §6 and `authz.SystemRoles` out of step.
3. **Sessions, cookies, CSRF, CORS, Host rules:** `__Host-` cookies per app, exact Origin allow-list plus custom header on unsafe methods, viewer host matching the slug (doc 03 §4, §6, §10). A second-factor endpoint never lets a password-only session replace or remove an enrolled factor (D-09, D-36).
4. **Input and upload validation:** unbounded sizes, unchecked types, uploads outside `quarantine/` (doc 03 §8).
5. **Approval, revision and publishing invariants:** approval never publishes; only approved content in the active baseline reaches the public snapshot; recorder ≠ approver (doc 04 §7).
6. **Job idempotency and concurrency:** jobs that are not safe to run twice, races between workers.
7. **Performance:** query counts (N+1), payload sizes against the QR-4 budgets, unclosed rows, bodies or goroutines, and any claim that code is faster or optimized without a measured before and after.
8. **Missing tests** for new behaviour, including isolation and permission tests for every new endpoint.
9. **English and Kannada string completeness** for dashboard text (D-28); a dashboard view without a loading, empty or error state; a style that bypasses the design tokens; a public menu template that departs from the founder's screenshot (D-37).
10. **Personal data** in logs (passwords, tokens, cookies, links, request bodies).

## Skip

Anything Prettier, ESLint, gofmt, goimports or golangci-lint already enforce.

## Finding format

```
[Severity] path/to/file.go:42 — title
Impact: what goes wrong, for whom.
Evidence: the code path or the input that fails.
Fix: the change.
```

Severity is Critical, High, Medium or Low. A suspicion without evidence is marked **unconfirmed**.
