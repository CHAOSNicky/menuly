package ordering_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var indiaTime = time.FixedZone("IST", 5*3600+30*60)

func kitchenPath(rest uuid.UUID) string { return appPath(rest, "/kitchen/live") }

// kitchenRaw is the kitchen screen's answer as it is sent.
func (f *floor) kitchenRaw(since int64) string {
	f.t.Helper()
	rec := f.send(f.waiter, http.MethodGet, kitchenPath(restA)+"?since="+strconv.FormatInt(since, 10), nil)
	expect(f.t, "kitchen", rec, http.StatusOK, "")
	return rec.Body.String()
}

func (f *floor) kitchen(since int64) map[string]any {
	f.t.Helper()
	rec := f.send(f.waiter, http.MethodGet, kitchenPath(restA)+"?since="+strconv.FormatInt(since, 10), nil)
	expect(f.t, "kitchen", rec, http.StatusOK, "")
	return decode(f.t, rec)
}

// onScreen is the orders on the kitchen screen, asked from the start.
func (f *floor) onScreen() []map[string]any {
	f.t.Helper()
	return list(f.kitchen(0), "orders")
}

// orderIn finds an order of an answer.
func orderIn(answer map[string]any, id string) map[string]any {
	for _, o := range list(answer, "orders") {
		if o["id"] == id {
			return o
		}
	}
	return nil
}

// tableOrder is an order staff take for the floor's table.
func (f *floor) tableOrder(lines ...map[string]any) (string, []string) {
	f.t.Helper()
	rec := f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("table", f.atTable(), lines...))
	expect(f.t, "table order", rec, http.StatusCreated, "")
	id := str(f.t, decode(f.t, rec), "order_id")
	return id, f.lineIDs(id)
}

func (f *floor) lineOf(d seededDish, quantity int) map[string]any {
	return map[string]any{"item_id": d.item, "price_entry_id": d.entry, "quantity": quantity, "takeaway": false}
}

// unseen cancels a dish in the kitchen, which stays on its screen until Seen.
func (f *floor) unseen(order, line string) {
	f.t.Helper()
	expect(f.t, "cancel", f.cancel(f.owner, order, line, "sold_out", ""), http.StatusNoContent, "")
}

// testRestaurant lets a table with dishes be closed.
func (f *floor) testRestaurant() {
	f.exec(`UPDATE restaurants SET kind = 'test' WHERE id = $1`, restA)
}

