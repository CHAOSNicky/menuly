#!/usr/bin/env bash
# Build one release package (doc 10 §4.1):
#   dist/menuly-<git sha>.tar.zst and .sha256, containing
#     VERSION                 the git SHA
#     bin/menuly              API and worker (linux/arm64)
#     bin/caddy               Caddy (pinned below, built from source; checksums by the Go module mirror)
#     web/<app>/              built front ends (pnpm build)
#     web/site/               main site placeholder, if static/site exists
#     static/error-pages/     error pages served by Caddy (D-85)
#     instance/               Caddyfile, systemd units and scripts (menuly-deploy installs them)
# Run from the repository root after `pnpm install --frozen-lockfile`.
set -euo pipefail
CADDY_VERSION=v2.11.9
root=$(git rev-parse --show-toplevel)
cd "$root"
sha=$(git rev-parse HEAD)
[ -z "$(git status --porcelain)" ] || { echo "working tree not clean" >&2; exit 1; }
out=$root/dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$out" "$stage/bin" "$stage/web" "$stage/static"

echo "$sha" >"$stage/VERSION"
# nodynamic: the WebP encoder does not look for the machine's libwebp, and the
# binary stays statically linked.
(cd services/api && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags nodynamic -trimpath \
  -ldflags "-s -w -X github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo.Version=$sha" \
  -o "$stage/bin/menuly" ./cmd/menuly)
# Read the module cache before the GOPATH override below, which would
# otherwise apply to this lookup and put the read-only cache in $gobin.
modcache=$(go env GOMODCACHE)
gobin=$(mktemp -d)
GOBIN="" GOPATH="$gobin" GOMODCACHE="$modcache" CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go install -trimpath -ldflags "-s -w" "github.com/caddyserver/caddy/v2/cmd/caddy@$CADDY_VERSION"
cp "$gobin/bin/linux_arm64/caddy" "$stage/bin/caddy"
rm -rf "$gobin"

pnpm build
for app in public-menu restaurant-dashboard admin-dashboard; do
  cp -R "apps/$app/dist" "$stage/web/$app"
done
[ ! -d static/site ] || cp -R static/site "$stage/web/site"
cp -R static/error-pages "$stage/static/error-pages"
cp -R infra/instance "$stage/instance"

# Readable by the caddy and menuly users on the instance.
chmod -R u=rwX,go=rX "$stage"
pkg="menuly-$sha.tar.zst"
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$(git log -1 --format=%ct)" \
  -C "$stage" -cf - . | zstd -q -19 -o "$out/$pkg" -f
(cd "$out" && sha256sum "$pkg" >"$pkg.sha256")
echo "$out/$pkg"
