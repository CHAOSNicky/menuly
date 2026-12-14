#!/usr/bin/env bash
# SessionStart hook (doc 13 §3.6): the state a new or cleared context needs.
# Its output enters Claude's context; it changes nothing.
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
echo "Menuly session state"
echo "- branch: $(git branch --show-current 2>/dev/null)"
echo "- last commit: $(git log -1 --format='%h %s' 2>/dev/null)"
changes=$(git status --short 2>/dev/null | head -20)
if [ -n "$changes" ]; then
  echo "- uncommitted changes (never discard them; the founder decides):"
  printf '%s\n' "$changes" | sed 's/^/    /'
else
  echo "- working tree clean"
fi
plan=""
for f in docs/plans/*.md; do
  if [ -f "$f" ] && { [ -z "$plan" ] || [ "$f" -nt "$plan" ]; }; then plan=$f; fi
done
echo "- current state: docs/00-handover.md §0; active plan file: ${plan:-none}"
echo "- start each phase with /start <step>; end it with /handoff, a push and /clear"
