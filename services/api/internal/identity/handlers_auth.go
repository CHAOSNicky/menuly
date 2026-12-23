package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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

// Field lengths of the contract (openapi.yaml), in characters.
const (
	maxEmailLength   = 320
	maxPasswordInput = 1024
)

func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }

// The mfa states of a session: what it still needs before it reaches
// protected routes.
const (
	MFANone              = "none"
	MFARequired          = "required"
	MFAEnrolmentRequired = "enrolment_required"
)

// dummyVerify is DummyVerify; tests replace it to see that it is called.
var dummyVerify = DummyVerify

// busy answers ErrBusy: 503 busy with Retry-After, and takes back the reserved
// throttle attempt (a zero Attempt releases nothing): a busy server is never a
// failed login. The release outlives a cancelled request context.
func busy(w http.ResponseWriter, r *http.Request, pool store.DBTX, att Attempt) {
	if err := att.Release(context.WithoutCancel(r.Context()), pool); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(ArgonWait/time.Second)))
	httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "busy")
}

// hashFailed answers the error of an Argon2id computation: ErrBusy is 503 busy
// and releases att, anything else is a 500 (what names the step).
func (h *AuthHandlers) hashFailed(w http.ResponseWriter, r *http.Request, att Attempt, err error, what string) {
	if errors.Is(err, ErrBusy) {
		busy(w, r, h.Pool, att)
		return
	}
	httpx.WriteError(w, r, fmt.Errorf("%s: %w", what, err))
}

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
	// EnqueueAuthEmail enqueues the email of a reset or invitation token.
	EnqueueAuthEmail EnqueueAuthEmail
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

// Locales are the languages of a dashboard and of the emails (D-139). The first
// is the fallback.
var Locales = []string{"en", "kn", "hi", "ta"}

// ValidLocale reports whether l is a dashboard language.
func ValidLocale(l string) bool { return slices.Contains(Locales, l) }

// PickedLocale checks the language an inviter picked, which may be none; an
// unknown one is a validation error on ui_locale.
func PickedLocale(l *string) (pgtype.Text, error) {
	if l == nil {
		return pgtype.Text{}, nil
	}
	if !ValidLocale(*l) {
		return pgtype.Text{}, apperr.Invalid("validation", map[string]string{"ui_locale": "invalid"})
	}
	return pgtype.Text{String: *l, Valid: true}, nil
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
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Email == nil || in.Password == nil ||
		tooLong(*in.Email, maxEmailLength) || tooLong(*in.Password, maxPasswordInput) ||
		(in.UILocale != nil && !ValidLocale(*in.UILocale)) {
		httpx.BadRequest(w, r)
		return
	}
	now := h.Sessions.now()
	log := h.authLogger(r)
	emailHash := EmailHash(h.Keys, *in.Email)
	ipKey, err := h.clientIPKey(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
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
	// The attempt counts as a failure from here on; a right password
	// releases it.
	att, err := h.Throttle.Reserve(ctx, h.Pool, account, ipKey, now)
	if err != nil {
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
		if err := dummyVerify(ctx); err != nil {
			h.hashFailed(w, r, att, err, "dummy verify")
			return
		}
	} else {
		ok, err := VerifyPassword(ctx, u.PasswordHash.String, *in.Password)
		if err != nil {
			h.hashFailed(w, r, att, err, "verify password")
			return
		}
		if !ok {
			reason = "bad_password"
		}
	}
	if reason != "" {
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
		if err := att.Release(ctx, tx); err != nil {
			return err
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
		// The password was right: the attempt is no failure.
		if err := att.Release(ctx, h.Pool); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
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
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user":       userJSON{ID: u.ID, FullName: u.FullName, Email: u.Email, Kind: u.Kind, UILocale: locale},
		"mfa":        mfa,
		"csrf_token": CSRFToken(h.Keys, sess.ID),
	})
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
		if err := h.Sessions.Revoke(ctx, tx, sess.ID); err != nil {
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
	csrf := CSRFToken(h.Keys, sess.ID)
	if sc.closed() {
		// The session is live: the token lets the page log out.
		httpx.WriteStatusWithCSRF(w, r, http.StatusForbidden, "restaurant_access_closed", csrf)
		return
	}
	if (h.App == AppAdmin || u.FactorEnrolled) && !sess.MFAVerified {
		mfa := MFARequired
		if !u.FactorEnrolled {
			mfa = MFAEnrolmentRequired
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"mfa": mfa, "csrf_token": csrf})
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
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user":                  userJSON{ID: u.ID, FullName: u.FullName, Email: u.Email, Kind: u.Kind, UILocale: u.UiLocale},
		"mfa":                   MFANone,
		"totp_enrolled":         u.FactorEnrolled,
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
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Current == nil || in.New == nil || tooLong(*in.Current, maxPasswordInput) {
		httpx.BadRequest(w, r)
		return
	}
	now := h.Sessions.now()
	if !h.checkCurrentPassword(w, r, sess.UserID, *in.Current, now, "password change refused: wrong current password") {
		return
	}
	if err := ValidatePassword(*in.New); err != nil {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"new_password": "length"}))
		return
	}
	newHash, err := HashPassword(ctx, *in.New)
	if err != nil {
		h.hashFailed(w, r, Attempt{}, err, "hash password")
		return
	}
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SetPasswordHash(ctx, store.SetPasswordHashParams{PasswordHash: textOf(newHash), Now: ts(now), ID: sess.UserID}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if _, err := h.Sessions.RevokeAllForUser(ctx, tx, sess.UserID, sess.ID); err != nil {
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

// checkCurrentPassword checks the password a signed-in user re-enters and
// reports whether it is right. The attempt counts towards the account's
// failure limit (D-100) and is released only when the password is right; a
// locked account answers 429 throttled, a wrong password 401
// invalid_credentials. refused is the log line of a wrong password.
func (h *AuthHandlers) checkCurrentPassword(w http.ResponseWriter, r *http.Request, userID uuid.UUID, password string, now time.Time, refused string) bool {
	ctx := r.Context()
	ipKey, err := h.clientIPKey(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	att, err := h.Throttle.Reserve(ctx, h.Pool, UserKey(userID), ipKey, now)
	if err != nil {
		if errors.Is(err, ErrThrottled) {
			httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
			return false
		}
		httpx.WriteError(w, r, err)
		return false
	}
	hash, err := store.New(h.Pool).PasswordHashByID(ctx, userID)
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("load password hash: %w", err))
		return false
	}
	ok := false
	if hash.Valid {
		if ok, err = VerifyPassword(ctx, hash.String, password); err != nil {
			h.hashFailed(w, r, att, err, "verify password")
			return false
		}
	} else if err := dummyVerify(ctx); err != nil {
		h.hashFailed(w, r, att, err, "dummy verify")
		return false
	}
	if !ok {
		h.authLogger(r).InfoContext(ctx, refused)
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "invalid_credentials")
		return false
	}
	if err := att.Release(ctx, h.Pool); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

// SetUILocale stores the user's dashboard language (PUT
// /api/auth/me/ui-locale, D-139).
func (h *AuthHandlers) SetUILocale(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var in struct {
		UILocale *string `json:"ui_locale"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.UILocale == nil || !ValidLocale(*in.UILocale) {
		httpx.BadRequest(w, r)
		return
	}
	err := store.New(h.Pool).SetUILocale(ctx, store.SetUILocaleParams{UiLocale: *in.UILocale, Now: ts(h.Sessions.now()), ID: sess.UserID})
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("set ui locale: %w", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
