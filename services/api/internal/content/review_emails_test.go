package content_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// jobUsers counts the queued jobs of kind per recipient.
func (x *hx) jobUsers(kind string) map[uuid.UUID]int {
	x.t.Helper()
	rows, err := x.d.Admin.Query(context.Background(), `SELECT args->>'user_id' FROM river.river_job WHERE kind = $1`, kind)
	if err != nil {
		x.t.Fatal(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			x.t.Fatal(err)
		}
		out[uuid.MustParse(s)]++
	}
	return out
}

// newEmailHx is the HTTP fixture with the real enqueuing notifier.
func newEmailHx(t *testing.T) *hx {
	t.Helper()
	return newHxWith(t, func(x *hx) content.Notifier {
		q, err := notify.NewReviewQueue(x.d.Pools.Tenant)
		if err != nil {
			t.Fatal(err)
		}
		return q
	})
}

// runEmailJobs works every queued review email job with the real workers and
// returns what they sent.
func (x *hx) runEmailJobs() []notify.Message {
	x.t.Helper()
	sender := &recorder{}
	log := logging.New(x.logs, "test", "v1")
	ctx := audit.WithSource(context.Background(), "worker")
	mailer := notify.ReviewMailer{Pool: x.d.Pools.Platform, Sender: sender, Domain: hxDomain, Logger: log}
	rw := &notify.ReviewEmailWorker{ReviewMailer: mailer}
	cw := &notify.ChangesRequestedEmailWorker{ReviewMailer: mailer}
	aw := &notify.MenuApprovalEmailWorker{ReviewMailer: mailer}
	bw := &notify.MenuSentBackEmailWorker{ReviewMailer: mailer}
	rows, err := x.d.Admin.Query(ctx, `SELECT kind, args FROM river.river_job ORDER BY id`)
	if err != nil {
		x.t.Fatal(err)
	}
	type job struct {
		kind string
		args []byte
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.kind, &j.args); err != nil {
			x.t.Fatal(err)
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	for _, j := range jobs {
		row := &rivertype.JobRow{ID: 1, Kind: j.kind}
		switch j.kind {
		case notify.ReviewEmailKind:
			var a notify.ReviewEmailArgs
			_ = json.Unmarshal(j.args, &a)
			err = rw.Work(ctx, &river.Job[notify.ReviewEmailArgs]{JobRow: row, Args: a})
		case notify.MenuApprovalEmailKind:
			var a notify.MenuApprovalEmailArgs
			_ = json.Unmarshal(j.args, &a)
			err = aw.Work(ctx, &river.Job[notify.MenuApprovalEmailArgs]{JobRow: row, Args: a})
		case notify.MenuSentBackEmailKind:
			var a notify.MenuSentBackEmailArgs
			_ = json.Unmarshal(j.args, &a)
			err = bw.Work(ctx, &river.Job[notify.MenuSentBackEmailArgs]{JobRow: row, Args: a})
		case notify.ChangesRequestedEmailKind:
			var a notify.ChangesRequestedEmailArgs
			_ = json.Unmarshal(j.args, &a)
			err = cw.Work(ctx, &river.Job[notify.ChangesRequestedEmailArgs]{JobRow: row, Args: a})
		}
		if err != nil {
			x.t.Fatalf("%s: %v", j.kind, err)
		}
	}
	return sender.msgs
}

func (x *hx) emailOf(u uuid.UUID) string {
	x.t.Helper()
	var e string
	if err := x.d.Admin.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, u).Scan(&e); err != nil {
		x.t.Fatal(err)
	}
	return e
}

// sendOld sends a request of the previous release as its removed route did: the
// service and the enqueuing notifier in one transaction.
func (x *hx) sendOld(f *rvFx, id uuid.UUID, version int32) error {
	x.t.Helper()
	q, err := notify.NewReviewQueue(x.d.Pools.Tenant)
	if err != nil {
		x.t.Fatal(err)
	}
	return f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		users, err := content.SendReview(ctx, tx, f.a, id, version, time.Now())
		if err != nil {
			return err
		}
		return q.ReviewSent(ctx, tx, f.a, id, users)
	})
}

