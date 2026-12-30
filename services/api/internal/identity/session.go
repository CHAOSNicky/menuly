package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// App is the dashboard a session belongs to. The two apps have separate
// cookies and separate lifetimes (D-01, D-100).
type App string

const (
	// AppAdmin is the internal dashboard.
	AppAdmin App = "admin"
	// AppRestaurant is the restaurant dashboard.
	AppRestaurant App = "restaurant"
)

// ErrNoSession means the token is unknown, revoked or expired.
var ErrNoSession = errors.New("identity: no such session")

// touchInterval is the least time between two writes of last_seen_at.
const touchInterval = time.Minute

// CookieName is the host-only cookie of an app (doc 03 §4 item 3a, doc 12).
func CookieName(app App) string {
	if app == AppAdmin {
		return "__Host-menuly_admin"
	}
	return "__Host-menuly_app"
}

func lifetimes(app App) (idle, absolute time.Duration) {
	if app == AppAdmin {
		return AdminSessionIdle, AdminSessionAbsolute
	}
	return AppSessionIdle, AppSessionAbsolute
}

// Session is a live server-side session.
type Session struct {
	ID, UserID        uuid.UUID
	App               App
	MFAVerified       bool
	DeviceClass       string
	LastSeenAt        time.Time
	IdleExpiresAt     time.Time
	AbsoluteExpiresAt time.Time
}

type sessionCtxKey struct{}

// WithSession returns a context that carries the request's session; the
// access middleware sets it once the session is checked.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionCtxKey{}, s)
}

// SessionFrom returns the session set by WithSession.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionCtxKey{}).(Session)
	return s, ok
}

// Sessions creates, finds and revokes sessions. The zero value uses the wall
// clock; tests set Now.
type Sessions struct {
	Now func() time.Time
}

func (s *Sessions) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func capIdle(idle, absolute time.Time) time.Time {
	if idle.After(absolute) {
		return absolute
	}
	return idle
}

// Create starts a session for the user in the app and returns the raw cookie
// token; only its SHA-256 is stored. The session has no completed second
// factor: use Rotate when the factor completes.
func (s *Sessions) Create(ctx context.Context, tx pgx.Tx, userID uuid.UUID, app App, deviceClass string) (string, Session, error) {
	now := s.now()
	idle, abs := lifetimes(app)
	return s.insert(ctx, tx, now, Session{
		ID: ids.New(), UserID: userID, App: app, DeviceClass: deviceClass,
		LastSeenAt: now, IdleExpiresAt: now.Add(idle), AbsoluteExpiresAt: now.Add(abs),
	}, false)
}

// insert stores n; now is the one clock reading of the operation.
func (s *Sessions) insert(ctx context.Context, tx pgx.Tx, now time.Time, n Session, mfa bool) (string, Session, error) {
	raw, hash := NewToken()
	arg := store.InsertSessionParams{
		ID: n.ID, UserID: n.UserID, TokenHash: hash, App: string(n.App), Now: ts(now),
		IdleExpiresAt: ts(n.IdleExpiresAt), AbsoluteExpiresAt: ts(n.AbsoluteExpiresAt),
		DeviceClass: pgtype.Text{String: n.DeviceClass, Valid: n.DeviceClass != ""},
	}
	if mfa {
		arg.MfaVerifiedAt = ts(now)
	}
	if err := store.New(tx).InsertSession(ctx, arg); err != nil {
		return "", Session{}, err
	}
	n.MFAVerified = mfa
	n.LastSeenAt = now
	return raw, n, nil
}

// Rotate replaces a live session with a new ID and token when the second
// factor completes (doc 12); login itself uses Create. The user and the
// absolute expiry carry over, so rotation never extends a session's life. The
// old session is revoked, and ErrNoSession is returned, creating nothing, when
// it no longer is live.
func (s *Sessions) Rotate(ctx context.Context, tx pgx.Tx, old Session, mfaVerified bool) (string, Session, error) {
	now := s.now()
	idle, _ := lifetimes(old.App)
	n := Session{
		ID: ids.New(), UserID: old.UserID, App: old.App, DeviceClass: old.DeviceClass,
		LastSeenAt: now, IdleExpiresAt: capIdle(now.Add(idle), old.AbsoluteExpiresAt), AbsoluteExpiresAt: old.AbsoluteExpiresAt,
	}
	// The revoke is the guard: a session that was revoked or expired meanwhile
	// (logout, revoke-all, a concurrent rotation) is not replaced.
	revoked, err := store.New(tx).RevokeLiveSession(ctx, store.RevokeLiveSessionParams{ID: old.ID, Now: ts(now)})
	if err != nil {
		return "", Session{}, err
	}
	if revoked == 0 {
		return "", Session{}, ErrNoSession
	}
	return s.insert(ctx, tx, now, n, mfaVerified)
}

