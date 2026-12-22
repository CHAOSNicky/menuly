# Status

The only place that records status; every other file links here. Decisions and gate results are in the [decision register](07-decision-register.md), steps in the [roadmap](06-implementation-plan.md).

## Finished (code merged to `main`)

- Documentation approval (T0)
- Accounts and foundations outside code (T1), completed on 2026-12-20
- Repository and CI skeleton (T2)
- Infrastructure baseline (T3), provisioned on 2026-12-14; cost check (V1) passed the same day
- Platform core (T4)
- Identity, second factor and permissions (T5)
- Restaurants and dashboard shells (T6)
- Menu catalog and fast updates (T7)
- Governed content and approvals (T8)
- Translations into Kannada, Hindi and Tamil (T8a), merged on 2026-12-22 (pull request 29)

## Current task

Documentation clean-up: one correct version of each fact, and this file.

**Next:** remove the finished plans from `docs/plans/`. Then the roles change and media and photography (T9), each with the founder's go-ahead.

**Not started:** media and photography to pilot observability (T9–T13), rehearsal and launch (T14–T15), gates V2–V7 and G1–G8.

## Production

- Release `45d576d` (translations included), deployed on 2026-12-22.
- The server is stopped until it is needed. The founder starts it before each deploy or test. It runs all the time once restaurants are onboarded.
- No restaurant uses it yet, and no Savings Plan is bought.
- Two Platform Owners are enrolled.

## Founder still has to do

- Supply screenshots of the two pre-pilot templates before branding and templates (T10).

## Open questions

1. **Who edits the subscription price?** D-93 lets a Menuly Admin edit it. Doc 04 §6.1 and `services/api/internal/authz/roles.go` give plans to the Platform Owner only, and FR-14.5 manages plans by migrations and CLI.
2. **"Still correct" button:** should the Owner or a Manager have it in a language the restaurant approves (D-111)? Closes with the coming roles change.
3. **Earlier editors of a translation:** should they carry over when someone saves over an approved translation? Closes with the coming roles change.
4. **Review requests per language:** one open at a time, or several (D-113)? Closes with the coming roles change.
