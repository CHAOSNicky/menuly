// Package buildinfo exposes the release identifier of the running binary.
package buildinfo

// Version is the release identifier (git SHA in CI builds). It is set at build time:
//
//	go build -ldflags "-X github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo.Version=<sha>"
var Version = "dev"
