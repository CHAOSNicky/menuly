package content_test

// Tests of the draft store against a real database (MENULY_TEST_DATABASE_URL;
// skipped without it): the catalog calls these functions in its own
// transaction, so each test opens one the same way.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

type draftFx struct {
	t              *testing.T
	d              *dbtest.DB
	rid, item      uuid.UUID
	owner, support uuid.UUID
}

func newDraftFx(t *testing.T) *draftFx {
	t.Helper()
	f := &draftFx{t: t, d: dbtest.New(t), rid: uuid.New(), item: uuid.New(), owner: uuid.New(), support: uuid.New()}
	ctx := context.Background()
	menu, cat := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'bistro', 'Bistro')`, []any{f.rid}},
		{`INSERT INTO users (id, email, full_name, kind) VALUES ($1, 'owner@example.test', 'Test Owner', 'restaurant')`, []any{f.owner}},
		{`INSERT INTO users (id, email, full_name, kind) VALUES ($1, 'team@example.test', 'Test Team', 'internal')`, []any{f.support}},
		{`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, []any{menu, f.rid}},
		{`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Mains', 1)`, []any{cat, f.rid, menu}},
	} {
		if _, err := f.d.Admin.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, 1)`, f.item, f.rid, cat); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order) VALUES ($1, $2, $3, 9000, 0)`,
		uuid.New(), f.rid, f.item); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

// in runs fn in a restaurant transaction with the audit actor set, as the
// catalog does.
func (f *draftFx) in(fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: f.owner})
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: f.rid, UserID: f.owner}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

var masala = content.ItemContent{NameEN: "Masala Dosa", IngredientsEN: []string{"rice"}, DietaryClass: "veg", AllergenState: "none_confirmed"}

func TestCreateAndSaveDraft(t *testing.T) {
	f := newDraftFx(t)
	now := time.Now()
	var first, saved, same content.Draft
	err := f.in(func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if first, err = content.CreateDraft(ctx, tx, f.rid, f.item, content.Editor{UserID: f.owner}, masala, nil, now); err != nil {
			return err
		}
		open, err := content.OpenDraft(ctx, tx, f.rid, f.item)
		if err != nil || open == nil || open.ID != first.ID || open.Version != 1 || open.SHA256 != content.Hash(masala) {
			t.Errorf("open draft %+v (%v)", open, err)
		}
		next := masala
		next.DescriptionEN = "With potato."
		if saved, err = content.SaveDraft(ctx, tx, f.rid, f.item, content.Editor{UserID: f.support, Internal: true}, first, next); err != nil {
			return err
		}
		same, err = content.SaveDraft(ctx, tx, f.rid, f.item, content.Editor{UserID: f.support, Internal: true}, saved, next)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.RevisionNo != 1 || first.Version != 1 || saved.Version != 2 || same.Version != 2 {
		t.Errorf("versions %d, %d, %d", first.Version, saved.Version, same.Version)
	}
	if !slices.Equal(saved.Editors, []uuid.UUID{f.owner, f.support}) {
		t.Errorf("editors %v", saved.Editors)
	}
	if saved.Provenance["name_en"] != content.ProvenanceRestaurant || saved.Provenance["description_en"] != content.ProvenanceTeam {
		t.Errorf("provenance %v", saved.Provenance)
	}
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE restaurant_id = $1 AND event_name = 'revision.saved'`, f.rid).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d revision.saved events (%v), want 1: a save without a change records none", n, err)
	}
}

func TestSaveDraftOfAStaleVersionIsRefused(t *testing.T) {
	f := newDraftFx(t)
	var first content.Draft
	if err := f.in(func(ctx context.Context, tx pgx.Tx) error {
		var err error
		first, err = content.CreateDraft(ctx, tx, f.rid, f.item, content.Editor{UserID: f.owner}, masala, nil, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Admin.Exec(context.Background(), `UPDATE menu_item_revisions SET version = 5 WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	next := masala
	next.PortionEN = "2 pieces"
	err := f.in(func(ctx context.Context, tx pgx.Tx) error {
		_, err := content.SaveDraft(ctx, tx, f.rid, f.item, content.Editor{UserID: f.owner}, first, next)
		return err
	})
	if !errors.Is(err, content.ErrStale) {
		t.Fatalf("error %v, want ErrStale", err)
	}
}
