# 13 — Development Workflow and Tooling

The rules in use for building Menuly with Claude. Hard rules, commands, reports and the Definition of Done are in [`CLAUDE.md`](../CLAUDE.md); decisions in the [register](07-decision-register.md); status and task names in [`STATUS.md`](STATUS.md). The tool choices are **[R]** recommendations the founder adopted.

## 1. Principles

1. Deterministic checks decide; AI review advises.
2. One workflow framework (Superpowers). Project knowledge lives in the repository, not in a second framework or a memory service.
3. The repository is the memory: only committed and pushed work survives a cloud session.
4. The reviewer is never the author: reviews run from a cleared context or in a subagent.
5. Least privilege: no AWS credentials, no apply, no deploy, no merge (D-97).
6. Every tool earns its place, and effort matches risk.

## 2. Tools

### 2.1 Workflow

Superpowers, with the Menuly settings in `CLAUDE.md`. Its telemetry is off.

### 2.2 Security

| Tool | Use |
|---|---|
| security-guidance (account plugin) | Watches every edit and commit |
| `security-reviewer` subagent | Review and close, every task |
| claude-security | "Scan changes" in Review and close of Login and roles, Approvals, Photos, Publishing, and Public menu and QR; "scan codebase" in Testing and rehearsal and monthly after launch. It asks to confirm time and cost first |
| `/security-review` | Small changes only |
| CodeQL, gitleaks, zizmor, `pnpm audit`, govulncheck, Checkov, golangci-lint with gosec | CI |
| Dependabot (3-day cooldown), pnpm release age and install-script allowlist, actions pinned to commit SHAs | Supply chain (D-76) |

### 2.3 Review

- `/code-review`: `high` for Login and roles, Approvals, Photos, Publishing, and Public menu and QR; `medium` for the other tasks; `low` for small changes.
- `/simplify` after each group of build tasks.
- `/run` drives the real app. `spec-reviewer` compares the change with the documents. knip finds unused TypeScript.
- Performance is measured before and after a change, never assumed (`.claude/rules/backend.md`, `frontend.md`).

### 2.4 Code intelligence

The gopls-lsp and typescript-lsp plugins. Library documentation is read locally for the pinned version.

### 2.5 Frontend

- **Templates (D-37):** the founder's screenshots are the specification; then Playwright screenshot tests lock each one.
- **Dashboards:** the frontend-design skill may set the direction, never for a public menu template.
- **Chrome DevTools MCP** (`scripts/chrome-devtools-mcp.sh`) for debugging and traces, version pinned, usage statistics off.
- **Impeccable** starts with Branding and menu designs. Remind the founder then: its skills come from `impeccable.style`, which the environment does not allow yet. Claude reads them before installing at project scope, with telemetry off.

### 2.6 Infrastructure

`make infra-check` and Checkov on every change; the `security-reviewer` covers doc 10.

### 2.7 When each test tool joins

| Task | Tool |
|---|---|
| In use | Go fuzz targets for parsers and validators; OpenAPI response checks in handler tests; Playwright journeys with axe (`make e2e`, `browser.yml`; Chromium, Firefox, WebKit, desktop and 360 px); the permission-matrix completeness test |
| Photos | Upload fuzz corpus |
| Branding and menu designs | Screenshot tests per template and language |
| Public menu and QR | Lighthouse CI for the 150-item and 300-item menus |
| Testing and rehearsal | k6 (D-83), full claude-security scan |

## 3. Setup

### 3.1 Repository files

`CLAUDE.md` (under 150 lines), topic rules in `.claude/rules/` (about 60 lines each, loaded by path), `REVIEW.md`, two read-only reviewers in `.claude/agents/` (no Bash, started without a model), the skills `/start` and `/handoff`, which only the founder starts.

### 3.6 Hooks and permissions (`.claude/settings.json`)

- **SessionStart:** branch, last commit, uncommitted files, pointer to `STATUS.md`.
- **Command guard:** blocks infrastructure and AWS commands, starting *Release* or *Deploy*, force pushes, discarding work and mass deletion, also behind `scripts/quiet.sh`; scans for secrets before every commit.
- **Stop:** formatting and secrets of the changed files; blocks once.
- Deny rules cover secret files, infrastructure changes, force pushes and merges; ask rules cover workflows, `infra/` and `.claude/`. All are guardrails: the real controls are that no secrets or AWS credentials exist here and that the founder approves every merge and deploy.

### 3.7 Cloud environment `menuly`

The setup script installs Node 24, OpenTofu, ShellCheck, gopls, typescript-language-server, Caddy, zizmor and Checkov, pinned. The founder approves each change to it. A new session first checks that it ran (Node 24 and `tofu` on the path).

The container has no Docker daemon, so database tests use its own PostgreSQL 16: `pg_ctlcluster 16 main start`, create a throwaway superuser, set `MENULY_TEST_DATABASE_URL`. A restarted container stops the cluster and drops the `*.menuly.localhost` lines from `/etc/hosts`. For the journeys, see the README, with `E2E_BROWSERS=chromium` and `PLAYWRIGHT_CHROMIUM_EXECUTABLE=/opt/pw-browsers/chromium`.

### 3.8 Account plugins

