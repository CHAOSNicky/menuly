package publishing_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

var now = time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)

// env is a test database with two restaurants, each with a menu, and the
// publishing service on the API's pool.
type env struct {
	t     *testing.T
	d     *dbtest.DB
	svc   *publishing.Service
	user  uuid.UUID
	menus map[uuid.UUID]uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	queue, err := jobs.NewInsertClient(d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, d: d, user: uuid.New(), menus: map[uuid.UUID]uuid.UUID{restA: uuid.New(), restB: uuid.New()},
		svc: &publishing.Service{Pool: d.Pools.Tenant, Queue: queue, Now: func() time.Time { return now },
			Menu: catalog.Restorer{}}}
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha'), ($2, 'bravo', 'Test bravo')`, restA, restB)
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, 'owner@example.test', 'Asha', 'restaurant', 'active')`, e.user)
	for rid, menu := range e.menus {
		e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid)
	}
	return e
}

// exec runs one statement as the superuser.
func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// rows returns every row of the query as a line of text, read as the superuser.
func (e *env) rows(sql string, args ...any) []string {
	e.t.Helper()
	r, err := e.d.Admin.Query(context.Background(), sql, args...)
	if err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	out, err := pgx.CollectRows(r, pgx.RowTo[string])
	if err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return out
}

func (e *env) count(sql string, args ...any) (n int) {
	e.t.Helper()
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// in runs fn as the API does: app_tenant, scoped to the restaurant.
func (e *env) in(rid uuid.UUID, fn func(tx pgx.Tx) error) error {
	return db.InRestaurantTx(context.Background(), e.d.Pools.Tenant, db.Scope{RestaurantID: rid}, fn)
}

func (e *env) do(rid uuid.UUID, fn func(tx pgx.Tx) error) {
	e.t.Helper()
	if err := e.in(rid, fn); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) change(kind string) livemenu.Change {
	return livemenu.Change{Kind: kind, Actor: teamchange.Actor{UserID: e.user}, EventID: uuid.New()}
}

// changed calls the hook for a change that is already committed.
func (e *env) changed(rid uuid.UUID, c livemenu.Change) {
	e.t.Helper()
	e.do(rid, func(tx pgx.Tx) error { return e.svc.Changed(context.Background(), tx, rid, c, now) })
}

func (e *env) drift(rid uuid.UUID) (out []string) {
	e.t.Helper()
	e.do(rid, func(tx pgx.Tx) (err error) {
		out, err = publishing.Drift(context.Background(), tx, rid)
		return err
	})
	return out
}

func (e *env) category(rid uuid.UUID, name string, order int) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, $4, $5)`,
		id, rid, e.menus[rid], name, order)
	return id
}

// insertDish adds a dish with a price and no approved text.
func (e *env) insertDish(tx pgx.Tx, rid, category uuid.UUID, order int) (uuid.UUID, error) {
	ctx := context.Background()
	id := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, $4)`,
		id, rid, category, order); err != nil {
		return uuid.Nil, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order)
		VALUES ($1, $2, $3, 9000, 0)`, uuid.New(), rid, id)
	return id, err
}

// approve stores name as the dish's new approved text, as a Save does: it locks
// the dish, supersedes the approved version and points at the new one.
func (e *env) approve(tx pgx.Tx, rid, item uuid.UUID, name string) (uuid.UUID, error) {
	ctx := context.Background()
	id := uuid.New()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM menu_items WHERE id = $1 FOR UPDATE`, item); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'superseded' WHERE item_id = $1 AND state = 'approved'`, item); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by)
		SELECT $1, $2, $3, coalesce(max(revision_no), 0) + 1, $4, decode(repeat('ab', 32), 'hex'), 'approved', $5
		FROM menu_item_revisions WHERE item_id = $3`, id, rid, item, name, e.user); err != nil {
		return uuid.Nil, err
	}
	_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, item, id)
	return id, err
}

// dish adds an approved dish.
func (e *env) dish(rid, category uuid.UUID, order int, name string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.do(rid, func(tx pgx.Tx) (err error) {
		if id, err = e.insertDish(tx, rid, category, order); err != nil {
			return err
		}
		_, err = e.approve(tx, rid, id, name)
		return err
	})
	return id
}

func (e *env) revise(rid, item uuid.UUID, name string) (revision uuid.UUID) {
	e.t.Helper()
	e.do(rid, func(tx pgx.Tx) (err error) {
		revision, err = e.approve(tx, rid, item, name)
		return err
	})
	return revision
}

// draftDish adds a dish whose text is still a draft.
func (e *env) draftDish(rid, category uuid.UUID, order int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.do(rid, func(tx pgx.Tx) (err error) {
		if id, err = e.insertDish(tx, rid, category, order); err != nil {
			return err
		}
		_, err = tx.Exec(context.Background(), `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
			VALUES ($1, $2, $3, 1, 'Vada', decode(repeat('ab', 32), 'hex'), $4)`, uuid.New(), rid, id, e.user)
		return err
	})
	return id
}

// photo gives the dish a new approved photo.
func (e *env) photo(rid, item uuid.UUID) uuid.UUID {
	e.t.Helper()
	asset, version := uuid.New(), uuid.New()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'private', $3, $4)`, asset, rid, "test/"+asset.String(), e.user)
	e.do(rid, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `UPDATE photo_versions SET state = 'superseded' WHERE item_id = $1 AND state = 'approved'`, item); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id,
				content_sha256, integrity_checklist, state, confirmed_by, confirmed_at, confirmed_via, created_by)
			SELECT $1, $2, $3, coalesce(max(version_no), 0) + 1, 'restaurant_original', $4, decode(repeat('cd', 32), 'hex'), '{}',
				'approved', $5, now(), 'in_app', $5
			FROM photo_versions WHERE item_id = $3`, version, rid, item, asset, e.user); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_photo_version_id = $2 WHERE id = $1`, item, version)
		return err
	})
	return version
}

