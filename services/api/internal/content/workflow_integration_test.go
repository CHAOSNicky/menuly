package content_test

// Tests of the revision workflow (T8 Task 3): submit, return, send, withdraw,
// approve in the app, externally and on the restaurant's behalf, request
// changes. They run against MENULY_TEST_DATABASE_URL and are skipped without
// it. Each call runs in a restaurant transaction with the locks the callers
// take (content.LockForDecision for decisions, the item row for saves).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var t0 = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// apFx is wfFx with the system roles, memberships of the restaurant users and a
// few more internal users: Owner (f.owner), Manager (f.manager), Staff
// (f.other), a removed Manager, a Manager of the other restaurant, and the
// internal users Platform Owner, Menuly Admin A (f.admin), Menuly Admin B.
type apFx struct {
	*wfFx
	removed, foreign      uuid.UUID
	noDietary             bool // saveAndApprove acts without the dietary attribute capability
	platformOwner, adminB uuid.UUID
	roles                 map[string]uuid.UUID
}

func newApFx(t *testing.T) *apFx {
	t.Helper()
	f := &apFx{wfFx: newWfFx(t), roles: map[string]uuid.UUID{}}
	ctx := context.Background()
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := f.d.Admin.Query(ctx, `SELECT key, id FROM roles`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var id uuid.UUID
		if err := rows.Scan(&k, &id); err != nil {
			t.Fatal(err)
		}
		f.roles[k] = id
	}
	rows.Close()
	f.removed, f.foreign = f.user("restaurant"), f.user("restaurant")
	f.platformOwner, f.adminB = f.user("internal"), f.user("internal")
	for _, m := range []struct {
		rid    uuid.UUID
		user   uuid.UUID
		role   string
		status string
	}{
		{f.a, f.owner, "owner", "active"}, {f.a, f.manager, "manager", "active"}, {f.a, f.other, "staff", "active"},
		{f.a, f.removed, "manager", "removed"}, {f.b, f.foreign, "manager", "active"},
	} {
		f.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
			uuid.New(), m.rid, m.user, f.roles[m.role], m.role == "owner", m.status)
	}
	// An active membership belongs to an account that accepted its invitation.
	f.exec(`UPDATE users SET status = 'active' WHERE id = ANY($1)`, []uuid.UUID{f.owner, f.manager, f.other, f.foreign})
	return f
}

// listed adds a listed item of restaurant A with two price entries (7,000 and
// 25,000 paise) and returns it with the entries' IDs.
func (f *apFx) listed() (uuid.UUID, []uuid.UUID) {
	f.t.Helper()
	ctx := context.Background()
	item := uuid.New()
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, 1)`, item, f.a, f.catOf[f.a]); err != nil {
		f.t.Fatal(err)
	}
	var entries []uuid.UUID
	for i, amount := range []int64{7000, 25000} {
		id := uuid.New()
		entries = append(entries, id)
		if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_custom, amount_paise, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, f.a, item, fmt.Sprintf("Size %d", i), amount, i); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatal(err)
	}
	return item, entries
}

// as runs fn in a restaurant transaction of A, with u as the audit actor.
func (f *apFx) as(u uuid.UUID, internal bool, fn func(ctx context.Context, tx pgx.Tx) error) error {
	kind := "restaurant"
	if internal {
		kind = "internal"
	}
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: kind, UserID: u})
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: f.a, UserID: u}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// lockItem takes the item row lock, as the catalog does before a save.
func lockItem(ctx context.Context, tx pgx.Tx, item uuid.UUID) error {
	var id uuid.UUID
	return tx.QueryRow(ctx, `SELECT id FROM menu_items WHERE id = $1 FOR UPDATE`, item).Scan(&id)
}

func valid(t *testing.T, c content.ItemContent) content.ItemContent {
	t.Helper()
	out, err := content.Validate(c)
	if err != nil {
		t.Fatalf("validate %+v: %v", c, err)
	}
	return out
}

// Contents of the tests: plain has no dietary or allergen data (not a change
// from an item without an approved revision), vegContent has.
var (
	plain      = content.ItemContent{NameEN: "Masala Dosa"}
	vegContent = content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: "contains", AllergenCodes: []string{"milk"}}
)

func (f *apFx) draft(item, by uuid.UUID, internal bool, c content.ItemContent) content.Draft {
	f.t.Helper()
	var d content.Draft
	err := f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		var based *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&based); err != nil {
			return err
		}
		var err error
		d, err = content.CreateDraft(ctx, tx, f.a, item, content.Editor{UserID: by, Internal: internal}, valid(f.t, c), based, t0)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (f *apFx) save(item, by uuid.UUID, internal bool, cur content.Draft, c content.ItemContent) content.Draft {
	f.t.Helper()
	var d content.Draft
	err := f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		var err error
		d, err = content.SaveDraft(ctx, tx, f.a, item, content.Editor{UserID: by, Internal: internal}, cur, valid(f.t, c))
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (f *apFx) submit(by uuid.UUID, internal bool, d content.Draft, to string) error {
	return f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
		return content.Submit(ctx, tx, f.a, d.ID, d.Version, to, t0)
	})
}

// awaiting makes a draft by editor and submits it for approval.
func (f *apFx) awaiting(item, editor uuid.UUID, internal bool, c content.ItemContent) content.Draft {
	f.t.Helper()
	d := f.draft(item, editor, internal, c)
	if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
		f.t.Fatal(err)
	}
	return d
}

// decide runs Approve with the locks of a decision.
func (f *apFx) decide(by uuid.UUID, internal bool, in content.ApproveInput, now time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
		if err := content.LockForDecision(ctx, tx, f.a, in.Revision); err != nil {
			return err
		}
		var err error
		id, err = content.Approve(ctx, tx, f.a, in, now)
		return err
	})
	return id, err
}

// review is the in-app approval of an awaiting revision by a restaurant user.
func (f *apFx) review(by uuid.UUID, d content.Draft, dietary bool) (uuid.UUID, error) {
	return f.decide(by, false, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: by, HasDietary: dietary},
		Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelReview}, t0.Add(2*time.Hour))
}

func (f *apFx) onBehalf(by uuid.UUID, d content.Draft, ev *content.Evidence) (uuid.UUID, error) {
	return f.decide(by, true, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: by, Internal: true, HasDietary: true},
		Capacity: content.CapacityOnBehalf, Channel: content.ChannelOnBehalf, Evidence: ev}, t0.Add(2*time.Hour))
}

func (f *apFx) external(recorder, approver uuid.UUID, d content.Draft, ev *content.Evidence) (uuid.UUID, error) {
	return f.decide(recorder, true, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: approver},
		Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelExternal, RecordedBy: &recorder, Evidence: ev}, t0.Add(2*time.Hour))
}

// saveAndApprove saves c into the item's open draft (or a new one) and approves
// it in the same transaction, as Save Changes & Approve does.
func (f *apFx) saveAndApprove(item, by uuid.UUID, internal bool, c content.ItemContent, capacity string, ev *content.Evidence) (content.Draft, uuid.UUID, error) {
	var d content.Draft
	var approval uuid.UUID
	err := f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		e := content.Editor{UserID: by, Internal: internal}
		open, err := content.OpenDraft(ctx, tx, f.a, item)
		if err != nil {
			return err
		}
		if open == nil {
			var based *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&based); err != nil {
				return err
			}
			d, err = content.CreateDraft(ctx, tx, f.a, item, e, valid(f.t, c), based, t0)
		} else {
			d, err = content.SaveDraft(ctx, tx, f.a, item, e, *open, valid(f.t, c))
		}
		if err != nil {
			return err
		}
		approval, err = content.Approve(ctx, tx, f.a, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256,
			Approver: content.Approver{UserID: by, Internal: internal, HasDietary: !f.noDietary}, Capacity: capacity, Channel: content.ChannelSaveAndApprove, Evidence: ev}, t0.Add(time.Hour))
		return err
	})
	return d, approval, err
}

// baseline approves c as the Owner's Save Changes & Approve and returns the
// approved revision.
func (f *apFx) baseline(item uuid.UUID, c content.ItemContent) content.Draft {
	f.t.Helper()
	d, _, err := f.saveAndApprove(item, f.owner, false, c, content.CapacityRestaurantApprover, nil)
	if err != nil {
		f.t.Fatalf("baseline: %v", err)
	}
	return d
}

func (f *apFx) state(rev uuid.UUID) string {
	f.t.Helper()
	var s string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state FROM menu_item_revisions WHERE id = $1`, rev).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *apFx) pointer(item uuid.UUID) *uuid.UUID {
	f.t.Helper()
	var p *uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *apFx) n(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

type approvalRec struct {
	Approver, Target     uuid.UUID
	Capacity, Channel    string
	RecordedBy, AgreedBy *uuid.UUID
	ApprovedAt           time.Time
	AgreedAt             *time.Time
	Hash                 []byte
	Method, Note         *string
	ReviewTarget         *uuid.UUID
}

func (f *apFx) approvals(rev uuid.UUID) []approvalRec {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(), `SELECT approver_user_id, target_id, approver_capacity, channel, recorded_by_user_id,
		evidence_agreed_by_user_id, approved_at, evidence_agreed_at, target_content_sha256, evidence_method, evidence_note, review_target_id
		FROM approvals WHERE target_id = $1 AND target_type = 'item_revision' ORDER BY recorded_at, id`, rev)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []approvalRec
	for rows.Next() {
		var r approvalRec
		if err := rows.Scan(&r.Approver, &r.Target, &r.Capacity, &r.Channel, &r.RecordedBy, &r.AgreedBy, &r.ApprovedAt, &r.AgreedAt, &r.Hash, &r.Method, &r.Note, &r.ReviewTarget); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// events returns the payloads of the audit events called name for the target.
func (f *apFx) events(name string, target uuid.UUID) []map[string]any {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(), `SELECT payload FROM audit_logs WHERE event_name = $1 AND target_id = $2 ORDER BY occurred_at, event_id`, name, target)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var p map[string]any
		if err := rows.Scan(&p); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// wantApp checks that err is an application error of the kind and code.
func wantApp(t *testing.T, what string, err error, kind apperr.Kind, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != kind || ae.Code != code {
		t.Errorf("%s: error %v, want kind %d code %q", what, err, kind, code)
	}
}

// wantField checks that err is a validation error naming field with code.
func wantField(t *testing.T, what string, err error, field, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation || ae.Fields[field] != code {
		t.Errorf("%s: error %v (fields %v), want validation error %s=%s", what, err, fieldsOf(err), field, code)
	}
}

func fieldsOf(err error) map[string]string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Fields
	}
	return nil
}

