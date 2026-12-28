package content_test

// Tests of migration 00010 (doc 05 §3.3, §3.5): offers, review requests and
// their targets, approvals, the approved-revision rule and the one-approved
// index. They run against MENULY_TEST_DATABASE_URL and are skipped without it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

func wfState(err error) string {
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) {
		return pe.SQLState()
	}
	return ""
}

// wfFx is a test database with two restaurants, each with a menu and a
// category, and a handful of users.
type wfFx struct {
	t                     *testing.T
	d                     *dbtest.DB
	a, b                  uuid.UUID
	owner, manager, other uuid.UUID // restaurant users
	staff, admin          uuid.UUID // internal users
	catOf                 map[uuid.UUID]uuid.UUID
	userSeq               int
}

func newWfFx(t *testing.T) *wfFx {
	t.Helper()
	f := &wfFx{t: t, d: dbtest.New(t), a: uuid.New(), b: uuid.New(), catOf: map[uuid.UUID]uuid.UUID{}}
	f.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'bistro-a', 'Bistro A'), ($2, 'bistro-b', 'Bistro B')`, f.a, f.b)
	f.owner, f.manager, f.other = f.user("restaurant"), f.user("restaurant"), f.user("restaurant")
	f.staff, f.admin = f.user("internal"), f.user("internal")
	for _, rid := range []uuid.UUID{f.a, f.b} {
		menu, cat := uuid.New(), uuid.New()
		f.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid)
		f.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Mains', 1)`, cat, rid, menu)
		f.catOf[rid] = cat
	}
	return f
}

// exec runs one statement as the superuser (RLS does not apply).
func (f *wfFx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *wfFx) user(kind string) uuid.UUID {
	f.t.Helper()
	f.userSeq++
	id := uuid.New()
	f.exec(`INSERT INTO users (id, email, full_name, kind) VALUES ($1, $2, 'Test User', $3)`, id, fmt.Sprintf("user%d@example.test", f.userSeq), kind)
	return id
}

// tenant runs fn in a restaurant transaction as app_tenant.
func (f *wfFx) tenant(rid uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := context.Background()
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// migrator runs statements as app_migrator, the owner of the tables.
func (f *wfFx) migrator(sql string, args ...any) error {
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

// itemSHA is the content hash of the revisions item creates: the hash of their
// content, so a decision that checks the stored hash against the content passes.
var itemSHA = content.Hash(content.ItemContent{NameEN: "Masala Dosa", AllergenState: content.AllergenNotProvided,
	IngredientsEN: []string{}, AllergenCodes: []string{}, Offers: []content.Offer{}})

// item creates an on-request item of rid with one revision per state
// (revision_no 1, 2, …) and, when point is 0 or more, its approved-revision
// pointer at revisions[point]. It runs as the superuser in one transaction, so
// the deferred rule is checked at its commit.
func (f *wfFx) item(rid uuid.UUID, point int, states ...string) (uuid.UUID, []uuid.UUID) {
	f.t.Helper()
	ctx := context.Background()
	item := uuid.New()
	revs := make([]uuid.UUID, len(states))
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`,
		item, rid, f.catOf[rid]); err != nil {
		f.t.Fatal(err)
	}
	for i, s := range states {
		revs[i] = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
			VALUES ($1, $2, $3, $4, 'Masala Dosa', $7, $5, $6)`, revs[i], rid, item, i+1, f.owner, s, itemSHA[:]); err != nil {
			f.t.Fatalf("revision %d in %s: %v", i+1, s, err)
		}
	}
	if point >= 0 {
		if _, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, revs[point], item); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatalf("commit item: %v", err)
	}
	return item, revs
}

func wfWant(t *testing.T, what string, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("%s: unexpected error: %v", what, err)
	case want != "" && err == nil:
		t.Errorf("%s: committed, want an error containing %q", what, want)
	case want != "" && !strings.Contains(err.Error(), want) && wfState(err) != want:
		t.Errorf("%s: error %v, want one containing %q", what, err, want)
	}
}

