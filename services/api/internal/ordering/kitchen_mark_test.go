package ordering_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// seenDish is a dish as the cook saw it.
func seenDish(id string, quantity int, takeaway bool) map[string]any {
	return map[string]any{"id": id, "quantity": quantity, "takeaway": takeaway}
}

func (f *floor) markAs(c *client, order, from, to string, dishes ...map[string]any) *httptest.ResponseRecorder {
	f.t.Helper()
	if dishes == nil {
		dishes = []map[string]any{}
	}
	return f.send(c, http.MethodPost, appPath(restA, "/kitchen/orders/"+order+"/mark"),
		map[string]any{"from": from, "to": to, "dishes": dishes})
}

// mark moves dishes of one portion, eaten in.
func (f *floor) mark(order, from, to string, lines ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	var dishes []map[string]any
	for _, l := range lines {
		dishes = append(dishes, seenDish(l, 1, false))
	}
	return f.markAs(f.waiter, order, from, to, dishes...)
}

func (f *floor) seenCancel(c *client, order string, lines ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(c, http.MethodPost, appPath(restA, "/kitchen/orders/"+order+"/seen"), map[string]any{"dishes": lines})
}

// dishIs is a line's state and its two kitchen marks.
func (f *floor) dishIs(line string) (state string, packChanged, unseen bool) {
	f.t.Helper()
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, pack_changed, cancel_unseen FROM order_lines WHERE id = $1`, line).
		Scan(&state, &packChanged, &unseen); err != nil {
		f.t.Fatal(err)
	}
	return state, packChanged, unseen
}

func (f *floor) stateOf(line string) string {
	f.t.Helper()
	state, _, _ := f.dishIs(line)
	return state
}

func TestMarkSteps(t *testing.T) {
	f := newFloor(t)
	order, line := f.counterOrder()
	states := []string{"in_kitchen", "being_made", "ready"}
	allowed := map[string]bool{"in_kitchen>being_made": true, "being_made>ready": true,
		"being_made>in_kitchen": true, "ready>being_made": true}
	for _, from := range states {
		for _, to := range states {
			f.exec(`UPDATE order_lines SET state = $2, ready_at = NULL WHERE id = $1`, line, from)
			rec := f.mark(order, from, to, line)
			if !allowed[from+">"+to] {
				expect(t, from+" to "+to, rec, http.StatusUnprocessableEntity, "validation")
				continue
			}
			expect(t, from+" to "+to, rec, http.StatusNoContent, "")
			ready := f.count(`SELECT count(*) FROM order_lines WHERE id = $1 AND ready_at IS NOT NULL`, line) == 1
			if got := f.stateOf(line); got != to || ready != (to == "ready") {
				t.Errorf("%s to %s: state %s, ready_at %v", from, to, got, ready)
			}
		}
	}
	expect(t, "no dishes", f.markAs(f.waiter, order, "in_kitchen", "being_made"), http.StatusUnprocessableEntity, "validation")
}

func TestBeingMadeEndsTheRightToCancel(t *testing.T) {
	f := newFloor(t) // the cancel setting is until_cooking
	manager := f.restaurantUser(restA, "manager")
	counter := f.restaurantUser(restA, "staff")
	f.exec(`UPDATE restaurant_memberships SET counter_access = true, counter_access_by = user_id, counter_access_at = now()
		WHERE user_id = $1`, counter.user)
	canCancel := func() any {
		return list(list(f.live(f.waiter, 0), "orders")[0], "lines")[0]["can_cancel"]
	}
	order, line := f.counterOrder()
	start := func() {
		t.Helper()
		expect(t, "start", f.mark(order, "in_kitchen", "being_made", line), http.StatusNoContent, "")
	}
	start()
	if canCancel() != false {
		t.Fatal("Staff may still cancel a dish being made")
	}
	expect(t, "staff", f.cancel(f.waiter, order, line, "sold_out", ""), http.StatusForbidden, "cancel_not_allowed")
	expect(t, "undo", f.mark(order, "being_made", "in_kitchen", line), http.StatusNoContent, "")
	if canCancel() != true {
		t.Fatal("after the undo Staff may cancel again")
	}
	expect(t, "staff after the undo", f.cancel(f.waiter, order, line, "sold_out", ""), http.StatusNoContent, "")
	for name, c := range map[string]*client{"manager": manager, "counter access": counter} {
		order, line = f.counterOrder()
		start()
		expect(t, name, f.cancel(c, order, line, "sold_out", ""), http.StatusNoContent, "")
	}
}

func TestStartRefusesWhatTheCookDidNotSee(t *testing.T) {
	f := newFloor(t)
	line := f.line()
	line["quantity"] = 3
	order, first := f.counterOrder(line, f.line())
	second := f.lineIDs(order)[1]
	expect(t, "pack one", f.split(order, first, 3, 1), http.StatusNoContent, "")
	rec := f.markAs(f.waiter, order, "in_kitchen", "being_made", seenDish(second, 1, false), seenDish(first, 3, false))
	expect(t, "start", rec, http.StatusConflict, "version_conflict")
	for _, id := range f.lineIDs(order) {
		if got := f.stateOf(id); got != "in_kitchen" {
			t.Errorf("a dish was started unseen: %s", got)
		}
	}
	expect(t, "the takeaway mark differs", f.markAs(f.waiter, order, "in_kitchen", "being_made", seenDish(first, 2, true)),
		http.StatusConflict, "version_conflict")
	expect(t, "the state differs", f.mark(order, "being_made", "ready", second), http.StatusConflict, "version_conflict")
}

func TestStartRacesCancel(t *testing.T) {
	f := newFloor(t)
	for range 20 {
		order, line := f.counterOrder()
		var start, cancel *httptest.ResponseRecorder
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			start = f.mark(order, "in_kitchen", "being_made", line)
		}()
		go func() {
			defer wg.Done()
			cancel = f.cancel(f.waiter, order, line, "sold_out", "")
		}()
		wg.Wait()
		switch state := f.stateOf(line); {
		case state == "being_made" && start.Code == http.StatusNoContent && cancel.Code == http.StatusForbidden:
		case state == "cancelled" && cancel.Code == http.StatusNoContent && code(start) == "already_cancelled":
		default:
			t.Fatalf("state %s, start %d %s, cancel %d %s", state, start.Code, code(start), cancel.Code, code(cancel))
		}
	}
}

func TestMarkTwiceIsQuiet(t *testing.T) {
	f := newFloor(t)
	order, line := f.counterOrder()
	expect(t, "start", f.mark(order, "in_kitchen", "being_made", line), http.StatusNoContent, "")
	seen := changeNo(f.kitchen(0))
	expect(t, "start again", f.mark(order, "in_kitchen", "being_made", line), http.StatusNoContent, "")
	if n := len(f.events("order.kitchen_marked", restA)); n != 1 {
		t.Fatalf("%d events", n)
	}
	if got := changeNo(f.kitchen(0)); got != seen {
		t.Fatalf("the change number moved: %d then %d", seen, got)
	}
}

func TestMarkWaitingDishRefused(t *testing.T) {
	f := newFloor(t)
	order, line := f.counterOrder()
	for _, state := range []string{"waiting_for_table", "waiting_for_staff", "confirmed"} {
		f.exec(`UPDATE order_lines SET state = $2 WHERE id = $1`, line, state)
		expect(t, state, f.mark(order, "in_kitchen", "being_made", line), http.StatusConflict, "not_in_kitchen")
	}
}

func TestMarkServedOrClosed(t *testing.T) {
	f := newFloor(t)
	f.testRestaurant()
	order, lines := f.tableOrder()
	expect(t, "cancel", f.cancel(f.owner, order, lines[0], "sold_out", ""), http.StatusNoContent, "")
	served, two := f.tableOrder(f.line(), f.line())
	expect(t, "cancel", f.cancel(f.owner, served, two[0], "sold_out", ""), http.StatusNoContent, "")
	expect(t, "served", f.served(served, true), http.StatusNoContent, "")
	expect(t, "served order", f.mark(served, "in_kitchen", "being_made", two[1]), http.StatusConflict, "order_served")
	expect(t, "seen on a served order", f.seenCancel(f.waiter, served, two[0]), http.StatusNoContent, "")
	f.closeTable()
	expect(t, "closed table", f.mark(order, "in_kitchen", "being_made", lines[0]), http.StatusConflict, "table_closed")
	expect(t, "seen at a closed table", f.seenCancel(f.waiter, order, lines[0]), http.StatusNoContent, "")
	for _, id := range []string{lines[0], two[0]} {
		if _, _, unseen := f.dishIs(id); unseen {
			t.Error("still unseen")
		}
	}
}

func TestStartAllOfASplitFullOrder(t *testing.T) {
	f := newFloor(t)
	vada := f.env.dish(restA, dishSpec{name: "Vada"})
	var lines []map[string]any
	for i := range 50 { // at most 50 portions of one dish in an order
		if i%2 == 0 {
			lines = append(lines, f.line())
		} else {
			lines = append(lines, f.lineOf(vada, 1))
		}
	}
	lines[0]["quantity"] = 2
	order, first := f.counterOrder(lines...)
	expect(t, "split", f.split(order, first, 2, 1), http.StatusNoContent, "")
	ids := f.lineIDs(order)
	if len(ids) != 51 {
		t.Fatalf("%d lines", len(ids))
	}
	var dishes []map[string]any
	for i, id := range ids {
		dishes = append(dishes, seenDish(id, 1, i == 50))
	}
	expect(t, "start all", f.markAs(f.waiter, order, "in_kitchen", "being_made", dishes...), http.StatusNoContent, "")
	if n := f.count(`SELECT count(*) FROM order_lines WHERE order_id = $1 AND state = 'being_made'`, order); n != 51 {
		t.Fatalf("%d started", n)
	}
}

func TestTakeawayAfterOrderingShows(t *testing.T) {
	f := newFloor(t)
	three := f.line()
	three["quantity"] = 3
	order, first := f.counterOrder(three)
	expect(t, "two of three", f.split(order, first, 3, 2), http.StatusNoContent, "")
	ids := f.lineIDs(order)
	if len(ids) != 2 {
		t.Fatalf("%d lines", len(ids))
	}
	for _, id := range ids {
		if _, changed, _ := f.dishIs(id); !changed {
			t.Error("a part is not marked as changed")
		}
	}
	for _, l := range list(f.onScreen()[0], "lines") {
		if l["pack_changed"] != true {
			t.Errorf("not on the screen: %v", l)
		}
	}
	expect(t, "start", f.markAs(f.waiter, order, "in_kitchen", "being_made", seenDish(first, 1, false)),
		http.StatusNoContent, "")
	if _, changed, _ := f.dishIs(first); changed {
		t.Error("still changed after Start")
	}
	expect(t, "a dish being made", f.split(order, first, 1, 1), http.StatusConflict, "being_made")

	// On an order that still waits nothing is new to the kitchen.
	a := f.phone()
	waiting := f.lastOrder()
	line := f.lineIDs(waiting)[0]
	expect(t, "waiting", f.split(waiting, line, 1, 1), http.StatusNoContent, "")
	if _, changed, _ := f.dishIs(line); changed {
		t.Errorf("a waiting order is marked as changed (%s)", a[:4])
	}
}

func TestCancelledUntilSeen(t *testing.T) {
	f := newFloor(t)
	for _, state := range []string{"in_kitchen", "being_made", "ready"} {
		order, line := f.counterOrder()
		f.exec(`UPDATE order_lines SET state = $2, ready_at = CASE WHEN $2 = 'ready' THEN now() END WHERE id = $1`, line, state)
		expect(t, state, f.cancel(f.owner, order, line, "sold_out", ""), http.StatusNoContent, "")
		if o := orderIn(f.kitchen(0), order); o == nil || list(o, "lines")[0]["state"] != "cancelled" {
			t.Fatalf("%s: %v", state, o)
		}
		expect(t, "seen", f.seenCancel(f.waiter, order, line), http.StatusNoContent, "")
		seen := changeNo(f.kitchen(0))
		expect(t, "seen twice", f.seenCancel(f.waiter, order, line), http.StatusNoContent, "")
		if orderIn(f.kitchen(0), order) != nil || changeNo(f.kitchen(0)) != seen {
			t.Fatalf("%s: after Seen", state)
		}
	}
	a := f.phone() // waits for its PIN
	waiting := f.lastOrder()
	line := f.lineIDs(waiting)[0]
	expect(t, "cancel while waiting", f.cancel(f.owner, waiting, line, "sold_out", ""), http.StatusNoContent, "")
	if _, _, unseen := f.dishIs(line); unseen || orderIn(f.kitchen(0), waiting) != nil {
		t.Errorf("a dish cancelled while it waited shows (%s)", a[:4])
	}
}

func TestMarkEventNamesWho(t *testing.T) {
	f := newFloor(t)
	line := f.line()
	line["note"] = "no coriander"
	order, id := f.counterOrder(line)
	expect(t, "start", f.mark(order, "in_kitchen", "being_made", id), http.StatusNoContent, "")
	events := f.events("order.kitchen_marked", restA)
	if len(events) != 1 || events[0]["from"] != "in_kitchen" || events[0]["to"] != "being_made" {
		t.Fatalf("%v", events)
	}
	ids, _ := events[0]["line_ids"].([]any)
	if !slices.Equal(ids, []any{id}) || len(events[0]) != 3 {
		t.Fatalf("payload %v", events[0])
	}
	if n := f.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'order.kitchen_marked' AND actor_user_id = $1
		AND target_id = $2`, f.waiter.user, order); n != 1 {
		t.Fatal("the event does not name who")
	}
	if strings.Contains(f.logs.String(), "no coriander") || strings.Contains(f.logs.String(), "Asha") {
		t.Error("a note or a name is in the log")
	}
}

