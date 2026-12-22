# Menuly

Menuly gives restaurants a hosted digital menu (public menu at `{slug}.menuly.co.in`, a restaurant dashboard and an internal admin dashboard), with approvals before anything is published. Go modular monolith (`services/api`), React + TypeScript apps (`apps/*`), PostgreSQL with row-level security, OpenTofu on AWS `ap-south-1` (`infra/`).

**Authority:** the decision register [`docs/07-decision-register.md`](docs/07-decision-register.md) wins over every other document. The current state and next steps are in [`docs/STATUS.md`](docs/STATUS.md), the only place that records status. Architecture lives in docs 02–05 and 08–12, not here. The workflow is [`docs/13-development-workflow-and-tooling.md`](docs/13-development-workflow-and-tooling.md).

## Hard rules

- The repository is **public**: never commit secrets, private keys, personal contact details, `.env` or `dev/seaweedfs/s3.json`.
- No AWS access, no `tofu apply`, `destroy` or `import`, no deploy. Ask before changing `.github/workflows/release.yml` or `deploy.yml`.
- Commit and push to the session's branch after each task without being asked: only pushed work survives a reclaimed machine. Push only to the branch the cloud session was given, or one the founder names; never to `main`. Never merge. Open a pull request only when the founder asks.
- Never discard, reset or overwrite uncommitted changes. Never skip, delete or weaken a test, or turn off a check, to make CI pass.
- A recommendation is not a decision. Ask before resolving an open item. Never change a Confirmed decision. Never invent a figure the documents leave open (for example the setup and photography prices, D-39).
- Do not start a task without the founder's explicit go-ahead.

## Workflow

