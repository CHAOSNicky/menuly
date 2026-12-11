#!/usr/bin/env bash
# The independent probe around a cutover (design §3.8.2, §3.9), on the
# GitHub-hosted runner. Needs Go (actions/setup-go) for opsctl.
#   probe.sh start <env>
#       Builds opsctl, starts the probe against https://app.<env domain>/api/ping
#       in the background and exports PROBE_PID, PROBE_LOG and PATH through
#       GITHUB_ENV for the following steps.
#   probe.sh measure <deploy|replace> <old task ARN> <new task ARN> [mark] [wait]
#       Waits for the decision, prints it, writes $RUNNER_TEMP/probe-result.json.
#       Exit codes as opsctl gate: 0 pass, 1 fail, 2 invalid, 3 no decision.
#   probe.sh stop
#       Stops the probe (it finishes the requests in flight).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
tmp=${RUNNER_TEMP:-/tmp}

case "${1:-}" in
  start)
    env=${2:?env}
    domain=$(outputs "$env" | jq -r .env_domain)
    [[ "$domain" =~ ^[a-z0-9.-]+$ ]] || die "bad env_domain"
    mkdir -p "$tmp/bin"
    (cd "$here/../ops" && CGO_ENABLED=0 go build -trimpath -o "$tmp/bin/opsctl" ./cmd/opsctl)
    log="$tmp/probe.jsonl"
    nohup "$tmp/bin/opsctl" probe -url "https://app.$domain/api/ping" -out "$log" >"$tmp/probe.stderr" 2>&1 &
    pid=$!
    sleep 2
    kill -0 "$pid" 2>/dev/null || { cat "$tmp/probe.stderr" >&2; die "probe did not start"; }
    { echo "PROBE_PID=$pid"; echo "PROBE_LOG=$log"; echo "PATH=$tmp/bin:$PATH"; } >>"${GITHUB_ENV:-/dev/null}"
    log "probe started (pid $pid) against https://app.$domain/api/ping"
    ;;
  measure)
    mode=${2:?mode} old=${3:?old task} new=${4:?new task} mark=${5:-1} wait=${6:-5m}
    opsctl gate -in "${PROBE_LOG:?}" -mode "$mode" -old "$(opsctl node-id "$old")" -new "$(opsctl node-id "$new")" \
      -mark "$mark" -wait "$wait" -out "$tmp/probe-result.json"
    ;;
  stop)
    if [ -n "${PROBE_PID:-}" ] && kill -0 "$PROBE_PID" 2>/dev/null; then
      kill -TERM "$PROBE_PID"
      for _ in $(seq 1 10); do kill -0 "$PROBE_PID" 2>/dev/null || break; sleep 1; done
    fi
    ;;
  *) die "usage: $0 start <env> | measure <mode> <old task> <new task> [mark] [wait] | stop" ;;
esac
