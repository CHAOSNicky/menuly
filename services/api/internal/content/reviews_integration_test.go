package content_test

// Tests of review requests (T8 Task 5, design notes 7, 9 and 13): create,
// edit, send, decide per target, cancel, the queue read and the locks around
// all of them. They run against MENULY_TEST_DATABASE_URL and are skipped without
// it. Each call runs in a restaurant transaction as the caller of the service.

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

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// rvFx is apFx with an active Menuly Admin who may be an assignee and the
// helpers of review requests.
type rvFx struct {
	*apFx
	support uuid.UUID
}

func newRvFx(t *testing.T) *rvFx {
	t.Helper()
	f := &rvFx{apFx: newApFx(t)}
	f.support = f.user("internal")
	for user, role := range map[uuid.UUID]string{f.admin: "menuly_admin", f.platformOwner: "platform_owner", f.adminB: "menuly_admin", f.support: "support"} {
		f.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, user, f.roles[role])
	}
	f.exec(`UPDATE users SET status = 'active'`)
	return f
}

// target is a new item with a revision by the Manager in state: draft,
// internal_review or awaiting_approval.
func (f *rvFx) target(state string) content.Draft {
	f.t.Helper()
	item, _ := f.listed()
	d := f.draft(item, f.manager, false, plain)
	switch state {
	case "draft":
	case "internal_review":
		if err := f.submit(f.admin, true, d, content.StateInternalReview); err != nil {
			f.t.Fatal(err)
		}
	case "awaiting_approval":
		if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
			f.t.Fatal(err)
		}
	default:
		f.t.Fatalf("target in state %s", state)
	}
	return d
}

func (f *rvFx) create(by uuid.UUID, title string, assignee *uuid.UUID, revs ...uuid.UUID) (content.ReviewRequest, error) {
	var out content.ReviewRequest
	err := f.as(by, true, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = content.CreateReview(ctx, tx, f.a, by, title, assignee, revs)
		return err
	})
	return out, err
}

func (f *rvFx) mustCreate(title string, revs ...uuid.UUID) content.ReviewRequest {
	f.t.Helper()
	r, err := f.create(f.admin, title, nil, revs...)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *rvFx) update(id uuid.UUID, version int32, p content.ReviewPatch) (content.ReviewRequest, error) {
	var out content.ReviewRequest
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = content.UpdateReview(ctx, tx, f.a, id, version, p)
		return err
	})
	return out, err
}

func (f *rvFx) send(r content.ReviewRequest, now time.Time) ([]uuid.UUID, error) {
	var to []uuid.UUID
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		to, err = content.SendReview(ctx, tx, f.a, r.ID, r.Version, now)
		return err
	})
	return to, err
}

// mustSend sends the request as it is now (its current version).
func (f *rvFx) mustSend(r content.ReviewRequest, now time.Time) []uuid.UUID {
	f.t.Helper()
	r.Version = f.row(r.ID).Version
	to, err := f.send(r, now)
	if err != nil {
		f.t.Fatal(err)
	}
	return to
}

func (f *rvFx) cancel(id uuid.UUID, now time.Time) error {
	return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		return content.CancelReview(ctx, tx, f.a, id, f.row(id).Version, now)
	})
}

// decide decides the request as the Owner in the app, or with a different
// approver and evidence.
func (f *rvFx) decideAs(by content.Approver, ev *content.Evidence, id uuid.UUID, ds []content.Decision, now time.Time) ([]content.ChangesNotice, error) {
	var notices []content.ChangesNotice
	err := f.as(by.UserID, by.Internal, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		notices, err = content.DecideReview(ctx, tx, f.a, id, by, ev, ds, now)
		return err
	})
	return notices, err
}

func (f *rvFx) ownerApprover() content.Approver {
	return content.Approver{UserID: f.owner, HasDietary: true}
}

func (f *rvFx) decideAsOwner(id uuid.UUID, ds []content.Decision, now time.Time) ([]content.ChangesNotice, error) {
	return f.decideAs(f.ownerApprover(), nil, id, ds, now)
}

func (f *rvFx) approve(request uuid.UUID, d content.Draft) content.Decision {
	return content.Decision{TargetID: f.targetID(request, d.ID), Decision: "approved", SHA256: d.SHA256}
}

func (f *rvFx) changes(request uuid.UUID, d content.Draft, comment string) content.Decision {
	return content.Decision{TargetID: f.targetID(request, d.ID), Decision: "changes_requested", SHA256: d.SHA256, Comment: comment}
}

func (f *rvFx) targetID(request, rev uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id FROM review_targets WHERE review_request_id = $1 AND target_id = $2`, request, rev).Scan(&id); err != nil {
		f.t.Fatalf("target of %s: %v", rev, err)
	}
	return id
}

type reviewRow struct {
	State                              string
	Title                              string
	Version                            int32
	Target, Pending, Approved, Changes int32
	AssignedTo                         *uuid.UUID
	SentAt, FirstViewedAt, ClosedAt    *time.Time
}

func (f *rvFx) row(id uuid.UUID) reviewRow {
	f.t.Helper()
	var r reviewRow
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, title, version, target_count, pending_count, approved_count, changes_requested_count,
		assigned_to, sent_at, first_viewed_at, closed_at FROM review_requests WHERE id = $1`, id).
		Scan(&r.State, &r.Title, &r.Version, &r.Target, &r.Pending, &r.Approved, &r.Changes, &r.AssignedTo, &r.SentAt, &r.FirstViewedAt, &r.ClosedAt); err != nil {
		f.t.Fatalf("review request %s: %v", id, err)
	}
	return r
}

type targetRow struct {
	Decision   string
	Comment    *string
	Approval   *uuid.UUID
	DecidedBy  *uuid.UUID
	DecidedAt  *time.Time
	Hash       []byte
	TargetType string
}

func (f *rvFx) targetRow(request, rev uuid.UUID) targetRow {
	f.t.Helper()
	var r targetRow
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT decision, comment, approval_id, decided_by, decided_at, target_content_sha256, target_type
		FROM review_targets WHERE review_request_id = $1 AND target_id = $2`, request, rev).
		Scan(&r.Decision, &r.Comment, &r.Approval, &r.DecidedBy, &r.DecidedAt, &r.Hash, &r.TargetType); err != nil {
		f.t.Fatalf("target of %s: %v", rev, err)
	}
	return r
}

// countsMatchTargets checks, for every review request, that the five counts are
// what its targets say (design note 7, TestQueueCountsMatchTargets).
func (f *rvFx) countsMatchTargets() {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(), `SELECT r.id, r.state, r.target_count, r.pending_count, r.approved_count, r.changes_requested_count,
		r.archived_count, count(t.id), count(t.id) FILTER (WHERE t.decision = 'pending'), count(t.id) FILTER (WHERE t.decision = 'approved'),
		count(t.id) FILTER (WHERE t.decision = 'changes_requested'), count(t.id) FILTER (WHERE t.decision = 'item_archived')
		FROM review_requests r LEFT JOIN review_targets t ON t.review_request_id = r.id GROUP BY r.id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var state string
		var c, t [5]int32
		if err := rows.Scan(&id, &state, &c[0], &c[1], &c[2], &c[3], &c[4], &t[0], &t[1], &t[2], &t[3], &t[4]); err != nil {
			f.t.Fatal(err)
		}
		if c != t {
			f.t.Errorf("review request %s (%s): counts target/pending/approved/changes/archived %v, its targets say %v", id, state, c, t)
		}
		if (state == "completed" || state == "partially_completed") && c[1] != 0 {
			f.t.Errorf("review request %s is %s with %d pending targets", id, state, c[1])
		}
		if state == "sent_to_owner" && c[1] == 0 {
			f.t.Errorf("review request %s is sent_to_owner with no pending target", id)
		}
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	// A pending target of a sent request is always an awaiting_approval revision:
	// nothing decided or withdrew it behind the request's back.
	if n := f.n(`SELECT count(*) FROM review_targets t JOIN review_requests r ON r.id = t.review_request_id
		JOIN menu_item_revisions v ON v.id = t.target_id
		WHERE r.state = 'sent_to_owner' AND t.decision = 'pending' AND v.state <> 'awaiting_approval'`); n != 0 {
		f.t.Errorf("%d pending targets of sent requests are not awaiting approval", n)
	}
}

func hashFlip(sum [32]byte) [32]byte {
	sum[0] ^= 0xff
	return sum
}

