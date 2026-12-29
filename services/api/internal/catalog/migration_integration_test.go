package catalog

// Tests of migration 00009 (doc 05 §3.3): the catalog tables, their row-level
// security, the price-entry and revision triggers, the vocabularies and the
// two menu settings of a restaurant. They run against MENULY_TEST_DATABASE_URL
// and are skipped without it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

// catalogTables are the tenant tables the migration adds.
var catalogTables = []string{"menus", "menu_categories", "menu_items", "menu_item_price_entries", "menu_item_revisions"}

func sqlState(err error) string {
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) {
		return pe.SQLState()
	}
	return ""
}

// fx is a test database with two restaurants and one user.
type fx struct {
	t    *testing.T
	d    *dbtest.DB
	a, b uuid.UUID
	user uuid.UUID
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, d: dbtest.New(t), a: uuid.New(), b: uuid.New(), user: uuid.New()}
	f.admin(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'bistro-a', 'Bistro A'), ($2, 'bistro-b', 'Bistro B')`, f.a, f.b)
	f.admin(`INSERT INTO users (id, email, full_name, kind) VALUES ($1, 'editor@example.test', 'Test Editor', 'restaurant')`, f.user)
	return f
}

// admin runs one statement as the superuser (RLS does not apply).
func (f *fx) admin(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

// tenant runs fn in a restaurant transaction as app_tenant.
func (f *fx) tenant(rid uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := context.Background()
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// migrator runs statements as app_migrator, the owner of the tables.
func (f *fx) migrator(sql string, args ...any) error {
	f.t.Helper()
	ctx := context.Background()
	u, err := f.d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		f.t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, u)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql, args...)
	return err
}

type entry struct {
	code, custom string
	amount       int64
}

func insertMenuAndCategory(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (menu, cat uuid.UUID, err error) {
	menu, cat = uuid.New(), uuid.New()
	if _, err = tx.Exec(ctx, `INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid); err != nil {
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Breakfast', 1)`, cat, rid, menu)
	return
}

func insertItem(ctx context.Context, tx pgx.Tx, rid, cat uuid.UUID, mode string) (uuid.UUID, error) {
	id := uuid.New()
	_, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, $4)`, id, rid, cat, mode)
	return id, err
}

func insertEntry(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, e entry, sort int) error {
	_, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_code, label_custom, amount_paise, sort_order)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, $7)`, uuid.New(), rid, item, e.code, e.custom, e.amount, sort)
	return err
}

