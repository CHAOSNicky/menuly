package translation

// The HTTP endpoints of the translation package. Each exists in the restaurant
// group and in the admin group; the access middleware has checked the session,
// the restaurant and the route's capability.

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// Handlers serves the translation endpoints.
type Handlers struct {
	Pool   *pgxpool.Pool
	Now    func() time.Time // nil: time.Now
	Logger *slog.Logger     // class B events (edit.validation_failed); nil: none
}

func (h *Handlers) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// principal returns who acts on which restaurant; it has answered when ok is
// false.
func principal(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// run runs fn in a transaction scoped to the principal's restaurant and answers
// an error. A validation error is logged as edit.validation_failed, with target
// as its target_type.
func (h *Handlers) run(w http.ResponseWriter, r *http.Request, p authz.Principal, target string, fn func(ctx context.Context, tx pgx.Tx) error) bool {
	ctx := r.Context()
	err := db.InRestaurantTx(ctx, h.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID},
		func(tx pgx.Tx) error { return fn(ctx, tx) })
	if err != nil {
		h.logInvalid(ctx, target, err)
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

// logInvalid logs the field names and codes of a validation error, never a
// value.
func (h *Handlers) logInvalid(ctx context.Context, target string, err error) {
	var ae *apperr.Error
	if h.Logger == nil || !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		return
	}
	list := make([]map[string]string, 0, len(ae.Fields))
	for _, f := range slices.Sorted(maps.Keys(ae.Fields)) {
		list = append(list, map[string]string{"field": f, "code": ae.Fields[f]})
	}
	audit.LogEvent(ctx, h.Logger, "edit.validation_failed", slog.String("target_type", target), slog.Any("field_errors", list))
}

// Languages is GET …/languages.
func (h *Handlers) Languages(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var out []Language
	if !h.run(w, r, p, "restaurant", func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = Languages(ctx, tx, p.RestaurantID)
		return err
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"languages": out})
}

// SetApprover is PUT …/languages/{locale}/approver.
func (h *Handlers) SetApprover(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	locale := chi.URLParam(r, "locale")
	if !slices.Contains(Locales, locale) {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	var req struct {
		Approver string `json:"approver"`
		From     string `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !h.run(w, r, p, "restaurant", func(ctx context.Context, tx pgx.Tx) error {
		return SetApprover(ctx, tx, p.RestaurantID, p.UserID, locale, req.From, req.Approver, h.now())
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"locale": locale, "approver": req.Approver})
}
