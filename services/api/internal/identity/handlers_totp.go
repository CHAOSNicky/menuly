package identity

import (
	"context"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
)

// Field lengths of the TOTP requests (openapi.yaml), in characters.
const (
	maxCodeLength         = 16
	maxRecoveryCodeLength = 64
)

// recoveryCodeLength is the length of a normalized recovery code
// (xxxx-xxxx-xxxx).
const recoveryCodeLength = recoveryLength + 2

var (
	// errFactorEnrolled: the user has an enrolled factor; only a TOTP reset
	// removes it, so a password alone never replaces it.
	errFactorEnrolled = errors.New("identity: factor enrolled")
	// errCodeRejected: a code that was right was used by a concurrent request
	// first (its step or recovery code is claimed), or its pending secret was
	// replaced.
	errCodeRejected = errors.New("identity: code already used")
)

// codeFailed logs a failed TOTP or recovery code and answers 401. The
// reserved attempt stays counted towards the account's limit (D-100).
func (h *AuthHandlers) codeFailed(w http.ResponseWriter, r *http.Request, userID uuid.UUID, reason string) {
	audit.LogEvent(r.Context(), h.authLogger(r), "auth.totp_failed",
		slog.String("user_id", userID.String()), slog.String("reason", reason))
	httpx.WriteStatus(w, r, http.StatusUnauthorized, "invalid_code")
}

// reserveCode reserves a second-factor attempt on the user's account key,
// which password failures share; while it is locked the answer is 429.
func (h *AuthHandlers) reserveCode(w http.ResponseWriter, r *http.Request, userID uuid.UUID, now time.Time) (Attempt, bool) {
	ipKey, err := h.clientIPKey(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return Attempt{}, false
	}
	att, err := h.Throttle.Reserve(r.Context(), h.Pool, UserKey(userID), ipKey, now)
	if errors.Is(err, ErrThrottled) {
		audit.LogEvent(r.Context(), h.authLogger(r), "auth.totp_failed",
			slog.String("user_id", userID.String()), slog.String("reason", "throttled"))
		httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
		return Attempt{}, false
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return Attempt{}, false
	}
	return att, true
}

// loadFactor reads the user's factor; found is false when there is none.
func (h *AuthHandlers) loadFactor(w http.ResponseWriter, r *http.Request, userID uuid.UUID) (f store.TOTPFactorRow, found, ok bool) {
	f, err := store.New(h.Pool).TOTPFactor(r.Context(), userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, false, true
	}
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("load factor: %w", err))
		return f, false, false
	}
	return f, true, true
}

