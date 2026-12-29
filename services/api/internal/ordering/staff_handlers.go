package ordering

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

const qrPixels = 1024

// Handlers serves the dashboards' routes. The access middleware has checked
// the restaurant and the capability.
type Handlers struct {
	Service *Service
}

// call is one authenticated request on a restaurant.
type call struct {
	principal authz.Principal
	scope     db.Scope
	actor     teamchange.Actor
}

func (h *Handlers) call(w http.ResponseWriter, r *http.Request) (call, bool) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok || p.RestaurantID == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusUnauthorized, "unauthenticated")
		return call{}, false
	}
	a, err := teamchange.ActorOf(r, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return call{}, false
	}
	a.Notify = h.Service.Notifier
	return call{principal: p, scope: db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID}, actor: a}, true
}

// pathID parses the {name} of the path; anything but a UUID is not found.
func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil || id == uuid.Nil {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return uuid.Nil, false
	}
	return id, true
}

type tableJSON struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	URL   string    `json:"url"`
}

func toTableJSON(t Table) tableJSON { return tableJSON{ID: t.ID, Label: t.Label, URL: t.URL} }

func tablesJSON(list []Table) map[string]any {
	out := make([]tableJSON, 0, len(list))
	for _, t := range list {
		out = append(out, toTableJSON(t))
	}
	return map[string]any{"tables": out}
}

// Tables is GET …/tables.
func (h *Handlers) Tables(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	list, err := h.Service.Tables(r.Context(), c.scope)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tablesJSON(list))
}

// CreateTables is POST …/tables.
func (h *Handlers) CreateTables(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	var in struct {
		Labels []string `json:"labels"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Labels == nil {
		httpx.BadRequest(w, r)
		return
	}
	list, err := h.Service.CreateTables(r.Context(), c.scope, c.actor, in.Labels)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, tablesJSON(list))
}

// RenameTable is PATCH …/tables/{tid}.
func (h *Handlers) RenameTable(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	var in struct {
		Label *string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.Label == nil {
		httpx.BadRequest(w, r)
		return
	}
	t, err := h.Service.RenameTable(r.Context(), c.scope, c.actor, id, *in.Label)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTableJSON(t))
}

// RemoveTable is DELETE …/tables/{tid}.
func (h *Handlers) RemoveTable(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	if err := h.Service.RemoveTable(r.Context(), c.scope, c.actor, id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fileName keeps the letters and digits of a table's name for a download.
func fileName(label string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(label) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	return "table-" + strings.Trim(b.String(), "-")
}

// TableQR is GET …/tables/{tid}/qr?format=svg|png.
func (h *Handlers) TableQR(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	if format != "svg" && format != "png" {
		httpx.WriteError(w, r, apperr.Invalid("validation", map[string]string{"format": "format_invalid"}))
		return
	}
	t, err := h.Service.Table(r.Context(), c.scope, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var body []byte
	contentType := "image/png"
	if format == "svg" {
		var svg string
		if svg, err = qrsvg.SVG(t.URL); err == nil {
			body, contentType = []byte(svg), "image/svg+xml"
		}
	} else {
		body, err = qrsvg.PNG(t.URL, qrPixels)
	}
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("draw the QR code: %w", err))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(fileName(t.Label)+"."+format))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

type settingsJSON struct {
	OrderingOn    bool   `json:"ordering_on"`
	OrderRoute    string `json:"order_route"`
	CancelRule    string `json:"cancel_rule"`
	KitchenLocale string `json:"kitchen_locale"`
	TaxDisplaySet bool   `json:"tax_display_set"`
}

func toSettingsJSON(v SettingsView) settingsJSON {
	return settingsJSON{OrderingOn: v.On, OrderRoute: v.Route, CancelRule: v.CancelRule,
		KitchenLocale: v.KitchenLocale, TaxDisplaySet: v.TaxDisplaySet}
}

// Settings is GET …/ordering-settings.
func (h *Handlers) Settings(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	v, err := h.Service.Settings(r.Context(), c.scope)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSettingsJSON(v))
}

// SetOrdering is PUT …/ordering-settings.
func (h *Handlers) SetOrdering(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	var in struct {
		OrderingOn *bool   `json:"ordering_on"`
		OrderRoute *string `json:"order_route"`
		From       *struct {
			OrderingOn *bool   `json:"ordering_on"`
			OrderRoute *string `json:"order_route"`
		} `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.OrderingOn == nil || in.OrderRoute == nil ||
		in.From == nil || in.From.OrderingOn == nil || in.From.OrderRoute == nil {
		httpx.BadRequest(w, r)
		return
	}
	v, err := h.Service.SetOrdering(r.Context(), c.scope, c.actor,
		Ordering{On: *in.From.OrderingOn, Route: *in.From.OrderRoute}, Ordering{On: *in.OrderingOn, Route: *in.OrderRoute})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSettingsJSON(v))
}