// TestApprovedRevisionRule (doc 04 invariant 2, doc 06 row T8): at commit,
// every approved_revision_id names an approved revision of the same item.
func TestApprovedRevisionRule(t *testing.T) {
	f := newWfFx(t)
	const rule = "approved_revision_rule"

	t.Run("an UPDATE pointing at a revision that is not approved", func(t *testing.T) {
		for _, state := range []string{"draft", "internal_review", "awaiting_approval", "changes_requested", "discarded", "superseded"} {
			item, revs := f.item(f.a, -1, state)
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, revs[0], item)
				return err
			})
			wfWant(t, "pointer at "+state, err, rule)
		}
	})

	t.Run("an UPDATE pointing at an approved revision of another item", func(t *testing.T) {
		_, other := f.item(f.a, 0, "approved")
		item, _ := f.item(f.a, -1, "draft")
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, other[0], item)
			return err
		})
		wfWant(t, "pointer at another item's revision", err, rule)
	})

	t.Run("an INSERT of an item with a pointer", func(t *testing.T) {
		_, approved := f.item(f.a, 0, "approved")
		_, draft := f.item(f.a, -1, "draft")
		for name, rev := range map[string]uuid.UUID{"approved revision of another item": approved[0], "draft of another item": draft[0]} {
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode, approved_revision_id)
					VALUES ($1, $2, $3, 1, 'on_request', $4)`, uuid.New(), f.a, f.catOf[f.a], rev)
				return err
			})
			wfWant(t, "insert with a pointer at the "+name, err, rule)
		}
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`,
				uuid.New(), f.a, f.catOf[f.a])
			return err
		})
		wfWant(t, "insert without a pointer", err, "")
	})

	t.Run("moving the pointed revision out of approved", func(t *testing.T) {
		for _, to := range []string{"superseded", "discarded"} {
			_, revs := f.item(f.a, 0, "approved")
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = $1 WHERE id = $2`, to, revs[0])
				return err
			})
			wfWant(t, "pointed revision to "+to, err, rule)
		}
	})

	t.Run("a pointer at an approved revision of the item passes", func(t *testing.T) {
		item, revs := f.item(f.a, -1, "approved")
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, revs[0], item)
			return err
		})
		wfWant(t, "pointer at the item's approved revision", err, "")
	})

	t.Run("approve B, supersede A and move the pointer in one transaction", func(t *testing.T) {
		item, revs := f.item(f.a, 0, "approved", "draft")
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			for _, q := range []struct {
				sql string
				arg uuid.UUID
			}{
				{`UPDATE menu_item_revisions SET state = 'superseded' WHERE id = $1`, revs[0]},
				{`UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, revs[1]},
			} {
				if _, err := tx.Exec(ctx, q.sql, q.arg); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, revs[1], item)
			return err
		})
		wfWant(t, "the approval of B", err, "")
		var pointed uuid.UUID
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&pointed); err != nil || pointed != revs[1] {
			t.Errorf("pointer after the approval: %v, %v; want %v", pointed, err, revs[1])
		}
	})

	t.Run("approve B and supersede A without moving the pointer", func(t *testing.T) {
		_, revs := f.item(f.a, 0, "approved", "draft")
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'superseded' WHERE id = $1`, revs[0]); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, revs[1])
			return err
		})
		wfWant(t, "the pointer left at the superseded revision", err, rule)
	})

	t.Run("a revision change on an item that is not pointed passes", func(t *testing.T) {
		_, revs := f.item(f.a, -1, "draft")
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, revs[0])
			return err
		})
		wfWant(t, "submit", err, "")
	})
}

// TestOneApprovedRevisionPerItem: an item has at most one approved revision.
func TestOneApprovedRevisionPerItem(t *testing.T) {
	f := newWfFx(t)
	item, revs := f.item(f.a, 0, "approved", "draft")

	t.Run("a second approved revision inserted", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
				VALUES ($1, $2, $3, 9, 'Second', decode(repeat('ab', 32), 'hex'), $4, 'approved')`, uuid.New(), f.a, item, f.owner)
			return err
		})
		if wfState(err) != "23505" || !strings.Contains(err.Error(), "one_approved_revision_per_item") {
			t.Errorf("second approved revision: %v, want 23505 one_approved_revision_per_item", err)
		}
	})
	t.Run("a draft approved while another revision is", func(t *testing.T) {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, revs[1])
			return err
		})
		if wfState(err) != "23505" || !strings.Contains(err.Error(), "one_approved_revision_per_item") {
			t.Errorf("approving the draft: %v, want 23505 one_approved_revision_per_item", err)
		}
	})
	t.Run("superseded revisions are many, and another item has its own", func(t *testing.T) {
		// f.item commits an item with two superseded revisions and an approved one, pointed at.
		f.item(f.a, 2, "superseded", "superseded", "approved")
	})
}

// TestOfferRowsImmutableAfterDraft: offer rows change only while their
// revision is a draft, as the revision's content does.
func TestOfferRowsImmutableAfterDraft(t *testing.T) {
	f := newWfFx(t)
	_, revs := f.item(f.a, -1, "superseded", "draft")
	closed, draft := revs[0], revs[1]
	entry1, entry2 := uuid.New(), uuid.New()
	const immutable = "revision_content_immutable"

	insert := func(rev, entry uuid.UUID, amount int64) error {
		return f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise) VALUES ($1, $2, $3, $4)`,
				f.a, rev, entry, amount)
			return err
		})
	}
	// app_tenant holds no UPDATE on offers (they are deleted and inserted
	// again), so the trigger is exercised as the table's owner.
	update := func(rev, entry uuid.UUID, amount int64) error {
		return f.migrator(`UPDATE menu_item_revision_offers SET offer_amount_paise = $3 WHERE revision_id = $1 AND price_entry_id = $2`, rev, entry, amount)
	}
	del := func(rev, entry uuid.UUID) error {
		return f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `DELETE FROM menu_item_revision_offers WHERE revision_id = $1 AND price_entry_id = $2`, rev, entry)
			if err == nil && tag.RowsAffected() != 1 {
				return fmt.Errorf("deleted %d rows", tag.RowsAffected())
			}
			return err
		})
	}
	setState := func(state string) {
		t.Helper()
		if err := f.migrator(`UPDATE menu_item_revisions SET state = $2 WHERE id = $1`, draft, state); err != nil {
			t.Fatalf("state %s: %v", state, err)
		}
	}

	wfWant(t, "insert on a draft", insert(draft, entry1, 5000), "")
	wfWant(t, "update on a draft", update(draft, entry1, 4500), "")
	var amount int64
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT offer_amount_paise FROM menu_item_revision_offers WHERE revision_id = $1 AND price_entry_id = $2`, draft, entry1).Scan(&amount); err != nil || amount != 4500 {
		t.Fatalf("offer amount after the update on a draft: %d, %v; want 4500", amount, err)
	}
	wfWant(t, "insert a second on a draft", insert(draft, entry2, 6000), "")
	wfWant(t, "delete on a draft", del(draft, entry2), "")
	wfWant(t, "insert on a superseded revision", insert(closed, entry1, 5000), immutable)

	for _, state := range []string{"awaiting_approval", "changes_requested", "approved", "internal_review"} {
		setState(state)
		wfWant(t, "insert on "+state, insert(draft, entry2, 6000), immutable)
		wfWant(t, "update on "+state, update(draft, entry1, 4000), immutable)
		wfWant(t, "delete on "+state, del(draft, entry1), immutable)
		// Moving an offer row to another revision is refused on both ends.
		err := f.migrator(`UPDATE menu_item_revision_offers SET revision_id = $1 WHERE revision_id = $2`, closed, draft)
		wfWant(t, "move out of "+state, err, immutable)
	}

	// The team returns an internal_review revision to draft: its offers change again.
	setState("draft")
	wfWant(t, "update after the return to draft", update(draft, entry1, 4000), "")
	wfWant(t, "delete after the return to draft", del(draft, entry1), "")
}

