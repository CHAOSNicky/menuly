#!/usr/bin/env bash
# Planned instance replacement and reconciliation (D-82 as amended in R9,
# D-84; design §3.5 "Planned", §3.8). Runs in the replace-instance workflow
# with menuly-<env>-ops, after `probe.sh start` (PROBE_PID, PROBE_LOG, opsctl).
#
#   replace-instance.sh replace <env> <ami-id|recommended> [instance type]
#       Steps 0-13. Any failure before the gate passes runs rollback R1-R5.
#   replace-instance.sh reconcile <env>
#       Idempotent recovery of an interrupted or partly failed run (§3.8.4).
#
# replace also needs DASHBOARD_URL and MENU_URL: one dashboard request and one
# menu request through CloudFront that the API answers with X-Menuly-Node
# (gate step 9). The run is refused before any change if either is unset.
#
# The run record (/menuly/<env>/replacement/run) is written before each
# mutating step. AWS's observed state is the source of truth; the record says
# what the run intended.
# shellcheck disable=SC2016 # backquotes are JMESPath literals, not expansions
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

mode=${1:-}
env=${2:-}
case "$env" in staging | production) ;; *) die "usage: $0 replace|reconcile <staging|production> ..." ;; esac

out=$(outputs "$env")
cluster=$(jq -r .ecs_cluster_name <<<"$out")
asg=$(jq -r .asg_name <<<"$out")
run_param=$(jq -r .replacement_run_param <<<"$out")
topic=$(jq -r .alerts_topic_arn <<<"$out")
domain=$(jq -r .env_domain <<<"$out")
hook="menuly-$env-launch-readiness"
ping_url="https://app.$domain/api/ping"
summary=${GITHUB_STEP_SUMMARY:-/dev/null}

# ------------------------------------------------------------------ helpers

alarm() {
  aws sns publish --topic-arn "$topic" --subject "Menuly $env: instance replacement $1" \
    --message "$2 Run: ${GITHUB_SERVER_URL:-}/${GITHUB_REPOSITORY:-}/actions/runs/${GITHUB_RUN_ID:-local}. Open an incident record (design §3.8.4)." >/dev/null ||
    log "SNS alarm failed"
}

REC='{}'
rec_load() { REC=$(aws ssm get-parameter --name "$run_param" --query Parameter.Value --output text 2>/dev/null || echo '{}'); }
rec_get() { jq -r --arg k "$1" '.[$k] // empty' <<<"$REC"; }
rec_set() { REC=$(jq -c --arg k "$1" --arg v "$2" '.[$k] = $v' <<<"$REC"); }
rec_save() {
  aws ssm put-parameter --name "$run_param" --type String --overwrite --value "$REC" >/dev/null
}
phase() {
  rec_set phase "$1"
  rec_save
  log "phase $1"
}

group() { aws autoscaling describe-auto-scaling-groups --auto-scaling-group-names "$asg" --query 'AutoScalingGroups[0]' --output json; }
group_instances() { group | jq -r '[.Instances[] | select(.LifecycleState | test("^Terminat") | not) | .InstanceId] | join(" ")'; }
lifecycle_state() { group | jq -r --arg i "$1" '.Instances[] | select(.InstanceId == $i) | .LifecycleState'; }

# single_interface <instance>: only the primary interface with one private IPv4 address (A12).
single_interface() {
  aws ec2 describe-instances --instance-ids "$1" --query 'Reservations[0].Instances[0].NetworkInterfaces' --output json |
    jq -e 'length == 1 and (.[0].PrivateIpAddresses | length) == 1 and ((.[0].Ipv4Prefixes // []) | length) == 0' >/dev/null
}

address() {
  aws ec2 describe-addresses --filters "Name=tag:menuly:role,Values=origin" "Name=tag:menuly:env,Values=$env" \
    --query 'Addresses[0]' --output json
}
eip_instance() { address | jq -r '.InstanceId // empty'; }

