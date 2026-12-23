package tenancy

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
)

// SwitchHandlers serves the role switches (D-115) of both dashboards. The
// access middleware has checked the restaurant and the capability.
type SwitchHandlers struct {
	Switches *Switches
}

type switchStateJSON struct {
	Key       string `json:"key"`
	Role      string `json:"role"`
	IsOn      bool   `json:"is_on"`
	Available bool   `json:"available"`
}

// List returns the seven switches (GET .../restaurants/{rid}/role-switches).
func (h *SwitchHandlers) List(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	list, err := h.Switches.List(r.Context(), p.RestaurantID, p.UserID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]switchStateJSON, 0, len(list))
	for _, s := range list {
		out = append(out, switchStateJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"switches": out})
}

// Set turns one switch on or off (PUT .../role-switches/{key}).
func (h *SwitchHandlers) Set(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in struct {
		IsOn *bool `json:"is_on"`
		From *bool `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.IsOn == nil || in.From == nil {
		httpx.BadRequest(w, r)
		return
	}
	state, err := h.Switches.Set(r.Context(), p.RestaurantID, p.UserID, chi.URLParam(r, "key"), *in.From, *in.IsOn)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, switchStateJSON(state))
}
