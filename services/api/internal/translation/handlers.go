package translation

// The HTTP endpoints of the translation package, most in the restaurant group
// and in the admin group; the access middleware has checked the session,
// the restaurant and the route's capability.

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Handlers serves the translation endpoints.
type Handlers struct {
	Pool     *pgxpool.Pool
	Now      func() time.Time    // nil: time.Now
	Logger   *slog.Logger        // class B events (edit.validation_failed); nil: none
	Notifier teamchange.Notifier // the Owner's email of the team's changes; nil: none
	Live     livemenu.Hook       // takes the languages and the approved translations into the live menu; required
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

// changed takes into the live menu what a approved or switched, as the last
// call of the transaction. event is the record of the change; the zero ID, when
// it has several, leaves the version that is written to record it.
func (h *Handlers) changed(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, request *uuid.UUID, event uuid.UUID) error {
	return h.Live.Changed(ctx, tx, rid, livemenu.Change{Kind: livemenu.KindSave, Actor: a, Request: request, EventID: event}, h.now())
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
		h.logStale(ctx, err)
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

// logStale logs a save over a version that is no longer current.
func (h *Handlers) logStale(ctx context.Context, err error) {
	var stale *StaleSave
	if h.Logger == nil || !errors.As(err, &stale) {
		return
	}
	audit.LogEvent(ctx, h.Logger, "edit.conflict_detected", slog.String("target_type", "translation"), slog.String("target_id", stale.ID.String()),
		slog.Int("expected_version", int(stale.Expected)), slog.Int("actual_version", int(stale.Actual)))
}

// localeOf returns the locale of the path; it has answered when ok is false.
func localeOf(w http.ResponseWriter, r *http.Request) (string, bool) {
	locale := chi.URLParam(r, "locale")
	if !slices.Contains(Locales, locale) {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return "", false
	}
	return locale, true
}

// Languages is GET …/languages.
func (h *Handlers) Languages(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	a, ok := h.actor(w, r, p)
	if !ok {
		return
	}
	var out []Language
	if !h.run(w, r, p, "restaurant", func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = Languages(ctx, tx, p.RestaurantID, a)
		return err
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"languages": out})
}

// actor is p as a translator, of the restaurant or of the team; it has answered
// when ok is false.
func (h *Handlers) actor(w http.ResponseWriter, r *http.Request, p authz.Principal) (teamchange.Actor, bool) {
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return teamchange.Actor{}, false
	}
	a.Notify = h.Notifier
	return a, true
}