func insertDraft(ctx context.Context, tx pgx.Tx, rid, item, user uuid.UUID, no int) (uuid.UUID, error) {
	id := uuid.New()
	_, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		VALUES ($1, $2, $3, $4, 'Masala Dosa', decode(repeat('ab', 32), 'hex'), $5)`, id, rid, item, no, user)
	return id, err
}

// seed creates a menu, a category, an on-request item and a draft for rid as
// app_tenant, and returns their IDs.
type seeded struct{ menu, cat, item, draft uuid.UUID }

func (f *fx) seed(rid uuid.UUID) seeded {
	f.t.Helper()
	var s seeded
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) (err error) {
		if s.menu, s.cat, err = insertMenuAndCategory(ctx, tx, rid); err != nil {
			return err
		}
		if s.item, err = insertItem(ctx, tx, rid, s.cat, "on_request"); err != nil {
			return err
		}
		s.draft, err = insertDraft(ctx, tx, rid, s.item, f.user, 1)
		return err
	})
	if err != nil {
		f.t.Fatalf("seed: %v", err)
	}
	return s
}

func count(t *testing.T, ctx context.Context, tx pgx.Tx, table string) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// TestCatalogIsolation: a transaction for restaurant B reads and writes none
// of A's categories, items, entries or revisions, and cannot point a row of
// its own at one of A's.
func TestCatalogIsolation(t *testing.T) {
	f := newFx(t)
	sa := f.seed(f.a)
	// A listed item with one entry, so the entries table has a row of A.
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		item, err := insertItem(ctx, tx, f.a, sa.cat, "listed")
		if err != nil {
			return err
		}
		return insertEntry(ctx, tx, f.a, item, entry{amount: 3000}, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	sb := f.seed(f.b)

	t.Run("B reads only its own rows", func(t *testing.T) {
		err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
			// B owns one menu, category, item and draft, and no price entry.
			for table, want := range map[string]int{"menus": 1, "menu_categories": 1, "menu_items": 1, "menu_item_revisions": 1, "menu_item_price_entries": 0} {
				if got := count(t, ctx, tx, table); got != want {
					t.Errorf("%s: B sees %d rows, want %d", table, got, want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("B changes none of A's rows", func(t *testing.T) {
		err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
			for q, id := range map[string]uuid.UUID{
				`UPDATE menu_categories SET name_en = 'Hijacked' WHERE id = $1`:           sa.cat,
				`UPDATE menu_items SET availability = 'unavailable' WHERE id = $1`:        sa.item,
				`UPDATE menu_item_revisions SET name_en = 'Hijacked' WHERE id = $1`:       sa.draft,
				`DELETE FROM menu_item_price_entries WHERE item_id = $1 OR item_id <> $1`: sa.item,
			} {
				tag, err := tx.Exec(ctx, q, id)
				if err != nil {
					return fmt.Errorf("%s: %w", q, err)
				}
				if tag.RowsAffected() != 0 {
					t.Errorf("%s changed %d rows of restaurant A", q, tag.RowsAffected())
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("B cannot write a row for A", func(t *testing.T) {
		err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'X', 9)`, uuid.New(), f.a, sa.menu)
			return err
		})
		if sqlState(err) != "42501" {
			t.Errorf("insert with A's restaurant_id: %v, want 42501 (row-level security)", err)
		}
	})

	t.Run("B cannot point its rows at A's", func(t *testing.T) {
		for name, fn := range map[string]func(ctx context.Context, tx pgx.Tx) error{
			"category in A's menu": func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'X', 9)`, uuid.New(), f.b, sa.menu)
				return err
			},
			"item in A's category": func(ctx context.Context, tx pgx.Tx) error {
				_, err := insertItem(ctx, tx, f.b, sa.cat, "on_request")
				return err
			},
			"revision of A's item": func(ctx context.Context, tx pgx.Tx) error {
				// A closed state, so the one-open-draft index does not answer first.
				_, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
					VALUES ($1, $2, $3, 9, 'X', decode(repeat('ab', 32), 'hex'), $4, 'discarded')`, uuid.New(), f.b, sa.item, f.user)
				return err
			},
			"entry of A's item": func(ctx context.Context, tx pgx.Tx) error {
				return insertEntry(ctx, tx, f.b, sa.item, entry{amount: 100}, 1)
			},
			"approved revision of A": func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, sa.draft, sb.item)
				return err
			},
		} {
			err := f.tenant(f.b, fn)
			if sqlState(err) != "23503" {
				t.Errorf("%s: %v, want 23503 (composite foreign key)", name, err)
			}
		}
	})
}

