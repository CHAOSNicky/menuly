package translation_test

// Tests of migration 00014 (doc 05 §3.4): the translations and the language
// approvers, their row-level security and triggers, the review request locale
// and the platform vocabulary. They run against MENULY_TEST_DATABASE_URL and
// are skipped without it.

import (
	"bytes"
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

func sqlState(err error) string {
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) {
		return pe.SQLState()
	}
	return ""
}

func wantErr(t *testing.T, what string, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("%s: unexpected error: %v", what, err)
	case want != "" && err == nil:
		t.Errorf("%s: committed, want an error containing %q", what, want)
	case want != "" && !strings.Contains(err.Error(), want) && sqlState(err) != want:
		t.Errorf("%s: error %v, want one containing %q", what, err, want)
	}
}

// migFx is a test database with two restaurants, each with a menu, a category
// and an item with an approved revision.
type migFx struct {
	t            *testing.T
	d            *dbtest.DB
	a, b         uuid.UUID
	owner, staff uuid.UUID
	menu         map[uuid.UUID]uuid.UUID
	cat          map[uuid.UUID]uuid.UUID
	item         map[uuid.UUID]uuid.UUID
	rev          map[uuid.UUID]uuid.UUID
	seq          int
}

func newMigFx(t *testing.T) *migFx {
	t.Helper()
	f := &migFx{t: t, d: dbtest.New(t), a: uuid.New(), b: uuid.New(),
		menu: map[uuid.UUID]uuid.UUID{}, cat: map[uuid.UUID]uuid.UUID{}, item: map[uuid.UUID]uuid.UUID{}, rev: map[uuid.UUID]uuid.UUID{}}
	f.exec(`INSERT INTO restaurants (id, slug, display_name, enabled_locales)
		VALUES ($1, 'bistro-a', 'Bistro A', '{en,kn,hi,ta}'), ($2, 'bistro-b', 'Bistro B', '{en,kn,hi,ta}')`, f.a, f.b)
	f.owner, f.staff = f.user("restaurant"), f.user("internal")
	for _, rid := range []uuid.UUID{f.a, f.b} {
		f.menu[rid] = uuid.New()
		f.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, f.menu[rid], rid)
		f.cat[rid] = f.newCategory(rid)
		f.item[rid], f.rev[rid] = f.newItem(rid)
	}
	return f
}

// exec runs one statement as the superuser (RLS does not apply).
func (f *migFx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *migFx) user(kind string) uuid.UUID {
	f.t.Helper()
	f.seq++
	id := uuid.New()
	f.exec(`INSERT INTO users (id, email, full_name, kind) VALUES ($1, $2, 'Test User', $3)`, id, fmt.Sprintf("user%d@example.test", f.seq), kind)
	return id
}

func (f *migFx) newCategory(rid uuid.UUID) uuid.UUID {
	f.t.Helper()
	f.seq++
	id := uuid.New()
	f.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Mains', $4)`, id, rid, f.menu[rid], f.seq)
	return id
}