func (f *apFx) evidence(agreedBy uuid.UUID, at time.Time) *content.Evidence {
	return &content.Evidence{Method: "whatsapp", AgreedBy: agreedBy, AgreedAt: at, Note: "The Owner agreed in a WhatsApp message."}
}

// TestSaveAndApproveByOwner: Save Changes & Approve with no draft and with an
// open draft; the previous approved revision becomes superseded and the pointer
// moves (doc 04 invariant 2).
func TestSaveAndApproveByOwner(t *testing.T) {
	f := newApFx(t)

	t.Run("no draft", func(t *testing.T) {
		item, _ := f.listed()
		d, approval, err := f.saveAndApprove(item, f.owner, false, vegContent, content.CapacityRestaurantApprover, nil)
		if err != nil {
			t.Fatal(err)
		}
		if f.state(d.ID) != "approved" || f.pointer(item) == nil || *f.pointer(item) != d.ID {
			t.Errorf("state %s, pointer %v", f.state(d.ID), f.pointer(item))
		}
		got := f.approvals(d.ID)
		if len(got) != 1 || got[0].Approver != f.owner || got[0].Capacity != "restaurant_approver" || got[0].Channel != "in_app_save_and_approve" ||
			!slices.Equal(got[0].Hash, d.SHA256[:]) || !got[0].ApprovedAt.Equal(t0.Add(time.Hour)) || got[0].Method != nil || got[0].RecordedBy != nil || got[0].ReviewTarget != nil {
			t.Errorf("approval %+v", got)
		}
		if approval == uuid.Nil {
			t.Error("no approval ID")
		}
		states := f.events("revision.state_changed", d.ID)
		if len(states) != 1 || states[0]["from"] != "draft" || states[0]["to"] != "approved" || states[0]["comment_present"] != false {
			t.Errorf("revision.state_changed %v", states)
		}
		rec := f.events("approval.recorded", d.ID)
		if len(rec) != 1 || rec[0]["approval_id"] != approval.String() || rec[0]["channel"] != "in_app_save_and_approve" || rec[0]["approver_capacity"] != "restaurant_approver" ||
			rec[0]["evidence_asset_id"] != nil || rec[0]["evidence_method"] != nil || rec[0]["agreed_by_user_id"] != nil || rec[0]["review_request_id"] != nil ||
			rec[0]["target_content_sha256"] != fmt.Sprintf("%x", d.SHA256) || rec[0]["approver_user_id"] != f.owner.String() {
			t.Errorf("approval.recorded %v", rec)
		}
		for k := range rec[0] {
			if strings.Contains(k, "note") {
				t.Errorf("approval.recorded carries %q: the evidence note stays out of the event", k)
			}
		}
	})

	t.Run("with a draft, superseding the previous revision", func(t *testing.T) {
		item, _ := f.listed()
		first := f.baseline(item, plain)
		draft := f.draft(item, f.manager, false, plain)
		next := plain
		next.DescriptionEN = "With potato."
		draft = f.save(item, f.manager, false, draft, next)
		got, _, err := f.saveAndApprove(item, f.owner, false, next, content.CapacityRestaurantApprover, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != draft.ID {
			t.Errorf("approved revision %s, want the open draft %s", got.ID, draft.ID)
		}
		if f.state(first.ID) != "superseded" || f.state(draft.ID) != "approved" || *f.pointer(item) != draft.ID {
			t.Errorf("states %s, %s; pointer %v", f.state(first.ID), f.state(draft.ID), f.pointer(item))
		}
		if n := f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'approved'`, item); n != 1 {
			t.Errorf("%d approved revisions", n)
		}
		states := f.events("revision.state_changed", first.ID)
		if len(states) != 2 || states[1]["from"] != "approved" || states[1]["to"] != "superseded" {
			t.Errorf("events of the superseded revision %v", states)
		}
	})
}

// TestApproveStaleHashConflicts: an approval names the hash the approver saw;
// another hash is 409 content_changed and writes nothing (Review Focus 1).
func TestApproveStaleHashConflicts(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	stale := d
	stale.SHA256 = content.Hash(content.ItemContent{NameEN: "Plain Dosa", AllergenState: "not_provided", IngredientsEN: []string{}, AllergenCodes: []string{}})
	_, err := f.review(f.owner, stale, true)
	wantApp(t, "stale hash", err, apperr.Conflict, "content_changed")
	_, err = f.onBehalf(f.admin, stale, f.evidence(f.owner, t0.Add(time.Hour)))
	wantApp(t, "stale hash on behalf", err, apperr.Conflict, "content_changed")
	if f.state(d.ID) != "awaiting_approval" || len(f.approvals(d.ID)) != 0 || f.pointer(item) != nil {
		t.Errorf("a refused approval wrote: state %s, approvals %d, pointer %v", f.state(d.ID), len(f.approvals(d.ID)), f.pointer(item))
	}
	if _, err := f.review(f.owner, d, true); err != nil {
		t.Errorf("the right hash is refused: %v", err)
	}
}

// TestDecisionRefusesStoredHashThatDrifted: a decision checks the stored hash
// against the content it loaded (D-11). A revision whose content no longer
// matches its stored hash (a switch-back release saved it, or a direct repair)
// is never approved or sent back, even with the stored hash the client saw.
func TestDecisionRefusesStoredHashThatDrifted(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	// The immutability trigger would refuse this change; replica mode skips triggers.
	f.exec(`SET session_replication_role = replica`)
	f.exec(`UPDATE menu_item_revisions SET name_en = 'Plain Dosa' WHERE id = $1`, d.ID)
	f.exec(`SET session_replication_role = DEFAULT`)
	_, err := f.review(f.owner, d, true)
	var ae *apperr.Error
	if err == nil || errors.As(err, &ae) {
		t.Errorf("approve with a drifted stored hash = %v; want an internal error", err)
	}
	err = f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := content.LockForDecision(ctx, tx, f.a, d.ID); err != nil {
			return err
		}
		return content.RequestChanges(ctx, tx, f.a, d.ID, d.SHA256, content.Approver{UserID: f.owner}, "Fix the name.", nil, t0.Add(time.Hour))
	})
	if err == nil || errors.As(err, &ae) {
		t.Errorf("request changes with a drifted stored hash = %v; want an internal error", err)
	}
	if f.state(d.ID) != "awaiting_approval" || len(f.approvals(d.ID)) != 0 || f.pointer(item) != nil {
		t.Errorf("a refused decision wrote: state %s, approvals %d, pointer %v", f.state(d.ID), len(f.approvals(d.ID)), f.pointer(item))
	}
	// Positive control: with the stored hash matching the content again, the same approval passes.
	f.exec(`SET session_replication_role = replica`)
	f.exec(`UPDATE menu_item_revisions SET name_en = $2 WHERE id = $1`, d.ID, plain.NameEN)
	f.exec(`SET session_replication_role = DEFAULT`)
	if _, err := f.review(f.owner, d, true); err != nil {
		t.Errorf("approval of a matching revision refused: %v", err)
	}
}

// TestApproveWrongStateConflicts: only an awaiting revision is approved in a
// review, and only a draft by Save Changes & Approve.
func TestApproveWrongStateConflicts(t *testing.T) {
	f := newApFx(t)
	for _, state := range []string{"draft", "internal_review", "changes_requested", "approved", "superseded", "discarded"} {
		item, _ := f.listed()
		d := f.draft(item, f.manager, false, plain)
		f.exec(`UPDATE menu_item_revisions SET state = $1 WHERE id = $2`, state, d.ID)
		_, err := f.review(f.owner, d, true)
		wantApp(t, "review of a "+state+" revision", err, apperr.Conflict, "revision_state")
		_, err = f.onBehalf(f.admin, d, f.evidence(f.owner, t0.Add(time.Hour)))
		wantApp(t, "on behalf of a "+state+" revision", err, apperr.Conflict, "revision_state")
		if n := len(f.approvals(d.ID)); n != 0 {
			t.Errorf("%s: %d approvals written", state, n)
		}
	}
	// A revision that already left draft cannot be approved by Save Changes & Approve.
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	err := f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		_, err := content.Approve(ctx, tx, f.a, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: f.owner},
			Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelSaveAndApprove}, t0)
		return err
	})
	wantApp(t, "save and approve of an awaiting revision", err, apperr.Conflict, "revision_state")
}

// TestExternalRecordedApproval: the team records an approval the Manager gave
// outside the app. The Manager is the approver, the internal user the recorder,
// and approved_at is the time the Manager agreed (design note 4).
func TestExternalRecordedApproval(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	ev := f.evidence(f.manager, t0.Add(30*time.Minute))
	ev.AgreedBy = uuid.Nil // the approver is who agreed: the request carries no agreed_by_user_id
	approval, err := f.external(f.admin, f.manager, d, ev)
	if err != nil {
		t.Fatal(err)
	}
	got := f.approvals(d.ID)
	if len(got) != 1 {
		t.Fatalf("approvals %+v", got)
	}
	a := got[0]
	if a.Approver != f.manager || a.RecordedBy == nil || *a.RecordedBy != f.admin || a.Capacity != "restaurant_approver" || a.Channel != "external_recorded" ||
		!a.ApprovedAt.Equal(t0.Add(30*time.Minute)) || a.AgreedAt == nil || !a.AgreedAt.Equal(t0.Add(30*time.Minute)) ||
		a.AgreedBy == nil || *a.AgreedBy != f.manager || a.Method == nil || *a.Method != "whatsapp" || a.Note == nil || *a.Note != ev.Note {
		t.Errorf("approval %+v", a)
	}
	if f.state(d.ID) != "approved" || *f.pointer(item) != d.ID {
		t.Errorf("state %s pointer %v", f.state(d.ID), f.pointer(item))
	}
	rec := f.events("approval.recorded", d.ID)
	if len(rec) != 1 || rec[0]["approval_id"] != approval.String() || rec[0]["recorded_by_user_id"] != f.admin.String() || rec[0]["approver_user_id"] != f.manager.String() ||
		rec[0]["evidence_method"] != "whatsapp" || rec[0]["agreed_by_user_id"] != f.manager.String() || rec[0]["channel"] != "external_recorded" {
		t.Errorf("approval.recorded %v", rec)
	}
	for k := range rec[0] {
		if strings.Contains(k, "note") {
			t.Errorf("approval.recorded carries %q", k)
		}
	}

	t.Run("evidence rules", func(t *testing.T) {
		item, _ := f.listed()
		d := f.awaiting(item, f.manager, false, plain)
		bad := f.evidence(uuid.Nil, t0.Add(-time.Minute)) // before submitted_at
		_, err := f.external(f.admin, f.manager, d, bad)
		wantField(t, "agreed before the submission", err, "evidence.agreed_at", "agreed_at_invalid")
		bad = f.evidence(uuid.Nil, t0.Add(3*time.Hour)) // after the approval's now
		_, err = f.external(f.admin, f.manager, d, bad)
		wantField(t, "agreed in the future", err, "evidence.agreed_at", "agreed_at_invalid")
		bad = f.evidence(uuid.Nil, t0.Add(time.Hour))
		bad.Method, bad.Note = "carrier_pigeon", " "
		_, err = f.external(f.admin, f.manager, d, bad)
		wantField(t, "method", err, "evidence.method", "method_invalid")
		wantField(t, "note", err, "evidence.note", "note_invalid")
		_, err = f.external(f.admin, f.manager, d, nil)
		wantField(t, "no evidence", err, "evidence", "evidence_required")
		if f.state(d.ID) != "awaiting_approval" {
			t.Errorf("a refused approval changed the state to %s", f.state(d.ID))
		}
	})
}

// TestExternalRefusedForDietaryChange: dietary and allergen changes never go
// through an external approval (D-12, Review Focus 3).
func TestExternalRefusedForDietaryChange(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	f.baseline(item, vegContent) // contains milk
	changed := vegContent
	changed.AllergenState, changed.AllergenCodes = "none_confirmed", nil
	d := f.awaiting(item, f.manager, false, changed)
	ev := f.evidence(uuid.Nil, t0.Add(time.Hour))
	_, err := f.external(f.admin, f.manager, d, ev)
	wantField(t, "contains to none_confirmed", err, "evidence", "external_not_allowed_dietary")
	if f.state(d.ID) != "awaiting_approval" {
		t.Errorf("state %s", f.state(d.ID))
	}

	// A name change is not a dietary change: the same recording succeeds.
	item2, _ := f.listed()
	f.baseline(item2, vegContent)
	renamed := vegContent
	renamed.NameEN = "Plain Dosa"
	d2 := f.awaiting(item2, f.manager, false, renamed)
	if _, err := f.external(f.admin, f.manager, d2, ev); err != nil {
		t.Errorf("a name change is refused: %v", err)
	}

	// A first revision that only sets a dietary class counts as a change.
	item3, _ := f.listed()
	d3 := f.awaiting(item3, f.manager, false, content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg"})
	_, err = f.external(f.admin, f.manager, d3, ev)
	wantField(t, "first revision with a class", err, "evidence", "external_not_allowed_dietary")
}

// TestExternalApproverMustBeActiveOwnerOrManager: the named approver is an
// active Owner or Manager of this restaurant.
func TestExternalApproverMustBeActiveOwnerOrManager(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	ev := f.evidence(uuid.Nil, t0.Add(time.Hour))
	for name, u := range map[string]uuid.UUID{"Staff": f.other, "removed Manager": f.removed, "internal user": f.staff,
		"Manager of another restaurant": f.foreign, "unknown user": uuid.New()} {
		_, err := f.external(f.admin, u, d, ev)
		wantField(t, name, err, "approver_user_id", "approver_invalid")
	}
	if f.state(d.ID) != "awaiting_approval" || len(f.approvals(d.ID)) != 0 {
		t.Errorf("a refused approval wrote: state %s", f.state(d.ID))
	}
	for _, u := range []uuid.UUID{f.owner, f.manager} {
		item, _ := f.listed()
		d := f.awaiting(item, f.other, false, plain)
		if _, err := f.external(f.admin, u, d, ev); err != nil {
			t.Errorf("an active Owner or Manager is refused: %v", err)
		}
	}
}

// TestOnBehalfNeedsEvidence: an approval on the restaurant's behalf always
// carries evidence, dietary data included (Review Focus 3).
func TestOnBehalfNeedsEvidence(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	f.baseline(item, vegContent)
	allergen := vegContent
	allergen.AllergenState, allergen.AllergenCodes = "none_confirmed", nil
	name := vegContent
	name.NameEN = "Plain Dosa"
	for what, c := range map[string]content.ItemContent{"an allergen change": allergen, "a name change": name} {
		item, _ := f.listed()
		f.baseline(item, vegContent)
		d := f.awaiting(item, f.manager, false, c)
		_, err := f.onBehalf(f.admin, d, nil)
		wantField(t, what, err, "evidence", "evidence_required")
		if f.state(d.ID) != "awaiting_approval" {
			t.Errorf("%s: state %s", what, f.state(d.ID))
		}
		// With evidence the same approval succeeds, even for the allergen change.
		approval, err := f.onBehalf(f.admin, d, f.evidence(f.owner, t0.Add(time.Hour)))
		if err != nil {
			t.Errorf("%s with evidence: %v", what, err)
			continue
		}
		got := f.approvals(d.ID)
		if len(got) != 1 || got[0].Approver != f.admin || got[0].Capacity != "menuly_on_behalf" || got[0].Channel != "internal_on_behalf" || got[0].RecordedBy != nil ||
			got[0].AgreedBy == nil || *got[0].AgreedBy != f.owner || !got[0].ApprovedAt.Equal(t0.Add(2*time.Hour)) {
			t.Errorf("%s: approval %+v", what, got)
		}
		_ = approval
	}

	t.Run("who agreed and when", func(t *testing.T) {
		item, _ := f.listed()
		d := f.awaiting(item, f.manager, false, plain)
		_, err := f.onBehalf(f.admin, d, f.evidence(f.other, t0.Add(time.Hour))) // Staff
		wantField(t, "Staff agreed", err, "evidence.agreed_by_user_id", "agreed_by_invalid")
		_, err = f.onBehalf(f.admin, d, f.evidence(f.removed, t0.Add(time.Hour)))
		wantField(t, "removed Manager agreed", err, "evidence.agreed_by_user_id", "agreed_by_invalid")
		_, err = f.onBehalf(f.admin, d, f.evidence(f.owner, t0.Add(-time.Hour)))
		wantField(t, "agreed before the submission", err, "evidence.agreed_at", "agreed_at_invalid")
		if _, err := f.onBehalf(f.admin, d, f.evidence(f.manager, t0)); err != nil {
			t.Errorf("agreed at the moment of the submission: %v", err)
		}
	})
}

// TestOnBehalfRefusedForEditor: a Menuly Admin or Platform Owner who edited
// the revision never approves it on the restaurant's behalf (Review Focus 2).
func TestOnBehalfRefusedForEditor(t *testing.T) {
	f := newApFx(t)
	for name, editor := range map[string]uuid.UUID{"Menuly Admin": f.admin, "Platform Owner": f.platformOwner} {
		item, _ := f.listed()
		d := f.awaiting(item, editor, true, plain)
		_, err := f.onBehalf(editor, d, f.evidence(f.owner, t0.Add(time.Hour)))
		wantApp(t, name+" approving own edit", err, apperr.Conflict, "own_edit")
		_, err = f.onBehalf(editor, d, nil)
		wantApp(t, name+" approving own edit without evidence", err, apperr.Conflict, "own_edit")
		if f.state(d.ID) != "awaiting_approval" {
			t.Errorf("%s: state %s", name, f.state(d.ID))
		}
		// Positive control: another internal user approves it.
		other := f.adminB
		if editor == f.adminB {
			other = f.admin
		}
		if _, err := f.onBehalf(other, d, f.evidence(f.owner, t0.Add(time.Hour))); err != nil {
			t.Errorf("%s: another team member is refused: %v", name, err)
		}
	}
	// A second editor counts too.
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	next := plain
	next.PortionEN = "2 pieces"
	d = f.save(item, f.admin, true, d, next)
	if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	_, err := f.onBehalf(f.admin, d, f.evidence(f.owner, t0.Add(time.Hour)))
	wantApp(t, "a later editor", err, apperr.Conflict, "own_edit")
}

// TestExternalRefusedForEditorRecorder: the recorder of an external approval
// is never one of the revision's editors (D-110, Review Focus 2).
func TestExternalRefusedForEditorRecorder(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.admin, true, plain)
	ev := f.evidence(uuid.Nil, t0.Add(time.Hour))
	_, err := f.external(f.admin, f.manager, d, ev)
	wantApp(t, "the editor records", err, apperr.Conflict, "own_edit")
	if f.state(d.ID) != "awaiting_approval" || len(f.approvals(d.ID)) != 0 {
		t.Errorf("state %s", f.state(d.ID))
	}
	// A recorder who is also the named approver is refused by the database
	// check too; the service answers first.
	_, err = f.external(f.manager, f.manager, d, ev)
	wantField(t, "recorder is the approver", err, "approver_user_id", "approver_invalid")
}

// TestExternalOfAdminEditByOtherRecorder: D-110: the team may record the
// Owner's approval of a revision a Menuly Admin edited, when the recorder did
// not edit it.
func TestExternalOfAdminEditByOtherRecorder(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.admin, true, plain)
	if _, err := f.external(f.adminB, f.owner, d, f.evidence(uuid.Nil, t0.Add(time.Hour))); err != nil {
		t.Fatalf("recorded by another team member: %v", err)
	}
	if f.state(d.ID) != "approved" {
		t.Errorf("state %s", f.state(d.ID))
	}
}

// TestEditorsCarryOverAfterChangesRequested: a revision made after changes
// were requested keeps the earlier editors, so neither can approve it on behalf
// or as an own edit (design note 5, Review Focus 2).
func TestEditorsCarryOverAfterChangesRequested(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	n := f.awaiting(item, f.admin, true, plain) // Admin A writes revision n
	err := f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := content.LockForDecision(ctx, tx, f.a, n.ID); err != nil {
			return err
		}
		return content.RequestChanges(ctx, tx, f.a, n.ID, n.SHA256, content.Approver{UserID: f.manager}, "Please check the portion.", nil, t0.Add(time.Hour))
	})
	if err != nil {
		t.Fatal(err)
	}
	// Admin B saves revision n+1.
	var next content.Draft
	revised := plain
	revised.PortionEN = "2 pieces"
	err = f.as(f.adminB, true, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		open, err := content.OpenDraft(ctx, tx, f.a, item)
		if err != nil {
			return err
		}
		if open == nil || open.State != content.StateChangesRequested {
			return fmt.Errorf("open revision %+v, want one with changes requested", open)
		}
		next, err = content.ReviseDraft(ctx, tx, f.a, item, content.Editor{UserID: f.adminB, Internal: true}, *open, valid(t, revised), t0.Add(2*time.Hour))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(next.Editors, []uuid.UUID{f.admin, f.adminB}) {
		t.Errorf("editors %v, want Admin A then Admin B", next.Editors)
	}
	if f.state(n.ID) != "discarded" || f.state(next.ID) != "draft" {
		t.Errorf("states %s, %s", f.state(n.ID), f.state(next.ID))
	}
	// A Platform Owner's own-edit approval of n+1 is refused: they are not its only editor.
	err = f.as(f.platformOwner, true, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		_, err := content.Approve(ctx, tx, f.a, content.ApproveInput{Revision: next.ID, SHA256: next.SHA256, Approver: content.Approver{UserID: f.platformOwner, Internal: true, HasDietary: true},
			Capacity: content.CapacityOwnEdit, Channel: content.ChannelSaveAndApprove}, t0.Add(3*time.Hour))
		return err
	})
	wantApp(t, "own edit of n+1", err, apperr.Conflict, "not_own_edit")

	if err := f.submit(f.manager, false, next, content.StateAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	// Admin A, who wrote n, and Admin B cannot approve n+1 on behalf.
	for name, u := range map[string]uuid.UUID{"Admin A": f.admin, "Admin B": f.adminB} {
		_, err := f.onBehalf(u, next, f.evidence(f.owner, t0.Add(time.Hour)))
		wantApp(t, name+" on behalf of n+1", err, apperr.Conflict, "own_edit")
	}
	// Positive control: the Platform Owner, who edited neither, approves it on behalf.
	if _, err := f.onBehalf(f.platformOwner, next, f.evidence(f.owner, t0.Add(time.Hour))); err != nil {
		t.Errorf("another team member is refused: %v", err)
	}
}

// ownEdit runs the Platform Owner's Save Changes & Approve of c.
func (f *apFx) ownEdit(item uuid.UUID, c content.ItemContent, ev *content.Evidence) (content.Draft, uuid.UUID, error) {
	return f.saveAndApprove(item, f.platformOwner, true, c, content.CapacityOwnEdit, ev)
}

// TestOwnEditOnlyWhenSoleEditor: a Platform Owner approves their own edit
// without evidence when they are the only editor (design note 2).
func TestOwnEditOnlyWhenSoleEditor(t *testing.T) {
	f := newApFx(t)

	item, _ := f.listed()
	d, _, err := f.ownEdit(item, plain, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := f.approvals(d.ID)
	if f.state(d.ID) != "approved" || len(got) != 1 || got[0].Capacity != "platform_owner_own_edit" || got[0].Channel != "in_app_save_and_approve" ||
		got[0].Approver != f.platformOwner || got[0].Method != nil || got[0].RecordedBy != nil {
		t.Errorf("state %s, approvals %+v", f.state(d.ID), got)
	}

	// A Menuly Admin also saved the draft: refused, nothing written.
	item2, _ := f.listed()
	draft := f.draft(item2, f.admin, true, plain)
	next := plain
	next.PortionEN = "2 pieces"
	_, _, err = f.ownEdit(item2, next, nil)
	wantApp(t, "an Admin also edited", err, apperr.Conflict, "not_own_edit")
	if f.state(draft.ID) != "draft" || len(f.approvals(draft.ID)) != 0 {
		t.Errorf("a refused approval wrote: state %s", f.state(draft.ID))
	}
}

// TestOwnEditDietaryNeedsEvidence: an own edit that sets or changes dietary or
// allergen data carries evidence of the restaurant's agreement, with no lower
// bound on the time (design note 2).
func TestOwnEditDietaryNeedsEvidence(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	_, _, err := f.ownEdit(item, vegContent, nil)
	wantField(t, "dietary edit without evidence", err, "evidence", "evidence_required")
	if n := f.n(`SELECT count(*) FROM approvals`); n != 0 {
		t.Errorf("%d approvals written", n)
	}
	// The revision was not approved: the failed transaction rolled the draft back too.
	ev := f.evidence(f.owner, t0.Add(-48*time.Hour)) // long before: no lower bound
	d, _, err := f.ownEdit(item, vegContent, ev)
	if err != nil {
		t.Fatal(err)
	}
	got := f.approvals(d.ID)
	if len(got) != 1 || got[0].Capacity != "platform_owner_own_edit" || got[0].Method == nil || got[0].AgreedBy == nil || *got[0].AgreedBy != f.owner {
		t.Errorf("approval %+v", got)
	}
	item2, _ := f.listed()
	_, _, err = f.ownEdit(item2, vegContent, f.evidence(f.other, t0))
	wantField(t, "Staff agreed", err, "evidence.agreed_by_user_id", "agreed_by_invalid")
	_, _, err = f.ownEdit(item2, vegContent, f.evidence(f.owner, t0.Add(24*time.Hour)))
	wantField(t, "agreed in the future", err, "evidence.agreed_at", "agreed_at_invalid")

	// A restaurant user's Save Changes & Approve never carries evidence.
	item3, _ := f.listed()
	_, _, err = f.saveAndApprove(item3, f.owner, false, plain, content.CapacityRestaurantApprover, f.evidence(f.owner, t0))
	wantField(t, "evidence on an in-app approval", err, "evidence", "evidence_not_allowed")
}

// TestJainVeganNeedsDietaryCapability: approving a revision that sets or
// changes Jain-friendly or Vegan needs the dietary attribute capability (D-16).
func TestJainVeganNeedsDietaryCapability(t *testing.T) {
	f := newApFx(t)
	jain := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", JainFriendly: true}
	vegan := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", Vegan: true}
	for name, c := range map[string]content.ItemContent{"Jain-friendly": jain, "Vegan": vegan} {
		item, _ := f.listed()
		d := f.awaiting(item, f.manager, false, c)
		_, err := f.review(f.owner, d, false)
		wantApp(t, name+" without the capability", err, apperr.Forbidden, "forbidden_capability")
		if f.state(d.ID) != "awaiting_approval" {
			t.Errorf("%s: state %s", name, f.state(d.ID))
		}
		if _, err := f.review(f.owner, d, true); err != nil {
			t.Errorf("%s with the capability: %v", name, err)
		}
	}
	// The same rule binds the internal approvers, on behalf and for an own edit.
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, jain)
	_, err := f.decide(f.admin, true, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: f.admin, Internal: true, HasDietary: false},
		Capacity: content.CapacityOnBehalf, Channel: content.ChannelOnBehalf, Evidence: f.evidence(f.owner, t0.Add(time.Hour))}, t0.Add(2*time.Hour))
	wantApp(t, "on behalf without the capability", err, apperr.Forbidden, "forbidden_capability")
	if f.state(d.ID) != "awaiting_approval" {
		t.Errorf("state %s", f.state(d.ID))
	}
	item, _ = f.listed()
	f.noDietary = true
	_, _, err = f.ownEdit(item, jain, f.evidence(f.owner, t0))
	f.noDietary = false
	wantApp(t, "own edit without the capability", err, apperr.Forbidden, "forbidden_capability")
	if n := f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1`, item); n != 0 {
		t.Errorf("%d revisions written by a refused own edit", n)
	}
	if _, _, err := f.ownEdit(item, jain, f.evidence(f.owner, t0)); err != nil {
		t.Errorf("own edit with the capability: %v", err)
	}

	// Removing the attribute is a change too; leaving it as approved is not.
	item, _ = f.listed()
	f.baseline(item, jain)
	same := jain
	same.PortionEN = "2 pieces"
	d = f.awaiting(item, f.manager, false, same)
	if _, err := f.review(f.owner, d, false); err != nil {
		t.Errorf("Jain-friendly unchanged and no capability: %v", err)
	}
	d2 := f.awaiting(item, f.manager, false, content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", PortionEN: "2 pieces"})
	_, err = f.review(f.owner, d2, false)
	wantApp(t, "removing Jain-friendly without the capability", err, apperr.Forbidden, "forbidden_capability")
}

// TestRequestChangesThenRevise: changes requested store the comment; the next
// save makes revision n+1 from the saved content, based on the old one, which
// is discarded (design note 5, 6).
func TestRequestChangesThenRevise(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.awaiting(item, f.manager, false, plain)
	request := func(by uuid.UUID, internal bool, sha [32]byte, comment string, ev *content.Evidence) error {
		return f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
			if err := content.LockForDecision(ctx, tx, f.a, d.ID); err != nil {
				return err
			}
			return content.RequestChanges(ctx, tx, f.a, d.ID, sha, content.Approver{UserID: by, Internal: internal}, comment, ev, t0.Add(time.Hour))
		})
	}
	wantApp(t, "stale hash", request(f.owner, false, [32]byte{1}, "Fix the name.", nil), apperr.Conflict, "content_changed")
	wantField(t, "no comment", request(f.owner, false, d.SHA256, "  ", nil), "comment", "comment_required")
	wantField(t, "long comment", request(f.owner, false, d.SHA256, strings.Repeat("x", 1001), nil), "comment", "comment_invalid")
	if f.state(d.ID) != "awaiting_approval" {
		t.Fatalf("a refused request changed the state to %s", f.state(d.ID))
	}
	if err := request(f.owner, false, d.SHA256, "  Fix the name.  ", nil); err != nil {
		t.Fatal(err)
	}
	var comment *string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT review_comment FROM menu_item_revisions WHERE id = $1`, d.ID).Scan(&comment); err != nil || comment == nil || *comment != "Fix the name." {
		t.Errorf("review_comment %v (%v)", comment, err)
	}
	states := f.events("revision.state_changed", d.ID)
	if got := states[len(states)-1]; got["from"] != "awaiting_approval" || got["to"] != "changes_requested" || got["comment_present"] != true {
		t.Errorf("revision.state_changed %v", states)
	}
	ev := f.events("review.changes_requested", d.ID)
	if len(ev) != 1 || ev[0]["review_request_id"] != nil || ev[0]["target_type"] != "item_revision" || ev[0]["target_id"] != d.ID.String() {
		t.Errorf("review.changes_requested %v", ev)
	}
	wantApp(t, "a second decision", request(f.owner, false, d.SHA256, "Again.", nil), apperr.Conflict, "revision_state")

	var next content.Draft
	revised := plain
	revised.NameEN = "Plain Dosa"
	err := f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		open, err := content.OpenDraft(ctx, tx, f.a, item)
		if err != nil {
			return err
		}
		if open == nil || open.ID != d.ID || open.State != content.StateChangesRequested {
			return fmt.Errorf("open revision %+v, want %s with changes requested", open, d.ID)
		}
		next, err = content.ReviseDraft(ctx, tx, f.a, item, content.Editor{UserID: f.owner}, *open, valid(t, revised), t0.Add(2*time.Hour))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.state(d.ID) != "discarded" || f.state(next.ID) != "draft" || next.RevisionNo != 2 || next.Version != 1 {
		t.Errorf("states %s, %s; revision_no %d", f.state(d.ID), f.state(next.ID), next.RevisionNo)
	}
	var based *uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT based_on_revision_id FROM menu_item_revisions WHERE id = $1`, next.ID).Scan(&based); err != nil || based == nil || *based != d.ID {
		t.Errorf("based_on_revision_id %v (%v), want the changes_requested revision", based, err)
	}
	if !slices.Equal(next.Editors, []uuid.UUID{f.manager, f.owner}) {
		t.Errorf("editors %v", next.Editors)
	}
	if next.Content.NameEN != "Plain Dosa" || next.SHA256 != content.Hash(valid(t, revised)) {
		t.Errorf("content %+v", next.Content)
	}
	created := f.events("revision.created", next.ID)
	if len(created) != 1 || created[0]["based_on_revision_id"] != d.ID.String() || created[0]["revision_no"] != float64(2) {
		t.Errorf("revision.created %v", created)
	}
	disc := f.events("revision.state_changed", d.ID)
	if got := disc[len(disc)-1]; got["from"] != "changes_requested" || got["to"] != "discarded" {
		t.Errorf("revision.state_changed %v", disc)
	}

	t.Run("on behalf needs evidence and an editor does not decide", func(t *testing.T) {
		item, _ := f.listed()
		d := f.awaiting(item, f.admin, true, plain)
		req := func(by uuid.UUID, ev *content.Evidence) error {
			return f.as(by, true, func(ctx context.Context, tx pgx.Tx) error {
				if err := content.LockForDecision(ctx, tx, f.a, d.ID); err != nil {
					return err
				}
				return content.RequestChanges(ctx, tx, f.a, d.ID, d.SHA256, content.Approver{UserID: by, Internal: true}, "Not this one.", ev, t0.Add(time.Hour))
			})
		}
		wantField(t, "no evidence", req(f.adminB, nil), "evidence", "evidence_required")
		wantApp(t, "the editor", req(f.admin, f.evidence(f.owner, t0.Add(30*time.Minute))), apperr.Conflict, "own_edit")
		wantField(t, "Staff agreed", req(f.adminB, f.evidence(f.other, t0.Add(30*time.Minute))), "evidence.agreed_by_user_id", "agreed_by_invalid")
		if err := req(f.adminB, f.evidence(f.owner, t0.Add(30*time.Minute))); err != nil {
			t.Errorf("another team member with evidence: %v", err)
		}
		if f.state(d.ID) != "changes_requested" {
			t.Errorf("state %s", f.state(d.ID))
		}
	})
}

