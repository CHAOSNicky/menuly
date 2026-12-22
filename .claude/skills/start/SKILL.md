---
name: start
description: Show where Menuly stands, or start or resume one task from the repository's written state. Usage /start, or /start <task name>, for example /start Photos.
disable-model-invocation: true
argument-hint: "[task name]"
---

Task name given: "$ARGUMENTS". Read only; change nothing.

## No task name

Read `docs/STATUS.md` and nothing else. Reply in at most ten short lines: the finished tasks, the current task, the next tasks with the command to type for the first of them. Then stop. This list replaces the five-line report.

## A task name

1. Read `docs/STATUS.md`. Match the name against its "Task names" table, ignoring case; the table gives the plan file. If nothing matches, show the closest names and stop.
2. Read the task's row in `docs/06-implementation-plan.md` §1 (`grep '^| \*\*<name>\*\*'`), not the whole document. A task outside the roadmap has only its lines in `docs/STATUS.md`.
3. If the plan file exists, read only its "Now" block: from `## Now` to the next `##` heading. No plan file means the task has not started: the phase is Plan.
4. Run `git status --short`, `git branch --show-current` and `git log --oneline -1`. Report uncommitted work under "Needs you"; never discard, reset, overwrite or commit it.
5. Compare the session's model and effort (`get_session`: `session_context.model` and the effort, where shown) with the phase:

   | Task                                           | Plan         | Build                          | Review and close |
   | ---------------------------------------------- | ------------ | ------------------------------ | ---------------- |
   | Login and roles, Approvals, Photos, Publishing | Opus, high   | Opus, medium                   | Opus, high       |
   | Public menu and QR                             | Opus, high   | Sonnet, the next task's effort | Opus, high       |
   | Every other task                               | Opus, medium | Sonnet, the next task's effort | Opus, medium     |

   The "Now" block names the next build task's effort. In the first row the session stays on Opus and that effort is for the Sonnet implementer subagents, so a build task that names Sonnet is no conflict. Only when the model or effort is wrong, put one line before the report with the commands to type: `/model <model>`, `/effort <level>`, `/start <task name>`. If the effort cannot be read, do not guess and do not mention it.

6. Reply with the five-line report of `CLAUDE.md` ("Reports to the founder"). The reply begins with "Done:" (or with the line of step 5) and ends with the "Checks:" line; no introduction. "Checks" is what the "Now" block records, or "not run".
7. Wait for the founder's go.