// TestReviewEmailsEndToEnd sends with the enqueuing notifier:
// sending a request enqueues one email per Owner and active Manager (not Staff,
// not a removed Manager); a stale send enqueues nothing; the workers send to
// exactly those two users, with no item content.
func TestReviewEmailsEndToEnd(t *testing.T) {
	x := newEmailHx(t)
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	f := &rvFx{apFx: x.apFx, support: x.support}
	req := f.mustCreate("Lunch menu", rev.ID)

	if err := x.sendOld(f, req.ID, req.Version+5); err == nil {
		t.Fatal("a stale send was accepted")
	}
	if n := len(x.jobUsers(notify.ReviewEmailKind)); n != 0 {
		t.Fatalf("a refused send enqueued %d jobs", n)
	}
	if err := x.sendOld(f, req.ID, req.Version); err != nil {
		t.Fatal(err)
	}
	got := x.jobUsers(notify.ReviewEmailKind)
	if len(got) != 2 || got[x.owner] != 1 || got[x.manager] != 1 {
		t.Fatalf("review email jobs %v: want the Owner and the Manager once each (Staff %s, removed %s)", got, x.other, x.removed)
	}
	msgs := x.runEmailJobs()
	if len(msgs) != 2 {
		t.Fatalf("sent %d emails: %v", len(msgs), msgs)
	}
	to := map[string]bool{}
	for _, m := range msgs {
		to[m.To] = true
		if strings.Contains(m.Subject+m.Text, plain.NameEN) {
			t.Errorf("the email carries the item name:\n%s", m.Text)
		}
	}
	if !to[x.emailOf(x.owner)] || !to[x.emailOf(x.manager)] {
		t.Errorf("sent to %v", to)
	}
}

// TestChangesRequestedEmailToEditors: the Owner, who also edited the revision,
// requests changes: only the other editor (the Manager) is emailed, the decider
// is not, and the email names no item content.
func TestChangesRequestedEmailToEditors(t *testing.T) {
	x := newEmailHx(t)
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	// The editors of a submitted revision are immutable; the Owner is added with
	// the triggers off because a real save by the Owner would also change the
	// revision's state and content, which this test is not about.
	x.exec(`SET session_replication_role = replica`)
	x.exec(`UPDATE menu_item_revisions SET editors = $2 WHERE id = $1`, rev.ID, []uuid.UUID{x.manager, x.owner})
	x.exec(`SET session_replication_role = DEFAULT`)
	f := &rvFx{apFx: x.apFx, support: x.support}
	req := f.mustCreate("Lunch menu", rev.ID)
	if err := x.sendOld(f, req.ID, req.Version); err != nil {
		t.Fatal(err)
	}
	x.runEmailJobs() // the review request's own email
	var target uuid.UUID
	if err := x.d.Admin.QueryRow(context.Background(), `SELECT id FROM review_targets WHERE review_request_id = $1`, req.ID).Scan(&target); err != nil {
		t.Fatal(err)
	}
	hxExpect(t, "request changes", x.send(x.restaurantClient(x.owner), http.MethodPost, rrPath(x.a, false, "/"+req.ID.String()+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": target, "decision": "changes_requested", "content_sha256": hex(rev.SHA256),
			"comment": "Please add the portion size."}}}), http.StatusNoContent, "")
	got := x.jobUsers(notify.ChangesRequestedEmailKind)
	if len(got) != 1 || got[x.manager] != 1 {
		t.Fatalf("changes requested jobs %v: want the Manager only, not the decider", got)
	}
	msgs := x.runEmailJobs()
	if len(msgs) != 1 || msgs[0].To != x.emailOf(x.manager) || !strings.Contains(msgs[0].Subject, "changes requested") {
		t.Fatalf("messages %+v", msgs)
	}
	if strings.Contains(msgs[0].Subject+msgs[0].Text, plain.NameEN) {
		t.Errorf("the email carries the item name:\n%s", msgs[0].Text)
	}
}

// recorder is a mail sender that keeps what it is given.
type recorder struct{ msgs []notify.Message }

func (r *recorder) Send(_ context.Context, m notify.Message) (string, error) {
	r.msgs = append(r.msgs, m)
	return "<test@example.com>", nil
}
