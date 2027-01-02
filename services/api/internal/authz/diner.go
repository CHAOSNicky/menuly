package authz

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// phoneKeyBytes is the length of the random key a diner's phone makes.
const phoneKeyBytes = 32

// DinerConfig is what the Diner rule needs.
type DinerConfig struct {
	Public     *pgxpool.Pool // app_public: finds the restaurant of the host
	Tenant     *pgxpool.Pool // app_tenant: switches to app_diner
	Domain     string
	OriginPort string
}

// DinerCaller is who a diner's request acts for: the restaurant of its host
// and the key of the phone, nil when the request carries none.
type DinerCaller struct {
	RestaurantID uuid.UUID
	Key          []byte
}

type dinerKey struct{}

// DinerFrom returns the caller of a request behind the Diner rule.
func DinerFrom(ctx context.Context) (DinerCaller, bool) {
	d, ok := ctx.Value(dinerKey{}).(DinerCaller)
	return d, ok
}

// NewDinerRoutes returns the route table of restaurant hosts; it takes Diner
// PublicMenu and PublicPage rules only.
func NewDinerRoutes(cfg DinerConfig) *Routes {
	return &Routes{diner: &cfg, rules: map[string]Rule{}}
}

// wrap serves a diner of the host's restaurant. There is no sign-in: the
// restaurant comes from the Host header, and only a test restaurant that is
// open for business answers. An unsafe method needs that host's exact Origin.
func (c *DinerConfig) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		slug, ok := httpx.RestaurantSlug(r.Host, c.Domain)
		if !ok {
			fail(w, r, errNotFound)
			return
		}
		if unsafeMethod(r.Method) && r.Header.Get("Origin") != c.origin(slug) {
			fail(w, r, errCSRF)
			return
		}
		rid, err := c.restaurant(r.Context(), slug)
		if err != nil {
			fail(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), dinerKey{}, DinerCaller{RestaurantID: rid, Key: phoneKey(r)})
		ctx = logging.WithRestaurantID(ctx, rid)
		ctx = audit.WithActor(ctx, audit.Actor{Kind: "customer"})
		ctx = audit.WithSource(ctx, "public")
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// publicMenu lets anyone read the public menu of the host's restaurant: the
// slug of the path must be the host's, and every refusal is the same 404. The
// handler sets the caching of what it answers.
func (c *DinerConfig) publicMenu(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		slug, ok := httpx.RestaurantSlug(r.Host, c.Domain)
		if !ok || slug != chi.URLParam(r, "slug") {
			fail(w, r, errNotFound)
			return
		}
		next.ServeHTTP(w, r.WithContext(audit.WithSource(r.Context(), "public")))
	})
}

type pageKey struct{}

// PageSlug is the address of the restaurant host of a PublicPage request.
func PageSlug(ctx context.Context) (string, bool) {
	slug, ok := ctx.Value(pageKey{}).(string)
	return slug, ok
}

// publicPage lets anyone open the first page of a restaurant host. The handler
// sets the caching of what it answers.
func (c *DinerConfig) publicPage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		slug, ok := httpx.RestaurantSlug(r.Host, c.Domain)
		if !ok {
			fail(w, r, errNotFound)
			return
		}
		ctx := context.WithValue(r.Context(), pageKey{}, slug)
		next.ServeHTTP(w, r.WithContext(audit.WithSource(ctx, "public")))
	})
}

func (c *DinerConfig) origin(slug string) string {
	o := "https://" + slug + "." + c.Domain
	if c.OriginPort != "" {
		o += ":" + c.OriginPort
	}
	return o
}

// restaurant finds the test restaurant whose current address is slug. Any
// other restaurant is not found, so a diner never learns why.
func (c *DinerConfig) restaurant(ctx context.Context, slug string) (uuid.UUID, error) {
	var rid uuid.UUID
	err := c.Public.QueryRow(ctx, `SELECT id FROM restaurants WHERE slug = $1`, slug).Scan(&rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("look up the restaurant of a host: %w", err)
	}
	var open bool
	if err := db.InDinerTx(ctx, c.Tenant, rid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT kind = 'test' AND status <> 'paused' AND dashboard_access = 'full'
			FROM restaurants WHERE id = $1`, rid).Scan(&open)
	}); err != nil {
		return uuid.Nil, fmt.Errorf("check the restaurant of a host: %w", err)
	}
	if !open {
		return uuid.Nil, errNotFound
	}
	return rid, nil
}

// phoneKey reads the phone's key from Authorization: Bearer. The header is
// never logged (doc 03 §10).
func phoneKey(r *http.Request) []byte {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(raw) > 64 {
		return nil
	}
	key, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(key) != phoneKeyBytes {
		return nil
	}
	return key
}
