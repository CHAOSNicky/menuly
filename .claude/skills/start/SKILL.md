---
name: start
description: Start or resume a phase of a Menuly step from the repository's written state. Usage /start <step>, for example /start T5 or /start tooling.
disable-model-invocation: true
argument-hint: <step>
---

Resume step `$ARGUMENTS` from the written state. Read only; change nothing.

1. Read `docs/STATUS.md`, `docs/00-handover.md` §0, the step's row in `docs/06-implementation-plan.md` (skip for `tooling`), and the step's plan file in `docs/plans/` if it exists: its Handoff section and the next open task.
2. Run `git status --short`, `git branch --show-current`, `git log --oneline -5`, and check the CI result of the last pushed commit: `gh api repos/{owner}/{repo}/commits/$(git rev-parse HEAD)/check-runs --jq '.check_runs[]|[.name,.conclusion]|@tsv'`.
3. Never discard, reset, overwrite or commit existing changes. Report uncommitted work; the founder decides.
4. Reply in at most ten lines:
   - done (with commit hashes) and not done;
   - blockers and open questions for the founder;
   - the next task;
   - uncommitted changes, branch, CI state;
   - the model and effort this phase needs (doc 13 §6.6): build on Sonnet at the effort the next task names in the plan file (`high` or `medium`), except T5, T8, T9, T11, which build on Opus at `medium` with Sonnet implementer subagents at each task's effort; plan and review on Opus at `high` for T5, T8, T9, T11, T12 and `medium` otherwise; close on Opus at `medium`. Then the model the session runs on (from `get_session`: `session_context.model`). If it differs from what the phase needs, start the reply with a warning naming the commands to type: `/clear`, `/model <model>`, `/effort <level>`, `/start <step>`.
5. Then wait for the founder's go.