Superpowers, with these Menuly settings (they override the plugin's defaults):

| Superpowers default                                                      | Menuly                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Plans in `docs/superpowers/plans/`, designs in `docs/superpowers/specs/` | One plan file per task: `docs/plans/<task-name>.md`, with a "Now" block at the top, then design notes and build tasks, and "Evidence" at the end. No separate design files. A changed decision goes to the founder, then the register                                                                                                                         |
| Brainstorming and a plan before any new work                             | Small changes (typo, doc fix, one-line fix, version bump) skip both: failing test first where behaviour changes, quick checks, one light review (`/code-review low`, or `/security-review` for auth, permissions, input, uploads, workflows or infra)                                                                                                         |
| A git worktree per plan                                                  | No worktrees; work on the session's branch                                                                                                                                                                                                                                                                                                                    |
| Finishing offers merge, pull request or keep                             | Push to the session's branch and stop                                                                                                                                                                                                                                                                                                                         |
| Execution style per plan                                                 | `subagent-driven-development` for Login and roles, Approvals, Photos and Publishing; `executing-plans` for the other tasks                                                                                                                                                                                                                                    |
| Least capable model per subagent                                         | Every build task runs on Sonnet 5.6 at the effort its plan names (`high` or `medium`, doc 13 §6.6). For Login and roles, Approvals, Photos and Publishing, Claude passes that effort to the Sonnet implementer subagent, never Haiku; for the other tasks the founder sets `/effort` first. Start `security-reviewer` and `spec-reviewer` **without** a model |

Test first. Evidence before "done": a check that was not run is reported as "not run", never as passed. A task has three phases: Plan, Build, Review and close. Each starts with `/start <task name>` and ends with `/handoff`, a push and `/clear`. Task names and their old short codes: the end of [`docs/STATUS.md`](docs/STATUS.md). Use `/run` to see a change working in the app (`/verify` is not offered in cloud sessions).

## Commands

| Command                                          | What                                                                                          |
| ------------------------------------------------ | --------------------------------------------------------------------------------------------- |
| `scripts/quiet.sh make check`                    | Everything CI runs without a database: `secrets-scan`, Go lint and tests, `pnpm check`        |
| `make secrets-scan`                              | PEM private keys and gitleaks (history and staged changes)                                    |
| `make go-lint` / `make go-test` / `make go-vuln` | gofmt, vet, golangci-lint / `go test -race` / govulncheck, for `services/api` and `infra/ops` |
| `scripts/quiet.sh make security-check`           | zizmor, `pnpm audit`, Checkov (as `security.yml`)                                             |
| `make infra-check`                               | OpenTofu fmt and validate, ShellCheck, user data, SSM document, Caddyfile                     |
| `make dev-init`, `make dev-up`, `make dev-down`  | Local Postgres, SeaweedFS and Mailpit (docker compose)                                        |
| `make migrate`, `make rlscheck`                  | Apply migrations and verify RLS on `DATABASE_URL`                                             |
| `scripts/quiet.sh make e2e`                      | Playwright journeys with axe on a throwaway database (needs Mailpit, Caddy, psql)             |
| `make dev-web`                                   | Local HTTPS front for working by hand                                                         |
| `scripts/quiet.sh pnpm check`                    | Prettier, ESLint, typecheck, Vitest, knip, OpenAPI lint, error pages, build                   |

## Verification levels and Definition of Done

| When                                      | Run                                                                                                                                                                |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Each build task                           | Quick checks of the changed code: its tests, format and lint; then commit and push                                                                                 |
| End of the build phase                    | `make check` once (it includes `sqlc-check`); for database changes `make migrate` and `make rlscheck` on the local stack; the Playwright journeys the task touches |
| Review and close, before the pull request | `make check`, after the review fixes; then CI green on the pull request                                                                                            |

**Each build task:** failing test written first and now passing; quick checks pass; no new lint suppression without a one-line reason; committed, pushed, plan file updated. CI runs only on pull requests and `main`; when it fails, fix it before the next task.
**Each task of the roadmap:** doc 06's exit check met with evidence in the plan file; migrations, OpenAPI, isolation and permission tests, domain events and documents updated; English, Kannada, Hindi and Tamil text for everything new a user sees, emails included, written by Claude (D-28, D-103, D-104); Review and close complete; CI green on the pull request; `docs/STATUS.md` updated.

## Gotchas

- The Go toolchain comes from `services/api/go.mod` (the Makefile sets `GOTOOLCHAIN`). Run Go tools through `make`.
- pnpm installs only versions published at least one day ago (`minimumReleaseAge`) and runs install scripts only for packages in `onlyBuiltDependencies`.
- Every new text a user sees, emails included, exists in English, Kannada, Hindi and Tamil (D-28, D-103). Claude writes all four; a native speaker checks them before launch (D-104). Existing screens and emails change in the task Four languages.
- The command guard (`.claude/hooks/guard.py`) reads the whole command line: a heredoc whose text names a blocked command is blocked too. Write such text with the Edit tool.
- Documents: keep the status labels (**[C]**, **[R]**, Confirmed, Recommendation), describe the current state only, no history wording, no personal details.

## Reports to the founder

End every task, phase, /start and /handoff with exactly these five lines, in plain words, and nothing after them:
Done: what works now, as a user would see it.
Try it: where to open it and what to press, or "nothing to try yet".
Needs you: one decision or action, or "nothing".
Next: the next task by its plain name, and the exact command to type.
Checks: passed, failed or not run. If failed, one line on what broke.

- Never write a bare code to the founder (a task, phase, gate, requirement or decision number). Put the meaning first: "one small server (D-95)".
- Never paste command output, file lists, test names, commit hashes or review findings into a reply. They go in the plan file or the pull request.
- Do not announce skills, tools or steps, and do not repeat what was already said.
- Ask one question at a time, with the options and your recommendation.

## Read and print less

- Run long commands as scripts/quiet.sh <command>.
- Read one section, not a whole document: find the heading, then read that range.
- Open a finished task's plan only from git history, and only when a question needs it.
- Update the plan file in the same commit as the code. No commits that only record a commit hash or progress.
- No subagent unless a review needs its own context or the work is large and independent. Rerun a review only over code changed since the last one.
