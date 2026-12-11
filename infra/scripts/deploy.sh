#!/usr/bin/env bash
# Deploy one release to an environment by ECS service update (D-75a; design
# §3.3 steps 3-12). Runs in GitHub Actions with menuly-<env>-deploy.
#   infra/scripts/deploy.sh <staging|production> <account>.dkr.ecr.ap-south-1.amazonaws.com/menuly/api@sha256:<64 hex> <git sha>
# Smoke tests and the independent probe measurement (V6 evidence) run as
# separate workflow steps around this script.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

[ $# -eq 3 ] || die "usage: $0 <env> <image@digest> <git sha>"
env=$1 image=$2 release=$3
case "$env" in staging | production) ;; *) die "env must be staging or production" ;; esac
[[ "$image" =~ ^[0-9]{12}\.dkr\.ecr\.ap-south-1\.amazonaws\.com/menuly/api@(sha256:[0-9a-f]{64})$ ]] || die "image must be menuly/api by digest"
digest=${BASH_REMATCH[1]}
repo=${image%@*}

out=$(outputs "$env")
cluster=$(jq -r .ecs_cluster_name <<<"$out")
role() { jq -r --arg k "$1" '.task_role_arns[$k]' <<<"$out"; }

instances=$(instance_ids "$env")
[ "$(wc -w <<<"$instances")" -eq 1 ] || die "expected exactly one running instance, found: ${instances:-none} (replacement in progress?)"
instance=$instances

# Step 3: rollback targets.
prev_api=$(service_task_def "$cluster" api)
prev_worker=$(service_task_def "$cluster" worker)
log "rollback targets: $prev_api $prev_worker"
echo "prev_api=$prev_api" >>"${GITHUB_OUTPUT:-/dev/null}"
echo "prev_worker=$prev_worker" >>"${GITHUB_OUTPUT:-/dev/null}"

# Step 4: register new revisions.
register() {
  local name=$1 role_key=$2
  aws ecs register-task-definition --cli-input-json \
    "$("$here/../ecs/render.sh" "$name" "$env" "$image" "$(role "$role_key")" "$release")" \
    --query taskDefinition.taskDefinitionArn --output text
}
td_api=$(register api api)
td_worker=$(register worker worker)
td_migrate=$(register migrate migrator)
log "registered $td_api $td_worker $td_migrate"

# Step 5: pre-pull (fails before any change if the disk is short).
run_document Menuly-PullImage "$instance" 600 "ImageUri=$image"

# Step 6: migration as a one-off task; exit code 0 required.
task=$(aws ecs run-task --cluster "$cluster" --task-definition "$td_migrate" --launch-type EC2 \
  --started-by "deploy-$release" --query 'tasks[0].taskArn' --output text)
[ "$task" != None ] || die "migration task was not placed"
aws ecs wait tasks-stopped --cluster "$cluster" --tasks "$task"
code=$(aws ecs describe-tasks --cluster "$cluster" --tasks "$task" --query 'tasks[0].containers[0].exitCode' --output text)
[ "$code" = 0 ] || die "migration exit code $code; services untouched"
log "migration done"

# Steps 7-9: api switch, stability, readiness.
switch() {
  local service=$1 td=$2
  aws ecs update-service --cluster "$cluster" --service "$service" --task-definition "$td" >/dev/null
  aws ecs wait services-stable --cluster "$cluster" --services "$service"
  local current
  current=$(service_task_def "$cluster" "$service")
  [ "$current" = "$td" ] || die "$service is on $current after the deploy (circuit breaker rolled back)"
}
date -u +%Y-%m-%dT%H:%M:%SZ >"${RUNNER_TEMP:-/tmp}/api-switch-start"
switch api "$td_api"
api_task=$(aws ecs list-tasks --cluster "$cluster" --service-name api --desired-status RUNNING --query 'taskArns[0]' --output text)
ok=false
for _ in $(seq 1 6); do
  if run_document Menuly-ReadinessCheck "$instance" 30 "TaskArn=$api_task"; then ok=true; break; fi
  sleep 10
done
$ok || die "api not ready within 60 s after the switch; run the rollback workflow"

# Step 10: worker only after the api is ready.
switch worker "$td_worker"

# Record the deploy on the image (keeps it in the 10-release window, D-92).
manifest=$(aws ecr batch-get-image --repository-name menuly/api --image-ids imageDigest="$digest" \
  --accept-media-types application/vnd.oci.image.index.v1+json application/vnd.docker.distribution.manifest.list.v2+json \
  application/vnd.oci.image.manifest.v1+json application/vnd.docker.distribution.manifest.v2+json \
  --query 'images[0].imageManifest' --output text)
aws ecr put-image --repository-name menuly/api --image-tag "deployed-$env-$(date -u +%Y%m%dT%H%M%SZ)" \
  --image-manifest "$manifest" >/dev/null

# Step 12: image cleanup; keep the new and the rollback images.
keep=$(for td in "$td_api" "$td_worker" "$td_migrate" "$prev_api" "$prev_worker"; do task_def_image "$td"; done |
  sed -n 's/.*@\(sha256:[0-9a-f]\{64\}\)$/\1/p' | sort -u | head -6 | paste -sd' ')
[ -n "$keep" ] || die "keep list empty; cleanup skipped"
run_document Menuly-PruneImages "$instance" 300 "Repository=$repo" "KeepDigests=$keep" || log "image cleanup failed (deploy is complete)"

log "deployed $release ($digest) to $env"