// Lookup finds the live session of a raw cookie token issued for app. It
// returns ErrNoSession for an unknown, revoked or expired one, and for a token
// of the other app.
func (s *Sessions) Lookup(ctx context.Context, q store.DBTX, raw string, app App, now time.Time) (Session, error) {
	if raw == "" {
		return Session{}, ErrNoSession
	}
	r, err := store.New(q).SessionByTokenHash(ctx, store.SessionByTokenHashParams{TokenHash: HashToken(raw), App: string(app), Now: ts(now)})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	return Session{
		ID: r.ID, UserID: r.UserID, App: App(r.App), MFAVerified: r.MfaVerifiedAt.Valid,
		DeviceClass: r.DeviceClass.String, LastSeenAt: r.LastSeenAt.Time,
		IdleExpiresAt: r.IdleExpiresAt.Time, AbsoluteExpiresAt: r.AbsoluteExpiresAt.Time,
	}, nil
}

// Touch moves the idle expiry of a session that is in use, at most once a
// minute; the absolute expiry never changes.
func (s *Sessions) Touch(ctx context.Context, q store.DBTX, sess Session, now time.Time) error {
	if now.Sub(sess.LastSeenAt) < touchInterval {
		return nil
	}
	idle, _ := lifetimes(sess.App)
	return store.New(q).TouchSession(ctx, store.TouchSessionParams{
		ID: sess.ID, Now: ts(now), IdleExpiresAt: ts(capIdle(now.Add(idle), sess.AbsoluteExpiresAt)),
		TouchedBefore: ts(now.Add(-touchInterval)),
	})
}

// Revoke ends a session. The sessions table has no reason column: the caller's
// auth.session_revoked event carries it.
func (s *Sessions) Revoke(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return store.New(tx).RevokeSession(ctx, store.RevokeSessionParams{ID: id, Now: ts(s.now())})
}

// RevokeAllForUser ends every live session of the user except one; pass
// uuid.Nil to keep none. It returns how many sessions it ended.
func (s *Sessions) RevokeAllForUser(ctx context.Context, tx pgx.Tx, userID, except uuid.UUID) (int64, error) {
	return store.New(tx).RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: userID, Now: ts(s.now()), ExceptID: except})
}

// EndClosedSessions ends the restaurant sessions of the members of a restaurant
// whose dashboard access closed and who have no other open restaurant (D-04).
// It does nothing while the restaurant is open. It returns how many it ended.
func EndClosedSessions(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (int64, error) {
	ended, err := store.New(tx).EndClosedRestaurantSessions(ctx, store.EndClosedRestaurantSessionsParams{
		RestaurantID: rid, Now: ts(now)})
	if err != nil {
		return 0, fmt.Errorf("end the sessions of a closed restaurant: %w", err)
	}
	return ended, nil
}

// ReadSessionCookie returns the session cookie of the app. Every Cookie header
// value is searched for the exact, case-sensitive name; more than one
// occurrence (in one header or across several) is a duplicate: ok is false and
// the request is unauthenticated, neither value is used. A sibling subdomain
// can set a cookie for the parent domain, never replace a host-only one, so a
// duplicate is how such a tossed cookie shows itself (doc 12).
func ReadSessionCookie(r *http.Request, app App) (raw string, ok bool, duplicate bool) {
	name := CookieName(app)
	n := 0
	for _, h := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(h, ";") {
			k, v, found := strings.Cut(strings.TrimSpace(part), "=")
			if !found || k != name {
				continue
			}
			n++
			raw = strings.Trim(v, `"`)
		}
	}
	switch {
	case n > 1:
		return "", false, true
	case n == 1 && raw != "":
		return raw, true, false
	}
	return "", false, false
}

func newCookie(app App, value string, expires time.Time, maxAge int) *http.Cookie {
	if app == AppAdmin {
		return &http.Cookie{Name: CookieName(app), Value: value, Path: "/", Expires: expires, MaxAge: maxAge,
			Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	}
	return &http.Cookie{Name: CookieName(app), Value: value, Path: "/", Expires: expires, MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// SetSessionCookie sets the host-only session cookie: Secure, HttpOnly,
// Path=/, no Domain, Lax for the restaurant app and Strict for admin.
func SetSessionCookie(w http.ResponseWriter, app App, raw string, absoluteExpiry time.Time) {
	http.SetCookie(w, newCookie(app, raw, absoluteExpiry, 0))
}

// ClearSessionCookie tells the browser to drop the cookie.
func ClearSessionCookie(w http.ResponseWriter, app App) {
	http.SetCookie(w, newCookie(app, "", time.Unix(0, 0), -1))
}

// CSRFToken is base64url(HMAC-SHA256(k.CSRF, session ID)). Nothing is stored;
// a new session has a new token.
func CSRFToken(k Keys, sessionID uuid.UUID) string {
	m := hmac.New(sha256.New, k.CSRF)
	m.Write(sessionID[:])
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// CheckCSRF compares a presented token with the session's, in constant time.
func CheckCSRF(k Keys, sessionID uuid.UUID, got string) bool {
	return subtle.ConstantTimeCompare([]byte(CSRFToken(k, sessionID)), []byte(got)) == 1
}