// TestApprovalsAppendOnly: app_tenant inserts approvals and never changes or
// removes one; the same holds for the other roles.
func TestApprovalsAppendOnly(t *testing.T) {
	f := newWfFx(t)
	id := uuid.New()
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		return insertApproval(ctx, tx, f.a, id, approvalRow{capacity: "restaurant_approver", channel: "in_app_save_and_approve", approver: f.owner})
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	for _, q := range []string{
		`UPDATE approvals SET approved_at = now() WHERE id = $1`,
		`UPDATE approvals SET target_content_sha256 = decode(repeat('cd', 32), 'hex') WHERE id = $1`,
		`DELETE FROM approvals WHERE id = $1`,
	} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q, id)
			return err
		})
		if wfState(err) != "42501" {
			t.Errorf("%s: %v, want 42501 (no grant)", q, err)
		}
	}
	for _, role := range []string{"app_tenant", "app_platform", "app_readonly", "app_public"} {
		for _, priv := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
			var ok bool
			if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege($1, 'approvals', $2)`, role, priv).Scan(&ok); err != nil {
				t.Fatal(err)
			}
			if ok {
				t.Errorf("%s holds %s on approvals", role, priv)
			}
		}
	}
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM approvals WHERE id = $1`, id).Scan(&n); err != nil || n != 1 {
		t.Errorf("the approval after the refused changes: %d rows, %v", n, err)
	}
}

// approvalRow is the part of an approval that the checks look at; nil
// pointers are NULL.
type approvalRow struct {
	targetType        string
	capacity, channel string
	approver          uuid.UUID
	recordedBy        *uuid.UUID
	method, note      *string
	agreedBy          *uuid.UUID
	agreedAt          *time.Time
}

func insertApproval(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, a approvalRow) error {
	if a.targetType == "" {
		a.targetType = "item_revision"
	}
	_, err := tx.Exec(ctx, `INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity,
			approved_at, channel, recorded_by_user_id, evidence_method, evidence_agreed_by_user_id, evidence_agreed_at, evidence_note)
		VALUES ($1, $2, $3, $4, decode(repeat('ab', 32), 'hex'), $5, $6, now(), $7, $8, $9, $10, $11, $12)`,
		id, rid, a.targetType, uuid.New(), a.approver, a.capacity, a.channel, a.recordedBy, a.method, a.agreedBy, a.agreedAt, a.note)
	return err
}

func ptr[T any](v T) *T { return &v }