// TestNoInternalReadOnCatalog: the catalog tables have no internal_read
// policy (doc 05 §2). A transaction with a user and an internal access mode
// but no restaurant reads no catalog row, in either mode.
func TestNoInternalReadOnCatalog(t *testing.T) {
	f := newFx(t)
	f.seed(f.a)
	f.seed(f.b)
	f.admin(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, f.user, f.a)

	for _, mode := range []string{db.InternalAccessAll, db.InternalAccessAssigned} {
		err := db.InTenantTx(context.Background(), f.d.Pools.Tenant, db.Scope{UserID: f.user, InternalAccess: mode}, func(tx pgx.Tx) error {
			ctx := context.Background()
			// Control: the same transaction does see restaurant A, so the
			// zero counts below are the missing policy, not a missing setting.
			if got := count(t, ctx, tx, "restaurants"); got == 0 {
				t.Errorf("%s: the transaction reads no restaurant; the control is void", mode)
			}
			for _, table := range catalogTables {
				if got := count(t, ctx, tx, table); got != 0 {
					t.Errorf("%s: %s: %d rows readable without a restaurant scope", mode, table, got)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestPriceEntriesRuleTrigger: the deferred constraint trigger enforces D-14
// and D-43 at commit: a listed item has 1–6 entries, an on-request item none,
// and with two or more entries every entry has a label.
func TestPriceEntriesRuleTrigger(t *testing.T) {
	f := newFx(t)
	var cat uuid.UUID
	if err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) (err error) {
		_, cat, err = insertMenuAndCategory(ctx, tx, f.a)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	half := entry{code: "half", amount: 6000}
	full := entry{code: "full", amount: 10000}
	plain := entry{amount: 3000}
	six := []entry{{code: "half", amount: 1}, {code: "full", amount: 2}, {code: "regular", amount: 3}, {code: "large", amount: 4}, {code: "plate", amount: 5}, {custom: "Family", amount: 6}}

	cases := []struct {
		name    string
		mode    string
		entries []entry
		then    func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error // a second transaction on the same item
		want    string                                                     // substring of the error; "" = commits
	}{
		{name: "listed with no entry", mode: "listed", want: "price_entries_count"},
		{name: "listed with seven entries", mode: "listed", entries: append(slices.Clone(six), entry{custom: "Party", amount: 7}), want: "price_entries_count"},
		{name: "listed with six labelled entries", mode: "listed", entries: six},
		{name: "on request with an entry", mode: "on_request", entries: []entry{plain}, want: "price_entries_count"},
		{name: "on request with none", mode: "on_request"},
		{name: "two entries, one unlabelled", mode: "listed", entries: []entry{half, plain}, want: "price_entries_label"},
		{name: "two entries, both unlabelled", mode: "listed", entries: []entry{plain, plain}, want: "price_entries_label"},
		{name: "single unlabelled entry", mode: "listed", entries: []entry{plain}},
		{name: "single labelled entry", mode: "listed", entries: []entry{half}},
		{name: "two labelled entries, one custom", mode: "listed", entries: []entry{half, {custom: "Jumbo", amount: 15000}}},
		{name: "code and custom label together", mode: "listed", entries: []entry{{code: "half", custom: "Small", amount: 100}}, want: "23514"},
		{name: "amount zero", mode: "listed", entries: []entry{{code: "half", amount: 0}}, want: "23514"},
		{name: "negative amount", mode: "listed", entries: []entry{{code: "half", amount: -5}}, want: "23514"},
		{name: "empty custom label text", mode: "listed", entries: []entry{{custom: " ", amount: 100}}, want: "23514"},
		{
			name: "switch to on request leaving the entries", mode: "listed", entries: []entry{half, full}, want: "price_entries_count",
			then: func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
				_, err := tx.Exec(ctx, `UPDATE menu_items SET price_mode = 'on_request' WHERE id = $1`, item)
				return err
			},
		},
		{
			name: "switch to on request and remove the entries", mode: "listed", entries: []entry{half, full},
			then: func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
				if _, err := tx.Exec(ctx, `UPDATE menu_items SET price_mode = 'on_request' WHERE id = $1`, item); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `DELETE FROM menu_item_price_entries WHERE item_id = $1`, item)
				return err
			},
		},
		{
			name: "remove the last entry of a listed item", mode: "listed", entries: []entry{plain}, want: "price_entries_count",
			then: func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
				_, err := tx.Exec(ctx, `DELETE FROM menu_item_price_entries WHERE item_id = $1`, item)
				return err
			},
		},
		{
			name: "remove one of two entries", mode: "listed", entries: []entry{half, full},
			then: func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
				_, err := tx.Exec(ctx, `DELETE FROM menu_item_price_entries WHERE item_id = $1 AND label_code = 'half'`, item)
				return err
			},
		},
		{
			name: "clear a label while two entries remain", mode: "listed", entries: []entry{half, full}, want: "price_entries_label",
			then: func(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
				_, err := tx.Exec(ctx, `UPDATE menu_item_price_entries SET label_code = NULL WHERE item_id = $1 AND label_code = 'half'`, item)
				return err
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var item uuid.UUID
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) (err error) {
				if item, err = insertItem(ctx, tx, f.a, cat, c.mode); err != nil {
					return err
				}
				for i, e := range c.entries {
					if err = insertEntry(ctx, tx, f.a, item, e, i+1); err != nil {
						return err
					}
				}
				return nil
			})
			if c.then == nil {
				check(t, err, c.want)
				return
			}
			if err != nil {
				t.Fatalf("setup: %v", err)
			}
			err = f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error { return c.then(ctx, tx, item) })
			check(t, err, c.want)
		})
	}
}