move_eip() {
  local allocation=$1 instance=$2 _
  aws ec2 associate-address --allocation-id "$allocation" --instance-id "$instance" --allow-reassociation >/dev/null
  for _ in 1 2 3 4 5; do
    [ "$(eip_instance)" = "$instance" ] && return 0
    sleep 1
  done
  log "Elastic IP association on $instance not confirmed within 5 s"
  return 1
}

# container_instance <ec2 id>: its ECS container instance ARN (empty if none).
container_instance() {
  aws ecs list-container-instances --cluster "$cluster" --filter "ec2InstanceId == $1" \
    --query 'containerInstanceArns[0]' --output text | sed 's/^None$//'
}
agent_connected() {
  aws ecs describe-container-instances --cluster "$cluster" --container-instances "$1" \
    --query 'containerInstances[0].[status,agentConnected]' --output text | grep -qx $'ACTIVE\tTrue'
}
# api_task_on <container instance ARN>: the running api task on it (empty if none).
api_task_on() {
  local arns
  arns=$(aws ecs list-tasks --cluster "$cluster" --container-instance "$1" --service-name api \
    --desired-status RUNNING --query 'taskArns' --output text | sed 's/^None$//')
  [ -n "$arns" ] || return 0
  # shellcheck disable=SC2086 # several ARNs
  aws ecs describe-tasks --cluster "$cluster" --tasks $arns \
    --query 'tasks[?lastStatus==`RUNNING`].taskArn | [0]' --output text | sed 's/^None$//'
}
ready_once() { run_document Menuly-ReadinessCheck "$1" 30 "TaskArn=$2" >/dev/null 2>&1; }

# instance_ready <ec2 id>: container instance connected and its api task ready.
instance_ready() {
  local ci task
  ci=$(container_instance "$1")
  if [ -z "$ci" ] || ! agent_connected "$ci"; then return 1; fi
  task=$(api_task_on "$ci")
  [ -n "$task" ] && ready_once "$1" "$task"
}

terminate() { # terminate <instance>, desired capacity decremented
  aws autoscaling set-instance-protection --auto-scaling-group-name "$asg" --instance-ids "$1" --no-protected-from-scale-in >/dev/null 2>&1 || true
  aws autoscaling terminate-instance-in-auto-scaling-group --instance-id "$1" --should-decrement-desired-capacity >/dev/null
}
wait_gone() { # wait_gone <instance>: until it has left the group (up to 10 min)
  local _
  for _ in $(seq 1 60); do
    grep -qw "$1" <<<"$(group_instances)" || return 0
    sleep 10
  done
  return 1
}
remove_instance() { # Pending:Wait -> ABANDON; otherwise terminate with decrement
  local state
  state=$(lifecycle_state "$1")
  case "$state" in
    "") return 0 ;;
    Pending:Wait)
      aws autoscaling complete-lifecycle-action --auto-scaling-group-name "$asg" --lifecycle-hook-name "$hook" \
        --instance-id "$1" --lifecycle-action-result ABANDON >/dev/null
      ;;
    *) terminate "$1" ;;
  esac
  wait_gone "$1"
}

drain() { # drain <ec2 id>: only tasks on that instance stop; api back to 1
  local ci
  ci=$(container_instance "$1")
  if [ -n "$ci" ]; then
    aws ecs update-container-instances-state --cluster "$cluster" --container-instances "$ci" --status DRAINING >/dev/null
  fi
  aws ecs update-service --cluster "$cluster" --service api --desired-count 1 >/dev/null
  aws ecs update-service --cluster "$cluster" --service worker --desired-count 1 >/dev/null
}

restore_group() { # restore_group <survivor> <launch template id> <version>
  local g
  g=$(group)
  if [ "$(jq '.Instances | length' <<<"$g")" -le 1 ]; then
    aws autoscaling update-auto-scaling-group --auto-scaling-group-name "$asg" --min-size 1 --max-size 1 --desired-capacity 1
  else
    log "two instances still in the group; not lowering capacity (design §3.8.3)"
    return 1
  fi
  aws autoscaling resume-processes --auto-scaling-group-name "$asg"
  aws autoscaling set-instance-protection --auto-scaling-group-name "$asg" --instance-ids "$1" --no-protected-from-scale-in >/dev/null
  [ -z "$3" ] || aws ec2 modify-launch-template --launch-template-id "$2" --default-version "$3" >/dev/null
}