// TestApprovalEvidenceCheck is the table of design note 4: evidence columns,
// capacity and channel pairs, and the recorder.
func TestApprovalEvidenceCheck(t *testing.T) {
	f := newWfFx(t)
	when := time.Now().Add(-time.Hour).UTC()
	evidence := func(a approvalRow) approvalRow {
		a.method, a.note, a.agreedBy, a.agreedAt = ptr("whatsapp"), ptr("Agreed by message."), ptr(f.owner), &when
		return a
	}
	external := approvalRow{capacity: "restaurant_approver", channel: "external_recorded", approver: f.owner, recordedBy: ptr(f.staff)}
	onBehalf := approvalRow{capacity: "menuly_on_behalf", channel: "internal_on_behalf", approver: f.staff}
	without := func(a approvalRow, col string) approvalRow {
		switch col {
		case "method":
			a.method = nil
		case "note":
			a.note = nil
		case "agreed_by":
			a.agreedBy = nil
		case "agreed_at":
			a.agreedAt = nil
		}
		return a
	}
	cols := []string{"method", "note", "agreed_by", "agreed_at"}

	type tc struct {
		name string
		row  approvalRow
		ok   bool
	}
	var cases []tc
	for _, base := range []struct {
		name string
		row  approvalRow
	}{{"external_recorded", external}, {"internal_on_behalf", onBehalf}} {
		cases = append(cases, tc{base.name + " with all four evidence columns", evidence(base.row), true})
		cases = append(cases, tc{base.name + " with no evidence", base.row, false})
		for _, c := range cols {
			cases = append(cases, tc{base.name + " without " + c, without(evidence(base.row), c), false})
		}
		two := evidence(base.row)
		two.agreedBy, two.agreedAt = nil, nil
		cases = append(cases, tc{base.name + " with two of four", two, false})
	}
	cases = append(cases,
		tc{"in_app_review with evidence", evidence(approvalRow{capacity: "restaurant_approver", channel: "in_app_review", approver: f.owner}), false},
		tc{"in_app_save_and_approve with evidence", evidence(approvalRow{capacity: "restaurant_approver", channel: "in_app_save_and_approve", approver: f.owner}), false},
		tc{"in_app_review without evidence", approvalRow{capacity: "restaurant_approver", channel: "in_app_review", approver: f.owner}, true},
		tc{"in_app_save_and_approve without evidence", approvalRow{capacity: "restaurant_approver", channel: "in_app_save_and_approve", approver: f.owner}, true},
		// capacity and channel pairs
		tc{"menuly_on_behalf with in_app_review", evidence(approvalRow{capacity: "menuly_on_behalf", channel: "in_app_review", approver: f.staff}), false},
		tc{"menuly_on_behalf with in_app_save_and_approve", approvalRow{capacity: "menuly_on_behalf", channel: "in_app_save_and_approve", approver: f.staff}, false},
		tc{"menuly_on_behalf with external_recorded", evidence(approvalRow{capacity: "menuly_on_behalf", channel: "external_recorded", approver: f.staff, recordedBy: ptr(f.admin)}), false},
		tc{"platform_owner_own_edit with external_recorded", evidence(approvalRow{capacity: "platform_owner_own_edit", channel: "external_recorded", approver: f.staff, recordedBy: ptr(f.admin)}), false},
		tc{"platform_owner_own_edit with in_app_review", approvalRow{capacity: "platform_owner_own_edit", channel: "in_app_review", approver: f.staff}, false},
		tc{"platform_owner_own_edit with internal_on_behalf", evidence(approvalRow{capacity: "platform_owner_own_edit", channel: "internal_on_behalf", approver: f.staff}), false},
		tc{"restaurant_approver with internal_on_behalf", evidence(approvalRow{capacity: "restaurant_approver", channel: "internal_on_behalf", approver: f.owner}), false},
		tc{"menuly_language_approver with in_app_save_and_approve", approvalRow{targetType: "item_translation", capacity: "menuly_language_approver", channel: "in_app_save_and_approve", approver: f.staff}, false},
		tc{"menuly_language_approver with external_recorded", evidence(approvalRow{targetType: "item_translation", capacity: "menuly_language_approver", channel: "external_recorded", approver: f.staff, recordedBy: ptr(f.admin)}), false},
		tc{"menuly_language_approver on an item revision", approvalRow{capacity: "menuly_language_approver", channel: "in_app_review", approver: f.staff}, false},
		tc{"menuly_language_approver on a translation", approvalRow{targetType: "item_translation", capacity: "menuly_language_approver", channel: "in_app_review", approver: f.staff}, true},
		tc{"platform_owner_own_edit without evidence", approvalRow{capacity: "platform_owner_own_edit", channel: "in_app_save_and_approve", approver: f.staff}, true},
		tc{"platform_owner_own_edit with evidence", evidence(approvalRow{capacity: "platform_owner_own_edit", channel: "in_app_save_and_approve", approver: f.staff}), true},
		tc{"platform_owner_own_edit with two of four", func() approvalRow {
			a := evidence(approvalRow{capacity: "platform_owner_own_edit", channel: "in_app_save_and_approve", approver: f.staff})
			a.agreedBy, a.agreedAt = nil, nil
			return a
		}(), false},
		// the recorder
		tc{"external_recorded without a recorder", evidence(approvalRow{capacity: "restaurant_approver", channel: "external_recorded", approver: f.owner}), false},
		tc{"a recorder on in_app_review", approvalRow{capacity: "restaurant_approver", channel: "in_app_review", approver: f.owner, recordedBy: ptr(f.staff)}, false},
		tc{"a recorder on in_app_save_and_approve", approvalRow{capacity: "restaurant_approver", channel: "in_app_save_and_approve", approver: f.owner, recordedBy: ptr(f.staff)}, false},
		tc{"a recorder on internal_on_behalf", evidence(approvalRow{capacity: "menuly_on_behalf", channel: "internal_on_behalf", approver: f.staff, recordedBy: ptr(f.admin)}), false},
		// the note and the method
		tc{"an empty note", func() approvalRow { a := evidence(external); a.note = ptr(""); return a }(), false},
		tc{"a note of 2,000 characters", func() approvalRow { a := evidence(external); a.note = ptr(strings.Repeat("x", 2000)); return a }(), true},
		tc{"a note of 2,001 characters", func() approvalRow { a := evidence(external); a.note = ptr(strings.Repeat("x", 2001)); return a }(), false},
		tc{"a note with surrounding spaces", func() approvalRow { a := evidence(external); a.note = ptr(" Agreed. "); return a }(), false},
		tc{"an unknown method", func() approvalRow { a := evidence(external); a.method = ptr("sms"); return a }(), false},
	)
	for _, m := range []string{"whatsapp", "phone", "in_person", "email"} {
		cases = append(cases, tc{"method " + m, func() approvalRow { a := evidence(external); a.method = ptr(m); return a }(), true})
	}
	cases = append(cases, tc{"an unknown capacity", approvalRow{capacity: "owner", channel: "in_app_review", approver: f.owner}, false},
		tc{"an unknown channel", approvalRow{capacity: "restaurant_approver", channel: "sms", approver: f.owner}, false})

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				return insertApproval(ctx, tx, f.a, uuid.New(), c.row)
			})
			switch {
			case c.ok && err != nil:
				t.Errorf("refused: %v", err)
			case !c.ok && wfState(err) != "23514":
				t.Errorf("error %v, want 23514 (check_violation)", err)
			}
		})
	}
}

// TestRecorderNeverApprover: the recorder of an external approval is never
// its approver, whatever else the row says.
func TestRecorderNeverApprover(t *testing.T) {
	f := newWfFx(t)
	when := time.Now().Add(-time.Hour).UTC()
	row := func(approver uuid.UUID, recorder *uuid.UUID) approvalRow {
		return approvalRow{capacity: "restaurant_approver", channel: "external_recorded", approver: approver, recordedBy: recorder,
			method: ptr("phone"), note: ptr("Agreed on a call."), agreedBy: ptr(approver), agreedAt: &when}
	}
	for _, c := range []struct {
		name string
		row  approvalRow
		ok   bool
	}{
		{"the recorder is the approver", row(f.staff, ptr(f.staff)), false},
		{"the recorder is the approver (a restaurant user)", row(f.owner, ptr(f.owner)), false},
		{"the recorder is another user", row(f.owner, ptr(f.staff)), true},
	} {
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			return insertApproval(ctx, tx, f.a, uuid.New(), c.row)
		})
		switch {
		case c.ok && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case !c.ok && (wfState(err) != "23514" || !strings.Contains(err.Error(), "approvals_recorder_not_approver")):
			t.Errorf("%s: %v, want 23514 approvals_recorder_not_approver", c.name, err)
		}
	}
}

