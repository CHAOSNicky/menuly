---
paths:
  - "**/*_test.go"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "**/e2e/**"
  - "**/*.spec.ts"
---

# Tests

Strategy: [doc 06](../../docs/06-implementation-plan.md) §3. Verification levels: `CLAUDE.md`.

- **Test first:** write the failing test, see it fail for the right reason, then write the code.
- **Go:** table-driven tests with named cases; `t.Parallel()` where safe; tests run with `-race`. Fuzz targets (`FuzzXxx`) for every parser and validator, with seed corpus cases for known bad inputs.
- **Integration:** against the local stack or CI's database (`MENULY_TEST_DATABASE_URL`, one fresh database per test via `internal/platform/dbtest`); never a mock of the database for RLS, transactions, events or jobs.
- **Every new endpoint:** an isolation test (restaurant A cannot see or change restaurant B; unknown tenant → 404) and a permission test per role that must be refused (Staff, Photographer, Support; doc 04 §6).
- **Responses:** handler tests validate responses against `services/api/openapi/openapi.yaml`.
- **Front end:** Vitest + Testing Library; query by role and label, not by test IDs or CSS classes. Check English, Kannada, Hindi and Tamil string completeness for every new text a user sees.
- **Playwright:** critical journeys of doc 06 §3 at mobile viewports, with `@axe-core/playwright`. Journey helpers assert the dashboard shell (navigation, account link), not a page title, so a changed landing page does not break every journey. Every emailed link is opened signed out.
- Test helpers never turn certificate verification off; they trust the local CA.
- Tests are independent of order and of each other; no sleeps, use the clock or poll with a deadline.
- A flaky test is investigated as a defect before it is called flaky.
- Never skip, delete or weaken a test to make CI pass.
