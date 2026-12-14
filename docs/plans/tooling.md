# Tooling session — plan (approved 2026-12-14)

**Status:** approved by the founder on 2026-12-14; this file is the session's plan (doc 13 §11 step 4.3). It is deleted at handoff, its lasting facts moved to doc 00 §0.

Date: 2026-12-14. Session branch: `claude/blissful-fermi-3pwu0n` (tree identical to `main` @ c31a925).
Source: doc 13 §3 and §11. Claude Code 2.1.346.

---

## A. Audit (read only)

### A.1 Preconditions of §11

| Item | State | Evidence |
|---|---|---|
| 11.1 Doc branch merged | **Done** | PR #4 merged 2026-12-14; `git diff HEAD origin/main` empty |
| 11.2 GitHub settings (§3.9 items 1–5) | **Done (items 1–4), item 5 not checked** | Re-checked after resume: CodeQL default setup `configured` (actions, go, javascript-typescript); secret scanning and push protection `enabled`; Dependabot security updates `enabled`; private vulnerability reporting `enabled`. Item 5 (require SHA-pinned actions) and Dependabot alerts: the session proxy refuses those API paths |
| 11.3 Account plugins (§3.8) | **Done; unrelated plugins still on** | Loaded: superpowers 7.1.0, security-guidance 2.0.25, claude-security 0.13.1, gopls-lsp 1.0.0, typescript-lsp 1.0.0. Still enabled: caveman 5.1.0, exa, firecrawl, remotion (caveman injects SessionStart and UserPromptSubmit hooks into every session) |
| Ruleset `main` | Matches doc 00 | Four required checks, PR required, no force push, no deletion |

### A.2 Repository against §3

| §3 item | Exists? |
|---|---|
| 3.1 `CLAUDE.md` | No |
| 3.2 `.claude/rules/*.md` | No (`.claude/` absent) |
| 3.3 `REVIEW.md` | No |
| 3.4 subagents | No |
| 3.5 skills `/start`, `/handoff` | No |
| 3.6 `.claude/settings.json` (hooks, permissions) | No |
| 3.7 setup script | No (`has_setup_script: false` on environment `menuly`) |
| `.mcp.json` (Chrome DevTools MCP) | No |
| `docs/plans/` | No |
| 3.10 CI: gitleaks in `secrets-scan` | No (PEM `git grep` only) |
| 3.10 CI: knip in `pnpm check` | No |
| 3.10 CI: `security.yml` (zizmor, `pnpm audit`, Checkov) | No |
| Kept as-is per §2.2 | Present: golangci-lint v2.16.0 (via `go run`), govulncheck v1.11.0, Dependabot (5 ecosystems, 3-day cooldown), pnpm `minimumReleaseAge: 1440`, `onlyBuiltDependencies: [esbuild]`, all actions SHA-pinned, `persist-credentials: false` |

Baseline: CI on `main` green (all four checks). `pnpm audit`: no known vulnerabilities. Local `make check`: passes (A.5).

### A.3 Cloud container (environment `menuly`, limited network + package registries)

| Tool | State | Doc 13 §3.7 says |
|---|---|---|
| Go | 1.24.7 on PATH; `GOTOOLCHAIN` in Makefile fetches go1.27.5 from proxy.golang.org (works) | ✓ |
| Node | **22.23.5**; repo wants 24 (`.nvmrc`, CI) | ✓ install Node 24 |
| pnpm | 10.28.0 (matches `packageManager`) | ✓ |
| Docker | 29.9.3 | ✓ |
| golangci-lint | 2.5.0 on PATH, unused (Makefile runs v2.16.0) | ✓ |
| Python / uv | 3.13.18 / 0.11.32 (security-guidance needs Python ≥ 3.8 ✓) | not mentioned |
| Chromium | Present at `/opt/pw-browsers/chromium-1243/chrome-linux64/`, **not on PATH** | "pre-installed Chromium" — true, but MCP needs the path (see B.6) |
| gopls, typescript-language-server, tofu, shellcheck | Missing | ✓ install |
| gitleaks, zizmor, checkov, caddy | Missing | not listed in §3.7; needed for hooks / local parity |

