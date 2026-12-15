#!/usr/bin/env bash
# Test of instance/bin/menuly-env, run by check.sh. It runs the script with a
# stub `aws` that returns session-key, totp-key and mail-from, in a temporary
# directory, and checks that:
#   - api.env and menuly.env hold all three settings;
#   - worker.env holds MENULY_MAIL_FROM and neither key;
#   - migrate.env holds none of the three, and no other SSM setting;
#   - all four files are mode 0600 (owner root when the test runs as root).
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
script=$root/infra/instance/bin/menuly-env
[ -f "$script" ] || { echo "test-menuly-env: $script does not exist" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/stubs" "$work/etc"
cat >"$work/etc/instance.env" <<'INST'
MENULY_DOMAIN=menuly.test
MENULY_BUCKET=menuly-test-bucket
AWS_REGION=ap-south-1
MENULY_SSM_PREFIX=/menuly/test
INST
cat >"$work/stubs/aws" <<'STUB'
#!/bin/bash
printf '/menuly/test/app/session-key\tSESSIONSECRET\n'
printf '/menuly/test/app/totp-key\tTOTPSECRET\n'
printf '/menuly/test/app/mail-from\tMenuly <no-reply@menuly.test>\n'
printf '/menuly/test/app/other-secret\tOTHERSECRET\n'
STUB
chmod 0755 "$work/stubs/aws"

# Not root: the files stay owned by the test user (chown to root is refused).
if [ "$(id -u)" -ne 0 ]; then
  MENULY_ENV_OWNER="$(id -u):$(id -g)"
  export MENULY_ENV_OWNER
fi
PATH="$work/stubs:$PATH" MENULY_ETC_DIR="$work/etc" "$script"

fail() { echo "test-menuly-env: $*" >&2; exit 1; }
has() { grep -q -- "$2" "$work/etc/$1" || fail "$1 lacks $2"; }
lacks() { ! grep -q -- "$2" "$work/etc/$1" || fail "$1 holds $2"; }

for f in api.env menuly.env; do
  has "$f" '^MENULY_SESSION_KEY=SESSIONSECRET$'
  has "$f" '^MENULY_TOTP_KEY=TOTPSECRET$'
  has "$f" '^MENULY_MAIL_FROM=Menuly <no-reply@menuly.test>$'
  has "$f" '^MENULY_OTHER_SECRET=OTHERSECRET$'
  has "$f" '^MENULY_HTTP_ADDR='
done
for f in worker.env migrate.env; do
  has "$f" '^MENULY_ENV=production$'
  has "$f" '^DATABASE_URL='
  has "$f" '^MENULY_DOMAIN=menuly.test$'
  lacks "$f" SESSIONSECRET
  lacks "$f" TOTPSECRET
  lacks "$f" OTHERSECRET
  lacks "$f" '^MENULY_HTTP_ADDR='
done
has worker.env '^MENULY_MAIL_FROM=Menuly <no-reply@menuly.test>$'
has worker.env '^MENULY_S3_BUCKET=menuly-test-bucket$'
has worker.env '^MENULY_MEDIA_DIR='
has worker.env '^AWS_REGION=ap-south-1$'
lacks migrate.env MAIL_FROM
lacks migrate.env MENULY_S3_BUCKET
lacks migrate.env MENULY_MEDIA_DIR
lacks migrate.env AWS_REGION

for f in api.env worker.env migrate.env menuly.env; do
  [ "$(stat -c %a "$work/etc/$f")" = 600 ] || fail "$f is not mode 0600"
  if [ "$(id -u)" -eq 0 ]; then
    [ "$(stat -c %U:%G "$work/etc/$f")" = root:root ] || fail "$f is not owned by root:root"
  fi
done
# Only instance.env and the four rendered files remain.
[ "$(find "$work/etc" -type f | wc -l)" -eq 5 ] || fail "unexpected files: $(ls -A "$work/etc")"
echo "menuly-env ok"