// TestSubmitByManager: a draft goes to awaiting_approval with submitted_at, or
// to internal review without it.
func TestSubmitByManager(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	var state string
	var submitted *time.Time
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, submitted_at FROM menu_item_revisions WHERE id = $1`, d.ID).Scan(&state, &submitted); err != nil {
		t.Fatal(err)
	}
	if state != "awaiting_approval" || submitted == nil || !submitted.Equal(t0) {
		t.Errorf("state %s, submitted_at %v", state, submitted)
	}
	ev := f.events("revision.state_changed", d.ID)
	if len(ev) != 1 || ev[0]["from"] != "draft" || ev[0]["to"] != "awaiting_approval" || ev[0]["comment_present"] != false {
		t.Errorf("revision.state_changed %v", ev)
	}
	wantApp(t, "a second submit", f.submit(f.manager, false, d, content.StateAwaitingApproval), apperr.Conflict, "revision_state")
	err := f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
		_, err := content.SaveDraft(ctx, tx, f.a, item, content.Editor{UserID: f.manager}, d, valid(t, content.ItemContent{NameEN: "Plain Dosa"}))
		return err
	})
	if !errors.Is(err, content.ErrStale) {
		t.Errorf("a save after the submit: %v, want ErrStale", err)
	}
}

// TestSubmitStaleVersionConflicts: a submit carries the draft's version.
func TestSubmitStaleVersionConflicts(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	next := plain
	next.PortionEN = "2 pieces"
	f.save(item, f.owner, false, d, next) // version 2
	err := f.submit(f.manager, false, d, content.StateAwaitingApproval)
	wantApp(t, "stale submit", err, apperr.Conflict, "version_conflict")
	if !errors.Is(err, content.ErrVersionConflict) {
		t.Errorf("error %v does not match content.ErrVersionConflict", err)
	}
	if f.state(d.ID) != "draft" {
		t.Errorf("state %s", f.state(d.ID))
	}
	d.Version = 2
	if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
		t.Errorf("the current version is refused: %v", err)
	}
}

// open adds a listed item with one open revision in state, by the Manager.
func (f *apFx) open(state string) (uuid.UUID, content.Draft) {
	f.t.Helper()
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	if state != "draft" {
		f.exec(`UPDATE menu_item_revisions SET state = $1, submitted_at = CASE WHEN $1 = 'awaiting_approval' THEN $2::timestamptz END WHERE id = $3`, state, t0, d.ID)
	}
	return item, d
}

// TestWithdraw: restaurant users withdraw draft and changes_requested
// revisions; the team withdraws any open one; neither while the revision is a
// pending target of a sent review request.
func TestWithdraw(t *testing.T) {
	f := newApFx(t)
	withdraw := func(by uuid.UUID, internal bool, rev uuid.UUID) error {
		return f.as(by, internal, func(ctx context.Context, tx pgx.Tx) error {
			return content.Withdraw(ctx, tx, f.a, rev, content.Editor{UserID: by, Internal: internal})
		})
	}
	open := []string{"draft", "internal_review", "awaiting_approval", "changes_requested"}
	for _, state := range open {
		_, d := f.open(state)
		err := withdraw(f.owner, false, d.ID)
		if state == "draft" || state == "changes_requested" {
			if err != nil || f.state(d.ID) != "discarded" {
				t.Errorf("restaurant user withdrawing %s: %v, state %s", state, err, f.state(d.ID))
			}
		} else {
			wantApp(t, "restaurant user withdrawing "+state, err, apperr.Conflict, "revision_state")
			if f.state(d.ID) != state {
				t.Errorf("a refused withdraw changed %s to %s", state, f.state(d.ID))
			}
		}
		_, d = f.open(state)
		if err := withdraw(f.admin, true, d.ID); err != nil || f.state(d.ID) != "discarded" {
			t.Errorf("team withdrawing %s: %v, state %s", state, err, f.state(d.ID))
		}
		ev := f.events("revision.state_changed", d.ID)
		if len(ev) != 1 || ev[0]["from"] != state || ev[0]["to"] != "discarded" {
			t.Errorf("revision.state_changed %v", ev)
		}
	}
	for _, state := range []string{"approved", "superseded", "discarded"} {
		item, _ := f.listed()
		d := f.draft(item, f.manager, false, plain)
		f.exec(`UPDATE menu_item_revisions SET state = $1 WHERE id = $2`, state, d.ID)
		wantApp(t, "withdrawing "+state, withdraw(f.admin, true, d.ID), apperr.Conflict, "revision_state")
	}

	// While a sent request holds the revision as a pending target, nobody withdraws it.
	_, d := f.open("awaiting_approval")
	req, target := uuid.New(), uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, sent_at, target_count, pending_count)
		VALUES ($1, $2, 'Weekly review', 'sent_to_owner', $3, $4, 1, 1)`, req, f.a, f.admin, t0)
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'item_revision', $4, $5)`, target, f.a, req, d.ID, d.SHA256[:])
	wantApp(t, "team withdrawing a pending target", withdraw(f.admin, true, d.ID), apperr.Conflict, "in_open_review")
	_, d2 := f.open("draft")
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'item_revision', $4, $5)`, uuid.New(), f.a, req, d2.ID, d2.SHA256[:])
	wantApp(t, "restaurant user withdrawing a pending target", withdraw(f.owner, false, d2.ID), apperr.Conflict, "in_open_review")
	if f.state(d.ID) != "awaiting_approval" || f.state(d2.ID) != "draft" {
		t.Errorf("states %s, %s", f.state(d.ID), f.state(d2.ID))
	}
	// A cancelled request holds nothing (positive control).
	f.exec(`UPDATE review_requests SET state = 'cancelled', closed_at = $2 WHERE id = $1`, req, t0)
	if err := withdraw(f.admin, true, d.ID); err != nil || f.state(d.ID) != "discarded" {
		t.Errorf("withdrawing after the request was cancelled: %v, state %s", err, f.state(d.ID))
	}
}