// newItem creates an on-request item with an approved revision.
func (f *migFx) newItem(rid uuid.UUID) (uuid.UUID, uuid.UUID) {
	f.t.Helper()
	item, rev := uuid.New(), uuid.New()
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`, item, rid, f.cat[rid])
	f.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
		VALUES ($1, $2, $3, 1, 'Masala Dosa', decode(repeat('ab', 32), 'hex'), $4, 'approved')`, rev, rid, item, f.owner)
	f.exec(`UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, rev, item)
	return item, rev
}

// tenant runs fn in a restaurant transaction as app_tenant.
func (f *migFx) tenant(rid uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := context.Background()
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// one runs one statement in a restaurant transaction of rid and returns the
// number of rows it changed.
func (f *migFx) one(rid uuid.UUID, sql string, args ...any) (int64, error) {
	var n int64
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// tr is one translations row; zero fields are NULL or the column's default.
type tr struct {
	id            uuid.UUID
	rid           uuid.UUID
	locale        string
	subjectType   string
	item          *uuid.UUID
	category      *uuid.UUID
	label         *string
	revision      *uuid.UUID
	state         string
	name          *string
	description   *string
	portion       *string
	ingredients   []string
	sourceSHA     int    // bytes; 0 means 32
	source        []byte // the source hash, when a test needs a real one
	contentSHA    int
	checkedBy     *uuid.UUID
	checkedAtOnly bool
	submitted     bool
}

func ptr[T any](v T) *T { return &v }

func (f *migFx) insert(ctx context.Context, tx pgx.Tx, r tr) error {
	if r.sourceSHA == 0 {
		r.sourceSHA = 32
	}
	if r.source == nil {
		r.source = bytes.Repeat([]byte{0xab}, r.sourceSHA)
	}
	if r.contentSHA == 0 {
		r.contentSHA = 32
	}
	if r.ingredients == nil {
		r.ingredients = []string{}
	}
	_, err := tx.Exec(ctx, `INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, category_id, label_text,
			source_revision_id, source_sha256, name, description, ingredients, portion, origin, content_sha256, state, created_by,
			checked_by, checked_at, submitted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'human', decode(repeat('cd', $14), 'hex'), $15, $16,
			$17, CASE WHEN $18 THEN now() END, CASE WHEN $19 THEN now() END)`,
		r.id, r.rid, r.locale, r.subjectType, r.item, r.category, r.label,
		r.revision, r.source, r.name, r.description, r.ingredients, r.portion, r.contentSHA, r.state, f.staff,
		r.checkedBy, r.checkedBy != nil || r.checkedAtOnly, r.submitted)
	return err
}

// categoryTr is a Kannada translation of the name of a new category of rid.
func (f *migFx) categoryTr(rid uuid.UUID, state string) tr {
	f.t.Helper()
	c := f.newCategory(rid)
	return tr{id: uuid.New(), rid: rid, locale: "kn", subjectType: "category_name", category: &c, state: state, name: ptr("ಊಟ")}
}

func (f *migFx) itemTr(rid uuid.UUID, state string) tr {
	f.t.Helper()
	item, rev := f.newItem(rid)
	return tr{id: uuid.New(), rid: rid, locale: "kn", subjectType: "item", item: &item, revision: &rev, state: state, name: ptr("ದೋಸೆ")}
}

func (f *migFx) add(r tr) error {
	return f.tenant(r.rid, func(ctx context.Context, tx pgx.Tx) error { return f.insert(ctx, tx, r) })
}

func (f *migFx) mustAdd(r tr) uuid.UUID {
	f.t.Helper()
	if err := f.add(r); err != nil {
		f.t.Fatalf("insert translation in %s: %v", r.state, err)
	}
	return r.id
}

func TestTranslationSubjectCheck(t *testing.T) {
	f := newMigFx(t)
	item, rev, cat := f.item[f.a], f.rev[f.a], f.cat[f.a]
	base := func(typ string) tr {
		return tr{id: uuid.New(), rid: f.a, locale: "hi", subjectType: typ, state: "draft"}
	}
	set := func(typ string, i, c, l bool) tr {
		r := base(typ)
		if i {
			r.item = &item
		}
		if c {
			r.category = &cat
		}
		if l {
			r.label = ptr("Family pack")
		}
		if typ == "item" {
			r.revision = &rev
		}
		return r
	}
	for _, typ := range []string{"item", "category_name", "price_label_custom"} {
		for _, cols := range [][3]bool{{false, false, false}, {true, false, false}, {false, true, false}, {false, false, true}, {true, true, false}, {true, false, true}, {false, true, true}} {
			right := map[string][3]bool{"item": {true, false, false}, "category_name": {false, true, false}, "price_label_custom": {false, false, true}}[typ]
			want := "translations_subject"
			if cols == right {
				want = ""
			}
			r := set(typ, cols[0], cols[1], cols[2])
			// Roll back so that the right case leaves no open row behind.
			rollback := errors.New("rollback")
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				if err := f.insert(ctx, tx, r); err != nil {
					return err
				}
				return rollback
			})
			if errors.Is(err, rollback) {
				err = nil
			}
			wantErr(t, fmt.Sprintf("%s with item, category, label = %v", typ, cols), err, want)
		}
	}

	t.Run("a revision belongs to an item translation only", func(t *testing.T) {
		r := set("item", true, false, false)
		r.revision = nil
		wantErr(t, "item without a revision", f.add(r), "translations_source_revision")
		r = set("category_name", false, true, false)
		r.revision = &rev
		wantErr(t, "category with a revision", f.add(r), "translations_source_revision")
	})
}

func TestTranslationColumnChecks(t *testing.T) {
	f := newMigFx(t)
	long := func(n int) *string { return ptr(strings.Repeat("ಕ", n)) }
	cases := []struct {
		name string
		edit func(r *tr)
		typ  string
		want string
	}{
		{"item name of 150", func(r *tr) { r.name = long(150) }, "item", ""},
		{"item name of 151", func(r *tr) { r.name = long(151) }, "item", "23514"},
		{"description of 750", func(r *tr) { r.description = long(750) }, "item", ""},
		{"description of 751", func(r *tr) { r.description = long(751) }, "item", "23514"},
		{"portion of 120", func(r *tr) { r.portion = long(120) }, "item", ""},
		{"portion of 121", func(r *tr) { r.portion = long(121) }, "item", "23514"},
		{"category name of 120", func(r *tr) { r.name = long(120) }, "category_name", ""},
		{"category name of 121", func(r *tr) { r.name = long(121) }, "category_name", "23514"},
		{"label name of 45", func(r *tr) { r.name = long(45) }, "price_label_custom", ""},
		{"label name of 46", func(r *tr) { r.name = long(46) }, "price_label_custom", "23514"},
		{"no name in a draft", func(r *tr) { r.name = nil }, "category_name", ""},
		{"no name in a discarded row", func(r *tr) { r.name, r.state = nil, "discarded" }, "category_name", ""},
		{"no name in a checked row", func(r *tr) { r.name, r.state = nil, "checked" }, "category_name", "23514"},
		{"no name in an approved row", func(r *tr) { r.name, r.state = nil, "approved" }, "category_name", "23514"},
		{"a source hash of 31 bytes", func(r *tr) { r.sourceSHA = 31 }, "category_name", "23514"},
		{"a content hash of 33 bytes", func(r *tr) { r.contentSHA = 33 }, "category_name", "23514"},
		{"checked_by and checked_at", func(r *tr) { r.checkedBy = &f.staff }, "category_name", ""},
		{"checked_at without checked_by", func(r *tr) { r.checkedAtOnly = true }, "category_name", "23514"},
		{"a locale that is not a translation locale", func(r *tr) { r.locale = "en" }, "category_name", "23514"},
		{"an unknown state", func(r *tr) { r.state = "stale" }, "category_name", "23514"},
	}
	for _, c := range cases {
		var r tr
		switch c.typ {
		case "item":
			r = f.itemTr(f.a, "draft")
		case "category_name":
			r = f.categoryTr(f.a, "draft")
		default:
			f.seq++
			r = tr{id: uuid.New(), rid: f.a, locale: "kn", subjectType: c.typ, label: ptr(fmt.Sprintf("Pack %d", f.seq)), state: "draft", name: ptr("ಪ್ಯಾಕ್")}
		}
		c.edit(&r)
		wantErr(t, c.name, f.add(r), c.want)
	}
}

func TestIngredientLengthLimit(t *testing.T) {
	f := newMigFx(t)
	ok, over := strings.Repeat("ಕ", 90), strings.Repeat("ಕ", 91)
	r := f.itemTr(f.a, "draft")
	r.ingredients = []string{"ಅಕ್ಕಿ", ok, ok}
	wantErr(t, "ingredients of 90", f.add(r), "")
	r = f.itemTr(f.a, "draft")
	r.ingredients = []string{"ಅಕ್ಕಿ", over}
	wantErr(t, "an ingredient of 91", f.add(r), "translations_ingredients")
	r = f.itemTr(f.a, "draft")
	_, err := f.one(f.a, `INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, source_revision_id, source_sha256, ingredients, origin, content_sha256, created_by)
		VALUES ($1, $2, 'kn', 'item', $3, $4, decode(repeat('ab', 32), 'hex'), ARRAY['ಅಕ್ಕಿ', NULL], 'human', decode(repeat('cd', 32), 'hex'), $5)`,
		r.id, f.a, r.item, r.revision, f.staff)
	wantErr(t, "a null ingredient", err, "translations_ingredients")
}

func TestOneOpenOneLive(t *testing.T) {
	f := newMigFx(t)
	open := []string{"draft", "checked", "awaiting_approval", "changes_requested"}
	live := []string{"approved", "outdated"}
	for _, pair := range []struct {
		states []string
		index  string
	}{{open, "one_open_translation"}, {live, "one_live_translation"}} {
		for i, first := range pair.states {
			r := f.categoryTr(f.a, first)
			f.mustAdd(r)
			second := r
			second.id, second.state = uuid.New(), pair.states[(i+1)%len(pair.states)]
			wantErr(t, "a second "+second.state+" beside "+first, f.add(second), pair.index)
			other := second
			other.locale, other.name = "hi", ptr("भोजन")
			wantErr(t, "the same in another language", f.add(other), "")
		}
	}

	r := f.categoryTr(f.a, "approved")
	f.mustAdd(r)
	for _, state := range []string{"draft", "superseded", "superseded", "discarded", "discarded"} {
		next := r
		next.id, next.state = uuid.New(), state
		wantErr(t, state+" beside the approved row", f.add(next), "")
	}

	// The same label text of two restaurants is two subjects.
	for _, rid := range []uuid.UUID{f.a, f.b} {
		wantErr(t, "a label of each restaurant", f.add(tr{id: uuid.New(), rid: rid, locale: "kn", subjectType: "price_label_custom", label: ptr("Family pack"), state: "draft"}), "")
	}
}

var states = []string{"draft", "checked", "awaiting_approval", "changes_requested", "approved", "outdated", "superseded", "discarded"}

// TestTranslationTransitions: every pair of states against the list of the plan.
func TestTranslationTransitions(t *testing.T) {
	f := newMigFx(t)
	allowed := map[string][]string{
		"draft":             {"checked", "approved", "discarded"},
		"checked":           {"draft", "approved", "awaiting_approval", "discarded"},
		"awaiting_approval": {"approved", "changes_requested", "checked", "draft"},
		"changes_requested": {"discarded"},
		"approved":          {"outdated", "superseded"},
		"outdated":          {"superseded"},
		"superseded":        {},
		"discarded":         {},
	}
	for _, from := range states {
		for _, to := range states {
			id := f.mustAdd(f.categoryTr(f.a, from))
			_, err := f.one(f.a, `UPDATE translations SET state = $1 WHERE id = $2`, to, id)
			want := "translation_immutable"
			if from == to || slices.Contains(allowed[from], to) {
				want = ""
			}
			wantErr(t, from+" to "+to, err, want)
		}
	}
}

func TestTranslationImmutable(t *testing.T) {
	f := newMigFx(t)
	changes := map[string]string{
		"name":               `name = 'ಬೇರೆ'`,
		"description":        `description = 'ಬೇರೆ'`,
		"ingredients":        `ingredients = ARRAY['ಬೇರೆ']`,
		"portion":            `portion = 'ಬೇರೆ'`,
		"source_sha256":      `source_sha256 = decode(repeat('ee', 32), 'hex')`,
		"source_revision_id": `source_revision_id = (SELECT id FROM menu_item_revisions r WHERE r.item_id <> translations.item_id LIMIT 1)`,
		"content_sha256":     `content_sha256 = decode(repeat('ee', 32), 'hex')`,
		"editors":            `editors = ARRAY[created_by]`,
		"origin":             `origin = 'ai_draft'`,
	}
	for column, set := range changes {
		for _, state := range []string{"awaiting_approval", "approved", "outdated", "changes_requested", "superseded", "discarded", "checked"} {
			id := f.mustAdd(f.itemTr(f.a, state))
			_, err := f.one(f.a, `UPDATE translations SET `+set+` WHERE id = $1`, id)
			wantErr(t, column+" of a "+state+" row", err, "translation_immutable")
		}
		for _, state := range []string{"draft", "checked"} {
			id := f.mustAdd(f.itemTr(f.a, state))
			n, err := f.one(f.a, `UPDATE translations SET state = 'draft', `+set+` WHERE id = $1`, id)
			wantErr(t, column+" of a "+state+" row that stays or returns to draft", err, "")
			if err == nil && n != 1 {
				t.Errorf("%s of a %s row: %d rows", column, state, n)
			}
		}
		r := f.itemTr(f.a, "checked")
		id := f.mustAdd(r)
		_, err := f.one(f.a, `UPDATE translations SET state = 'approved', `+set+` WHERE id = $1`, id)
		wantErr(t, column+" changed by the approval", err, "translation_immutable")
		// Text that was sent never changes (D-11), whatever the state.
		for _, state := range []string{"draft", "checked"} {
			r := f.itemTr(f.a, state)
			r.submitted = true
			id := f.mustAdd(r)
			_, err := f.one(f.a, `UPDATE translations SET state = 'draft', `+set+` WHERE id = $1`, id)
			wantErr(t, column+" of a sent "+state+" row", err, "translation_immutable")
		}
	}

	for column, set := range map[string]string{
		"restaurant_id": `restaurant_id = restaurant_id, id = gen_random_uuid()`,
		"locale":        `locale = 'ta'`,
		"subject":       `item_id = (SELECT id FROM menu_items i WHERE i.id <> translations.item_id LIMIT 1)`,
		"created_by":    `created_by = (SELECT id FROM users u WHERE u.id <> translations.created_by LIMIT 1)`,
		"created_at":    `created_at = now() - interval '1 day'`,
	} {
		id := f.mustAdd(f.itemTr(f.a, "draft"))
		_, err := f.one(f.a, `UPDATE translations SET `+set+` WHERE id = $1`, id)
		wantErr(t, column+" of a draft", err, "translation_immutable")
	}

	r := f.categoryTr(f.a, "checked")
	r.submitted = true
	id := f.mustAdd(r)
	_, err := f.one(f.a, `UPDATE translations SET submitted_at = NULL WHERE id = $1`, id)
	wantErr(t, "submitted_at cleared", err, "translation_immutable")
	_, err = f.one(f.a, `UPDATE translations SET state = 'awaiting_approval', version = version + 1, updated_at = now() WHERE id = $1`, id)
	wantErr(t, "a state change of a sent row", err, "")
}

func TestTranslationIsolation(t *testing.T) {
	f := newMigFx(t)
	id := f.mustAdd(f.categoryTr(f.a, "draft"))
	f.exec(`INSERT INTO restaurant_language_approvers (restaurant_id, locale, approver_kind, set_by) VALUES ($1, 'kn', 'restaurant', $2)`, f.a, f.owner)
	queries := []string{
		`UPDATE translations SET version = version + 1`,
		`UPDATE restaurant_language_approvers SET approver_kind = 'menuly_team'`,
	}
	for _, c := range []struct {
		rid  uuid.UUID
		want int64
	}{{f.b, 0}, {f.a, 1}} {
		err := f.tenant(c.rid, func(ctx context.Context, tx pgx.Tx) error {
			for _, table := range []string{"translations", "restaurant_language_approvers"} {
				var n int64
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
					return err
				}
				if n != c.want {
					t.Errorf("%s: %d rows visible, want %d", table, n, c.want)
				}
			}
			for _, q := range queries {
				tag, err := tx.Exec(ctx, q)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != c.want {
					t.Errorf("%s: %d rows, want %d", q, tag.RowsAffected(), c.want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err := f.one(f.b, `INSERT INTO restaurant_language_approvers (restaurant_id, locale, approver_kind, set_by) VALUES ($1, 'hi', 'restaurant', $2)`, f.a, f.owner)
	wantErr(t, "B inserts an approver of A", err, "42501")
	r := f.categoryTr(f.a, "draft")
	wantErr(t, "B inserts a translation of A", f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error { return f.insert(ctx, tx, r) }), "42501")
	r.rid = f.b
	wantErr(t, "B translates a category of A", f.add(r), "23503")
	_, err = f.one(f.a, `DELETE FROM translations WHERE id = $1`, id)
	wantErr(t, "a delete", err, "42501")
}

func (f *migFx) countLabels(ctx context.Context, tx pgx.Tx) int {
	f.t.Helper()
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM vocab_labels`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// TestVocabUpdatePolicy: only a transaction with app.vocabulary_write changes
// a label, and never an English one (D-114).
func TestVocabUpdatePolicy(t *testing.T) {
	f := newMigFx(t)
	ctx := context.Background()
	const update = `UPDATE vocab_labels SET label = 'ಹಾಲು ೨', reviewed_by = $1, reviewed_at = now()
		WHERE kind = 'allergen' AND code = 'milk' AND locale = $2`
	run := func(scope db.Scope, write bool, sql string, args ...any) (n int64, seen int, err error) {
		err = db.InTenantTx(ctx, f.d.Pools.Tenant, scope, func(tx pgx.Tx) error {
			if write {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.vocabulary_write', 'on', true)`); err != nil {
					return err
				}
			}
			seen = f.countLabels(ctx, tx)
			tag, err := tx.Exec(ctx, sql, args...)
			n = tag.RowsAffected()
			return err
		})
		return n, seen, err
	}
	for name, scope := range map[string]db.Scope{
		"a restaurant transaction": {RestaurantID: f.a, UserID: f.owner},
		"an internal transaction":  {UserID: f.staff, InternalAccess: db.InternalAccessAll},
	} {
		n, seen, err := run(scope, false, update, f.staff, "kn")
		if err != nil || n != 0 || seen != 116 {
			t.Errorf("%s: %d rows changed, %d seen, %v; want 0 changed of 116", name, n, seen, err)
		}
	}
	scope := db.Scope{UserID: f.staff}
	if n, _, err := run(scope, true, update, f.staff, "kn"); err != nil || n != 1 {
		t.Errorf("with app.vocabulary_write: %d rows, %v; want 1", n, err)
	}
	if n, _, err := run(scope, true, update, f.staff, "en"); err != nil || n != 0 {
		t.Errorf("an English label: %d rows, %v; want 0", n, err)
	}
	for what, c := range map[string]struct{ sql, want string }{
		"another column": {`UPDATE vocab_labels SET locale = 'ta' WHERE locale = 'kn'`, "42501"},
		"an insert":      {`INSERT INTO vocab_labels (kind, code, locale, label) VALUES ('allergen', 'milk', 'kn', 'x')`, "42501"},
		"a delete":       {`DELETE FROM vocab_labels`, "42501"},
		"an empty label": {`UPDATE vocab_labels SET label = '' WHERE locale = 'kn'`, "23514"},
		"61 characters":  {`UPDATE vocab_labels SET label = repeat('ಕ', 61) WHERE locale = 'kn'`, "23514"},
	} {
		_, _, err := run(scope, true, c.sql)
		wantErr(t, what, err, c.want)
	}
}