// branding approves a new version of the restaurant's branding.
func (e *env) branding(rid uuid.UUID, name string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`UPDATE branding_revisions SET state = 'superseded' WHERE restaurant_id = $1 AND state = 'approved'`, rid)
	e.exec(`INSERT INTO branding_revisions (id, restaurant_id, revision_no, template_key, display_name, effects, content_sha256,
			state, confirmed_by, confirmed_at, confirmed_via, created_by)
		SELECT $1, $2, coalesce(max(revision_no), 0) + 1, 'ember', $3, false, decode(repeat('ef', 32), 'hex'),
			'approved', $4, now(), 'in_app', $4
		FROM branding_revisions WHERE restaurant_id = $2`, id, rid, name, e.user)
	e.exec(`UPDATE restaurants SET approved_branding_revision_id = $2, display_name = $3 WHERE id = $1`, rid, id, name)
	return id
}

// categoryName adds an approved Kannada translation of a category's name.
func (e *env) categoryName(rid, category uuid.UUID, english, name string) uuid.UUID {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET enabled_locales = '{en,kn}' WHERE id = $1`, rid)
	hash := translation.SourceHash(translation.Text{Name: english, Ingredients: []string{}})
	id := uuid.New()
	e.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, category_id, source_sha256, name, origin,
			content_sha256, state, created_by)
		VALUES ($1, $2, 'kn', 'category_name', $3, $4, $5, 'human', decode(repeat('ab', 32), 'hex'), 'approved', $6)`,
		id, rid, category, hash[:], name, e.user)
	return id
}

// labelName adds an approved Kannada translation of a restaurant's own price
// label.
func (e *env) labelName(tx pgx.Tx, rid uuid.UUID, label, name string) (uuid.UUID, error) {
	hash := translation.SourceHash(translation.Text{Name: label, Ingredients: []string{}})
	id := uuid.New()
	_, err := tx.Exec(context.Background(), `INSERT INTO translations (id, restaurant_id, locale, subject_type, label_text,
			source_sha256, name, origin, content_sha256, state, created_by)
		VALUES ($1, $2, 'kn', 'price_label_custom', $3, $4, $5, 'human', decode(repeat('ab', 32), 'hex'), 'approved', $6)`,
		id, rid, label, hash[:], name, e.user)
	return id, err
}

// reword takes the approved translation's place with another wording, as a Save
// does: it locks the row, supersedes it and adds the new one.
func (e *env) reword(tx pgx.Tx, rid, old uuid.UUID, label, name string) error {
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM translations WHERE id = $1 FOR UPDATE`, old); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE translations SET state = 'superseded' WHERE id = $1`, old); err != nil {
		return err
	}
	_, err := e.labelName(tx, rid, label, name)
	return err
}

// priceLabel sets the label of the dish's price: a price change, so no content.
func (e *env) priceLabel(item uuid.UUID, label string) {
	e.t.Helper()
	e.exec(`UPDATE menu_item_price_entries SET label_custom = $2 WHERE item_id = $1`, item, label)
}

// versionRows is what version no of the restaurant holds, a line for each row.
func (e *env) versionRows(rid uuid.UUID, no int) []string {
	e.t.Helper()
	const held = ` WHERE restaurant_id = $1 AND from_version <= $2 AND (to_version IS NULL OR to_version > $2)`
	return e.rows(`SELECT format('dish %s %s %s %s %s', item_id, revision_id, photo_version_id, category_id, sort_order)
		FROM publication_items`+held+`
		UNION ALL SELECT format('category %s %s %s', category_id, name_en, sort_order) FROM publication_categories`+held+`
		UNION ALL SELECT format('translation %s %s %s %s', translation_id, locale, subject_type, subject_key)
		FROM publication_translations`+held+` ORDER BY 1`, rid, no)
}

// renders is the queued render jobs of the restaurant, by trigger, oldest first.
func (e *env) renders(rid uuid.UUID) []string {
	e.t.Helper()
	return e.rows(`SELECT args->>'trigger' FROM river.river_job
		WHERE kind = 'publishing.render' AND args->>'restaurant_id' = $1 ORDER BY id`, rid.String())
}
