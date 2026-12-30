package authz

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// CSRFHeader carries the session's CSRF token on unsafe methods, or "1" on a
// pre-session route (doc 03 §4 item 2).
const CSRFHeader = "X-Menuly-CSRF"

// preSessionCSRF is the header value of a Public route's unsafe request.
const preSessionCSRF = "1"

// Config is what the access middleware of one group needs.
type Config struct {
	App        identity.App  // the group's app: its cookie, sessions and origin
	Pool       *pgxpool.Pool // app_tenant
	Keys       identity.Keys // the CSRF key
	Sessions   *identity.Sessions
	Domain     string           // MENULY_DOMAIN
	OriginPort string           // MENULY_ORIGIN_PORT (local only)
	Now        func() time.Time // nil: the wall clock
}

// Middleware is the access middleware of one group (doc 03 §6): duplicate
// cookie check, session, second factor, CSRF, tenant and capability.
type Middleware struct {
	cfg      Config
	origin   string
	accessed *accessSet // internal.restaurant_accessed marks (admin group only)
}

// NewMiddleware returns the middleware of the group of cfg.App.
func NewMiddleware(cfg Config) *Middleware {
	g := httpx.GroupApp
	if cfg.App == identity.AppAdmin {
		g = httpx.GroupAdmin
	}
	return &Middleware{cfg: cfg, origin: httpx.Origin(g, cfg.Domain, cfg.OriginPort), accessed: newAccessSet(maxAccessEntries)}
}

func (m *Middleware) now() time.Time {
	if m.cfg.Now != nil {
		return m.cfg.Now()
	}
	return time.Now()
}

// Principal is who a request acts for, put in the context by the middleware.
// RoleKeys are for the audit actor and the session endpoint, never for
// checks: code checks Capabilities (invariant 12).
type Principal struct {
	UserID       uuid.UUID
	Kind         string // internal | restaurant
	App          identity.App
	RoleKeys     []string
	Capabilities []Capability
	RestaurantID uuid.UUID // the {rid} of a restaurant route; zero otherwise
	SessionID    uuid.UUID
	DeviceClass  string // the session's: mobile | tablet | desktop

	grantedBy string // the role that grants the route's capability (the audit actor's role)
}

// Has reports whether the principal holds c.
func (p Principal) Has(c Capability) bool { return slices.Contains(p.Capabilities, c) }

type principalKey struct{}

// PrincipalFrom returns the principal of an authenticated request.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// refusal is an answer of the middleware: a problem with a fixed code.
type refusal struct {
	status int
	code   string
}

func (r refusal) Error() string { return fmt.Sprintf("%d %s", r.status, r.code) }

var (
	errUnauthenticated = refusal{http.StatusUnauthorized, "unauthenticated"}
	errMFARequired     = refusal{http.StatusUnauthorized, "mfa_required"}
	errCSRF            = refusal{http.StatusForbidden, "csrf"}
	errNotFound        = refusal{http.StatusNotFound, "not_found"}
	errAccessClosed    = refusal{http.StatusForbidden, "restaurant_access_closed"}
	errReadOnly        = refusal{http.StatusForbidden, "restaurant_read_only"}
	errForbiddenCap    = refusal{http.StatusForbidden, "forbidden_capability"}
)

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var rf refusal
	if errors.As(err, &rf) {
		httpx.WriteStatus(w, r, rf.status, rf.code)
		return
	}
	httpx.WriteError(w, r, err)
}

func unsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// wrap returns h behind the checks of rule. A table without a middleware (nil
// m) has only Public, Loopback and HostCheck routes.
func (rs *Routes) wrap(rule Rule, h http.Handler) http.Handler {
	switch rule.Access {
	case Diner:
		return rs.diner.wrap(h)
	case PublicMenu:
		return rs.diner.publicMenu(h)
	case PublicPage:
		return rs.diner.publicPage(h)
	case Loopback:
		return httpx.LoopbackOnly(h)
	case HostCheck:
		return httpx.HostCheckOnly(rs.domain, h)
	case Public:
		if rs.m == nil {
			return hostIndependentPublic(h)
		}
		return rs.m.public(h)
	default:
		return rs.m.authenticated(rule, h)
	}
}

