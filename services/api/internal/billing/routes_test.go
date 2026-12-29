package billing_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
)

// finishing are the routes a paused restaurant keeps, to finish what was open
// (D-04). Everything else that writes is refused.
var finishing = []string{
	"POST /api/restaurants/{rid}/kitchen/orders/{oid}/mark",
	"POST /api/restaurants/{rid}/kitchen/orders/{oid}/seen",
	"POST /api/restaurants/{rid}/orders/{oid}/confirm",
	"POST /api/restaurants/{rid}/orders/{oid}/lines/{lid}/cancel",
	"POST /api/restaurants/{rid}/tables/{tid}/close",
	"POST /api/restaurants/{rid}/waiter-calls/{cid}/on-my-way",
	"PUT /api/restaurants/{rid}/orders/{oid}/served",
}

func TestReadOnlyRoutes(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.clock = trialEnd
	e.tick(restA)
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")

	var marked []string
	owner := e.login(e.owner)
	rules := e.routes.App.Rules()
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		rule := rules[key]
		if rule.WhileReadOnly {
			marked = append(marked, key)
		}
		method, pattern, _ := strings.Cut(key, " ")
		if rule.Access != authz.Restaurant || method == http.MethodGet {
			continue
		}
		path := pattern
		for strings.Contains(path, "{") {
			from, to := strings.Index(path, "{"), strings.Index(path, "}")
			id := uuid.NewString()
			if path[from:to+1] == "{rid}" {
				id = restA.String()
			}
			path = path[:from] + id + path[to+1:]
		}
		rec := e.serve(owner, method, path, map[string]any{})
		refused := rec.status == http.StatusForbidden && rec.code() == "restaurant_read_only"
		if want := !slices.Contains(finishing, key); refused != want {
			t.Errorf("%s: %d %q, refused as read-only %v, want %v", key, rec.status, rec.code(), refused, want)
		}
	}
	if !slices.Equal(marked, finishing) {
		t.Errorf("WhileReadOnly is set on %v, want %v", marked, finishing)
	}
}

func TestPausedRestaurantFinishesOpenOrders(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	f := e.floor(restA)
	staff := e.login(e.staff)
	placed := e.expect(staff, http.MethodPost, app(restA, "/orders"), f.order(true, 3), http.StatusCreated, "")
	order := placed["order_id"].(string)
	line := e.text(`SELECT id::text FROM order_lines WHERE order_id = $1`, order)
	call := uuid.New()
	e.exec(`INSERT INTO waiter_calls (id, restaurant_id, visit_id, called_at)
		SELECT $1, restaurant_id, visit_id, now() FROM orders WHERE id = $2`, call, order)

	// The trial ends at noon, the menu pauses at 05:00 the next morning.
	e.clock = at(2, 1, 5, 0)
	e.tick(restA)
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	staff = e.login(e.staff)
	e.expect(staff, http.MethodPost, app(restA, "/waiter-calls/"+call.String()+"/on-my-way"), nil, http.StatusNoContent, "")
	e.expect(staff, http.MethodPost, app(restA, "/kitchen/orders/"+order+"/mark"), map[string]any{
		"from": "in_kitchen", "to": "being_made",
		"dishes": []map[string]any{{"id": line, "quantity": 3, "takeaway": false}}}, http.StatusNoContent, "")
	e.expect(staff, http.MethodPut, app(restA, "/orders/"+order+"/served"), map[string]any{"is_served": true},
		http.StatusNoContent, "")
	e.expect(staff, http.MethodPut, app(restA, "/orders/"+order+"/served"), map[string]any{"is_served": false},
		http.StatusNoContent, "")
	cancelled := e.text(`SELECT id::text FROM order_lines WHERE order_id = $1 AND state <> 'cancelled' ORDER BY id LIMIT 1`, order)
	owner := e.login(e.owner)
	e.expect(owner, http.MethodPost, app(restA, "/orders/"+order+"/lines/"+cancelled+"/cancel"),
		map[string]any{"reason_code": "changed_mind"}, http.StatusNoContent, "")
	e.expect(owner, http.MethodPost, app(restA, "/kitchen/orders/"+order+"/seen"),
		map[string]any{"dishes": []string{cancelled}}, http.StatusNoContent, "")
	e.expect(staff, http.MethodPost, app(restA, "/tables/"+f.table.String()+"/close"), nil, http.StatusNoContent, "")

	// Nothing new starts: an order by hand, a table opened, a guest.
	e.expect(staff, http.MethodPost, app(restA, "/orders"), f.order(true, 1), http.StatusForbidden, "restaurant_read_only")
	e.expect(staff, http.MethodPost, app(restA, "/orders"), f.order(false, 1), http.StatusForbidden, "restaurant_read_only")
	e.expect(staff, http.MethodPost, app(restA, "/tables/"+f.table.String()+"/pin"), map[string]any{"pin": "1234"},
		http.StatusForbidden, "restaurant_read_only")
	if got := e.visitor("alpha", http.MethodGet, "/api/public/tables/"+f.code); got.status != http.StatusNotFound {
		t.Errorf("a guest at a paused restaurant: %d", got.status)
	}
}

