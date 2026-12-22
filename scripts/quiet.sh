#!/usr/bin/env bash
# Runs a command and keeps its output out of the way: one line when it passes,
# the last 40 lines and the path of the full output when it fails. The exit
# code is the command's own. Usage: scripts/quiet.sh make check
set -uo pipefail

if [ $# -eq 0 ]; then
  echo "usage: scripts/quiet.sh <command> [arguments]" >&2
  exit 2
fi

log=$(mktemp "${TMPDIR:-/tmp}/menuly-quiet.XXXXXX") || exit 1
"$@" >"$log" 2>&1
code=$?

if [ "$code" -eq 0 ]; then
  echo "passed in ${SECONDS}s: $* (full output: $log)"
else
  tail -n 40 "$log"
  echo "FAILED with exit code $code after ${SECONDS}s: $* (full output: $log)"
fi
exit "$code"
