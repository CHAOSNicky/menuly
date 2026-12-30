package qr

// The restaurant's code in both dashboards. The access middleware has checked
// the restaurant and the capability.

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
	"github.com/chaosnicky/menuly/services/api/internal/qr/store"
)

// pngPixels is wide enough to print the code on a poster.
const pngPixels = 2048

// Handlers serves the code of a restaurant.
type Handlers struct {
	Pool *pgxpool.Pool // app_tenant
	// Origin is the main site, which the code points to.
	Origin string
}

// Link is GET …/qr: the address the restaurant's code holds.
func (h *Handlers) Link(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	var row store.RestaurantCodeRow
	err := db.InRestaurantTx(r.Context(), h.Pool, scope, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).RestaurantCode(r.Context(), scope.RestaurantID)
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": URL(h.Origin, row.QrCode)})
}

// Image is GET …/qr/image?format=svg|png. With download=1 it is a file, and
// the download is recorded (doc 09 §4.8).
func (h *Handlers) Image(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	if format != "svg" && format != "png" {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"format": "format_invalid"}))
		return
	}
	download := r.URL.Query().Get("download") == "1"
	var row store.RestaurantCodeRow
	err := db.InRestaurantTx(r.Context(), h.Pool, scope, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).RestaurantCode(r.Context(), scope.RestaurantID)
		if err != nil || !download {
			return err
		}
		_, err = audit.Record(r.Context(), tx, audit.Event{Name: "qr.downloaded", RestaurantID: scope.RestaurantID,
			TargetType: "restaurant", TargetID: scope.RestaurantID, Payload: map[string]any{"format": format}})
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := qrsvg.Write(w, URL(h.Origin, row.QrCode), format, "menu-qr-"+row.Slug, pngPixels, download); err != nil {
		httpx.WriteError(w, r, fmt.Errorf("draw the QR code: %w", err))
	}
}

func scopeOf(w http.ResponseWriter, r *http.Request) (db.Scope, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return db.Scope{}, false
	}
	return db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, true
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	httpx.WriteError(w, r, err)
}