func (f *floor) closeTable() {
	f.t.Helper()
	expect(f.t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
}

func TestWaitingOrderNeverInTheKitchen(t *testing.T) {
	// absent asserts that neither a fresh screen nor one that catches up from
	// before holds any of the words.
	absent := func(t *testing.T, f *floor, before int64, words ...string) {
		t.Helper()
		for _, since := range []int64{0, before} {
			body := f.kitchenRaw(since)
			for _, w := range words {
				if strings.Contains(body, w) {
					t.Errorf("since %d holds %q: %s", since, w, body)
				}
			}
		}
	}
	t.Run("a phone waiting for its PIN", func(t *testing.T) {
		f := newFloor(t)
		before := changeNo(f.kitchen(0))
		f.phone()
		absent(t, f, before, "Idli", "Table 4")
	})
	// The first phone is in and its order served, so nothing of the table is left
	// on the screen.
	served := func(t *testing.T) (*floor, string) {
		f := newFloor(t)
		a := f.phone()
		f.connect(a)
		expect(t, "served", f.served(f.lastOrder(), true), http.StatusNoContent, "")
		return f, a
	}
	t.Run("a phone asking the main phone", func(t *testing.T) {
		f, _ := served(t)
		before := changeNo(f.kitchen(0))
		f.phone()
		absent(t, f, before, "Idli", "Table 4")
	})
	t.Run("an order waiting for staff", func(t *testing.T) {
		f, a := served(t)
		before := changeNo(f.kitchen(0))
		expect(t, "a later order", f.place(a), http.StatusOK, "")
		absent(t, f, before, "Idli", "Table 4")
	})
}

func TestKitchenShows(t *testing.T) {
	f := newFloor(t)
	f.exec(`UPDATE vocab_labels SET reviewed_at = now() WHERE kind = 'cooking_request' AND code = 'less_spicy'`)
	dosa := f.env.dish(restA, dishSpec{name: "Masala Dosa", labelCustom: "Half"})
	line := f.lineOf(dosa, 2)
	line["request_codes"], line["note"] = []string{"less_spicy"}, "no coriander"
	atTable, _ := f.tableOrder(line)
	counter, _ := f.counterOrder()
	rec := f.send(f.waiter, http.MethodPost, ordersPath(), f.hand("takeaway", map[string]any{"customer_name": "Ravi"}))
	expect(t, "phone call", rec, http.StatusCreated, "")
	call := str(t, decode(t, rec), "order_id")

	got := f.kitchen(0)
	if got["locale"] != "en" || len(list(got, "orders")) != 3 {
		t.Fatalf("%v", got)
	}
	table := orderIn(got, atTable)
	if table["source"] != "table" || table["table_label"] != "Table 4" || table["closed"] != false || table["kitchen_at"] == nil {
		t.Fatalf("table order %v", table)
	}
	if o := orderIn(got, counter); o["source"] != "counter" || o["customer_name"] != "Asha" {
		t.Fatalf("counter order %v", o)
	}
	if o := orderIn(got, call); o["source"] != "takeaway" || o["customer_name"] != "Ravi" {
		t.Fatalf("phone-call order %v", o)
	}
	dish := list(table, "lines")[0]
	name := dish["names"].(map[string]any)["en"].(map[string]any)
	if name["name"] != "Masala Dosa" || name["label"] != "Half" {
		t.Fatalf("names %v", dish["names"])
	}
	if dish["quantity"] != float64(2) || dish["takeaway"] != false || dish["pack_changed"] != false ||
		dish["state"] != "in_kitchen" || dish["note"] != "no coriander" {
		t.Fatalf("dish %v", dish)
	}
	words := list(dish, "requests")[0]["names"].(map[string]any)
	for _, locale := range []string{"en", "kn", "hi", "ta"} {
		if words[locale] == nil || words[locale] == "" {
			t.Errorf("no %s words: %v", locale, words)
		}
	}
	body := f.kitchenRaw(0)
	for _, key := range []string{`"unit_paise"`, `"phone_id"`, `"pin"`} {
		if strings.Contains(body, key) {
			t.Errorf("the answer holds %s", key)
		}
	}
}

func TestKitchenOldestFirst(t *testing.T) {
	f := newFloor(t)
	a := f.phone() // sent first, waits for its PIN
	first := f.lastOrder()
	f.advance(time.Minute)
	second, _ := f.counterOrder()
	f.advance(time.Minute)
	f.connect(a) // and reaches the kitchen last
	got := f.onScreen()
	if len(got) != 2 || got[0]["id"] != second || got[1]["id"] != first {
		t.Fatalf("%v", got)
	}
}

func TestKitchenDropsServedAndClosed(t *testing.T) {
	f := newFloor(t)
	f.testRestaurant()
	order, _ := f.tableOrder()
	seen := changeNo(f.kitchen(0))
	expect(t, "served", f.served(order, true), http.StatusNoContent, "")
	got := f.kitchen(seen)
	if o := orderIn(got, order); o == nil || o["closed"] != true || len(o) != 2 {
		t.Fatalf("served: %v", got)
	}
	if len(f.onScreen()) != 0 {
		t.Fatalf("served order still there: %v", f.onScreen())
	}
	seen = changeNo(got)
	expect(t, "undo", f.served(order, false), http.StatusNoContent, "")
	got = f.kitchen(seen)
	if o := orderIn(got, order); o == nil || o["closed"] != false || len(list(o, "lines")) != 1 {
		t.Fatalf("served undone: %v", got)
	}
	seen = changeNo(got)
	f.closeTable()
	if o := orderIn(f.kitchen(seen), order); o == nil || o["closed"] != true {
		t.Fatalf("closed: %v", o)
	}
	if len(f.onScreen()) != 0 {
		t.Fatal("an order of a closed table is still there")
	}
}

func TestReadyLeavesAfter30Minutes(t *testing.T) {
	f := newFloor(t)
	_, line := f.counterOrder()
	f.exec(`UPDATE order_lines SET state = 'ready', ready_at = $2 WHERE id = $1`, line, f.now())
	f.advance(29 * time.Minute)
	if got := f.onScreen(); len(got) != 1 || list(got[0], "lines")[0]["state"] != "ready" {
		t.Fatalf("after 29 minutes: %v", got)
	}
	f.advance(2 * time.Minute)
	if got := f.onScreen(); len(got) != 0 {
		t.Fatalf("after 31 minutes: %v", got)
	}
}

func TestCancelledDishOutlivesTheTable(t *testing.T) {
	// only asserts that the order shows its cancelled dish and nothing else.
	only := func(t *testing.T, f *floor, order, line string) {
		t.Helper()
		got := f.onScreen()
		if len(got) != 1 || got[0]["id"] != order {
			t.Fatalf("%v", got)
		}
		lines := list(got[0], "lines")
		if len(lines) != 1 || lines[0]["id"] != line || lines[0]["state"] != "cancelled" {
			t.Fatalf("%v", lines)
		}
	}
	t.Run("the table is closed", func(t *testing.T) {
		f := newFloor(t)
		f.testRestaurant()
		vada := f.env.dish(restA, dishSpec{name: "Vada"})
		order, lines := f.tableOrder(f.line(), f.lineOf(vada, 1))
		f.unseen(order, lines[0])
		if got := list(f.onScreen()[0], "lines"); len(got) != 2 {
			t.Fatalf("at an open table: %v", got)
		}
		f.closeTable()
		only(t, f, order, lines[0])
		f.advance(25 * time.Hour)
		if got := f.onScreen(); len(got) != 0 {
			t.Fatalf("a day later: %v", got)
		}
	})
	t.Run("the order is served", func(t *testing.T) {
		f := newFloor(t)
		vada := f.env.dish(restA, dishSpec{name: "Vada"})
		order, lines := f.tableOrder(f.line(), f.lineOf(vada, 1))
		f.unseen(order, lines[0])
		expect(t, "served", f.served(order, true), http.StatusNoContent, "")
		only(t, f, order, lines[0])
	})
	t.Run("a cancelled dish that was seen leaves", func(t *testing.T) {
		f := newFloor(t)
		order, line := f.counterOrder()
		expect(t, "cancel", f.cancel(f.owner, order, line, "sold_out", ""), http.StatusNoContent, "")
		expect(t, "seen", f.seenCancel(f.waiter, order, line), http.StatusNoContent, "")
		if got := f.onScreen(); len(got) != 0 {
			t.Fatalf("%v", got)
		}
	})
}

func TestKitchenCatchesUp(t *testing.T) {
	f := newFloor(t)
	seen := changeNo(f.kitchen(0))
	order, line := f.counterOrder()
	got := f.kitchen(seen)
	if orderIn(got, order) == nil {
		t.Fatalf("%v", got)
	}
	seen = changeNo(got)
	if got := f.kitchen(seen); len(list(got, "orders")) != 0 || changeNo(got) != seen {
		t.Fatalf("nothing changed: %v", got)
	}
	expect(t, "cancel", f.cancel(f.owner, order, line, "sold_out", ""), http.StatusNoContent, "")
	got = f.kitchen(seen)
	if o := orderIn(got, order); o == nil || list(o, "lines")[0]["state"] != "cancelled" {
		t.Fatalf("after the cancel: %v", o)
	}
	expect(t, "seen", f.seenCancel(f.waiter, order, line), http.StatusNoContent, "")
	if o := orderIn(f.kitchen(changeNo(got)), order); o == nil || o["closed"] != true {
		t.Fatalf("after Seen: %v", o)
	}
	other, _ := f.counterOrder()
	if got := f.kitchen(seen + 1000); orderIn(got, other) == nil || len(list(got, "orders")) != 1 {
		t.Fatalf("a number above the counter: %v", got)
	}
}

func TestKitchenLocaleInEveryAnswer(t *testing.T) {
	f := newFloor(t)
	f.counterOrder()
	seen := changeNo(f.kitchen(0))
	if got := f.kitchen(seen); got["locale"] != "en" {
		t.Fatalf("%v", got)
	}
	expect(t, "save", f.send(f.owner, http.MethodPut, appPath(restA, "/ordering-settings/kitchen-locale"),
		setLocale("kn", "en")), http.StatusOK, "")
	if got := f.kitchen(seen); got["locale"] != "kn" {
		t.Fatalf("after the change: %v", got)
	}
}

func TestKitchenRefused(t *testing.T) {
	f := newFloor(t)
	f.counterOrder()
	switchOrders := func(on bool) {
		expect(t, "switch", f.send(f.owner, http.MethodPut, appPath(restA, "/role-switches/staff.orders"),
			map[string]any{"is_on": on, "from": !on}), http.StatusOK, "")
	}
	switchOrders(false)
	expect(t, "staff with the switch off", f.send(f.waiter, http.MethodGet, kitchenPath(restA), nil),
		http.StatusForbidden, "forbidden_capability")
	f.exec(`UPDATE restaurant_memberships SET counter_access = true, counter_access_by = user_id, counter_access_at = now()
		WHERE user_id = $1`, f.waiter.user)
	expect(t, "with Counter access", f.send(f.waiter, http.MethodGet, kitchenPath(restA), nil), http.StatusOK, "")
	expect(t, "another restaurant", f.send(f.restaurantUser(restB, "owner"), http.MethodGet, kitchenPath(restA), nil),
		http.StatusNotFound, "not_found")
	for _, role := range []string{"photographer", "support", "menuly_admin"} {
		team := f.internalUser(role)
		expect(t, role, f.send(team, http.MethodGet, kitchenPath(restA), nil), http.StatusNotFound, "not_found")
		rec := f.send(team, http.MethodGet, adminPath(restA, "/ordering-settings"), nil)
		if rec.Code == http.StatusOK && role != "menuly_admin" {
			t.Errorf("%s reads the settings", role)
		}
	}
}

// at moves the API's clock to the next day's hour and minute in India, and
// days after that.
func (f *floor) at(days, hour, minute int) {
	now := time.Now().In(indiaTime)
	target := time.Date(now.Year(), now.Month(), now.Day()+1+days, hour, minute, 0, 0, indiaTime)
	f.skew.Store(int64(time.Until(target)))
}

func TestKitchenSilent(t *testing.T) {
	silent := func(f *floor) any { return f.live(f.waiter, 0)["kitchen_silent_since"] }
	// asked is a floor with an order in the kitchen and a screen that asked now.
	asked := func(t *testing.T) (*floor, string, string) {
		f := newFloor(t)
		order, line := f.counterOrder()
		f.kitchen(0)
		return f, order, line
	}
	t.Run("never used", func(t *testing.T) {
		f := newFloor(t)
		f.counterOrder()
		f.advance(10 * time.Minute)
		if got := silent(f); got != nil {
			t.Fatalf("%v", got)
		}
	})
	t.Run("after a minute", func(t *testing.T) {
		f, _, _ := asked(t)
		seen := changeNo(f.live(f.waiter, 0))
		f.advance(59 * time.Second)
		if got := silent(f); got != nil {
			t.Fatalf("after 59 s: %v", got)
		}
		f.advance(2 * time.Second)
		var at time.Time
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT seen_at FROM kitchen_screens`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		for _, since := range []int64{0, seen} {
			got, ok := f.live(f.waiter, since)["kitchen_silent_since"].(string)
			if !ok {
				t.Fatalf("since %d: no warning", since)
			}
			if told, err := time.Parse(time.RFC3339Nano, got); err != nil || !told.Equal(at) {
				t.Fatalf("since %d: %s, seen at %s", since, got, at)
			}
		}
	})
	for name, done := range map[string]func(t *testing.T, f *floor, order, line string){
		"all ready": func(_ *testing.T, f *floor, _, line string) {
			f.exec(`UPDATE order_lines SET state = 'ready', ready_at = now() WHERE id = $1`, line)
		},
		"served": func(t *testing.T, f *floor, order, _ string) {
			expect(t, "served", f.served(order, true), http.StatusNoContent, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, order, line := asked(t)
			done(t, f, order, line)
			f.advance(2 * time.Minute)
			if got := silent(f); got != nil {
				t.Fatalf("%v", got)
			}
		})
	}
	t.Run("table closed", func(t *testing.T) {
		f := newFloor(t)
		f.testRestaurant()
		f.tableOrder()
		f.kitchen(0)
		f.advance(2 * time.Minute)
		if silent(f) == nil {
			t.Fatal("no warning before the close")
		}
		f.closeTable()
		if got := silent(f); got != nil {
			t.Fatalf("%v", got)
		}
	})
	t.Run("a dish older than two hours", func(t *testing.T) {
		f, order, _ := asked(t)
		f.exec(`UPDATE kitchen_screens SET seen_at = $1`, f.now().Add(-5*time.Minute))
		f.exec(`UPDATE orders SET kitchen_at = $2 WHERE id = $1`, order, f.now().Add(-119*time.Minute))
		if silent(f) == nil {
			t.Fatal("no warning for a dish of 1 hour 59 minutes")
		}
		f.exec(`UPDATE orders SET kitchen_at = $2 WHERE id = $1`, order, f.now().Add(-121*time.Minute))
		if got := silent(f); got != nil {
			t.Fatalf("%v", got)
		}
	})
	t.Run("switched off in the evening", func(t *testing.T) {
		f := newFloor(t)
		f.at(0, 23, 0)
		f.kitchen(0)
		f.at(1, 10, 0)
		f.counterOrder()
		f.advance(2 * time.Minute)
		if got := silent(f); got != nil {
			t.Fatalf("%v", got)
		}
	})
	t.Run("service past midnight", func(t *testing.T) {
		f := newFloor(t)
		f.at(0, 23, 50)
		f.counterOrder()
		f.kitchen(0)
		f.at(1, 0, 10)
		if silent(f) == nil {
			t.Fatal("no warning 20 minutes after the screen stopped")
		}
	})
}

func TestKitchenSeenWrittenAtMostEvery15s(t *testing.T) {
	f := newFloor(t)
	seenAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT seen_at FROM kitchen_screens`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	f.kitchen(0)
	first := seenAt()
	f.advance(10 * time.Second)
	f.kitchen(0)
	if got := seenAt(); !got.Equal(first) {
		t.Fatalf("written again after 10 s: %s then %s", first, got)
	}
	f.advance(10 * time.Second)
	f.kitchen(0)
	if got := seenAt(); !got.After(first) {
		t.Fatalf("not written after 20 s: %s", got)
	}
}
