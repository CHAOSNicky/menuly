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
	"sync"
	"time"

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
	// ASCII only, before lower-casing: strings.ToLower folds some non-ASCII
	// characters into ASCII ones (the Kelvin sign into "k").
	for i := 0; i < len(host); i++ {
		if host[i] >= 0x80 {
			return "", false
		}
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
// It answers 200 for the host of a current or retired restaurant slug and a
// 404 problem (the same as an unknown path) for everything else; a database
// error is a 503 problem, which Caddy treats as "no". It must be mounted behind httpx.LoopbackOnly.
func NewTLSAllowed(base string, store Store, logger *slog.Logger) http.Handler {
	cache := newSlugCache()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug, ok := ParseRestaurantHost(r.URL.Query().Get("domain"), base)
		if !ok {
			httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
			return
		}
		known, err := cache.lookup(r.Context(), store, slug)
		if err != nil {
			logger.ErrorContext(r.Context(), "tls ask: slug lookup failed", "error", err)
			httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "unavailable")
			return
		}
		if !known {
			httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}

// Lookups are bounded because any client can start a TLS handshake for any
// name under the domain, and each one reaches this handler: a query timeout,
// and a small cache. A slug that is known stays known (slugs are never
// reused, D-02), so a positive answer is kept; a negative one for a short
// time, so a restaurant created just now waits at most that long.
const (
	queryTimeout = 2 * time.Second
	negativeTTL  = 30 * time.Second
	cacheLimit   = 1024
)

type slugCache struct {
	mu      sync.Mutex
	known   map[string]struct{}
	unknown map[string]time.Time // slug -> when the "no" expires
	now     func() time.Time
	timeout time.Duration
}

func newSlugCache() *slugCache {
	return &slugCache{known: map[string]struct{}{}, unknown: map[string]time.Time{}, now: time.Now, timeout: queryTimeout}
}

func (c *slugCache) lookup(ctx context.Context, store Store, slug string) (bool, error) {
	c.mu.Lock()
	if _, ok := c.known[slug]; ok {
		c.mu.Unlock()
		return true, nil
	}
	if exp, ok := c.unknown[slug]; ok && c.now().Before(exp) {
		c.mu.Unlock()
		return false, nil
	}
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	known, err := store.SlugKnown(ctx, slug)
	if err != nil {
		return false, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if known {
		if len(c.known) >= cacheLimit {
			clear(c.known)
		}
		c.known[slug] = struct{}{}
		delete(c.unknown, slug)
		return true, nil
	}
	if len(c.unknown) >= cacheLimit {
		clear(c.unknown)
	}
	c.unknown[slug] = c.now().Add(negativeTTL)
	return false, nil
}
