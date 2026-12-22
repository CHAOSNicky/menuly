# Status

The only place that records status; every other file links here. Decisions and gate results are in the [decision register](07-decision-register.md), tasks in the [roadmap](06-implementation-plan.md).

## Finished (code merged to `main`)

- Documents
- Accounts and domain, completed on 2026-12-20
- Project setup
- Server setup, provisioned on 2026-12-14; the cost check (V1) passed the same day
- Core platform
- Login and roles
- Restaurants and teams
- Menu editing
- Approvals
- Menu translations (Kannada, Hindi and Tamil), merged on 2026-12-22 (pull request 29)

## Current task

None.

**Next:** Phase 2 plan. Then Roles change (open questions 1 to 4), Four languages (both dashboards and all emails in English, Kannada, Hindi and Tamil) and Photos. Each needs the founder's go-ahead.

**Not started:** Phase 2 plan, Roles change, Four languages, Photos, Branding and menu designs, Publishing, Public menu and QR, Monitoring, Testing and rehearsal, Launch checks; the gates V2–V7 and G1–G8.

## Production

- Release `45d576d` (menu translations included), deployed on 2026-12-22.
- The server is stopped until it is needed. The founder starts it before each deploy or test. It runs all the time once restaurants are onboarded.
- No restaurant uses it yet, and no Savings Plan is bought.
- Two Platform Owners are enrolled.

## Founder still has to do

- Supply screenshots of the two pre-pilot menu designs before Branding and menu designs starts.
- Arrange native speakers to check the Kannada, Hindi and Tamil text of the dashboards and emails before launch (D-104).

## Open questions

1. **Who edits the subscription price?** D-93 lets a Menuly Admin edit it. Doc 04 §6.1 and `services/api/internal/authz/roles.go` give plans to the Platform Owner only, and FR-14.5 manages plans by migrations and CLI.
2. **"Still correct" button:** should the Owner or a Manager have it in a language the restaurant approves (D-111)? Closes with the Roles change.
3. **Earlier editors of a translation:** should they carry over when someone saves over an approved translation? Closes with the Roles change.
4. **Review requests per language:** one open at a time, or several (D-113)? Closes with the Roles change.
5. **Seven proposed working rules** from Approvals: accept or reject them ([doc 13 §8](13-development-workflow-and-tooling.md#8-quality-ratchet)).

## Task names

Code comments, migrations, old commits and some documents use the short codes. A task's plan, while it is open, is `docs/plans/<plan file>`.

| Code | Name | Plan file |
|---|---|---|
| T0 | Documents | `documents.md` |
| T1 | Accounts and domain | `accounts-and-domain.md` |
| T2 | Project setup | `project-setup.md` |
| T3 | Server setup | `server-setup.md` |
| T4 | Core platform | `core-platform.md` |
| T5 | Login and roles | `login-and-roles.md` |
| T6 | Restaurants and teams | `restaurants-and-teams.md` |
| T7 | Menu editing | `menu-editing.md` |
| T8 | Approvals | `approvals.md` |
| T8a | Menu translations | `menu-translations.md` |
| T9 | Photos | `photos.md` |
| T10 | Branding and menu designs | `branding-and-menu-designs.md` |
| T11 | Publishing | `publishing.md` |
| T12 | Public menu and QR | `public-menu-and-qr.md` |
| T13 | Monitoring | `monitoring.md` |
| T14 | Testing and rehearsal | `testing-and-rehearsal.md` |
| T15 | Launch checks | `launch-checks.md` |
| — | Phase 2 plan (not in the roadmap) | `phase-2-plan.md` |
| — | Roles change (not in the roadmap) | `roles-change.md` |
| — | Four languages | `four-languages.md` |

Phases of a task: Plan, Build, Review and close.
