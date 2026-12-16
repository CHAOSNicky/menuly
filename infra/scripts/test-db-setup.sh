#!/usr/bin/env bash
# Test of instance/bin/menuly-db-setup, run by check.sh. It runs the script
# against a temporary PGDATA with systemctl, runuser, id, useradd and the menuly
# binary replaced by stubs (rpm and dnf too), and checks that:
#   - the first run installs the contrib package of the installed PostgreSQL
#     (citext, migration 1), writes pg_hba.conf and pg_ident.conf, creates the
#     two OS users, reloads PostgreSQL once and runs `db roles`;
#   - the second run installs nothing, writes nothing, creates nothing and
#     does not reload.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
script=$root/infra/instance/bin/menuly-db-setup
[ -f "$script" ] || { echo "test-db-setup: $script does not exist" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
stubs=$work/stubs calls=$work/calls.log pgdata=$work/pgdata
mkdir -p "$stubs" "$pgdata" "$work/users" "$work/pkgs"
: >"$calls"

# Stubs record every call. `id` knows the user menuly and users made by useradd.
cat >"$stubs/systemctl" <<STUB
#!/bin/bash
echo "systemctl \$*" >>"$calls"
STUB
cat >"$stubs/useradd" <<STUB
#!/bin/bash
echo "useradd \$*" >>"$calls"
touch "$work/users/\${!#}"
STUB
cat >"$stubs/id" <<STUB
#!/bin/bash
[ "\$1" = menuly ] || [ -e "$work/users/\$1" ]
STUB
# rpm knows the installed PostgreSQL 17 server and whatever dnf installed.
cat >"$stubs/rpm" <<STUB
#!/bin/bash
if [ "\$1" = -qa ]; then echo postgresql17-server; exit 0; fi
[ "\$1" = -q ] && [ -e "$work/pkgs/\$2" ]
STUB
cat >"$stubs/dnf" <<STUB
#!/bin/bash
echo "dnf \$*" >>"$calls"
touch "$work/pkgs/\${!#}"
STUB
# runuser -u <user> -- <command...>: record, then run the command.
cat >"$stubs/runuser" <<STUB
#!/bin/bash
echo "runuser \$*" >>"$calls"
shift 3
exec "\$@"
STUB
cat >"$work/menuly" <<STUB
#!/bin/bash
echo "menuly \$* url=\$DATABASE_URL" >>"$calls"
STUB
chmod +x "$stubs"/* "$work/menuly"

# The state of a database from before this script: the old mapping.
printf 'local   all   postgres   peer\nlocal   menuly   menuly   peer\n' >"$pgdata/pg_hba.conf"
: >"$pgdata/pg_ident.conf"

run() { PATH="$stubs:$PATH" PGDATA="$pgdata" MENULY_INSTANCE_ENV=/nonexistent "$script" "$work/menuly"; }
count() { grep -c "$1" "$calls" || true; }
fail() {
  echo "test-db-setup: $*" >&2
  cat "$calls" >&2
  exit 1
}

run
[ "$(count '^dnf install -y postgresql17-contrib$')" = 1 ] || fail "first run: want postgresql17-contrib installed once"
[ "$(count '^dnf ')" = 1 ] || fail "first run: want exactly one dnf call"
[ "$(count '^useradd ')" = 2 ] || fail "first run: want 2 useradd calls"
grep -q 'useradd .*menuly-worker' "$calls" || fail "menuly-worker not created"
grep -q 'useradd .*menuly-migrate' "$calls" || fail "menuly-migrate not created"
[ "$(count '^systemctl reload postgresql')" = 1 ] || fail "first run: want exactly one reload"
[ "$(count '^menuly db roles')" = 1 ] || fail "first run: want one db roles call"
grep -q '^runuser -u postgres -- ' "$calls" || fail "db roles must run as the postgres user"
grep -q 'url=postgres:///menuly?host=/run/postgresql' "$calls" || fail "db roles needs the socket URL"

hba=$pgdata/pg_hba.conf ident=$pgdata/pg_ident.conf
grep -Eq '^local +all +postgres +peer$' "$hba" || fail "hba: postgres line missing"
grep -Eq '^local +menuly +app_migrator,app_tenant,app_platform,app_public +peer map=menuly$' "$hba" ||
  fail "hba: role line missing"
if grep -Eq '^local +menuly +menuly +peer' "$hba"; then fail "hba: the old menuly role line is still there"; fi

want_ident=$(printf '%s\n' \
  'menuly menuly app_tenant' 'menuly menuly app_public' \
  'menuly menuly-worker app_platform' 'menuly menuly-migrate app_migrator' | sort)
got_ident=$(grep -v '^#' "$ident" | tr -s ' \t' ' ' | sort)
[ "$got_ident" = "$want_ident" ] || fail "ident: got
$got_ident
want
$want_ident"

# D-75 contract: the API's OS user has no path to app_platform; the worker keeps it.
if grep -Eq '^menuly +menuly +app_platform$' "$ident"; then fail "ident: menuly still maps to app_platform"; fi
grep -Eq '^menuly +menuly-worker +app_platform$' "$ident" || fail "ident: menuly-worker no longer maps to app_platform"

sum1=$(cat "$hba" "$ident" | sha256sum)
run
sum2=$(cat "$hba" "$ident" | sha256sum)
[ "$sum1" = "$sum2" ] || fail "second run changed the files"
[ "$(count '^dnf ')" = 1 ] || fail "second run installed packages again"
[ "$(count '^useradd ')" = 2 ] || fail "second run created users again"
[ "$(count '^systemctl reload postgresql')" = 1 ] || fail "second run reloaded PostgreSQL"
[ "$(count '^menuly db roles')" = 2 ] || fail "second run must still run db roles (idempotent)"

echo "test-db-setup: ok"
