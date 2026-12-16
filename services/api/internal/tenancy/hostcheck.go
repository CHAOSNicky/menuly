package tenancy

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// HostStore answers which slug a restaurant has now. store.Queries (sqlc, on
// the app_public pool) implements it.
type HostStore interface {
	// CurrentSlugFor returns the current slug of the restaurant that holds or
	// held slug, or pgx.ErrNoRows when none ever did.
	CurrentSlugFor(ctx context.Context, slug string) (string, error)
}

const (
	// maxOriginalURI bounds the path and query a redirect carries.
	maxOriginalURI = 2048
	// maxHostLabelLog bounds the host label of public.host_not_found.
	maxHostLabelLog = 63
)

// NewHostCheck returns the handler of GET /internal/host-check, which Caddy's
// forward_auth calls for every request to a restaurant host (<slug>.<domain>)
// with the visitor's Host and the original request URI in
// X-Menuly-Original-URI. It answers
//
//   - 200 for a current slug: Caddy goes on to serve the menu;
//   - 301 with Location https://<current slug>.<domain><path> for a retired
//     slug, which Caddy returns to the visitor as it is (D-02: the old address
//     redirects permanently);
//   - 404 for a slug no restaurant ever had, and for a Host that is no
//     restaurant host;
//   - 503 when the database cannot answer.
//
// The path of a redirect is the visitor's input: it must start with a single
// "/" and hold only printable ASCII, otherwise the redirect goes to the root
// of the restaurant's host, so no value of the header can send a visitor to
// another host. A port in the Host (local development) is kept. Every answer
// is Cache-Control: no-store. There is no cache: a slug change must redirect
// at once, and the lookup is one indexed query.
//
// It must be mounted behind httpx.HostCheckOnly (authz.HostCheck): only a
// loopback peer may call it.
func NewHostCheck(domain string, store HostStore, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		host, port := splitHostPort(r.Host)
		slug, ok := ParseRestaurantHost(host, domain)
		if !ok || !validPort(port) {
			httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		current, err := store.CurrentSlugFor(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			audit.LogEvent(r.Context(), logger, "public.host_not_found",
				slog.String("host_label", truncate(slug, maxHostLabelLog)), slog.Int("status", http.StatusNotFound))
			httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			logger.ErrorContext(r.Context(), "host check: slug lookup failed", "error", err)
			httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "unavailable")
			return
		}
		if current == slug {
			w.WriteHeader(http.StatusOK)
			return
		}
		target := "https://" + current + "." + strings.TrimSuffix(strings.ToLower(domain), ".")
		if port != "" {
			target += ":" + port
		}
		w.Header().Set("Location", target+redirectPath(r.Header.Get("X-Menuly-Original-URI")))
		w.WriteHeader(http.StatusMovedPermanently)
	})
}

// splitHostPort separates a Host header value into host and port ("" when
// there is none).
func splitHostPort(hostport string) (host, port string) {
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		return h, p
	}
	return hostport, ""
}

// validPort accepts no port, or up to five digits (a Host header is the
// visitor's; only digits may reach a Location).
func validPort(p string) bool {
	if p == "" {
		return true
	}
	if len(p) > 5 {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < '0' || p[i] > '9' {
			return false
		}
	}
	return true
}

// redirectPath returns the path and query a redirect may carry: uri when it
// starts with one "/" (not "//" or "/\", which a browser reads as another host)
// and holds only printable ASCII (no control character, space, backslash or
// non-ASCII byte) within 2048 bytes; otherwise "/".
func redirectPath(uri string) string {
	if uri == "" || len(uri) > maxOriginalURI || uri[0] != '/' {
		return "/"
	}
	if len(uri) > 1 && (uri[1] == '/' || uri[1] == '\\') {
		return "/"
	}
	for i := 0; i < len(uri); i++ {
		if uri[i] <= 0x20 || uri[i] >= 0x7f || uri[i] == '\\' {
			return "/"
		}
	}
	return uri
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
