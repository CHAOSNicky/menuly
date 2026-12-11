#!/usr/bin/env bash
# Manual rollback to an earlier release (design §3.4, doc 08 drill 5): sets
# api and worker to earlier task definition revisions. Runs in the rollback
# workflow with menuly-<env>-deploy; production waits for approval.
#   infra/scripts/rollback.sh <staging|production> <api revision> <worker revision>
# Revisions are numbers of the families menuly-<env>-api and menuly-<env>-worker.
# The database is never rolled back (expand/contract, D-75).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

[ $# -eq 3 ] || die "usage: $0 <env> <api revision> <worker revision>"
env=$1 api_rev=$2 worker_rev=$3
case "$env" in staging | production) ;; *) die "env must be staging or production" ;; esac
[[ "$api_rev" =~ ^[1-9][0-9]{0,5}$ && "$worker_rev" =~ ^[1-9][0-9]{0,5}$ ]] || die "revisions must be numbers"

out=$(outputs "$env")
cluster=$(jq -r .ecs_cluster_name <<<"$out")
instances=$(instance_ids "$env")
[ "$(wc -w <<<"$instances")" -eq 1 ] || die "expected exactly one running instance, found: ${instances:-none}"
instance=$instances

td_api=$(aws ecs describe-task-definition --task-definition "menuly-$env-api:$api_rev" --query taskDefinition.taskDefinitionArn --output text)
td_worker=$(aws ecs describe-task-definition --task-definition "menuly-$env-worker:$worker_rev" --query taskDefinition.taskDefinitionArn --output text)
image=$(task_def_image "$td_api")
[ "$(task_def_image "$td_worker")" = "$image" ] || die "api and worker revisions use different images"
current_api=$(service_task_def "$cluster" api)
log "rolling back $env: api $current_api -> $td_api, worker -> $td_worker ($image)"

# The image of an older revision may have been pruned: pull it first so the
# pull is not inside the outage.
run_document Menuly-PullImage "$instance" 600 "ImageUri=$image"

switch_release "$cluster" "$instance" "$td_api" "$td_worker" "$current_api"
log "rolled back $env to api:$api_rev worker:$worker_rev"
