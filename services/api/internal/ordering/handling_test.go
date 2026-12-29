package ordering_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/ordering"
)

// counterOrder is an order without a table that staff take; it returns its ID
// and the ID of its first line.
func (f *floor) counterOrder(lines ...map[string]any) (string, string) {
	f.t.Helper()
	rec := f.send(f.waiter, http.MethodPost, ordersPath(),
		f.hand("counter", map[string]any{"customer_name": "Asha"}, lines...))
	expect(f.t, "counter order", rec, http.StatusCreated, "")
	id := str(f.t, decode(f.t, rec), "order_id")
	return id, f.lineIDs(id)[0]
}

func (f *floor) lineIDs(order string) []string {
	f.t.Helper()
	var out []string
	rows, err := f.d.Admin.Query(context.Background(), `SELECT id::text FROM order_lines WHERE order_id = $1 ORDER BY position`, order)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// lastOrder is the ID of the order placed last.
func (f *floor) lastOrder() string {
	f.t.Helper()
	var id string
	if err := f.d.Admin.QueryRow(context.Background(),
		`SELECT id::text FROM orders WHERE restaurant_id = $1 ORDER BY placed_at DESC, id DESC LIMIT 1`, restA).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *floor) cancel(c *client, order, line, reason, note string) *httptest.ResponseRecorder {
	f.t.Helper()
	body := map[string]any{"reason_code": reason}
	if note != "" {
		body["reason"] = note
	}
	return f.send(c, http.MethodPost, ordersPath()+"/"+order+"/lines/"+line+"/cancel", body)
}

func (f *floor) served(order string, is bool) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(f.waiter, http.MethodPut, ordersPath()+"/"+order+"/served", map[string]any{"is_served": is})
}

func (f *floor) confirm(order string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(f.waiter, http.MethodPost, ordersPath()+"/"+order+"/confirm", nil)
}

func (f *floor) split(order, line string, from, pack int) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(f.waiter, http.MethodPut, ordersPath()+"/"+order+"/lines/"+line+"/takeaway",
		map[string]any{"from_quantity": from, "quantity": pack})
}

func (f *floor) live(c *client, since int64) map[string]any {
	f.t.Helper()
	rec := f.send(c, http.MethodGet, ordersPath()+"/live?since="+strconv.FormatInt(since, 10), nil)
	expect(f.t, "live", rec, http.StatusOK, "")
	return decode(f.t, rec)
}

