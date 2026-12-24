#!/usr/bin/env bash
# Test of instance/bin/menuly-env, run by check.sh. It runs the script with a
# stub `aws` that returns session-key, totp-key, mail-from and sarvam-key, in a temporary
# directory, and checks that:
#   - api.env holds the first three settings and not MENULY_SARVAM_KEY;
#   - worker.env holds MENULY_MAIL_FROM and MENULY_SARVAM_KEY, neither app key;
#   - migrate.env holds none of them, and no other SSM setting;
#   - all three files are mode 0600 (owner root when the test runs as root);
#   - menuly.env (the T4 release's copy of api.env, D-75 contract) is not
#     written, and a stale one from an earlier deploy is deleted.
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
printf '/menuly/test/app/sarvam-key\tSARVAMSECRET\n'
STUB
chmod 0755 "$work/stubs/aws"

# Not root: the files stay owned by the test user (chown to root is refused).
if [ "$(id -u)" -ne 0 ]; then
  MENULY_ENV_OWNER="$(id -u):$(id -g)"
  export MENULY_ENV_OWNER
fi
# A stale menuly.env from an earlier deploy must be removed.
echo "MENULY_SESSION_KEY=STALE" >"$work/etc/menuly.env"
PATH="$work/stubs:$PATH" MENULY_ETC_DIR="$work/etc" "$script"

fail() { echo "test-menuly-env: $*" >&2; exit 1; }
has() { grep -q -- "$2" "$work/etc/$1" || fail "$1 lacks $2"; }
lacks() { ! grep -q -- "$2" "$work/etc/$1" || fail "$1 holds $2"; }

[ ! -e "$work/etc/menuly.env" ] || fail "menuly.env still exists"
has api.env '^MENULY_SESSION_KEY=SESSIONSECRET$'
has api.env '^MENULY_TOTP_KEY=TOTPSECRET$'
has api.env '^MENULY_MAIL_FROM=Menuly <no-reply@menuly.test>$'
has api.env '^MENULY_OTHER_SECRET=OTHERSECRET$'
has api.env '^MENULY_HTTP_ADDR='
lacks api.env SARVAMSECRET
has worker.env '^MENULY_SARVAM_KEY=SARVAMSECRET$'
lacks migrate.env SARVAMSECRET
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

for f in api.env worker.env migrate.env; do
  [ "$(stat -c %a "$work/etc/$f")" = 600 ] || fail "$f is not mode 0600"
  if [ "$(id -u)" -eq 0 ]; then
    [ "$(stat -c %U:%G "$work/etc/$f")" = root:root ] || fail "$f is not owned by root:root"
  fi
done
# Only instance.env and the three rendered files remain.
[ "$(find "$work/etc" -type f | wc -l)" -eq 4 ] || fail "unexpected files: $(ls -A "$work/etc")"
echo "menuly-env ok"