// The draft labels of the plan, kn, hi and ta (D-114).
var drafts = map[string][3]string{
	"dietary veg":                     {"ಸಸ್ಯಾಹಾರ", "शाकाहारी", "சைவம்"},
	"dietary non_veg":                 {"ಮಾಂಸಾಹಾರ", "मांसाहारी", "அசைவம்"},
	"dietary egg":                     {"ಮೊಟ್ಟೆ", "अंडा", "முட்டை"},
	"dietary_attribute jain_friendly": {"ಜೈನರಿಗೆ ಸೂಕ್ತ", "जैन-अनुकूल", "ஜைனர்களுக்கு ஏற்றது"},
	"dietary_attribute vegan":         {"ವೀಗನ್", "वीगन", "வீகன்"},
	"allergen gluten_cereals":         {"ಗ್ಲುಟನ್ (ಧಾನ್ಯಗಳು)", "ग्लूटेन (अनाज)", "குளூட்டன் (தானியங்கள்)"},
	"allergen crustaceans":            {"ಕಠಿಣಚರ್ಮಿಗಳು (ಸೀಗಡಿ, ಏಡಿ)", "क्रस्टेशियन (झींगा, केकड़ा)", "ஓட்டுமீன்கள் (இறால், நண்டு)"},
	"allergen milk":                   {"ಹಾಲು", "दूध", "பால்"},
	"allergen eggs":                   {"ಮೊಟ್ಟೆ", "अंडे", "முட்டை"},
	"allergen fish":                   {"ಮೀನು", "मछली", "மீன்"},
	"allergen peanuts":                {"ಕಡಲೆಕಾಯಿ", "मूंगफली", "வேர்க்கடலை"},
	"allergen tree_nuts":              {"ಮರದ ಬೀಜಗಳು (ಬಾದಾಮಿ, ಗೋಡಂಬಿ)", "मेवे (बादाम, काजू)", "மரக்கொட்டைகள் (பாதாம், முந்திரி)"},
	"allergen soybeans":               {"ಸೋಯಾಬೀನ್", "सोयाबीन", "சோயாபீன்ஸ்"},
	"allergen sulphites":              {"ಸಲ್ಫೈಟ್\u200cಗಳು", "सल्फाइट", "சல்பைட்டுகள்"},
	"price_label half":                {"ಅರ್ಧ", "आधा", "அரை"},
	"price_label full":                {"ಪೂರ್ಣ", "पूरा", "முழு"},
	"price_label regular":             {"ಸಾಮಾನ್ಯ", "सामान्य", "சாதாரண"},
	"price_label large":               {"ದೊಡ್ಡದು", "बड़ा", "பெரியது"},
	"price_label plate":               {"ಪ್ಲೇಟ್", "प्लेट", "பிளேட்"},
	"price_label single":              {"ಸಿಂಗಲ್", "सिंगल", "சிங்கிள்"},
	"price_label double":              {"ಡಬಲ್", "डबल", "டபுள்"},
	"cooking_request less_spicy":      {"ಖಾರ ಕಡಿಮೆ", "तीखा कम", "காரம் குறைவாக"},
	"cooking_request extra_spicy":     {"ಖಾರ ಹೆಚ್ಚು", "ज़्यादा तीखा", "காரம் அதிகமாக"},
	"cooking_request no_onion":        {"ಈರುಳ್ಳಿ ಬೇಡ", "प्याज़ के बिना", "வெங்காயம் வேண்டாம்"},
	"cooking_request no_garlic":       {"ಬೆಳ್ಳುಳ್ಳಿ ಬೇಡ", "लहसुन के बिना", "பூண்டு வேண்டாம்"},
	"cooking_request less_oil":        {"ಎಣ್ಣೆ ಕಡಿಮೆ", "तेल कम", "எண்ணெய் குறைவாக"},
	"cooking_request less_salt":       {"ಉಪ್ಪು ಕಡಿಮೆ", "नमक कम", "உப்பு குறைவாக"},
	"cooking_request no_sugar":        {"ಸಕ್ಕರೆ ಬೇಡ", "चीनी के बिना", "சர்க்கரை வேண்டாம்"},
	"cooking_request no_ice":          {"ಐಸ್ ಬೇಡ", "बर्फ़ के बिना", "ஐஸ் வேண்டாம்"},
}

