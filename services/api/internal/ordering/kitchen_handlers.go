package ordering

import (
	"net/http"
	"strconv"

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
