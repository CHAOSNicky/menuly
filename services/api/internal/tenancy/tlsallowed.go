// Package tenancy holds restaurant hosts and slugs.
//
// T4 has only Caddy's on-demand TLS check: Caddy asks the API whether it may
// obtain a certificate for a host before it does (D-95).
package tenancy

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// Store answers whether a slug is known. store.Queries (sqlc, on the
// app_public pool) implements it.
type Store interface {
	SlugKnown(ctx context.Context, slug string) (bool, error)
}

// slugPattern is the D-02 slug rule without the lookahead of doc 05's check
// (Go's RE2 has none): a–z and 0–9 in groups separated by single hyphens.
// The length rule (3–40) is checked separately.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const (
	minSlugLen = 3
	maxSlugLen = 40
	// maxHostLen bounds the work for hostile input; a DNS name has at most 253.
	maxHostLen = 253
)

// ParseRestaurantHost returns the slug of a restaurant host "<slug>.<base>".
// It lower-cases the value, accepts one trailing dot, and rejects ports,
// nested labels, the bare domain, the hosts "app" and "admin", and any label
// that is not a valid slug (punycode contains "--" and is rejected).
func ParseRestaurantHost(host, base string) (slug string, ok bool) {
	if host == "" || len(host) > maxHostLen {
		return "", false
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	label, found := strings.CutSuffix(host, "."+base)
	if !found || label == "" || strings.Contains(label, ".") {
		return "", false
	}
	if len(label) < minSlugLen || len(label) > maxSlugLen || !slugPattern.MatchString(label) {
		return "", false
	}
	if label == "app" || label == "admin" {
		return "", false
	}
	return label, true
}

// NewTLSAllowed returns the handler of GET /internal/tls/allowed?domain=<host>.
// It answers 200 for the host of a current or retired restaurant slug and 404
// for everything else; a database error is a 503 problem, which Caddy treats
// as "no". It must be mounted behind httpx.LoopbackOnly.
func NewTLSAllowed(base string, store Store, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug, ok := ParseRestaurantHost(r.URL.Query().Get("domain"), base)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		known, err := store.SlugKnown(r.Context(), slug)
		if err != nil {
			logger.ErrorContext(r.Context(), "tls ask: slug lookup failed", "error", err)
			httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "unavailable")
			return
		}
		if !known {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}
