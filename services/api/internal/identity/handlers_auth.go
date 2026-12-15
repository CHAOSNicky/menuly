package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// maxAuthBody bounds the JSON body of an auth request.
const maxAuthBody = 16 << 10

// The mfa states of a session: what it still needs before it reaches
// protected routes.
const (
	MFANone              = "none"
	MFARequired          = "required"
	MFAEnrolmentRequired = "enrolment_required"
)

// dummyVerify is DummyVerify; tests replace it to see that it is called.
var dummyVerify = DummyVerify

// errAccessClosed: every restaurant of the user has closed dashboard access.
var errAccessClosed = errors.New("identity: dashboard access closed")

// AuthHandlers serves the /api/auth/* endpoints of one app. Login is Public;
// the others run behind the access middleware, which puts the session in the
// context (WithSession).
type AuthHandlers struct {
	App      App
	Pool     *pgxpool.Pool // app_tenant
	Keys     Keys
	Sessions *Sessions
	Throttle Throttle
	// KnownCapability keeps the stored capabilities this release knows
	// (authz.Known, D-75); nil keeps every one.
	KnownCapability func(string) bool
}

// userKind is the users.kind of the app's users.
func (h *AuthHandlers) userKind() string {
	if h.App == AppAdmin {
		return "internal"
	}
	return "restaurant"
}

type userJSON struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
	Email    string    `json:"email"`
	Kind     string    `json:"kind"`
	UILocale string    `json:"ui_locale"`
}

type loginRequest struct {
	Email    *string `json:"email"`
	Password *string `json:"password"`
	UILocale *string `json:"ui_locale"`
}

func validLocale(l string) bool { return l == "en" || l == "kn" }

// decode reads one JSON object of at most maxAuthBody bytes into dst,
// refusing unknown fields and trailing data.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAuthBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

