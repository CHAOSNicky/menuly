---
name: handoff
description: Write the handoff for the current Menuly phase into the step's plan file, then commit and push, so that /clear loses nothing.
disable-model-invocation: true
---

Write the handoff for the current phase. Report only what actually happened.

1. Find the step's plan file in `docs/plans/`. Rewrite its `Handoff` section (replace, do not append) with:
   - **Goal** of the step, one line.
   - **Status:** tasks done with commit hashes; the current task and its state.
   - **Files changed** in this phase.
   - **Decisions made** and **questions for the founder**.
   - **Commands and tests run** with their real results, or "not run".
   - **Review results** and open findings.
   - **Open issues and known limits.**
   - **Traps found.**
   - **Lessons** that should become a rule, a test or a `REVIEW.md` line (doc 13 §8); the founder approves rule changes.
   - **Next action**, one line.
2. Update the plan file's progress table.
3. At a step boundary only, update `docs/00-handover.md` §0.
4. Commit (`docs: handoff <step> <phase>`) and push to the session's branch. Show the push result. Remind the founder to `/clear`, then `/start <step>`.
