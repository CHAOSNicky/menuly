#!/usr/bin/env bash
# Render one task definition template for `aws ecs register-task-definition
# --cli-input-json` (design §3.3 step 4).
#   infra/ecs/render.sh <api|worker|migrate> <env> <image@sha256:...> <task role ARN> <release>
set -euo pipefail
[ $# -eq 5 ] || { echo "usage: $0 <api|worker|migrate> <staging|production> <image> <task-role-arn> <release>" >&2; exit 2; }
name=$1 env=$2 image=$3 role=$4 release=$5
case "$name" in api | worker | migrate) ;; *) echo "unknown task $name" >&2; exit 2 ;; esac
case "$env" in staging | production) ;; *) echo "unknown env $env" >&2; exit 2 ;; esac
[[ "$image" =~ ^[0-9]{12}\.dkr\.ecr\.ap-south-1\.amazonaws\.com/menuly/api@sha256:[0-9a-f]{64}$ ]] ||
  { echo "image must be menuly/api by digest" >&2; exit 2; }
role_name=$name
[ "$name" = migrate ] && role_name=migrator # the only role that reads the migrator credentials
[[ "$role" =~ ^arn:aws:iam::[0-9]{12}:role/menuly-${env}-${role_name}$ ]] ||
  { echo "task role must be menuly-${env}-${role_name}" >&2; exit 2; }
[[ "$release" =~ ^[0-9a-f]{7,40}$ ]] || { echo "release must be a git SHA" >&2; exit 2; }
jq --arg env "$env" --arg image "$image" --arg role "$role" --arg release "$release" '
  walk(if type == "string" then
         gsub("__ENV__"; $env) | gsub("__IMAGE__"; $image) | gsub("__TASK_ROLE_ARN__"; $role) | gsub("__VERSION__"; $release)
       else . end)' "$(dirname "$0")/$name.json"
