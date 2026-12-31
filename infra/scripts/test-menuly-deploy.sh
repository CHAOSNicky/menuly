#!/usr/bin/env bash
# Test of instance/bin/menuly-deploy, run by check.sh. It runs the script on a
# temporary tree with stub commands. A release that never gets ready must end with
# the previous release current and with that release's Caddyfile, reloaded, because
# the Caddyfile names paths of the API.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
prev=$(printf 'a%.0s' {1..40})
new=$(printf 'b%.0s' {1..40})
mkdir -p "$work"/{stubs,etc/menuly,etc/caddy,etc/systemd/system,usr/local/bin,usr/local/sbin,opt/menuly/releases,var/lib/menuly}
cat >"$work/etc/menuly/instance.env" <<'INST'
MENULY_DOMAIN=menuly.test
MENULY_ACME_EMAIL=ops@menuly.test
MENULY_BUCKET=menuly-test-bucket
MENULY_SSM_PREFIX=/menuly/test
INST
for id in "$prev" "$new"; do
  dir=$work/opt/menuly/releases/$id
  mkdir -p "$dir/bin" "$dir/instance/bin" "$dir/instance/systemd"
  echo "$id" >"$dir/VERSION"
  echo "# $id of __DOMAIN__" >"$dir/instance/Caddyfile"
  touch "$dir/instance/systemd/menuly-api.service"
  for tool in bin/caddy bin/menuly instance/bin/menuly-env instance/bin/menuly-db-setup; do
    printf '#!/bin/sh\nexit 0\n' >"$dir/$tool"
    chmod 0755 "$dir/$tool"
  done
done
ln -s "$work/opt/menuly/releases/$prev" "$work/opt/menuly/current"
# The API of the new release never answers; systemctl notes each reload of Caddy.
cat >"$work/stubs/curl" <<STUB
#!/bin/sh
[ "\$(readlink "$work/opt/menuly/current")" = "$work/opt/menuly/releases/$prev" ]
STUB
cat >"$work/stubs/systemctl" <<STUB
#!/bin/sh
[ "\$*" != "reload caddy" ] || cat "$work/etc/caddy/Caddyfile" >>"$work/reloads"
STUB
printf '#!/bin/sh\nexit 0\n' | tee "$work/stubs/systemd-run" "$work/stubs/aws" >"$work/stubs/sleep"
chmod 0755 "$work"/stubs/*

# The same script with its fixed paths inside the temporary tree, without the
# owner of the media directory (no such user here).
sed -E "s#(^|[ \"'>=])/(etc|opt|usr/local|var/lib)/#\1$work/\2/#g; s# -o menuly -g menuly##" \
  "$root/infra/instance/bin/menuly-deploy" >"$work/deploy"
if PATH="$work/stubs:$PATH" bash "$work/deploy" "$new" >"$work/log" 2>&1; then
  echo "menuly-deploy: a release that is not ready does not fail the run" >&2
  exit 1
fi
if [ "$(readlink "$work/opt/menuly/current")" != "$work/opt/menuly/releases/$prev" ] ||
  [ "$(cat "$work/etc/caddy/Caddyfile")" != "# $prev of menuly.test" ] ||
  [ "$(cat "$work/reloads")" != "# $new of menuly.test
# $prev of menuly.test" ]; then
  echo "menuly-deploy: the switch-back does not restore the previous release and its Caddyfile" >&2
  cat "$work/log" >&2
  exit 1
fi
echo "menuly-deploy ok"
