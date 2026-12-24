package ordering_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ordersPath() string { return appPath(restA, "/orders") }

// hand is an order staff enter.
func (f *floor) hand(source string, extra map[string]any, lines ...map[string]any) map[string]any {
	if len(lines) == 0 {
		lines = []map[string]any{f.line()}
	}
	body := map[string]any{"client_order_id": uuid.New(), "source": source, "lines": lines}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (f *floor) atTable() map[string]any {
	return map[string]any{"table_id": f.table}
}

func TestRouteTable(t *testing.T) {
	for route, later := range map[string]string{"staff_first": "waiting_for_staff", "kitchen": "in_kitchen"} {
		t.Run(route, func(t *testing.T) {
			f := newFloor(t)
			f.route(route)
			a := f.phone()
			f.connect(a) // the first order, PIN entered
			expect(t, "a later order", f.place(a), http.StatusOK, "")
			b := f.phone()
			expect(t, "yes", f.answer(a, f.question(a), true), http.StatusNoContent, "")
			if got := f.lines(a); got != "in_kitchen,"+later {
				t.Errorf("main phone: %s", got)
			}
			if got := f.lines(b); got != later {
				t.Errorf("let in by a Yes: %s", got)
			}
			for source, extra := range map[string]map[string]any{
				"table": f.atTable(), "takeaway": {"customer_name": "Asha"}, "counter": {"customer_name": "Asha"},
			} {
				rec := f.send(f.waiter, http.MethodPost, ordersPath(), f.hand(source, extra))
				expect(t, source, rec, http.StatusCreated, "")
				id := str(t, decode(t, rec), "order_id")
				if n := f.count(`SELECT count(*) FROM order_lines l JOIN orders o ON o.id = l.order_id
					WHERE o.id = $1 AND l.state = 'in_kitchen' AND o.confirmed_by = $2 AND o.taken_by = $2 AND o.confirmed_at IS NOT NULL`, id, f.waiter.user); n != 1 {
					t.Errorf("%s: not confirmed and in the kitchen", source)
				}
			}
		})
	}
}

func TestFirstOrderRetryKeepsPhone(t *testing.T) {
	f := newFloor(t)
	key, id := newKey(), uuid.New()
	send := func() map[string]any {
		rec := f.diner("alpha", key, http.MethodPost, "/api/public/orders", f.orderBody(id, f.code))
		expect(t, "send", rec, http.StatusOK, "")
		return decode(t, rec)
	}
	first := send()
	again := send()
	if first["phone_id"] != again["phone_id"] || first["pin"] != again["pin"] || len(again["orders"].([]any)) != 1 {
		t.Fatalf("%v then %v", first, again)
	}
	if f.count(`SELECT count(*) FROM visit_devices`) != 1 || f.count(`SELECT count(*) FROM orders`) != 1 {
		t.Fatal("a second phone or order")
	}
}

func TestRepeatedSendIsOneOrder(t *testing.T) {
	f := newFloor(t)
	key, id := newKey(), uuid.New()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := f.diner("alpha", key, http.MethodPost, "/api/public/orders", f.orderBody(id, f.code))
			if rec.Code != http.StatusOK {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		}()
	}
	wg.Wait()
	if f.count(`SELECT count(*) FROM orders`) != 1 || f.count(`SELECT count(*) FROM visit_devices`) != 1 {
		t.Fatal("more than one")
	}
	rec := f.diner("alpha", newKey(), http.MethodPost, "/api/public/orders", f.orderBody(id, f.code))
	expect(t, "another phone's ID", rec, http.StatusConflict, "order_id_used")
	if strings.Contains(rec.Body.String(), id.String()) {
		t.Fatal(rec.Body.String())
	}

	body := f.hand("counter", map[string]any{"customer_name": "Asha"})
	first := f.send(f.waiter, http.MethodPost, ordersPath(), body)
	again := f.send(f.waiter, http.MethodPost, ordersPath(), body)
	expect(t, "first", first, http.StatusCreated, "")
	expect(t, "again", again, http.StatusCreated, "")
	if decode(t, first)["order_id"] != decode(t, again)["order_id"] || f.count(`SELECT count(*) FROM orders`) != 2 {
		t.Fatal("a hand order twice")
	}
	other := f.restaurantUser(restA, "manager")
	expect(t, "a colleague's ID", f.send(other, http.MethodPost, ordersPath(), body), http.StatusConflict, "order_id_used")
}

func TestTwoPhonesOrderAtOnce(t *testing.T) {
	f := newFloor(t)
	keys := []string{newKey(), newKey()}
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := f.place(k); rec.Code != http.StatusOK {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		}()
	}
	wg.Wait()
	if f.pin(keys[0]) == f.pin(keys[1]) {
		t.Fatal("one PIN for two phones")
	}
	if f.count(`SELECT count(*) FROM orders`) != 2 {
		t.Fatal("orders")
	}
}

func TestOneWaitingOrderPerPhone(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	expect(t, "a second order while waiting", f.place(a), http.StatusConflict, "order_waiting")
}