// SetEnabled is PUT …/languages: the languages the menu shows. The team needs
// the restaurant's recorded request after onboarding.
func (h *Handlers) SetEnabled(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	a, ok := h.actor(w, r, p)
	if !ok {
		return
	}
	var req struct {
		Enabled []string `json:"enabled"`
		From    []string `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	if !h.run(w, r, p, "restaurant", func(ctx context.Context, tx pgx.Tx) error {
		pass, err := teamchange.Gate(ctx, tx, p.RestaurantID, a, teamchange.Op{UpdatesRestaurant: true}, h.now())
		if err != nil {
			return err
		}
		event, err := SetEnabled(ctx, tx, p.RestaurantID, req.From, req.Enabled)
		if err != nil || event == uuid.Nil {
			return err
		}
		if err := pass.Tell(ctx, tx, p.RestaurantID, a, teamchange.Change{Kind: teamchange.KindLanguages, SubjectType: "restaurant",
			SubjectID: p.RestaurantID, EventID: event}, h.now()); err != nil {
			return err
		}
		return h.changed(ctx, tx, p.RestaurantID, a, pass.Request, event)
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": inOrder(req.Enabled)})
}

// Sheet is GET …/translations/{locale}.
func (h *Handlers) Sheet(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	locale, ok := localeOf(w, r)
	if !ok {
		return
	}
	a, ok := h.actor(w, r, p)
	if !ok {
		return
	}
	var out Sheet
	if !h.run(w, r, p, "translation", func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = LoadSheet(ctx, tx, p.RestaurantID, a, locale)
		return err
	}) {
		return
	}
	for _, row := range out.Rows {
		if row.Open != nil {
			row.Open.OnlyEditorIsMe = slices.Equal(row.Open.Editors, []uuid.UUID{p.UserID})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Save is PUT …/translations/{locale}: one draft.
func (h *Handlers) Save(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	a, ok := h.actor(w, r, p)
	if !ok {
		return
	}
	locale, ok := localeOf(w, r)
	if !ok {
		return
	}
	var req struct {
		SubjectType  string     `json:"subject_type"`
		SubjectID    *uuid.UUID `json:"subject_id"`
		Label        *string    `json:"label"`
		SourceSHA256 string     `json:"source_sha256"`
		OpenID       *uuid.UUID `json:"open_id"`
		Version      int32      `json:"version"`
		Text
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	in := SaveInput{Locale: locale, Subject: Subject{Type: req.SubjectType}, OpenID: req.OpenID, Version: req.Version, Text: req.Text}
	fields := map[string]string{}
	switch {
	case req.SubjectType == SubjectLabel && req.Label != nil:
		in.Subject.Label = *req.Label
	case req.SubjectType == SubjectLabel:
		fields["label"] = "required"
	case req.SubjectType != SubjectItem && req.SubjectType != SubjectCategory && req.SubjectType != SubjectRestaurant:
		fields["subject_type"] = "invalid"
	case req.SubjectID != nil:
		in.Subject.ID = *req.SubjectID
	default:
		fields["subject_id"] = "required"
	}
	var hash Hash
	if err := hash.UnmarshalText([]byte(req.SourceSHA256)); err != nil {
		fields["source_sha256"] = "invalid"
	}
	in.SourceSHA256 = hash
	var out Translation
	if !h.run(w, r, p, "translation", func(ctx context.Context, tx pgx.Tx) (err error) {
		if err := invalid(fields); err != nil {
			return err
		}
		if out, err = Save(ctx, tx, p.RestaurantID, a, in, h.now()); err != nil {
			return err
		}
		// a.Request is the request Save checked; during onboarding there is no
		// version yet, so nothing of it is written.
		return h.changed(ctx, tx, p.RestaurantID, a, a.Request, uuid.Nil)
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// maxBatchBody holds MaxBatch entries of the longest form.
const maxBatchBody = 64 << 10

type batchEntry struct {
	ID            uuid.UUID `json:"id"`
	ContentSHA256 string    `json:"content_sha256"`
	SourceSHA256  *string   `json:"source_sha256"`
}

// seenList reads the entries of a batch; with withSource each also names the
// English the person saw.
func seenList(entries []batchEntry, withSource bool) ([]Seen, error) {
	// The size first: the errors below are one for each entry.
	if len(entries) == 0 || len(entries) > MaxBatch {
		return nil, errBatchSize()
	}
	out := make([]Seen, len(entries))
	fields := map[string]string{}
	for i, e := range entries {
		var content, src Hash
		if err := content.UnmarshalText([]byte(e.ContentSHA256)); err != nil {
			fields[fmt.Sprintf("translations[%d].content_sha256", i)] = "invalid"
		}
		if withSource && (e.SourceSHA256 == nil || src.UnmarshalText([]byte(*e.SourceSHA256)) != nil) {
			fields[fmt.Sprintf("translations[%d].source_sha256", i)] = "invalid"
		}
		out[i] = Seen{ID: e.ID, SHA256: content, SourceSHA256: src}
	}
	return out, invalid(fields)
}

// batch serves a route that decides a list of translations, all or none, and
// answers 204.
func (h *Handlers) batch(w http.ResponseWriter, r *http.Request, withSource bool,
	fn func(ctx context.Context, tx pgx.Tx, p authz.Principal, a teamchange.Actor, locale string, list []Seen) error) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	a, ok := h.actor(w, r, p)
	if !ok {
		return
	}
	locale, ok := localeOf(w, r)
	if !ok {
		return
	}
	var req struct {
		Translations []batchEntry `json:"translations"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &req, maxBatchBody); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	if !h.run(w, r, p, "translation", func(ctx context.Context, tx pgx.Tx) error {
		list, err := seenList(req.Translations, withSource)
		if err != nil {
			return err
		}
		return fn(ctx, tx, p, a, locale, list)
	}) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Check is POST …/translations/{locale}/check.
func (h *Handlers) Check(w http.ResponseWriter, r *http.Request) {
	h.batch(w, r, false, func(ctx context.Context, tx pgx.Tx, p authz.Principal, a teamchange.Actor, locale string, list []Seen) error {
		if err := Check(ctx, tx, p.RestaurantID, a, locale, list, h.now()); err != nil {
			return err
		}
		return h.changed(ctx, tx, p.RestaurantID, a, a.Request, uuid.Nil)
	})
}

// Discard is POST …/translations/{locale}/discard.
func (h *Handlers) Discard(w http.ResponseWriter, r *http.Request) {
	h.batch(w, r, false, func(ctx context.Context, tx pgx.Tx, p authz.Principal, _ teamchange.Actor, locale string, list []Seen) error {
		return Discard(ctx, tx, p.RestaurantID, p.UserID, locale, list, h.now())
	})
}

// Confirm is POST …/translations/{locale}/confirm: "Still correct".
func (h *Handlers) Confirm(w http.ResponseWriter, r *http.Request) {
	h.batch(w, r, true, func(ctx context.Context, tx pgx.Tx, p authz.Principal, a teamchange.Actor, locale string, list []Seen) error {
		if err := Confirm(ctx, tx, p.RestaurantID, a, locale, list, h.now()); err != nil {
			return err
		}
		return h.changed(ctx, tx, p.RestaurantID, a, a.Request, uuid.Nil)
	})
}

// internalUser returns who asks for a platform-wide translation route; it has
// answered when ok is false.
func internalUser(w http.ResponseWriter, r *http.Request) (authz.Principal, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.UserID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return authz.Principal{}, false
	}
	return p, true
}

// ListVocabulary is GET /api/admin/vocabulary.
func (h *Handlers) ListVocabulary(w http.ResponseWriter, r *http.Request) {
	p, ok := internalUser(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var out []Term
	if err := db.InTenantTx(ctx, h.Pool, db.Scope{UserID: p.UserID}, func(tx pgx.Tx) (err error) {
		out, err = Vocabulary(ctx, tx)
		return err
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"terms": out})
}

// ApproveVocabularyLabels is POST /api/admin/vocabulary/{locale}/approve.
func (h *Handlers) ApproveVocabularyLabels(w http.ResponseWriter, r *http.Request) {
	p, ok := internalUser(w, r)
	if !ok {
		return
	}
	locale, ok := localeOf(w, r)
	if !ok {
		return
	}
	var req struct {
		Labels []VocabLabel `json:"labels"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	ctx := r.Context()
	if err := db.InVocabularyTx(ctx, h.Pool, p.UserID, func(tx pgx.Tx) error {
		return ApproveVocabulary(ctx, tx, p.UserID, locale, req.Labels, h.now())
	}); err != nil {
		h.logInvalid(ctx, "vocabulary", err)
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
