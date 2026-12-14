#!/usr/bin/env bash
# Static checks of the infrastructure code, run by CI (job "infra") and by
# `make infra-check`. Needs no AWS credentials and touches no AWS resources.
#   1. OpenTofu format and validate of every stack (no backend).
#   2. shellcheck of the scripts, of the instance scripts and of the rendered
#      user data; the shell test of menuly-db-setup.
#   3. SSM documents: schema 2.2, an allowedPattern on every parameter, only
#      parameter references in braces.
#   4. The Caddyfile, if a caddy binary is on PATH (CI builds one): valid,
#      and app. and admin. get their certificates at startup.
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
  data="$work/data-$(basename "$stack")"
  # A committed lock file is read only (the providers must match it); a stack
  # without one gets a temporary lock file, removed after validation.
  lock_mode=update
  if [ -f "$stack/.terraform.lock.hcl" ]; then lock_mode="readonly"; fi
  init=(init -backend=false -input=false -no-color)
  if [ "$lock_mode" = readonly ]; then init+=(-lockfile=readonly); fi
  TF_DATA_DIR="$data" "$tofu" -chdir="$stack" "${init[@]}" >"$work/init.log" 2>&1 ||
    { cat "$work/init.log"; exit 1; }
  TF_DATA_DIR="$data" "$tofu" -chdir="$stack" validate -no-color
  [ "$lock_mode" = readonly ] || rm -f "$stack/.terraform.lock.hcl"
done

echo "== shellcheck"
shellcheck scripts/*.sh instance/bin/*

echo "== menuly-db-setup"
scripts/test-db-setup.sh

# EC2 refuses security group and rule descriptions with other characters
# (InvalidParameterValue at apply time; tofu validate does not catch it).
echo "== security group descriptions"
python3 - stacks/*/*.tf <<'PY'
import re, sys

allowed = re.compile(r"[a-zA-Z0-9. _\-:/()#,@\[\]+=&;{}!$*]{0,255}")
block = re.compile(r'^resource "(aws_security_group|aws_default_security_group|aws_vpc_security_group_(?:ingress|egress)_rule)"')
bad = 0
for path in sys.argv[1:]:
    inside = False
    for n, line in enumerate(open(path, encoding="utf-8"), 1):
        if line.startswith("resource "):
            inside = bool(block.match(line))
        m = re.match(r'\s*description\s*=\s*"(.*)"\s*$', line)
        if inside and m and not allowed.fullmatch(m.group(1)):
            print(f"{path}:{n}: description has characters EC2 refuses: {m.group(1)}")
            bad += 1
sys.exit(1 if bad else 0)
PY

echo "== user data"
expr='base64encode(templatefile("stacks/production/user-data.sh.tftpl", {
  domain = "menuly.co.in", bucket = "menuly-123456789012-production",
  alerts_topic = "arn:aws:sns:ap-south-1:123456789012:menuly-production-alerts",
  ssm_prefix = "/menuly/production", acme_email = "ops@menuly.co.in",
  deploy_script = file("instance/bin/menuly-deploy"), env_script = file("instance/bin/menuly-env") }))'
tr -d '\n' <<<"$expr" | TF_DATA_DIR="$work/console" "$tofu" console | tr -d '"' | base64 -d >"$work/user-data.sh"
size=$(wc -c <"$work/user-data.sh")
[ "$size" -lt 16384 ] || { echo "user data is $size bytes; EC2 allows 16384" >&2; exit 1; }
shellcheck "$work/user-data.sh"

echo "== SSM documents"
python3 - ssm-documents/*.yaml <<'PY'
import re, sys, yaml
for path in sys.argv[1:]:
    doc = yaml.safe_load(open(path))
    assert doc["schemaVersion"] == "2.2", f"{path}: schemaVersion must be 2.2"
    params = doc.get("parameters", {})
    for name, p in params.items():
        assert p.get("allowedPattern"), f"{path}: parameter {name} has no allowedPattern"
    for step in doc["mainSteps"]:
        script = "\n".join(step["inputs"]["runCommand"])
        for ref in re.findall(r"\{\{\s*([^}]*?)\s*\}\}", script):
            assert ref in params, f"{path}: {{{{ {ref} }}}} is not a parameter"
    print(path, "ok")
PY

if command -v caddy >/dev/null; then
  echo "== Caddyfile"
  sed 's/__DOMAIN__/menuly.co.in/g; s/__ACME_EMAIL__/ops@menuly.co.in/' instance/Caddyfile >"$work/Caddyfile"
  caddy validate --config "$work/Caddyfile" --adapter caddyfile >/dev/null 2>&1 ||
    caddy validate --config "$work/Caddyfile" --adapter caddyfile
  # The on-demand wildcard *.DOMAIN covers app. and admin.: without
  # force_automate Caddy skips their certificates at startup, and the ask
  # endpoint refuses them (they are not restaurants), so TLS fails.
  caddy adapt --config "$work/Caddyfile" --adapter caddyfile 2>/dev/null >"$work/caddy.json"
  for host in app.menuly.co.in admin.menuly.co.in; do
    jq -e --arg h "$host" '.apps.tls.certificates.automate // [] | index($h) != null' "$work/caddy.json" >/dev/null ||
      { echo "Caddyfile: $host is not force-automated (tls force_automate)" >&2; exit 1; }
  done
fi

echo "infra checks passed"