# verify_steady <survivor>: the only allowed end state (§3.8.4).
verify_steady() {
  local s=$1 g cis
  aws ecs wait services-stable --cluster "$cluster" --services api worker
  g=$(group)
  jq -e --arg s "$s" '.MinSize == 1 and .MaxSize == 1 and .DesiredCapacity == 1
    and (.SuspendedProcesses | length) == 0
    and ([.Instances[] | select(.LifecycleState | test("^Terminat") | not)] | length) == 1
    and .Instances[0].InstanceId == $s and .Instances[0].LifecycleState == "InService"
    and .Instances[0].ProtectedFromScaleIn == false' <<<"$g" >/dev/null || { log "group: $g"; return 1; }
  cis=$(aws ecs list-container-instances --cluster "$cluster" --status ACTIVE --query 'length(containerInstanceArns)' --output text)
  [ "$cis" = 1 ] || { log "$cis ACTIVE container instances"; return 1; }
  aws ecs describe-services --cluster "$cluster" --services api worker --query 'services[].[serviceName,desiredCount,runningCount]' --output text |
    awk '$2 != 1 || $3 != 1 { bad = 1 } END { exit bad }' || { log "services not at 1/1"; return 1; }
  [ "$(eip_instance)" = "$s" ] || { log "Elastic IP not on $s"; return 1; }
  log "steady state on $s"
}

mark_probe() { [ -z "${PROBE_PID:-}" ] || kill -USR1 "$PROBE_PID"; }

# old_node_answers <node>: the probe URL answered by that node (up to 60 s).
node_answers() {
  local _
  for _ in $(seq 1 30); do
    opsctl node-request -url "$ping_url" -want "$1" >/dev/null 2>&1 && return 0
    sleep 2
  done
  return 1
}

# ------------------------------------------------------- rollback R1-R5

ROLLING_BACK=false
rollback() {
  ROLLING_BACK=true
  set +e
  local reason=$1 old new allocation lt ver ok=true
  log "ROLLBACK: $reason"
  old=$(rec_get old_instance) new=$(rec_get new_instance) allocation=$(rec_get allocation_id)
  lt=$(rec_get launch_template_id) ver=$(rec_get launch_template_version)
  [ -z "${HEARTBEAT_PID:-}" ] || kill "$HEARTBEAT_PID" 2>/dev/null
  rec_set result failed
  phase rollback
  # R1: Elastic IP back to the old instance; the probe must show the old node.
  if [ -n "$allocation" ] && [ "$(eip_instance)" != "$old" ]; then
    mark_probe
    move_eip "$allocation" "$old" || ok=false
    if [ -n "$(rec_get old_node)" ] && ! node_answers "$(rec_get old_node)"; then
      log "old node not answering after the move back"
      ok=false
    fi
  fi
  # R2 + R3: only tasks on the new instance stop; then remove it.
  if [ -n "$new" ]; then
    drain "$new" || ok=false
    aws ecs wait services-stable --cluster "$cluster" --services api worker || ok=false
    remove_instance "$new" || ok=false
  fi
  # R4: group shape, processes, protection, launch template default.
  restore_group "$old" "$lt" "$ver" || ok=false
  # R5: steady state; failed run; alarm; run record removed.
  verify_steady "$old" || ok=false
  if $ok; then
    aws ssm delete-parameter --name "$run_param" >/dev/null
    alarm "rolled back" "Planned replacement failed and was rolled back ($reason). Old instance $old serves. A failed run never counts as a replacement."
    echo "Replacement **failed** and was rolled back: $reason" >>"$summary"
  else
    alarm "rollback incomplete" "Planned replacement failed ($reason) and rollback did not reach the steady state. Run replace-instance in reconcile mode."
    echo "Rollback **incomplete**: run reconcile. Reason: $reason" >>"$summary"
  fi
  exit 1
}