All sources reachable from this network: proxy.golang.org, registry.npmjs.org, pypi.org, nodejs.org, github.com releases, Ubuntu apt.

### A.4 Corrections to doc 13 found in the audit

1. **§3.9 item 2** says secret scanning and push protection are on by default for new public repositories. On this repository both were **off** at the first check (since turned on). Doc wording: "turn on", not "check".
2. **§2.3 `/verify`**: still not offered in this cloud session; `/run` is. Recommendation: no `verify` recipe saved; the review phase uses `/run` (founder can switch later).
3. **§3.6 hook 2 / gitleaks**: a history scan (`gitleaks git`) does not see staged, uncommitted content, so a PreToolUse hook on `git commit` would miss the secret it is meant to catch. `secrets-scan` needs both modes: history and `--staged`. Known limit to document: a single command like `git add -A && git commit` stages after the hook ran; the hook therefore runs `git add`-style staging check on the working tree too (B.4).
4. **§3.7** omits gitleaks, zizmor, checkov and caddy; without them the Stop hook and `make infra-check` cannot run locally. Proposed additions below.
5. **Release age vs. latest**: knip 6.56.0 and impeccable 4.13.14 are < 1 day old and pnpm (`minimumReleaseAge: 1440`) would refuse them. Pins below are the newest versions older than one day; re-checked at build time.
6. **§2.5 Chrome DevTools MCP** "uses the pre-installed Chromium": only with `--executablePath`, which differs between cloud and local machines → small wrapper script (B.6).
7. Doc 00 §0 names `claude/awesome-sagan-zkbsm5` as the working branch; cloud sessions now get their own branch. Fixed in the handoff (§11 step 6).
8. New CI job names must stay short: GitHub truncates long check names (the `infra` check already appears truncated with "..." in the ruleset).

### A.5 Local `make check` baseline

`make check` passes (exit 0), run 2026-12-14 in this container: secrets-scan clean; golangci-lint 0 issues in both Go modules; all Go tests pass with `-race`; front end format, lint, typecheck, 3/3 Vitest files, OpenAPI lint, error pages and build pass. `make infra-check` **not run** (no tofu or shellcheck here).

---

## B. Proposal

Every file is short and Menuly-specific; links to design docs instead of copying. Versions are the newest ≥ 1 day old on 2026-12-14.

### B.1 Pinned versions