func TestSoldOutBetweenMenuAndOrder(t *testing.T) {
	f := newFloor(t)
	other := f.env.dish(restA, dishSpec{name: "Vada"})
	f.exec(`UPDATE menu_items SET availability = 'unavailable' WHERE id = $1`, other.item)
	rec := f.place(newKey(), f.line(), map[string]any{"item_id": other.item, "price_entry_id": other.entry, "quantity": 1, "takeaway": false})
	expect(t, "sold out", rec, http.StatusUnprocessableEntity, "item_unavailable")
	if got := problem(t, rec); got[other.item.String()] != "item_unavailable" {
		t.Fatalf("%v", got)
	}
	if f.count(`SELECT count(*) FROM orders`)+f.count(`SELECT count(*) FROM visit_devices`) != 0 {
		t.Fatal("something was saved")
	}
}

func TestPriceTakenAtSend(t *testing.T) {
	f := newFloor(t)
	f.exec(`UPDATE menu_item_price_entries SET amount_paise = 250 WHERE id = $1`, f.dish.entry)
	a := f.phone()
	line := f.me(a)["orders"].([]any)[0].(map[string]any)["lines"].([]any)[0].(map[string]any)
	if line["unit_paise"] != float64(250) || line["names"].(map[string]any)["en"].(map[string]any)["name"] != "Idli" {
		t.Fatalf("%v", line)
	}
	// A price from a phone is not in the request at all.
	priced := f.line()
	priced["typed_price_paise"] = 1
	expect(t, "a price from a phone", f.place(newKey(), priced), http.StatusBadRequest, "invalid_request")
}

// The waiter is told what the server charged, also when the send is repeated.
func TestStaffOrderAnswersItsTotal(t *testing.T) {
	f := newFloor(t)
	line := f.line()
	line["quantity"] = 3
	body := f.hand("counter", map[string]any{"customer_name": "Asha"}, line)
	for _, what := range []string{"first send", "repeat"} {
		rec := f.send(f.waiter, http.MethodPost, ordersPath(), body)
		expect(t, what, rec, http.StatusCreated, "")
		saved := f.count(`SELECT sum(unit_paise * quantity) FROM order_lines`)
		if got := decode(t, rec)["total_paise"]; saved == 0 || got != float64(saved) {
			t.Fatalf("%s: total %v, saved %d", what, got, saved)
		}
	}
}

func TestHandOrderOpensTableWithoutPhone(t *testing.T) {
	f := newFloor(t)
	expect(t, "hand order", f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("table", f.atTable())), http.StatusCreated, "")
	if f.count(`SELECT count(*) FROM table_visits WHERE state = 'open' AND main_phone_id IS NULL AND opened_by = $1`, f.waiter.user) != 1 {
		t.Fatal("the table is not open")
	}
	// The first phone that orders still needs a PIN.
	a := f.phone()
	f.pin(a)
}