func list(m map[string]any, key string) []map[string]any {
	var out []map[string]any
	for _, v := range m[key].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

func changeNo(m map[string]any) int64 { return int64(m["change_no"].(float64)) }

func TestCancelRules(t *testing.T) {
	f := newFloor(t)
	counter := f.restaurantUser(restA, "staff")
	f.exec(`UPDATE restaurant_memberships SET counter_access = true, counter_access_by = $2, counter_access_at = now()
		WHERE user_id = $1`, counter.user, f.owner.user)
	people := map[string]*client{
		"staff": f.waiter, "counter access": counter,
		"manager": f.restaurantUser(restA, "manager"), "owner": f.owner,
	}
	for _, rule := range []string{"staff", "managers", "until_cooking"} {
		f.exec(`UPDATE ordering_settings SET cancel_rule = $2 WHERE restaurant_id = $1`, restA, rule)
		for role, who := range people {
			for _, stage := range []string{"before cooking", "being made", "served"} {
				t.Run(rule+"/"+role+"/"+stage, func(t *testing.T) {
					f.t = t
					order, line := f.counterOrder()
					switch stage {
					case "being made":
						expect(t, "start", f.mark(order, "in_kitchen", "being_made", line), http.StatusNoContent, "")
					case "served":
						expect(t, "served", f.served(order, true), http.StatusNoContent, "")
					}
					rec := f.cancel(who, order, line, "sold_out", "")
					allowed := role != "staff" || rule == "staff" || (rule == "until_cooking" && stage == "before cooking")
					if allowed {
						expect(t, "cancel", rec, http.StatusNoContent, "")
						if n := f.count(`SELECT count(*) FROM order_lines WHERE id = $1 AND state = 'cancelled'
							AND cancelled_by = $2 AND cancelled_by_kind = 'staff'`, line, who.user); n != 1 {
							t.Error("not cancelled in their name")
						}
					} else {
						expect(t, "cancel", rec, http.StatusForbidden, "cancel_not_allowed")
					}
				})
			}
		}
	}
}

func TestCancelNeedsReason(t *testing.T) {
	f := newFloor(t)
	order, line := f.counterOrder()
	expect(t, "no reason", f.cancel(f.owner, order, line, "", ""), http.StatusUnprocessableEntity, "validation")
	expect(t, "a system reason", f.cancel(f.owner, order, line, "no_pin", ""), http.StatusUnprocessableEntity, "validation")
	expect(t, "other without a text", f.cancel(f.owner, order, line, "other", ""), http.StatusUnprocessableEntity, "validation")
	expect(t, "a text with a ready reason", f.cancel(f.owner, order, line, "sold_out", "x"), http.StatusUnprocessableEntity, "validation")
	expect(t, "other", f.cancel(f.owner, order, line, "other", "guest left"), http.StatusNoContent, "")
	expect(t, "again", f.cancel(f.owner, order, line, "sold_out", ""), http.StatusConflict, "already_cancelled")
	events := f.events("order_line.cancelled", restA)
	if len(events) != 1 || events[0]["reason_code"] != "other" {
		t.Fatalf("%v", events)
	}
	if raw, _ := json.Marshal(events); strings.Contains(string(raw), "guest left") {
		t.Fatal("the text is in an event")
	}
}

func TestConfirmRacesCancel(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	expect(t, "a later order", f.place(a, f.line(), f.line()), http.StatusOK, "")
	order := f.lastOrder()
	lines := f.lineIDs(order)
	var wg sync.WaitGroup
	for _, fn := range []func() *httptest.ResponseRecorder{
		func() *httptest.ResponseRecorder { return f.confirm(order) },
		func() *httptest.ResponseRecorder { return f.confirm(order) },
		func() *httptest.ResponseRecorder { return f.cancel(f.owner, order, lines[0], "sold_out", "") },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := fn(); rec.Code != http.StatusNoContent {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		}()
	}
	wg.Wait()
	if n := f.count(`SELECT count(*) FROM order_lines WHERE id = $1 AND state = 'cancelled'`, lines[0]); n != 1 {
		t.Error("the cancelled dish is in the kitchen")
	}
	if n := f.count(`SELECT count(*) FROM order_lines WHERE id = $1 AND state = 'in_kitchen'`, lines[1]); n != 1 {
		t.Error("the other dish is not in the kitchen")
	}
	if n := len(f.events("order.confirmed", restA)); n != 1 {
		t.Errorf("confirmed %d times", n)
	}
}

func TestSplitForTakeaway(t *testing.T) {
	f := newFloor(t)
	line := f.line()
	line["quantity"], line["request_codes"], line["note"] = 3, []string{"less_spicy"}, "well done"
	order, first := f.counterOrder(line)

	expect(t, "pack one", f.split(order, first, 3, 1), http.StatusNoContent, "")
	expect(t, "the same again", f.split(order, first, 3, 1), http.StatusConflict, "version_conflict")
	if n := f.count(`SELECT count(*) FROM order_lines WHERE order_id = $1`, order); n != 2 {
		t.Fatalf("%d lines", n)
	}
	for _, want := range []struct {
		quantity int
		takeaway bool
	}{{2, false}, {1, true}} {
		if n := f.count(`SELECT count(*) FROM order_lines l JOIN order_line_requests r ON r.line_id = l.id
			WHERE l.order_id = $1 AND l.quantity = $2 AND l.takeaway = $3 AND r.code = 'less_spicy'
			AND l.request_note = 'well done' AND l.state = 'in_kitchen' AND l.unit_paise = (SELECT unit_paise FROM order_lines WHERE id = $4)`,
			order, want.quantity, want.takeaway, first); n != 1 {
			t.Errorf("no line of %d, to pack %v", want.quantity, want.takeaway)
		}
	}
	expect(t, "pack all", f.split(order, first, 2, 2), http.StatusNoContent, "")
	if n := f.count(`SELECT count(*) FROM order_lines WHERE order_id = $1 AND takeaway`, order); n != 2 {
		t.Error("the mark was not set")
	}
	expect(t, "more than there are", f.split(order, first, 2, 3), http.StatusUnprocessableEntity, "validation")
	expect(t, "start", f.markAs(f.waiter, order, "in_kitchen", "being_made", seenDish(first, 2, true)),
		http.StatusNoContent, "")
	expect(t, "being made", f.split(order, first, 2, 0), http.StatusConflict, "being_made")
}

func TestServedCanBeUndone(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	expect(t, "a later order", f.place(a), http.StatusOK, "")
	expect(t, "not yet confirmed", f.served(f.lastOrder(), true), http.StatusConflict, "nothing_to_serve")

	order, _ := f.counterOrder()
	for _, is := range []bool{true, true, false} {
		expect(t, "served", f.served(order, is), http.StatusNoContent, "")
		n := f.count(`SELECT count(*) FROM orders WHERE id = $1 AND (served_at IS NOT NULL) = $2 AND (served_by IS NOT NULL) = $2`, order, is)
		if n != 1 {
			t.Errorf("served %v not saved", is)
		}
	}
	if n := len(f.events("order.served_changed", restA)); n != 2 {
		t.Errorf("%d events", n)
	}
}

func (f *floor) callWaiter(key string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.diner("alpha", key, http.MethodPost, "/api/public/waiter-calls", nil)
}

func TestOneOpenCallPerVisit(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	expect(t, "before the PIN", f.callWaiter(a), http.StatusConflict, "not_connected")
	f.connect(a)
	expect(t, "call", f.callWaiter(a), http.StatusNoContent, "")
	expect(t, "again", f.callWaiter(a), http.StatusNoContent, "")
	if n := f.count(`SELECT count(*) FROM waiter_calls`); n != 1 {
		t.Fatalf("%d calls", n)
	}
	if call, ok := f.me(a)["waiter_call"].(map[string]any); !ok || call["on_the_way"] != false {
		t.Fatalf("%v", f.me(a)["waiter_call"])
	}
	var id string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id::text FROM waiter_calls`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	answer := appPath(restA, "/waiter-calls/"+id+"/on-my-way")
	expect(t, "on my way", f.send(f.waiter, http.MethodPost, answer, nil), http.StatusNoContent, "")
	expect(t, "twice", f.send(f.waiter, http.MethodPost, answer, nil), http.StatusNoContent, "")
	if call := f.me(a)["waiter_call"].(map[string]any); call["on_the_way"] != true {
		t.Fatalf("%v", call)
	}
	expect(t, "a new call", f.callWaiter(a), http.StatusNoContent, "")
	if len(f.events("waiter_call.made", restA)) != 2 || len(f.events("waiter_call.answered", restA)) != 1 {
		t.Fatal("events")
	}
}

func TestCallEndsWithVisit(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	expect(t, "call", f.callWaiter(a), http.StatusNoContent, "")
	before := changeNo(f.live(f.waiter, 0))
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	if n := f.count(`SELECT count(*) FROM waiter_calls WHERE answered_at IS NULL`); n != 0 {
		t.Fatal("the call is still open")
	}
	calls := list(f.live(f.waiter, before), "calls")
	if len(calls) != 1 || calls[0]["answered"] != true {
		t.Fatalf("%v", calls)
	}
	expect(t, "after closing", f.callWaiter(a), http.StatusConflict, "not_connected")
}

func TestLiveOnlyChanges(t *testing.T) {
	f := newFloor(t)
	f.phone()
	all := f.live(f.waiter, 0)
	tables, orders := list(all, "tables"), list(all, "orders")
	if len(tables) != 1 || len(orders) != 1 || tables[0]["label"] != "Table 4" || orders[0]["closed"] != false {
		t.Fatalf("%v", all)
	}
	if p := list(tables[0], "phones"); len(p) != 1 || p[0]["state"] != "waiting_for_pin" {
		t.Fatalf("%v", p)
	}
	none := f.live(f.waiter, changeNo(all))
	if len(list(none, "tables"))+len(list(none, "orders"))+len(list(none, "calls")) != 0 || changeNo(none) != changeNo(all) {
		t.Fatalf("%v", none)
	}
	order, _ := f.counterOrder()
	next := f.live(f.waiter, changeNo(all))
	if got := list(next, "orders"); len(got) != 1 || got[0]["id"] != order || got[0]["customer_name"] != "Asha" ||
		got[0]["source"] != "counter" || len(list(next, "tables")) != 0 {
		t.Fatalf("%v", next)
	}
	expect(t, "since is a number", f.send(f.waiter, http.MethodGet, ordersPath()+"/live?since=x", nil),
		http.StatusBadRequest, "invalid_request")
}

func TestLiveCatchesUp(t *testing.T) {
	f := newFloor(t)
	seen := changeNo(f.live(f.waiter, 0))
	a := f.phone()
	f.connect(a)
	expect(t, "a later order", f.place(a), http.StatusOK, "")
	got := f.live(f.waiter, seen)
	if len(list(got, "orders")) != 2 {
		t.Fatalf("%v", got)
	}
	table := list(got, "tables")[0]
	if table["visit"] == nil || list(table, "phones")[0]["is_main"] != true {
		t.Fatalf("%v", table)
	}
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	got = f.live(f.waiter, changeNo(got))
	table = list(got, "tables")[0]
	if table["visit"] != nil || len(list(table, "phones")) != 0 {
		t.Fatalf("%v", table)
	}
	orders := list(got, "orders")
	if len(orders) != 2 || orders[0]["closed"] != true || orders[1]["closed"] != true {
		t.Fatalf("%v", orders)
	}
	if fresh := f.live(f.waiter, 0); len(list(fresh, "orders")) != 0 || len(list(fresh, "tables")) != 0 {
		t.Fatalf("the next visit sees the last: %v", fresh)
	}
}

func TestLiveDropsAPhoneThatWaitedTooLong(t *testing.T) {
	f := newFloor(t)
	f.phone()
	seen := changeNo(f.live(f.waiter, 0))
	f.advance(16 * time.Minute)
	got := f.live(f.waiter, seen)
	if len(list(got, "tables")) != 1 || len(list(list(got, "tables")[0], "phones")) != 0 {
		t.Fatalf("%v", got)
	}
	if o := list(got, "orders"); len(o) != 1 || o[0]["closed"] != true {
		t.Fatalf("%v", o)
	}
}

func TestLiveHasNoPinOrKey(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	pin := f.pin(a)
	body := f.live(f.waiter, 0)
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, inner := range x {
				if k == "pin" || strings.Contains(k, "key") {
					t.Errorf("field %q", k)
				}
				walk(inner)
			}
		case []any:
			for _, inner := range x {
				walk(inner)
			}
		case string:
			if x == pin || x == a {
				t.Error("the PIN or the key is in the answer")
			}
		}
	}
	walk(body)
}

func TestLiveShowsWhatTheKitchenNeeds(t *testing.T) {
	f := newFloor(t)
	line := f.line()
	line["request_codes"], line["note"] = []string{"less_spicy"}, "no coriander"
	f.counterOrder(line)
	got := list(list(f.live(f.waiter, 0), "orders")[0], "lines")[0]
	if got["note"] != "no coriander" || got["can_cancel"] != true {
		t.Fatalf("%v", got)
	}
	if r := list(got, "requests"); len(r) != 1 || r[0]["code"] != "less_spicy" {
		t.Fatalf("%v", r)
	}
	f.exec(`UPDATE ordering_settings SET cancel_rule = 'managers' WHERE restaurant_id = $1`, restA)
	if got := list(list(f.live(f.waiter, 0), "orders")[0], "lines")[0]; got["can_cancel"] != false {
		t.Fatalf("%v", got)
	}
}

func TestStaffMenuHasTables(t *testing.T) {
	f := newFloor(t)
	rec := f.send(f.waiter, http.MethodGet, ordersPath()+"/menu", nil)
	expect(t, "menu", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["is_ordering_on"] != true || len(list(got, "tables")) != 1 || len(list(got["menu"].(map[string]any), "categories")) != 1 {
		t.Fatalf("%v", got)
	}
}

func TestHandlingAnotherRestaurant404(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	expect(t, "call", f.callWaiter(a), http.StatusNoContent, "")
	order := f.lastOrder()
	line := f.lineIDs(order)[0]
	var call string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id::text FROM waiter_calls`).Scan(&call); err != nil {
		t.Fatal(err)
	}
	bravo := f.restaurantUser(restB, "owner")
	base := appPath(restB, "")
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"confirm":      f.send(bravo, http.MethodPost, base+"/orders/"+order+"/confirm", nil),
		"served":       f.send(bravo, http.MethodPut, base+"/orders/"+order+"/served", map[string]any{"is_served": true}),
		"takeaway":     f.send(bravo, http.MethodPut, base+"/orders/"+order+"/lines/"+line+"/takeaway", map[string]any{"from_quantity": 1, "quantity": 1}),
		"cancel":       f.send(bravo, http.MethodPost, base+"/orders/"+order+"/lines/"+line+"/cancel", map[string]any{"reason_code": "sold_out"}),
		"call":         f.send(bravo, http.MethodPost, base+"/waiter-calls/"+call+"/on-my-way", nil),
		"alpha's live": f.send(bravo, http.MethodGet, ordersPath()+"/live", nil),
		"alpha's menu": f.send(bravo, http.MethodGet, ordersPath()+"/menu", nil),
	} {
		expect(t, name, rec, http.StatusNotFound, "not_found")
	}
	own := f.send(bravo, http.MethodGet, base+"/orders/live", nil)
	expect(t, "bravo's own", own, http.StatusOK, "")
	if got := decode(t, own); len(list(got, "orders"))+len(list(got, "tables"))+len(list(got, "calls")) != 0 {
		t.Fatalf("bravo sees alpha: %v", got)
	}
	// Serving guests is the restaurant's: the team's dashboard has no route.
	for _, role := range []string{"photographer", "support"} {
		expect(t, role, f.send(f.internalUser(role), http.MethodGet, ordersPath()+"/live", nil),
			http.StatusNotFound, "not_found")
	}
}