// TestInternalReviewReturnAndSend: the team puts a draft into internal review,
// returns it to draft with an optional comment, or sends it to the restaurant.
func TestInternalReviewReturnAndSend(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	if err := f.submit(f.admin, true, d, content.StateInternalReview); err != nil {
		t.Fatal(err)
	}
	row := func() (state string, submitted *time.Time, comment *string) {
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, submitted_at, review_comment FROM menu_item_revisions WHERE id = $1`, d.ID).Scan(&state, &submitted, &comment); err != nil {
			t.Fatal(err)
		}
		return
	}
	if s, sub, _ := row(); s != "internal_review" || sub != nil {
		t.Errorf("state %s, submitted_at %v: internal review does not submit", s, sub)
	}
	ret := func(comment string) error {
		return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error { return content.Return(ctx, tx, f.a, d.ID, comment) })
	}
	send := func() error {
		return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error { return content.Send(ctx, tx, f.a, d.ID, t0.Add(time.Hour)) })
	}
	wantField(t, "a control character", ret("bad\x00comment"), "comment", "comment_invalid")
	wantField(t, "a long comment", ret(strings.Repeat("x", 1001)), "comment", "comment_invalid")
	if err := ret("  Add the portion size. "); err != nil {
		t.Fatal(err)
	}
	if s, _, c := row(); s != "draft" || c == nil || *c != "Add the portion size." {
		t.Errorf("state %s, comment %v", s, c)
	}
	ev := f.events("revision.state_changed", d.ID)
	if got := ev[len(ev)-1]; got["from"] != "internal_review" || got["to"] != "draft" || got["comment_present"] != true {
		t.Errorf("revision.state_changed %v", ev)
	}
	wantApp(t, "return of a draft", ret(""), apperr.Conflict, "revision_state")
	wantApp(t, "send of a draft", send(), apperr.Conflict, "revision_state")

	if err := f.submit(f.admin, true, d, content.StateInternalReview); err != nil {
		t.Fatal(err)
	}
	if err := ret(""); err != nil { // the comment is optional
		t.Fatal(err)
	}
	if s, _, c := row(); s != "draft" || c != nil {
		t.Errorf("state %s, comment %v: a return without a comment clears it", s, c)
	}
	if err := f.submit(f.admin, true, d, content.StateInternalReview); err != nil {
		t.Fatal(err)
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if s, sub, _ := row(); s != "awaiting_approval" || sub == nil || !sub.Equal(t0.Add(time.Hour)) {
		t.Errorf("state %s, submitted_at %v", s, sub)
	}
	ev = f.events("revision.state_changed", d.ID)
	if got := ev[len(ev)-1]; got["from"] != "internal_review" || got["to"] != "awaiting_approval" {
		t.Errorf("revision.state_changed %v", ev)
	}
}

// TestConcurrentApprovalsLeaveOneApproved (Review Focus 4): approvals of one
// revision at once, and saves with approval at once, are serialized by the
// item lock. Exactly one approved revision is pointed to, the others are
// superseded, and the approved_revision_rule trigger never fires or deadlocks.
func TestConcurrentApprovalsLeaveOneApproved(t *testing.T) {
	type result struct {
		who int
		err error
	}
	run := func(t *testing.T, n int, work func(i int) error) []result {
		t.Helper()
		start := make(chan struct{})
		results := make(chan result, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				// The sentinel: whatever happens, the goroutine reports, so the
				// test fails instead of hanging.
				res := result{who: i, err: errors.New("the goroutine did not finish")}
				defer func() { results <- res; wg.Done() }()
				<-start
				res.err = work(i)
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		var out []result
		for r := range results {
			out = append(out, r)
		}
		return out
	}

	t.Run("approvals of one revision", func(t *testing.T) {
		f := newApFx(t)
		item, _ := f.listed()
		first := f.baseline(item, plain)
		d := f.awaiting(item, f.other, false, content.ItemContent{NameEN: "Plain Dosa"})
		res := run(t, 6, func(i int) error {
			by := f.owner
			if i%2 == 1 {
				by = f.manager
			}
			_, err := f.review(by, d, true)
			return err
		})
		won := 0
		for _, r := range res {
			if r.err == nil {
				won++
			} else {
				var ae *apperr.Error
				if !errors.As(r.err, &ae) || ae.Kind != apperr.Conflict || (ae.Code != "revision_state" && ae.Code != "content_changed") {
					t.Errorf("goroutine %d: %v, want 409 revision_state or content_changed (a deadlock or the trigger is a failure)", r.who, r.err)
				}
			}
		}
		if won != 1 {
			t.Errorf("%d approvals won, want 1", won)
		}
		if f.state(d.ID) != "approved" || f.state(first.ID) != "superseded" || *f.pointer(item) != d.ID || len(f.approvals(d.ID)) != 1 {
			t.Errorf("states %s, %s; pointer %v; approvals %d", f.state(d.ID), f.state(first.ID), f.pointer(item), len(f.approvals(d.ID)))
		}
	})

	t.Run("saves with approval", func(t *testing.T) {
		f := newApFx(t)
		item, _ := f.listed()
		const n = 5
		res := run(t, n, func(i int) error {
			c := plain
			c.PortionEN = fmt.Sprintf("%d pieces", i+1)
			_, _, err := f.saveAndApprove(item, f.owner, false, c, content.CapacityRestaurantApprover, nil)
			return err
		})
		for _, r := range res {
			if r.err != nil {
				t.Errorf("goroutine %d: %v", r.who, r.err)
			}
		}
		if got := f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1`, item); got != n {
			t.Errorf("%d revisions, want %d", got, n)
		}
		if got := f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'approved'`, item); got != 1 {
			t.Errorf("%d approved revisions, want 1", got)
		}
		if got := f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'superseded'`, item); got != n-1 {
			t.Errorf("%d superseded revisions, want %d", got, n-1)
		}
		if got := f.n(`SELECT count(*) FROM menu_items i JOIN menu_item_revisions r ON r.id = i.approved_revision_id WHERE i.id = $1 AND r.state = 'approved'`, item); got != 1 {
			t.Error("the item does not point at its approved revision")
		}
	})
}