func badRequest(w http.ResponseWriter, r *http.Request) {
	httpx.WriteStatus(w, r, http.StatusBadRequest, "invalid_request")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// authLogger is the request logger with the client IP, which only the
// authentication handlers log (doc 09 §5.2).
func (h *AuthHandlers) authLogger(r *http.Request) *slog.Logger {
	return httpx.Logger(r).With(slog.String("client_ip", httpx.ClientIP(r).String()), slog.String("app", string(h.App)))
}

// sessionIDHash is the keyed hash of a session ID in auth events.
func (h *AuthHandlers) sessionIDHash(id uuid.UUID) string { return keyedHash(h.Keys.Lookup, id[:]) }

// Login checks email and password and starts a new session (POST
// /api/auth/login). Every refusal before the password is known to be right
// gives the same 401; the unknown-email path does the same Argon2id work.
func (h *AuthHandlers) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in loginRequest
	if err := decode(w, r, &in); err != nil || in.Email == nil || in.Password == nil ||
		(in.UILocale != nil && !validLocale(*in.UILocale)) {
		badRequest(w, r)
		return
	}
	now := h.Sessions.now()
	log := h.authLogger(r)
	emailHash := EmailHash(h.Keys, *in.Email)
	ipKey := IPKey(IPPrefixHash(h.Keys, httpx.ClientIP(r)))
	failed := func(reason string) {
		audit.LogEvent(ctx, log, "auth.login_failed", slog.String("reason", reason), slog.String("email_hash", emailHash))
	}

	u, err := store.New(h.Pool).UserByEmail(ctx, strings.TrimSpace(*in.Email))
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, fmt.Errorf("load user: %w", err))
		return
	}
	account := EmailKey(emailHash)
	if found {
		account = UserKey(u.ID)
	}
	if err := h.Throttle.Check(ctx, h.Pool, account, ipKey, now); err != nil {
		if errors.Is(err, ErrThrottled) {
			failed("throttled")
			httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
			return
		}
		httpx.WriteError(w, r, err)
		return
	}

	reason := ""
	switch {
	case !found:
		reason = "unknown_user"
	case u.Kind != h.userKind():
		reason = "wrong_app"
	case u.Status == "disabled":
		reason = "disabled"
	case u.Status != "active" || !u.PasswordHash.Valid:
		reason = "unknown_user" // invited: no password yet
	}
	if reason != "" {
		dummyVerify()
	} else {
		ok, err := VerifyPassword(u.PasswordHash.String, *in.Password)
		if err != nil {
			httpx.WriteError(w, r, fmt.Errorf("verify password: %w", err))
			return
		}
		if !ok {
			reason = "bad_password"
		}
	}
	if reason != "" {
		if err := h.Throttle.Fail(ctx, h.Pool, account, ipKey, now); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		failed(reason)
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	locale := u.UiLocale
	if in.UILocale != nil {
		locale = *in.UILocale
	}
	var raw, mfa string
	var sess Session
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: u.ID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		sc, err := h.loadScope(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		if sc.closed() {
			return errAccessClosed
		}
		enrolled, err := q.FactorEnrolled(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("load factor: %w", err)
		}
		mfa = MFANone
		switch {
		case enrolled:
			mfa = MFARequired
		case h.App == AppAdmin:
			mfa = MFAEnrolmentRequired
		}
		raw, sess, err = h.Sessions.Create(ctx, tx, u.ID, h.App, DeviceClass(r.UserAgent()))
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		if in.UILocale != nil {
			if err := q.SetUILocale(ctx, store.SetUILocaleParams{UiLocale: locale, Now: ts(now), ID: u.ID}); err != nil {
				return fmt.Errorf("set ui locale: %w", err)
			}
		}
		// The login is complete only once no second factor is needed; the
		// failure count is cleared then and not by a correct password alone.
		if mfa == MFANone {
			if err := q.SetLastLogin(ctx, store.SetLastLoginParams{Now: ts(now), ID: u.ID}); err != nil {
				return fmt.Errorf("set last login: %w", err)
			}
			if err := h.Throttle.Clear(ctx, tx, account); err != nil {
				return err
			}
		}
		actx := audit.WithSource(audit.WithActor(ctx, audit.Actor{Kind: u.Kind, UserID: u.ID, DeviceClass: sess.DeviceClass}), string(h.App))
		return h.record(actx, tx, sc, audit.Event{Name: "auth.login_succeeded", TargetType: "session", TargetID: sess.ID,
			Payload: map[string]any{"app": string(h.App), "session_id_hash": h.sessionIDHash(sess.ID)}})
	})
	if errors.Is(err, errAccessClosed) {
		failed("access_closed")
		httpx.WriteStatus(w, r, http.StatusForbidden, "restaurant_access_closed")
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	log.InfoContext(ctx, "login", "user_id", u.ID.String(), "mfa", mfa)
	SetSessionCookie(w, h.App, raw, sess.AbsoluteExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       userJSON{ID: u.ID, FullName: u.FullName, Email: u.Email, Kind: u.Kind, UILocale: locale},
		"mfa":        mfa,
		"csrf_token": CSRFToken(h.Keys, sess.ID),
	})
}

// scope is what decides where a user's auth events go: the active
// memberships of a restaurant user, the internal roles of an internal user.
type scope struct {
	internal    bool
	memberships []store.ActiveMembershipsRow
	roles       []store.InternalRolesRow
}

// closed reports a restaurant user whose every active membership belongs to a
// restaurant with closed dashboard access (D-04, D-31). A user without an
// active membership is not closed out.
func (s scope) closed() bool {
	return !s.internal && len(s.memberships) > 0 &&
		!slices.ContainsFunc(s.memberships, func(m store.ActiveMembershipsRow) bool { return m.DashboardAccess != "none" })
}

