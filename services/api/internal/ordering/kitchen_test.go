package ordering_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// kitchenAt is when the order went to the kitchen, nil while it has not.
func (f *floor) kitchenAt(order string) *time.Time {
	f.t.Helper()
	var at *time.Time
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT kitchen_at FROM orders WHERE id = $1`, order).Scan(&at); err != nil {
		f.t.Fatal(err)
	}
	return at
}

// sentNow asserts that the order went to the kitchen at the API's time now.
func (f *floor) sentNow(how, order string) time.Time {
	f.t.Helper()
	at := f.kitchenAt(order)
	if at == nil {
		f.t.Fatalf("%s: no kitchen_at", how)
		return time.Time{}
	}
	if off := f.now().Sub(*at); off < 0 || off > 5*time.Second {
		f.t.Fatalf("%s: kitchen_at is %s from now", how, off)
	}
	return *at
}

func (f *floor) waits(how, order string) {
	f.t.Helper()
	if at := f.kitchenAt(order); at != nil {
		f.t.Fatalf("%s: a waiting order has kitchen_at %s", how, at)
	}
}

func TestKitchenAt(t *testing.T) {
	t.Run("by hand", func(t *testing.T) {
		f := newFloor(t)
		order, _ := f.counterOrder()
		f.sentNow("by hand", order)
	})
	t.Run("by PIN on staff_first", func(t *testing.T) {
		f := newFloor(t)
		a := f.phone()
		order := f.lastOrder()
		f.waits("before the PIN", order)
		f.advance(time.Minute)
		f.connect(a)
		f.sentNow("by PIN", order)

		f.advance(time.Minute)
		expect(t, "a later order", f.place(a), http.StatusOK, "")
		later := f.lastOrder()
		f.waits("waiting for staff", later)
		f.advance(time.Minute)
		expect(t, "confirm", f.confirm(later), http.StatusNoContent, "")
		f.sentNow("by Confirm", later)
	})
	t.Run("by Yes on kitchen", func(t *testing.T) {
		f := newFloor(t)
		f.route("kitchen")
		a := f.phone()
		f.connect(a)
		b := f.phone()
		order := f.lastOrder()
		f.waits("before the Yes", order)
		f.advance(time.Minute)
		expect(t, "yes", f.answer(a, f.question(a), true), http.StatusNoContent, "")
		f.sentNow("by Yes", order)

		f.advance(time.Minute)
		expect(t, "a connected phone's order", f.place(b), http.StatusOK, "")
		f.sentNow("by a connected phone", f.lastOrder())
	})
	t.Run("a later change keeps it", func(t *testing.T) {
		f := newFloor(t)
		order, line := f.counterOrder(map[string]any{
			"item_id": f.dish.item, "price_entry_id": f.dish.entry, "quantity": 2, "takeaway": false})
		first := f.sentNow("by hand", order)
		f.advance(time.Minute)
		expect(t, "split", f.split(order, line, 2, 1), http.StatusNoContent, "")
		if at := f.kitchenAt(order); at == nil || !at.Equal(first) {
			t.Fatalf("after the split: %v, was %v", at, first)
		}
	})
}