// workflowRows seeds, as the superuser, one review request with one target, one
// approval and (for a revision of the restaurant) one offer, for rid.
func (f *wfFx) workflowRows(rid uuid.UUID) (request, target, approval, revision uuid.UUID) {
	f.t.Helper()
	_, revs := f.item(rid, -1, "draft")
	revision = revs[0]
	request, target, approval = uuid.New(), uuid.New(), uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, created_by, assigned_to) VALUES ($1, $2, 'Menu review', $3, $4)`, request, rid, f.staff, f.staff)
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'item_revision', $4, decode(repeat('ab', 32), 'hex'))`, target, rid, request, revision)
	f.exec(`INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at, channel)
		VALUES ($1, $2, 'item_revision', $3, decode(repeat('ab', 32), 'hex'), $4, 'restaurant_approver', now(), 'in_app_review')`, approval, rid, revision, f.owner)
	f.exec(`INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise) VALUES ($1, $2, $3, 5000)`, rid, revision, uuid.New())
	return
}

// TestReviewRequestsInternalRead: review_requests alone has an internal_read
// policy (doc 05 §2, design note 13).
func TestReviewRequestsInternalRead(t *testing.T) {
	f := newWfFx(t)
	ra, _, _, _ := f.workflowRows(f.a)
	f.workflowRows(f.b)
	f.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, f.staff, f.a)

	read := func(mode string) (requests, others int, requestIDs []uuid.UUID) {
		err := db.InTenantTx(context.Background(), f.d.Pools.Tenant, db.Scope{UserID: f.staff, InternalAccess: mode}, func(tx pgx.Tx) error {
			ctx := context.Background()
			// Control: the same transaction sees restaurants, so the zero
			// counts below are the missing policy, not a missing setting.
			var restaurants int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM restaurants`).Scan(&restaurants); err != nil || restaurants == 0 {
				t.Errorf("%s: the transaction reads %d restaurants, %v; the control is void", mode, restaurants, err)
			}
			rows, err := tx.Query(ctx, `SELECT id FROM review_requests`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					return err
				}
				requestIDs = append(requestIDs, id)
			}
			if err := rows.Err(); err != nil {
				return err
			}
			requests = len(requestIDs)
			for _, table := range []string{"review_targets", "approvals", "menu_item_revision_offers"} {
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
					return err
				}
				others += n
			}
			// The policy is for reading only.
			tag, err := tx.Exec(ctx, `UPDATE review_requests SET title = 'Changed'`)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("%s: an internal read transaction updated %d requests", mode, tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return
	}

	if n, others, _ := read(db.InternalAccessAll); n != 2 || others != 0 {
		t.Errorf("all_restaurants: %d requests and %d rows of other tables, want 2 and 0", n, others)
	}
	if n, others, ids := read(db.InternalAccessAssigned); n != 1 || others != 0 || ids[0] != ra {
		t.Errorf("assigned_restaurants: %d requests (%v) and %d rows of other tables, want only A's request", n, ids, others)
	}
}

// TestContentWorkflowIsolation: a transaction for restaurant B reads and
// writes none of A's rows in the four tables, and cannot point a row of its
// own at one of A's.
func TestContentWorkflowIsolation(t *testing.T) {
	f := newWfFx(t)
	ra, ta, _, rev := f.workflowRows(f.a)
	f.workflowRows(f.b)
	tables := []string{"review_requests", "review_targets", "approvals", "menu_item_revision_offers"}

	err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
		for _, table := range tables {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				t.Errorf("%s: B sees %d rows, want its own 1", table, n)
			}
		}
		for q, id := range map[string]uuid.UUID{
			`UPDATE review_requests SET title = 'Hijacked' WHERE id = $1`:  ra,
			`UPDATE review_targets SET comment = 'Hijacked' WHERE id = $1`: ta,
			`DELETE FROM menu_item_revision_offers WHERE revision_id = $1`: rev,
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

	t.Run("B cannot write a row for A", func(t *testing.T) {
		for _, c := range []struct {
			name, sql string
			args      []any
		}{
			{"request", `INSERT INTO review_requests (id, restaurant_id, title, created_by) VALUES (gen_random_uuid(), $1, 'X', $2)`, []any{f.a, f.owner}},
			{"target", `INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
				VALUES (gen_random_uuid(), $1, $2, 'item_revision', gen_random_uuid(), decode(repeat('ab', 32), 'hex'))`, []any{f.a, ra}},
			{"approval", `INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at, channel)
				VALUES (gen_random_uuid(), $1, 'item_revision', gen_random_uuid(), decode(repeat('ab', 32), 'hex'), $2, 'restaurant_approver', now(), 'in_app_review')`, []any{f.a, f.owner}},
			{"offer", `INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise)
				VALUES ($1, $2, gen_random_uuid(), 100)`, []any{f.a, rev}},
		} {
			err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, c.sql, c.args...)
				return err
			})
			if wfState(err) != "42501" {
				t.Errorf("%s with A's restaurant_id: %v, want 42501 (row-level security)", c.name, err)
			}
		}
	})

	t.Run("B cannot point its rows at A's", func(t *testing.T) {
		for name, q := range map[string]string{
			"target in A's request": `INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
				VALUES (gen_random_uuid(), $1, $2, 'item_revision', gen_random_uuid(), decode(repeat('ab', 32), 'hex'))`,
			"offer on A's revision": `INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise)
				VALUES ($1, $2, gen_random_uuid(), 100)`,
		} {
			err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
				target := ra
				if strings.Contains(q, "menu_item_revision_offers") {
					target = rev
				}
				_, err := tx.Exec(ctx, q, f.b, target)
				return err
			})
			if wfState(err) != "23503" {
				t.Errorf("%s: %v, want 23503 (composite foreign key)", name, err)
			}
		}
	})
}

// TestContentWorkflowGrants: what each role may do with the new tables, and
// that all four tables are under forced row-level security.
func TestContentWorkflowGrants(t *testing.T) {
	f := newWfFx(t)
	want := map[string]map[string]string{ // table -> role -> privileges that must be held (others must not)
		"review_requests":           {"app_tenant": "SELECT INSERT UPDATE", "app_platform": "SELECT INSERT UPDATE", "app_readonly": "SELECT", "app_public": ""},
		"review_targets":            {"app_tenant": "SELECT INSERT UPDATE DELETE", "app_platform": "SELECT INSERT UPDATE DELETE", "app_readonly": "SELECT", "app_public": ""},
		"approvals":                 {"app_tenant": "SELECT INSERT", "app_platform": "SELECT INSERT", "app_readonly": "SELECT", "app_public": ""},
		"menu_item_revision_offers": {"app_tenant": "SELECT INSERT DELETE", "app_platform": "SELECT INSERT DELETE", "app_readonly": "SELECT", "app_public": ""},
	}
	for table, roles := range want {
		for role, held := range roles {
			for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
				var ok bool
				if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege($1, $2, $3)`, role, table, priv).Scan(&ok); err != nil {
					t.Fatal(err)
				}
				if should := strings.Contains(held, priv); ok != should {
					t.Errorf("%s %s on %s: held %v, want %v", role, priv, table, ok, should)
				}
			}
		}
		var enabled, forced bool
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = $1::regclass`, table).Scan(&enabled, &forced); err != nil {
			t.Fatal(err)
		}
		if !enabled || !forced {
			t.Errorf("%s: row-level security enabled %v, forced %v", table, enabled, forced)
		}
		var policies []string
		rows, err := f.d.Admin.Query(context.Background(), `SELECT policyname FROM pg_policies WHERE tablename = $1 ORDER BY policyname`, table)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				t.Fatal(err)
			}
			policies = append(policies, p)
		}
		rows.Close()
		wantPolicies := "migrator_all readonly_read tenant_isolation"
		if table == "review_requests" {
			wantPolicies = "internal_read " + wantPolicies
		}
		// The diner's menu reader reads offers of its own restaurant.
		if table == "menu_item_revision_offers" {
			wantPolicies = "diner_isolation " + wantPolicies
		}
		if got := strings.Join(policies, " "); got != wantPolicies {
			t.Errorf("%s policies %q, want %q", table, got, wantPolicies)
		}
	}
}

// TestContentWorkflowMigrationDownAndUp: the migration reverses to the T7
// schema, keeping the catalog and its data, and applies again.
func TestContentWorkflowMigrationDownAndUp(t *testing.T) {
	f := newWfFx(t)
	f.workflowRows(f.a)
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
	if _, err := provider.DownTo(ctx, 9); err != nil {
		t.Fatalf("down: %v", err)
	}
	var gone int
	if err := f.d.Admin.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('review_requests', 'review_targets', 'approvals', 'menu_item_revision_offers')`).Scan(&gone); err != nil || gone != 0 {
		t.Fatalf("workflow tables after down: %d, %v", gone, err)
	}
	var kept int
	if err := f.d.Admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM menu_item_revisions) + (SELECT count(*) FROM menu_items)
		+ (SELECT count(*) FROM information_schema.columns WHERE table_name = 'menu_item_revisions' AND column_name = 'review_comment')`).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("catalog rows and review_comment after down: %d, %v; want 2 rows and no column", kept, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	f.workflowRows(f.b)
}

// waitBlocked polls pg_stat_activity until a backend waits on a lock while
// running a statement that matches like, or fails when done delivers first
// (the statement was not blocked) or the deadline passes.
func (f *wfFx) waitBlocked(like string, done <-chan error) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			f.t.Fatalf("the statement %q was not blocked by the concurrent transaction (finished with %v)", like, err)
		default:
		}
		var n int
		if err := f.d.Admin.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND lower(query) LIKE $1 AND datname = current_database()`, like).Scan(&n); err != nil {
			f.t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("no backend ran %q while waiting on a lock before the deadline", like)
}

