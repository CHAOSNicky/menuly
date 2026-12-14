#!/usr/bin/env bash
# Stop hook (doc 13 §3.6): fast checks of the changed files only, never the
# full tests. Blocks the stop once so Claude fixes the problem; when the
# hook runs again after such a block (stop_hook_active) it lets the stop
# through, so it cannot loop. A check that could not run says "not run".
input=$(cat)
if printf '%s' "$input" | grep -q '"stop_hook_active"[[:space:]]*:[[:space:]]*true'; then exit 0; fi
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
mapfile -t files < <({ git diff --name-only HEAD 2>/dev/null; git ls-files -o --exclude-standard; } | sort -u | while read -r f; do [ -f "$f" ] && echo "$f"; done)
[ ${#files[@]} -eq 0 ] && exit 0
problems="" notrun=""
GOTOOLCHAIN="go$(sed -n 's/^go //p' services/api/go.mod)"
export GOTOOLCHAIN

# Go: the formatters golangci-lint is configured with (gofmt, goimports).
for mod in services/api infra/ops; do
  gofiles=()
  for f in "${files[@]}"; do [[ $f == $mod/*.go ]] && gofiles+=("${f#"$mod"/}"); done
  [ ${#gofiles[@]} -eq 0 ] && continue
  if out=$(cd "$mod" && timeout 90 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 fmt --diff "${gofiles[@]}" 2>&1); then :
  elif [ -n "$out" ] && [[ $out == *"@@"* ]]; then problems+=$'\n'"Go formatting ($mod): run golangci-lint fmt"$'\n'"${out:0:1500}"
  else notrun+=" go-format($mod)"; fi
done

# Prettier for TypeScript, JavaScript, CSS, JSON, Markdown and YAML.
pfiles=()
for f in "${files[@]}"; do [[ $f =~ \.(ts|tsx|js|mjs|cjs|jsx|css|json|md|ya?ml)$ ]] && pfiles+=("$f"); done
if [ ${#pfiles[@]} -gt 0 ]; then
  if [ -x node_modules/.bin/prettier ]; then
    out=$(node_modules/.bin/prettier --check --ignore-unknown "${pfiles[@]}" 2>&1) || problems+=$'\n'"Prettier: run pnpm exec prettier --write on these files"$'\n'"${out:0:1500}"
  else notrun+=" prettier"; fi
fi

# Secrets in uncommitted and untracked files.
if out=$(timeout 90 .claude/hooks/scan-worktree.sh 2>&1) && out2=$(timeout 90 go run github.com/zricethezav/gitleaks/v8@v8.30.1 git --pre-commit --staged --redact --no-banner --log-level warn . 2>&1); then :
elif [[ ${out}${out2:-} == *"leaks found"* || ${out}${out2:-} == *"Finding"* ]]; then problems+=$'\n'"gitleaks: a secret in uncommitted files"$'\n'"${out:0:1500}${out2:-}"
else notrun+=" gitleaks"; fi

if [ -n "$problems" ]; then
  reason="Stop check failed on changed files:${problems}"
  [ -n "$notrun" ] && reason+=$'\n'"Not run:${notrun}"
  jq -n --arg r "$reason" '{decision:"block", reason:$r}'
elif [ -n "$notrun" ]; then
  jq -n --arg m "Stop check: not run:${notrun}" '{systemMessage:$m}'
fi
exit 0