| Tool | Version | Source | Used by |
|---|---|---|---|
| Node | 24.24.0 | nodejs.org tarball, checksum verified | setup script |
| gopls | v0.25.0 | `go install` | setup script (gopls-lsp) |
| typescript-language-server | 6.1.0 (+ repo's TypeScript) | npm global | setup script (typescript-lsp) |
| OpenTofu | 1.11.14 (matches CI `~1.11.0`) | GitHub release, checksum verified | setup script |
| ShellCheck | Ubuntu 24.04 apt package | apt | setup script |
| Caddy | version from `infra/scripts/build-release.sh` | `go install` (same as CI) | setup script |
| gitleaks | v8.30.1 | `go run github.com/zricethezav/gitleaks/v8@v8.30.1` (Makefile pattern, like golangci-lint) | Makefile, CI, hook |
| knip | 6.55.0 | root devDependency (lockfile) | `pnpm check` |
| zizmor | 1.33.1 | `pipx run zizmor==1.33.1` in CI (pipx preinstalled on ubuntu-24.04); `uv tool install` in setup script | `security.yml` |
| Checkov | 3.4.15 (or newest ≥ 1 day at build) | `pipx run --spec checkov==… checkov` | `security.yml` |
| chrome-devtools-mcp | 1.16.0 | `npx -y chrome-devtools-mcp@1.16.0` | `.mcp.json` |
| impeccable | 4.13.11 (newest ≥ 1 day; re-checked) | npm, read before install | project skills |

No new GitHub Actions: CI uses pipx/`go run`/pnpm already available, so nothing new to SHA-pin.

### B.2 Repository files

| Path | Content (per doc 13) | Est. lines |
|---|---|---|
| `CLAUDE.md` | §3.1 items 1–8; Superpowers settings table of §2.1; `/run` instead of `/verify` | ≤ 150 |
| `.claude/rules/backend.md` | §3.2 row; `paths: services/api/**, infra/ops/**` | ≤ 60 |
| `.claude/rules/frontend.md` | §3.2 row; `apps/**, packages/**` | ≤ 60 |
| `.claude/rules/testing.md` | §3.2 row; test-file globs | ≤ 60 |
| `.claude/rules/security.md` | §3.2 row | ≤ 60 |
| `.claude/rules/infra.md` | §3.2 row | ≤ 60 |
| `.claude/rules/docs.md` | §3.2 row | ≤ 40 |
| `REVIEW.md` | §3.3 | ≤ 50 |
| `.claude/agents/security-reviewer.md` | §3.4; `tools: Read, Grep, Glob`; `model: inherit`; `effort: high`; infra section of §2.6 | ≤ 80 |
| `.claude/agents/spec-reviewer.md` | §3.4 incl. the five named invariants | ≤ 80 |
| `.claude/skills/start/SKILL.md` | §3.5; `disable-model-invocation: true` | ≤ 50 |
| `.claude/skills/handoff/SKILL.md` | §3.5; `disable-model-invocation: true` | ≤ 50 |
| `.claude/settings.json` | hooks (B.4), permissions (B.5), `env: { SUPERPOWERS_DISABLE_TELEMETRY: "1" }` | — |
| `.claude/hooks/session-start.sh` | §3.6 hook 1 | ≤ 30 |
| `.claude/hooks/guard.sh` | §3.6 hook 2 (reads tool input JSON on stdin with `jq`/python) | ≤ 80 |
| `.claude/hooks/stop-check.sh` | §3.6 hook 3, honours `stop_hook_active` | ≤ 60 |
| `.mcp.json` + `scripts/chrome-devtools-mcp.sh` | B.6 | ≤ 20 |
| `.impeccable/config.json` + Impeccable project skills | `"telemetry": false`; installed only after reading its files; its edit hook **not** enabled until reviewed separately | — |
| `docs/plans/tooling.md` | This proposal as approved (deleted at handoff) | — |

`.gitignore`: add `CLAUDE.local.md` and `.claude/settings.local.json`.
`.prettierignore`: unchanged (Prettier formats the new Markdown/JSON).

### B.3 Makefile and CI (§3.10)

- `Makefile`: `GITLEAKS_VERSION := v8.30.1`; `secrets-scan` = existing PEM grep **+** `gitleaks git --redact --no-banner` (full history; repo is small and public) **+** `gitleaks git --pre-commit --staged --redact` (no-op in CI). New `security-check` target: zizmor, `pnpm audit`, Checkov (so local = CI).
- `package.json`: `knip` devDependency, `"knip": "knip"` script, appended to `check`; `knip.json` only if the default config reports false positives.
- `ci.yml`: unchanged except it picks up the new `secrets-scan` and `pnpm check` (gitleaks needs `fetch-depth: 0` on the Go job's checkout for the history scan).
- **New `.github/workflows/security.yml`**: `on: pull_request, push: main, schedule: weekly (Mon 03:17 UTC), workflow_dispatch`; no path filters; `permissions: contents: read`; checkout `persist-credentials: false` with existing pinned SHAs. Three jobs with short names: `zizmor`, `pnpm audit`, `Checkov`. Checkov's findings fixed or skipped in-line with a reason, in this session (scan only reads `infra/`).
- Browser-test workflow: not now (T5).

### B.4 Hooks (`.claude/settings.json`)

1. **SessionStart** (`startup|resume|clear|compact`): branch, last commit, `git status --short`, pointer to doc 00 §0 and the newest `docs/plans/*.md`. < 1 s.
2. **PreToolUse `Bash`** guard: deny (exit 2 with reason) for `tofu|terraform apply|destroy|import|state …`, any `aws `, `gh workflow run|gh api …/dispatches` on release/deploy, `git push` with `-f|--force|--force-with-lease|+ref`, `git reset --hard`, `git clean -f`, `git checkout -- .`, `git restore .`, `rm -rf` of `/`, `~`, `.`, or a top-level repo folder. On `git commit`: runs `make -s secrets-scan` plus a gitleaks scan of unstaged working-tree changes (covers `git add -A && git commit`); blocks on failure.
3. **Stop**: changed files only (`git diff --name-only` + untracked): `gofmt -l`/`goimports` for Go, `prettier --check` for TS/CSS/JSON/MD, gitleaks on the diff. Blocks once; lets through when `stop_hook_active` is true; prints "not run" for any check whose tool is missing.

### B.5 Permissions

- `deny`: `Read(./.env)`, `Read(./.env.*)` except example, `Edit(./.env*)`, `Read/Edit(./dev/seaweedfs/s3.json)`, `Read(**/*.pem)`, `Read(**/*.key)`, `Bash(tofu apply:*)`, `Bash(tofu destroy:*)`, `Bash(tofu import:*)`, `Bash(git push --force:*)`, `Bash(git push -f:*)`, `Bash(gh pr merge:*)`, `Bash(gh api */merge*)`.
- `ask`: `Edit(./.github/workflows/**)`, `Edit(./infra/**)`, `Edit(./.claude/**)`, plus `Write(...)` for the same paths.
- Note: in this tooling session those `ask` rules will prompt the founder for each `.claude/` and workflow edit once they are committed. I add `settings.json` **last** among the `.claude/` files to avoid prompts during the build.

### B.6 Chrome DevTools MCP

`.mcp.json` → `scripts/chrome-devtools-mcp.sh`, which runs `npx -y chrome-devtools-mcp@1.16.0 --no-usage-statistics --no-performance-crux --headless --isolated`, adding `--executablePath /opt/pw-browsers/chromium-1243/chrome-linux64/chrome --chromeArg=--no-sandbox` only when that file exists (cloud), so local machines use their own Chrome.

### B.7 Cloud setup script (saved to environment `menuly` only after you approve its exact text)

Installs Node 24.24.0, gopls, typescript-language-server, OpenTofu 1.11.14, ShellCheck, Caddy, zizmor; warms `go mod download` (both modules), `go run` caches for golangci-lint/govulncheck/gitleaks, and `pnpm install --frozen-lockfile`. Every step guarded with `if [ -d menuly ]`. Each command run and timed here first; target < 5 min total.

### B.8 Validation (§11 step 4.5) — as in doc 13, plus

- Guard hook: show a blocked `git reset --hard` and a blocked `tofu apply` (no tofu needed — blocked before it runs).
- Commit hook: a dummy AWS-style key in an untracked file, staged, commit blocked; file deleted, never committed.
- Stop hook: an unformatted Go file → blocked once → fixed.
- Rules: open a file under `services/api/` and show `backend.md` loaded.
- CI: `security.yml` jobs and the changed `ci.yml` run on the PR (needs you to ask for the PR).
- Dry run of plan → build → review → handoff on one tooling task, with `/clear` and `/start tooling` between (you type `/clear`).

### B.9 For the founder (cannot be done from this session)

1. Confirm §3.9 item 5 (Actions: require full-length SHA pinning) and Dependabot alerts; the proxy blocks me from checking.
2. Disable caveman, exa, firecrawl, remotion for Menuly work (§11.3).
3. Approve the setup script prompt when I save it.
4. After merge: add the `security.yml` checks (`zizmor`, `pnpm audit`, `Checkov`) to the ruleset.

### B.10 Order of work (each a commit + push)

1. `docs/plans/tooling.md` (approved proposal).
2. Setup script tested here; saved after your approval.
3. `CLAUDE.md`, `REVIEW.md`, rules.
4. Subagents, skills.
5. Hooks + `settings.json`.
6. Makefile/gitleaks, knip, `security.yml`, Checkov fixes.
7. `.mcp.json`, Impeccable (after reading it).
8. Validation, dry run, handoff (doc 00 §0 updated; plan file deleted; doc 13 corrections A.4 applied).


---

## C. Progress

| # | Task | State |
|---|---|---|
| 1 | Plan file | done `b2c9a00` |
| 2 | Setup script | saved to environment `menuly` (tested here: 1 min 50 s); hosts `registry.opentofu.org` and `vuln.go.dev` added. Unproven until a fresh container runs it |
| 3 | `CLAUDE.md`, `REVIEW.md`, rules | done `b1a0695` |
| 4 | Subagents, skills | done `87b3900` |
| 5 | Hooks, `settings.json` | done `68f8bbf` |
| 6 | gitleaks, knip, `security.yml`, Checkov | done `36b3ad1`, `71f69f7`, `90021b9` |
| 7 | `.mcp.json` | done `18d149e`. Impeccable **not installed**: its skills download from `impeccable.style`, which the network does not allow; the founder decides |
| 8 | Validation, dry run, handoff | in progress |

## D. Handoff

- **Goal:** set up the development tooling of doc 13 §3 before T4.
- **Decisions:** Checkov: 2 fixes (default security group with no rules; `ebs_optimized`) and 28 findings skipped in the code with reasons (founder approved 2026-12-14). zizmor's Dependabot cooldown audit set to the decided 3 days (D-76). Two gitleaks false positives in deleted files listed in `.gitleaksignore`.
- **Evidence (run in this session):**
  - `make check`, `make infra-check` and `pnpm knip` pass; `make go-vuln`: no vulnerabilities; `make security-check`: zizmor no findings, `pnpm audit` none, Checkov 251 passed, 0 failed, 29 skipped (the port note covers 80 and 443).
  - Guard hook, 31 sample commands: blocks OpenTofu apply and state changes, AWS CLI calls, Release and Deploy dispatch, force pushes, `git reset --hard`, `git clean -f`, `git checkout -- .`, `git checkout .`, `git restore .`, `git stash drop`, recursive deletion of top-level folders; allows `tofu plan`, a normal push, `git reset --soft`, `rm -rf node_modules`. Live in this session: an AWS CLI call was blocked.
  - Commit guard: a fake GitHub token, untracked (`git add -A && git commit`) and staged, blocked both times; the file was deleted and never committed.
  - Stop hook: an unformatted Go file and an unformatted TypeScript file each blocked once with the diff; a second run with `stop_hook_active` let the stop through; a clean tree passed in 1.4 s.
  - Rules: reading `services/api/internal/health/health.go` loaded `backend.md` and `security.md`; editing this file loaded `docs.md`.
  - Subagents `security-reviewer` and `spec-reviewer` are listed as agent types.
  - Chrome DevTools MCP started through `scripts/chrome-devtools-mcp.sh` and opened a page in the pre-installed Chromium.
- **Not run:** the `security.yml` jobs and the changed `ci.yml` jobs (CI runs only on pull requests and pushes to `main`); the setup script in a fresh container; the plan, build, review and handoff dry run with `/clear` and `/start tooling` (needs the founder to type `/clear`); `/start` and `/handoff` (founder-typed only).
- **Open for the founder:** Impeccable deferred to T10 by the founder (reminder in doc 00 §0, next step 6); confirm §3.9 item 5 and Dependabot alerts; disable caveman, exa, firecrawl and remotion; after the merge, add `zizmor`, `pnpm audit` and `Checkov` to the ruleset.
- **Traps found:** the guard reads the whole command line, so a heredoc whose text contains a blocked command in backticks is blocked too; write such text with the Edit tool.
- **Known limits:** the guard and deny rules are pattern matches, not isolation. `make go-vuln` and `make infra-check` need the two added hosts.
- **Next action:** a pull request when the founder asks; check the new CI jobs; then the dry run and the final handoff (doc 13 corrections, doc 00 §0, this file deleted).