func check(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("unexpected error: %v", err)
	case want != "" && err == nil:
		t.Errorf("committed, want an error containing %q", want)
	case want != "" && !strings.Contains(err.Error(), want) && sqlState(err) != want:
		t.Errorf("error %v, want one containing %q", err, want)
	}
}

// TestRevisionContentImmutableAfterDraft: once a revision leaves 'draft' no
// content column and no editor changes, and one UPDATE cannot change content
// while leaving 'draft' (doc 05 §3.3, D-11).
func TestRevisionContentImmutableAfterDraft(t *testing.T) {
	f := newFx(t)
	s := f.seed(f.a)
	other := uuid.New()
	f.admin(`INSERT INTO users (id, email, full_name, kind) VALUES ($1, 'second@example.test', 'Second Editor', 'restaurant')`, other)

	t.Run("a draft updates", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET name_en = 'Plain Dosa', description_en = 'Crisp', allergen_state = 'contains',
				allergen_codes = '{milk}', editors = ARRAY[$2]::uuid[], version = version + 1 WHERE id = $1`, s.draft, f.user)
			return err
		})
		if err != nil {
			t.Fatalf("saving a draft: %v", err)
		}
	})

	t.Run("one UPDATE cannot change content and leave draft", func(t *testing.T) {
		err := f.migrator(`UPDATE menu_item_revisions SET state = 'awaiting_approval', name_en = 'Changed in review' WHERE id = $1`, s.draft)
		if err == nil || !strings.Contains(err.Error(), "revision_content_immutable") {
			t.Errorf("state and name_en together: %v, want revision_content_immutable", err)
		}
		var name, state string
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT name_en, state FROM menu_item_revisions WHERE id = $1`, s.draft).Scan(&name, &state); err != nil {
			t.Fatal(err)
		}
		if name != "Plain Dosa" || state != "draft" {
			t.Errorf("row after the refused UPDATE: %q in %q", name, state)
		}
	})

	if err := f.migrator(`UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, s.draft); err != nil {
		t.Fatalf("leaving draft without a content change: %v", err)
	}

	for _, set := range []string{
		`name_en = 'Changed'`,
		`description_en = 'Changed'`,
		`portion_en = '2 pieces'`,
		`ingredients_en = '{rice}'`,
		`dietary_class = 'non_veg'`,
		`jain_friendly = true`,
		`vegan = true`,
		`allergen_state = 'none_confirmed', allergen_codes = '{}'`,
		`allergen_codes = '{milk,eggs}'`,
		`offer_valid_from = now()`,
		`provenance = '{"name_en":"team_entered"}'`,
		`content_sha256 = decode(repeat('cd', 32), 'hex')`,
		fmt.Sprintf(`editors = editors || '%s'::uuid`, other),
		`revision_no = 7`,
	} {
		t.Run("not draft: "+set, func(t *testing.T) {
			err := f.migrator(`UPDATE menu_item_revisions SET `+set+` WHERE id = $1`, s.draft)
			if err == nil || !strings.Contains(err.Error(), "revision_content_immutable") {
				t.Errorf("%s: %v, want revision_content_immutable", set, err)
			}
		})
	}

	// Two steps must not do what one cannot: back to draft, then a content change.
	for _, from := range []string{"awaiting_approval", "changes_requested", "approved", "superseded", "discarded"} {
		t.Run("not draft: back to draft from "+from, func(t *testing.T) {
			if err := f.migrator(`UPDATE menu_item_revisions SET state = $2 WHERE id = $1`, s.draft, from); err != nil {
				t.Fatalf("set state %s: %v", from, err)
			}
			err := f.migrator(`UPDATE menu_item_revisions SET state = 'draft' WHERE id = $1`, s.draft)
			if err == nil || !strings.Contains(err.Error(), "revision_content_immutable") {
				t.Errorf("%s -> draft: %v, want revision_content_immutable", from, err)
			}
		})
	}
	t.Run("not draft: the team returns internal_review to draft", func(t *testing.T) {
		if err := f.migrator(`UPDATE menu_item_revisions SET state = 'internal_review' WHERE id = $1`, s.draft); err != nil {
			t.Fatal(err)
		}
		if err := f.migrator(`UPDATE menu_item_revisions SET state = 'draft' WHERE id = $1`, s.draft); err != nil {
			t.Errorf("internal_review -> draft (doc 04 §5.1): %v", err)
		}
		if err := f.migrator(`UPDATE menu_item_revisions SET state = 'awaiting_approval' WHERE id = $1`, s.draft); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("not draft: the tenant role is refused too", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET name_en = 'Changed' WHERE id = $1`, s.draft)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "revision_content_immutable") {
			t.Errorf("tenant update: %v, want revision_content_immutable", err)
		}
	})

	t.Run("not draft: version and state still change", func(t *testing.T) {
		if err := f.migrator(`UPDATE menu_item_revisions SET version = version + 1, state = 'approved' WHERE id = $1`, s.draft); err != nil {
			t.Errorf("version and state of a submitted revision: %v", err)
		}
	})
}