on_exit() {
  local code=$?
  [ "$code" -ne 0 ] || return 0
  $ROLLING_BACK && return 0
  case "$(rec_get phase)" in
    "" | cleanup | done) ;;
    *) rollback "step failed (exit $code) in phase $(rec_get phase)" ;;
  esac
}

# --------------------------------------------------------------- replace

replace() {
  local ami=${1:-} itype=${2:-}
  [[ "$ami" == recommended || "$ami" =~ ^ami-[0-9a-f]{8,17}$ ]] || die "AMI must be ami-... or recommended"
  [[ -z "$itype" || "$itype" =~ ^[a-z][a-z0-9]*\.[a-z0-9]+$ ]] || die "bad instance type"
  [[ "${DASHBOARD_URL:-}" == https://* && "${MENU_URL:-}" == https://* ]] || die "DASHBOARD_URL and MENU_URL must be set (gate step 9)"
  [ -n "${PROBE_PID:-}" ] || die "the probe is not running (probe.sh start)"

  # Step 0: refuse unless the group is in its steady shape.
  if aws ssm get-parameter --name "$run_param" >/dev/null 2>&1; then
    die "a run record exists: run replace-instance in reconcile mode"
  fi
  local g old allocation association lt lt_default api_td worker_td old_ci old_task run_id
  g=$(group)
  jq -e '.MinSize == 1 and .MaxSize == 1 and .DesiredCapacity == 1 and (.SuspendedProcesses | length) == 0
    and (.Instances | length) == 1 and .Instances[0].LifecycleState == "InService"' <<<"$g" >/dev/null ||
    die "group is not 1/1/1 with one InService instance and no suspended processes"
  old=$(jq -r '.Instances[0].InstanceId' <<<"$g")
  lt=$(jq -r '.LaunchTemplate.LaunchTemplateId' <<<"$g")
  single_interface "$old" || die "old instance has more than one interface or private IPv4 address (A12)"
  allocation=$(address | jq -r .AllocationId)
  association=$(address | jq -r '.AssociationId // empty')
  [ "$(eip_instance)" = "$old" ] || die "Elastic IP is not on the old instance $old"
  lt_default=$(aws ec2 describe-launch-templates --launch-template-ids "$lt" --query 'LaunchTemplates[0].DefaultVersionNumber' --output text)
  api_td=$(service_task_def "$cluster" api)
  worker_td=$(service_task_def "$cluster" worker)
  old_ci=$(container_instance "$old")
  old_task=$(api_task_on "$old_ci")
  [ -n "$old_task" ] || die "no running api task on the old instance"
  run_id="${GITHUB_RUN_ID:-local}-$(date -u +%Y%m%dT%H%M%SZ)"

  REC=$(jq -cn --arg run_id "$run_id" --arg started_at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --arg old "$old" \
    --arg allocation "$allocation" --arg association "$association" --arg lt "$lt" --arg ver "$lt_default" \
    --arg api "$api_td" --arg worker "$worker_td" --arg old_task "$old_task" --arg old_node "$(opsctl node-id "$old_task")" \
    '{run_id: $run_id, started_at: $started_at, old_instance: $old, allocation_id: $allocation,
      association_id: $association, launch_template_id: $lt, launch_template_version: $ver,
      api_task_definition: $api, worker_task_definition: $worker, old_api_task: $old_task, old_node: $old_node}')
  trap on_exit EXIT
  phase prepared
  aws ec2 create-tags --resources "$old" --tags "Key=menuly:replacement-role,Value=old" "Key=menuly:replacement-run,Value=$run_id"
  aws autoscaling set-instance-protection --auto-scaling-group-name "$asg" --instance-ids "$old" --protected-from-scale-in

  # Step 1: new launch template version becomes the default.
  if [ "$ami" = recommended ]; then
    ami=$(aws ssm get-parameter --name /aws/service/ecs/optimized-ami/amazon-linux-2023/arm64/recommended/image_id --query Parameter.Value --output text)
  fi
  local data new_ver
  data=$(jq -cn --arg ami "$ami" --arg t "$itype" '{ImageId: $ami} + (if $t == "" then {} else {InstanceType: $t} end)')
  phase template
  new_ver=$(aws ec2 create-launch-template-version --launch-template-id "$lt" --source-version "$lt_default" \
    --version-description "replacement $run_id" --launch-template-data "$data" \
    --query LaunchTemplateVersion.VersionNumber --output text)
  rec_set launch_template_new_version "$new_ver"
  rec_save
  aws ec2 modify-launch-template --launch-template-id "$lt" --default-version "$new_ver" >/dev/null
  log "launch template $lt default $lt_default -> $new_ver ($data)"

  # Step 2: max 2, desired 2 (min stays 1).
  phase scale-out
  aws autoscaling update-auto-scaling-group --auto-scaling-group-name "$asg" --max-size 2 --desired-capacity 2

  # Step 3: the new instance; no further launches, swaps or rebalancing.
  local new="" _
  for _ in $(seq 1 30); do
    new=$(group | jq -r --arg o "$old" '[.Instances[] | select(.InstanceId != $o) | .InstanceId][0] // empty')
    [ -n "$new" ] && break
    sleep 10
  done
  [ -n "$new" ] || die "no new instance launched within 5 min"
  rec_set new_instance "$new"
  phase launched
  aws autoscaling suspend-processes --auto-scaling-group-name "$asg" --scaling-processes Launch ReplaceUnhealthy AZRebalance
  aws ec2 create-tags --resources "$new" --tags "Key=menuly:replacement-role,Value=new" "Key=menuly:replacement-run,Value=$run_id"
  # Heartbeats every 5 min until step 6, so the 15-min hook cannot expire.
  (while sleep 300; do
    aws autoscaling record-lifecycle-action-heartbeat --auto-scaling-group-name "$asg" --lifecycle-hook-name "$hook" --instance-id "$new" >/dev/null || true
  done) &
  HEARTBEAT_PID=$!

  # Step 4: single interface; agent connected; pre-pull the current image.
  single_interface "$new" || die "new instance has more than one interface or private IPv4 address (A12)"
  local new_ci=""
  for _ in $(seq 1 60); do
    new_ci=$(container_instance "$new")
    [ -n "$new_ci" ] && agent_connected "$new_ci" && break
    new_ci=""
    sleep 10
  done
  [ -n "$new_ci" ] || die "new container instance not ACTIVE with agent connected within 10 min"
  run_document Menuly-PullImage "$new" 600 "ImageUri=$(task_def_image "$api_td")"

  # Step 5: second api task, forced onto the new instance (§3.8.1).
  phase api-scale-out
  aws ecs update-service --cluster "$cluster" --service api --desired-count 2 >/dev/null
  local new_task=""
  for _ in $(seq 1 30); do
    new_task=$(api_task_on "$new_ci")
    [ -n "$new_task" ] && break
    sleep 10
  done
  [ -n "$new_task" ] || die "second api task not running on the new instance within 5 min"
  local placed
  placed=$(aws ecs describe-container-instances --cluster "$cluster" --container-instances \
    "$(aws ecs describe-tasks --cluster "$cluster" --tasks "$new_task" --query 'tasks[0].containerInstanceArn' --output text)" \
    --query 'containerInstances[0].ec2InstanceId' --output text)
  [ "$placed" = "$new" ] || die "new api task placed on $placed, not $new"
  rec_set new_api_task "$new_task"
  rec_set new_node "$(opsctl node-id "$new_task")"
  rec_save

  # Step 6: readiness of the new task for up to 10 min, then CONTINUE.
  local ok=false
  for _ in $(seq 1 30); do
    if ready_once "$new" "$new_task"; then ok=true; break; fi
    sleep 10
  done
  $ok || die "new api task not ready within 10 min"
  aws autoscaling complete-lifecycle-action --auto-scaling-group-name "$asg" --lifecycle-hook-name "$hook" \
    --instance-id "$new" --lifecycle-action-result CONTINUE
  kill "$HEARTBEAT_PID" 2>/dev/null || true
  HEARTBEAT_PID=""
  phase ready

  # Step 7: baseline and preconditions, all within the 30 s before the move.
  opsctl baseline -in "$PROBE_LOG" -old "$(rec_get old_node)" -wait 150s
  local t=$SECONDS
  if ! single_interface "$old" || ! single_interface "$new"; then die "interface rule violated before cutover (A12)"; fi
  ready_once "$old" "$old_task" || die "old api task not ready before cutover"
  ready_once "$new" "$new_task" || die "new api task not ready before cutover"
  [ "$(eip_instance)" = "$old" ] || die "Elastic IP moved before cutover"
  [ "$(service_task_def "$cluster" api)" = "$api_td" ] || die "api revision changed during the run"
  [ $((SECONDS - t)) -le 30 ] || die "preconditions took more than 30 s; not moving"

  # Step 8: one AssociateAddress call.
  phase cutover
  mark_probe
  move_eip "$allocation" "$new" || die "Elastic IP move not confirmed"
  log "Elastic IP moved to $new"

  # Step 9: the 30-second gate (§3.8.2), then dashboard and menu by the new node.
  opsctl gate -in "$PROBE_LOG" -mode replace -old "$(rec_get old_node)" -new "$(rec_get new_node)" \
    -mark 1 -wait 5m -out "${RUNNER_TEMP:-/tmp}/probe-result.json" || die "cutover gate failed"
  opsctl node-request -url "$DASHBOARD_URL" -want "$(rec_get new_node)" || die "dashboard request not answered by the new node"
  opsctl node-request -url "$MENU_URL" -want "$(rec_get new_node)" || die "menu request not answered by the new node"
  rec_set gate pass
  rec_set interruption_s "$(jq -r .interruption_s "${RUNNER_TEMP:-/tmp}/probe-result.json")"
  phase gate-passed

  # Step 9b: old instance outbound check; failure does not roll back (A12).
  local eip_ip pub="" t9=$SECONDS a12=failed got_ip="" got_agent="" got_ready=""
  eip_ip=$(address | jq -r .PublicIp)
  while [ $((SECONDS - t9)) -lt 600 ]; do
    pub=$(aws ec2 describe-instances --instance-ids "$old" --query 'Reservations[0].Instances[0].PublicIpAddress' --output text)
    [ -n "$got_ip" ] || { [ "$pub" != None ] && [ "$pub" != "$eip_ip" ] && got_ip=$((SECONDS - t9)); }
    [ -n "$got_agent" ] || { agent_connected "$old_ci" && got_agent=$((SECONDS - t9)); }
    [ -n "$got_ready" ] || { [ -n "$got_ip" ] && ready_once "$old" "$old_task" && got_ready=$((SECONDS - t9)); }
    if [ -n "$got_ip" ] && [ -n "$got_agent" ] && [ -n "$got_ready" ]; then a12=passed; break; fi
    sleep 10
  done
  rec_set a12 "$a12 (new public IPv4 ${got_ip:-none} s, agent ${got_agent:-none} s, readiness ${got_ready:-none} s)"
  rec_save
  [ "$a12" = passed ] || alarm "A12 failed" "Old instance $old did not regain outbound access within 10 min after the cutover. The replacement continues; V4 fails A12."

  # Steps 10-12: cleanup (no rollback from here; reconcile finishes it).
  phase cleanup
  drain "$old"
  local _w
  for _w in $(seq 1 30); do
    aws ecs describe-services --cluster "$cluster" --services api worker \
      --query 'services[].deployments[?status==`PRIMARY`].runningCount[]' --output text | grep -qx $'1\t1' && break
    sleep 10
  done
  terminate "$old"
  wait_gone "$old" || die "old instance still in the group after 10 min: run reconcile"
  restore_group "$new" "" ""

  # Step 13: steady state; record; run record removed.
  verify_steady "$new" || die "steady state not reached: run reconcile"
  phase "done"
  aws ssm delete-parameter --name "$run_param" >/dev/null
  aws ec2 create-tags --resources "$new" --tags "Key=menuly:replacement-role,Value=survivor"
  {
    echo "### Planned replacement succeeded"
    echo "- old $old -> new $new; interruption $(rec_get interruption_s) s (limit 30 s)"
    echo "- old-instance outbound check (A12): $(rec_get a12)"
  } >>"$summary"
  log "replacement done: $new serves; interruption $(rec_get interruption_s) s"
}

# ------------------------------------------------------------- reconcile

reconcile() {
  rec_load
  local insts old new eip_on survivor other outcome lt ver
  insts=$(group_instances)
  old=$(rec_get old_instance) new=$(rec_get new_instance)
  grep -qw "${old:-x}" <<<"$insts" || old=""
  grep -qw "${new:-x}" <<<"$insts" || new=""
  eip_on=$(eip_instance)
  if [ -z "$old" ] && [ -z "$new" ]; then
    # No usable record: the instance holding the Elastic IP is the old one.
    for i in $insts; do
      if [ "$i" = "$eip_on" ]; then old=$i; else new=$i; fi
    done
    [ -n "$old" ] || { old=${insts%% *}; new=""; }
  fi
  log "observed: instances [$insts], Elastic IP on ${eip_on:-nothing}, record phase $(rec_get phase)"

  if [ "$(rec_get gate)" = pass ] && [ -n "$new" ] && [ "$eip_on" = "$new" ] && instance_ready "$new"; then
    survivor=$new other=$old outcome=success
  elif [ -n "$old" ] && instance_ready "$old"; then
    survivor=$old other=$new outcome=failed
    [ -n "$(rec_get run_id)" ] || outcome=success
  elif [ -n "$new" ] && instance_ready "$new"; then
    survivor=$new other=$old outcome=incident
  else
    aws autoscaling resume-processes --auto-scaling-group-name "$asg" || true
    alarm "reconcile: no ready instance" "Neither instance is ready. Processes resumed; recovery is left to the unplanned path."
    die "no ready instance: incident"
  fi
  log "survivor $survivor (outcome $outcome); other ${other:-none}"

  local allocation
  allocation=$(address | jq -r .AllocationId)
  if [ "$eip_on" != "$survivor" ]; then
    mark_probe
    move_eip "$allocation" "$survivor"
  fi
  if [ -n "$other" ]; then
    drain "$other"
    aws ecs wait services-stable --cluster "$cluster" --services api worker || true
    remove_instance "$other" || die "could not remove $other"
  fi
  lt=$(group | jq -r '.LaunchTemplate.LaunchTemplateId')
  ver=$(aws ec2 describe-instances --instance-ids "$survivor" \
    --query 'Reservations[0].Instances[0].Tags[?Key==`aws:ec2launchtemplate:version`].Value | [0]' --output text)
  [[ "$ver" =~ ^[0-9]+$ ]] || ver=""
  restore_group "$survivor" "$lt" "$ver"
  verify_steady "$survivor" || die "steady state not reached; reconcile again"
  aws ssm delete-parameter --name "$run_param" >/dev/null 2>&1 || true
  aws ec2 create-tags --resources "$survivor" --tags "Key=menuly:replacement-role,Value=survivor"
  echo "### Reconcile: $outcome; survivor $survivor" >>"$summary"
  [ "$outcome" = success ] || alarm "reconciled ($outcome)" "Reconcile finished with outcome $outcome; survivor $survivor."
  log "reconciled: $outcome; survivor $survivor"
}

case "$mode" in
  replace) replace "${@:3}" ;;
  reconcile) reconcile ;;
  *) die "usage: $0 replace <env> <ami-id|recommended> [instance type] | reconcile <env>" ;;
esac