// SetCancelRule is PUT …/ordering-settings/cancel-rule.
func (h *Handlers) SetCancelRule(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	var in struct {
		CancelRule *string `json:"cancel_rule"`
		From       *string `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.CancelRule == nil || in.From == nil {
		httpx.BadRequest(w, r)
		return
	}
	v, err := h.Service.SetCancelRule(r.Context(), c.scope, c.actor, *in.From, *in.CancelRule)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSettingsJSON(v))
}

// SetKitchenLocale is PUT …/ordering-settings/kitchen-locale.
func (h *Handlers) SetKitchenLocale(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	var in struct {
		KitchenLocale *string `json:"kitchen_locale"`
		From          *string `json:"from"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil || in.KitchenLocale == nil || in.From == nil {
		httpx.BadRequest(w, r)
		return
	}
	v, err := h.Service.SetKitchenLocale(r.Context(), c.scope, c.actor, *in.From, *in.KitchenLocale)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSettingsJSON(v))
}

// EnterPIN answers POST /tables/{tid}/pin.
func (h *Handlers) EnterPIN(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "tid")
	if !ok {
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	out, err := h.Service.EnterPIN(r.Context(), c.scope, id, body.PIN)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// onPath answers a change named by one ID of the path, with no body: 204.
func (h *Handlers) onPath(name string, fn func(ctx context.Context, scope db.Scope, id uuid.UUID) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := h.call(w, r)
		if !ok {
			return
		}
		id, ok := pathID(w, r, name)
		if !ok {
			return
		}
		noContent(w, r, fn(r.Context(), c.scope, id))
	}
}

// ClearWaiting answers POST /tables/{tid}/clear-waiting.
func (h *Handlers) ClearWaiting() http.HandlerFunc { return h.onPath("tid", h.Service.ClearWaiting) }

// OnMyWay answers POST /tables/{tid}/on-my-way.
func (h *Handlers) OnMyWay() http.HandlerFunc { return h.onPath("tid", h.Service.OnMyWay) }

// CloseTable answers POST /tables/{tid}/close.
func (h *Handlers) CloseTable() http.HandlerFunc { return h.onPath("tid", h.Service.CloseTable) }

// RemoveAllPhones answers POST /tables/{tid}/remove-phones.
func (h *Handlers) RemoveAllPhones() http.HandlerFunc {
	return h.onPath("tid", h.Service.RemoveAllPhones)
}

// MakeMain answers POST /table-phones/{pid}/make-main.
func (h *Handlers) MakeMain() http.HandlerFunc { return h.onPath("pid", h.Service.MakeMain) }

// RemovePhone answers POST /table-phones/{pid}/remove.
func (h *Handlers) RemovePhone() http.HandlerFunc { return h.onPath("pid", h.Service.RemovePhone) }

// staffLineJSON is one line of an order staff take: a dish with its price on
// request carries the price they type.
type staffLineJSON struct {
	lineJSON
	TypedPricePaise int64 `json:"typed_price_paise"`
}