func TestVocabDraftsSeeded(t *testing.T) {
	f := newMigFx(t)
	rows, err := f.d.Admin.Query(context.Background(), `SELECT kind || ' ' || code, locale, label, reviewed_by IS NULL AND reviewed_at IS NULL FROM vocab_labels WHERE locale <> 'en'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var term, locale, label string
		var draft bool
		if err := rows.Scan(&term, &locale, &label, &draft); err != nil {
			t.Fatal(err)
		}
		n++
		i := slices.Index([]string{"kn", "hi", "ta"}, locale)
		if i < 0 || drafts[term][i] != label {
			t.Errorf("%s %s = %q, want %q", term, locale, label, drafts[term])
		}
		if !draft {
			t.Errorf("%s %s is seeded as reviewed", term, locale)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 87 || len(drafts) != 29 {
		t.Errorf("%d labels of %d terms, want 87 of 29", n, len(drafts))
	}
}

// request creates a review request of rid as the superuser; locale may be nil.
func (f *migFx) request(rid uuid.UUID, locale *string, state string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, locale, sent_at) VALUES ($1, $2, 'Menu', $3, $4, $5, now())`,
		id, rid, state, f.staff, locale)
	return id
}

func (f *migFx) target(rid, request, translation uuid.UUID, decision string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256, decision, comment)
		VALUES ($1, $2, $3, 'item_translation', $4, decode(repeat('cd', 32), 'hex'), $5, CASE WHEN $5 = 'changes_requested' THEN 'Please correct' END)`,
		id, rid, request, translation, decision)
	return id
}

func TestSourceChangedDecisionAllowed(t *testing.T) {
	f := newMigFx(t)
	req := f.request(f.a, ptr("kn"), "sent_to_owner")
	target := f.target(f.a, req, f.mustAdd(f.itemTr(f.a, "awaiting_approval")), "pending")
	n, err := f.one(f.a, `UPDATE review_targets SET decision = 'source_changed', decided_at = now() WHERE id = $1`, target)
	if err != nil || n != 1 {
		t.Fatalf("set aside with source_changed: %d rows, %v", n, err)
	}
	_, err = f.one(f.a, `INSERT INTO review_requests (id, restaurant_id, title, created_by, locale) VALUES ($1, $2, 'Menu', $3, 'en')`, uuid.New(), f.a, f.staff)
	wantErr(t, "a request with locale en", err, "23514")
}

// TestCancelBySQLReopensTranslations: the T8 release cancels a request without
// knowing translations; the database returns the waiting ones to checked.
func TestCancelBySQLReopensTranslations(t *testing.T) {
	f := newMigFx(t)
	req, other := f.request(f.a, ptr("kn"), "sent_to_owner"), f.request(f.a, ptr("kn"), "sent_to_owner")
	waiting := f.mustAdd(f.itemTr(f.a, "awaiting_approval"))
	decided := f.mustAdd(f.itemTr(f.a, "changes_requested"))
	edited := f.mustAdd(f.itemTr(f.a, "draft"))
	elsewhere := f.mustAdd(f.itemTr(f.a, "awaiting_approval"))
	f.target(f.a, req, waiting, "pending")
	f.target(f.a, req, decided, "changes_requested")
	f.target(f.a, req, edited, "pending")
	f.target(f.a, other, elsewhere, "pending")

	n, err := f.one(f.a, `UPDATE review_requests SET state = 'cancelled', closed_at = now() WHERE id = $1`, req)
	if err != nil || n != 1 {
		t.Fatalf("cancel: %d rows, %v", n, err)
	}
	for id, want := range map[uuid.UUID]string{waiting: "checked", decided: "changes_requested", edited: "draft", elsewhere: "awaiting_approval"} {
		var got string
		var version int
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, version FROM translations WHERE id = $1`, id).Scan(&got, &version); err != nil {
			t.Fatal(err)
		}
		wantVersion := 1
		if id == waiting {
			wantVersion = 2
		}
		if got != want || version != wantVersion {
			t.Errorf("translation %s version %d, want %s version %d", got, version, want, wantVersion)
		}
	}
}