superpowers, security-guidance, claude-security, gopls-lsp, typescript-lsp, frontend-design.

### 3.9 GitHub settings (the founder)

The repository is public (D-97). CodeQL, secret scanning with push protection, Dependabot alerts and private vulnerability reporting are on. Actions must be pinned to a full commit SHA. The ruleset `main` requires a pull request, the four CI checks of D-97, `zizmor`, `pnpm audit` and `Checkov`, and refuses force pushes and deletion.

### 3.10 CI workflows

`ci.yml` (fast checks), `security.yml` (also weekly) and `browser.yml` run on every pull request and on `main`, not on other branches. No path filters: a skipped required check blocks the merge. Tools have pinned versions.

## 4. Phases of a task

One cloud session per task, started from `main` after the previous task is merged. Each phase starts with `/start <task name>` and ends with `/handoff`, a push and `/clear`.

| Phase | What happens | Ends with |
|---|---|---|
| **Plan** | Read the task's row in doc 06 and what it cites. Ask the founder only what the documents do not answer. Write `docs/plans/<task-name>.md`; `spec-reviewer` checks it. For screens, list what each must know against the endpoints, and the journeys a changed landing page breaks | The founder approves the plan |
| **Build** | Build tasks in order, test first, quick checks, commit and push after each | One full check |
| **Review and close** | `/code-review`, `security-reviewer`, `spec-reviewer`, `/run`, then claude-security where §2.2 lists it. Fix each accepted finding, with a test where behaviour changes; answer each rejected one in the plan file. One full check. Update `STATUS.md` and the documents, delete the plan file, and open the pull request when the founder asks | CI green; the founder merges |

**Small changes** (typo, documentation fix, one-line fix, version bump): no plan; a failing test first where behaviour changes, quick checks and one light review.

**Background jobs** are safe to run twice and at the same time, with a test that shows it.

## 5. Checks

What runs when, and when a task is done: `CLAUDE.md`, "Verification levels and Definition of Done".

## 6. Sessions

- `/clear` between phases, when the context is more than about half full, or after an automatic compaction (finish the build task first). Run `/handoff` before it.
- After a wrong path: record what failed in the plan file, `/clear`, `/start <task name>`.
- An idle session may lose its machine: open it again and run `/start <task name>`; pushed work is safe.

### 6.6 Model and effort

| Task | Plan | Build | Review and close |
|---|---|---|---|
| Login and roles, Approvals, Photos, Publishing | Opus, high | Opus, medium, with Sonnet implementer subagents | Opus, high |
| Public menu and QR | Opus, high | Sonnet | Opus, high |
| Every other task | Opus, medium | Sonnet | Opus, medium |

- Opus is Opus 5.6 and Sonnet is Sonnet 5.6. Never Haiku for a build task.
- Each build task names its effort in the plan: `high` for tenant isolation, permissions, sessions, database rules, concurrency, money or a new pattern; `medium` for an existing pattern.
- The founder types `/model` and `/effort`; `/start` says so when they are wrong.
- A message flagged as cybersecurity content can switch the session to another model; type `/model opus` to return.
- Fable or a higher effort only for one specific hard problem.

## 7. Where knowledge lives

| Knowledge | Place |
|---|---|
| Rules and commands | `CLAUDE.md`, `.claude/rules/`, `REVIEW.md` |
| Decisions | The register |
| Behaviour, architecture, data, operations | Docs 02–05 and 08–12, changed in the same commit as the code |
| Known limits and work for later tasks | Doc 06 |
| Status, open questions, task names | `STATUS.md` |
| The open task | `docs/plans/<task-name>.md`: "Now" at the top, "Evidence" at the end; deleted when the task is finished |
| Bugs, incidents, pilot feedback | GitHub Issues (D-68) |

## 8. Quality ratchet

A finding that appears twice becomes a test, a lint rule, a hook or a line in the rules or `REVIEW.md`. The founder approves rule changes.

Plan checks: no build task consumes something a later one produces without naming a stand-in; each figure has one unit; a task that changes database tests shows with `go test -v` that they ran.

**Proposed, waiting for the founder:**

1. `REVIEW.md`: a trigger that checks another row at commit locks it `FOR SHARE`, proved by a concurrency test.
2. `REVIEW.md`: a screen showing a record others can change takes its version from its latest read, and its 409 test uses a conflict the server can really produce.
3. Journeys: every emailed link is opened signed out.
4. Plans: every state transition in the routes table has a screen that triggers it.
5. Frontend rule: state that follows a prop changes during render, and a secret leaves the address in a layout effect, never in `useEffect`.
6. Testing rule: a flaky test is investigated as a defect before it is called flaky.
7. ESLint: catch `//` comments shown as text between JSX elements.

## 9. Supply chain for AI tools

Official marketplace first. Read every skill, hook, script and MCP configuration before installing it; pin versions; telemetry off. Copy reviewed third-party files into the repository. No AI agent with secrets runs on pull requests from forks.

## 10. Maintenance after launch

- **Weekly:** review Dependabot pull requests and security alerts.
- **Monthly:** claude-security codebase scan; remove stale rules and unused code; check plugin versions.
- **Each bug:** a GitHub Issue and a failing regression test, then the fix.
- **Quarterly:** remove tools that are no longer used.