// StartEnrolment creates a pending TOTP factor and returns its secret, the
// otpauth URI and the URI as a QR code (POST /api/auth/totp/enrolment). A
// pending factor is replaced; an enrolled one is refused with 409
// factor_enrolled. A restaurant user re-enters the current password first
// (checkCurrentPassword); an internal user enrols in the session the
// password just started (D-09) and sends no body.
func (h *AuthHandlers) StartEnrolment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	if h.App == AppRestaurant {
		var in struct {
			Current *string `json:"current_password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Current == nil || tooLong(*in.Current, maxPasswordInput) {
			httpx.BadRequest(w, r)
			return
		}
		if !h.checkCurrentPassword(w, r, sess.UserID, *in.Current, h.Sessions.now(), "totp enrolment refused: wrong current password") {
			return
		}
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	enc, err := EncryptSecret(h.Keys, secret)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var email string
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		u, err := q.UserByID(ctx, sess.UserID)
		if err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		email = u.Email
		n, err := q.StartEnrolment(ctx, store.StartEnrolmentParams{UserID: sess.UserID, SecretEncrypted: enc})
		if err != nil {
			return fmt.Errorf("store pending factor: %w", err)
		}
		if n == 0 {
			return errFactorEnrolled
		}
		return nil
	})
	if errors.Is(err, errFactorEnrolled) {
		httpx.WriteStatus(w, r, http.StatusConflict, "factor_enrolled")
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	uri := OTPAuthURI(secret, email)
	svg, err := qrsvg.SVG(uri)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.authLogger(r).InfoContext(ctx, "totp enrolment started")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"secret_base32": base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret),
		"otpauth_uri":   uri,
		"qr_svg":        svg,
	})
}

// ConfirmEnrolment enrols the pending factor with a code from it (POST
// /api/auth/totp/enrolment/confirm): the session is rotated and marked
// verified, every other session of the user is revoked, and the 10 recovery
// codes are returned, this once.
func (h *AuthHandlers) ConfirmEnrolment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var in struct {
		Code *string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Code == nil || tooLong(*in.Code, maxCodeLength) {
		httpx.BadRequest(w, r)
		return
	}
	f, found, ok := h.loadFactor(w, r, sess.UserID)
	switch {
	case !ok:
		return
	case !found:
		httpx.WriteStatus(w, r, http.StatusConflict, "enrolment_not_started")
		return
	case f.Enrolled:
		httpx.WriteStatus(w, r, http.StatusConflict, "factor_enrolled")
		return
	}
	// Decrypt first: a secret that cannot be read is a server error, no attempt.
	secret, err := DecryptSecret(h.Keys, f.SecretEncrypted)
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("decrypt factor: %w", err))
		return
	}
	now := h.Sessions.now()
	att, ok := h.reserveCode(w, r, sess.UserID, now)
	if !ok {
		return
	}
	step, ok := VerifyTOTP(secret, *in.Code, now, nil)
	if !ok {
		h.codeFailed(w, r, sess.UserID, "bad_code")
		return
	}
	codes, hashes, err := NewRecoveryCodes(ctx)
	if err != nil {
		h.hashFailed(w, r, att, err, "recovery codes")
		return
	}
	var raw string
	var ns Session
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		n, err := q.ConfirmEnrolment(ctx, store.ConfirmEnrolmentParams{Now: ts(now), Step: step, UserID: sess.UserID, SecretEncrypted: f.SecretEncrypted})
		if err != nil {
			return fmt.Errorf("enrol factor: %w", err)
		}
		if n == 0 {
			return errCodeRejected
		}
		if err := q.DeleteRecoveryCodes(ctx, sess.UserID); err != nil {
			return fmt.Errorf("delete recovery codes: %w", err)
		}
		for _, hash := range hashes {
			if err := q.InsertRecoveryCode(ctx, store.InsertRecoveryCodeParams{ID: ids.New(), UserID: sess.UserID, CodeHash: hash, Now: ts(now)}); err != nil {
				return fmt.Errorf("store recovery code: %w", err)
			}
		}
		if raw, ns, err = h.Sessions.Rotate(ctx, tx, sess, true); err != nil {
			return err
		}
		if err := h.Sessions.RevokeAllForUser(ctx, tx, sess.UserID, ns.ID, "totp_enrolled"); err != nil {
			return fmt.Errorf("revoke other sessions: %w", err)
		}
		if err := h.completeLogin(ctx, tx, att, sess.UserID, now); err != nil {
			return err
		}
		sc, err := h.loadScope(ctx, tx, sess.UserID)
		if err != nil {
			return err
		}
		return h.recordAs(ctx, tx, sc, audit.Event{Name: "auth.totp_enrolled", TargetType: "user", TargetID: sess.UserID},
			func(role string) any { return map[string]any{"user_kind": h.userKind(), "role": nullable(role)} })
	})
	if !h.finishCode(w, r, err, att, sess.UserID, "bad_code") {
		return
	}
	h.authLogger(r).InfoContext(ctx, "totp enrolled")
	SetSessionCookie(w, h.App, raw, ns.AbsoluteExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes, "csrf_token": CSRFToken(h.Keys, ns.ID)})
}

// Verify completes a login with the second factor: a TOTP code or a recovery
// code (POST /api/auth/totp/verify). The session is rotated and marked
// verified. A code works once, also under concurrent use; failures count
// towards the account's limit, which a correct password never clears.
func (h *AuthHandlers) Verify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, ok := session(w, r)
	if !ok {
		return
	}
	var in struct {
		Code         *string `json:"code"`
		RecoveryCode *string `json:"recovery_code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || (in.Code == nil) == (in.RecoveryCode == nil) ||
		(in.Code != nil && tooLong(*in.Code, maxCodeLength)) ||
		(in.RecoveryCode != nil && tooLong(*in.RecoveryCode, maxRecoveryCodeLength)) {
		httpx.BadRequest(w, r)
		return
	}
	f, found, ok := h.loadFactor(w, r, sess.UserID)
	switch {
	case !ok:
		return
	case !found || !f.Enrolled:
		httpx.WriteStatus(w, r, http.StatusConflict, "factor_not_enrolled")
		return
	case sess.MFAVerified:
		httpx.WriteStatus(w, r, http.StatusConflict, "mfa_verified")
		return
	}
	recovery := in.RecoveryCode != nil
	// Decrypt first: a secret that cannot be read is a server error, no attempt.
	var secret []byte
	if !recovery {
		var err error
		if secret, err = DecryptSecret(h.Keys, f.SecretEncrypted); err != nil {
			httpx.WriteError(w, r, fmt.Errorf("decrypt factor: %w", err))
			return
		}
	}
	now := h.Sessions.now()
	att, ok := h.reserveCode(w, r, sess.UserID, now)
	if !ok {
		return
	}

	// claim marks the right code used in the transaction of the rotation.
	var claim func(q *store.Queries) error
	reason := "bad_code"
	if !recovery {
		var last *int64
		if f.LastUsedStep.Valid {
			last = &f.LastUsedStep.Int64
		}
		step, ok := VerifyTOTP(secret, *in.Code, now, last)
		if !ok {
			h.codeFailed(w, r, sess.UserID, reason)
			return
		}
		claim = func(q *store.Queries) error {
			n, err := q.ClaimTOTPStep(ctx, store.ClaimTOTPStepParams{Step: step, UserID: sess.UserID})
			if err != nil {
				return fmt.Errorf("claim totp step: %w", err)
			}
			if n == 0 {
				return errCodeRejected
			}
			return nil
		}
	} else {
		reason = "bad_recovery_code"
		id, err := h.matchRecoveryCode(ctx, sess.UserID, *in.RecoveryCode)
		if err != nil {
			h.hashFailed(w, r, att, err, "match recovery code")
			return
		}
		if id == uuid.Nil {
			h.codeFailed(w, r, sess.UserID, reason)
			return
		}
		claim = func(q *store.Queries) error {
			n, err := q.UseRecoveryCode(ctx, store.UseRecoveryCodeParams{Now: ts(now), ID: id})
			if err != nil {
				return fmt.Errorf("use recovery code: %w", err)
			}
			if n == 0 {
				return errCodeRejected
			}
			return nil
		}
	}

	var raw string
	var ns Session
	err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: sess.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := claim(q); err != nil {
			return err
		}
		var err error
		if raw, ns, err = h.Sessions.Rotate(ctx, tx, sess, true); err != nil {
			return err
		}
		if err := h.completeLogin(ctx, tx, att, sess.UserID, now); err != nil {
			return err
		}
		if !recovery {
			return nil
		}
		remaining, err := q.CountUnusedRecoveryCodes(ctx, sess.UserID)
		if err != nil {
			return fmt.Errorf("count recovery codes: %w", err)
		}
		sc, err := h.loadScope(ctx, tx, sess.UserID)
		if err != nil {
			return err
		}
		return recordPlatform(ctx, tx, sc, audit.Event{Name: "auth.recovery_code_used", TargetType: "user",
			TargetID: sess.UserID, Payload: map[string]any{"remaining_codes": remaining}})
	})
	if !h.finishCode(w, r, err, att, sess.UserID, reason) {
		return
	}
	factor := "totp"
	if recovery {
		factor = "recovery_code"
	}
	h.authLogger(r).InfoContext(ctx, "second factor verified", "factor", factor)
	SetSessionCookie(w, h.App, raw, ns.AbsoluteExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"csrf_token": CSRFToken(h.Keys, ns.ID)})
}

