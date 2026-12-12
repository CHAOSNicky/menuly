#!/usr/bin/env bash
# Run Menuly-Deploy on the production instance and wait (deploy workflow,
# role menuly-production-deploy). Rollback = the same with an earlier ID.
#   infra/scripts/deploy.sh <instance id> <bucket> <release id>
set -euo pipefail
export AWS_DEFAULT_REGION=ap-south-1 AWS_PAGER=""
[ $# -eq 3 ] || { echo "usage: $0 <instance id> <bucket> <release id>" >&2; exit 64; }
instance=$1 bucket=$2 release=$3
[[ "$instance" =~ ^i-[0-9a-f]{8,17}$ ]] || { echo "bad instance id" >&2; exit 64; }
[[ "$release" =~ ^[0-9a-f]{40}$ ]] || { echo "release id must be a full git SHA" >&2; exit 64; }

aws s3api head-object --bucket "$bucket" --key "releases/menuly-$release.tar.zst" >/dev/null ||
  { echo "release package $release not found in s3://$bucket/releases/" >&2; exit 1; }
before=$(aws ssm get-parameter --name /menuly/production/release/current --query Parameter.Value --output text)
echo "current release: $before; deploying $release"

start=$(date +%s)
id=$(aws ssm send-command --document-name Menuly-Deploy --instance-ids "$instance" \
  --parameters "ReleaseId=$release" --timeout-seconds 600 --query Command.CommandId --output text)
status=Pending
for _ in $(seq 1 200); do
  sleep 5
  status=$(aws ssm get-command-invocation --command-id "$id" --instance-id "$instance" \
    --query Status --output text 2>/dev/null || echo Pending)
  case "$status" in Success | Failed | Cancelled | TimedOut) break ;; esac
done
aws ssm get-command-invocation --command-id "$id" --instance-id "$instance" \
  --query '[StandardOutputContent,StandardErrorContent]' --output text || true
{
  echo "### Deploy"
  echo "- release: \`$release\` (previous: \`$before\`)"
  echo "- result: $status in $(($(date +%s) - start)) s"
} >>"${GITHUB_STEP_SUMMARY:-/dev/null}"
[ "$status" = Success ]
