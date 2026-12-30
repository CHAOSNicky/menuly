package publishing

// The HTTP endpoints of the team's versions of a restaurant's live menu: the
// list, a version's preview and going back to it (D-197). The access
// middleware has checked the restaurant and publishing.rollback.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// versionPage is how many versions one page of the list holds.
const versionPage = 20

// restoreTimeout is how long a restore may take to answer: it writes every dish
// that differs, so a large menu takes longer than the server's write timeout.
const restoreTimeout = 3 * time.Minute

type versionJSON struct {
	VersionNo    int32          `json:"version_no"`
	Kind         string         `json:"kind"`
	PublishedAt  time.Time      `json:"published_at"`
	ActorName    string         `json:"actor_name"`
	ByTeam       bool           `json:"by_team"`
	OnRequest    bool           `json:"on_request"`
	RestoredFrom *int32         `json:"restored_from"`
	Live         bool           `json:"live"`
	Changes      map[string]any `json:"changes"` // diff_counts (doc 09 §4.7)
}

type versionsJSON struct {
	Versions []versionJSON `json:"versions"`
	// Current is the newest version, which a restore names as the one seen.
	Current    int32  `json:"current"`
	NextBefore *int32 `json:"next_before"`
}

type versionPreviewJSON struct {
	VersionNo int32           `json:"version_no"`
	Menu      content.Preview `json:"menu"`
}

// Versions is GET …/publications: the versions, newest first, 20 a page.
func (h *Handlers) Versions(w http.ResponseWriter, r *http.Request) {
	before := int32(math.MaxInt32)
	if raw := r.URL.Query().Get("before"); raw != "" {
		n, ok := versionNumber(raw)
		if !ok {
			httpx.BadRequest(w, r)
			return
		}
		before = n
	}
	out := versionsJSON{Versions: []versionJSON{}}
	if !h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid, _ uuid.UUID) error {
		return versions(ctx, tx, rid, before, &out)
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func versions(ctx context.Context, tx pgx.Tx, rid uuid.UUID, before int32, out *versionsJSON) error {
	q := store.New(tx)
	standing, err := q.MenuStanding(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live menu: %w", err)
	}
	out.Current = standing.Newest
	// One more than a page, to know whether there is another.
	rows, err := q.Versions(ctx, store.VersionsParams{RestaurantID: rid, Before: before, Page: versionPage + 1})
	if err != nil {
		return fmt.Errorf("list the versions: %w", err)
	}
	if len(rows) > versionPage {
		rows = rows[:versionPage]
		out.NextBefore = &rows[versionPage-1].VersionNo
	}
	for _, v := range rows {
		var changes Changes
		if err := json.Unmarshal(v.Changes, &changes); err != nil {
			return fmt.Errorf("read the changes of version %d: %w", v.VersionNo, err)
		}
		out.Versions = append(out.Versions, versionJSON{VersionNo: v.VersionNo, Kind: v.Kind, PublishedAt: v.CreatedAt.Time.UTC(),
			ActorName: v.ActorName, ByTeam: v.ByTeam, OnRequest: v.OnRequest, RestoredFrom: number(v.RestoredFrom),
			Live: standing.VersionNo.Valid && standing.VersionNo.Int32 == v.VersionNo, Changes: changes.counts()})
	}
	return nil
}

func number(n pgtype.Int4) *int32 {
	if !n.Valid {
		return nil
	}
	return &n.Int32
}

// VersionPreview is GET …/publications/{no}/preview: the version as it would
// read today. Its pictures are drawn by the restaurant's picture routes of the
// admin app, whatever state their versions are in.
func (h *Handlers) VersionPreview(w http.ResponseWriter, r *http.Request) {
	no, ok := versionNumber(chi.URLParam(r, "no"))
	if !ok {
		httpx.WriteError(w, r, errNoVersion)
		return
	}
	out := versionPreviewJSON{VersionNo: no}
	if !h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid, _ uuid.UUID) error {
		menu, err := readRestored(ctx, tx, rid, no)
		if err != nil {
			return err
		}
		if out.Menu, err = content.PreviewOf(ctx, tx, rid, menu, h.Service.Now()); err != nil {
			return err
		}
		return recordVersionPreview(ctx, tx, rid, no)
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// recordVersionPreview records publication.preview_generated for an earlier
// version: what going back to it would change of the newest one.
func recordVersionPreview(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32) error {
	changes, err := changesBackTo(ctx, store.New(tx), rid, version)
	if err != nil {
		return fmt.Errorf("compare version %d with the live menu: %w", version, err)
	}
	_, err = audit.Record(ctx, tx, audit.Event{Name: "publication.preview_generated", RestaurantID: rid,
		TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"diff_counts": changes.counts()}})
	return err
}

// Restore is POST …/publications/{no}/restore, on the recorded request that the
// X-Menuly-Change-Request header names.
func (h *Handlers) Restore(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var in struct {
		Current *int32 `json:"current"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Current == nil {
		httpx.BadRequest(w, r)
		return
	}
	no, ok := versionNumber(chi.URLParam(r, "no"))
	if !ok {
		httpx.WriteError(w, r, errNoVersion)
		return
	}
	a, err := teamchange.ActorOf(r, p)
	if err == nil {
		// Only a writer without a connection, as in tests, cannot set it; the
		// server's own timeout then stays.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(restoreTimeout))
		a.Notify = h.Notifier
		err = h.Service.Restore(r.Context(), p.RestaurantID, a, no, *in.Current)
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// versionNumber reads a version number, which counts from 1.
func versionNumber(s string) (int32, bool) {
	n, err := strconv.ParseInt(s, 10, 32)
	return int32(n), err == nil && n >= 1
}
