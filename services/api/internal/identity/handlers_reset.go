package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// maxTokenInput bounds an email token in a request body (tokens are 43
// characters).
const maxTokenInput = 256

// hashPassword is HashPassword; tests replace it to see that it is called.
var hashPassword = HashPassword

// EnqueueAuthEmail enqueues the email of an auth token in tx, the
// transaction that wrote the token (notify.Queue.Enqueue).
type EnqueueAuthEmail func(ctx context.Context, tx pgx.Tx, tokenID uuid.UUID) error

// errInvalidToken: the reset token is unknown, used, expired or of a user who
// cannot use it on this app.
var errInvalidToken = errors.New("identity: invalid token")

// RequestPasswordReset starts a password reset (POST /api/auth/password-reset).
// Every request gets the same 202, and neither path hashes a password. For an
// active user of this app it writes a reset token without its hash and
// enqueues the email, whose job mints the token (doc 03 §9); an earlier live
// reset token of the user stops working. An account that already had
// ResetEmailsPerAccount reset emails in ResetEmailWindow gets the same 202
// and nothing else (D-102). Every request, eligible or not, runs one
// transaction of the same shape (advisory lock, count) before the 202.
func (h *AuthHandlers) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Email *string `json:"email"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Email == nil || tooLong(*in.Email, maxEmailLength) {
		httpx.BadRequest(w, r)
		return
	}
	emailHash := EmailHash(h.Keys, *in.Email)
	log := h.authLogger(r)

	u, err := store.New(h.Pool).UserByEmail(ctx, strings.TrimSpace(*in.Email))
	reason := ""
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reason = "unknown_user"
	case err != nil:
		httpx.WriteError(w, r, fmt.Errorf("load user: %w", err))
		return
	case u.Kind != h.userKind():
		reason = "wrong_app"
	case u.Status == "disabled":
		reason = "disabled"
	case u.Status != "active":
		reason = "invited" // no password yet: the invitation sets one
	}
	now := h.Sessions.now()
	tokenID := ids.New()
	limited := false
	eligible := reason == ""
	// Every request runs a transaction of one shape, so the database work does
	// not tell the paths apart: the advisory lock (of the account, or of the
	// email hash when no token can follow), then the count. Only an eligible
	// account writes anything.
	scopeUser, lockKey := u.ID, resetEmailLockKey(emailHash)
	if eligible {
		lockKey = resetLockKey(u.ID)
	} else if errors.Is(err, pgx.ErrNoRows) {
		scopeUser = ids.New() // no such user: a scope that matches no rows
	}
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: scopeUser}, func(tx pgx.Tx) error {
		q := store.New(tx)
		// One request at a time per account counts and inserts, so two
		// requests never pass the last slot (D-102).
		if err := q.LockThrottleKey(ctx, lockKey); err != nil {
			return fmt.Errorf("lock reset key: %w", err)
		}
		n, err := q.CountResetTokensSince(ctx, store.CountResetTokensSinceParams{UserID: scopeUser, Since: ts(now.Add(-ResetEmailWindow))})
		if err != nil {
			return fmt.Errorf("count reset tokens: %w", err)
		}
		if !eligible {
			return nil
		}
		if n >= ResetEmailsPerAccount {
			limited = true
			return nil
		}
		if err := q.ExpireLiveTokens(ctx, store.ExpireLiveTokensParams{Now: ts(now), UserID: u.ID, Purpose: "password_reset"}); err != nil {
			return fmt.Errorf("expire reset tokens: %w", err)
		}
		if err := q.InsertAuthToken(ctx, store.InsertAuthTokenParams{ID: tokenID, UserID: u.ID, Purpose: "password_reset",
			MembershipIds: []uuid.UUID{}, ExpiresAt: ts(now.Add(ResetLinkLifetime)), Now: ts(now)}); err != nil {
			return fmt.Errorf("insert reset token: %w", err)
		}
		if h.EnqueueAuthEmail == nil {
			return errors.New("identity: no auth email queue")
		}
		if err := h.EnqueueAuthEmail(ctx, tx, tokenID); err != nil {
			return err
		}
		sc, err := h.loadScope(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		actx := audit.WithActor(ctx, audit.Actor{Kind: u.Kind, UserID: u.ID})
		return h.record(actx, tx, sc, audit.Event{Name: "auth.password_reset_requested", TargetType: "user", TargetID: u.ID,
			Payload: map[string]any{"email_hash": emailHash}})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !eligible {
		audit.LogEvent(ctx, log, "auth.password_reset_requested", slog.String("reason", reason), slog.String("email_hash", emailHash))
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if limited {
		// Same answer as any other request; only the log line tells.
		audit.LogEvent(ctx, log, "auth.password_reset_requested", slog.String("reason", "reset_limited"), slog.String("email_hash", emailHash),
			slog.String("user_id", u.ID.String()))
		w.WriteHeader(http.StatusAccepted)
		return
	}
	log.InfoContext(ctx, "password reset requested", "user_id", u.ID.String(), "auth_id", tokenID.String()) // the auth_tokens row
	w.WriteHeader(http.StatusAccepted)
}

// resetLockKey is the advisory lock key of an account's reset requests.
func resetLockKey(id uuid.UUID) string { return "reset:" + id.String() }

// resetEmailLockKey is the advisory lock key of a reset request that gets no
// token (unknown email, other app, invited or disabled user).
func resetEmailLockKey(emailHash string) string { return "reset:email:" + emailHash }

// CompletePasswordReset sets a new password with a reset token (POST
// /api/auth/password-reset/complete). The token works once; every session of
// the user is revoked. The failure counter of the account is kept: only a
// completed login clears it.
func (h *AuthHandlers) CompletePasswordReset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Token    *string `json:"token"`
		Password *string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Token == nil || in.Password == nil ||
		tooLong(*in.Token, maxTokenInput) || tooLong(*in.Password, maxPasswordInput) {
		httpx.BadRequest(w, r)
		return
	}
	if err := ValidatePassword(*in.Password); err != nil {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"password": "length"}))
		return
	}
	now := h.Sessions.now()
	tokenHash := HashToken(*in.Token)
	t, err := store.New(h.Pool).ResetTokenUser(ctx, store.ResetTokenUserParams{TokenHash: tokenHash, Now: ts(now)})
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && (t.Kind != h.userKind() || t.Status != "active"):
		h.invalidToken(w, r)
		return
	case err != nil:
		httpx.WriteError(w, r, fmt.Errorf("load reset token: %w", err))
		return
	}
	newHash, err := hashPassword(ctx, *in.Password)
	if err != nil {
		h.hashFailed(w, r, Attempt{}, err, "hash password")
		return
	}
	err = db.InTenantTx(ctx, h.Pool, db.Scope{UserID: t.UserID}, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Of two uses of one token, only one updates the row.
		n, err := q.UseResetToken(ctx, store.UseResetTokenParams{Now: ts(now), TokenHash: tokenHash, UserID: t.UserID})
		if err != nil {
			return fmt.Errorf("use reset token: %w", err)
		}
		if n != 1 {
			return errInvalidToken
		}
		if err := q.UseResetTokens(ctx, store.UseResetTokensParams{Now: ts(now), UserID: t.UserID}); err != nil {
			return fmt.Errorf("end other reset tokens: %w", err)
		}
		if err := q.SetPasswordHash(ctx, store.SetPasswordHashParams{PasswordHash: textOf(newHash), Now: ts(now), ID: t.UserID}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if err := h.Sessions.RevokeAllForUser(ctx, tx, t.UserID, uuid.Nil, "password_reset"); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		sc, err := h.loadScope(ctx, tx, t.UserID)
		if err != nil {
			return err
		}
		actx := audit.WithActor(ctx, audit.Actor{Kind: t.Kind, UserID: t.UserID})
		return h.record(actx, tx, sc, audit.Event{Name: "auth.password_reset_completed", TargetType: "user", TargetID: t.UserID})
	})
	if errors.Is(err, errInvalidToken) {
		h.invalidToken(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.authLogger(r).InfoContext(ctx, "password reset completed", "user_id", t.UserID.String())
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandlers) invalidToken(w http.ResponseWriter, r *http.Request) {
	h.authLogger(r).InfoContext(r.Context(), "password reset refused: invalid token")
	httpx.WriteStatus(w, r, http.StatusBadRequest, "invalid_token")
}
