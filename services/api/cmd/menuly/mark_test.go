package main

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestMarkBeingMade(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	var line, order uuid.UUID
	restaurant := func(slug, kind string) uuid.UUID {
		t.Helper()
		rid, category, item := uuid.New(), uuid.New(), uuid.New()
		order, line = uuid.New(), uuid.New()
		e.exec(`INSERT INTO restaurants (id, slug, display_name, kind) VALUES ($1, $2, 'Test', $3)`, rid, slug, kind)
		e.exec(`INSERT INTO order_feed (restaurant_id) VALUES ($1)`, rid)
		menu := uuid.New()
		e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid)
		e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Tiffin', 1)`, category, rid, menu)
		e.exec(`WITH item AS (
				INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'listed') RETURNING id, restaurant_id)
			INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, sort_order, amount_paise)
			SELECT gen_random_uuid(), restaurant_id, id, 1, 4000 FROM item`, item, rid, category)
		e.exec(`INSERT INTO orders (id, restaurant_id, source, placed_at) VALUES ($1, $2, 'counter', now())`, order, rid)
		e.exec(`INSERT INTO order_lines (id, restaurant_id, order_id, position, item_id, item_name_en, names, unit_paise, quantity, state)
			VALUES ($1, $2, $3, 1, $4, 'Idli', '{}', 4000, 1, 'in_kitchen')`, line, rid, order, item)
		return rid
	}
	state := func(id uuid.UUID) string {
		var s string
		if err := e.d.Admin.QueryRow(ctx, `SELECT state FROM order_lines WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	restaurant("real", "pilot")
	if _, err := e.run("mark-being-made", "--line", line.String()); err == nil || state(line) != "in_kitchen" {
		t.Fatalf("a real restaurant: %v, %s", err, state(line))
	}
	restaurant("trial", "test")
	if _, err := e.run("mark-being-made", "--line", line.String()); err != nil {
		t.Fatal(err)
	}
	if state(line) != "being_made" || e.count(`SELECT count(*) FROM orders WHERE id = $1 AND change_no = 1`, order) != 1 {
		t.Fatalf("%s, or the screens do not hear of it", state(line))
	}
	for _, args := range [][]string{{"mark-being-made"}, {"mark-being-made", "--line", "x"}} {
		if _, err := e.run(args...); !isUsage(err) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := e.run("mark-being-made", "--line", line.String()); err == nil {
		t.Error("twice")
	}
}