// TestDraftOffersPersist: offers and their validity window are saved with the
// draft, replaced when they change, and part of the hash (D-20).
func TestDraftOffersPersist(t *testing.T) {
	f := newApFx(t)
	item, entries := f.listed()
	from, to := t0.Add(24*time.Hour), t0.Add(48*time.Hour)
	c := plain
	c.Offers = []content.Offer{{PriceEntryID: entries[1], AmountPaise: 20000}, {PriceEntryID: entries[0], AmountPaise: 6000}}
	c.OfferValidFrom, c.OfferValidTo = &from, &to
	d := f.draft(item, f.manager, false, c)
	var open *content.Draft
	read := func() {
		err := f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			open, err = content.OpenDraft(ctx, tx, f.a, item)
			return err
		})
		if err != nil || open == nil {
			t.Fatalf("open draft %v, %v", open, err)
		}
	}
	read()
	want := valid(t, c)
	if len(open.Content.Offers) != 2 || open.Content.Offers[0] != want.Offers[0] || open.Content.Offers[1] != want.Offers[1] ||
		open.Content.OfferValidFrom == nil || !open.Content.OfferValidFrom.Equal(from) || open.Content.OfferValidTo == nil || !open.Content.OfferValidTo.Equal(to) ||
		open.SHA256 != content.Hash(want) || d.SHA256 != open.SHA256 {
		t.Errorf("open draft %+v", open)
	}
	drafts := map[uuid.UUID]content.Draft{}
	if err := f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		drafts, err = content.OpenDrafts(ctx, tx, f.a)
		return err
	}); err != nil || len(drafts[item].Content.Offers) != 2 || drafts[item].Content.OfferValidTo == nil {
		t.Errorf("the menu read's drafts %+v (%v)", drafts[item], err)
	}

	// A save that changes one offer replaces the rows; a save that drops them and the dates clears them.
	c2 := c
	c2.Offers = []content.Offer{{PriceEntryID: entries[0], AmountPaise: 5500}}
	d = f.save(item, f.owner, false, d, c2)
	read()
	if len(open.Content.Offers) != 1 || open.Content.Offers[0].AmountPaise != 5500 || open.Version != 2 {
		t.Errorf("after the change: %+v", open.Content.Offers)
	}
	saved := f.events("revision.saved", d.ID)
	if len(saved) != 1 || !slices.Equal(toStrings(saved[0]["fields_changed"]), []string{"offers"}) {
		t.Errorf("revision.saved %v", saved)
	}
	d = f.save(item, f.owner, false, d, plain)
	read()
	if len(open.Content.Offers) != 0 || open.Content.OfferValidFrom != nil || open.Content.OfferValidTo != nil || open.SHA256 != content.Hash(valid(t, plain)) {
		t.Errorf("after clearing: %+v", open)
	}
	if n := f.n(`SELECT count(*) FROM menu_item_revision_offers WHERE revision_id = $1`, d.ID); n != 0 {
		t.Errorf("%d offer rows left", n)
	}
	created := f.events("revision.created", d.ID)
	if len(created) != 1 || !slices.Contains(toStrings(created[0]["fields_present"]), "offers") {
		t.Errorf("revision.created %v", created)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// TestReviseDraftOfAnotherStateIsStale: a revision that does not have changes
// requested any more cannot be revised; the catalog turns ErrStale into a 409.
func TestReviseDraftOfAnotherStateIsStale(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	d.State = content.StateChangesRequested // what a stale reader believes
	err := f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		_, err := content.ReviseDraft(ctx, tx, f.a, item, content.Editor{UserID: f.manager}, d, valid(t, plain), t0)
		return err
	})
	if !errors.Is(err, content.ErrStale) {
		t.Errorf("error %v, want ErrStale", err)
	}
	if f.state(d.ID) != "draft" || f.n(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1`, item) != 1 {
		t.Errorf("a refused revise wrote: state %s", f.state(d.ID))
	}
}