// TestOfferInsertWaitsForConcurrentSubmit: an offer insert that starts while
// another transaction submits the revision waits for it (the trigger reads the
// parent with FOR SHARE), then sees the committed state and is refused. Without
// the lock the insert reads the draft state, commits, and an offer lands on a
// revision that left draft.
func TestOfferInsertWaitsForConcurrentSubmit(t *testing.T) {
	f := newWfFx(t)
	_, revs := f.item(f.a, -1, "draft")
	draft := revs[0]

	submitted, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeRelease() // a failed test must not leave the transaction open
	submitDone := make(chan error, 1)
	go func() {
		submitDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, draft); err != nil {
				return err
			}
			close(submitted)
			<-release
			return nil
		})
	}()
	select {
	case <-submitted:
	case err := <-submitDone:
		t.Fatalf("the submit failed: %v", err)
	}

	insertDone := make(chan error, 1)
	go func() {
		insertDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise) VALUES ($1, $2, $3, 5000)`,
				f.a, draft, uuid.New())
			return err
		})
	}()
	f.waitBlocked("insert into menu_item_revision_offers%", insertDone)

	closeRelease()
	if err := <-submitDone; err != nil {
		t.Fatalf("the submit: %v", err)
	}
	if err := <-insertDone; err == nil || !strings.Contains(err.Error(), "revision_content_immutable") {
		t.Errorf("offer insert after the concurrent submit: %v, want revision_content_immutable", err)
	}
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM menu_item_revision_offers WHERE revision_id = $1`, draft).Scan(&n); err != nil || n != 0 {
		t.Errorf("offers on the submitted revision: %d, %v; want 0", n, err)
	}
}