// matchRecoveryCode returns the ID of the user's unused recovery code that
// matches code as typed, or uuid.Nil. Input that cannot be a code is checked
// against no hash.
func (h *AuthHandlers) matchRecoveryCode(ctx context.Context, userID uuid.UUID, code string) (uuid.UUID, error) {
	if len(NormalizeRecoveryCode(code)) != recoveryCodeLength {
		return uuid.Nil, nil
	}
	rows, err := store.New(h.Pool).UnusedRecoveryCodes(ctx, userID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("load recovery codes: %w", err)
	}
	for _, rc := range rows {
		ok, err := VerifyRecoveryCode(ctx, rc.CodeHash, code)
		if err != nil {
			return uuid.Nil, fmt.Errorf("verify recovery code: %w", err)
		}
		if ok {
			return rc.ID, nil
		}
	}
	return uuid.Nil, nil
}

// completeLogin ends a login whose second factor is now verified: the
// reserved attempt is released and the account's failures cleared (D-100).
func (h *AuthHandlers) completeLogin(ctx context.Context, tx pgx.Tx, att Attempt, userID uuid.UUID, now time.Time) error {
	if err := att.Release(ctx, tx); err != nil {
		return err
	}
	if err := h.Throttle.Clear(ctx, tx, UserKey(userID)); err != nil {
		return err
	}
	if err := store.New(tx).SetLastLogin(ctx, store.SetLastLoginParams{Now: ts(now), ID: userID}); err != nil {
		return fmt.Errorf("set last login: %w", err)
	}
	return nil
}

// finishCode answers the error of a code's transaction and reports whether
// the request succeeded. A code taken by a concurrent request is a failed
// code; a session ended meanwhile is unauthenticated, and its right code is
// no failure.
func (h *AuthHandlers) finishCode(w http.ResponseWriter, r *http.Request, err error, att Attempt, userID uuid.UUID, reason string) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, errCodeRejected):
		h.codeFailed(w, r, userID, reason)
	case errors.Is(err, ErrNoSession):
		if err := att.Release(r.Context(), h.Pool); err != nil {
			httpx.WriteError(w, r, err)
			return false
		}
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
	default:
		httpx.WriteError(w, r, err)
	}
	return false
}

// nullable is nil for "", for a JSON null.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