// PlaceOrder answers POST /orders.
func (h *Handlers) PlaceOrder(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	var body struct {
		ClientOrderID uuid.UUID       `json:"client_order_id"`
		Source        string          `json:"source"`
		TableID       uuid.UUID       `json:"table_id"`
		CustomerName  string          `json:"customer_name"`
		Lines         []staffLineJSON `json:"lines"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &body, maxOrderBody); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	order := StaffOrder{ClientOrderID: body.ClientOrderID, Source: body.Source, TableID: body.TableID,
		CustomerName: body.CustomerName, Lines: make([]LineInput, len(body.Lines))}
	for i, l := range body.Lines {
		order.Lines[i] = l.input()
		order.Lines[i].TypedPaise = l.TypedPricePaise
	}
	placed, err := h.Service.PlaceStaff(r.Context(), c.scope, order)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, placed)
}

// actor is what the cancel setting needs to know about the person asking.
func (c call) cancelActor() CancelActor {
	return CancelActor{MayCancelAny: c.principal.Has(authz.OrdersCancel)}
}

// Live answers GET /orders/live?since=.
func (h *Handlers) Live(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	since := int64(0)
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			httpx.BadRequest(w, r)
			return
		}
		since = n
	}
	out, err := h.Service.Live(r.Context(), c.scope, c.cancelActor(), since)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// OrderMenu answers GET /orders/menu.
func (h *Handlers) OrderMenu(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	out, err := h.Service.StaffMenu(r.Context(), c.scope)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Confirm answers POST /orders/{oid}/confirm.
func (h *Handlers) Confirm() http.HandlerFunc { return h.onPath("oid", h.Service.Confirm) }

// AnswerCall answers POST /waiter-calls/{cid}/on-my-way.
func (h *Handlers) AnswerCall() http.HandlerFunc { return h.onPath("cid", h.Service.AnswerCall) }

// SetServed answers PUT /orders/{oid}/served.
func (h *Handlers) SetServed(w http.ResponseWriter, r *http.Request) {
	c, ok := h.call(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "oid")
	if !ok {
		return
	}
	var body struct {
		IsServed *bool `json:"is_served"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil || body.IsServed == nil {
		httpx.BadRequest(w, r)
		return
	}
	noContent(w, r, h.Service.SetServed(r.Context(), c.scope, id, *body.IsServed))
}

// line reads the order and line of the path.
func (h *Handlers) line(w http.ResponseWriter, r *http.Request) (c call, order, line uuid.UUID, ok bool) {
	if c, ok = h.call(w, r); !ok {
		return
	}
	if order, ok = pathID(w, r, "oid"); !ok {
		return
	}
	line, ok = pathID(w, r, "lid")
	return
}

// SetTakeaway answers PUT /orders/{oid}/lines/{lid}/takeaway.
func (h *Handlers) SetTakeaway(w http.ResponseWriter, r *http.Request) {
	c, order, line, ok := h.line(w, r)
	if !ok {
		return
	}
	var body struct {
		From     *int `json:"from_quantity"`
		Quantity *int `json:"quantity"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil || body.From == nil || body.Quantity == nil {
		httpx.BadRequest(w, r)
		return
	}
	noContent(w, r, h.Service.SetTakeaway(r.Context(), c.scope, order, line, *body.From, *body.Quantity))
}

// CancelLine answers POST /orders/{oid}/lines/{lid}/cancel.
func (h *Handlers) CancelLine(w http.ResponseWriter, r *http.Request) {
	c, order, line, ok := h.line(w, r)
	if !ok {
		return
	}
	var body struct {
		ReasonCode string `json:"reason_code"`
		Reason     string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.BadRequest(w, r)
		return
	}
	noContent(w, r, h.Service.CancelLine(r.Context(), c.scope, c.cancelActor(), order, line, Reason{Code: body.ReasonCode, Note: body.Reason}))
}