// TestReviewLifecycle: a request with draft targets is created, sent (each draft
// or internal-review target moves to awaiting approval with submitted_at and its
// hash is frozen) and decided to the end (design notes 7 and 9).
func TestReviewLifecycle(t *testing.T) {
	f := newRvFx(t)
	a, b, c := f.target("draft"), f.target("internal_review"), f.target("awaiting_approval")

	assignee := f.admin
	r, err := f.create(f.admin, "  Weekly menu review  ", &assignee, a.ID, b.ID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.State != "draft" || r.Title != "Weekly menu review" || r.AssignedTo == nil || *r.AssignedTo != f.admin || r.Version != 1 ||
		r.TargetCount != 3 || r.PendingCount != 3 || r.ApprovedCount != 0 || r.ChangesRequestedCount != 0 || r.SentAt != nil {
		t.Errorf("created request %+v", r)
	}
	if ev := f.events("review_request.created", r.ID); len(ev) != 1 || ev[0]["target_count"] != float64(3) || fmt.Sprint(ev[0]["target_types"]) != "map[item_revision:3]" {
		t.Errorf("review_request.created %v", ev)
	}
	for rev, want := range map[uuid.UUID]string{a.ID: "draft", b.ID: "internal_review", c.ID: "awaiting_approval"} {
		if got := f.state(rev); got != want {
			t.Errorf("creating the request moved %s to %s", want, got)
		}
	}
	// A request that is not sent decides nothing and asks nobody.
	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, c)}, t0.Add(time.Hour)); err == nil {
		t.Error("a decision on a draft request was accepted")
	} else {
		wantApp(t, "decision on a draft request", err, apperr.Conflict, "review_closed")
	}

	sentAt := t0.Add(time.Hour)
	to := f.mustSend(r, sentAt)
	want := []uuid.UUID{f.owner, f.manager}
	slices.SortFunc(want, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	if !slices.Equal(to, want) {
		t.Errorf("recipients %v, want the Owner and the Manager %v (not Staff, not the removed Manager)", to, want)
	}
	row := f.row(r.ID)
	if row.State != "sent_to_owner" || row.SentAt == nil || !row.SentAt.Equal(sentAt) || row.Pending != 3 || row.Version != 2 {
		t.Errorf("sent request %+v", row)
	}
	for _, d := range []content.Draft{a, b, c} {
		if f.state(d.ID) != "awaiting_approval" {
			t.Errorf("revision %s is %s after the send", d.ID, f.state(d.ID))
		}
		if tr := f.targetRow(r.ID, d.ID); tr.Decision != "pending" || !slices.Equal(tr.Hash, d.SHA256[:]) {
			t.Errorf("target of %s: %+v; want pending with the revision's hash frozen", d.ID, tr)
		}
	}
	var submitted []time.Time
	for _, d := range []content.Draft{a, b, c} {
		var s time.Time
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT submitted_at FROM menu_item_revisions WHERE id = $1`, d.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		submitted = append(submitted, s)
	}
	if !submitted[0].Equal(sentAt) || !submitted[1].Equal(sentAt) || !submitted[2].Equal(t0) {
		t.Errorf("submitted_at %v: moved targets get the send time, a target already awaiting keeps its own", submitted)
	}
	if ev := f.events("review_request.sent", r.ID); len(ev) != 1 || ev[0]["target_count"] != float64(3) || ev[0]["notify_channel"] != "email" {
		t.Errorf("review_request.sent %v", ev)
	}
	for _, d := range []content.Draft{a, b} {
		if ev := f.events("revision.state_changed", d.ID); len(ev) == 0 || ev[len(ev)-1]["to"] != "awaiting_approval" {
			t.Errorf("revision.state_changed of %s: %v", d.ID, ev)
		}
	}
	f.countsMatchTargets()

	decidedAt := t0.Add(2 * time.Hour)
	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b), f.approve(r.ID, c)}, decidedAt); err != nil {
		t.Fatal(err)
	}
	row = f.row(r.ID)
	if row.State != "completed" || row.ClosedAt == nil || !row.ClosedAt.Equal(decidedAt) || row.Pending != 0 || row.Approved != 3 || row.Changes != 0 {
		t.Errorf("completed request %+v", row)
	}
	for _, d := range []content.Draft{a, b, c} {
		tr := f.targetRow(r.ID, d.ID)
		recs := f.approvals(d.ID)
		if f.state(d.ID) != "approved" || tr.Decision != "approved" || tr.Approval == nil || tr.DecidedBy == nil || *tr.DecidedBy != f.owner ||
			tr.DecidedAt == nil || !tr.DecidedAt.Equal(decidedAt) || len(recs) != 1 || recs[0].ReviewTarget == nil || *recs[0].ReviewTarget != f.targetID(r.ID, d.ID) ||
			recs[0].Channel != "in_app_review" || recs[0].Capacity != "restaurant_approver" {
			t.Errorf("revision %s: state %s, target %+v, approvals %+v", d.ID, f.state(d.ID), tr, recs)
		}
		ev := f.events("approval.recorded", d.ID)
		if len(ev) != 1 || ev[0]["review_request_id"] != r.ID.String() || ev[0]["seconds_since_sent"] != float64(3600) {
			t.Errorf("approval.recorded of %s: %v", d.ID, ev)
		}
	}
	if ev := f.events("review_request.closed", r.ID); len(ev) != 1 || ev[0]["state"] != "completed" || ev[0]["approved_count"] != float64(3) ||
		ev[0]["changes_requested_count"] != float64(0) || ev[0]["pending_count"] != float64(0) || ev[0]["duration_s"] != float64(3600) {
		t.Errorf("review_request.closed %v", ev)
	}
	f.countsMatchTargets()
	_, err = f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a)}, decidedAt)
	wantApp(t, "decision on a completed request", err, apperr.Conflict, "review_closed")
}

// TestPartialCompletion: some targets approved and some sent back close the
// request as partially_completed; a request with undecided targets stays open
// (design note 7). The editors to email are those of the revision other than the
// decider.
func TestPartialCompletion(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID)
	f.mustSend(r, t0.Add(time.Hour))

	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a)}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	row := f.row(r.ID)
	if row.State != "sent_to_owner" || row.Pending != 1 || row.Approved != 1 || row.ClosedAt != nil {
		t.Errorf("after one of two decisions: %+v", row)
	}
	if len(f.events("review_request.closed", r.ID)) != 0 {
		t.Error("an open request recorded review_request.closed")
	}

	notices, err := f.decideAsOwner(r.ID, []content.Decision{f.changes(r.ID, b, "  Please add the portion size. ")}, t0.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	row = f.row(r.ID)
	if row.State != "partially_completed" || row.Pending != 0 || row.Approved != 1 || row.Changes != 1 || row.ClosedAt == nil {
		t.Errorf("partially completed request %+v", row)
	}
	tr := f.targetRow(r.ID, b.ID)
	if tr.Decision != "changes_requested" || tr.Comment == nil || *tr.Comment != "Please add the portion size." || tr.Approval != nil || tr.DecidedBy == nil || *tr.DecidedBy != f.owner {
		t.Errorf("target with changes requested: %+v", tr)
	}
	if f.state(b.ID) != "changes_requested" || f.n(`SELECT count(*) FROM menu_item_revisions WHERE id = $1 AND review_comment = 'Please add the portion size.'`, b.ID) != 1 {
		t.Errorf("revision b is %s", f.state(b.ID))
	}
	if len(notices) != 1 || notices[0].Revision != b.ID || !slices.Equal(notices[0].Users, []uuid.UUID{f.manager}) {
		t.Errorf("notices %+v, want the editor of b (the Manager) once", notices)
	}
	if ev := f.events("review.changes_requested", b.ID); len(ev) != 1 || ev[0]["review_request_id"] != r.ID.String() || ev[0]["seconds_since_sent"] != float64(7200) || ev[0]["on_behalf"] != false {
		t.Errorf("review.changes_requested %v", ev)
	}
	if ev := f.events("review_request.closed", r.ID); len(ev) != 1 || ev[0]["state"] != "partially_completed" || ev[0]["approved_count"] != float64(1) ||
		ev[0]["changes_requested_count"] != float64(1) || ev[0]["duration_s"] != float64(7200) {
		t.Errorf("review_request.closed %v", ev)
	}
	f.countsMatchTargets()

	// The decider is not told about their own request: a Manager who edited the
	// revision and sends it back has nobody to email.
	c := f.target("awaiting_approval")
	r2 := f.mustCreate("Second review", c.ID)
	f.mustSend(r2, t0.Add(time.Hour))
	notices, err = f.decideAs(content.Approver{UserID: f.manager}, nil, r2.ID, []content.Decision{f.changes(r2.ID, c, "Needs a photo.")}, t0.Add(2*time.Hour))
	if err != nil || len(notices) != 0 {
		t.Errorf("a decider who is the only editor: notices %+v, %v", notices, err)
	}
	if f.row(r2.ID).State != "partially_completed" {
		t.Errorf("a request whose only target got changes requested is %s, want partially_completed", f.row(r2.ID).State)
	}
}

// TestDecisionOnChangedTargetConflicts (Review Focus 1): a decision that names
// another hash than the target's, or a target a second approval already
// decided, is a 409 and nothing of the batch is written.
func TestDecisionOnChangedTargetConflicts(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID)
	f.mustSend(r, t0.Add(time.Hour))
	untouched := func(what string) {
		t.Helper()
		row := f.row(r.ID)
		if row.State != "sent_to_owner" || row.Pending != 2 || f.state(a.ID) != "awaiting_approval" || f.state(b.ID) != "awaiting_approval" ||
			f.n(`SELECT count(*) FROM approvals`) != 0 || f.targetRow(r.ID, a.ID).Decision != "pending" {
			t.Errorf("%s: a refused batch changed something: %+v", what, row)
		}
	}

	da := f.approve(r.ID, a)
	db := f.approve(r.ID, b)
	db.SHA256 = hashFlip(b.SHA256)
	_, err := f.decideAsOwner(r.ID, []content.Decision{da, db}, t0.Add(2*time.Hour))
	wantApp(t, "another hash", err, apperr.Conflict, "content_changed")
	untouched("another hash")

	// The hash frozen at send differs from the revision's now: never approve it.
	// Migration 00012 refuses this change; replica mode skips its trigger.
	f.exec(`SET session_replication_role = replica`)
	f.exec(`UPDATE review_targets SET target_content_sha256 = decode(repeat('ab', 32), 'hex') WHERE id = $1`, f.targetID(r.ID, b.ID))
	f.exec(`SET session_replication_role = DEFAULT`)
	_, err = f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b)}, t0.Add(2*time.Hour))
	wantApp(t, "frozen hash differs", err, apperr.Conflict, "content_changed")
	untouched("frozen hash differs")
	f.exec(`SET session_replication_role = replica`)
	f.exec(`UPDATE review_targets SET target_content_sha256 = $2 WHERE id = $1`, f.targetID(r.ID, b.ID), b.SHA256[:])
	f.exec(`SET session_replication_role = DEFAULT`)

	// A second approval lands first: the in-app approval of a, outside the request.
	if _, err := f.review(f.manager, a, true); err != nil {
		t.Fatal(err)
	}
	_, err = f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b)}, t0.Add(3*time.Hour))
	wantApp(t, "target decided by a second approval", err, apperr.Conflict, "target_decided")
	if f.state(b.ID) != "awaiting_approval" || f.targetRow(r.ID, b.ID).Decision != "pending" || len(f.approvals(b.ID)) != 0 {
		t.Error("the refused batch approved the other target")
	}
	f.countsMatchTargets()
}

// TestDecisionsAreAtomic: one invalid decision of a batch writes nothing.
func TestDecisionsAreAtomic(t *testing.T) {
	f := newRvFx(t)
	a, b, c := f.target("awaiting_approval"), f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID, c.ID)
	f.mustSend(r, t0.Add(time.Hour))
	foreign := f.target("awaiting_approval")
	other := f.mustCreate("Another request", foreign.ID)
	f.mustSend(other, t0.Add(time.Hour))

	cases := []struct {
		name  string
		ds    []content.Decision
		check func(error)
	}{
		{"changes requested without a comment", []content.Decision{f.approve(r.ID, a), f.changes(r.ID, b, "  ")}, func(err error) {
			wantField(t, "comment", err, "decisions[1].comment", "comment_required")
		}},
		{"comment with a control character", []content.Decision{f.approve(r.ID, a), f.changes(r.ID, b, "bad\x00comment")}, func(err error) {
			wantField(t, "comment", err, "decisions[1].comment", "comment_invalid")
		}},
		{"unknown decision", []content.Decision{f.approve(r.ID, a), {TargetID: f.targetID(r.ID, b.ID), Decision: "maybe", SHA256: b.SHA256}}, func(err error) {
			wantField(t, "decision", err, "decisions[1].decision", "decision_invalid")
		}},
		{"target of another request", []content.Decision{f.approve(r.ID, a), f.approve(other.ID, foreign)}, func(err error) {
			wantField(t, "target", err, "decisions[1].target_id", "target_unknown")
		}},
		{"target that does not exist", []content.Decision{f.approve(r.ID, a), {TargetID: uuid.New(), Decision: "approved", SHA256: b.SHA256}}, func(err error) {
			wantField(t, "target", err, "decisions[1].target_id", "target_unknown")
		}},
		{"the same target twice", []content.Decision{f.approve(r.ID, a), f.approve(r.ID, a)}, func(err error) {
			wantField(t, "target", err, "decisions[1].target_id", "target_duplicate")
		}},
		{"no decision", nil, func(err error) { wantField(t, "decisions", err, "decisions", "decisions_required") }},
		{"a stale hash after valid decisions", []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b), {TargetID: f.targetID(r.ID, c.ID), Decision: "approved", SHA256: hashFlip(c.SHA256)}}, func(err error) {
			wantApp(t, "stale hash", err, apperr.Conflict, "content_changed")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.decideAsOwner(r.ID, tc.ds, t0.Add(2*time.Hour))
			if err == nil {
				t.Fatal("the batch was accepted")
			}
			tc.check(err)
			row := f.row(r.ID)
			if row.State != "sent_to_owner" || row.Pending != 3 || row.Approved != 0 || row.Changes != 0 {
				t.Errorf("request after a refused batch: %+v", row)
			}
			for _, d := range []content.Draft{a, b, c} {
				if f.state(d.ID) != "awaiting_approval" || len(f.approvals(d.ID)) != 0 || f.targetRow(r.ID, d.ID).Decision != "pending" {
					t.Errorf("revision %s: %s, %d approvals: a refused batch wrote something", d.ID, f.state(d.ID), len(f.approvals(d.ID)))
				}
			}
			for _, name := range []string{"approval.recorded", "review.changes_requested", "review_request.closed"} {
				if n := f.n(`SELECT count(*) FROM audit_logs WHERE event_name = $1`, name); n != 0 {
					t.Errorf("a refused batch recorded %d %s events", n, name)
				}
			}
		})
	}
	f.countsMatchTargets()
}

// TestApproveOutsideRequestDecidesTarget (design note 7): approving or
// requesting changes on a revision that is a pending target of a sent request,
// without naming the request, decides the target and closes the request when
// nothing is pending. A cancelled request holds nothing.
func TestApproveOutsideRequestDecidesTarget(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID)
	f.mustSend(r, t0.Add(time.Hour))

	if _, err := f.review(f.owner, a, true); err != nil {
		t.Fatal(err)
	}
	tr := f.targetRow(r.ID, a.ID)
	recs := f.approvals(a.ID)
	if tr.Decision != "approved" || tr.Approval == nil || len(recs) != 1 || recs[0].ReviewTarget == nil || *recs[0].ReviewTarget != f.targetID(r.ID, a.ID) {
		t.Errorf("approved outside: target %+v, approvals %+v", tr, recs)
	}
	if row := f.row(r.ID); row.State != "sent_to_owner" || row.Pending != 1 || row.Approved != 1 {
		t.Errorf("request after one outside approval: %+v", row)
	}
	if ev := f.events("approval.recorded", a.ID); len(ev) != 1 || ev[0]["review_request_id"] != r.ID.String() || ev[0]["seconds_since_sent"] == nil {
		t.Errorf("approval.recorded: %v", ev)
	}

	// Request changes outside the request: the same path, the request closes partially.
	err := f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := content.LockForDecision(ctx, tx, f.a, b.ID); err != nil {
			return err
		}
		return content.RequestChanges(ctx, tx, f.a, b.ID, b.SHA256, content.Approver{UserID: f.owner}, "Please add the portion.", nil, t0.Add(3*time.Hour))
	})
	if err != nil {
		t.Fatal(err)
	}
	if tr := f.targetRow(r.ID, b.ID); tr.Decision != "changes_requested" || tr.Comment == nil || *tr.Comment != "Please add the portion." {
		t.Errorf("changes requested outside: target %+v", tr)
	}
	if row := f.row(r.ID); row.State != "partially_completed" || row.Pending != 0 || row.Changes != 1 || row.Approved != 1 {
		t.Errorf("request after both: %+v", row)
	}
	if ev := f.events("review.changes_requested", b.ID); len(ev) != 1 || ev[0]["review_request_id"] != r.ID.String() {
		t.Errorf("review.changes_requested %v", ev)
	}
	f.countsMatchTargets()

	// Positive control: a target of a cancelled request is not decided by an approval.
	c := f.target("awaiting_approval")
	r2 := f.mustCreate("Cancelled review", c.ID)
	f.mustSend(r2, t0.Add(time.Hour))
	if err := f.cancel(r2.ID, t0.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.review(f.owner, c, true); err != nil {
		t.Fatal(err)
	}
	if tr := f.targetRow(r2.ID, c.ID); tr.Decision != "pending" || tr.Approval != nil {
		t.Errorf("an approval decided a target of a cancelled request: %+v", tr)
	}
	if row := f.row(r2.ID); row.State != "cancelled" || row.Pending != 1 {
		t.Errorf("cancelled request %+v", row)
	}
	if ev := f.events("approval.recorded", c.ID); len(ev) != 1 || ev[0]["review_request_id"] != nil {
		t.Errorf("approval of a revision outside any sent request: %v", ev)
	}
}

// TestTargetInOneOpenRequestOnly: a revision is a pending target of at most one
// sent request; every rule on pending targets counts sent requests only.
func TestTargetInOneOpenRequestOnly(t *testing.T) {
	f := newRvFx(t)
	a := f.target("awaiting_approval")
	b := f.target("draft")
	first := f.mustCreate("First", a.ID)
	second := f.mustCreate("Second", a.ID, b.ID) // a draft request may name it too: nothing is held yet
	f.mustSend(first, t0.Add(time.Hour))

	_, err := f.create(f.admin, "Third", nil, a.ID)
	wantApp(t, "creating with a pending target of a sent request", err, apperr.Conflict, "target_in_open_review")
	other := f.mustCreate("Fourth", b.ID)
	_, err = f.update(other.ID, f.row(other.ID).Version, content.ReviewPatch{Revisions: &[]uuid.UUID{a.ID, b.ID}})
	wantApp(t, "adding a pending target of a sent request", err, apperr.Conflict, "target_in_open_review")

	_, err = f.send(content.ReviewRequest{ID: second.ID, Version: f.row(second.ID).Version}, t0.Add(2*time.Hour))
	wantApp(t, "sending a second request with the same target", err, apperr.Conflict, "target_in_open_review")
	if f.row(second.ID).State != "draft" || f.state(b.ID) != "draft" {
		t.Errorf("a refused send changed something: request %s, other target %s", f.row(second.ID).State, f.state(b.ID))
	}

	// Once the first request no longer holds the target (cancelled, its pending
	// target stays pending but is not counted), the second can be sent.
	if err := f.cancel(first.ID, t0.Add(80*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.mustSend(second, t0.Add(90*time.Minute))
	if f.row(second.ID).State != "sent_to_owner" || f.state(b.ID) != "awaiting_approval" {
		t.Errorf("second request %s, b %s", f.row(second.ID).State, f.state(b.ID))
	}
	// The sent second request holds a again; a decision outside decides second's target, not first's.
	if _, err := f.review(f.owner, a, true); err != nil {
		t.Fatal(err)
	}
	if f.targetRow(second.ID, a.ID).Decision != "approved" || f.targetRow(first.ID, a.ID).Decision != "pending" {
		t.Error("the approval decided the cancelled request's target, or not the sent one's")
	}
	f.countsMatchTargets()
}

// TestSendRefusesWithdrawnTarget: a target that is no longer open makes the send
// 409 target_not_open and nothing changes.
func TestSendRefusesWithdrawnTarget(t *testing.T) {
	f := newRvFx(t)
	for _, state := range []string{"discarded", "approved", "superseded", "changes_requested"} {
		t.Run(state, func(t *testing.T) {
			good, gone := f.target("draft"), f.target("internal_review")
			r := f.mustCreate("Menu review", good.ID, gone.ID)
			f.exec(`UPDATE menu_item_revisions SET state = $2, submitted_at = CASE WHEN $2 = 'draft' THEN NULL ELSE $3::timestamptz END WHERE id = $1`, gone.ID, state, t0)
			_, err := f.send(r, t0.Add(time.Hour))
			wantApp(t, "send with a "+state+" target", err, apperr.Conflict, "target_not_open")
			if row := f.row(r.ID); row.State != "draft" || row.SentAt != nil || f.state(good.ID) != "draft" {
				t.Errorf("a refused send changed something: %+v, other target %s", row, f.state(good.ID))
			}
			if f.n(`SELECT count(*) FROM audit_logs WHERE event_name = 'review_request.sent' AND target_id = $1`, r.ID) != 0 {
				t.Error("a refused send recorded review_request.sent")
			}
		})
	}
	t.Run("withdrawn through the workflow", func(t *testing.T) {
		good, gone := f.target("draft"), f.target("awaiting_approval")
		r := f.mustCreate("Menu review", good.ID, gone.ID)
		if err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
			return content.Withdraw(ctx, tx, f.a, gone.ID, content.Editor{UserID: f.admin, Internal: true})
		}); err != nil {
			t.Fatal(err)
		}
		_, err := f.send(r, t0.Add(time.Hour))
		wantApp(t, "send after a withdraw", err, apperr.Conflict, "target_not_open")
		if f.state(good.ID) != "draft" {
			t.Error("the other target moved")
		}
	})
	t.Run("nothing to send", func(t *testing.T) {
		d := f.target("draft")
		r := f.mustCreate("Menu review", d.ID)
		if _, err := f.send(r, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		_, err := f.send(content.ReviewRequest{ID: r.ID, Version: f.row(r.ID).Version}, t0.Add(2*time.Hour))
		wantApp(t, "second send", err, apperr.Conflict, "review_state")
	})
}

// TestCreateAndUpdateReview: the rules on the title, the targets and the
// assignee, and the version of an edit.
func TestCreateAndUpdateReview(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("draft"), f.target("awaiting_approval")
	gone := f.target("draft")
	f.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE id = $1`, gone.ID)
	_, foreignRevs := f.item(f.b, -1, "draft")
	foreign := foreignRevs[0]

	cases := []struct {
		name  string
		title string
		revs  []uuid.UUID
		field string
		code  string
	}{
		{"empty title", "  ", []uuid.UUID{a.ID}, "title", "title_required"},
		{"long title", strings.Repeat("x", 101), []uuid.UUID{a.ID}, "title", "title_invalid"},
		{"control character in the title", "Menu\x00review", []uuid.UUID{a.ID}, "title", "title_invalid"},
		{"no targets", "Menu review", nil, "revision_ids", "revisions_required"},
		{"too many targets", "Menu review", slices.Repeat([]uuid.UUID{a.ID}, 301), "revision_ids", "too_many_revisions"},
		{"duplicate target", "Menu review", []uuid.UUID{a.ID, a.ID}, "revision_ids[1]", "revision_duplicate"},
		{"unknown revision", "Menu review", []uuid.UUID{a.ID, uuid.New()}, "revision_ids[1]", "revision_unknown"},
		{"revision of another restaurant", "Menu review", []uuid.UUID{foreign}, "revision_ids[0]", "revision_unknown"},
		{"revision no longer open", "Menu review", []uuid.UUID{a.ID, gone.ID}, "revision_ids[1]", "revision_not_open"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.create(f.admin, tc.title, nil, tc.revs...)
			wantField(t, tc.name, err, tc.field, tc.code)
		})
	}
	if f.n(`SELECT count(*) FROM review_requests`) != 0 {
		t.Error("a refused create wrote a request")
	}
	if n := f.n(`SELECT count(*) FROM audit_logs WHERE event_name = 'review_request.created'`); n != 0 {
		t.Errorf("a refused create recorded %d events", n)
	}
	if !t.Run("limit", func(t *testing.T) {
		// 300 targets are allowed.
		var revs []uuid.UUID
		for range 300 {
			revs = append(revs, f.target("draft").ID)
		}
		r, err := f.create(f.admin, "Big review", nil, revs...)
		if err != nil || r.TargetCount != 300 {
			t.Errorf("300 targets: %+v, %v", r, err)
		}
	}) {
		return
	}

	r := f.mustCreate("Menu review", a.ID)
	// Edits: title, targets, assignee, with the version.
	assignee := f.admin
	title := "  Renamed  "
	r2, err := f.update(r.ID, 1, content.ReviewPatch{Title: &title, SetAssignee: true, Assignee: &assignee, Revisions: &[]uuid.UUID{b.ID, a.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Title != "Renamed" || r2.Version != 2 || r2.TargetCount != 2 || r2.PendingCount != 2 || r2.AssignedTo == nil || *r2.AssignedTo != f.admin {
		t.Errorf("updated request %+v", r2)
	}
	if ev := f.events("review_request.assignee_changed", r.ID); len(ev) != 1 || ev[0]["from"] != nil || ev[0]["to"] != f.admin.String() {
		t.Errorf("review_request.assignee_changed %v", ev)
	}
	keptA := f.targetID(r.ID, a.ID)
	r3, err := f.update(r.ID, 2, content.ReviewPatch{Revisions: &[]uuid.UUID{a.ID}})
	if err != nil || r3.TargetCount != 1 || r3.Version != 3 || f.targetID(r.ID, a.ID) != keptA {
		t.Errorf("removing a target: %+v, %v (a target that stays keeps its ID)", r3, err)
	}
	if f.n(`SELECT count(*) FROM review_targets WHERE review_request_id = $1 AND target_id = $2`, r.ID, b.ID) != 0 {
		t.Error("the removed target is still there")
	}
	// The assignee is cleared with a null; an update that changes nothing else keeps the targets.
	if r4, err := f.update(r.ID, 3, content.ReviewPatch{SetAssignee: true}); err != nil || r4.AssignedTo != nil || r4.TargetCount != 1 {
		t.Errorf("clearing the assignee: %+v, %v", r4, err)
	}
	if ev := f.events("review_request.assignee_changed", r.ID); len(ev) != 2 || ev[1]["from"] != f.admin.String() || ev[1]["to"] != nil {
		t.Errorf("review_request.assignee_changed %v", ev)
	}
	// The same assignee again records nothing.
	if _, err := f.update(r.ID, 4, content.ReviewPatch{SetAssignee: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.events("review_request.assignee_changed", r.ID)) != 2 {
		t.Error("an unchanged assignee recorded an event")
	}
	// Field errors of an edit, and a request that is not a draft.
	_, err = f.update(r.ID, 5, content.ReviewPatch{Title: new(string)})
	wantField(t, "empty title on update", err, "title", "title_required")
	_, err = f.update(r.ID, 5, content.ReviewPatch{Revisions: &[]uuid.UUID{}})
	wantField(t, "no targets on update", err, "revision_ids", "revisions_required")
	f.mustSend(r, t0.Add(time.Hour))
	_, err = f.update(r.ID, f.row(r.ID).Version, content.ReviewPatch{Title: &title})
	wantApp(t, "title of a sent request", err, apperr.Conflict, "review_state")
	_, err = f.update(r.ID, f.row(r.ID).Version, content.ReviewPatch{Revisions: &[]uuid.UUID{a.ID, b.ID}})
	wantApp(t, "targets of a sent request", err, apperr.Conflict, "review_state")
	if r5, err := f.update(r.ID, f.row(r.ID).Version, content.ReviewPatch{SetAssignee: true, Assignee: &f.adminB}); err != nil || r5.AssignedTo == nil || *r5.AssignedTo != f.adminB {
		t.Errorf("the assignee of a sent request is the follow-up owner and changes: %+v, %v", r5, err)
	}
	_, err = f.update(uuid.New(), 1, content.ReviewPatch{Title: &title})
	wantApp(t, "unknown request", err, apperr.NotFound, "not_found")
	f.countsMatchTargets()
}

// TestAssigneeMustHoldContentReview: the assignee is an active internal user who
// holds content.review (D-40); anyone else is 422 assignee_invalid.
func TestAssigneeMustHoldContentReview(t *testing.T) {
	f := newRvFx(t)
	d := f.target("draft")
	disabled := f.user("internal")
	f.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, disabled, f.roles["menuly_admin"])
	f.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)
	for name, who := range map[string]uuid.UUID{"Support": f.support, "restaurant user": f.owner, "disabled admin": disabled, "unknown user": uuid.New()} {
		t.Run(name, func(t *testing.T) {
			_, err := f.create(f.admin, "Menu review", &who, d.ID)
			wantField(t, "create", err, "assigned_to", "assignee_invalid")
			ok := f.mustCreate("Menu review", d.ID)
			_, err = f.update(ok.ID, ok.Version, content.ReviewPatch{SetAssignee: true, Assignee: &who})
			wantField(t, "update", err, "assigned_to", "assignee_invalid")
			if f.row(ok.ID).AssignedTo != nil || f.row(ok.ID).Version != 1 {
				t.Error("a refused update changed the request")
			}
		})
	}
	for name, who := range map[string]uuid.UUID{"Menu Admin": f.admin, "Platform Owner": f.platformOwner} {
		if _, err := f.create(f.admin, "Menu review "+name, &who, d.ID); err != nil {
			t.Errorf("%s as assignee: %v", name, err)
		}
	}
	// The assignee list is the holders of content.review.
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		list, err := content.ReviewAssignees(ctx, tx)
		var ids []uuid.UUID
		for _, a := range list {
			ids = append(ids, a.ID)
		}
		slices.SortFunc(ids, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
		want := []uuid.UUID{f.admin, f.platformOwner, f.adminB}
		slices.SortFunc(want, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
		if !slices.Equal(ids, want) {
			t.Errorf("assignees %v, want %v", ids, want)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOnBehalfDecisionsNeedEvidence: the team decides on the restaurant's behalf
// with one piece of evidence for the batch (D-101); a restaurant user gives none.
func TestOnBehalfDecisionsNeedEvidence(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID)
	f.mustSend(r, t0.Add(time.Hour))
	admin := content.Approver{UserID: f.admin, Internal: true, HasDietary: true}
	ds := []content.Decision{f.approve(r.ID, a), f.changes(r.ID, b, "The Owner asked for the portion.")}
	now := t0.Add(3 * time.Hour)

	_, err := f.decideAs(admin, nil, r.ID, ds, now)
	wantField(t, "no evidence", err, "evidence", "evidence_required")
	bad := f.evidence(f.owner, t0.Add(-time.Hour)) // before the revisions were submitted
	_, err = f.decideAs(admin, bad, r.ID, ds, now)
	wantField(t, "agreed before the submission", err, "evidence.agreed_at", "agreed_at_invalid")
	_, err = f.decideAs(admin, f.evidence(f.other, t0.Add(2*time.Hour)), r.ID, ds, now) // Staff did not agree
	wantField(t, "agreed by Staff", err, "evidence.agreed_by_user_id", "agreed_by_invalid")
	if row := f.row(r.ID); row.Pending != 2 || f.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Errorf("refused batches wrote something: %+v", row)
	}
	// A restaurant user never gives evidence.
	_, err = f.decideAs(f.ownerApprover(), f.evidence(f.owner, t0.Add(2*time.Hour)), r.ID, ds, now)
	wantField(t, "evidence from the Owner", err, "evidence", "evidence_not_allowed")

	if _, err := f.decideAs(admin, f.evidence(f.owner, t0.Add(2*time.Hour)), r.ID, ds, now); err != nil {
		t.Fatal(err)
	}
	recs := f.approvals(a.ID)
	if len(recs) != 1 || recs[0].Capacity != "menuly_on_behalf" || recs[0].Channel != "internal_on_behalf" || recs[0].Approver != f.admin ||
		recs[0].AgreedBy == nil || *recs[0].AgreedBy != f.owner || recs[0].ReviewTarget == nil {
		t.Errorf("on-behalf approval %+v", recs)
	}
	if ev := f.events("review.changes_requested", b.ID); len(ev) != 1 || ev[0]["on_behalf"] != true || ev[0]["evidence_method"] != "whatsapp" || ev[0]["agreed_by_user_id"] != f.owner.String() {
		t.Errorf("review.changes_requested on behalf: %v", ev)
	}
	if row := f.row(r.ID); row.State != "partially_completed" {
		t.Errorf("request %+v", row)
	}
	f.countsMatchTargets()
}

// TestOnBehalfDecisionRefusedForEditor: a Menuly Admin never decides on content
// they edited (Review Focus 2); the batch is refused whole.
func TestOnBehalfDecisionRefusedForEditor(t *testing.T) {
	f := newRvFx(t)
	item, _ := f.listed()
	mine := f.draft(item, f.admin, true, plain) // edited by the Menuly Admin
	if err := f.submit(f.manager, false, mine, content.StateAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	other := f.target("awaiting_approval")
	r := f.mustCreate("Menu review", other.ID, mine.ID)
	f.mustSend(r, t0.Add(time.Hour))
	admin := content.Approver{UserID: f.admin, Internal: true, HasDietary: true}
	ev := f.evidence(f.owner, t0.Add(2*time.Hour))

	_, err := f.decideAs(admin, ev, r.ID, []content.Decision{f.approve(r.ID, other), f.approve(r.ID, mine)}, t0.Add(3*time.Hour))
	wantApp(t, "approve own edit on behalf", err, apperr.Conflict, "own_edit")
	_, err = f.decideAs(admin, ev, r.ID, []content.Decision{f.approve(r.ID, other), f.changes(r.ID, mine, "No.")}, t0.Add(3*time.Hour))
	wantApp(t, "request changes on own edit on behalf", err, apperr.Conflict, "own_edit")
	if row := f.row(r.ID); row.Pending != 2 || f.state(other.ID) != "awaiting_approval" || f.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Errorf("a refused batch wrote something: %+v", row)
	}
	// The other Menuly Admin decides it.
	adminB := content.Approver{UserID: f.adminB, Internal: true, HasDietary: true}
	if _, err := f.decideAs(adminB, ev, r.ID, []content.Decision{f.approve(r.ID, other), f.approve(r.ID, mine)}, t0.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// TestJainVeganNeedsCapabilityInBatch: a batch decision goes through the same
// Approve, so a change of Jain-friendly or Vegan needs the capability.
func TestJainVeganNeedsCapabilityInBatch(t *testing.T) {
	f := newRvFx(t)
	item, _ := f.listed()
	veg := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", JainFriendly: true}
	d := f.draft(item, f.manager, false, veg)
	if err := f.submit(f.manager, false, d, content.StateAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	r := f.mustCreate("Menu review", d.ID)
	f.mustSend(r, t0.Add(time.Hour))
	_, err := f.decideAs(content.Approver{UserID: f.owner}, nil, r.ID, []content.Decision{f.approve(r.ID, d)}, t0.Add(2*time.Hour))
	wantApp(t, "without the dietary capability", err, apperr.Forbidden, "forbidden_capability")
	if f.state(d.ID) != "awaiting_approval" {
		t.Error("the refused batch approved the revision")
	}
	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, d)}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// TestDecisionOnCancelledRequestConflicts: a decision on a request that is not
// sent is 409 review_closed, whether it is a draft, cancelled or completed.
func TestDecisionOnCancelledRequestConflicts(t *testing.T) {
	f := newRvFx(t)
	a := f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID)
	f.mustSend(r, t0.Add(time.Hour))
	if err := f.cancel(r.ID, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	row := f.row(r.ID)
	if row.State != "cancelled" || row.ClosedAt == nil || row.Pending != 1 {
		t.Errorf("cancelled request %+v", row)
	}
	if ev := f.events("review_request.closed", r.ID); len(ev) != 1 || ev[0]["state"] != "cancelled" || ev[0]["pending_count"] != float64(1) || ev[0]["duration_s"] != float64(3600) {
		t.Errorf("review_request.closed %v", ev)
	}
	_, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a)}, t0.Add(3*time.Hour))
	wantApp(t, "decision on a cancelled request", err, apperr.Conflict, "review_closed")
	if f.state(a.ID) != "awaiting_approval" || f.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Error("the refused decision approved the target")
	}
	wantApp(t, "cancelling again", f.cancel(r.ID, t0.Add(4*time.Hour)), apperr.Conflict, "review_state")

	// A draft request is cancelled without a send; its duration is unknown.
	b := f.target("draft")
	r2 := f.mustCreate("Never sent", b.ID)
	if err := f.cancel(r2.ID, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ev := f.events("review_request.closed", r2.ID); len(ev) != 1 || ev[0]["state"] != "cancelled" || ev[0]["duration_s"] != nil {
		t.Errorf("review_request.closed of a draft: %v", ev)
	}
	if f.state(b.ID) != "draft" {
		t.Error("cancelling moved a target")
	}
	f.countsMatchTargets()
}

// TestStaleReviewVersionConflicts: an edit, send or cancel with another version
// than the request's is 409 version_conflict and writes nothing.
func TestStaleReviewVersionConflicts(t *testing.T) {
	f := newRvFx(t)
	a := f.target("draft")
	r := f.mustCreate("Menu review", a.ID)
	title := "Changed"
	if _, err := f.update(r.ID, 1, content.ReviewPatch{Title: &title}); err != nil { // version 2
		t.Fatal(err)
	}
	other := "Stale"
	_, err := f.update(r.ID, 1, content.ReviewPatch{Title: &other})
	wantApp(t, "stale update", err, apperr.Conflict, "version_conflict")
	_, err = f.send(content.ReviewRequest{ID: r.ID, Version: 1}, t0)
	wantApp(t, "stale send", err, apperr.Conflict, "version_conflict")
	err = f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error { return content.CancelReview(ctx, tx, f.a, r.ID, 1, t0) })
	wantApp(t, "stale cancel", err, apperr.Conflict, "version_conflict")
	if row := f.row(r.ID); row.Title != title || row.State != "draft" || f.state(a.ID) != "draft" {
		t.Errorf("a stale request changed something: %+v", row)
	}
}

// TestListReviewQueue: the queue reads every restaurant's requests for the
// viewer (design note 13), with the assignee and state filters.
func TestListReviewQueue(t *testing.T) {
	f := newRvFx(t)
	// One request in A assigned to the admin, one unassigned in A, one in B assigned to adminB, one completed in A.
	a1, a2, a3 := f.target("awaiting_approval"), f.target("draft"), f.target("awaiting_approval")
	me, other := f.admin, f.adminB
	r1, err := f.create(f.admin, "Mine", &me, a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	r2 := f.mustCreate("Unassigned", a2.ID)
	r3, err := f.create(f.admin, "Done", &other, a3.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.mustSend(r1, t0.Add(time.Hour))
	f.mustSend(r3, t0.Add(time.Hour))
	if _, err := f.decideAsOwner(r3.ID, []content.Decision{f.approve(r3.ID, a3)}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Restaurant B.
	_, revsB := f.item(f.b, -1, "draft")
	b := revsB[0]
	rb := uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, created_by, assigned_to, target_count, pending_count) VALUES ($1, $2, 'In B', $3, $4, 1, 1)`, rb, f.b, f.admin, f.admin)
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256) VALUES ($1, $2, $3, 'item_revision', $4, decode(repeat('ab', 32), 'hex'))`, uuid.New(), f.b, rb, b)

	list := func(viewer uuid.UUID, assignee, state string) []string {
		t.Helper()
		var titles []string
		err := f.queue(viewer, func(ctx context.Context, tx pgx.Tx) error {
			rows, err := content.ListReviewQueue(ctx, tx, viewer, assignee, state)
			for _, r := range rows {
				titles = append(titles, r.Title+"@"+r.RestaurantName)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(titles)
		return titles
	}
	for _, tc := range []struct {
		viewer          uuid.UUID
		assignee, state string
		want            []string
	}{
		{f.admin, "any", "open", []string{"In B@Bistro B", "Mine@Bistro A", "Unassigned@Bistro A"}},
		{f.admin, "me", "open", []string{"In B@Bistro B", "Mine@Bistro A"}},
		{f.admin, "unassigned", "open", []string{"Unassigned@Bistro A"}},
		{f.adminB, "me", "open", nil},
		{f.adminB, "me", "closed", []string{"Done@Bistro A"}},
		{f.admin, "any", "closed", []string{"Done@Bistro A"}},
	} {
		if got := list(tc.viewer, tc.assignee, tc.state); !slices.Equal(got, tc.want) {
			t.Errorf("queue as %v, assignee %s, state %s: %v, want %v", tc.viewer, tc.assignee, tc.state, got, tc.want)
		}
	}
	_ = r2
	for _, bad := range [][2]string{{"everyone", "open"}, {"me", "all"}, {"", "open"}} {
		err := f.queue(f.admin, func(ctx context.Context, tx pgx.Tx) error {
			_, err := content.ListReviewQueue(ctx, tx, f.admin, bad[0], bad[1])
			return err
		})
		if err == nil {
			t.Errorf("queue accepted assignee %q state %q", bad[0], bad[1])
		}
	}
	// A row carries the counts and the names.
	err = f.queue(f.admin, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := content.ListReviewQueue(ctx, tx, f.admin, "me", "open")
		for _, r := range rows {
			if r.Title == "Mine" && (r.RestaurantID != f.a || r.State != "sent_to_owner" || r.PendingCount != 1 || r.TargetCount != 1 || r.AssigneeName != "Test User" || r.SentAt == nil) {
				t.Errorf("queue row %+v", r)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// queue runs fn as an internal user across restaurants (no restaurant scope),
// as the queue route does.
func (f *rvFx) queue(viewer uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := context.Background()
	return db.InTenantTx(ctx, f.d.Pools.Tenant, db.Scope{UserID: viewer, InternalAccess: db.InternalAccessAll}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// Races. The sentinel pattern: every goroutine reports whatever happens, so a
// deadlock or a lost wakeup is a failed test, not a hang.

type raceResult struct {
	who int
	err error
}

func race(t *testing.T, n int, work func(i int) error) []raceResult {
	t.Helper()
	start := make(chan struct{})
	results := make(chan raceResult, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			res := raceResult{who: i, err: errors.New("the goroutine did not finish")}
			defer func() { results <- res; wg.Done() }()
			<-start
			res.err = work(i)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var out []raceResult
	for r := range results {
		out = append(out, r)
	}
	return out
}

func isApp(err error, kind apperr.Kind, codes ...string) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Kind == kind && slices.Contains(codes, ae.Code)
}

// TestApproveOutsideAndDecideDoNotDeadlock: an approval outside the request and
// a batch decision on the same target, at once. Both take the request lock
// first, then the items in ID order, then the revisions (Global Constraints):
// one of them decides, the other is a 409, nobody deadlocks (40P01).
func TestApproveOutsideAndDecideDoNotDeadlock(t *testing.T) {
	f := newRvFx(t)
	for round := range 8 {
		t.Run(fmt.Sprintf("round %d", round), func(t *testing.T) {
			a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
			r := f.mustCreate("Menu review", a.ID, b.ID)
			f.mustSend(r, t0.Add(time.Hour))
			batch := []content.Decision{f.approve(r.ID, b), f.approve(r.ID, a)} // read before the goroutines start: the fixture's connection is not shared
			res := race(t, 2, func(i int) error {
				if i == 0 {
					_, err := f.review(f.owner, a, true)
					return err
				}
				_, err := f.decideAsOwner(r.ID, batch, t0.Add(2*time.Hour))
				return err
			})
			won := 0
			for _, x := range res {
				switch {
				case x.err == nil:
					won++
				case isApp(x.err, apperr.Conflict, "revision_state", "target_decided", "review_closed"):
				default:
					t.Errorf("goroutine %d: %v, want 409 (a deadlock is a failure)", x.who, x.err)
				}
			}
			if won != 1 {
				t.Errorf("%d of the two decided, want exactly one", won)
			}
			if got := len(f.approvals(a.ID)); got != 1 {
				t.Errorf("%d approvals of the contested target", got)
			}
			f.countsMatchTargets()
		})
	}
}

// TestDecisionsLockItemsInOrder: batch decisions that name their targets in
// opposite orders, outside approvals of single targets and a withdraw race on
// the same request; the items are locked in ID order whatever the order of the
// request, so none deadlocks.
func TestDecisionsLockItemsInOrder(t *testing.T) {
	f := newRvFx(t)
	for round := range 6 {
		t.Run(fmt.Sprintf("round %d", round), func(t *testing.T) {
			var ds []content.Draft
			for range 4 {
				ds = append(ds, f.target("awaiting_approval"))
			}
			r := f.mustCreate("Menu review", ds[0].ID, ds[1].ID, ds[2].ID, ds[3].ID)
			f.mustSend(r, t0.Add(time.Hour))
			forward := []content.Decision{f.approve(r.ID, ds[0]), f.approve(r.ID, ds[1]), f.approve(r.ID, ds[2]), f.approve(r.ID, ds[3])}
			backward := slices.Clone(forward)
			slices.Reverse(backward)
			res := race(t, 4, func(i int) error {
				switch i {
				case 0:
					_, err := f.decideAsOwner(r.ID, forward, t0.Add(2*time.Hour))
					return err
				case 1:
					_, err := f.decideAs(content.Approver{UserID: f.manager, HasDietary: true}, nil, r.ID, backward, t0.Add(2*time.Hour))
					return err
				case 2:
					_, err := f.review(f.owner, ds[3], true)
					return err
				default:
					return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
						return content.Withdraw(ctx, tx, f.a, ds[1].ID, content.Editor{UserID: f.admin, Internal: true})
					})
				}
			})
			for _, x := range res {
				if x.err != nil && !isApp(x.err, apperr.Conflict, "revision_state", "target_decided", "review_closed", "in_open_review") {
					t.Errorf("goroutine %d: %v, want success or a 409 (a deadlock is a failure)", x.who, x.err)
				}
			}
			for _, d := range ds {
				if got := len(f.approvals(d.ID)); got > 1 {
					t.Errorf("revision %s approved %d times", d.ID, got)
				}
			}
			f.countsMatchTargets()
		})
	}
}

// TestSendWaitsForDecisionLocks (the send race, carried from the Task 3
// review): a Send that commits while a withdraw, an approval or a request for
// changes waits for the item lock must not be missed by them, and a send that
// waits for such a change must see it. Each case holds one transaction open on
// purpose and lets the other run into its lock, so the interleaving is the one
// that failed before, not a matter of luck.
func TestSendWaitsForDecisionLocks(t *testing.T) {
	// run does the action in its own transaction and calls hold, with the
	// transaction still open, once the action has done its work.
	type action struct {
		name string
		run  func(f *rvFx, d content.Draft, hold func()) error
	}
	actions := []action{
		{"withdraw by the team", func(f *rvFx, d content.Draft, hold func()) error {
			return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
				if err := content.Withdraw(ctx, tx, f.a, d.ID, content.Editor{UserID: f.admin, Internal: true}); err != nil {
					return err
				}
				hold()
				return nil
			})
		}},
		{"approval by the Owner", func(f *rvFx, d content.Draft, hold func()) error {
			return f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
				if err := content.LockForDecision(ctx, tx, f.a, d.ID); err != nil {
					return err
				}
				if _, err := content.Approve(ctx, tx, f.a, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: f.owner, HasDietary: true},
					Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelReview}, t0.Add(2*time.Hour)); err != nil {
					return err
				}
				hold()
				return nil
			})
		}},
		{"request changes by the Owner", func(f *rvFx, d content.Draft, hold func()) error {
			return f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
				if err := content.LockForDecision(ctx, tx, f.a, d.ID); err != nil {
					return err
				}
				if err := content.RequestChanges(ctx, tx, f.a, d.ID, d.SHA256, content.Approver{UserID: f.owner}, "Please add the portion.", nil, t0.Add(2*time.Hour)); err != nil {
					return err
				}
				hold()
				return nil
			})
		}},
	}
	// holdOpen returns a hold function that signals held and blocks until release.
	holdOpen := func() (hold func(), held <-chan struct{}, release func()) {
		h, r := make(chan struct{}), make(chan struct{})
		var once sync.Once
		return func() { close(h); <-r }, h, func() { once.Do(func() { close(r) }) }
	}

	for _, act := range actions {
		t.Run("send commits first, "+act.name+" waits", func(t *testing.T) {
			f := newRvFx(t)
			d := f.target("awaiting_approval")
			r := f.mustCreate("Menu review", d.ID)
			sent, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			closeRelease := func() { once.Do(func() { close(release) }) }
			defer closeRelease() // a failed test must not leave the transaction open
			sendDone := make(chan error, 1)
			go func() {
				sendDone <- f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
					if _, err := content.SendReview(ctx, tx, f.a, r.ID, r.Version, t0.Add(time.Hour)); err != nil {
						return err
					}
					close(sent)
					<-release
					return nil
				})
			}()
			select {
			case <-sent:
			case err := <-sendDone:
				t.Fatalf("the send failed: %v", err)
			}
			actDone := make(chan error, 1)
			go func() { actDone <- act.run(f, d, func() {}) }()
			f.waitBlocked("%menu_items%for no key update%", actDone)
			closeRelease()
			if err := <-sendDone; err != nil {
				t.Fatalf("send: %v", err)
			}
			wantApp(t, act.name+" after the send committed", <-actDone, apperr.Conflict, "in_open_review")
			if f.state(d.ID) != "awaiting_approval" || f.targetRow(r.ID, d.ID).Decision != "pending" || len(f.approvals(d.ID)) != 0 {
				t.Errorf("revision %s, target %+v, %d approvals: the change went through a sent request", f.state(d.ID), f.targetRow(r.ID, d.ID), len(f.approvals(d.ID)))
			}
			f.countsMatchTargets()
		})

		t.Run(act.name+" commits first, send waits", func(t *testing.T) {
			f := newRvFx(t)
			d := f.target("awaiting_approval")
			r := f.mustCreate("Menu review", d.ID)
			hold, held, release := holdOpen()
			defer release()
			actDone := make(chan error, 1)
			go func() { actDone <- act.run(f, d, hold) }()
			select {
			case <-held:
			case err := <-actDone:
				t.Fatalf("the %s failed: %v", act.name, err)
			}
			sendDone := make(chan error, 1)
			go func() {
				_, err := f.send(r, t0.Add(time.Hour))
				sendDone <- err
			}()
			f.waitBlocked("%menu_items%for no key update%", sendDone)
			release()
			if err := <-actDone; err != nil {
				t.Fatalf("%s: %v", act.name, err)
			}
			wantApp(t, "send after the "+act.name, <-sendDone, apperr.Conflict, "target_not_open")
			if row := f.row(r.ID); row.State != "draft" || row.SentAt != nil {
				t.Errorf("a refused send changed the request: %+v", row)
			}
			f.countsMatchTargets()
		})
	}
}

