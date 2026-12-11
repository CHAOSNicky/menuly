#!/usr/bin/env bash
# Static checks of the infrastructure code, run by CI (job "infra") and by
# `make infra-check`. Needs no AWS credentials and touches no AWS resources.
#   1. OpenTofu format and validate of every stack (no backend).
#   2. shellcheck of the deploy scripts, of the rendered user data and of
#      each script inside it, and of the commands of each SSM document.
#   3. SSM documents: schema 2.2, every parameter has an allowedPattern, and
#      no Go-template braces other than parameter references.
# TOFU may name another compatible binary for local runs.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tofu=${TOFU:-tofu}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$root/infra"

echo "== format"
"$tofu" fmt -check -diff -recursive .

for stack in stacks/*/; do
  echo "== validate $stack"
  TF_DATA_DIR="$work/data-$(basename "$stack")" "$tofu" -chdir="$stack" init -backend=false -input=false -no-color >"$work/init.log" 2>&1 ||
    { cat "$work/init.log"; exit 1; }
  TF_DATA_DIR="$work/data-$(basename "$stack")" "$tofu" -chdir="$stack" validate -no-color
  rm -f "$stack/.terraform.lock.hcl"
done

echo "== shellcheck scripts"
(cd scripts && shellcheck -x ./*.sh)
shellcheck ecs/render.sh

echo "== shellcheck user data"
for gate in true false; do
  expr="base64encode(templatefile(\"modules/runtime/user-data.sh.tftpl\", {
    env = \"staging\", cluster = \"menuly-staging\", asg_name = \"menuly-staging\",
    hook_name = \"menuly-staging-launch-readiness\", eip_allocation_id = \"eipalloc-0123456789abcdef0\",
    alerts_topic_arn = \"arn:aws:sns:ap-south-1:123456789012:menuly-staging-alerts\",
    metric_namespace = \"Menuly/staging\", run_record_param = \"/menuly/staging/replacement/run\",
    readiness_gate = $gate }))"
  tr -d '\n' <<<"$expr" | TF_DATA_DIR="$work/console" "$tofu" console | tr -d '"' | base64 -d >"$work/user-data.sh"
  shellcheck "$work/user-data.sh"
  # Scripts written by the user data through quoted heredocs.
  awk -v dir="$work" '
    /^cat >\/usr\/local\/sbin\/[a-z-]+ <<'"'"'[A-Z]+'"'"'$/ { split($0, a, "<<\x27"); tag = substr(a[2], 1, length(a[2]) - 1); out = dir "/inner-" tag ".sh"; next }
    out != "" && $0 == tag { close(out); out = ""; next }
    out != "" { print > out }
  ' "$work/user-data.sh"
  shellcheck "$work"/inner-*.sh
  rm -f "$work"/inner-*.sh
done

echo "== SSM documents"
python3 - "$work" ssm-documents/*.yaml <<'PY'
import re, sys, yaml
work, docs = sys.argv[1], sys.argv[2:]
for path in docs:
    with open(path) as f:
        doc = yaml.safe_load(f)
    assert doc["schemaVersion"] == "2.2", f"{path}: schemaVersion must be 2.2"
    params = doc.get("parameters", {})
    for name, p in params.items():
        assert p.get("allowedPattern"), f"{path}: parameter {name} has no allowedPattern"
    for step in doc["mainSteps"]:
        assert step["action"] == "aws:runShellScript", f"{path}: unexpected action {step['action']}"
        lines = step["inputs"]["runCommand"]
        script = "\n".join(lines)
        refs = re.findall(r"\{\{\s*([^}]*?)\s*\}\}", script)
        for r in refs:
            assert r in params, f"{path}: {{{{ {r} }}}} is not a document parameter"
        # Substitute a value that matches each parameter's pattern shape for shellcheck.
        script = re.sub(r"\{\{\s*[^}]*?\s*\}\}", "PARAM", script)
        out = f"{work}/{path.split('/')[-1]}.{step['name']}.sh"
        with open(out, "w") as f:
            f.write("#!/bin/bash\n" + script + "\n")
        print(out)
PY
shellcheck "$work"/*.yaml.*.sh

echo "infra checks passed"