func TestMarkAnotherRestaurant404(t *testing.T) {
	f := newFloor(t)
	order, line := f.counterOrder()
	other, otherLine := f.counterOrder()
	bravo := f.restaurantUser(restB, "owner")
	base := appPath(restB, "/kitchen/orders/"+order)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"mark": f.send(bravo, http.MethodPost, base+"/mark",
			map[string]any{"from": "in_kitchen", "to": "being_made", "dishes": []any{seenDish(line, 1, false)}}),
		"seen":                 f.send(bravo, http.MethodPost, base+"/seen", map[string]any{"dishes": []string{line}}),
		"alpha's mark":         f.markAs(bravo, order, "in_kitchen", "being_made", seenDish(line, 1, false)),
		"alpha's seen":         f.seenCancel(bravo, order, line),
		"another order's dish": f.mark(order, "in_kitchen", "being_made", otherLine),
		"another order's seen": f.seenCancel(f.waiter, other, line),
	} {
		expect(t, name, rec, http.StatusNotFound, "not_found")
	}
	if got := f.stateOf(otherLine); got != "in_kitchen" {
		t.Fatalf("another order's dish: %s", got)
	}

	owner := f.owner
	expect(t, "switch", f.send(owner, http.MethodPut, appPath(restA, "/role-switches/staff.orders"),
		map[string]any{"is_on": false, "from": true}), http.StatusOK, "")
	expect(t, "staff with the switch off: mark", f.mark(order, "in_kitchen", "being_made", line),
		http.StatusForbidden, "forbidden_capability")
	expect(t, "staff with the switch off: seen", f.seenCancel(f.waiter, order, line),
		http.StatusForbidden, "forbidden_capability")
}