// queueRow reads one request from the team's queue.
func (f *rvFx) queueRow(id uuid.UUID) content.QueueRow {
	f.t.Helper()
	for _, state := range []string{"open", "closed"} {
		var found *content.QueueRow
		err := f.queue(f.admin, func(ctx context.Context, tx pgx.Tx) error {
			rows, err := content.ListReviewQueue(ctx, tx, f.admin, "any", state)
			for _, r := range rows {
				if r.ID == id {
					found = &r
				}
			}
			return err
		})
		if err != nil {
			f.t.Fatal(err)
		}
		if found != nil {
			return *found
		}
	}
	f.t.Fatalf("request %s is not in the queue", id)
	return content.QueueRow{}
}

// TestQueueCountsMatchTargets: the counts the queue shows are what the
// request's targets say, at every step of a request's life (design note 7).
func TestQueueCountsMatchTargets(t *testing.T) {
	f := newRvFx(t)
	a, b, c := f.target("draft"), f.target("internal_review"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID, c.ID)
	check := func(stage, state string, target, pending, approved, changes int32) {
		t.Helper()
		row := f.queueRow(r.ID)
		if row.State != state || row.TargetCount != target || row.PendingCount != pending || row.ApprovedCount != approved || row.ChangesRequestedCount != changes {
			t.Errorf("%s: queue row state %s, counts %d/%d/%d/%d; want %s, %d/%d/%d/%d", stage, row.State, row.TargetCount, row.PendingCount, row.ApprovedCount,
				row.ChangesRequestedCount, state, target, pending, approved, changes)
		}
		var n [4]int32
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE decision = 'pending'), count(*) FILTER (WHERE decision = 'approved'),
			count(*) FILTER (WHERE decision = 'changes_requested') FROM review_targets WHERE review_request_id = $1`, r.ID).Scan(&n[0], &n[1], &n[2], &n[3]); err != nil {
			t.Fatal(err)
		}
		if n != [4]int32{row.TargetCount, row.PendingCount, row.ApprovedCount, row.ChangesRequestedCount} {
			t.Errorf("%s: the queue shows %d/%d/%d/%d, the targets say %v", stage, row.TargetCount, row.PendingCount, row.ApprovedCount, row.ChangesRequestedCount, n)
		}
		f.countsMatchTargets()
	}
	check("created", "draft", 3, 3, 0, 0)
	if _, err := f.update(r.ID, 1, content.ReviewPatch{Revisions: &[]uuid.UUID{a.ID, b.ID, c.ID}}); err != nil {
		t.Fatal(err)
	}
	check("edited", "draft", 3, 3, 0, 0)
	f.mustSend(r, t0.Add(time.Hour))
	check("sent", "sent_to_owner", 3, 3, 0, 0)
	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a)}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check("one approved", "sent_to_owner", 3, 2, 1, 0)
	if _, err := f.review(f.owner, c, true); err != nil { // outside the request
		t.Fatal(err)
	}
	check("one approved outside", "sent_to_owner", 3, 1, 2, 0)
	if _, err := f.decideAsOwner(r.ID, []content.Decision{f.changes(r.ID, b, "Add the portion.")}, t0.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check("completed", "partially_completed", 3, 0, 2, 1)

	// A request cancelled with pending targets keeps what it had.
	d, e := f.target("awaiting_approval"), f.target("awaiting_approval")
	r2 := f.mustCreate("Cancelled review", d.ID, e.ID)
	f.mustSend(r2, t0.Add(time.Hour))
	if _, err := f.decideAsOwner(r2.ID, []content.Decision{f.approve(r2.ID, d)}, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := f.cancel(r2.ID, t0.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	row := f.queueRow(r2.ID)
	if row.State != "cancelled" || row.TargetCount != 2 || row.PendingCount != 1 || row.ApprovedCount != 1 || row.ChangesRequestedCount != 0 {
		t.Errorf("cancelled: queue row %+v", row.ReviewRequest)
	}
	f.countsMatchTargets()
}

// TestDecisionOnArchivedItemConflicts: a target whose item was archived since the
// send is 409 target_not_open for the whole batch (not a 404 of the request),
// and nothing is written.
func TestDecisionOnArchivedItemConflicts(t *testing.T) {
	f := newRvFx(t)
	a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
	r := f.mustCreate("Menu review", a.ID, b.ID)
	f.mustSend(r, t0.Add(time.Hour))
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = (SELECT item_id FROM menu_item_revisions WHERE id = $1)`, b.ID)
	_, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b)}, t0.Add(2*time.Hour))
	wantApp(t, "decision on an archived item", err, apperr.Conflict, "target_not_open")
	if row := f.row(r.ID); row.Pending != 2 || f.state(a.ID) != "awaiting_approval" || f.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Errorf("a refused batch wrote something: %+v", row)
	}
}

