#!/usr/bin/env bash
# Shared helpers for the deploy and operations scripts (run in GitHub Actions
# with the environment's OIDC role; region ap-south-1).
set -euo pipefail
export AWS_DEFAULT_REGION=ap-south-1
export AWS_PAGER=""

log() { echo "[$(date -u +%H:%M:%S)] $*" >&2; }
die() { log "ERROR: $*"; exit 1; }

# outputs <env>: the environment stack's non-secret outputs (JSON).
outputs() {
  aws ssm get-parameter --name "/menuly/$1/infra/outputs" --query Parameter.Value --output text
}

# instance_ids <env>: running instances of the environment's group.
instance_ids() {
  aws ec2 describe-instances \
    --filters "Name=tag:aws:autoscaling:groupName,Values=menuly-$1" "Name=instance-state-name,Values=running" \
    --query 'Reservations[].Instances[].InstanceId' --output text
}

# run_document <document> <instance-id> <timeout s> <Name=Value>...: runs a Menuly SSM
# document on one instance and waits; prints its output; fails if the command failed.
run_document() {
  local doc=$1 instance=$2 timeout=$3
  shift 3
  local params=() p
  for p in "$@"; do params+=("${p%%=*}=[\"${p#*=}\"]"); done
  local id status
  id=$(aws ssm send-command --document-name "$doc" --instance-ids "$instance" \
    --parameters "$(IFS=,; echo "${params[*]}")" --timeout-seconds "$timeout" \
    --query Command.CommandId --output text)
  for _ in $(seq 1 $((timeout / 5 + 6))); do
    sleep 5
    status=$(aws ssm get-command-invocation --command-id "$id" --instance-id "$instance" \
      --query Status --output text 2>/dev/null || echo Pending)
    case "$status" in
      Success | Failed | Cancelled | TimedOut | Cancelling) break ;;
    esac
  done
  aws ssm get-command-invocation --command-id "$id" --instance-id "$instance" \
    --query '[StandardOutputContent,StandardErrorContent]' --output text >&2 || true
  [ "$status" = Success ] || { log "$doc on $instance: $status"; return 1; }
}

# task_def_image <task definition ARN>: the image of its first container.
task_def_image() {
  aws ecs describe-task-definition --task-definition "$1" --query 'taskDefinition.containerDefinitions[0].image' --output text
}

# service_task_def <cluster> <service>
service_task_def() {
  aws ecs describe-services --cluster "$1" --services "$2" --query 'services[0].taskDefinition' --output text
}

# running_api_task <cluster>: ARN of the api service's running task.
running_api_task() {
  aws ecs list-tasks --cluster "$1" --service-name api --desired-status RUNNING --query 'taskArns[0]' --output text
}

# update_service <cluster> <service> <task definition ARN>: switch and wait
# until ECS reports the service stable on that revision.
update_service() {
  local cluster=$1 service=$2 td=$3 current
  aws ecs update-service --cluster "$cluster" --service "$service" --task-definition "$td" >/dev/null
  aws ecs wait services-stable --cluster "$cluster" --services "$service"
  current=$(service_task_def "$cluster" "$service")
  [ "$current" = "$td" ] || { log "$service is on $current, not $td (circuit breaker rolled back)"; return 1; }
}

# api_ready <instance> <task ARN>: Menuly-ReadinessCheck, retried for up to 60 s.
api_ready() {
  local _
  for _ in $(seq 1 6); do
    run_document Menuly-ReadinessCheck "$1" 30 "TaskArn=$2" && return 0
    sleep 10
  done
  return 1
}

# switch_release <cluster> <instance> <api TD> <worker TD> <api rollback TD>:
# design §3.3 steps 7-10 and the automatic rollback of §3.4. Marks the probe
# (PROBE_PID) at the api switch and writes old_api_task and new_api_task to
# GITHUB_OUTPUT for the measurement. The worker is touched only after the api
# is ready.
switch_release() {
  local cluster=$1 instance=$2 td_api=$3 td_worker=$4 rollback=$5 old_task new_task
  old_task=$(running_api_task "$cluster")
  echo "old_api_task=$old_task" >>"${GITHUB_OUTPUT:-/dev/null}"
  if [ -n "${PROBE_PID:-}" ]; then
    opsctl baseline -in "$PROBE_LOG" -old "$(opsctl node-id "$old_task")" -wait 90s ||
      log "WARNING: probe baseline incomplete; this deploy's outage measurement will be invalid"
    kill -USR1 "$PROBE_PID"
  fi
  if update_service "$cluster" api "$td_api"; then
    new_task=$(running_api_task "$cluster")
    echo "new_api_task=$new_task" >>"${GITHUB_OUTPUT:-/dev/null}"
    if api_ready "$instance" "$new_task"; then
      update_service "$cluster" worker "$td_worker" || die "worker deploy failed (ECS rolled it back); api is on the new release"
      return 0
    fi
    log "api not ready within 60 s: rolling the api back to $rollback"
  fi
  update_service "$cluster" api "$rollback" || die "api rollback to $rollback did not stabilise: incident"
  new_task=$(running_api_task "$cluster")
  echo "new_api_task=$new_task" >>"${GITHUB_OUTPUT:-/dev/null}"
  api_ready "$instance" "$new_task" || die "api not ready after the rollback: incident"
  die "deploy failed; api is back on $rollback, worker untouched"
}
