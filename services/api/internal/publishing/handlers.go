package publishing

// The HTTP endpoints of the restaurant's own publication: where its live menu
// stands, the menu Publish would show and Publish itself. Current serves the
// team too.

import (
	"context"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Handlers serves the publication routes of both dashboards.
type Handlers struct {
	Service  *Service
	Notifier teamchange.Notifier // the Owner's email of a restore; nil: none
}

type currentJSON struct {
	State           string            `json:"state"`
	PublishedAt     *time.Time        `json:"published_at"`
	Behind          bool              `json:"behind"`
	ApprovalWaiting bool              `json:"approval_waiting"`
	LeftOut         []leftOutDishJSON `json:"left_out"`
	LeftOutPhotos   int               `json:"left_out_photos"`
	LeftOutBranding bool              `json:"left_out_branding"`
}

type leftOutDishJSON struct {
	ItemID uuid.UUID `json:"item_id"`
	Name   string    `json:"name"`
}

type previewJSON struct {
	MenuSHA256 string          `json:"menu_sha256"`
	Menu       content.Preview `json:"menu"`
}

// Current is GET …/publications/current.
func (h *Handlers) Current(w http.ResponseWriter, r *http.Request) {
	var cur Current
	if !h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid, _ uuid.UUID) (err error) {
		cur, err = CurrentOf(ctx, tx, rid)
		return err
	}) {
		return
	}
	out := currentJSON{State: cur.State, PublishedAt: cur.PublishedAt, Behind: cur.Behind, ApprovalWaiting: cur.Waiting,
		LeftOut: []leftOutDishJSON{}, LeftOutPhotos: cur.LeftOut.Photos, LeftOutBranding: cur.LeftOut.Branding}
	for _, d := range cur.LeftOut.Dishes {
		out.LeftOut = append(out.LeftOut, leftOutDishJSON{d.Item, d.Name})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Preview is GET …/publications/preview.
func (h *Handlers) Preview(w http.ResponseWriter, r *http.Request) {
	var out previewJSON
	if !h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid, _ uuid.UUID) error {
		menu, sum, err := Preview(ctx, tx, rid, h.Service.Now())
		out = previewJSON{MenuSHA256: hex.EncodeToString(sum[:]), Menu: menu}
		return err
	}) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Publish is POST …/publications: an Owner or a Manager puts the menu they saw
// live for the first time.
func (h *Handlers) Publish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MenuSHA256 *string `json:"menu_sha256"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.MenuSHA256 == nil {
		httpx.BadRequest(w, r)
		return
	}
	seen, ok := content.ParseSHA256(*in.MenuSHA256)
	if !ok {
		httpx.BadRequest(w, r)
		return
	}
	if h.run(w, r, func(ctx context.Context, tx pgx.Tx, rid, user uuid.UUID) error {
		return h.Service.First(ctx, tx, rid, teamchange.Actor{UserID: user}, seen, h.Service.Now())
	}) {
		w.WriteHeader(http.StatusAccepted)
	}
}

// run runs fn in one transaction of the request's restaurant, as its user, and
// writes the error answer when it fails.
func (h *Handlers) run(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, tx pgx.Tx, rid, user uuid.UUID) error) bool {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return false
	}
	ctx := r.Context()
	if _, ok := audit.ActorFrom(ctx); !ok {
		ctx = audit.WithActor(ctx, audit.Actor{Kind: "restaurant", UserID: p.UserID})
	}
	err := db.InRestaurantTx(ctx, h.Service.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, func(tx pgx.Tx) error {
		return fn(ctx, tx, p.RestaurantID, p.UserID)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}
