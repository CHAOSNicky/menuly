package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

func TestSeedRefusedOutsideLocalAndTest(t *testing.T) {
	for _, env := range []string{config.EnvProduction, "", "staging"} {
		t.Run("env "+env, func(t *testing.T) {
			// The refusal comes before any connection: the URL points nowhere.
			cfg := config.Config{Env: env, DatabaseURL: "postgres://nobody@127.0.0.1:1/none?sslmode=disable"}
			var out bytes.Buffer
			err := seed(context.Background(), cfg, []string{"e2e"}, &out)
			if !errors.Is(err, errSeedRefused) {
				t.Fatalf("want errSeedRefused, got %v", err)
			}
			if out.Len() != 0 {
				t.Errorf("printed %q", out.String())
			}
		})
	}
}

func TestSeedUsage(t *testing.T) {
	cfg := config.Config{Env: config.EnvTest}
	for _, args := range [][]string{nil, {"other"}, {"e2e", "extra"}} {
		if err := seed(context.Background(), cfg, args, &bytes.Buffer{}); !isUsage(err) {
			t.Errorf("%v: want a usage error, got %v", args, err)
		}
	}
}

// seedState is every seeded row in a comparable form (password hashes carry a
// random salt, so they are compared by whether they verify).
const seedStateSQL = `SELECT coalesce(string_agg(x, E'\n' ORDER BY x), '') FROM (
  SELECT 'r|' || id || '|' || slug || '|' || kind || '|' || status || '|' || dashboard_access || '|' || version || '|' || coalesce(assigned_to::text, '') AS x FROM restaurants
  UNION ALL SELECT 'h|' || restaurant_id || '|' || slug || '|' || retired_at FROM restaurant_slug_history
  UNION ALL SELECT 'p|' || restaurant_id || '|' || city || '|' || version || '|' || updated_at FROM restaurant_profiles
  UNION ALL SELECT 'u|' || id || '|' || email || '|' || kind || '|' || status || '|' || (password_hash IS NOT NULL) || '|' || updated_at FROM users
  UNION ALL SELECT 'm|' || id || '|' || restaurant_id || '|' || user_id || '|' || role_id || '|' || is_owner || '|' || status || '|' || version FROM restaurant_memberships
  UNION ALL SELECT 'a|' || user_id || '|' || role_id FROM internal_role_assignments
  UNION ALL SELECT 'f|' || user_id FROM totp_factors
  UNION ALL SELECT 'l|' || event_name FROM audit_logs
  UNION ALL SELECT 'M|' || id || '|' || restaurant_id FROM menus
  UNION ALL SELECT 'C|' || id || '|' || name_en || '|' || sort_order || '|' || version FROM menu_categories
  UNION ALL SELECT 'I|' || id || '|' || category_id || '|' || sort_order || '|' || price_mode || '|' || version FROM menu_items
  UNION ALL SELECT 'E|' || id || '|' || item_id || '|' || coalesce(label_code, '') || '|' || amount_paise || '|' || sort_order FROM menu_item_price_entries
  UNION ALL SELECT 'D|' || id || '|' || item_id || '|' || revision_no || '|' || state || '|' || version || '|' || encode(content_sha256, 'hex') FROM menu_item_revisions
) s`