// archive archives the item of revision rev as the catalog does: the sent
// requests that hold a pending target on the item first, then the item, then
// its pending targets are set aside.
func (f *rvFx) archive(rev uuid.UUID, now time.Time) error {
	f.t.Helper()
	var item uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT item_id FROM menu_item_revisions WHERE id = $1`, rev).Scan(&item); err != nil {
		f.t.Fatal(err)
	}
	return f.as(f.manager, false, func(ctx context.Context, tx pgx.Tx) error {
		locked, err := content.LockRequestsOfItem(ctx, tx, f.a, item)
		if err != nil {
			return err
		}
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE menu_items SET archived_at = $2 WHERE id = $1`, item, now); err != nil {
			return err
		}
		return content.SetAsideTargetsOfItem(ctx, tx, f.a, item, locked, now)
	})
}

// TestArchivedTargetIsSetAside (review finding R1): archiving an item sets its
// pending targets of sent requests aside (decision item_archived), so the
// request closes once the other targets are decided: completed when none of
// them had changes requested, otherwise partially completed.
func TestArchivedTargetIsSetAside(t *testing.T) {
	t.Run("the rest approved later", func(t *testing.T) {
		f := newRvFx(t)
		a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
		r := f.mustCreate("Menu review", a.ID, b.ID)
		f.mustSend(r, t0.Add(time.Hour))
		if err := f.archive(b.ID, t0.Add(90*time.Minute)); err != nil {
			t.Fatal(err)
		}
		tb := f.targetRow(r.ID, b.ID)
		if tb.Decision != "item_archived" || tb.DecidedAt == nil || tb.Approval != nil || tb.Comment != nil {
			t.Errorf("archived target %+v", tb)
		}
		if row := f.row(r.ID); row.State != "sent_to_owner" || row.Pending != 1 || row.Version != r.Version+2 {
			t.Errorf("after the archive: %+v (sent at version %d)", row, r.Version+1)
		}
		f.countsMatchTargets()
		// The archived target is not pending any more: a decision on it is target_decided.
		_, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a), f.approve(r.ID, b)}, t0.Add(2*time.Hour))
		wantApp(t, "decision on a set-aside target", err, apperr.Conflict, "target_decided")
		if _, err := f.decideAsOwner(r.ID, []content.Decision{f.approve(r.ID, a)}, t0.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if row := f.row(r.ID); row.State != "completed" || row.Pending != 0 || row.ClosedAt == nil {
			t.Errorf("after the last decision: %+v", row)
		}
		closed := f.events("review_request.closed", r.ID)
		if len(closed) != 1 || closed[0]["state"] != "completed" || closed[0]["archived_count"] != float64(1) || closed[0]["approved_count"] != float64(1) {
			t.Errorf("review_request.closed %v", closed)
		}
		f.countsMatchTargets()
	})

	t.Run("the last pending target archived closes the request", func(t *testing.T) {
		f := newRvFx(t)
		a, b := f.target("awaiting_approval"), f.target("awaiting_approval")
		r := f.mustCreate("Menu review", a.ID, b.ID)
		f.mustSend(r, t0.Add(time.Hour))
		if _, err := f.decideAsOwner(r.ID, []content.Decision{f.changes(r.ID, a, "Fix the name.")}, t0.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := f.archive(b.ID, t0.Add(3*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if row := f.row(r.ID); row.State != "partially_completed" || row.Pending != 0 || row.ClosedAt == nil {
			t.Errorf("after the archive: %+v", row)
		}
		closed := f.events("review_request.closed", r.ID)
		if len(closed) != 1 || closed[0]["state"] != "partially_completed" || closed[0]["archived_count"] != float64(1) {
			t.Errorf("review_request.closed %v", closed)
		}
		f.countsMatchTargets()
	})

	t.Run("draft and cancelled requests and decided targets are left alone", func(t *testing.T) {
		f := newRvFx(t)
		a := f.target("awaiting_approval")
		draft := f.mustCreate("Draft review", a.ID)
		cancelled := f.mustCreate("Cancelled review", a.ID)
		f.mustSend(cancelled, t0.Add(time.Hour))
		if err := f.cancel(cancelled.ID, t0.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := f.archive(a.ID, t0.Add(3*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if f.targetRow(draft.ID, a.ID).Decision != "pending" || f.targetRow(cancelled.ID, a.ID).Decision != "pending" {
			t.Errorf("targets of a draft or cancelled request changed: %s, %s", f.targetRow(draft.ID, a.ID).Decision, f.targetRow(cancelled.ID, a.ID).Decision)
		}
		if f.row(cancelled.ID).State != "cancelled" || f.row(draft.ID).State != "draft" {
			t.Errorf("requests changed: %+v, %+v", f.row(draft.ID), f.row(cancelled.ID))
		}
	})
}