// TestApprovedRevisionRuleUnderConcurrentSupersede: one transaction points an
// item at an approved revision while another supersedes that revision. Each
// transaction holds an exclusive lock on the row it changed, and the deferred
// rule takes FOR SHARE locks on the rows of both at commit, so the commits
// block each other: Postgres ends the wait with a deadlock (40P01) in one of
// them, or the rule refuses the one that commits second. The two never both
// commit: the item never ends up pointing at a superseded revision.
func TestApprovedRevisionRuleUnderConcurrentSupersede(t *testing.T) {
	f := newWfFx(t)
	item, revs := f.item(f.a, -1, "approved")
	rev := revs[0]

	pointed, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeRelease() // a failed test must not leave the transaction open
	pointDone := make(chan error, 1)
	go func() {
		pointDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, rev, item); err != nil {
				return err
			}
			close(pointed)
			<-release
			return nil
		})
	}()
	select {
	case <-pointed:
	case err := <-pointDone:
		t.Fatalf("the pointer update failed: %v", err)
	}

	supersedeDone := make(chan error, 1)
	go func() {
		supersedeDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'superseded' WHERE id = $1`, rev)
			return err
		})
	}()
	f.waitBlocked("commit", supersedeDone)

	closeRelease()
	errs := []error{<-pointDone, <-supersedeDone}
	if errs[0] != nil && errs[1] != nil {
		t.Logf("both transactions failed: %v; %v", errs[0], errs[1])
	}
	var ok bool
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT i.approved_revision_id IS NULL OR r.state = 'approved'
		FROM menu_items i JOIN menu_item_revisions r ON r.item_id = i.id AND r.id = $2 WHERE i.id = $1`, item, rev).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Errorf("the item points at a revision that is no longer approved (errors: %v; %v)", errs[0], errs[1])
	}
	if errs[0] == nil && errs[1] == nil {
		t.Error("both transactions committed")
	}
	refused := false
	for _, err := range errs {
		if err != nil && (wfState(err) == "40P01" || strings.Contains(err.Error(), "approved_revision_rule")) {
			refused = true
		}
	}
	if !refused {
		t.Errorf("neither error is a deadlock (40P01) or approved_revision_rule: %v; %v", errs[0], errs[1])
	}
}

// TestReviewTargetDeleteOnlyInDraftRequest: the team removes a target while the
// request is a draft; once it is sent (or closed or cancelled) the database
// refuses the delete (migration 00011).
func TestReviewTargetDeleteOnlyInDraftRequest(t *testing.T) {
	f := newWfFx(t)
	for _, state := range []string{"draft", "sent_to_owner", "completed", "partially_completed", "cancelled"} {
		request, target, _, _ := f.workflowRows(f.a)
		f.exec(`UPDATE review_requests SET state = $2 WHERE id = $1`, request, state)
		err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM review_targets WHERE id = $1 AND review_request_id = $2`, target, request)
			return err
		})
		var left int
		if e := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM review_targets WHERE id = $1`, target).Scan(&left); e != nil {
			t.Fatal(e)
		}
		switch {
		case state == "draft" && (err != nil || left != 0):
			t.Errorf("deleting a target of a draft request: %v, %d rows left", err, left)
		case state != "draft" && (wfState(err) != "23514" || left != 1):
			t.Errorf("deleting a target of a %s request: %v, %d rows left; want 23514 and the row kept", state, err, left)
		}
	}
}