// hostIndependentPublic serves safe methods only: a route outside the groups
// has no origin to check an unsafe request against.
func hostIndependentPublic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unsafeMethod(r.Method) {
			fail(w, r, errCSRF)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// public checks a pre-session route: on unsafe methods the exact Origin and
// the header value "1".
func (m *Middleware) public(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.sessionCookie(r) // logs a duplicate; the route needs no session
		if unsafeMethod(r.Method) && (r.Header.Get("Origin") != m.origin || r.Header.Get(CSRFHeader) != preSessionCSRF) {
			fail(w, r, errCSRF)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sessionCookie returns the group's session cookie. A duplicate (a cookie
// tossed from a sibling subdomain, doc 12) is logged, without any value, and
// the request is unauthenticated.
func (m *Middleware) sessionCookie(r *http.Request) (string, bool) {
	raw, ok, dup := identity.ReadSessionCookie(r, m.cfg.App)
	if dup {
		httpx.Logger(r).WarnContext(r.Context(), "duplicate session cookie", "app", string(m.cfg.App))
	}
	return raw, ok
}

// authenticated runs the checks in the order of doc 03 §6: session, second
// factor, CSRF, tenant, capability.
func (m *Middleware) authenticated(rule Rule, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, sess, err := m.check(r, rule)
		if err != nil {
			fail(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), principalKey{}, p)
		ctx = identity.WithSession(ctx, sess)
		ctx = logging.WithUserID(ctx, p.UserID)
		if p.RestaurantID != uuid.Nil {
			ctx = logging.WithRestaurantID(ctx, p.RestaurantID)
		}
		ctx = audit.WithActor(ctx, audit.Actor{Kind: p.Kind, UserID: p.UserID, Role: actorRole(p), DeviceClass: p.DeviceClass})
		ctx = audit.WithSource(ctx, string(p.App))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// actorRole is the role a request acts in: the membership's role, or the
// first internal role that grants the route's capability.
func actorRole(p Principal) string {
	if p.grantedBy != "" || len(p.RoleKeys) == 0 {
		return p.grantedBy
	}
	return p.RoleKeys[0]
}

func (m *Middleware) check(r *http.Request, rule Rule) (Principal, identity.Session, error) {
	ctx := r.Context()
	raw, ok := m.sessionCookie(r)
	if !ok {
		return Principal{}, identity.Session{}, errUnauthenticated
	}
	now := m.now()
	sess, err := m.cfg.Sessions.Lookup(ctx, m.cfg.Pool, raw, m.cfg.App, now)
	if errors.Is(err, identity.ErrNoSession) {
		return Principal{}, identity.Session{}, errUnauthenticated
	}
	if err != nil {
		return Principal{}, identity.Session{}, fmt.Errorf("look up session: %w", err)
	}

	kind := "restaurant"
	if m.cfg.App == identity.AppAdmin {
		kind = "internal"
	}
	var u userState
	if err := db.InTenantTx(ctx, m.cfg.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		u, err = loadUser(ctx, tx, sess.UserID)
		return err
	}); err != nil {
		return Principal{}, identity.Session{}, err
	}
	if u.status != "active" || u.kind != kind {
		return Principal{}, identity.Session{}, errUnauthenticated
	}
	// Internal users always need the second factor; restaurant users once
	// they have enrolled one (D-36).
	if rule.Access != PreMFA && (m.cfg.App == identity.AppAdmin || u.factorEnrolled) && !sess.MFAVerified {
		return Principal{}, identity.Session{}, errMFARequired
	}
	if unsafeMethod(r.Method) {
		if r.Header.Get("Origin") != m.origin || !identity.CheckCSRF(m.cfg.Keys, sess.ID, r.Header.Get(CSRFHeader)) {
			return Principal{}, identity.Session{}, errCSRF
		}
	}
	if err := m.cfg.Sessions.Touch(ctx, m.cfg.Pool, sess, now); err != nil {
		return Principal{}, identity.Session{}, fmt.Errorf("touch session: %w", err)
	}

	p := Principal{UserID: sess.UserID, Kind: kind, App: m.cfg.App, SessionID: sess.ID, DeviceClass: sess.DeviceClass}
	switch rule.Access {
	case Restaurant:
		err = m.restaurantAccess(ctx, r, &p, rule)
	case Internal:
		err = m.internalAccess(ctx, &p, rule.Capability)
	case InternalRestaurant:
		err = m.internalRestaurantAccess(ctx, r, &p, rule.Capability, sess, now)
	default:
	}
	return p, sess, err
}

// restaurantID parses {rid}; anything but a UUID is an unknown restaurant.
func restaurantID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "rid"))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errNotFound
	}
	return id, nil
}

