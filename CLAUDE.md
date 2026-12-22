# Menuly

Menuly gives restaurants a hosted digital menu (public menu at `{slug}.menuly.co.in`, a restaurant dashboard and an internal admin dashboard), with approvals before anything is published. Go modular monolith (`services/api`), React + TypeScript apps (`apps/*`), PostgreSQL with row-level security, OpenTofu on AWS `ap-south-1` (`infra/`).

**Authority:** the decision register [`docs/07-decision-register.md`](docs/07-decision-register.md) wins over every other document. The current state and next steps are in [`docs/STATUS.md`](docs/STATUS.md), the only place that records status. Architecture lives in docs 02–05 and 08–12, not here. The workflow is [`docs/13-development-workflow-and-tooling.md`](docs/13-development-workflow-and-tooling.md).

## Hard rules

- The repository is **public**: never commit secrets, private keys, personal contact details, `.env` or `dev/seaweedfs/s3.json`.
- No AWS access, no `tofu apply`, `destroy` or `import`, no deploy. Ask before changing `.github/workflows/release.yml` or `deploy.yml`.
- Commit and push to the session's branch after each task without being asked: only pushed work survives a reclaimed machine. Push only to the branch the cloud session was given, or one the founder names; never to `main`. Never merge. Open a pull request only when the founder asks.
- Never discard, reset or overwrite uncommitted changes. Never skip, delete or weaken a test, or turn off a check, to make CI pass.
- A recommendation is not a decision. Ask before resolving an open item. Never change a Confirmed decision. Never invent a figure the documents leave open (for example the setup and photography prices, D-39).
- Do not start a build step (T4 onward) without the founder's explicit go-ahead.

## Workflow

Superpowers, with these Menuly settings (they override the plugin's defaults):

| Superpowers default                                                      | Menuly                                                                                                                                                                                                                                                                                                                                  |
| ------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Plans in `docs/superpowers/plans/`, designs in `docs/superpowers/specs/` | One plan file per step: `docs/plans/T<n>-<name>.md` (design notes, tasks, progress, handoff). No separate design files. A changed decision goes to the founder, then the register                                                                                                                                                       |
| Brainstorming and a plan before any new work                             | Small changes (typo, doc fix, one-line fix, version bump) skip both: failing test first where behaviour changes, quick checks, one light review (`/code-review low`, or `/security-review` for auth, permissions, input, uploads, workflows or infra)                                                                                   |
| A git worktree per plan                                                  | No worktrees; work on the session's branch                                                                                                                                                                                                                                                                                              |
| Finishing offers merge, pull request or keep                             | Push to the session's branch and stop                                                                                                                                                                                                                                                                                                   |
| Execution style per plan                                                 | `subagent-driven-development` for T5, T8, T9, T11; `executing-plans` for the other steps                                                                                                                                                                                                                                                |
| Least capable model per subagent                                         | Every build task runs on Sonnet 5.6 at the effort its plan task names (`high` or `medium`, doc 13 §6.6): in T5, T8, T9, T11 Claude passes that effort to the Sonnet implementer subagent, never Haiku; in the other steps the founder sets `/effort` before the task. Start `security-reviewer` and `spec-reviewer` **without** a model |

Test first. Evidence before "done": a check that was not run is reported as "not run", never as passed. Phases (plan, build, review, close) start with `/start <step>` and end with `/handoff`, a push and `/clear`. Use `/run` to see a change working in the app (`/verify` is not offered in cloud sessions).

## Commands

| Command                                          | What                                                                                                 |
| ------------------------------------------------ | ---------------------------------------------------------------------------------------------------- |
| `make check`                                     | Everything CI runs without a database: `secrets-scan`, Go lint and tests, `pnpm check`               |
| `make secrets-scan`                              | PEM private keys and gitleaks (history and staged changes)                                           |
| `make go-lint` / `make go-test` / `make go-vuln` | gofmt, vet, golangci-lint / `go test -race` / govulncheck, for `services/api` and `infra/ops`        |
| `make security-check`                            | zizmor, `pnpm audit`, Checkov (as `security.yml`)                                                    |
| `make infra-check`                               | OpenTofu fmt and validate, ShellCheck, user data, SSM document, Caddyfile                            |
| `make dev-init`, `make dev-up`, `make dev-down`  | Local Postgres, SeaweedFS and Mailpit (docker compose)                                               |
| `make migrate`, `make rlscheck`                  | Apply migrations and verify RLS on `DATABASE_URL`                                                    |
| `make e2e`, `make dev-web`                       | Playwright journeys with axe on a throwaway database (needs Mailpit, Caddy, psql); local HTTPS front |
| `pnpm check`                                     | Prettier, ESLint, typecheck, Vitest, knip, OpenAPI lint, error pages, build                          |

## Verification levels and Definition of Done

| When                    | Run                                                                                                                                                                        |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Each task               | Quick checks of the changed code: its tests, format and lint; then commit and push                                                                                         |
| End of the build phase  | `make check` once (it includes `sqlc-check`); for database changes `make migrate` and `make rlscheck` on the local stack; from T5 the Playwright journeys the step touches |
| Before the pull request | `make check`, after the review fixes; then CI green on the pull request                                                                                                    |

**Each task:** failing test written first and now passing; quick checks pass; no new lint suppression without a one-line reason; committed, pushed, plan file updated. CI runs only on pull requests and `main`; when it fails, fix it before the next task.
**Each step:** doc 06's exit check met with evidence in the plan file; migrations, OpenAPI, isolation and permission tests, domain events and documents updated; English and Kannada strings for every new dashboard screen, Kannada written by Claude (D-28, D-104); review phase complete; CI green on the pull request; `docs/STATUS.md` updated.

## Gotchas

- The Go toolchain comes from `services/api/go.mod` (the Makefile sets `GOTOOLCHAIN`). Run Go tools through `make`.
- pnpm installs only versions published at least one day ago (`minimumReleaseAge`) and runs install scripts only for packages in `onlyBuiltDependencies`.
- Every new dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104).
- The command guard (`.claude/hooks/guard.py`) reads the whole command line: a heredoc whose text names a blocked command is blocked too. Write such text with the Edit tool.
- Documents: keep the status labels (**[C]**, **[R]**, Confirmed, Recommendation), describe the current state only, no history wording, no personal details.

## Efficiency

- Replies to the founder are concise: the result, what is left and any question, in a few lines. No long explanations unless asked.

- No subagent unless needed: a review that needs its own context, a side question, or a large independent task.
- Rerun a review only over code changed since the last one.
- Parallel agents only for independent work on different files.
