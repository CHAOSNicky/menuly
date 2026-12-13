# 13 — Development Workflow and Tooling

**Last updated:** 2026-12-13. Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Status:** **Recommendation** (a proposal, never a decision). It prepares the open item "T4 authorization" (register §2.4): before T4 the founder sets up the development tooling. The founder chooses what to adopt; nothing in this document is installed, enabled or changed yet.
**Purpose:** how Claude builds T4–T15 and maintains Menuly afterwards with the fewest tools that still stop security issues, bugs and performance regressions early, keep the code simple and readable, and carry context from one session to the next without loss.
**Basis:** tools, versions and documentation checked on 2026-12-13 against Claude Code 2.1.346; star counts and last-push dates from the GitHub API on that day. Sources in §12.

---

## 0. Summary

**Principles (§1):** deterministic checks decide and AI review advises; one workflow framework; the repository is the memory; each phase starts from a clean context, one cloud session per step; the reviewer is never the author; least privilege for every agent; every tool earns its place.

| Layer | Recommendation | Where it lives |
|---|---|---|
| Workflow | **Superpowers**: design → plan → test-first build with a review of each task → verification | claude.ai account plugin (official marketplace) |
| Project rules and memory | `CLAUDE.md`, path-scoped `.claude/rules/`, `REVIEW.md`, one plan file per step in `docs/plans/`, the skills `/start` and `/handoff`, two reviewer subagents, three hooks, permission deny rules | Repository |
| Security while coding | **security-guidance** (Anthropic) | Account plugin |
| Deep security review | Built-in `/security-review` in every step; **claude-security** (Anthropic) scans at the security milestones | Built in; account plugin |
| Review and simplicity | Built-in `/code-review`, `/simplify` and `/verify`; knip for unused TypeScript | Built in; CI |
| Code intelligence | **gopls-lsp** and **typescript-lsp** (Anthropic) | Account plugins; language servers from the setup script |
| Frontend design and UI quality | **Impeccable**; **Chrome DevTools MCP** for screenshots, throttled performance traces and Lighthouse audits | Repository |
| Infrastructure | No permanent plugin: an infrastructure section in the security reviewer, `make infra-check`, an IaC scan in T14 | Repository |
| Deterministic gates | Existing CI plus CodeQL, zizmor, gitleaks and knip now; Playwright with axe, Lighthouse CI, k6 and Checkov at the steps that need them (§2.7) | CI and GitHub settings |
| Sessions | One cloud session per step; each phase (plan, build, review) begins with `/start` and ends with `/handoff`, a push and `/clear` | §6 |

**Left out on purpose** (each would duplicate something above or add risk):

| Candidate | Reason |
|---|---|
| A second workflow framework (addyosmani/agent-skills, mattpocock/skills) | Frameworks that route work through their own skills conflict when stacked. addyosmani/agent-skills is the alternative to Superpowers (§2.1), not an addition |
| Spec systems (GitHub Spec Kit, OpenSpec, BMAD Method) | Docs 02–05 and the register already are the specification; a second document system would drift from them |
| Get Shit Done (GSD) | Archived (last push 2026-05-31) |
| claude-mem and other memory services | A background service and database outside the repository. Project memory belongs in reviewed, committed files that cloud sessions can read |
| Large subagent collections (VoltAgent, wshobson/agents) | Generic agents add noise; two project-specific reviewers cover Menuly's risks |
| Serena, Context7 | The LSP plugins cover code navigation. Library documentation is read locally for the exact pinned version (`go doc`, type definitions in `node_modules`) |
| UI/UX Pro Max, Anthropic's frontend-design skill | A broad style database, or a push towards a new aesthetic; Menuly's templates come from the founder's designs (D-37). Impeccable covers critique and audit |
| samber/cc-skills-golang | More than 30 interlinked Go skills, including library-specific ones; its README warns that a subset gives an inconsistent view. Menuly's Go conventions belong in `.claude/rules/go.md` |
| anthropics/claude-code-security-review (GitHub Action) | Last updated 2026-02-11; research in 2026 showed prompt injection through pull-request text in AI review workflows. `/security-review` and claude-security run in the session instead |
| Review plugins (code-review, pr-review-toolkit, code-simplifier) | The built-in `/code-review` and `/simplify` cover them |
| AWS Pricing MCP server, aws-core plugin | The pricing server needs AWS credentials with `pricing:*` permissions, and sessions never hold AWS credentials (V1 uses the AWS Pricing Calculator). aws-core gives general AWS guidance; D-95's design and checks are already in doc 10 and `infra/` |
| osv-scanner, OpenSSF Scorecard, Trivy, harden-runner | Dependabot alerts and govulncheck already cover dependency vulnerabilities; Scorecard is an optional health check later; Checkov is the single IaC scanner (§2.6); harden-runner is worth reconsidering only if the *Release* or *Deploy* workflows ever hold long-lived secrets (they use short-lived OIDC credentials) |

