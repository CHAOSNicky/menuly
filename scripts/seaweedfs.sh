#!/usr/bin/env bash
# SeaweedFS as a plain binary: the S3-compatible storage of tests (D-88) in CI
# and in cloud sessions, which have no Docker. Local development may use the
# compose service object-storage instead; keep the version equal to it.
#
#   seaweedfs.sh install        download the pinned release once, check its
#                               SHA-256 and print the path of the binary
#   seaweedfs.sh run            serve S3 on 127.0.0.1 in the foreground with
#                               a fresh data directory, removed on exit
#   seaweedfs.sh ready          wait until the running server stores a file
#   seaweedfs.sh bucket <name>  create a bucket on the running server
#
# S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY default to public placeholders.
# WEED_DIR (where the binary is kept), WEED_BIN (an existing binary) and
# WEED_S3_PORT (default 8333) override the rest.
set -euo pipefail
shopt -s inherit_errexit # a wrong checksum also stops $(binary)

version=4.57
sha256=e20d33496bb982551add00186127794731c61933f49d50e3c37ffbc80853cee9 # linux_amd64.tar.gz
dir=${WEED_DIR:-$HOME/.cache/menuly/seaweedfs-$version}
port=${WEED_S3_PORT:-8333}
access=${S3_ACCESS_KEY_ID:-CHANGE_ME_LOCAL_ACCESS_KEY}
secret=${S3_SECRET_ACCESS_KEY:-CHANGE_ME_LOCAL_SECRET_KEY}

binary() {
  if [ -n "${WEED_BIN:-}" ]; then
    echo "$WEED_BIN"
    return
  fi
  if [ ! -x "$dir/weed" ]; then
    mkdir -p "$dir"
    archive=$(mktemp "$dir/download.XXXXXX")
    curl -sSfL -o "$archive" "https://github.com/seaweedfs/seaweedfs/releases/download/$version/linux_amd64.tar.gz"
    echo "$sha256  $archive" | sha256sum -c --quiet - >&2
    tar -xzf "$archive" -C "$dir" weed
    rm -f "$archive"
    chmod 0755 "$dir/weed"
  fi
  echo "$dir/weed"
}

# s3 sends one signed request, retrying while the server starts. A bucket that
# is already there answers 409, which is fine. 000: no answer at all.
s3() {
  local status
  status=$(curl -s --retry 90 --retry-delay 1 --retry-connrefused --retry-all-errors --fail-early \
    --aws-sigv4 "aws:amz:ap-south-1:s3" --user "$access:$secret" -o /dev/null -w '%{http_code}' "$@")
  case "$status" in
  2?? | 409) ;;
  *)
    echo "seaweedfs.sh: the server answered $status" >&2
    return 1
    ;;
  esac
}

case "${1:-}" in
install)
  binary
  ;;
run)
  weed=$(binary)
  work=$(mktemp -d)
  pid=
  cleanup() {
    # The data is thrown away, so the server is not asked to shut down: that
    # takes over ten seconds, longer than the journeys' setup waits.
    [ -z "$pid" ] || kill -KILL "$pid" 2>/dev/null || true
    [ -z "$pid" ] || wait "$pid" 2>/dev/null || true
    rm -rf "$work"
  }
  trap cleanup EXIT
  trap 'exit 0' TERM INT
  printf '{"identities":[{"name":"menuly-local","credentials":[{"accessKey":"%s","secretKey":"%s"}],"actions":["Admin","Read","Write","List","Tagging"]}]}\n' \
    "$access" "$secret" >"$work/s3.json"
  mkdir "$work/data"
  # Every port away from the API's 8080, and nothing reachable from outside.
  # Volumes as the disk allows: each bucket takes several, and tests make many.
  "$weed" server -dir="$work/data" -ip=127.0.0.1 -ip.bind=127.0.0.1 \
    -master.port=9333 -volume.port=8334 -filer.port=8888 -master.volumeSizeLimitMB=64 -volume.max=0 \
    -s3 -s3.port="$port" -s3.config="$work/s3.json" &
  pid=$!
  wait "$pid"
  ;;
ready)
  # The S3 port answers before the server can store a file.
  s3 -X PUT "http://127.0.0.1:$port/menuly-ready"
  s3 -X PUT --data-binary ok "http://127.0.0.1:$port/menuly-ready/probe"
  ;;
bucket)
  [ -n "${2:-}" ] || { echo "usage: seaweedfs.sh bucket <name>" >&2; exit 64; }
  s3 -X PUT "http://127.0.0.1:$port/$2"
  ;;
*)
  echo "usage: seaweedfs.sh install | run | bucket <name>" >&2
  exit 64
  ;;
esac