// restaurantAccess resolves {rid} for a restaurant user: an active membership
// (read through restaurant_memberships.self_read), the restaurant's dashboard
// access not 'none', a read-only restaurant refusing unsafe methods (D-04:
// every restaurant role is read-only then) except on a route that only finishes
// what was open (Rule.WhileReadOnly), then the capability from the
// membership's role. The read-only check comes after the 404 check, so
// another restaurant's ID is never told apart, and before the capability
// check.
func (m *Middleware) restaurantAccess(ctx context.Context, r *http.Request, p *Principal, rule Rule) error {
	c := rule.Capability
	rid, err := restaurantID(r)
	if err != nil {
		return err
	}
	var access, role string
	var caps []string
	err = db.InTenantTx(ctx, m.cfg.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
SELECT r.dashboard_access, ro.key,
       coalesce(array_agg(rc.capability) FILTER (WHERE rc.capability IS NOT NULL), '{}')
FROM restaurant_memberships m
JOIN restaurants r ON r.id = m.restaurant_id
JOIN roles ro ON ro.id = m.role_id AND ro.scope = 'restaurant'
LEFT JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
WHERE m.user_id = $1 AND m.restaurant_id = $2 AND m.status = 'active'
GROUP BY r.dashboard_access, ro.key`, p.UserID, rid).Scan(&access, &role, &caps)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return fmt.Errorf("load membership: %w", err)
	}
	if access == "none" {
		return errAccessClosed
	}
	if access == "read_only" && unsafeMethod(r.Method) && !rule.WhileReadOnly {
		return errReadOnly
	}
	p.RestaurantID = rid
	p.RoleKeys = []string{role}
	p.Capabilities = known(caps)
	p.grantedBy = role
	if !p.Has(c) {
		return errForbiddenCap
	}
	return nil
}

// internalAccess loads the internal user's roles and checks the capability.
func (m *Middleware) internalAccess(ctx context.Context, p *Principal, c Capability) error {
	if err := db.InTenantTx(ctx, m.cfg.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) error {
		return loadInternalRoles(ctx, tx, p, c)
	}); err != nil {
		return err
	}
	if !p.Has(c) {
		return errForbiddenCap
	}
	return nil
}

// internalRestaurantAccess resolves {rid} for an internal user: only a holder
// of restaurants.access_all gets app.internal_access, then the restaurant must
// be visible through app_internal_user_sees (D-08), then the capability.
func (m *Middleware) internalRestaurantAccess(ctx context.Context, r *http.Request, p *Principal, c Capability, sess identity.Session, now time.Time) error {
	rid, err := restaurantID(r)
	if err != nil {
		return err
	}
	var mode string
	if err := db.InTenantTx(ctx, m.cfg.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) error {
		if err := loadInternalRoles(ctx, tx, p, c); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT internal_access_mode FROM platform_settings`).Scan(&mode); err != nil {
			return fmt.Errorf("load internal access mode: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	if !p.Has(RestaurantsAccessAll) {
		return errNotFound
	}
	var sees bool
	err = db.InTenantTx(ctx, m.cfg.Pool, db.Scope{UserID: p.UserID, InternalAccess: mode}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT app_internal_user_sees(id) FROM restaurants WHERE id = $1`, rid).Scan(&sees)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !sees) {
		return errNotFound
	}
	if err != nil {
		return fmt.Errorf("resolve restaurant: %w", err)
	}
	p.RestaurantID = rid
	if !p.Has(c) {
		return errForbiddenCap
	}
	return m.recordAccess(ctx, p, sess, now)
}

// recordAccess records internal.restaurant_accessed on an internal user's
// first granted request for a restaurant in a session (doc 09 §4.4). The
// event is written as app_tenant inside the restaurant's scope, under RLS, in
// its own transaction. A failure fails the request (500, and the pair stays
// unmarked, so the next request tries again): access to a restaurant's data
// without its audit record is not acceptable, and the cost is one retry of
// the first request after a database fault.
func (m *Middleware) recordAccess(ctx context.Context, p *Principal, sess identity.Session, now time.Time) error {
	return m.accessed.once(sess.ID, p.RestaurantID, sess.AbsoluteExpiresAt, now, func() error {
		actx := audit.WithActor(ctx, audit.Actor{Kind: p.Kind, UserID: p.UserID, Role: actorRole(*p), DeviceClass: p.DeviceClass})
		actx = audit.WithSource(actx, string(p.App))
		err := db.InTenantTx(actx, m.cfg.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, func(tx pgx.Tx) error {
			_, err := audit.Record(actx, tx, audit.Event{
				Name:         "internal.restaurant_accessed",
				RestaurantID: p.RestaurantID,
				TargetType:   "restaurant",
				TargetID:     p.RestaurantID,
			})
			return err
		})
		if err != nil {
			return fmt.Errorf("record internal.restaurant_accessed: %w", err)
		}
		return nil
	})
}

type userState struct {
	kind, status   string
	factorEnrolled bool
}

func loadUser(ctx context.Context, tx pgx.Tx, id uuid.UUID) (userState, error) {
	var u userState
	err := tx.QueryRow(ctx, `
SELECT u.kind, u.status,
       EXISTS (SELECT 1 FROM totp_factors f WHERE f.user_id = u.id AND f.enrolled_at IS NOT NULL)
FROM users u WHERE u.id = $1`, id).Scan(&u.kind, &u.status, &u.factorEnrolled)
	if errors.Is(err, pgx.ErrNoRows) {
		return userState{}, errUnauthenticated
	}
	if err != nil {
		return userState{}, fmt.Errorf("load user: %w", err)
	}
	return u, nil
}

// loadInternalRoles fills the principal's internal roles and capabilities,
// and the first role (by key) that grants c.
func loadInternalRoles(ctx context.Context, tx pgx.Tx, p *Principal, c Capability) error {
	rows, err := tx.Query(ctx, `
SELECT ro.key, coalesce(array_agg(rc.capability) FILTER (WHERE rc.capability IS NOT NULL), '{}')
FROM internal_role_assignments a
JOIN roles ro ON ro.id = a.role_id AND ro.scope = 'internal'
LEFT JOIN role_capabilities rc ON rc.role_id = ro.id
WHERE a.user_id = $1
GROUP BY ro.key ORDER BY ro.key`, p.UserID)
	if err != nil {
		return fmt.Errorf("load internal roles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var caps []string
		if err := rows.Scan(&key, &caps); err != nil {
			return fmt.Errorf("load internal roles: %w", err)
		}
		p.RoleKeys = append(p.RoleKeys, key)
		granted := known(caps)
		if p.grantedBy == "" && slices.Contains(granted, c) {
			p.grantedBy = key
		}
		for _, g := range granted {
			if !slices.Contains(p.Capabilities, g) {
				p.Capabilities = append(p.Capabilities, g)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("load internal roles: %w", err)
	}
	return nil
}

// known keeps the stored capabilities this release knows; an unknown one
// grants nothing (D-75).
func known(stored []string) []Capability {
	out := make([]Capability, 0, len(stored))
	for _, s := range stored {
		if Known(s) {
			out = append(out, Capability(s))
		}
	}
	slices.Sort(out)
	return out
}