func TestSeedIdempotent(t *testing.T) {
	e := newAdminEnv(t)
	run := func() string {
		var out bytes.Buffer
		if err := seed(context.Background(), e.cfg, []string{"e2e"}, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	first := run()
	var state1 string
	if err := e.d.Admin.QueryRow(context.Background(), seedStateSQL).Scan(&state1); err != nil {
		t.Fatal(err)
	}
	second := run()
	var state2 string
	if err := e.d.Admin.QueryRow(context.Background(), seedStateSQL).Scan(&state2); err != nil {
		t.Fatal(err)
	}
	if state1 != state2 {
		t.Errorf("a second run changed the state:\n%s\n---\n%s", state1, state2)
	}
	if first != second {
		t.Errorf("output differs between runs:\n%s\n---\n%s", first, second)
	}
	for _, secret := range []string{seedPassword, "argon2id"} {
		if strings.Contains(first, secret) {
			t.Errorf("output contains %q", secret)
		}
	}

	if n := e.count(`SELECT count(*) FROM restaurants WHERE kind = 'test'`); n != 2 {
		t.Errorf("test restaurants = %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE status = 'active'`); n != 9 {
		t.Errorf("active users = %d, want 9", n)
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id WHERE r.key = 'platform_owner'`); n != 2 {
		t.Errorf("platform owners = %d, want 2 (D-50)", n)
	}
	if n := e.count(`SELECT count(*) FROM totp_factors`); n != 0 {
		t.Errorf("totp factors = %d, want 0", n)
	}
	for role, want := range map[string]int{"owner": 2, "manager": 1, "staff": 1} {
		if n := e.count(`SELECT count(*) FROM restaurant_memberships m JOIN roles r ON r.id = m.role_id WHERE r.key = $1 AND m.status = 'active'`, role); n != want {
			t.Errorf("%s memberships = %d, want %d", role, n, want)
		}
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE is_owner`); n != 2 {
		t.Errorf("owner memberships = %d, want 2", n)
	}

	if n := e.count(`SELECT count(*) FROM restaurant_slug_history h JOIN restaurants r ON r.id = h.restaurant_id WHERE h.slug = 'e2e-bistro-old' AND r.slug = 'e2e-bistro'`); n != 1 {
		t.Errorf("retired slug e2e-bistro-old of E2E Bistro = %d rows, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_slug_history`); n != 1 {
		t.Errorf("slug history rows = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurants r JOIN internal_role_assignments a ON a.user_id = r.assigned_to JOIN roles ro ON ro.id = a.role_id
		WHERE r.slug = 'e2e-cafe' AND ro.key = 'menuly_admin'`); n != 1 {
		t.Errorf("E2E Cafe assigned to the Menuly Admin = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurants WHERE assigned_to IS NOT NULL`); n != 1 {
		t.Errorf("restaurants with an assignee = %d, want 1 (E2E Bistro stays unassigned)", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_profiles p JOIN restaurants r ON r.id = p.restaurant_id WHERE r.slug IN ('e2e-cafe', 'e2e-bistro')`); n != 2 {
		t.Errorf("profiles of the seeded restaurants = %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_profiles`); n != 2 {
		t.Errorf("profiles = %d, want 2", n)
	}

	// The E2E Cafe menu (T7): two categories, three items, each with one draft.
	if n := e.count(`SELECT count(*) FROM menus`); n != 1 {
		t.Errorf("menus = %d, want 1 (E2E Cafe only)", n)
	}
	for i, name := range []string{"Breakfast", "Beverages"} {
		if n := e.count(`SELECT count(*) FROM menu_categories c JOIN restaurants r ON r.id = c.restaurant_id
			WHERE r.slug = 'e2e-cafe' AND c.name_en = $1 AND c.sort_order = $2 AND c.visibility = 'visible'`, name, i); n != 1 {
			t.Errorf("category %s at %d = %d rows, want 1", name, i, n)
		}
	}
	if n := e.count(`SELECT count(*) FROM menu_categories`); n != 2 {
		t.Errorf("categories = %d, want 2", n)
	}
	type wantItem struct {
		name, category, mode, state, dietary string
		codes                                int
		entries                              []string // "label:paise"
	}
	for _, w := range []wantItem{
		{"Masala Dosa", "Breakfast", "listed", "contains", "veg", 1, []string{"half:6000", "full:10000"}},
		{"Filter Coffee", "Beverages", "listed", "none_confirmed", "", 0, []string{":3000"}},
		{"Chef's Special", "Breakfast", "on_request", "not_provided", "", 0, nil},
	} {
		if n := e.count(`SELECT count(*) FROM menu_item_revisions v
			JOIN menu_items i ON i.id = v.item_id AND i.restaurant_id = v.restaurant_id
			JOIN menu_categories c ON c.id = i.category_id AND c.restaurant_id = i.restaurant_id
			WHERE v.name_en = $1 AND c.name_en = $2 AND i.price_mode = $3 AND v.state = 'draft' AND v.revision_no = 1
			  AND v.allergen_state = $4 AND coalesce(v.dietary_class, '') = $5 AND cardinality(v.allergen_codes) = $6
			  AND i.approved_revision_id IS NULL AND v.provenance ->> 'name_en' = 'team_entered'`,
			w.name, w.category, w.mode, w.state, w.dietary, w.codes); n != 1 {
			t.Errorf("item %s = %d rows, want 1 with its draft", w.name, n)
		}
		var got []string
		rows, err := e.d.Admin.Query(context.Background(), `SELECT coalesce(p.label_code, '') || ':' || p.amount_paise FROM menu_item_price_entries p
			JOIN menu_item_revisions v ON v.item_id = p.item_id WHERE v.name_en = $1 ORDER BY p.sort_order`, w.name)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			got = append(got, s)
		}
		rows.Close()
		if strings.Join(got, ",") != strings.Join(w.entries, ",") {
			t.Errorf("entries of %s = %v, want %v", w.name, got, w.entries)
		}
	}
	if n := e.count(`SELECT count(*) FROM menu_items`); n != 3 {
		t.Errorf("items = %d, want 3", n)
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions`); n != 3 {
		t.Errorf("revisions = %d, want 3 (one draft per item)", n)
	}
	if n := e.count(`SELECT count(*) FROM menu_item_revisions v JOIN restaurants r ON r.id = v.restaurant_id WHERE r.slug <> 'e2e-cafe'`); n != 0 {
		t.Errorf("E2E Bistro holds %d drafts, want 0 (it stays empty)", n)
	}

	rows, err := e.d.Admin.Query(context.Background(), `SELECT password_hash FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		if ok, err := identity.VerifyPassword(context.Background(), h, seedPassword); err != nil || !ok {
			t.Errorf("a seeded password does not verify: %v", err)
		}
	}
}

// A seeded row that exists in another shape is a clear failure, not a silent
// fixture that makes the journeys fail later.
func TestSeedFailsOnConflictingExistingRows(t *testing.T) {
	for _, tc := range []struct {
		name, sql string
		want      string
	}{
		{"disabled user", `INSERT INTO users (id, email, full_name, kind, status, password_hash) VALUES (gen_random_uuid(), 'owner@example.test', 'X', 'restaurant', 'disabled', 'x')`, "owner@example.test"},
		{"user without a password", `INSERT INTO users (id, email, full_name, kind, status) VALUES (gen_random_uuid(), 'owner@example.test', 'X', 'restaurant', 'invited')`, "owner@example.test"},
		{"restaurant of another kind", `INSERT INTO restaurants (id, slug, display_name, kind, status) VALUES (gen_random_uuid(), 'e2e-cafe', 'X', 'pilot', 'active')`, "e2e-cafe"},
		{"user with another role", `WITH u AS (INSERT INTO users (id, email, full_name, kind, status, password_hash) VALUES (gen_random_uuid(), 'staff@example.test', 'X', 'restaurant', 'active', 'x') RETURNING id),
			r AS (INSERT INTO restaurants (id, slug, display_name, kind, status) VALUES (gen_random_uuid(), 'e2e-cafe', 'E2E Cafe', 'test', 'active') RETURNING id)
			INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, status)
			SELECT gen_random_uuid(), r.id, u.id, (SELECT id FROM roles WHERE key = 'manager'), 'active' FROM u, r`, "staff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newAdminEnv(t)
			e.exec(tc.sql)
			var out bytes.Buffer
			err := seed(context.Background(), e.cfg, []string{"e2e"}, &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want a failure naming %q", err, tc.want)
			}
		})
	}
}
