#!/usr/bin/env bash
# Chrome DevTools MCP server (doc 13 §2.5), started by .mcp.json.
# Pinned version; usage statistics and CrUX lookups off; headless with a
# throwaway profile. In Claude Code cloud sessions Chrome is the
# pre-installed Playwright Chromium, which is not on PATH, so its path is
# passed when present; on other machines the local Chrome is used.
set -euo pipefail
args=(--no-usage-statistics --no-performance-crux --headless --isolated)
for chrome in /opt/pw-browsers/chromium-*/chrome-linux64/chrome; do
  if [ -x "$chrome" ]; then
    args+=(--executablePath "$chrome" --chromeArg=--no-sandbox)
    break
  fi
done
exec npx -y chrome-devtools-mcp@1.16.0 "${args[@]}"