// TestReviewTargetUpdateRule: a target is evidence of what the restaurant was
// asked and decided (migration 00012). While the request is a draft only the
// hash may change (the team edits the list, the send freezes it); once it is
// sent a pending target may only be decided, once; a decided target and the
// identity of any target never change. The database refuses the rest, whoever
// issues it.
func TestReviewTargetUpdateRule(t *testing.T) {
	f := newWfFx(t)
	decide := `UPDATE review_targets SET decision = 'changes_requested', comment = 'Fix it.', decided_at = now(), decided_by = $2 WHERE id = $1`
	cases := []struct {
		name, request, decision, sql string
		allowed                      bool
	}{
		{"draft: hash", "draft", "pending", `UPDATE review_targets SET target_content_sha256 = decode(repeat('cd', 32), 'hex') WHERE id = $1 AND $2::uuid IS NOT NULL`, true},
		{"draft: decided", "draft", "pending", decide, false},
		{"sent: decided", "sent_to_owner", "pending", decide, true},
		{"sent: hash", "sent_to_owner", "pending", `UPDATE review_targets SET target_content_sha256 = decode(repeat('cd', 32), 'hex') WHERE id = $1 AND $2::uuid IS NOT NULL`, false},
		{"sent: target moved", "sent_to_owner", "pending", `UPDATE review_targets SET target_id = $2 WHERE id = $1`, false},
		{"sent: decided again", "sent_to_owner", "changes_requested", `UPDATE review_targets SET comment = 'Something else.' WHERE id = $1 AND $2::uuid IS NOT NULL`, false},
		{"sent: back to pending", "sent_to_owner", "changes_requested", `UPDATE review_targets SET decision = 'pending', comment = NULL, decided_at = NULL, decided_by = NULL WHERE id = $1 AND $2::uuid IS NOT NULL`, false},
		{"completed: decision rewritten", "completed", "changes_requested", `UPDATE review_targets SET comment = 'Rewritten.' WHERE id = $1 AND $2::uuid IS NOT NULL`, false},
		{"cancelled: pending decided", "cancelled", "pending", decide, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			request, target, _, _ := f.workflowRows(f.a)
			if c.decision != "pending" { // decided while the request was sent, as the API does
				f.exec(`UPDATE review_requests SET state = 'sent_to_owner' WHERE id = $1`, request)
				f.exec(`UPDATE review_targets SET decision = $2, comment = 'Fix it.', decided_at = now(), decided_by = $3 WHERE id = $1`, target, c.decision, f.owner)
			}
			f.exec(`UPDATE review_requests SET state = $2 WHERE id = $1`, request, c.request)
			var before string
			if err := f.d.Admin.QueryRow(context.Background(), `SELECT row_to_json(t)::text FROM review_targets t WHERE id = $1`, target).Scan(&before); err != nil {
				t.Fatal(err)
			}
			err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, c.sql, target, f.owner)
				return err
			})
			var after string
			if e := f.d.Admin.QueryRow(context.Background(), `SELECT row_to_json(t)::text FROM review_targets t WHERE id = $1`, target).Scan(&after); e != nil {
				t.Fatal(e)
			}
			switch {
			case c.allowed && (err != nil || after == before):
				t.Errorf("allowed update: %v, row changed %v", err, after != before)
			case !c.allowed && (wfState(err) != "23514" || after != before):
				t.Errorf("refused update: %v (want 23514), row changed %v", err, after != before)
			}
		})
	}
}

// TestReviewTargetUpdateMigrationDownAndUp: migration 00012 reverses on its own
// (the trigger and its function are gone, the rows stay) and applies again.
func TestReviewTargetUpdateMigrationDownAndUp(t *testing.T) {
	f := newWfFx(t)
	_, target, _, _ := f.workflowRows(f.a)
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
	present := func() (trigger, function bool) {
		if err := f.d.Admin.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'review_targets_update_rule' AND NOT tgisinternal),
			EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'review_targets_update_rule')`).Scan(&trigger, &function); err != nil {
			t.Fatal(err)
		}
		return
	}
	if tr, fn := present(); !tr || !fn {
		t.Fatalf("after up: trigger %v, function %v", tr, fn)
	}
	var config []string
	if err := f.d.Admin.QueryRow(ctx, `SELECT coalesce(proconfig, '{}') FROM pg_proc WHERE proname = 'review_targets_update_rule'`).Scan(&config); err != nil ||
		!slices.Contains(config, "search_path=pg_catalog, public") {
		t.Errorf("the trigger function's settings %v, %v; want search_path=pg_catalog, public", config, err)
	}
	if _, err := provider.DownTo(ctx, 11); err != nil {
		t.Fatalf("down: %v", err)
	}
	if tr, fn := present(); tr || fn {
		t.Errorf("after down: trigger %v, function %v; want neither", tr, fn)
	}
	var rows int
	if err := f.d.Admin.QueryRow(ctx, `SELECT count(*) FROM review_targets WHERE id = $1`, target).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("down lost the target row: %d, %v", rows, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if tr, fn := present(); !tr || !fn {
		t.Errorf("after up again: trigger %v, function %v", tr, fn)
	}
}

// TestReviewTargetDeleteMigrationDownAndUp: migration 00011 reverses on its own
// (the grant, the trigger and its function are gone, review_targets and its
// rows stay) and applies again.
func TestReviewTargetDeleteMigrationDownAndUp(t *testing.T) {
	f := newWfFx(t)
	_, target, _, _ := f.workflowRows(f.a)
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
	state := func() (grants int, trigger, function bool) {
		for _, role := range []string{"app_tenant", "app_platform"} {
			var ok bool
			if err := f.d.Admin.QueryRow(ctx, `SELECT has_table_privilege($1, 'review_targets', 'DELETE')`, role).Scan(&ok); err != nil {
				t.Fatal(err)
			}
			if ok {
				grants++
			}
		}
		if err := f.d.Admin.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'review_targets_delete_rule' AND NOT tgisinternal),
			EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'review_targets_delete_rule')`).Scan(&trigger, &function); err != nil {
			t.Fatal(err)
		}
		return
	}
	if g, tr, fn := state(); g != 2 || !tr || !fn {
		t.Fatalf("after up: %d DELETE grants, trigger %v, function %v", g, tr, fn)
	}
	var config []string
	if err := f.d.Admin.QueryRow(ctx, `SELECT coalesce(proconfig, '{}') FROM pg_proc WHERE proname = 'review_targets_delete_rule'`).Scan(&config); err != nil ||
		!slices.Contains(config, "search_path=pg_catalog, public") {
		t.Errorf("the trigger function's settings %v, %v; want search_path=pg_catalog, public like the 00010 functions", config, err)
	}
	if _, err := provider.DownTo(ctx, 10); err != nil {
		t.Fatalf("down: %v", err)
	}
	if g, tr, fn := state(); g != 0 || tr || fn {
		t.Errorf("after down: %d DELETE grants, trigger %v, function %v; want none", g, tr, fn)
	}
	var rows int
	if err := f.d.Admin.QueryRow(ctx, `SELECT count(*) FROM review_targets WHERE id = $1`, target).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("down lost the target row: %d, %v", rows, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if g, tr, fn := state(); g != 2 || !tr || !fn {
		t.Errorf("after up again: %d DELETE grants, trigger %v, function %v", g, tr, fn)
	}
}
