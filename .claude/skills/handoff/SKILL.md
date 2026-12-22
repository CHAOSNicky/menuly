---
name: handoff
description: Save the state of the current Menuly task in its plan file, then commit and push, so that /clear loses nothing.
disable-model-invocation: true
---

Save the state of the current task. Record only what actually happened.

1. Find the task's plan file: `docs/plans/<plan file>` from the "Task names" table of `docs/STATUS.md`.
2. Rewrite the `## Now` block at the top of the file, directly under its title (replace it, never append). At most 15 lines:
   - **Done:** what is finished.
   - **In progress:** the phase and the open task, with its state.
   - **Questions for the founder:** or "none".
   - **Traps:** what would cost the next session time.
   - **Next action:** one line, with the next build task's model and effort.
3. Put test results ("not run" where a check was not run), review findings and proposed rules (doc 13 §8) under `## Evidence` at the end of the file, not in the reply.
4. When the task is finished: update `docs/STATUS.md`; move each lasting fact, known limit and item for a later task to the document that owns it (limits and later work: `docs/06-implementation-plan.md`); then delete the plan file. Git keeps it.
5. Commit together with any uncommitted work of this task and push to the session's branch. If the push fails, say so under "Needs you".
6. Reply with the five-line report of `CLAUDE.md` ("Reports to the founder"). The reply begins with "Done:" and ends with the "Checks:" line; no introduction. In "Next", the command to type is `/clear`, then `/start <task name>`.