// loadScope reads the user's memberships (through self_read and member_read)
// or internal roles; tx has app.user_id set.
func (h *AuthHandlers) loadScope(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (scope, error) {
	q := store.New(tx)
	if h.App == AppAdmin {
		roles, err := q.InternalRoles(ctx, userID)
		if err != nil {
			return scope{}, fmt.Errorf("load internal roles: %w", err)
		}
		return scope{internal: true, roles: roles}, nil
	}
	ms, err := q.ActiveMemberships(ctx, userID)
	if err != nil {
		return scope{}, fmt.Errorf("load memberships: %w", err)
	}
	return scope{memberships: ms}, nil
}

// record writes an auth event in the user's scope (doc 09 §4.4, "A (platform
// when internal)"): one platform event for an internal user; one tenant event
// per active membership for a restaurant user, acting in that membership's
// role; a platform event for a restaurant user with no active membership.
func (h *AuthHandlers) record(ctx context.Context, tx pgx.Tx, sc scope, e audit.Event) error {
	actor, _ := audit.ActorFrom(ctx)
	if sc.internal || len(sc.memberships) == 0 {
		if len(sc.roles) > 0 {
			actor.Role = sc.roles[0].Key
		}
		if _, err := audit.Record(audit.WithActor(ctx, actor), tx, e); err != nil {
			return err
		}
		return nil
	}
	for _, m := range sc.memberships {
		if err := setRestaurant(ctx, tx, m.RestaurantID.String()); err != nil {
			return err
		}
		actor.Role = m.Role
		ev := e
		ev.RestaurantID = m.RestaurantID
		if _, err := audit.Record(audit.WithActor(ctx, actor), tx, ev); err != nil {
			return err
		}
	}
	return setRestaurant(ctx, tx, "")
}

// setRestaurant sets app.restaurant_id for the rest of the transaction, so
// each tenant event passes the audit_logs tenant policy.
func setRestaurant(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.restaurant_id', $1, true)`, id); err != nil {
		return fmt.Errorf("set app.restaurant_id: %w", err)
	}
	return nil
}

func textOf(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

// session returns the session the access middleware checked.
func session(w http.ResponseWriter, r *http.Request) (Session, bool) {
	s, ok := SessionFrom(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
	}
	return s, ok
}

// Logout revokes the session and clears its cookie (POST /api/auth/logout).
func (h *AuthHandlers) Logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		if err := h.Sessions.Revoke(ctx, tx, sess.ID, "logout"); err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		sc, err := h.loadScope(ctx, tx, sess.UserID)
		if err != nil {
			return err
		}
		return h.record(ctx, tx, sc, audit.Event{Name: "auth.session_revoked", TargetType: "session", TargetID: sess.ID,
			Payload: map[string]any{"reason": "logout"}})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ClearSessionCookie(w, h.App)
	w.WriteHeader(http.StatusNoContent)
}

type membershipJSON struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	DisplayName  string    `json:"display_name"`
	Role         string    `json:"role"`
	Capabilities []string  `json:"capabilities"`
}

func (h *AuthHandlers) known(caps []string) []string {
	out := []string{}
	for _, c := range caps {
		if h.KnownCapability == nil || h.KnownCapability(c) {
			out = append(out, c)
		}
	}
	return out
}

