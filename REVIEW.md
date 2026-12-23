# Review priorities

Read by `/code-review`, the `security-reviewer` and `spec-reviewer` subagents, and the managed Code Review app if it is used.

## Flag, in priority order

1. **Tenant isolation and RLS:** a tenant table without RLS enabled, forced and with a policy; a store that does not take a `db.Scope`; a missing `SET LOCAL app.restaurant_id`; `app_platform` (BYPASSRLS) used by the API (only the worker and the `menuly admin` commands may use it; the API reads across restaurants only through RLS policies keyed on `app.user_id`: `self_read`, `member_read`, `internal_read`); the public path using anything but `app_public` (doc 05 §2, doc 03 §6.2). A change to database roles or mappings that runs at deploy must keep the switch-back release ready (D-75).
2. **Missing capability checks** on an endpoint, or a check on a role name instead of a capability (D-41, D-41a, doc 03 §6.1); a change that names a role or grants a capability without citing its register entry (D-41, D-41a, D-101, D-115, D-126, D-143, D-144), or that leaves doc 04 §6 and `authz.SystemRoles` out of step.
3. **Sessions, cookies, CSRF, CORS, Host rules:** `__Host-` cookies per app, exact Origin allow-list plus custom header on unsafe methods, viewer host matching the slug (doc 03 §4, §6, §10). A second-factor endpoint never lets a password-only session replace or remove an enrolled factor (D-09, D-135). An answer that hides whether an account exists is checked against every follow-up endpoint (lists, removes, updates), not only the first response. A rate limit on a path prefix states which methods it counts; reads that every page load makes are never limited like credential checks. An internal route that must answer only the instance checks the TCP peer (`RemoteAddr`) and the `Host` together; neither a forwarded header nor the `Host` alone proves the caller.
4. **Input and upload validation:** unbounded sizes, unchecked types, uploads outside `quarantine/` (doc 03 §8).
5. **Approval, revision and publishing invariants:** the first publication only by an Owner's or Manager's Publish or approval; no change by the team after onboarding without its recorded proof and a notice to the Owner, except hiding and pausing; dietary and allergen details public only when confirmed by an Owner or Manager, never by AI; only content in the active baseline reaches the public snapshot (doc 04 §7; D-116, D-117, D-143 to D-145). Until Roles and one Save is built, the code follows the earlier rule: approval never publishes; recorder ≠ approver.
6. **Job idempotency and concurrency:** jobs that are not safe to run twice, races between workers. Every check-then-record on a security counter (throttle, single-use code, rotation) is atomic, with a concurrency test. Every code path that ends a token early is listed in the test of the job that acts on that token's expiry. A trigger that checks another row at commit locks it `FOR SHARE`, proved by a concurrency test.
7. **Performance:** query counts (N+1), payload sizes against the QR-4 budgets, unclosed rows, bodies or goroutines, and any claim that code is faster or optimized without a measured before and after.
8. **Missing tests** for new behaviour, including isolation and permission tests for every new endpoint. Every negative assertion ("never sent", "never shown") has a positive control in the same test. A test helper that can call `t.Fatalf` is never called from a goroutine the test waits on without a sentinel (a `defer` that reports the result), or the test hangs instead of failing. A form that creates a record has a route test that it leaves the create screen once saved. A rule on which fields a role may see has a read test per role, with the data the API gives that role. A database test that skips without `MENULY_TEST_DATABASE_URL` is not counted as passed unless the run shows it ran (`go test -v`). A screen showing a record others can change takes its version from its latest read, and its 409 test uses a conflict the server can really produce.
9. **English, Kannada, Hindi and Tamil string completeness** for every new text a user sees, emails included (D-139); a dashboard view without a loading, empty or error state; a control whose accessible name does not contain its visible text (WCAG 2.5.3), tested in every language the screen has; a style that bypasses the design tokens; a public menu template that departs from the founder's screenshot (D-37).
10. **Personal data** in logs (passwords, tokens, cookies, links, request bodies), and any customer detail of a delivery app order that is stored anywhere (D-154).
11. **Register and plan values:** a limit taken from the register follows its exact wording ("lock for 15 min" is not "within 15 min"), with a test that tells the two readings apart; a value the plan marks **[R]** (a limit, a closed set) is used as written, and an implementer who departs from it says so in the report; the reviewer checks the plan's figures and sets against the code.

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
