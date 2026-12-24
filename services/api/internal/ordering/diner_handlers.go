package ordering

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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

// maxOrderBody holds an order of 50 lines with a long request on each.
const maxOrderBody = 64 << 10

// lineJSON is one line of a diner's order. There is no price in it.
type lineJSON struct {
	ItemID       uuid.UUID `json:"item_id"`
	PriceEntryID uuid.UUID `json:"price_entry_id"`
	Quantity     int       `json:"quantity"`
	Takeaway     bool      `json:"takeaway"`
	RequestCodes []string  `json:"request_codes"`
	Note         string    `json:"note"`
}

func (l lineJSON) input() LineInput {
	return LineInput{ItemID: l.ItemID, PriceEntryID: l.PriceEntryID, Quantity: l.Quantity, Takeaway: l.Takeaway,
		RequestCodes: l.RequestCodes, Note: l.Note}
}

// Order answers POST /api/public/orders with what the phone shows next.
func (h *DinerHandlers) Order(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	var body struct {
		TableCode     string     `json:"table_code"`
		ClientOrderID uuid.UUID  `json:"client_order_id"`
		Lines         []lineJSON `json:"lines"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &body, maxOrderBody); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	lines := make([]LineInput, len(body.Lines))
	for i, l := range body.Lines {
		lines[i] = l.input()
	}
	out, err := h.Service.PlaceDiner(r.Context(), d, DinerOrder{TableCode: body.TableCode, ClientOrderID: body.ClientOrderID, Lines: lines})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Me answers GET /api/public/table-phones/me.
func (h *DinerHandlers) Me(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	out, err := h.Service.Me(r.Context(), d)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// noContent answers 204, or the error.
func noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CallStaff answers POST /api/public/table-phones/me/call-staff.
func (h *DinerHandlers) CallStaff(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	noContent(w, r, h.Service.CallStaff(r.Context(), d))
}

// Answer answers POST /api/public/table-phones/{pid}/answer.
func (h *DinerHandlers) Answer(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	id, ok := pathID(w, r, "pid")
	if !ok {
		return
	}
	var body struct {
		Allow *bool `json:"allow"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil || body.Allow == nil {
		httpx.BadRequest(w, r)
		return
	}
	noContent(w, r, h.Service.Answer(r.Context(), d, id, *body.Allow))
}

// HandOver answers POST /api/public/table-phones/{pid}/make-main.
func (h *DinerHandlers) HandOver(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	id, ok := pathID(w, r, "pid")
	if !ok {
		return
	}
	noContent(w, r, h.Service.HandOver(r.Context(), d, id))
}

// CallWaiter answers POST /api/public/waiter-calls.
func (h *DinerHandlers) CallWaiter(w http.ResponseWriter, r *http.Request) {
	d, _ := authz.DinerFrom(r.Context())
	noContent(w, r, h.Service.CallWaiter(r.Context(), d))
}