## 1. Principles

1. **Deterministic checks decide; AI review advises.** A task or step is done only when its tests and checks pass and the evidence is recorded (doc 00 §1 item 10). An AI reviewer finds problems; it never passes a gate.
2. **One workflow framework.** Project-specific knowledge lives in repository files, not in a second framework.
3. **The repository is the memory.** A cloud session's machine can be reclaimed when the session sits idle, `/clear` empties Claude's context, and auto memory stays on the machine that wrote it; it is not shared with cloud environments. Whatever a later session needs is committed and pushed: rules in `CLAUDE.md`, decisions in the register, state in doc 00 §0, step progress in the plan file.
4. **Each phase starts from a clean context.** A step gets one cloud session; its plan, build and review phases each start after `/clear`, joined by a written handoff (§6).
5. **The reviewer is never the author.** Reviews run from a cleared context or in a subagent with its own context, before the founder reviews the pull request.
6. **Least privilege.** Sessions hold no AWS credentials, never apply infrastructure or deploy, never merge, and open a pull request only when the founder asks (D-97).
7. **Every tool earns its place.** Each tool below names the defects it catches. Third-party skills, hooks and MCP servers are read before they run and pinned (§9).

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
| A git worktree per plan | No worktrees; work on the branch the cloud session was given |
| Finishing offers merge, pull request or keep | Push to the session's branch and stop; never merge; open a pull request only when the founder asks |
| Execution style chosen per plan | `subagent-driven-development` for T5, T8, T9 and T11 (security and data-integrity critical); `executing-plans` for the other steps |
| Telemetry (a logo fetched by an optional feature) | Off: `SUPERPOWERS_DISABLE_TELEMETRY=1` |

**Alternative:** addyosmani/agent-skills (MIT) gives explicit commands with checkpoints (`/spec`, `/plan`, `/build`, `/review`, `/ship`) and built-in security, performance and accessibility skills. It is not in the official marketplace, so cloud sessions would need its files copied into the repository. Install one framework, not both.

### 2.2 Security

| Tool | What it catches | When |
|---|---|---|
| **security-guidance** (Anthropic, v2.0.25) | Warnings on edits for about 37 dangerous patterns (for example raw `innerHTML`, hard-coded secrets, disabled TLS checks); a model review of the diff when Claude finishes a turn; an agentic review on `git commit` that follows data across files (IDOR, authorization bypass, SSRF); live keys in committed lines | Always on. Needs Python 3.8+. The model reviews run on the founder's Claude sign-in and count towards usage |
| `/security-review` (built in) | Security review of the branch's pending changes | Review phase of every step |
| **claude-security** (Anthropic) | An agent team maps the code, hunts vulnerabilities, verifies each finding independently and can propose patch files | "Scan changes" at the end of T5, T8, T9, T11 and T12; "scan codebase" in T14 and monthly after launch. Each scan asks to confirm its time and token cost first |
| `security-reviewer` subagent (§3.4) | Menuly's own risks: tenant isolation, capabilities, cookies and CSRF, uploads, infrastructure | Review phase of every step |
| CodeQL default setup (GitHub) | Known vulnerability patterns in Go and TypeScript | Every push and pull request; free for public repositories |
| gitleaks, added to `make secrets-scan` | Secrets of any kind, beyond the PEM private keys the current check finds | Before each commit (hook, §3.6) and in CI |
| zizmor | Unsafe GitHub Actions workflows: template injection, broad permissions, persisted credentials, unpinned actions | CI |
| Kept as they are | golangci-lint with gosec, govulncheck, Dependabot with a 3-day cooldown, pnpm's one-day release age and install-script allowlist, actions pinned to commit SHAs | CI |

