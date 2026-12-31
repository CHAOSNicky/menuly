// Package qr serves the printed QR codes of restaurants and tables (D-03,
// doc 03 §12).
package qr

import (
	"crypto/sha256"
	_ "embed" // the unknown-code page
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/qr/store"
)

var codePattern = regexp.MustCompile(`^[a-z2-7]{12}$`)

// URL is what a QR code holds: the main site at origin, which redirects to the
// restaurant's address of the day.
func URL(origin, code string) string { return origin + "/q/" + code }

//go:embed notfound.html
var unknownPage []byte

// unknownCSP allows the one style element of the page and nothing else.
var unknownCSP = func() string {
	_, rest, _ := strings.Cut(string(unknownPage), "<style>")
	style, _, _ := strings.Cut(rest, "</style>")
	sum := sha256.Sum256([]byte(style))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

// Redirect is GET /q/{code} on the main site: the printed code of a restaurant
// goes to its menu, the code of a table to the table's page. An unknown or
// removed code gets a page that names no restaurant.
type Redirect struct {
	Public *pgxpool.Pool // app_public
	Origin func(slug string) string
	Logger *slog.Logger
}

func (h *Redirect) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	code := chi.URLParam(r, "code")
	if !codePattern.MatchString(code) {
		writeUnknown(w)
		return
	}
	target, err := store.New(h.Public).TargetOfCode(r.Context(), code)
	if errors.Is(err, pgx.ErrNoRows) {
		writeUnknown(w)
		return
	}
	if err != nil {
		// Caddy shows its "unavailable" page for a 503.
		h.Logger.ErrorContext(r.Context(), "qr redirect: look up the code", "error", err)
		httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "unavailable")
		return
	}
	kind, path := "restaurant", "/"
	if target.IsTable {
		kind, path = "table", "/t/"+code
	}
	audit.LogEvent(r.Context(), h.Logger, "public.qr_redirected", slog.String("kind", kind),
		slog.String("restaurant_id", target.ID.String()), slog.String("restaurant_status", target.Status),
		slog.Int("status", http.StatusFound))
	//nolint:gosec // G710: the slug passes the database's slug check and the code passes codePattern; the host ends in our domain.
	http.Redirect(w, r, h.Origin(target.Slug)+path, http.StatusFound)
}

func writeUnknown(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", unknownCSP)
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(unknownPage)
}