func TestSubscriptionRouteRoles(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	for name, c := range map[string]struct {
		user   uuid.UUID
		status int
		code   string
	}{
		"owner":                      {e.owner, http.StatusOK, ""},
		"manager":                    {e.manager, http.StatusOK, ""},
		"staff":                      {e.staff, http.StatusForbidden, "forbidden_capability"},
		"another restaurant's Owner": {e.other, http.StatusNotFound, "not_found"},
	} {
		got := e.send(e.login(c.user), http.MethodGet, app(restA, "/subscription"), nil)
		if got.status != c.status || got.code() != c.code {
			t.Errorf("%s: %d %q, want %d %q", name, got.status, got.code(), c.status, c.code)
		}
	}

	changes := map[string]struct {
		method, path string
		body         any
	}{
		"pause":     {http.MethodPost, "/menu-pause", map[string]any{"reason": "Unpaid setup"}},
		"resume":    {http.MethodPost, "/menu-resume", nil},
		"paid":      {http.MethodPut, "/subscription", map[string]any{"paid_until": "2026-03-01", "from": nil}},
		"trial end": {http.MethodPut, "/subscription/trial-end", map[string]any{"ends_at": "2026-02-05T00:00:00Z"}},
		"churn":     {http.MethodPost, "/churn", map[string]any{"reason": "Closed for good"}},
	}
	for name, c := range changes {
		// Support sees every restaurant and may not change; a Photographer has no
		// access to it.
		for _, who := range []struct {
			name   string
			user   uuid.UUID
			status int
			code   string
		}{
			{"support", e.support, http.StatusForbidden, "forbidden_capability"},
			{"photographer", e.photograph, http.StatusNotFound, "not_found"},
		} {
			got := e.send(e.login(who.user), c.method, adm(restA, c.path), c.body)
			if got.status != who.status || got.code() != who.code {
				t.Errorf("%s by %s: %d %q, want %d %q", name, who.name, got.status, got.code(), who.status, who.code)
			}
		}
		// A restaurant's own session is not one of the admin dashboard.
		owner := e.login(e.owner)
		owner.app = "admin"
		if got := e.serve(owner, c.method, adm(restA, c.path), c.body); got.status != http.StatusUnauthorized {
			t.Errorf("%s by the Owner on the admin host: %d", name, got.status)
		}
		// An unknown restaurant.
		if got := e.send(e.login(e.admin), c.method, adm(uuid.New(), c.path), c.body); got.status != http.StatusNotFound {
			t.Errorf("%s of an unknown restaurant: %d", name, got.status)
		}
	}
	e.wantStanding(restA, "active full - trialing")
	// Support reads the records; a Platform Owner changes them.
	e.expect(e.login(e.support), http.MethodGet, adm(restA, "/subscription"), nil, http.StatusOK, "")
	e.expect(e.login(e.photograph), http.MethodGet, adm(restA, "/subscription"), nil, http.StatusNotFound, "")
	e.expect(e.login(e.platform), http.MethodPost, adm(restA, "/menu-pause"), map[string]any{"reason": "Unpaid setup"},
		http.StatusNoContent, "")
}