// Session describes the current session (GET /api/auth/session). A session
// waiting for its second factor gets only its mfa state and CSRF token.
func (h *AuthHandlers) Session(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var u store.UserByIDRow
	var sc scope
	err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		var err error
		if u, err = store.New(tx).UserByID(ctx, sess.UserID); err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		sc, err = h.loadScope(ctx, tx, sess.UserID)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if sc.closed() {
		httpx.WriteStatus(w, r, http.StatusForbidden, "restaurant_access_closed")
		return
	}
	csrf := CSRFToken(h.Keys, sess.ID)
	if (h.App == AppAdmin || u.FactorEnrolled) && !sess.MFAVerified {
		mfa := MFARequired
		if !u.FactorEnrolled {
			mfa = MFAEnrolmentRequired
		}
		writeJSON(w, http.StatusOK, map[string]any{"mfa": mfa, "csrf_token": csrf})
		return
	}
	memberships := []membershipJSON{}
	for _, m := range sc.memberships {
		memberships = append(memberships, membershipJSON{RestaurantID: m.RestaurantID, DisplayName: m.DisplayName,
			Role: m.Role, Capabilities: h.known(m.Capabilities)})
	}
	roles, caps := []string{}, []string{}
	for _, ro := range sc.roles {
		roles = append(roles, ro.Key)
		for _, c := range h.known(ro.Capabilities) {
			if !slices.Contains(caps, c) {
				caps = append(caps, c)
			}
		}
	}
	slices.Sort(caps)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":                  userJSON{ID: u.ID, FullName: u.FullName, Email: u.Email, Kind: u.Kind, UILocale: u.UiLocale},
		"mfa":                   MFANone,
		"csrf_token":            csrf,
		"memberships":           memberships,
		"internal_roles":        roles,
		"internal_capabilities": caps,
	})
}

// ChangePassword sets a new password, given the current one, and revokes
// every other session of the user (POST /api/auth/password). A wrong current
// password counts towards the account's failure limit.
func (h *AuthHandlers) ChangePassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var in struct {
		Current *string `json:"current_password"`
		New     *string `json:"new_password"`
	}
	if err := decode(w, r, &in); err != nil || in.Current == nil || in.New == nil {
		badRequest(w, r)
		return
	}
	now := h.Sessions.now()
	account, ipKey := UserKey(sess.UserID), IPKey(IPPrefixHash(h.Keys, httpx.ClientIP(r)))
	if err := h.Throttle.Check(ctx, h.Pool, account, ipKey, now); err != nil {
		if errors.Is(err, ErrThrottled) {
			httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	hash, err := store.New(h.Pool).PasswordHashByID(ctx, sess.UserID)
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("load password hash: %w", err))
		return
	}
	ok = false
	if hash.Valid {
		if ok, err = VerifyPassword(hash.String, *in.Current); err != nil {
			httpx.WriteError(w, r, fmt.Errorf("verify password: %w", err))
			return
		}
	} else {
		dummyVerify()
	}
	if !ok {
		if err := h.Throttle.Fail(ctx, h.Pool, account, ipKey, now); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.authLogger(r).InfoContext(ctx, "password change refused: wrong current password")
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if err := ValidatePassword(*in.New); err != nil {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"new_password": "length"}))
		return
	}
	newHash, err := HashPassword(*in.New)
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("hash password: %w", err))
		return
	}
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SetPasswordHash(ctx, store.SetPasswordHashParams{PasswordHash: textOf(newHash), Now: ts(now), ID: sess.UserID}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if err := h.Sessions.RevokeAllForUser(ctx, tx, sess.UserID, sess.ID, "password_changed"); err != nil {
			return fmt.Errorf("revoke other sessions: %w", err)
		}
		sc, err := h.loadScope(ctx, tx, sess.UserID)
		if err != nil {
			return err
		}
		return h.record(ctx, tx, sc, audit.Event{Name: "auth.password_changed", TargetType: "user", TargetID: sess.UserID})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.authLogger(r).InfoContext(ctx, "password changed")
	w.WriteHeader(http.StatusNoContent)
}

// SetUILocale stores the user's dashboard language (PUT
// /api/auth/me/ui-locale, D-28).
func (h *AuthHandlers) SetUILocale(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var in struct {
		UILocale *string `json:"ui_locale"`
	}
	if err := decode(w, r, &in); err != nil || in.UILocale == nil || !validLocale(*in.UILocale) {
		badRequest(w, r)
		return
	}
	err := store.New(h.Pool).SetUILocale(ctx, store.SetUILocaleParams{UiLocale: *in.UILocale, Now: ts(h.Sessions.now()), ID: sess.UserID})
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("set ui locale: %w", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
