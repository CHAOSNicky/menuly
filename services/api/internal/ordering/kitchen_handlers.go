package ordering

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// sinceOf reads ?since=, the change number of the last answer.
func sinceOf(w http.ResponseWriter, r *http.Request) (int64, bool) {
	v := r.URL.Query().Get("since")
	if v == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		httpx.BadRequest(w, r)
		return 0, false
	}
	return n, true
}

// Kitchen is GET …/kitchen/live.
func (h *Handlers) Kitchen(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	since, ok := sinceOf(w, r)
	if !ok {
		return
	}
	out, err := h.Service.Kitchen(r.Context(), c.scope, since)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// MarkDishes is POST …/kitchen/orders/{oid}/mark.
func (h *Handlers) MarkDishes(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	order, ok := pathID(w, r, "oid")
	if !ok {
		return
	}
	var in struct {
		From   *string `json:"from"`
		To     *string `json:"to"`
		Dishes []struct {
			ID       uuid.UUID `json:"id"`
			Quantity int       `json:"quantity"`
			Takeaway bool      `json:"takeaway"`
		} `json:"dishes"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.From == nil || in.To == nil || in.Dishes == nil {
		httpx.BadRequest(w, r)
		return
	}
	dishes := make([]SeenDish, len(in.Dishes))
	for i, d := range in.Dishes {
		dishes[i] = SeenDish{ID: d.ID, Quantity: d.Quantity, Takeaway: d.Takeaway}
	}
	if err := h.Service.MarkDishes(r.Context(), c.scope, order, *in.From, *in.To, dishes); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SeenCancelled is POST …/kitchen/orders/{oid}/seen.
func (h *Handlers) SeenCancelled(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	order, ok := pathID(w, r, "oid")
	if !ok {
		return
	}
	var in struct {
		Dishes []uuid.UUID `json:"dishes"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Dishes == nil {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.SeenCancelled(r.Context(), c.scope, order, in.Dishes); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
