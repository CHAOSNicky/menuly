package ordering

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// DinerHandlers serve a guest at a table, on the restaurant's host.
type DinerHandlers struct{ Service *Service }

// DinerTable is what a guest reads after scanning a table's QR code.
type DinerTable struct {
	RestaurantName string   `json:"restaurant_name"`
	TableLabel     string   `json:"table_label"`
	IsOrderingOn   bool     `json:"is_ordering_on"`
	Menu           MenuView `json:"menu"`
}

// TableByCode reads the table of a code, in the guest's restaurant.
func (s *Service) TableByCode(ctx context.Context, d authz.DinerCaller, code string) (DinerTable, error) {
	var out DinerTable
	err := db.InDinerTx(ctx, s.Pool, d.RestaurantID, func(tx pgx.Tx) error {
		row, err := store.New(tx).TableByCode(ctx, store.TableByCodeParams{RestaurantID: d.RestaurantID, QrCode: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return errTableNotFound
		}
		if err != nil {
			return fmt.Errorf("load the table of a code: %w", err)
		}
		settings, err := LoadSettings(ctx, tx, d.RestaurantID)
		if err != nil {
			return err
		}
		menu, err := Menu(ctx, tx, d.RestaurantID, MenuOptions{Now: s.now()})
		if err != nil {
			return err
		}
		out = DinerTable{RestaurantName: row.DisplayName, TableLabel: row.Label, IsOrderingOn: settings.On, Menu: menu}
		return nil
	})
	return out, err
}

// Table answers GET /api/public/tables/{code}.
func (h *DinerHandlers) Table(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	out, err := h.Service.TableByCode(r.Context(), d, chi.URLParam(r, "code"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