func TestCounterOrderHasNameAndNoTable(t *testing.T) {
	f := newFloor(t)
	post := func(body map[string]any) (int, string) {
		rec := f.send(f.waiter, http.MethodPost, ordersPath(), body)
		return rec.Code, code(rec)
	}
	for what, body := range map[string]map[string]any{
		"no name":           f.hand("counter", nil),
		"a blank name":      f.hand("takeaway", map[string]any{"customer_name": "  "}),
		"a table as well":   f.hand("counter", map[string]any{"customer_name": "Asha", "table_id": f.table}),
		"no table":          f.hand("table", nil),
		"another source":    f.hand("swiggy", map[string]any{"customer_name": "Asha"}),
		"a name at a table": f.hand("table", map[string]any{"table_id": f.table, "customer_name": "Asha"}),
	} {
		if status, c := post(body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, status, c)
		}
	}
	rec := f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("counter", map[string]any{"customer_name": "Asha"}))
	expect(t, "counter", rec, http.StatusCreated, "")
	var delete_after, placed time.Time
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT c.delete_after, o.placed_at FROM order_contacts c JOIN orders o ON o.id = c.order_id
		WHERE c.customer_name = 'Asha' AND o.table_id IS NULL`).Scan(&delete_after, &placed); err != nil {
		t.Fatal(err)
	}
	if delete_after.Sub(placed) != 30*24*time.Hour {
		t.Fatalf("kept %v", delete_after.Sub(placed))
	}
	if strings.Contains(f.logs.String(), "Asha") || f.count(`SELECT count(*) FROM audit_logs WHERE payload::text LIKE '%Asha%'`) != 0 {
		t.Fatal("the name is in a log or an event")
	}
	bravo := f.restaurantUser(restB, "owner") // before the table, which would make one
	foreign, _ := f.env.table(restB, "Table 4")
	expect(t, "another restaurant's table", f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("table", map[string]any{"table_id": foreign})),
		http.StatusNotFound, "not_found")
	expect(t, "another restaurant", f.send(bravo, http.MethodPost, ordersPath(), f.hand("counter", map[string]any{"customer_name": "Asha"})),
		http.StatusNotFound, "not_found")
}

func TestOrderLimits(t *testing.T) {
	f := newFloor(t)
	many := make([]map[string]any, 51)
	for i := range many {
		many[i] = f.line()
	}
	fifty := f.line()
	fifty["quantity"] = 51
	long := f.line()
	long["note"] = strings.Repeat("a", 201)
	// The limit is per dish, over all its lines (D-182).
	thirty := f.line()
	thirty["quantity"] = 30
	for what, lines := range map[string][]map[string]any{"51 lines": many, "51 pieces": {fifty},
		"one dish on two lines": {thirty, thirty}, "201 characters": {long}} {
		expect(t, what, f.place(newKey(), lines...), http.StatusUnprocessableEntity, "validation")
	}
	// Fifty lines with a long request each still fit in one order.
	full := make([]map[string]any, 50)
	for i := range full {
		full[i] = f.line()
		full[i]["note"] = strings.Repeat("ಅ", 200)
		full[i]["request_codes"] = []string{"less_spicy", "no_onion"}
	}
	a := newKey()
	expect(t, "a full order", f.place(a, full...), http.StatusOK, "")
	f.connect(a)
	for i := range 9 {
		expect(t, "order "+itoa(i+2), f.place(a), http.StatusOK, "")
	}
	expect(t, "the eleventh in 5 minutes", f.place(a), http.StatusTooManyRequests, "too_many_orders")
	f.advance(5*time.Minute + time.Second)
	expect(t, "later", f.place(a), http.StatusOK, "")
	if f.count(`SELECT count(*) FROM order_line_requests`) != 100 {
		t.Fatal("cooking requests are not kept")
	}
}

func TestOrderAfterCloseRefused(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	// The old phone is a new one now: it waits for a PIN again.
	expect(t, "after close", f.place(a), http.StatusOK, "")
	if f.state(a) != "waiting_for_pin" || f.lines(a) != "waiting_for_table" {
		t.Fatalf("%v", f.me(a))
	}
}

func TestOrderingOffFinishesOpenTables(t *testing.T) {
	f := newFloor(t)
	table5, code5 := f.env.table(restA, "Table 5")
	a := f.phone()
	f.connect(a)
	waiting := newKey()
	expect(t, "waiting at table 5", f.diner("alpha", waiting, http.MethodPost, "/api/public/orders", f.orderBody(uuid.New(), code5)), http.StatusOK, "")
	owner := f.owner
	f.exec(`UPDATE restaurants SET tax_display = 'inclusive' WHERE id = $1`, restA)
	expect(t, "switch off", f.send(owner, http.MethodPut, appPath(restA, "/ordering-settings"), setOrdering(false, "staff_first", true, "staff_first")), http.StatusOK, "")

	if f.state(waiting) != "turned_away" || !strings.Contains(f.lineStates(), "cancelled:ordering_off") {
		t.Fatal(f.state(waiting), f.lineStates())
	}
	expect(t, "a phone's order", f.place(a), http.StatusConflict, "ordering_off")
	expect(t, "a new phone", f.place(newKey()), http.StatusConflict, "ordering_off")
	expect(t, "staff, an open table", f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("table", f.atTable())), http.StatusCreated, "")
	expect(t, "staff, a new table", f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("table", map[string]any{"table_id": table5})),
		http.StatusConflict, "ordering_off")
}

func TestStaffOrderPermission(t *testing.T) {
	f := newFloor(t)
	f.staffSwitch(f.owner, restA, false)
	expect(t, "switched off", f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("counter", map[string]any{"customer_name": "Asha"})),
		http.StatusForbidden, "forbidden_capability")
	// Serving guests is the restaurant's: the team's dashboard has no such route.
	for _, role := range []string{"photographer", "support"} {
		expect(t, role, f.send(f.internalUser(role), http.MethodPost, ordersPath(), f.hand("counter", map[string]any{"customer_name": "Asha"})),
			http.StatusNotFound, "not_found")
	}
}

func TestDinerWithoutAPhoneKey(t *testing.T) {
	f := newFloor(t)
	expect(t, "order", f.place(""), http.StatusUnprocessableEntity, "validation")
	expect(t, "order", f.place("not-a-key"), http.StatusUnprocessableEntity, "validation")
	expect(t, "me", f.diner("alpha", "", http.MethodGet, "/api/public/table-phones/me", nil), http.StatusNotFound, "not_found")
	expect(t, "me", f.diner("alpha", newKey(), http.MethodGet, "/api/public/table-phones/me", nil), http.StatusNotFound, "not_found")
}

// A send repeated with another table's code tells nothing of that table.
func TestRepeatAtAnotherTableRefused(t *testing.T) {
	f := newFloor(t)
	_, code5 := f.env.table(restA, "Table 5")
	a := f.phone()
	f.connect(a)
	id := uuid.New()
	expect(t, "order", f.diner("alpha", a, http.MethodPost, "/api/public/orders", f.orderBody(id, f.code)), http.StatusOK, "")
	expect(t, "at table 5", f.diner("alpha", a, http.MethodPost, "/api/public/orders", f.orderBody(id, code5)),
		http.StatusConflict, "order_id_used")
}