### 2.3 Review and simplicity

| Tool | Use |
|---|---|
| `/code-review <level>` (built in) | Correctness bugs and broken `CLAUDE.md` rules in the diff; reads `REVIEW.md` (§3.3); `--fix` applies the findings. Level `high` for T5, T8, T9, T11 and T12, `medium` for the other steps |
| `/simplify` (built in) | Reuse, simpler code and efficiency in the changed code, applied directly; it does not hunt bugs. Run after each task group: it is the main guard against over-built code |
| `/verify` (built in) | Builds and runs the app and observes the change, beyond tests and type checks |
| `spec-reviewer` subagent (§3.4) | The change against the design documents and the register |
| knip | Unused TypeScript files, exports and dependencies (golangci-lint's `unused` covers Go) |

If the founder's Claude plan includes the managed Code Review app for GitHub (Team and Enterprise plans), it reads the same `REVIEW.md`; it is optional.

### 2.4 Code intelligence

**gopls-lsp** and **typescript-lsp** (Anthropic) give Claude diagnostics after each edit, definitions and references. They need `gopls` and `typescript-language-server` on the path (setup script, §3.7). Library documentation is read locally for the pinned version: `go doc` for Go modules and the type definitions in `node_modules` for TypeScript.

### 2.5 Frontend design and UI quality

- **Impeccable** (pbakaus/impeccable, Apache-2.0): `init` writes `PRODUCT.md` (kept short, pointing to doc 02), `document` writes `DESIGN.md` with the design tokens, `critique` scores usability, `audit` checks accessibility, performance, theming and responsiveness, `harden` covers errors, internationalisation and text overflow (Kannada, Hindi and Tamil strings run longer than English), `adapt` covers screen sizes and `polish` is the final pass. It also has a deterministic detector (63 rules, SARIF output) and an edit hook that runs the detector on changed UI files. It is installed at project scope so cloud sessions get it; the hook is reviewed before use, and telemetry is off (`"telemetry": false` in `.impeccable/config.json`).
- **Template fidelity (D-37, T10):** the founder's screenshots are the specification. Build, take a screenshot at the reference mobile viewport, compare it with the founder's screenshot, fix, repeat; then lock each template and language with Playwright screenshot tests (`toHaveScreenshot`).
- **Chrome DevTools MCP** (Google, in the official marketplace): screenshots, console messages with source-mapped stack traces, network requests, performance traces, Lighthouse audits and emulation of CPU throttling and slow 4G, which matches the QR-4 reference profile. Declared in `.mcp.json` with a pinned version and the flags `--no-usage-statistics` and `--no-performance-crux`; in cloud sessions it uses the pre-installed Chromium.
- The decided gates stay the authority: axe (QR-5), Lighthouse CI budgets (QR-4) and Playwright critical journeys (D-77).

### 2.6 Infrastructure (OpenTofu and AWS)

The infrastructure code exists (T3) and will change rarely, so no infrastructure plugin is installed permanently:

- The `security-reviewer` subagent has an infrastructure section drawn from doc 10: IMDSv2 with hop limit 1, least-privilege IAM, GitHub OIDC trust bound to this repository and the `production` environment, S3 public-access block and encryption, inbound ports 80 and 443 only, actions pinned to commit SHAs.
- `make infra-check` (exists) runs the OpenTofu format and validate checks, ShellCheck and the user-data, SSM-document and Caddyfile checks.
- Checkov scans `infra/` in T14, and in CI on infrastructure changes if its findings prove useful.
- Optional, for a session that changes the infrastructure substantially: antonbabenko/terraform-skill (Apache-2.0, supports OpenTofu 1.6+), copied into the repository after review if it is used in cloud sessions.

### 2.7 Testing: when each decided tool is wired

The testing strategy is doc 06 §3 (D-77, QR-4, QR-5). This table only says when each tool joins CI.

| Step | Wired then |
|---|---|
| Tooling session | gitleaks, zizmor, knip; CodeQL default setup (the founder) |
| T4 | Go fuzz targets for each new parser or validator as it appears |
| T5 | Playwright with `@axe-core/playwright` against the local stack: login, invitation, TOTP |
| T9 | Upload fuzz corpus (Go native fuzzing) for image validation |
| T10 | Playwright screenshot tests per template and language |
| T12 | Lighthouse CI budgets for the 150-item and 300-item test menus (results kept as doc 09 describes) |
| T14 | k6 load and stress tests (D-83), Checkov, claude-security full scan |

Playwright's test agents (planner, generator and healer; Playwright 1.56 or later, `npx playwright init-agents --loop=claude`) can draft journeys. They are optional and use a lot of the plan's usage.

## 3. Repository and account setup (the tooling session before T4)

Everything below is short, written in one tooling session and reviewed by the founder in a pull request.

### 3.1 `CLAUDE.md` (target under 150 lines; Anthropic's guidance is under 200)

1. What Menuly is, in two lines. Authority: the register wins; the current state is in doc 00 §0.
2. Hard rules: the repository is public (no secrets, private keys, personal contact details, `.env` or `dev/seaweedfs/s3.json`); no AWS access, `tofu apply` or deploy; push only to the branch the cloud session was given, or one the founder names; no pull request unless the founder asks; never merge; a recommendation is not a decision; ask before resolving an open item; never change a Confirmed decision.
3. Workflow: Superpowers with the Menuly settings of §2.1; test first; evidence before "done".
4. Commands: the `make` targets and `pnpm` scripts, and which to run for which change.
5. The Definition of Done (§5), short.
6. Gotchas: the Go toolchain comes from `services/api/go.mod`; pnpm's release age and install-script allowlist; every new dashboard string in English and Kannada (the founder writes the Kannada, D-28); document style (status labels, current state only, no history wording).
7. Sessions: one cloud session per step; `/start <step>` at the start of each phase; `/handoff`, a push and `/clear` at its end (§6).

Architecture descriptions stay in the design documents, not in `CLAUDE.md`.

### 3.2 `.claude/rules/` (loaded only when matching files are read or edited)

| File | Paths | Contents |
|---|---|---|
| `go.md` | `services/api/**`, `infra/ops/**` | Error handling and wrapping, `slog` fields without personal data, context and timeouts, transactions with events, RLS helpers and roles, a capability check on every endpoint, table-driven tests, the race detector, fuzz targets for parsers |
| `web.md` | `apps/**`, `packages/**` | English and Kannada strings for every dashboard text, no raw HTML injection, accessibility basics, the QR-4 budgets for the public menu, generated API types only |
| `db.md` | `services/api/migrations/**` | goose conventions; RLS enabled, forced and with a policy on every tenant table; indexes for new queries; no destructive change without a plan |
| `infra.md` | `infra/**`, `.github/**` | Never apply; `make infra-check`; least privilege; actions pinned to commit SHAs; no secrets in workflows |
| `docs.md` | `docs/**` | Status labels; the register is authoritative; current state only; no personal details |

### 3.3 `REVIEW.md`

Read by `/code-review`, and by the managed Code Review app if it is used. In priority order, reviews flag: tenant isolation and RLS; missing capability checks (D-41, D-41a); session, cookie, CSRF, CORS and Host rules (doc 03); input and upload validation; broken invariants of approvals, revisions and publishing (doc 04); job idempotency and concurrency; query counts and payload sizes against the budgets; missing tests for new behaviour; English and Kannada string completeness. Reviews skip what linters and formatters already enforce. Each finding gives the file and line, the failure scenario and the fix.

### 3.4 Subagents (`.claude/agents/`)

Two read-only reviewers, run in the review phase with their own context:

| Name | Lens | Tools | Model |
|---|---|---|---|
| `security-reviewer` | The security items of `REVIEW.md` in depth, plus the infrastructure section of §2.6 when `infra/**` or `.github/**` changed | Read, Grep, Glob, and Bash for `git diff` and `git log` | `inherit`; effort high |
| `spec-reviewer` | The change against docs 02–05, 08–10 and the register: behaviour, permissions, data model, events, budgets; reports drift between code and documents | Read, Grep, Glob, and Bash for `git diff` and `git log` | `inherit`; effort high |

Neither uses the `memory` field, which would give the reviewer write access. Lessons reach `REVIEW.md` and the rules through `/handoff` (§8).

### 3.5 Skills (`.claude/skills/`)

Both start only when the founder types them (`disable-model-invocation: true`):

- **`/start <step>`** reads doc 00 §0, the step's row in doc 06 and, once it exists, the step's plan file (its handoff and next open task), the last commits, `git status` and the CI result of the last push; replies with a summary of at most ten lines and the next task; waits for the founder's go.
- **`/handoff`** rewrites the plan file's "Handoff" section (done, with commit hashes; the current task and its state; the next task; questions for the founder; verification evidence; traps found; lessons that should become rules or tests), updates doc 00 §0 at step boundaries only, then commits and pushes.

The skill is named `/start` because `/resume` is a built-in Claude Code command (alias `/continue`): in a local terminal a project skill with a built-in command's name replaces that command, and cloud sessions do not offer `/resume`.

### 3.6 Hooks and permissions (`.claude/settings.json`)

Three hooks, each fast:

1. **SessionStart** (startup, resume, clear, compact): prints the branch, the last commit, uncommitted files and a pointer to doc 00 §0 and the active plan file. Its output enters Claude's context, so it also restores the essentials after a compaction.
2. **PreToolUse on `git commit`:** runs `make -s secrets-scan` (PEM keys and gitleaks) and blocks the commit if it fails, so the founder's standing rule runs automatically.
3. **PostToolUse on edits:** formats an edited Go file with the formatters golangci-lint is configured with (`gofmt` and `goimports`) and edited TypeScript, CSS and JSON files with Prettier.

The full `make check` does not run on every stop: it is too slow, and the Definition of Done runs it for each task.

Permission deny rules: reading or editing `.env` and `dev/seaweedfs/s3.json`; reading `*.pem` and `*.key` files; `tofu apply`, `tofu destroy` and `tofu import`; force pushes; merging pull requests. Deny rules are guardrails, not isolation: a `Read` deny rule does not stop every shell command. The real controls are that the repository and the session hold no secrets or AWS credentials and that the founder approves every merge and deploy (D-97).

### 3.7 Cloud environment setup script

The cloud container has Go, Node 22, pnpm, Docker, golangci-lint and Chromium, but not `gopls`, `typescript-language-server`, OpenTofu, ShellCheck or Node 24 (checked on 2026-12-13). A setup script installs them and warms the Go module and pnpm caches. It is cached only if it finishes in about five minutes. Claude tests each command in the tooling session; the founder approves saving the script to the environment.

### 3.8 claude.ai account plugins

Plugins enabled only in local user settings do not load in cloud sessions; plugins added to the claude.ai account (claude.ai/customize/plugins) do. Add from the official marketplace: superpowers, security-guidance, claude-security, gopls-lsp and typescript-lsp; a plugin not offered there is copied into the repository after review instead. Account plugins load in every session, Menuly or not, and each adds its skill descriptions to the context, so only those that Menuly development uses stay enabled. Locally, the same plugins install with `/plugin install <name>@claude-plugins-official`.

### 3.9 GitHub settings (the founder)

1. Code security: CodeQL default setup on (Go, JavaScript/TypeScript, and GitHub Actions workflows where offered).
2. Secret scanning and push protection: check that both are on (they are on by default for new public repositories of personal accounts).
3. Dependabot alerts and security updates on (version updates already come from `dependabot.yml`).
4. Private vulnerability reporting on.
5. Actions, General: "Require actions to be pinned to a full-length commit SHA" on (every action already is).
6. When the new CI checks are stable, add them to the ruleset `main` as required checks (D-97 names the four current checks).

### 3.10 CI changes (Claude, in the tooling session)

`make secrets-scan` gains gitleaks at a pinned version; a zizmor step checks `.github/`; knip joins `pnpm check`. Every new tool has a pinned version and every new action is pinned to a commit SHA. Later wiring follows §2.7.

## 4. Workflow for each step (T4–T13)

| Phase | Session | What happens | Ends with |
|---|---|---|---|
| A. Plan | A new cloud session for the step; it starts from `main` after the previous step is merged | `/start <step>`; Claude reads the step's row in doc 06 and the documents and decisions it cites; brainstorming asks the founder only what the documents do not answer; writing-plans produces `docs/plans/T<n>-<name>.md` (tasks, tests, verification, exit check); `spec-reviewer` checks the plan against the documents | The founder approves the plan; `/handoff` (commit and push); `/clear` |
| B. Build | The same session, one task group per round | `/start <step>`; tasks in order, test first; `make check` for each task; `/simplify` for each task group; progress and evidence in the plan file | `/handoff` (commit and push); `/clear`; then the next round or phase |
| C. Review | The same session | `/start <step>`; `/code-review` (level per §2.3), `/security-review`, both subagents, claude-security "scan changes" where §2.2 lists it, `/verify`; each accepted finding fixed, with a test where behaviour changes; each rejected finding answered in the plan file | All findings closed; CI green; `/handoff`; `/clear` |
| D. Close | The same session | `/start <step>`; doc 06 status, doc 00 §0 and the affected documents updated; the plan file's lasting facts moved there (§7); Claude opens the pull request when the founder asks; the founder reviews and merges it | The founder's merge; the session is archived |

Where each step needs the most care:

| Step | Watch most closely | Extra |
|---|---|---|
| T4 | Job idempotency, logs without personal data, the event registry | knip in CI |
| T5 | Sessions, cookies, CSRF, CORS, Host validation, TOTP, Owner protection (D-41) | Subagent-driven build; claude-security scan; Playwright and axe in CI |
| T6 | Tenant isolation, slug rules | Isolation suite |
| T7 | Price-entry and label rules, allergen states | Tests over the rule tables |
| T8, T8a | Approval state machines, recorder ≠ approver, outdated translations | Subagent-driven build and claude-security scan (T8) |
| T9 | Upload validation, HEIC, quarantine, presigned uploads | Fuzzing; subagent-driven build; claude-security scan |
| T10 | Fidelity to the founder's screenshots; Indic fonts | Impeccable `audit` and `harden`; screenshot tests per language |
| T11 | Immutable baselines, fast updates isolated from drafts, rollback, cache headers | Subagent-driven build; claude-security scan |
| T12 | QR-4 budgets, QR-5 accessibility | Lighthouse CI; Chrome DevTools traces; claude-security scan |
| T13 | Alarms tested, no personal data in logs | Doc 09 §13 checklist |
| T14, T15 | Load, drills, gates with evidence | k6, Checkov, claude-security full scan; doc 12 |

## 5. Definition of Done

**Each task:** for a code change, a failing test was written first and now passes; `make check` passes, and for database changes `make migrate` and `make rlscheck` pass on the local stack; no new lint suppression without a one-line reason; the change is committed and pushed, and the plan file's progress is updated.

**Each step:** doc 06's exit check is met and its evidence (test names, CI run) is recorded in the plan file; migrations, OpenAPI, isolation and permission tests, domain events and documents are updated (doc 06 §1); every new dashboard screen has English and Kannada strings and the founder has reviewed the Kannada (D-28); the review phase is complete; CI is green; doc 00 §0 and doc 06 are updated.

## 6. Sessions without context loss

### 6.1 When to clear and when to start a new session

| Trigger | Action |
|---|---|
| A new step, after the previous step's pull request is merged | A new cloud session for the repository (it starts from `main` and names its own branch), then `/start <step>` |
| A new phase of the same step (plan → build → review → close) | `/handoff`, `/clear`, `/start <step>` in the same session |
| The next task group of a build when `/context` shows the window more than about half used (a working rule, not an official figure) | `/handoff`, `/clear`, `/start <step>` |
| An automatic compaction in the middle of a task | Finish the task, then `/handoff`, `/clear`, `/start <step>` |
| The session went down a wrong path | Ask Claude to record in the plan file what failed and why, then `/clear` and `/start <step>`, and re-prompt with what was learned. In a local terminal, `/rewind` (Esc Esc) returns to the last good point instead |
| A side question | A subagent, so that only the answer enters the context |
| The session sat idle and its machine was reclaimed | Open the same session and type; a fresh machine starts and pushed work is safe; then `/start <step>` |
| Unrelated work | A separate cloud session |

Anthropic's guidance behind these rules: a new task gets a new session; rewinding beats correcting in place; `/clear` with a written brief keeps exactly what was chosen as relevant, while a compaction summary can drop details because the model is "at its least intelligent point when compacting"; a subagent suits work whose conclusion is all that matters.

### 6.2 Start

At the start of each phase, run `/start <step>`, read the summary, correct it if needed, then say go. The SessionStart hook, which also runs after `/clear`, and the plan file make every start the same.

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

Use the default model. Set `/effort high` for the plan and review phases of T5, T8, T9, T11 and T12, and medium otherwise; the founder chooses the highest levels only for a specific hard problem. Subagent-driven builds, multi-agent reviews and claude-security scans use much more of the plan's usage than inline work, which is why §2.1 and §2.2 reserve them for the critical steps.

### 6.7 The next sessions

1. The founder merges the current documentation branch into `main`, so that new sessions see this document.
2. AWS session (doc 00 §0): the P7–P10 and V1 evidence, then the first `tofu apply` by the founder.
3. Tooling session: §3 and the dry run of §11; the founder merges its pull request and archives the session.
4. One session per step: T4, then T5 and so on, each started after the previous step is merged.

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

## 9. Supply-chain safety for AI tooling

1. Prefer Anthropic's official marketplace: it pins third-party plugins to a specific commit.
2. Before installing anything else, read every `SKILL.md`, hook, script and MCP configuration; check the licence and recent activity; pin a version or commit. For cloud sessions, copy reviewed files into the repository, so that later changes arrive as diffs the founder reviews.
3. Hooks run without model approval: review each one and keep the total small.
4. Pin MCP server versions in `.mcp.json`; never `@latest`.
5. Turn off telemetry and usage statistics where a tool offers it.
6. Pin every GitHub Action to a full commit SHA and turn on the repository setting that enforces it. In March 2026 attackers force-pushed the version tags of a widely used security scanner's actions (Trivy) to credential-stealing code; a commit pin is not affected by a moved tag.
7. No AI agent with secrets runs on pull requests from forks. If an AI reviewer in GitHub Actions is added later (claude-code-action), keep its defaults (only users with write access trigger it; pull requests from forks are skipped), give it minimal permissions, and keep the Actions setting that requires approval for external contributors (P9).
8. Read the changelog before each plugin update; update third-party tools deliberately, never automatically.

## 10. Maintenance after launch

| Cadence | Work |
|---|---|
| Weekly | Dependabot pull requests: a fresh session reviews each one (`/code-review`, release notes), CI must be green, the founder merges; triage CodeQL, secret-scanning and govulncheck alerts |
| Monthly | claude-security "scan codebase"; audit `CLAUDE.md` and the rules (`/doctor prompt-audit`; remove stale lines); review plugin and MCP versions; sweep unused code (knip, golangci-lint) |
| Each bug or incident | A GitHub Issue (D-68); systematic-debugging; a failing regression test first, then the fix; `/handoff` |
| Quarterly | Repeat this tool review; remove tools that are no longer used |

## 11. Setup order

1. The founder changes the GitHub settings (§3.9).
2. The founder adds the account plugins (§3.8) and disables unrelated ones for development sessions.
3. Tooling session: Claude writes and tests the setup script (§3.7); the founder approves saving it.
4. Same session: the repository files (§3.1–3.6), the Impeccable project install after review, `.mcp.json` and the CI changes (§3.10); `make check` and CI green; the founder reviews the pull request.
5. Dry run: one small T4 task through plan, build, review and handoff, with `/clear` and `/start` between the phases; adjust the rules from what it shows.
6. The founder authorizes T4 (register §2.4).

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
- Subagents: https://code.claude.com/docs/en/sub-agents
- Skills: https://code.claude.com/docs/en/skills
- Plugins: https://code.claude.com/docs/en/discover-plugins
- Commands (`/clear`, `/resume`, `/goal`, `/code-review`, `/simplify`, `/verify`): https://code.claude.com/docs/en/commands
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
| [bridgecrewio/checkov](https://github.com/bridgecrewio/checkov) | Apache-2.0 | 9.2K | 2026-12-13 | T14 |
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
- Trivy actions compromise (March 2026): https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23
- claude-code-action security model: https://github.com/anthropics/claude-code-action/blob/main/docs/security.md
- Prompt injection in AI workflows on GitHub (2026-06-05): https://www.microsoft.com/en-us/security/blog/2026/06/05/securing-ci-cd-in-agentic-world-claude-code-github-action-case/