// TestTranslationMigrationDownAndUp: the migration reverses to the T8 schema
// with translation approvals and requests present, keeps what T8 holds, and
// applies again.
func TestTranslationMigrationDownAndUp(t *testing.T) {
	f := newMigFx(t)
	req := f.request(f.a, ptr("kn"), "sent_to_owner")
	translation := f.mustAdd(f.itemTr(f.a, "approved"))
	approved := f.target(f.a, req, translation, "pending")
	pending := f.target(f.a, req, f.mustAdd(f.itemTr(f.a, "awaiting_approval")), "pending")
	f.target(f.a, req, f.mustAdd(f.itemTr(f.a, "awaiting_approval")), "changes_requested")
	f.exec(`UPDATE review_targets SET decision = 'source_changed', decided_at = now() WHERE id = $1`, pending)
	approval := uuid.New()
	f.exec(`INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at, channel, review_target_id)
		VALUES ($1, $2, 'item_translation', $3, decode(repeat('cd', 32), 'hex'), $4, 'restaurant_approver', now(), 'in_app_review', $5)`,
		approval, f.a, translation, f.owner, approved)
	f.exec(`UPDATE review_targets SET decision = 'approved', approval_id = $1, decided_at = now() WHERE id = $2`, approval, approved)
	// What T8 holds stays: an item request with an approved target.
	plain := f.request(f.a, nil, "sent_to_owner")
	item := uuid.New()
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'item_revision', $4, decode(repeat('ab', 32), 'hex'))`, item, f.a, plain, f.rev[f.a])
	f.exec(`INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at, channel, review_target_id)
		VALUES ($1, $2, 'item_revision', $3, decode(repeat('ab', 32), 'hex'), $4, 'restaurant_approver', now(), 'in_app_review', $5)`,
		uuid.New(), f.a, f.rev[f.a], f.owner, item)
	f.exec(`UPDATE vocab_labels SET reviewed_by = $1, reviewed_at = now() WHERE locale = 'hi'`, f.staff)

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
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatalf("down: %v", err)
	}
	for what, c := range map[string]struct {
		query string
		want  int
	}{
		"translation tables":           {`SELECT count(*) FROM pg_tables WHERE tablename IN ('translations', 'restaurant_language_approvers')`, 0},
		"locale column":                {`SELECT count(*) FROM information_schema.columns WHERE table_name = 'review_requests' AND column_name = 'locale'`, 0},
		"review requests":              {`SELECT count(*) FROM review_requests`, 1},
		"review targets":               {`SELECT count(*) FROM review_targets`, 1},
		"approvals":                    {`SELECT count(*) FROM approvals WHERE review_target_id IS NOT NULL`, 1},
		"vocabulary terms":             {`SELECT count(*) FROM vocab_terms`, 19},
		"vocabulary labels":            {`SELECT count(*) FROM vocab_labels`, 19},
		"refusing triggers on":         {`SELECT count(*) FROM pg_trigger WHERE tgrelid = 'review_targets'::regclass AND NOT tgisinternal AND tgenabled = 'O'`, 2},
		"row security on vocab_labels": {`SELECT count(*) FROM pg_class WHERE relname = 'vocab_labels' AND (relrowsecurity OR relforcerowsecurity)`, 0},
	} {
		var n int
		if err := f.d.Admin.QueryRow(ctx, c.query).Scan(&n); err != nil || n != c.want {
			t.Errorf("after down, %s: %d, %v; want %d", what, n, err, c.want)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	f.mustAdd(f.categoryTr(f.b, "draft"))
}
