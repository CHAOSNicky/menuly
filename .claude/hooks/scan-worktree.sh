#!/usr/bin/env bash
# gitleaks over changes not yet staged and untracked files, so that
# `git add -A && git commit` cannot slip a secret past the commit guard
# (make secrets-scan covers history and staged changes).
set -euo pipefail
cd "${CLAUDE_PROJECT_DIR:-.}"
GOTOOLCHAIN="go$(sed -n 's/^go //p' services/api/go.mod)"
export GOTOOLCHAIN
gitleaks=(go run github.com/zricethezav/gitleaks/v8@v8.30.1)
"${gitleaks[@]}" git --pre-commit --redact --no-banner --log-level warn .
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git ls-files -o --exclude-standard -z | xargs -0 -r cp --parents -t "$tmp" 2>/dev/null || true
"${gitleaks[@]}" dir --redact --no-banner --log-level warn "$tmp"
