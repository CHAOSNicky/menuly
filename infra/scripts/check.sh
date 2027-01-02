#!/usr/bin/env bash
# Static checks of the infrastructure code, run by CI (job "infra") and by
# `make infra-check`. Needs no AWS credentials and touches no AWS resources.
#   1. OpenTofu format and validate of every stack (no backend).
#   2. shellcheck of the scripts, of the instance scripts and of the rendered
#      user data; the shell tests of menuly-db-setup, menuly-deploy and menuly-env.
#   3. SSM documents: schema 2.2, an allowedPattern on every parameter, only
#      parameter references in braces.
#   4. The Caddyfile, if a caddy binary is on PATH (CI builds one): valid,
#      app. and admin. get their certificates at startup, every access log
#      drops client IPs, query strings and signed links (tried with a running
#      caddy), the proxy keeps Caddy's default
#      X-Forwarded-For (the client address only), and no site proxies
#      /internal/* (the instance and the dev Caddyfile).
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

echo "== menuly-deploy"
scripts/test-menuly-deploy.sh

echo "== menuly-env"
scripts/test-menuly-env.sh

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
  # Access logs (T4 security review): no client IP, no port, no
  # X-Forwarded-For, CSRF header (Caddy logs Go's canonical X-Menuly-Csrf) or
  # Referer, no query string and no printed code, in every logger that receives
  # http.log.access.*.
  # A logger receives access logs if it includes http.log.access.* or is the
  # default logger (no include list); at least the four site loggers exist.
  jq -e '
    [.logging.logs // {} | to_entries[]
      | select((.value.include // []) | (length == 0 or any(startswith("http.log.access"))))] as $loggers
    | ($loggers | length) >= 5 and ($loggers | all(
        .value.encoder.format == "filter"
        and (.value.encoder.fields["request>remote_ip"].filter // "") == "delete"
        and (.value.encoder.fields["request>client_ip"].filter // "") == "delete"
        and (.value.encoder.fields["request>remote_port"].filter // "") == "delete"
        and (.value.encoder.fields["request>headers>X-Forwarded-For"].filter // "") == "delete"
        and (.value.encoder.fields["request>headers>X-Menuly-Csrf"].filter // "") == "delete"
        and (.value.encoder.fields["request>headers>Referer"].filter // "") == "delete"
        and (.value.encoder.fields["request>uri"].filter // "") == "regexp"
        and ((.value.encoder.fields["request>uri"].regexp // "") | . == "(/(?:q|t|tables)/)[a-z2-7]{12}|\\?.*")
        and (.value.encoder.fields["resp_headers>Location"].filter // "") == "regexp"
        and ((.value.encoder.fields["resp_headers>Location"].regexp // "") | . == "(/(?:q|t|tables)/)[a-z2-7]{12}|\\?.*")))' \
    "$work/caddy.json" >/dev/null ||
    { echo "Caddyfile: every access log must filter out client IPs, X-Forwarded-For, the CSRF header, Referer, printed codes and query strings, of redirects too" >&2; exit 1; }
  # The same filters in a running caddy: a redirect to a signed link (a photo
  # or a screenshot, doc 03 §8) leaves its path in the log, never its signature,
  # and a printed code leaves only /q/, /t/ or /tables/.
  echo "== access log of a redirect to a signed link"
  port=${CHECK_CADDY_PORT:-18099}
  jq --arg listen "127.0.0.1:$port" '{
      admin: {disabled: true},
      logging: {logs: {default: {writer: {output: "stderr"}, encoder: .logging.logs.log0.encoder}}},
      apps: {http: {servers: {check: {listen: [$listen], automatic_https: {disable: true}, logs: {}, routes: [{handle: [{
        handler: "static_response", status_code: 302,
        headers: {Location: ["https://bucket.example/media/picture.webp?X-Amz-Signature=SIGNATURE", "https://a.example/t/abcdefgh2345"]}}]}]}}}}}' \
    "$work/caddy.json" >"$work/caddy-log.json"
  caddy run --config "$work/caddy-log.json" >"$work/caddy.log" 2>&1 &
  caddy_pid=$!
  answer=$(curl -s --noproxy '*' --retry 20 --retry-delay 1 --retry-connrefused -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/image?w=320" || true)
  for path in q/abcdefgh2345 'api/public/tables/abcdefgh2345/orders?w=320'; do
    curl -s --noproxy '*' -o /dev/null "http://127.0.0.1:$port/$path" || true
  done
  kill "$caddy_pid" 2>/dev/null || true
  wait "$caddy_pid" || true
  if [ "$answer" != 302 ] || ! grep -q '/media/picture.webp' "$work/caddy.log"; then
    echo "Caddyfile: the test redirect was not answered or not logged (status $answer)" >&2
    cat "$work/caddy.log" >&2
    exit 1
  fi
  ! grep -q -e SIGNATURE -e 'w=320' "$work/caddy.log" ||
    { echo "Caddyfile: the access log holds the query string of a signed link" >&2; exit 1; }
  if grep -q abcdefgh2345 "$work/caddy.log" || ! grep -q '"/api/public/tables//orders"' "$work/caddy.log"; then
    echo "Caddyfile: the access log holds a printed code, or not the path around it" >&2
    exit 1
  fi
  # Caddy replaces X-Forwarded-For with the client address unless trusted
  # proxies are configured; the API reads that single value from loopback.
  ! jq -e '[.. | objects | select(.handler? == "reverse_proxy")] | any(.headers.request.add? // {} | has("X-Forwarded-For"))' "$work/caddy.json" >/dev/null ||
    { echo "Caddyfile: reverse_proxy must not set X-Forwarded-For itself" >&2; exit 1; }
  ! jq -e '[.apps.http.servers[] | .trusted_proxies // empty] | length > 0' "$work/caddy.json" >/dev/null ||
    { echo "Caddyfile: trusted_proxies must not be set" >&2; exit 1; }

  # /internal/* is never reachable from outside (doc 03 §4): a visitor's
  # request may be proxied to the API only under /api/* or /q/*. The two other
  # calls are Caddy's own forward_auth subrequest to /internal/host-check on
  # restaurant hosts (a GET rewritten to that path), which must exist in both
  # files, and the first page of a restaurant host, a GET rewritten to
  # /api/public/page.
  echo "== /internal/* is not proxied (instance and dev Caddyfile)"
  MENULY_DEV_ROOT="$root" caddy adapt --config "$root/dev/Caddyfile" --adapter caddyfile 2>/dev/null >"$work/caddy-dev.json"
  # A reverse_proxy outside /api/* and /q/* is refused unless it is exactly
  # the forward_auth subrequest (a GET rewritten to /internal/host-check) or
  # a GET rewritten to /api/public/page.
  # shellcheck disable=SC2016 # $g is a jq variable, not a shell one
  not_proxied='
      def ungated(gated):
        if type == "array" then any(.[]; ungated(gated))
        elif type == "object" then
          ((if has("handle") and ((.match // []) | any(.[]; has("path") and (.path | all(.[]; startswith("/api/") or startswith("/q/"))))) then true else gated end) as $g
           | ((.handler? == "reverse_proxy")
              and ((.rewrite.uri? == "/internal/host-check" and .rewrite.method? == "GET") | not)
              and ((.rewrite.uri? == "/api/public/page" and .rewrite.method? == "GET") | not)
              and ($g | not))
             or any(.[]; ungated($g)))
        else false end;
      ungated(false) | not'
  # The guard itself: a catch-all reverse_proxy with handle_response (not a
  # forward_auth) on a restaurant host must be refused.
  cat >"$work/Caddyfile.bad" <<'BAD'
*.menuly.test {
	reverse_proxy 127.0.0.1:8080 {
		@ok status 2xx
		handle_response @ok {
			respond 200
		}
	}
}
BAD
  caddy adapt --config "$work/Caddyfile.bad" --adapter caddyfile 2>/dev/null >"$work/caddy-bad.json"
  ! jq -e "$not_proxied" "$work/caddy-bad.json" >/dev/null ||
    { echo "check.sh: the /internal/* guard accepts a reverse_proxy with handle_response that is not forward_auth" >&2; exit 1; }
  # And a rewrite to another path of the API's own.
  cat >"$work/Caddyfile.bad" <<'BAD'
*.menuly.test {
	reverse_proxy 127.0.0.1:8080 {
		rewrite /internal/tls/allowed
	}
}
BAD
  caddy adapt --config "$work/Caddyfile.bad" --adapter caddyfile 2>/dev/null >"$work/caddy-bad.json"
  ! jq -e "$not_proxied" "$work/caddy-bad.json" >/dev/null ||
    { echo "check.sh: the /internal/* guard accepts a rewrite to /internal/tls/allowed" >&2; exit 1; }
  for json in "$work/caddy.json" "$work/caddy-dev.json"; do
    jq -e "$not_proxied" "$json" >/dev/null ||
      { echo "Caddyfile: a reverse_proxy outside /api/* and /q/* would proxy /internal/* to the API (only forward_auth may)" >&2; exit 1; }
    jq -e '[.. | objects | select(.handler? == "reverse_proxy" and (.rewrite.uri? // "") == "/internal/host-check")] | length > 0' "$json" >/dev/null ||
      { echo "Caddyfile: restaurant hosts must call forward_auth on /internal/host-check (D-02)" >&2; exit 1; }
  done

  # The content rules of the public pages: the dev server sends what production does.
  csp() { grep -o 'Content-Security-Policy "default-src .none.; script-src[^"]*"' "$1" | sort -u; }
  if [ -z "$(csp instance/Caddyfile)" ] || [ "$(csp instance/Caddyfile)" != "$(csp "$root/dev/Caddyfile")" ]; then
    echo "Caddyfile: dev/Caddyfile does not send the content rules of production" >&2
    exit 1
  fi

  # A restaurant host in a running caddy, with a stand-in for the API: when the
  # host check or the first page answers 503 the "menu unavailable" page shows
  # (D-85), a retired address still redirects, and a HEAD request is answered. On
  # the main site an answer of /q/ keeps only its own content rules.
  echo "== restaurant host when the API cannot answer"
  front=${CHECK_FRONT_PORT:-18100}
  stand=${CHECK_STAND_PORT:-18101}
  main=${CHECK_MAIN_PORT:-18102}
  python3 - "$work/Caddyfile.front" "$front" "$stand" "$main" "$root" <<'PY'
import re, sys

out, front, stand, main, root = sys.argv[1:]
text = open("instance/Caddyfile", encoding="utf-8").read()
blocks = dict((m.group(1), m.group(0)) for m in re.finditer(r"^(\S[^\n]*?) \{\n.*?^\}\n", text, re.M | re.S))
snippets = "".join(body for name, body in blocks.items() if name.startswith("("))
site = blocks["*.__DOMAIN__"]
site = site.replace("*.__DOMAIN__ {", "http://127.0.0.1:%s {" % front, 1)
site = re.sub(r"\ttls \{\n\t\ton_demand\n\t\}\n", "", site)
site += blocks["__DOMAIN__"].replace("__DOMAIN__ {", "http://127.0.0.1:%s {" % main, 1)
site = (snippets + site).replace("127.0.0.1:8080", "127.0.0.1:" + stand)
site = site.replace("/opt/menuly/current/static", root + "/static")
api = """http://127.0.0.1:%s {
	@check_down {
		path /internal/host-check
		header X-Case check-down
	}
	@retired {
		path /internal/host-check
		header X-Case retired
	}
	@page_down {
		path /api/public/page
		header X-Case page-down
	}
	@page {
		path /api/public/page
		method GET
	}
	@code path /q/*
	@code_down {
		path /q/*
		header X-Case code-down
	}
	route {
		respond @check_down 503
		redir @retired https://new.menuly.test/ 301
		respond @page_down 503
		respond /internal/host-check 200
		respond @page "THE PAGE" 200
		respond @code_down 503
		header @code Content-Security-Policy "default-src 'none'"
		respond @code "THE CODE PAGE" 404
		respond 404
	}
}
""" % stand
open(out, "w", encoding="utf-8").write("{\n\tadmin off\n\tauto_https off\n}\n" + site + api)
PY
  caddy run --config "$work/Caddyfile.front" --adapter caddyfile >"$work/front.log" 2>&1 &
  front_pid=$!
  ask() {
    curl -s --noproxy '*' --retry 20 --retry-delay 1 --retry-connrefused -o "$work/front.body" \
      -w '%{http_code} %header{location}' -H "X-Case: $1" "http://127.0.0.1:$front/" || true
  }
  fail_front() {
    kill "$front_pid" 2>/dev/null || true
    echo "Caddyfile: $1" >&2
    cat "$work/front.log" >&2
    exit 1
  }
  if [ "$(ask live)" != "200 " ] || ! grep -q 'THE PAGE' "$work/front.body"; then
    fail_front "the first page did not reach the visitor"
  fi
  for case in check-down page-down; do
    if [ "$(ask "$case")" != "503 " ] || ! grep -q 'This menu is temporarily unavailable' "$work/front.body"; then
      fail_front "$case does not show the menu-unavailable page"
    fi
  done
  [ "$(ask retired)" = "301 https://new.menuly.test/" ] || fail_front "a retired address is not redirected"
  [ "$(curl -sI --noproxy '*' -o /dev/null -w '%{http_code}' "http://127.0.0.1:$front/")" = 200 ] ||
    fail_front "a HEAD request for the first page is not answered"
  [ "$(curl -s --noproxy '*' -o /dev/null -D - "http://127.0.0.1:$main/q/abcdefghijkl" | grep -ci '^content-security-policy:')" = 1 ] ||
    fail_front "an answer of /q/ does not carry exactly its own content rules"
  curl -s --noproxy '*' -H 'X-Case: code-down' "http://127.0.0.1:$main/q/abcdefghijkl" | grep -q '<html' ||
    fail_front "a scan while the API cannot answer does not show the service-unavailable page"
  kill "$front_pid" 2>/dev/null || true
  wait "$front_pid" || true
fi

echo "infra checks passed"