// TestOneOpenDraftPerItem: an item has one open revision at a time, and
// revision numbers are unique per item.
func TestOneOpenDraftPerItem(t *testing.T) {
	f := newFx(t)
	s := f.seed(f.a) // revision 1, draft

	for _, state := range []string{"draft", "internal_review", "awaiting_approval", "changes_requested"} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
				VALUES ($1, $2, $3, 2, 'Second', decode(repeat('ab', 32), 'hex'), $4, $5)`, uuid.New(), f.a, s.item, f.user, state)
			return err
		})
		if sqlState(err) != "23505" || !strings.Contains(err.Error(), "one_open_draft_per_item") {
			t.Errorf("second open revision in %s: %v, want 23505 one_open_draft_per_item", state, err)
		}
	}

	// Closed revisions do not count: discard the draft, then a new one fits.
	if err := f.migrator(`UPDATE menu_item_revisions SET state = 'discarded' WHERE id = $1`, s.draft); err != nil {
		t.Fatal(err)
	}
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		_, err := insertDraft(ctx, tx, f.a, s.item, f.user, 2)
		return err
	})
	if err != nil {
		t.Errorf("a draft after a discarded revision: %v", err)
	}
	// Revision numbers do not repeat for an item, whatever the state.
	if err := f.migrator(`UPDATE menu_item_revisions SET state = 'superseded' WHERE item_id = $1 AND revision_no = 2`, s.item); err != nil {
		t.Fatal(err)
	}
	err = f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		_, err := insertDraft(ctx, tx, f.a, s.item, f.user, 2)
		return err
	})
	if sqlState(err) != "23505" {
		t.Errorf("repeated revision_no: %v, want 23505", err)
	}
}

// TestAllergenCodesOnlyWithContains is the table check of D-16: codes exist
// exactly when the state is 'contains'.
func TestAllergenCodesOnlyWithContains(t *testing.T) {
	f := newFx(t)
	s := f.seed(f.a)
	for _, c := range []struct {
		state, codes string
		ok           bool
	}{
		{"contains", "{milk}", true},
		{"contains", "{milk,eggs}", true},
		{"contains", "{}", false},
		{"none_confirmed", "{}", true},
		{"none_confirmed", "{milk}", false},
		{"not_provided", "{}", true},
		{"not_provided", "{eggs}", false},
		{"unknown_state", "{}", false},
	} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET allergen_state = $2, allergen_codes = $3::text[] WHERE id = $1`, s.draft, c.state, c.codes)
			return err
		})
		switch {
		case c.ok && err != nil:
			t.Errorf("%s %s: %v", c.state, c.codes, err)
		case !c.ok && sqlState(err) != "23514":
			t.Errorf("%s %s: %v, want 23514", c.state, c.codes, err)
		}
	}
	var state string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT allergen_state FROM menu_item_revisions WHERE id = $1`, f.seed(f.b).draft).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "not_provided" {
		t.Errorf("default allergen_state = %q, want not_provided (D-16)", state)
	}
}

// TestVocabSeed: the three vocabularies hold exactly the terms of the Global
// Constraints of the T7 plan, each with an English label.
func TestVocabSeed(t *testing.T) {
	f := newFx(t)
	want := map[string][]string{
		"allergen":          {"gluten_cereals", "crustaceans", "milk", "eggs", "fish", "peanuts", "tree_nuts", "soybeans", "sulphites"},
		"price_label":       {"half", "full", "regular", "large", "plate", "single", "double"},
		"dietary":           {"veg", "non_veg", "egg"},
		"dietary_attribute": {"jain_friendly", "vegan"},
		"cooking_request":   {"less_spicy", "extra_spicy", "no_onion", "no_garlic", "less_oil", "less_salt", "no_sugar", "no_ice"},
	}
	rows, err := f.d.Admin.Query(context.Background(), `SELECT t.kind, t.code, l.label FROM vocab_terms t
		LEFT JOIN vocab_labels l ON l.kind = t.kind AND l.code = t.code AND l.locale = 'en' ORDER BY t.kind, t.sort_order`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][]string{}
	for rows.Next() {
		var kind, code string
		var label *string
		if err := rows.Scan(&kind, &code, &label); err != nil {
			t.Fatal(err)
		}
		if label == nil || *label == "" {
			t.Errorf("%s %s has no English label", kind, code)
		}
		got[kind] = append(got[kind], code)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for kind, codes := range want {
		g, w := slices.Clone(got[kind]), slices.Clone(codes)
		slices.Sort(g)
		slices.Sort(w)
		if !slices.Equal(g, w) {
			t.Errorf("%s terms %v, want %v", kind, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("vocabulary kinds %v, want %d kinds", got, len(want))
	}

	// The English labels the dashboards show for the standard price labels.
	var labels []string
	if err := f.d.Admin.QueryRow(context.Background(),
		`SELECT array_agg(label ORDER BY sort_order) FROM vocab_labels JOIN vocab_terms USING (kind, code) WHERE kind = 'price_label' AND locale = 'en'`).Scan(&labels); err != nil {
		t.Fatal(err)
	}
	if w := []string{"Half", "Full", "Regular", "Large", "Plate", "Single", "Double"}; !slices.Equal(labels, w) {
		t.Errorf("price label texts %v, want %v", labels, w)
	}

	t.Run("the tenant role reads and never writes them", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			if n := count(t, ctx, tx, "vocab_terms"); n != 29 {
				t.Errorf("app_tenant reads %d terms, want 29", n)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		err = f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO vocab_terms (kind, code) VALUES ('allergen', 'lupin')`)
			return err
		})
		if sqlState(err) != "42501" {
			t.Errorf("app_tenant inserting a term: %v, want 42501", err)
		}
	})
}

