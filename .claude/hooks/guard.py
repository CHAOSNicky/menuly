#!/usr/bin/env python3
"""PreToolUse guard for Bash commands (doc 13 §3.6).

Blocks commands that change infrastructure or AWS, start the Release or
Deploy workflows, force-push, discard uncommitted work or delete a
top-level folder. On `git commit` it runs the secrets scan (history and
staged changes) and scan-worktree.sh (uncommitted files), and blocks the
commit if either fails. A guardrail, not isolation: a disguised command can
slip past a pattern; the real controls are that no secrets or AWS
credentials exist here and the founder approves every merge and deploy.
"""
import json
import os
import re
import subprocess
import sys

TOP = r"(apps|services|infra|docs|scripts|dev|static|packages|\.git|\.github|\.claude)"
START = r"(?:^|[;&|({]|\$\(|`|\b(?:then|do|else|sudo|env|xargs|exec|time|nohup|quiet\.sh)\b)\s*"
RULES = [
    (START + r"(tofu|terraform)\s+(\S+\s+)*(apply|destroy|import|taint|untaint|force-unlock)\b",
     "OpenTofu apply, destroy, import and state changes are for the founder only"),
    (START + r"(tofu|terraform)\s+(\S+\s+)*state\s+(rm|mv|push|replace-provider)\b",
     "OpenTofu state changes are for the founder only"),
    (START + r"aws\s", "no AWS commands: sessions hold no AWS access"),
    (r"\bgh\s+(workflow\s+run|api\s+\S*dispatches)[^;&|]*\b(release|deploy)", "the Release and Deploy workflows are started by the founder"),
    (r"\bgit\s+push\b[^;&|]*(\s-f\b|\s--force\b|\s--force-with-lease\b|\s--force-if-includes\b|\s\+\S)", "no force push"),
    (r"\bgit\s+reset\b[^;&|]*--hard\b", "git reset --hard discards uncommitted work"),
    (r"\bgit\s+clean\b[^;&|]*\s-[a-zA-Z]*f", "git clean -f deletes untracked work"),
    (r"\bgit\s+checkout\s+(\S+\s+)*--\s+\.(\s|$|[;&|])", "git checkout -- . discards uncommitted work"),
    (r"\bgit\s+checkout\s+(-f|--force)\b", "git checkout --force discards uncommitted work"),
    (r"\bgit\s+restore(?![^;&|]*--staged(?![^;&|]*--worktree))[^;&|]*\s\.(\s|$|[;&|])", "git restore . discards uncommitted work"),
    (r"\bgit\s+checkout\s+\.(\s|$|[;&|])", "git checkout . discards uncommitted work"),
    (r"\bgit\s+stash\s+(drop|clear)\b", "dropping a stash discards work"),
    (r"\brm\s+(-\S+\s+)*-\S*[rR]\S*\s+(-\S+\s+)*(\S+\s+)*(/|~|\$HOME|\.|\./|\*|(\./)?" + TOP + r"/?|/home/user/menuly(/" + TOP + r")?/?)(\s|$|[;&|])",
     "no recursive deletion of the repository, a top-level folder, / or ~"),
]
COMMIT = re.compile(r"\bgit\s+(-C\s+\S+\s+)?commit\b")


def block(reason: str) -> None:
    print(f"Blocked by .claude/hooks/guard.py: {reason}. Ask the founder.", file=sys.stderr)
    sys.exit(2)


def main() -> None:
    try:
        data = json.load(sys.stdin)
    except json.JSONDecodeError:
        return
    cmd = (data.get("tool_input") or {}).get("command") or ""
    for pattern, reason in RULES:
        if re.search(pattern, cmd, re.IGNORECASE if "release" in pattern else 0):
            block(reason)
    if COMMIT.search(cmd):
        root = os.environ.get("CLAUDE_PROJECT_DIR") or "."
        scan = subprocess.run(["make", "-s", "secrets-scan"], cwd=root, capture_output=True, text=True)
        extra = subprocess.run([os.path.join(root, ".claude/hooks/scan-worktree.sh")], cwd=root, capture_output=True, text=True)
        if scan.returncode != 0 or extra.returncode != 0:
            print((scan.stdout + scan.stderr + extra.stdout + extra.stderr)[-3000:], file=sys.stderr)
            block("the secrets scan failed; remove the secret before committing")


if __name__ == "__main__":
    main()
