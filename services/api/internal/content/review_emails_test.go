package content_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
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

// TestReviewEmailsEndToEnd runs the real routes with the enqueuing notifier:
// sending a request enqueues one email per Owner and active Manager (not Staff,
// not a removed Manager); a stale send enqueues nothing; a decider who is also
// an editor of the revision is left out of the changes-requested emails; the
// workers then send to exactly those users.
func TestReviewEmailsEndToEnd(t *testing.T) {
	x := newHxWith(t, func(x *hx) content.Notifier {
		q, err := notify.NewReviewQueue(x.d.Pools.Tenant)
		if err != nil {
			t.Fatal(err)
		}
		return q
	})
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	f := &rvFx{apFx: x.apFx, support: x.support}
	req := f.mustCreate("Lunch menu", rev.ID)
	admin := x.adminClient(x.admin)
	path := rrPath(x.a, true, "/"+req.ID.String()+"/send")

	hxExpect(t, "stale send", x.send(admin, http.MethodPost, path, map[string]any{"version": req.Version + 5}), http.StatusConflict, "version_conflict")
	if n := len(x.jobUsers(notify.ReviewEmailKind)); n != 0 {
		t.Fatalf("a refused send enqueued %d jobs", n)
	}
	hxExpect(t, "send", x.send(admin, http.MethodPost, path, map[string]any{"version": req.Version}), http.StatusNoContent, "")
	got := x.jobUsers(notify.ReviewEmailKind)
	if len(got) != 2 || got[x.owner] != 1 || got[x.manager] != 1 {
		t.Fatalf("review email jobs %v: want the Owner and the Manager once each (Staff %s, removed %s)", got, x.other, x.removed)
	}

	// The Owner also edited the revision: when the Owner sends it back, only the
	// Manager is emailed.
	x.exec(`SET session_replication_role = replica`) // the editors of a submitted revision are immutable
	x.exec(`UPDATE menu_item_revisions SET editors = $2 WHERE id = $1`, rev.ID, []uuid.UUID{x.manager, x.owner})
	x.exec(`SET session_replication_role = DEFAULT`)
	hxExpect(t, "request changes", x.send(x.restaurantClient(x.owner), http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/request-changes"),
		map[string]any{"content_sha256": hex(rev.SHA256), "comment": "Please add the portion size."}), http.StatusNoContent, "")
	got = x.jobUsers(notify.ChangesRequestedEmailKind)
	if len(got) != 1 || got[x.manager] != 1 {
		t.Fatalf("changes requested jobs %v: want the Manager only, not the decider", got)
	}

	// The workers send to those users.
	sender := &recorder{}
	log := logging.New(x.logs, "test", "v1")
	ctx := audit.WithSource(context.Background(), "worker")
	rw := &notify.ReviewEmailWorker{Pool: x.d.Pools.Platform, Sender: sender, Domain: hxDomain, Logger: log}
	cw := &notify.ChangesRequestedEmailWorker{Pool: x.d.Pools.Platform, Sender: sender, Domain: hxDomain, Logger: log}
	rows, err := x.d.Admin.Query(ctx, `SELECT kind, args FROM river.river_job ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	type job struct {
		kind string
		args []byte
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.kind, &j.args); err != nil {
			t.Fatal(err)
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
		case notify.ChangesRequestedEmailKind:
			var a notify.ChangesRequestedEmailArgs
			_ = json.Unmarshal(j.args, &a)
			err = cw.Work(ctx, &river.Job[notify.ChangesRequestedEmailArgs]{JobRow: row, Args: a})
		}
		if err != nil {
			t.Fatalf("%s: %v", j.kind, err)
		}
	}
	// The request was sent and the revision then decided: the Owner and the
	// Manager get the review email only while the request is sent_to_owner, and
	// the request-changes decision closed it, so the worker skips them.
	if n := len(sender.msgs); n != 1 {
		t.Fatalf("sent %d emails: %v", n, sender.msgs)
	}
	var managerEmail string
	if err := x.d.Admin.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, x.manager).Scan(&managerEmail); err != nil {
		t.Fatal(err)
	}
	if m := sender.msgs[0]; m.To != managerEmail || !strings.Contains(m.Subject, "changes requested") {
		t.Errorf("message %+v", m)
	}
}

// recorder is a mail sender that keeps what it is given.
type recorder struct{ msgs []notify.Message }

func (r *recorder) Send(_ context.Context, m notify.Message) (string, error) {
	r.msgs = append(r.msgs, m)
	return "<test@example.com>", nil
}