// TestTenantMenuSettingsGrants: app_tenant changes the two menu settings of
// its restaurant (and the version), still not the status or the name.
func TestTenantMenuSettingsGrants(t *testing.T) {
	f := newFx(t)
	var tax, def string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT tax_display, unavailable_default FROM restaurants WHERE id = $1`, f.a).Scan(&tax, &def); err != nil {
		t.Fatal(err)
	}
	if tax != "not_specified" || def != "show_as_unavailable" {
		t.Errorf("defaults tax_display %q, unavailable_default %q", tax, def)
	}

	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE restaurants SET tax_display = 'inclusive', unavailable_default = 'hide', version = version + 1, updated_at = now() WHERE id = $1`, f.a)
		if err == nil && tag.RowsAffected() != 1 {
			t.Errorf("rows updated: %d", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatalf("updating the settings: %v", err)
	}
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT tax_display, unavailable_default FROM restaurants WHERE id = $1`, f.a).Scan(&tax, &def); err != nil {
		t.Fatal(err)
	}
	if tax != "inclusive" || def != "hide" {
		t.Errorf("after the update tax_display %q, unavailable_default %q", tax, def)
	}

	for _, set := range []string{`status = 'paused'`, `dashboard_access = 'none'`} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE restaurants SET `+set+` WHERE id = $1`, f.a)
			return err
		})
		if sqlState(err) != "42501" {
			t.Errorf("%s: %v, want 42501 (no grant)", set, err)
		}
	}
	// The name changes only with an approved version of the branding (D-116).
	for _, set := range []string{`tax_display = 'sometimes'`, `unavailable_default = 'blink'`, `display_name = 'Renamed'`} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE restaurants SET `+set+` WHERE id = $1`, f.a)
			return err
		})
		if sqlState(err) != "23514" {
			t.Errorf("%s: %v, want 23514", set, err)
		}
	}
	// Another restaurant's settings are out of reach.
	err = f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE restaurants SET tax_display = 'exclusive' WHERE id = $1`, f.a)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("B changed %d rows of restaurant A", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCatalogGrants: what each role may do with the catalog tables.
func TestCatalogGrants(t *testing.T) {
	f := newFx(t)
	s := f.seed(f.a)

	t.Run("app_tenant deletes price entries only", func(t *testing.T) {
		for _, table := range []string{"menus", "menu_categories", "menu_items", "menu_item_revisions"} {
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `DELETE FROM `+table)
				return err
			})
			if sqlState(err) != "42501" {
				t.Errorf("DELETE FROM %s: %v, want 42501", table, err)
			}
		}
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM menu_item_price_entries`)
			return err
		})
		if err != nil {
			t.Errorf("DELETE FROM menu_item_price_entries: %v", err)
		}
	})

	t.Run("app_platform and app_readonly read, app_public does not", func(t *testing.T) {
		for _, role := range []string{"app_platform", "app_readonly"} {
			for _, table := range append(slices.Clone(catalogTables), "vocab_terms", "vocab_labels") {
				var ok bool
				if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege($1, $2, 'SELECT')`, role, table).Scan(&ok); err != nil {
					t.Fatal(err)
				}
				if !ok {
					t.Errorf("%s cannot SELECT %s", role, table)
				}
			}
		}
		for _, table := range append(slices.Clone(catalogTables), "vocab_terms", "vocab_labels") {
			var ok bool
			if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege('app_public', $1, 'SELECT')`, table).Scan(&ok); err != nil {
				t.Fatal(err)
			}
			if ok {
				t.Errorf("app_public can SELECT %s before the public read path exists", table)
			}
		}
		var ok bool
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege('app_readonly', 'menu_items', 'UPDATE')`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Error("app_readonly can UPDATE menu_items")
		}
	})

	t.Run("one default menu per restaurant", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, uuid.New(), f.a)
			return err
		})
		if sqlState(err) != "23505" || !strings.Contains(err.Error(), "one_default_menu") {
			t.Errorf("second default menu: %v, want 23505 one_default_menu", err)
		}
		// ON CONFLICT DO NOTHING is the create-once path of the service.
		err = f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `INSERT INTO menus (id, restaurant_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, uuid.New(), f.a)
			if err == nil && tag.RowsAffected() != 0 {
				t.Errorf("ON CONFLICT inserted %d menus", tag.RowsAffected())
			}
			return err
		})
		if err != nil {
			t.Errorf("INSERT … ON CONFLICT DO NOTHING: %v", err)
		}
	})
	_ = s
}

// TestCatalogMigrationDownAndUp: the migration reverses cleanly and applies
// again, with the catalog data it holds removed and the T6 schema intact.
func TestCatalogMigrationDownAndUp(t *testing.T) {
	f := newFx(t)
	f.seed(f.a)
	ctx := context.Background()
	url, err := f.d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatalf("down: %v", err)
	}
	var tables int
	if err := f.d.Admin.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename = ANY($1)`,
		append(slices.Clone(catalogTables), "vocab_terms", "vocab_labels")).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("catalog tables after down: %d, %v", tables, err)
	}
	var cols int
	if err := f.d.Admin.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'restaurants' AND column_name IN ('tax_display', 'unavailable_default')`).Scan(&cols); err != nil || cols != 0 {
		t.Fatalf("restaurants menu settings after down: %d, %v", cols, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	f.seed(f.b)
}