func TestCleanup(t *testing.T) {
	f := newFloor(t)
	ctx := context.Background()
	served, _ := f.counterOrder()
	cancelled, line := f.counterOrder()
	f.counterOrder() // never marked Served
	a := f.phone()
	f.connect(a)
	expect(t, "call", f.callWaiter(a), http.StatusNoContent, "")
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")

	f.advance(20 * 24 * time.Hour)
	expect(t, "served late", f.served(served, true), http.StatusNoContent, "")
	expect(t, "cancelled late", f.cancel(f.owner, cancelled, line, "sold_out", ""), http.StatusNoContent, "")

	run := func(after time.Duration) ordering.CleanupCounts {
		c, err := ordering.Cleanup(ctx, f.d.Pools.Platform, time.Now().Add(after))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	day := 24 * time.Hour
	if c := run(29 * day); c != (ordering.CleanupCounts{}) {
		t.Fatalf("too early: %+v", c)
	}
	if c := run(31 * day); c != (ordering.CleanupCounts{Contacts: 1, Phones: 1, Calls: 1}) {
		t.Fatalf("after 31 days: %+v", c)
	}
	if c := run(31 * day); c != (ordering.CleanupCounts{}) {
		t.Fatalf("twice: %+v", c)
	}
	if c := run(51 * day); c.Contacts != 2 {
		t.Fatalf("served and cancelled count from then: %+v", c)
	}
	if n := f.count(`SELECT count(*) FROM orders WHERE device_id IS NOT NULL`); n != 0 {
		t.Fatal("an order still names a deleted phone")
	}
}

func TestWorkerExpiresWaitingPhones(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	run := func(after time.Duration) int {
		n, err := ordering.ExpireWaiting(context.Background(), f.d.Pools.Platform, time.Now().Add(after))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := run(14 * time.Minute); n != 0 {
		t.Fatal(n)
	}
	if n := run(16 * time.Minute); n != 1 {
		t.Fatal(n)
	}
	if n := run(16 * time.Minute); n != 0 {
		t.Fatal("twice", n)
	}
	if got := f.lineStates(); got != "cancelled:no_pin" {
		t.Fatal(got)
	}
	if f.state(a) != "expired" || len(f.events("table_phone.expired", restA)) != 1 {
		t.Fatal("not expired")
	}
	if kinds := f.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'table_phone.expired' AND actor_kind = 'system'`); kinds != 1 {
		t.Fatal("not the system's doing")
	}
}

func TestRemovedTableTurnsAwayItsWaitingPhones(t *testing.T) {
	f := newFloor(t)
	f.phone()
	expect(t, "remove", f.send(f.owner, http.MethodDelete, appPath(restA, "/tables/"+f.table.String()), nil), http.StatusNoContent, "")
	if got := f.lineStates(); got != "cancelled:turned_away" {
		t.Fatal(got)
	}
	if n := f.count(`SELECT count(*) FROM visit_devices WHERE state = 'turned_away'`); n != 1 {
		t.Fatal("the phone still waits")
	}
}

// Asking what changed never hands out the history: an order that is over and a
// day old stays out, whatever number is asked from.
func TestLiveLeavesOutOldFinishedOrders(t *testing.T) {
	f := newFloor(t)
	f.counterOrder()
	f.counterOrder()
	all := f.live(f.waiter, 0)
	if len(list(all, "orders")) != 2 || len(list(f.live(f.waiter, 1), "orders")) != 1 {
		t.Fatalf("%v", all)
	}
	f.advance(25 * time.Hour)
	if got := list(f.live(f.waiter, 1), "orders"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}
