# 13 — Development Workflow and Tooling

**Last updated:** 2026-12-14. Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Status:** **Recommendation** (a proposal, never a decision). It prepares the open item "T4 authorization" (register §2.4): before T4 the founder sets up the development tooling. The founder chooses what to adopt. §3 is set up (doc 00 §0); the rest of this document stays a recommendation.
**Purpose:** how Claude builds T4–T15 and maintains Menuly afterwards with the fewest tools that still stop security issues, bugs and performance regressions early, keep the code simple and readable, and carry context from one session to the next without loss.
**Basis:** tools, versions and documentation checked on 2026-12-13 against Claude Code 2.1.346; star counts and last-push dates from the GitHub API on that day. Sources in §12.

---

## 0. Summary

**Principles (§1):** deterministic checks decide and AI review advises; one workflow framework; the repository is the memory; each phase starts from a clean context, one cloud session per step; the reviewer is never the author; least privilege for every agent; every tool earns its place; effort matches risk.

| Layer | Recommendation | Where it lives |
|---|---|---|
| Workflow | **Superpowers**: design → plan → test-first build with a review of each task → verification | claude.ai account plugin (official marketplace) |
| Project rules and memory | `CLAUDE.md`, six topic rules in `.claude/rules/`, `REVIEW.md`, one plan file per step in `docs/plans/`, the skills `/start` and `/handoff`, two read-only reviewer subagents, three hooks, permission deny and ask rules | Repository |
| Security while coding | **security-guidance** (Anthropic) | Account plugin |
| Deep security review | The `security-reviewer` subagent in every step; **claude-security** (Anthropic) scans at the security milestones; built-in `/security-review` for small changes | Repository; account plugin; built in |
| Review and simplicity | Built-in `/code-review`, `/simplify` and `/run` (or `/verify` locally); knip for unused TypeScript | Built in; CI |
| Code intelligence | **gopls-lsp** and **typescript-lsp** (Anthropic) | Account plugins; language servers from the setup script |
| Frontend design and UI quality | **Impeccable** for design quality; Anthropic's **frontend-design** skill for the dashboards' visual direction; **Chrome DevTools MCP** for live debugging and speed checks; Playwright (D-77) for repeatable tests in CI | Repository; CI |
| Infrastructure | No permanent plugin: an infrastructure section in the security reviewer, `make infra-check`, and Checkov before the first `tofu apply` and on every pull request | Repository; CI |
| Deterministic gates | Existing CI plus CodeQL, gitleaks, knip, zizmor, `pnpm audit` and Checkov now; OpenAPI response checks and a permission-matrix completeness test as the endpoints appear; Playwright with axe, Lighthouse CI and k6 at the steps that need them (§2.7) | CI and GitHub settings |
| Sessions | One cloud session per step; each phase (plan, build, review) begins with `/start` and ends with `/handoff`, a push and `/clear` | §6 |
| Small changes | A short path: no design questions and no plan file; test first where behaviour changes, the end-of-task checks, one light review | §4 |

**Left out on purpose** (each would duplicate something above or add risk):

| Candidate | Reason |
|---|---|
| A second workflow framework (addyosmani/agent-skills, mattpocock/skills) | Frameworks that route work through their own skills conflict when stacked. addyosmani/agent-skills is the alternative to Superpowers (§2.1), not an addition |
| Spec systems (GitHub Spec Kit, OpenSpec, BMAD Method) | Docs 02–05 and the register already are the specification; a second document system would drift from them |
| Get Shit Done (GSD) | Archived (last push 2026-05-31) |
| claude-mem and other memory services | A background service and database outside the repository. Project memory belongs in reviewed, committed files that cloud sessions can read |
| Large subagent collections (VoltAgent, wshobson/agents) | Generic agents add noise; two project-specific reviewers cover Menuly's risks |
| Serena, Context7 | The LSP plugins cover code navigation. Library documentation is read locally for the exact pinned version (`go doc`, type definitions in `node_modules`) |
| UI/UX Pro Max | A broad style database; Menuly's templates come from the founder's designs (D-37), and Impeccable covers critique and audit |
| samber/cc-skills-golang | More than 30 interlinked Go skills, including library-specific ones; its README warns that a subset gives an inconsistent view. Menuly's Go conventions belong in `.claude/rules/backend.md` |
| anthropics/claude-code-security-review (GitHub Action) | Last updated 2026-02-11; research in 2026 showed prompt injection through pull-request text in AI review workflows. `/security-review` and claude-security run in the session instead |
| Review plugins (code-review, pr-review-toolkit, code-simplifier) | The built-in `/code-review` and `/simplify` cover them |
| AWS Pricing MCP server, aws-core plugin | The pricing server needs AWS credentials with `pricing:*` permissions, and sessions never hold AWS credentials (V1 uses the AWS Pricing Calculator). aws-core gives general AWS guidance; D-95's design and checks are already in doc 10 and `infra/` |
| osv-scanner, OpenSSF Scorecard, Trivy, harden-runner | `pnpm audit` covers the npm dependencies and govulncheck the Go modules, with Dependabot alerts for both; OSV-Scanner stays optional; Scorecard is an optional health check later; Checkov is the single IaC scanner (§2.6); harden-runner is worth reconsidering only if the *Release* or *Deploy* workflows ever hold long-lived secrets (they use short-lived OIDC credentials) |

## 1. Principles

1. **Deterministic checks decide; AI review advises.** A task or step is done only when its tests and checks pass and the evidence is recorded (doc 00 §1 item 10). An AI reviewer finds problems; it never passes a gate.
2. **One workflow framework.** Project-specific knowledge lives in repository files, not in a second framework.
3. **The repository is the memory.** A cloud session's machine can be reclaimed when the session sits idle, `/clear` empties Claude's context, and auto memory stays on the machine that wrote it; it is not shared with cloud environments. Whatever a later session needs is committed and pushed: rules in `CLAUDE.md`, decisions in the register, state in doc 00 §0, step progress in the plan file.
4. **Each phase starts from a clean context.** A step gets one cloud session; its plan, build and review phases each start after `/clear`, joined by a written handoff (§6).
5. **The reviewer is never the author.** Reviews run from a cleared context or in a subagent with its own context, before the founder reviews the pull request.
6. **Least privilege.** Sessions hold no AWS credentials, never apply infrastructure or deploy, never merge, and open a pull request only when the founder asks (D-97).
7. **Every tool earns its place.** Each tool below names the defects it catches. Third-party skills, hooks and MCP servers are read before they run and pinned (§9).
8. **Effort matches risk.** Small changes take a short path (§4); the costly reviews and scans run at the risky steps (§2.2); tests run at the level the moment needs (§5); agents run only where they pay (§6.8).

## 2. Recommended tools

### 2.1 Workflow: Superpowers

Superpowers (obra/superpowers, MIT, v7.1.0 of 2026-12-11) is a development method made of skills that start on their own:

1. **brainstorming** draws out intent through questions and plays it back for correction.
2. **writing-plans** splits the approved design into small tasks, each with exact file paths and verification steps.
3. **subagent-driven-development** gives each task to a fresh subagent and reviews it for plan compliance and code quality; **executing-plans** runs the tasks in the current session with one review at the end, which costs less.
4. **test-driven-development** enforces red-green-refactor and deletes code written before its test.
5. **requesting-code-review**, **verification-before-completion** and **finishing-a-development-branch** close the work; **systematic-debugging** handles bugs.

Why it fits Menuly: the design documents already are the specification, so the method only adds a plan per step; test-first work and "evidence before done" match doc 00 §1 item 10; and it is in Anthropic's official marketplace, which pins it to a specific commit. Plugins from there can be added to the claude.ai account, so it also works in cloud sessions; a third-party marketplace declared in the repository is not added in cloud sessions.

Menuly settings, written in `CLAUDE.md` (its skills follow the user's stated preferences for these):

| Superpowers default | Menuly setting |
|---|---|
| Plans in `docs/superpowers/plans/`, designs in `docs/superpowers/specs/` | One plan file per step, `docs/plans/T<n>-<name>.md`, holding the step's design notes, tasks, progress and handoff; no separate design files. A change to a decision goes to the founder and then the register |
| Brainstorming and a plan before any new work | Small changes (§4) skip both |
| A git worktree per plan | No worktrees; work on the branch the cloud session was given |
| Finishing offers merge, pull request or keep | Push to the session's branch and stop; never merge; open a pull request only when the founder asks |
| Execution style chosen per plan | `subagent-driven-development` for T5, T8, T9 and T11 (security and data-integrity critical); `executing-plans` for the other steps |
| Model selection: the least capable model that fits each task, always passed explicitly | In T5, T8, T9 and T11, implementer subagents use Sonnet 5.5 at the effort the plan task names, never Haiku; `security-reviewer` and `spec-reviewer` are started without a model, so they run on the session's model (§6.6) |
| Telemetry (a logo fetched by an optional feature) | Off: `SUPERPOWERS_DISABLE_TELEMETRY=1` |

**Alternative:** addyosmani/agent-skills (MIT) gives explicit commands with checkpoints (`/spec`, `/plan`, `/build`, `/review`, `/ship`) and built-in security, performance and accessibility skills. It is not in the official marketplace, so cloud sessions would need its files copied into the repository. Install one framework, not both.

### 2.2 Security

| Tool | What it catches | When |
|---|---|---|
| **security-guidance** (Anthropic, v2.0.25) | Warnings on edits for about 37 dangerous patterns (for example raw `innerHTML`, hard-coded secrets, disabled TLS checks); a model review of the diff when Claude finishes a turn; an agentic review on `git commit` that follows data across files (IDOR, authorization bypass, SSRF); live keys in committed lines | Always on. Needs Python 3.8+. The model reviews run on the founder's Claude sign-in and count towards usage |
| `security-reviewer` subagent (§3.4) | Menuly's own risks: tenant isolation, capabilities, cookies and CSRF, uploads, infrastructure | Review phase of every step |
| **claude-security** (Anthropic) | An agent team maps the code, hunts vulnerabilities, verifies each finding independently and can propose patch files | "Scan changes" at the end of T5, T8, T9, T11 and T12; "scan codebase" in T14 and monthly after launch. Each scan asks to confirm its time and token cost first |
| `/security-review` (built in) | Security review of the branch's pending changes | Small changes (§4) only; a step's review phase uses the subagent instead |
| CodeQL default setup (GitHub) | Known vulnerability patterns in Go and TypeScript | Every push and pull request; free for public repositories |
| gitleaks, added to `make secrets-scan` | Secrets of any kind, beyond the PEM private keys the current check finds | Before each commit (hook, §3.6) and in CI |
| zizmor | Unsafe GitHub Actions workflows: template injection, broad permissions, persisted credentials, unpinned actions | `security.yml` (§3.10): every pull request and weekly |
| `pnpm audit` (part of pnpm; no new tool) | Known vulnerabilities in the npm dependencies of `pnpm-lock.yaml`. Go modules stay with govulncheck, which also checks whether the vulnerable code is reachable | `security.yml`: every pull request, so every lockfile change, and weekly |
| Kept as they are | golangci-lint with gosec, govulncheck, Dependabot with a 3-day cooldown, pnpm's one-day release age and install-script allowlist, actions pinned to commit SHAs | CI |

Each security tool has one job, so the reviews do not overlap: security-guidance watches every edit and commit; the `security-reviewer` subagent reviews each step for Menuly's own risks; claude-security scans the risky steps in depth; `/security-review` covers small changes; the deterministic scanners run in CI.

### 2.3 Review and simplicity

| Tool | Use |
|---|---|
| `/code-review <level>` (built in) | Correctness bugs and broken `CLAUDE.md` rules in the diff; reads `REVIEW.md` (§3.3); `--fix` applies the findings. Level `high` for T5, T8, T9, T11 and T12, `medium` for the other steps |
| `/simplify` (built in) | Reuse, simpler code and efficiency in the changed code, applied directly; it does not hunt bugs. Run after each task group: it is the main guard against over-built code |
| `/run` and `/verify` (built in) | Build and run the app to confirm that a change does what it should, beyond tests and type checks. Cloud sessions offer `/run` (launches and drives the app), not `/verify`, so the review phase uses `/run` and no `verify` recipe is saved; local sessions may use either. `/verify` can save its build-and-run recipe as `.claude/skills/verify/SKILL.md`. A project skill named `verify` or `simplify` that Claude may invoke makes Claude Code run it right before every commit except documentation and test changes (bundled and plugin skills do not count), so `/verify` would run after every task instead of once per step. A recipe saved locally therefore carries `disable-model-invocation: true`, and the founder types `/verify`, so it stays once per step |
| `spec-reviewer` subagent (§3.4) | The change against the design documents and the register |
| knip | Unused TypeScript files, exports and dependencies (golangci-lint's `unused` covers Go) |

**Performance is measured, not assumed** (`.claude/rules/backend.md`, `.claude/rules/frontend.md`): find the bottleneck and a baseline first (`EXPLAIN (ANALYZE, BUFFERS)`, `go test -bench`, `pprof`, the React Profiler, a Chrome DevTools trace), change one thing, measure again, and record problem, change, before and after, and trade-offs in the plan file. k6 stays in the T14 rehearsal (D-95). `REVIEW.md` flags an optimization claim without a measurement.

If the founder's Claude plan includes the managed Code Review app for GitHub (Team and Enterprise plans), it reads the same `REVIEW.md`; it is optional.

### 2.4 Code intelligence

**gopls-lsp** and **typescript-lsp** (Anthropic) give Claude diagnostics after each edit, definitions and references. They need `gopls` and `typescript-language-server` on the path (setup script, §3.7). Library documentation is read locally for the pinned version: `go doc` for Go modules and the type definitions in `node_modules` for TypeScript.

### 2.5 Frontend design and UI quality

Three tools, three jobs: Impeccable judges design quality, Chrome DevTools MCP debugs and measures the running page, and Playwright (D-77) turns what must keep working into repeatable tests in CI.

- **Impeccable** (pbakaus/impeccable, Apache-2.0): `init` writes `PRODUCT.md` (kept short, pointing to doc 02), `document` writes `DESIGN.md` with the design tokens, `critique` scores usability, `audit` checks accessibility, performance, theming and responsiveness, `harden` covers errors, internationalisation and text overflow (Kannada, Hindi and Tamil strings run longer than English), `adapt` covers screen sizes and `polish` is the final pass. It also has a deterministic detector (63 rules, SARIF output) and an edit hook that runs the detector on changed UI files. It is installed at project scope so cloud sessions get it; the hook is reviewed before use, and telemetry is off (`"telemetry": false` in `.impeccable/config.json`).
- **Template fidelity (D-37, T10):** the founder's screenshots are the specification. Build, take a screenshot at the reference mobile viewport, compare it with the founder's screenshot, fix, repeat; then lock each template and language with Playwright screenshot tests (`toHaveScreenshot`).
- **Chrome DevTools MCP** (Google, in the official marketplace): screenshots, console messages with source-mapped stack traces, network requests, performance traces, Lighthouse audits and emulation of CPU throttling and slow 4G, which matches the QR-4 reference profile. Declared in `.mcp.json`, which starts `scripts/chrome-devtools-mcp.sh`. The script pins the version, passes the flags `--no-usage-statistics` and `--no-performance-crux`. In cloud sessions it passes the path of the pre-installed Chromium, which is not on the path there; elsewhere it uses the local Chrome.
- **frontend-design** (Anthropic, official marketplace): sets the visual direction of the restaurant and admin dashboards (typography, palette, spacing, components) and steers away from a generic look. Never used for a public menu template, which follows the founder's screenshot (D-37). The dashboard rules are in `.claude/rules/frontend.md`: one set of design tokens (Impeccable's `DESIGN.md` from T10), loading, empty and error states, purposeful motion that respects `prefers-reduced-motion`, and no page transitions or scroll animations in the public menu (QR-4).
- **A UI task is done when it is seen:** the rendered page is checked at 360 px, tablet and desktop widths, in English and Kannada, before the task closes.
- The decided gates stay the authority: axe (QR-5), Lighthouse CI budgets (QR-4) and Playwright critical journeys (D-77).

### 2.6 Infrastructure (OpenTofu and AWS)

The infrastructure code exists (T3) and will change rarely, so no infrastructure plugin is installed permanently:

- The `security-reviewer` subagent has an infrastructure section drawn from doc 10: IMDSv2 with hop limit 1, least-privilege IAM, GitHub OIDC trust bound to this repository and the `production` environment, S3 public-access block and encryption, inbound ports 80 and 443 only, actions pinned to commit SHAs.
- `make infra-check` (exists) runs the OpenTofu format and validate checks, ShellCheck and the user-data, SSM-document and Caddyfile checks.
- Checkov scans `infra/` before the first `tofu apply`: in CI (`security.yml`, §3.10). It reads only the code and needs no AWS access. After that it runs on every pull request, so every infrastructure change is scanned. A finding is fixed, or skipped with its reason written next to the skip in the code.
- Optional, for a session that changes the infrastructure substantially: antonbabenko/terraform-skill (Apache-2.0, supports OpenTofu 1.6+), copied into the repository after review if it is used in cloud sessions.

### 2.7 Testing: when each decided tool is wired

The testing strategy is doc 06 §3 (D-77, QR-4, QR-5). This table only says when each tool joins CI.

| Step | Wired then |
|---|---|
| Tooling session | gitleaks, knip, zizmor, `pnpm audit`, Checkov; CodeQL default setup (the founder) |
| T4 | Go fuzz targets for each new parser or validator as it appears. From the first endpoint, the handler tests validate every API response against `services/api/openapi/openapi.yaml`, so code and contract cannot drift; the check is dropped only if T4 generates the handler interfaces from the contract with `oapi-codegen`, so that the compiler checks the responses. T4's plan records the choice |
| T5 | Playwright 1.66 with `@axe-core/playwright` against the local stack, as built: `make e2e` starts the API, the worker, Mailpit and Caddy (`dev/Caddyfile`, HTTPS on port 8443 for `app.`, `admin.` and `test-a.menuly.localhost`) on a throwaway database seeded by `menuly seed e2e`, and runs `e2e/journeys` in Chromium, Firefox and WebKit at a desktop and a 360 px viewport (`internal-first-login`, `restaurant-invitation`, `restaurant-optional-totp`, `password-reset`, `ui-language`, `cookie-tossing`, `admin-cookie-not-on-app`; every screen passes WCAG 2.1 A and AA). The Caddyfile gives each API request its own client address, so the per-IP request limit of doc 03 §10 does not stop a journey. The check `Browser tests` is the workflow `browser.yml` (§3.10). A completeness test that fails when an API route has neither a row in the permission matrix (doc 04 §6, doc 06 §3) nor a recorded reason for being public or internal, so the isolation and permission suites cover every endpoint (doc 12) |
| T9 | Upload fuzz corpus (Go native fuzzing) for image validation |
| T10 | Playwright screenshot tests per template and language |
| T12 | Lighthouse CI budgets for the 150-item and 300-item test menus (results kept as doc 09 describes) |
| T14 | k6 load and stress tests (D-83), claude-security full scan |

Playwright's test agents (planner, generator and healer; Playwright 1.56 or later, `npx playwright init-agents --loop=claude`) can draft journeys. They are optional and use a lot of the plan's usage.

## 3. Repository and account setup (the tooling session before T4)

Everything below is short, written in one tooling session that works in the phases of §11, and reviewed by the founder in a pull request.

### 3.1 `CLAUDE.md` (target under 150 lines; Anthropic's guidance is under 200)

1. What Menuly is, in two lines. Authority: the register wins; the current state is in doc 00 §0.
2. Hard rules:
   - The repository is public: no secrets, private keys, personal contact details, `.env` or `dev/seaweedfs/s3.json`.
   - No AWS access, `tofu apply` or deploy; ask before changing the *Release* or *Deploy* workflows.
   - Commit and push to the session's branch after each task without being asked, because only pushed work survives a reclaimed machine. Push only to the branch the cloud session was given, or one the founder names; never to `main`. Never merge; no pull request unless the founder asks.
   - Never discard, reset or overwrite uncommitted changes. Never skip, delete or weaken a test, or turn off a check, to make CI pass.
   - A recommendation is not a decision; ask before resolving an open item; never change a Confirmed decision; never invent a figure the documents leave open, such as the subscription price (D-93).
3. Workflow: Superpowers with the Menuly settings of §2.1; test first; evidence before "done"; small changes take the short path of §4.
4. Commands: the `make` targets and `pnpm` scripts, and which to run at each verification level (§5).
5. The Definition of Done (§5), short.
6. Gotchas: the Go toolchain comes from `services/api/go.mod`; pnpm's release age and install-script allowlist; every new dashboard string in English and Kannada (Claude writes the Kannada, D-28, D-104); document style (status labels, current state only, no history wording).
7. Sessions: one cloud session per step; `/start <step>` at the start of each phase; `/handoff`, a push and `/clear` at its end (§6).
8. Efficiency: the rules of §6.8.

Architecture descriptions stay in the design documents, not in `CLAUDE.md`.

### 3.2 `.claude/rules/` (loaded only when matching files are read or edited)

One file per topic. Each is about 60 lines at most, holds only Menuly-specific rules, links to the design documents instead of copying them, and leaves out what linters and formatters already enforce. General coding standards are folded into `backend.md` and `frontend.md` rather than kept in a separate file.

| File | Paths | Contents |
|---|---|---|
| `backend.md` | `services/api/**`, `infra/ops/**` | Go: error handling and wrapping, `slog` fields without personal data, context and timeouts, transactions with events, RLS helpers and roles, a capability check on every endpoint. Migrations: goose conventions; RLS enabled, forced and with a policy on every tenant table; indexes for new queries; expand and contract, no destructive change without a plan (D-75) |
| `frontend.md` | `apps/**`, `packages/**` | English and Kannada strings for every dashboard text (D-28), no raw HTML injection, accessibility basics (QR-5), the QR-4 budgets for the public menu, generated API types only, the founder's screenshots as the template specification (D-37) |
| `testing.md` | Test files (`*_test.go`, `*.test.ts`, `*.test.tsx`, Playwright specs) | Test first; table-driven Go tests; the race detector; fuzz targets for parsers and validators; integration tests against the local stack; isolation and permission tests for every new endpoint (doc 06 §3); the verification levels of §5 |
| `security.md` | `services/api/**`, `apps/**`, `packages/**`, `infra/**`, `.github/**` | Tenant isolation; capabilities checked on the server (D-41, D-41a); sessions, cookies, CSRF, CORS and Host rules (doc 03); input and upload validation; no personal data in logs; no secrets anywhere in the repository |
| `infra.md` | `infra/**`, `.github/**` | Never apply; `make infra-check` and Checkov; least privilege; actions pinned to commit SHAs; no secrets in workflows; ask before changing the *Release* or *Deploy* workflows |
| `docs.md` | `docs/**` | Status labels; the register is authoritative; current state only; no personal details |

### 3.3 `REVIEW.md`

Read by `/code-review`, and by the managed Code Review app if it is used. In priority order, reviews flag: tenant isolation and RLS; missing capability checks (D-41, D-41a); session, cookie, CSRF, CORS and Host rules (doc 03); input and upload validation; broken invariants of approvals, revisions and publishing (doc 04); job idempotency and concurrency; query counts and payload sizes against the budgets; missing tests for new behaviour; English and Kannada string completeness. Reviews skip what linters and formatters already enforce. Each finding gives a severity (Critical, High, Medium or Low), the file and line, the impact, the evidence (the code path, or the input that fails) and the fix. A suspicion without evidence is marked "unconfirmed". The subagents of §3.4 report in the same format.

### 3.4 Subagents (`.claude/agents/`)

Two read-only reviewers, run in the review phase with their own context:

| Name | Lens | Tools | Model |
|---|---|---|---|
| `security-reviewer` | The security items of `REVIEW.md` in depth, plus the infrastructure section of §2.6 when `infra/**` or `.github/**` changed | Read, Grep and Glob only | `inherit`; effort high |
| `spec-reviewer` | The change against docs 02–05, 08–10 and the register: behaviour, permissions, data model, events, budgets; reports drift between code and documents | Read, Grep and Glob only | `inherit`; effort high |

Neither reviewer has Bash, so neither can change files or run commands: the main session passes the diff and the list of changed files in the prompt, and passes no model, so that the reviewers run on the session's model (§6.6). Neither uses the `memory` field, which would add write tools. Both report in the format of §3.3. Lessons reach `REVIEW.md` and the rules through `/handoff` (§8).

The `spec-reviewer` checks Menuly's core invariants by name, with their sources:

- Governed changes are published only with Owner or Manager approval, with the exceptions the register lists (D-10, D-11, D-13, D-44, D-51, D-63; doc 04 §7 item 18). An employee who records an external approval is never the approver, and dietary and allergen data are approved in the app by the Owner or a Manager, or on their behalf by a Platform Owner or Menuly Admin with evidence (D-12, D-101).
- Approval never publishes. Only a Platform Owner or Menuly Admin publishes, and only after Owner or Manager approval (D-13).
- Only content in the active baseline reaches the public snapshot and the public endpoints: no draft, no revision awaiting approval or with changes requested, no approved revision outside the baseline, no unapproved or outdated translation (doc 04 §7 items 3 and 16).
- Capabilities are checked on the server, never as role-name comparisons, and RLS isolates the tenants (D-41, D-41a; doc 04 §7 items 12 and 17; doc 03).
- Outage behaviour is as decided: Caddy's static error page when the API does not answer, nothing while the instance is down, and no fallback copy of the public menu (D-85, D-95).

### 3.5 Skills (`.claude/skills/`)

Both start only when the founder types them (`disable-model-invocation: true`):

- **`/start <step>`** reads doc 00 §0, the step's row in doc 06 and, once it exists, the step's plan file (its handoff and next open task) and the last commits. It checks the branch, uncommitted changes and the test state (the CI result of the last push). It replies in at most ten lines: what is done, what is not, any blockers, the next task, the model and effort level the phase needs and the model the session is on, with a warning when they differ (§6.6); then it waits for the founder's go. It never discards, resets, overwrites or commits existing changes: uncommitted work is reported, and the founder decides what happens to it.
- **`/handoff`** rewrites the plan file's "Handoff" section: the goal; the status (done, with commit hashes; the current task and its state); the files changed; the decisions made and the questions for the founder; the commands and tests actually run, with their real results, or "not run"; the review results and open findings; open issues and known limits; traps found; lessons that should become rules or tests; the next action. It updates doc 00 §0 at step boundaries only, then commits and pushes.

The skill is named `/start` because `/resume` is a built-in Claude Code command (alias `/continue`): in a local terminal a project skill with a built-in command's name replaces that command, and cloud sessions do not offer `/resume`.

### 3.6 Hooks and permissions (`.claude/settings.json`)

Three hooks, each fast:

1. **SessionStart** (startup, resume, clear, compact): prints the branch, the last commit, uncommitted files and a pointer to doc 00 §0 and the active plan file. Its output enters Claude's context, so it also restores the essentials after a compaction.
2. **PreToolUse guard on shell commands:** blocks `tofu apply`, `tofu destroy`, `tofu import` and commands that change OpenTofu state; every `aws` command; starting the *Release* or *Deploy* workflows; force pushes; commands that discard uncommitted work (`git reset --hard`, `git clean`, `git checkout -- .`, `git restore .`); mass deletions such as `rm -rf` of a top-level folder. On `git commit` it runs `make -s secrets-scan` (PEM keys, and gitleaks over the history and the staged changes) and `.claude/hooks/scan-worktree.sh` (gitleaks over uncommitted files, because a command such as `git add -A && git commit` stages them after the hook runs), and blocks the commit if either fails, so the founder's standing rule runs automatically.
3. **Stop:** when Claude ends a turn, it checks only the changed files, in seconds: formatting (for Go the formatters golangci-lint is configured with, `gofmt` and `goimports`; Prettier for TypeScript, CSS and JSON) and secrets. It never runs the full tests. A failed check blocks the stop once, so Claude fixes the problem; when the hook runs again after such a block (`stop_hook_active`), it lets the stop through, so it cannot loop. A check that could not run is reported as "not run", never as passed.

The full checks do not run on every stop: they are too slow, and §5 says when they run.

`enableWorkflows` is on, because claude-security scans run as a workflow (§2.2); without it the scan does not start.

Permission deny rules: reading or editing `.env` and `dev/seaweedfs/s3.json`; reading `*.pem` and `*.key` files; `tofu apply`, `tofu destroy` and `tofu import`; force pushes; merging pull requests. Ask rules, so that Claude asks the founder first: edits to `.github/workflows/`, `infra/` and `.claude/`. Deny rules and the guard are guardrails, not isolation: a `Read` deny rule does not stop every shell command, and a pattern match can miss a disguised command. The real controls are that the repository and the session hold no secrets or AWS credentials and that the founder approves every merge and deploy (D-97).

### 3.7 Cloud environment setup script

The cloud container has Go, Node 22, pnpm, Docker, golangci-lint and Chromium. The setup script saved to the environment `menuly` adds, at pinned versions and with checksums where the project publishes them: Node 24, OpenTofu, ShellCheck, `gopls`, `typescript-language-server`, Caddy (for `make infra-check`), zizmor and Checkov (for `make security-check`). It warms the Go module cache, the `go run` builds of gitleaks, golangci-lint and govulncheck, and the pnpm store. It is cached only if it finishes in about five minutes. Claude tests each command in a session before changing the script; the founder approves each change. The environment allows `registry.opentofu.org` and `vuln.go.dev`, which `make infra-check` and `make go-vuln` need.

### 3.8 claude.ai account plugins

Plugins enabled only in local user settings do not load in cloud sessions; plugins added to the claude.ai account (claude.ai/customize/plugins) do. Add from the official marketplace: superpowers, security-guidance, claude-security, gopls-lsp, typescript-lsp and frontend-design (needed from the first dashboard screen, T5); a plugin not offered there is copied into the repository after review instead. Account plugins load in every session, Menuly or not, and each adds its skill descriptions to the context, so only those that Menuly development uses stay enabled. Locally, the same plugins install with `/plugin install <name>@claude-plugins-official`.

### 3.9 GitHub settings (the founder)

1. Code security: CodeQL default setup on (Go, JavaScript/TypeScript, and GitHub Actions workflows where offered).
2. Secret scanning and push protection: turn both on (a new public repository does not always have them on).
3. Dependabot alerts and security updates on (version updates already come from `dependabot.yml`).
4. Private vulnerability reporting on.
5. Actions, General: "Require actions to be pinned to a full-length commit SHA" on (every action already is).
6. When the new checks are stable (the `security.yml` jobs, and from T5 the browser tests), add them to the ruleset `main` as required checks. GitHub blocks a merge only for the checks listed there (D-97 names the four current checks).

### 3.10 CI changes (Claude, in the tooling session)

- **`ci.yml` keeps the fast checks** that run on every push and pull request: `make secrets-scan` gains gitleaks at a pinned version, and knip joins `pnpm check`.
- **A new `security.yml`** runs zizmor on `.github/`, `pnpm audit` on the lockfile and Checkov on `infra/`. It runs on every pull request and every push to `main`, and weekly, because new advisories appear without any code change. It has no path filters: GitHub leaves a required check pending, and blocks the merge, when a path filter skips its workflow.
- **`browser.yml`** (check `Browser tests`) runs the Playwright journeys with axe on every pull request and push to `main`, with PostgreSQL 17 and Mailpit as service containers and the Playwright browsers cached; the HTML report and the service logs are uploaded only on failure.
- Every new tool has a pinned version and every new action is pinned to a commit SHA. A pinned npm version is at least one day old, or pnpm refuses it (`minimumReleaseAge`). Check names stay short: the ruleset shows long names cut off. The founder adds the new checks to the ruleset (§3.9). Later wiring follows §2.7.

## 4. Workflow for each step (T4–T13)

| Phase | Session | What happens | Ends with |
|---|---|---|---|
| A. Plan | A new cloud session for the step; it starts from `main` after the previous step is merged | `/start <step>`; Claude reads the step's row in doc 06 and the documents and decisions it cites; brainstorming asks the founder only what the documents do not answer; writing-plans produces `docs/plans/T<n>-<name>.md` (tasks, tests, verification, exit check); for a step with screens the plan lists what each screen must know against the session and endpoint schemas before the tasks start, and a task that changes a landing page lists the journeys it breaks; `spec-reviewer` checks the plan against the documents | The founder approves the plan; `/handoff` (commit and push); `/clear` |
| B. Build | The same session, one task group per round | `/start <step>`; tasks in order, test first; the end-of-task checks of §5 for each task, then a commit and a push, on which CI runs the full suite; `/simplify` for each task group; progress and evidence in the plan file; the last round ends with the build-phase checks of §5 | `/handoff` (commit and push); `/clear`; then the next round or phase |
| C. Review | The same session | `/start <step>`; `/code-review` (level per §2.3), both subagents, `/run` on the real stack, then claude-security "scan changes" where §2.2 lists it; each accepted finding fixed, with a test where behaviour changes; each rejected finding answered in the plan file; then one final full run (§5) | All findings closed; the final run passes and CI is green; `/handoff`; `/clear` |
| D. Close | The same session | `/start <step>`; doc 06 status, doc 00 §0 and the affected documents updated; the plan file's lasting facts moved there (§7); Claude opens the pull request when the founder asks; the founder reviews and merges it | The founder's merge; the session is archived |

**Small changes** (a typo, a documentation fix, a one-line fix, a version bump) take a short path: no brainstorming and no plan file. A code change still starts with a failing test where behaviour changes, passes the end-of-task checks (§5) and gets one light review: `/code-review low`, or `/security-review` when it touches authentication, permissions, input or upload handling, workflows or infrastructure. Inside a step it is one more task of that step; on its own it gets a short cloud session and a pull request when the founder asks. Anything larger, or anything that changes a documented behaviour or a decision, takes the full workflow.

Where each step needs the most care:

| Step | Watch most closely | Extra |
|---|---|---|
| T4 | Job idempotency, logs without personal data, the event registry | OpenAPI response checks from the first endpoint (§2.7) |
| T5 | Sessions, cookies, CSRF, CORS, Host validation, TOTP, Owner protection (D-41) | Subagent-driven build; claude-security scan; Playwright and axe in CI; the permission-matrix completeness test |
| T6 | Tenant isolation, slug rules | Isolation suite |
| T7 | Price-entry and label rules, allergen states | Tests over the rule tables |
| T8, T8a | Approval state machines, recorder ≠ approver, outdated translations | Subagent-driven build and claude-security scan (T8) |
| T9 | Upload validation, HEIC, quarantine, presigned uploads | Fuzzing; subagent-driven build; claude-security scan |
| T10 | Fidelity to the founder's screenshots; Indic fonts | Impeccable `audit` and `harden`; screenshot tests per language |
| T11 | Immutable baselines, fast updates isolated from drafts, rollback, cache headers | Subagent-driven build; claude-security scan |
| T12 | QR-4 budgets, QR-5 accessibility | Lighthouse CI; Chrome DevTools traces; claude-security scan |
| T13 | Alarms tested, no personal data in logs | Doc 09 §13 checklist |
| T14, T15 | Load, drills, gates with evidence | k6, claude-security full scan; doc 12 |

## 5. Definition of Done and verification levels

Tests run at the level the moment needs:

| When | What runs |
|---|---|
| During a task | The tests of the code being changed |
| End of each task | Those tests, format and lint; then a commit and a push, on which CI runs the full suite |
| End of the build phase | `make check`; for database changes `make migrate` and `make rlscheck` on the local stack; from T5, the Playwright journeys the step touches |
| After the review fixes | One final full run of the build-phase checks; CI green |
| Only where relevant | Lighthouse CI when the public menu changes (from T12); k6 in the pre-launch rehearsal (T14) |

A check that was not run is reported as "not run", never as passed.

**Each task:** for a code change, a failing test was written first and now passes; the end-of-task checks pass; no new lint suppression without a one-line reason; the change is committed and pushed, and the plan file's progress is updated. When CI fails on a push, the fix comes before the next new task.

**Each step:** doc 06's exit check is met and its evidence (test names, CI run) is recorded in the plan file; migrations, OpenAPI, isolation and permission tests, domain events and documents are updated (doc 06 §1); every new dashboard screen has English and Kannada strings with the Kannada written by Claude (D-28, D-104); the review phase is complete, with its final full run; CI is green; doc 00 §0 and doc 06 are updated.

## 6. Sessions without context loss

### 6.1 When to clear and when to start a new session

| Trigger | Action |
|---|---|
| A new step, after the previous step's pull request is merged | A new cloud session for the repository (it starts from `main` and names its own branch), then `/start <step>` |
| A new phase of the same step (plan → build → review → close) | `/handoff`, `/clear`, the phase's model and effort where they change (§6.6), `/start <step>` in the same session |
| The next task group of a build when `/context` shows the window more than about half used (a working rule, not an official figure) | `/handoff`, `/clear`, `/start <step>` |
| An automatic compaction in the middle of a task | Finish the task, then `/handoff`, `/clear`, `/start <step>` |
| The session went down a wrong path | Ask Claude to record in the plan file what failed and why, then `/clear` and `/start <step>`, and re-prompt with what was learned. In a local terminal, `/rewind` (Esc Esc) returns to the last good point instead |
| A side question | A subagent, so that only the answer enters the context |
| The session sat idle and its machine was reclaimed | Open the same session and type; a fresh machine starts and pushed work is safe; then `/start <step>` |
| Unrelated work | A separate cloud session |

Anthropic's guidance behind these rules: a new task gets a new session; rewinding beats correcting in place; `/clear` with a written brief keeps exactly what was chosen as relevant, while a compaction summary can drop details because the model is "at its least intelligent point when compacting"; a subagent suits work whose conclusion is all that matters.

### 6.2 Start

At the start of each phase, set the model and effort of §6.6 where they change, run `/start <step>`, read the summary, correct it if needed, then say go. The SessionStart hook, which also runs after `/clear`, and the plan file make every start the same.

### 6.3 During

- Push after every task: a cloud container can disappear, and only pushed commits survive.
- Use `/compact <focus>` only to stay on the same task, naming what must survive.
- `/goal <condition>`, where the session offers it, can keep a build phase working until a checkable condition holds, for example "every task of group 2 is checked and `make check` passes".
- `/rename` the session after its step, for example `/rename T5`.

### 6.4 End

**End of a phase:** run `/handoff`, check that the push succeeded, then `/clear`. The plan file must be current before `/clear`: Claude forgets everything that was not written down, and whether the earlier messages stay visible after `/clear` is not documented.

**End of a step:** after the founder merges the pull request, archive the session. Archiving only hides it from the session list, and it can be unarchived; deleting is permanent and not needed.

### 6.5 Cloud and local sessions

`/clear` starts a fresh conversation with an empty context in the same cloud session, with the same files and branch. A new cloud session starts from `main` and names its own branch, so a step starts only after the previous step's pull request is merged. Cloud sessions read the repository's `CLAUDE.md`, `.claude/settings.json`, skills, subagents, hooks and `.mcp.json`, and the claude.ai account plugins. They do not read local user settings, locally installed plugins or auto memory. `claude --teleport` brings a cloud session into a local terminal (the branch must be pushed and the working tree clean); `claude --resume` reopens local sessions only. Cloud and local sessions share only the repository and the account plugins, which is why everything in §3 lives there.

### 6.6 Model, effort and usage

The plan carries the decisions, so every build task runs on Sonnet 5.5, at `high` or `medium` as its plan task names, which costs half as much per token as Opus 5.5 (API prices, 2026-11). Plan, review and close stay on Opus 5.5, so a stronger model reviews the code it did not write. The founder sets model and effort per phase:

| Step | Plan | Build | Review | Close |
|---|---|---|---|---|
| T5, T8, T9, T11 | Opus, high | Opus, medium (implementer subagents on Sonnet 5.5 at each task's effort, §2.1) | Opus, high | Opus, medium |
| T12 | Opus, high | Sonnet, each task's effort | Opus, high | Opus, medium |
| All other steps | Opus, medium | Sonnet, each task's effort | Opus, medium | Opus, medium |

- **Effort per build task:** each task of a plan file names its model and effort on a `**Model:**` line. `high` for a task with tenant isolation, permissions, sessions, database rules (RLS, triggers, grants), concurrency, money or a pattern the code does not have yet; `medium` for a task that follows an existing pattern (seed data, route wiring, a screen like an existing one, journeys). The founder types `/effort <level>` before a task whose level differs from the previous one; `/start` names the next task's level. In T5, T8, T9 and T11 Claude passes the task's effort to the implementer subagent.
- T5, T8, T9 and T11 keep the build session on Opus: their implementer subagents already write the code on Sonnet 5.5, and the Opus session reviews each task before the next.
- Claude cannot change the session's model or effort itself. After `/clear` and before `/start <step>`, the founder types the phase's model and effort where they change: `/model sonnet` and the task's `/effort` before a Sonnet build; `/model opus` and the review level (`/effort high` or `/effort medium`) before the review. In cloud sessions, in the desktop and mobile apps alike, `/model` and `/effort` take their value as typed text. `/start` names the model and effort its phase needs, reports the session's model and warns when they differ (§3.5). A new cloud session starts on Opus 5.5 at its default level, `medium`.
- Within a level, thinking is adaptive: Claude thinks longer on harder steps by itself.
- Only for one specific hard problem does the founder choose a higher level (`xhigh`, `max`) or Fable 5.2 (`/model fable`, then `/model opus` afterwards). At API prices Fable 5.2 costs about twice as much per token as Opus 5.5, and it runs longer turns, so it uses the plan's limits faster.
- `opusplan` is not used: it switches to Sonnet for execution after Claude Code's plan mode, which this workflow does not use for its plan phase. The founder switches the build's model by hand instead, so the critical steps keep their Opus session.
- **Safety-flag switch:** when a message is flagged as cybersecurity content, which security reviews can trigger, Claude Code re-runs it on Opus 4.8 and the session continues on Opus 4.8. The founder then types `/model opus` to return to Opus 5.5; `/start` shows the switch at the next phase at the latest.

Subagents:

- A subagent runs on the session's model unless a model is chosen for it. A model that Claude passes when it starts a subagent overrides the subagent's own setting.
- Claude starts `security-reviewer` and `spec-reviewer` without passing a model, so they run on Opus 5.5 at the high effort their files set (§3.4).
- Superpowers' subagent-driven-development tells Claude to pick the least capable model that fits each task. In T5, T8, T9 and T11 its implementer subagents use Sonnet 5.5 or better, never Haiku (§2.1).
- `/tasks` shows the model and effort of each running subagent.

Subagent-driven builds, multi-agent reviews and claude-security scans use much more of the plan's usage than inline work, which is why §2.1 and §2.2 reserve them for the critical steps.

### 6.7 The next sessions

1. The founder merges the current documentation branch into `main`, so that new sessions see this document.
2. AWS session (doc 00 §0): the P7–P10 and V1 evidence, then the first `tofu apply` by the founder.
3. One session per step: T4, then T5 and so on, each started after the previous step is merged.

Doc 00 §0 sets this order. Checkov scans `infra/` in CI before the first apply (§2.6).

### 6.8 Efficiency

- No agent unless it is needed: a subagent is for a review that needs its own context, a side question or a large independent task, never for work the session can do in a few steps.
- No repeated review without a new change: a review runs again only over code changed since the last one.
- Parallel agents only for independent work that touches different files.

## 7. Memory and documents

| Knowledge | Lives in | Updated when |
|---|---|---|
| Hard rules, commands, gotchas | `CLAUDE.md` | A rule changes (the founder approves) |
| Conventions for part of the code | `.claude/rules/*.md` | A convention is set, or a finding recurs (§8) |
| Review priorities | `REVIEW.md` | Same |
| Decisions | The register (doc 07) | The founder decides |
| Product, architecture, data, operations | Docs 02–05 and 08–12 | In the same commit as the code that changes the described behaviour |
| Current state and next steps | Doc 00 §0 | At step boundaries |
| Step plan, progress, handoff | `docs/plans/T<n>-<name>.md` | After every task and at the end of every phase |
| Bugs, tasks, incidents, pilot feedback | GitHub Issues (D-68) | The founder decides what to open |
| Personal preferences | `CLAUDE.local.md` (git-ignored) or the claude.ai account | The founder |
| Auto memory | The machine that wrote it | Automatic; never the only copy of project knowledge |

A plan file lives while its step is open. In the step's closing commit its lasting facts move into docs 00 and 06 and any affected document, and the file is deleted; git history keeps it. The documents then keep describing the current state only.

## 8. Quality ratchet

A finding that appears twice becomes a deterministic check: a test, a lint rule, a hook or a line in `.claude/rules/` or `REVIEW.md`. `/handoff` lists the candidates; the founder approves rule changes. Over the steps, fewer defects reach the review and fewer reach the founder.

Standing checks:

- **Plan pre-flight scan:** before its first task, a plan's Interfaces blocks are scanned for a task that consumes something a later task produces. Each such consumer is listed with its producer, and the plan moves one of them or names the stand-in.
- **One unit per figure:** a plan's Global Constraints state each figure in one unit only (for example paise or rupees, not both).
- **Database tests ran:** the database tests skip without `MENULY_TEST_DATABASE_URL`; a task that changes them checks with `go test -v` that they ran, not skipped.

## 9. Supply-chain safety for AI tooling

1. Prefer Anthropic's official marketplace: it pins third-party plugins to a specific commit.
2. Before installing anything else, read every `SKILL.md`, hook, script and MCP configuration; check the licence and recent activity; pin a version or commit. For cloud sessions, copy reviewed files into the repository, so that later changes arrive as diffs the founder reviews.
3. Hooks run without model approval: review each one and keep the total small.
4. Pin MCP server versions (in `.mcp.json` or the script it starts); never `@latest`.
5. Turn off telemetry and usage statistics where a tool offers it.
6. Pin every GitHub Action to a full commit SHA and turn on the repository setting that enforces it. In March 2026 attackers force-pushed the version tags of a widely used security scanner's actions (Trivy) to credential-stealing code; a commit pin is not affected by a moved tag.
7. No AI agent with secrets runs on pull requests from forks. If an AI reviewer in GitHub Actions is added later (claude-code-action), keep its defaults (only users with write access trigger it; pull requests from forks are skipped), give it minimal permissions, and keep the Actions setting that requires approval for external contributors (P9).
8. Read the changelog before each plugin update; update third-party tools deliberately, never automatically.

## 10. Maintenance after launch

| Cadence | Work |
|---|---|
| Weekly | Dependabot pull requests: a fresh session reviews each one (`/code-review`, release notes), CI must be green, the founder merges; triage CodeQL, secret-scanning and govulncheck alerts and the weekly `security.yml` run |
| Monthly | claude-security "scan codebase"; audit `CLAUDE.md` and the rules (`/doctor prompt-audit`; remove stale lines); review plugin and MCP versions; sweep unused code (knip, golangci-lint) |
| Each bug or incident | A GitHub Issue (D-68); systematic-debugging; a failing regression test first, then the fix; `/handoff` |
| Quarterly | Repeat this tool review; remove tools that are no longer used |

## 11. Setup order

1. The founder merges the documentation branch into `main` (§6.7).
2. The founder changes the GitHub settings (§3.9, items 1–5).
3. The founder adds the account plugins (§3.8) and disables unrelated ones for development sessions.
4. Tooling session: a new cloud session on the repository, given the one-line prompt below. Claude works in phases and changes nothing before the founder approves:
   1. **Audit, read only:** the repository, CI, the cloud environment and the installed tools, against §3: what exists, what is missing, and anything in this document that turns out to be wrong or out of date.
   2. **Proposal:** the exact files, settings, versions and CI jobs to add.
   3. **Approval:** the founder approves, changes or removes items. The approved proposal becomes the session's plan file in `docs/plans/`, so that `/clear` loses nothing.
   4. **Build:** the setup script (§3.7), tested command by command and saved to the environment after the founder approves it; the repository files (§3.1–3.6); the Impeccable project install after review; `.mcp.json`; the CI changes (§3.10). Each task is committed and pushed.
   5. **Validation with evidence:** each hook triggered once with its result shown (a blocked dangerous command; a commit blocked by the secrets scan, tested with a dummy key that is never committed; a Stop check); the skills and subagents listed; one rule shown loading for its path; each new CI job run on the pull request; one of the session's own tasks taken through plan, build, review and handoff, with `/clear` and `/start` between the phases, as a dry run of the workflow; `make check` and CI green. Whatever cannot be checked in this session is listed as "not run" and checked at the start of the next one.
   6. **Handoff:** what was set up, the evidence and what is left for the founder; doc 00 §0 updated, the plan file's lasting facts moved there and the file deleted (§7). The founder reviews and merges the pull request and archives the session.
5. The founder adds the new checks to the ruleset (§3.9 item 6).
6. The founder authorizes T4 (register §2.4).

The tooling session's prompt is one line, because this document holds the details:

> Set up the development tooling as described in docs/13-development-workflow-and-tooling.md §3 and §11. Start with the audit and the proposal only, then wait for my approval.

This document stays the single source: where it and a prompt disagree, the document is corrected first.

## 12. Sources

Checked on 2026-12-13. Stars and last push from the GitHub API on that day.

**Claude Code (Anthropic)**
- Changelog (2.1.346 of 2026-12-11): https://code.claude.com/docs/en/changelog
- Best practices: https://code.claude.com/docs/en/best-practices
- Session management and 1M context (2026-04-15): https://claude.com/resources/articles/using-claude-code-session-management-and-1m-context
- Memory, `CLAUDE.md` and rules: https://code.claude.com/docs/en/memory
- Cloud sessions and environments: https://code.claude.com/docs/en/claude-code-on-the-web and https://code.claude.com/docs/en/cloud-environments
- Settings and permissions: https://code.claude.com/docs/en/settings
- Hooks: https://code.claude.com/docs/en/hooks
- Subagents, including the subagent model order and built-in subagent models: https://code.claude.com/docs/en/sub-agents
- Model configuration (aliases, `opusplan`, effort levels and defaults, the safety-flag model switch): https://code.claude.com/docs/en/model-config; API prices per model from the model table in Claude Code's bundled `claude-api` skill (cached 2026-11-03)
- Skills, including "Run and verify your app" and the commit rule for skills named `verify` or `simplify`: https://code.claude.com/docs/en/skills
- Plugins: https://code.claude.com/docs/en/discover-plugins
- Commands (`/clear`, `/resume`, `/goal`, `/code-review`, `/simplify`, `/verify`, `/run`): https://code.claude.com/docs/en/commands
- Official marketplace, including the security-guidance, claude-security, gopls-lsp and typescript-lsp plugins: https://github.com/anthropics/claude-plugins-official

**Repositories**

| Repository | Licence | Stars | Last push | Use here |
|---|---|---|---|---|
| [obra/superpowers](https://github.com/obra/superpowers) | MIT | 337K | 2026-12-12 | Recommended workflow |
| [addyosmani/agent-skills](https://github.com/addyosmani/agent-skills) (comparison in `docs/comparison.md`) | MIT | 124K | 2026-12-03 | Alternative workflow |
| [mattpocock/skills](https://github.com/mattpocock/skills) | MIT | 346K | 2026-12-13 | Left out |
| [github/spec-kit](https://github.com/github/spec-kit), [Fission-AI/OpenSpec](https://github.com/Fission-AI/OpenSpec), [bmad-code-org/BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD) | MIT, MIT, not detected | 155K, 77K, 57K | 2026-12-11 to 2026-12-13 | Left out |
| [gsd-build/get-shit-done](https://github.com/gsd-build/get-shit-done) | MIT | 64K | Archived; last push 2026-05-31 | Left out |
| [thedotmack/claude-mem](https://github.com/thedotmack/claude-mem) | Apache-2.0 | 123K | 2026-12-13 | Left out |
| [pbakaus/impeccable](https://github.com/pbakaus/impeccable) | Apache-2.0 | 126K | 2026-12-13 | Recommended |
| [nextlevelbuilder/ui-ux-pro-max-skill](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill) | MIT | 163K | 2026-12-13 | Left out |
| [ChromeDevTools/chrome-devtools-mcp](https://github.com/ChromeDevTools/chrome-devtools-mcp) | Apache-2.0 | 64K | 2026-12-11 | Recommended |
| [microsoft/playwright](https://github.com/microsoft/playwright) ([test agents](https://playwright.dev/docs/test-agents)) | Apache-2.0 | 102K | 2026-12-12 | Decided (D-77) |
| [webpro-nl/knip](https://github.com/webpro-nl/knip) | ISC | 13K | 2026-12-13 | Recommended |
| [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) | MIT | 4.1K | 2026-12-01 | Left out |
| [antonbabenko/terraform-skill](https://github.com/antonbabenko/terraform-skill) | Apache-2.0 | 2.5K | 2026-11-19 | Optional |
| [bridgecrewio/checkov](https://github.com/bridgecrewio/checkov) | Apache-2.0 | 9.2K | 2026-12-13 | Recommended |
| [gitleaks/gitleaks](https://github.com/gitleaks/gitleaks) | MIT | 32K | 2026-12-09 | Recommended |
| [zizmorcore/zizmor](https://github.com/zizmorcore/zizmor) | MIT | 7.3K | 2026-12-10 | Recommended |
| [awslabs/mcp](https://github.com/awslabs/mcp) (AWS Pricing MCP server) | Apache-2.0 | 10K | 2026-12-12 | Left out |

**Other sources**
- Go language server MCP support: https://go.dev/gopls/features/mcp
- Claude Code design skills compared: https://snyk.io/articles/top-claude-skills-ui-ux-engineers/
- zizmor in the Thoughtworks Technology Radar: https://www.thoughtworks.com/radar/tools/zizmor
- CodeQL default setup: https://docs.github.com/en/code-security/how-tos/scan-code-for-vulnerabilities/configure-code-scanning/configuring-default-setup-for-code-scanning
- Push protection: https://docs.github.com/en/code-security/how-tos/secure-your-secrets/prevent-future-leaks/push-protection-for-users and https://github.blog/changelog/2024-03-11-secret-scanning-and-push-protection-are-enabled-by-default-on-new-public-repositories/
- Enforcing SHA-pinned actions: https://github.blog/changelog/2025-08-15-github-actions-policy-now-supports-blocking-and-sha-pinning-actions/
- Required checks of a workflow skipped by path filters stay pending and block the merge: https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks (checked in the github/docs source)
- `pnpm audit` (audit level, ignored advisories): https://pnpm.io/cli/audit (checked in the pnpm/pnpm.io source)
- Trivy actions compromise (March 2026): https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23
- claude-code-action security model: https://github.com/anthropics/claude-code-action/blob/main/docs/security.md
- Prompt injection in AI workflows on GitHub (2026-06-05): https://www.microsoft.com/en-us/security/blog/2026/06/05/securing-ci-cd-in-agentic-world-claude-code-github-action-case/
