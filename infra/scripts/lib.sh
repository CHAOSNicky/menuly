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
