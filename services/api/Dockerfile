# Menuly API and worker image (design §3.2): one static binary at /menuly,
# run as `serve` (api), `worker` and `migrate up` by the ECS task definitions
# in infra/ecs/. Build context: services/api.
#
# Base images are pinned by digest; update them deliberately (tag in the
# comment). T9 (image processing with libvips) will need a CGO build and a
# base with libvips; until then the binary is static.

# golang:1.27.5-alpine
# The build stage runs on the runner's platform and cross-compiles for arm64 (no emulation).
FROM --platform=$BUILDPLATFORM golang@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
    go build -trimpath -ldflags="-s -w -X github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo.Version=${VERSION}" -o /out/menuly ./cmd/menuly

# gcr.io/distroless/static-debian12:nonroot (no shell, no package manager)
FROM gcr.io/distroless/static-debian12@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/menuly /menuly
USER nonroot:nonroot
EXPOSE 8443
ENTRYPOINT ["/menuly"]
CMD ["serve"]
