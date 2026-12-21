package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

// rvEnv is the auth email fixture plus a restaurant with its roles, a review
// request and an item, and the review workers.
type rvEnv struct {
	*env
	rid, req, item, rev uuid.UUID
	queue               *notify.ReviewQueue
	review              *notify.ReviewEmailWorker
	changes             *notify.ChangesRequestedEmailWorker
	roles               map[string]uuid.UUID
}

func newRvEnv(t *testing.T) *rvEnv {
	t.Helper()
	e := newEnv(t)
	ctx := context.Background()
	tx, err := e.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := &rvEnv{env: e, rid: uuid.New(), req: uuid.New(), item: uuid.New(), rev: uuid.New(), roles: map[string]uuid.UUID{}}
	rows, err := e.d.Admin.Query(ctx, `SELECT key, id FROM roles`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var id uuid.UUID
		if err := rows.Scan(&k, &id); err != nil {
			t.Fatal(err)
		}
		r.roles[k] = id
	}
	rows.Close()
	if r.queue, err = notify.NewReviewQueue(e.d.Pools.Tenant); err != nil {
		t.Fatal(err)
	}
	log := logging.New(e.logs, "test", "v1")
	r.review = &notify.ReviewEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: e.d.Pools.Platform, Sender: e.sender, Domain: domain, Logger: log}}
	r.changes = &notify.ChangesRequestedEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: e.d.Pools.Platform, Sender: e.sender, Domain: domain, Logger: log}}

	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'bistro-a', 'Bistro A')`, r.rid)
	menu, cat := uuid.New(), uuid.New()
	e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, r.rid)
	e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Mains', 1)`, cat, r.rid, menu)
	e.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`, r.item, r.rid, cat)
	return r
}

// member adds an active restaurant user with role (a removed one when removed).
func (r *rvEnv) member(email, role, status string) uuid.UUID {
	r.t.Helper()
	u := r.user(email, "restaurant", "active", "en")
	r.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), r.rid, u, r.roles[role], role == "owner", status)
	return u
}

// request adds the review request in state, with three pending targets.
func (r *rvEnv) request(state string) {
	r.t.Helper()
	creator := r.user("team@example.com", "internal", "active", "en")
	r.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, target_count, pending_count, sent_at)
	        VALUES ($1, $2, 'Lunch menu', $3, $4, 3, 3, now())`, r.req, r.rid, state, creator)
}

// revision adds the item's revision in state, by an internal user.
func (r *rvEnv) revision(state string, editors ...uuid.UUID) {
	r.t.Helper()
	creator := r.user("editor-"+uuid.NewString()[:8]+"@example.com", "internal", "active", "en")
	r.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by, editors)
	        VALUES ($1, $2, $3, 1, 'Secret Special Dish', decode(repeat('ab', 32), 'hex'), $4, $5, $6)`,
		r.rev, r.rid, r.item, state, creator, append([]uuid.UUID{creator}, editors...))
}

// jobArgs returns the args of the queued jobs of kind.
func (r *rvEnv) jobArgs(kind string) [][]byte {
	r.t.Helper()
	rows, err := r.d.Admin.Query(context.Background(), `SELECT args FROM river.river_job WHERE kind = $1 ORDER BY id`, kind)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

// runReviewJobs works every queued review email job as the worker does.
func (r *rvEnv) runReviewJobs() {
	r.t.Helper()
	ctx := audit.WithSource(r.t.Context(), "worker")
	for _, b := range r.jobArgs(notify.ReviewEmailKind) {
		var a notify.ReviewEmailArgs
		if err := json.Unmarshal(b, &a); err != nil {
			r.t.Fatal(err)
		}
		if err := r.review.Work(ctx, &river.Job[notify.ReviewEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: notify.ReviewEmailKind}, Args: a}); err != nil {
			r.t.Fatalf("review email job: %v", err)
		}
	}
}

func (r *rvEnv) runChangesJobs() {
	r.t.Helper()
	ctx := audit.WithSource(r.t.Context(), "worker")
	for _, b := range r.jobArgs(notify.ChangesRequestedEmailKind) {
		var a notify.ChangesRequestedEmailArgs
		if err := json.Unmarshal(b, &a); err != nil {
			r.t.Fatal(err)
		}
		if err := r.changes.Work(ctx, &river.Job[notify.ChangesRequestedEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: notify.ChangesRequestedEmailKind}, Args: a}); err != nil {
			r.t.Fatalf("changes email job: %v", err)
		}
	}
}

func (r *rvEnv) tenantTx(user uuid.UUID, fn func(tx pgx.Tx) error) error {
	return db.InRestaurantTx(r.t.Context(), r.d.Pools.Tenant, db.Scope{RestaurantID: r.rid, UserID: user}, fn)
}

func (r *rvEnv) recipients(msgs []notify.Message) map[string]notify.Message {
	m := map[string]notify.Message{}
	for _, x := range msgs {
		m[x.To] = x
	}
	return m
}

func TestReviewEmailSentToOwnerAndManagers(t *testing.T) {
	r := newRvEnv(t)
	owner := r.member("owner@example.com", "owner", "active")
	manager := r.member("manager@example.com", "manager", "active")
	staff := r.member("staff@example.com", "staff", "active")
	removed := r.member("removed@example.com", "manager", "removed")
	r.request("sent_to_owner")
	r.revision("awaiting_approval")
	// The API enqueues the recipients it computed; the worker checks them again,
	// so Staff and a removed Manager get nothing even when named.
	if err := r.tenantTx(owner, func(tx pgx.Tx) error {
		return r.queue.ReviewSent(r.t.Context(), tx, r.rid, r.req, []uuid.UUID{owner, manager, staff, removed})
	}); err != nil {
		t.Fatal(err)
	}
	r.runReviewJobs()
	got := r.recipients(r.sender.all())
	if len(got) != 2 || len(r.sender.all()) != 2 {
		t.Fatalf("sent to %v", got)
	}
	m, ok := got["owner@example.com"]
	if !ok || got["manager@example.com"].To == "" {
		t.Fatalf("sent to %v", got)
	}
	if !strings.Contains(m.Subject, "Bistro A") {
		t.Errorf("subject %q", m.Subject)
	}
	for _, sent := range r.sender.all() { // D-103: no item content
		if strings.Contains(sent.Subject+sent.Text, "Secret Special Dish") {
			t.Errorf("the email carries an item name:\n%s\n%s", sent.Subject, sent.Text)
		}
	}
	if want := "https://app." + domain + "/r/" + r.rid.String() + "/reviews/" + r.req.String(); !strings.Contains(m.Text, want) {
		t.Errorf("body has no link %s:\n%s", want, m.Text)
	}
	if n := r.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND payload->>'template' = 'review_requested'`); n != 2 {
		t.Errorf("email.sent events: %d", n)
	}
	for _, u := range []uuid.UUID{owner, manager} {
		if n := r.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND target_id = $1 AND payload ? 'provider_message_id'`, u); n != 1 {
			t.Errorf("email.sent for %s: %d", u, n)
		}
	}
	// A recipient who left is skipped with a reason in the log, not an error.
	if !strings.Contains(r.logs.String(), "not_an_approver") {
		t.Errorf("no skip reason in the log:\n%s", r.logs.String())
	}
}

func TestReviewEmailSkippedAfterCancel(t *testing.T) {
	r := newRvEnv(t)
	owner := r.member("owner@example.com", "owner", "active")
	r.request("sent_to_owner")
	if err := r.tenantTx(owner, func(tx pgx.Tx) error {
		return r.queue.ReviewSent(r.t.Context(), tx, r.rid, r.req, []uuid.UUID{owner})
	}); err != nil {
		t.Fatal(err)
	}
	r.exec(`UPDATE review_requests SET state = 'cancelled' WHERE id = $1`, r.req)
	r.runReviewJobs()
	if n := len(r.sender.all()); n != 0 {
		t.Fatalf("sent %d messages for a cancelled request", n)
	}
	if n := r.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent'`); n != 0 {
		t.Errorf("email.sent events: %d", n)
	}
	if !strings.Contains(r.logs.String(), "not_sent") {
		t.Errorf("no skip reason in the log:\n%s", r.logs.String())
	}
	// A disabled user is skipped too.
	r.exec(`UPDATE review_requests SET state = 'sent_to_owner' WHERE id = $1`, r.req)
	r.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, owner)
	r.runReviewJobs()
	if n := len(r.sender.all()); n != 0 {
		t.Fatalf("sent %d messages to a disabled user", n)
	}
}

func TestChangesRequestedEmailToEditors(t *testing.T) {
	r := newRvEnv(t)
	manager := r.member("manager@example.com", "manager", "active")
	left := r.member("left@example.com", "manager", "removed")
	disabled := r.member("disabled@example.com", "manager", "active")
	r.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)
	r.revision("changes_requested", manager, left, disabled)
	var teamEditor uuid.UUID
	if err := r.d.Admin.QueryRow(r.t.Context(), `SELECT created_by FROM menu_item_revisions WHERE id = $1`, r.rev).Scan(&teamEditor); err != nil {
		t.Fatal(err)
	}
	r.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, teamEditor, r.roles["menuly_admin"])
	// An active internal editor whose roles were all removed no longer qualifies.
	noRole := r.user("norole@example.com", "internal", "active", "en")
	if err := r.tenantTx(manager, func(tx pgx.Tx) error {
		return r.queue.ChangesRequested(r.t.Context(), tx, r.rid, r.rev, []uuid.UUID{manager, teamEditor, noRole, left, disabled})
	}); err != nil {
		t.Fatal(err)
	}
	r.runChangesJobs()
	got := r.recipients(r.sender.all())
	if len(r.sender.all()) != 2 {
		t.Fatalf("sent to %v", got)
	}
	if _, ok := got["norole@example.com"]; ok || !strings.Contains(r.logs.String(), "not_an_editor") {
		t.Errorf("an internal editor without a role was emailed or no reason was logged:\n%s", r.logs.String())
	}
	item := r.item.String()
	if m := got["manager@example.com"]; !strings.Contains(m.Text, "https://app."+domain+"/r/"+r.rid.String()+"/menu/items/"+item) {
		t.Errorf("restaurant editor's link:\n%s", m.Text)
	}
	var teamEmail string
	if err := r.d.Admin.QueryRow(r.t.Context(), `SELECT email FROM users WHERE id = $1`, teamEditor).Scan(&teamEmail); err != nil {
		t.Fatal(err)
	}
	if m := got[teamEmail]; !strings.Contains(m.Text, "https://admin."+domain+"/restaurants/"+r.rid.String()+"/menu/items/"+item) {
		t.Errorf("team editor's link:\n%s", m.Text)
	}
	for _, m := range r.sender.all() {
		if strings.Contains(m.Subject+m.Text, "Secret Special Dish") {
			t.Errorf("the email carries item content:\n%s\n%s", m.Subject, m.Text)
		}
	}
	// A revision no longer changes_requested (a new revision replaced it) sends nothing.
	r.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE id = $1`, r.rev)
	r.runChangesJobs()
	if n := len(r.sender.all()); n != 2 {
		t.Errorf("sent %d messages after the revision was discarded", n)
	}
	if !strings.Contains(r.logs.String(), "not_changes_requested") {
		t.Errorf("no skip reason in the log:\n%s", r.logs.String())
	}
}

func TestReviewTemplatesRender(t *testing.T) {
	const link = "https://app.menuly.co.in/r/11111111-1111-1111-1111-111111111111/reviews/22222222-2222-2222-2222-222222222222"
	for _, c := range []struct {
		name, subject string
		count         int
	}{
		{notify.TemplateReviewRequested, "Menuly: review needed for Bistro A", 1},
		{notify.TemplateReviewRequested, "Menuly: review needed for Bistro A", 3},
		{notify.TemplateChangesRequested, "Menuly: changes requested for an item of Bistro A", 1},
	} {
		m, err := notify.ComposeReview(c.name, "owner@example.com", link, "Bistro A", c.count)
		if err != nil {
			t.Fatal(err)
		}
		if m.Subject != c.subject || m.To != "owner@example.com" {
			t.Errorf("%s: subject %q to %q", c.name, m.Subject, m.To)
		}
		if !strings.Contains(m.Text, link) {
			t.Errorf("%s: no link:\n%s", c.name, m.Text)
		}
		if strings.ContainsAny(m.Subject+m.Text, "{}") || strings.Contains(m.Text, "<no value>") {
			t.Errorf("%s: unrendered template:\n%s", c.name, m.Text)
		}
		if c.name == notify.TemplateReviewRequested {
			// Approval never publishes (D-13): the email must not suggest it does.
			if strings.Contains(m.Text, "until you approve") ||
				!strings.Contains(m.Text, "Approving does not change your public menu; the Menuly team publishes approved changes.") {
				t.Errorf("the review email misstates what approval does:\n%s", m.Text)
			}
			want := "3 changes"
			if c.count == 1 {
				want = "1 change "
			}
			if !strings.Contains(m.Text, want) {
				t.Errorf("count %d: want %q in\n%s", c.count, want, m.Text)
			}
		}
	}
}

func TestReviewEmailJobUniqueByArgs(t *testing.T) {
	r := newRvEnv(t)
	owner := r.member("owner@example.com", "owner", "active")
	manager := r.member("manager@example.com", "manager", "active")
	r.request("sent_to_owner")
	r.revision("changes_requested")
	if err := r.tenantTx(owner, func(tx pgx.Tx) error {
		for i := 0; i < 2; i++ {
			if err := r.queue.ReviewSent(r.t.Context(), tx, r.rid, r.req, []uuid.UUID{owner, manager}); err != nil {
				return err
			}
			if err := r.queue.ChangesRequested(r.t.Context(), tx, r.rid, r.rev, []uuid.UUID{manager}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n := len(r.jobArgs(notify.ReviewEmailKind)); n != 2 {
		t.Errorf("review email jobs: %d", n)
	}
	if n := len(r.jobArgs(notify.ChangesRequestedEmailKind)); n != 1 {
		t.Errorf("changes requested jobs: %d", n)
	}
	// A rolled-back transaction enqueues nothing.
	r2 := newRvEnv(t)
	o2 := r2.member("owner@example.com", "owner", "active")
	r2.request("sent_to_owner")
	errRollback := context.Canceled
	err := r2.tenantTx(o2, func(tx pgx.Tx) error {
		if err := r2.queue.ReviewSent(r2.t.Context(), tx, r2.rid, r2.req, []uuid.UUID{o2}); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("err %v", err)
	}
	if n := len(r2.jobArgs(notify.ReviewEmailKind)); n != 0 {
		t.Errorf("a rolled-back send left %d jobs", n)
	}
}

// TestChangesRequestedEmailFollowsAccess (review finding R7): the email goes
// only to an editor who can still open the item: a restaurant user whose role
// holds content.draft.edit (not one moved to Staff), an internal user who holds
// restaurants.draft.edit and sees the restaurant under the access mode (D-08:
// assigned to it when the mode is assigned_restaurants).
func TestChangesRequestedEmailFollowsAccess(t *testing.T) {
	r := newRvEnv(t)
	manager := r.member("manager@example.com", "manager", "active")
	staff := r.member("staff@example.com", "staff", "active") // a Manager who was moved to Staff
	assigned := r.user("assigned@example.com", "internal", "active", "en")
	unassigned := r.user("unassigned@example.com", "internal", "active", "en")
	for _, u := range []uuid.UUID{assigned, unassigned} {
		r.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, r.roles["menuly_admin"])
	}
	r.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, assigned, r.rid)
	r.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	r.revision("changes_requested", manager, staff, assigned, unassigned)
	if err := r.tenantTx(manager, func(tx pgx.Tx) error {
		return r.queue.ChangesRequested(r.t.Context(), tx, r.rid, r.rev, []uuid.UUID{manager, staff, assigned, unassigned})
	}); err != nil {
		t.Fatal(err)
	}
	r.runChangesJobs()
	got := r.recipients(r.sender.all())
	_, toManager := got["manager@example.com"]
	_, toAssigned := got["assigned@example.com"]
	if len(got) != 2 || !toManager || !toAssigned {
		t.Errorf("sent to %v; want the Manager and the assigned team member only", got)
	}
	if !strings.Contains(r.logs.String(), "not_a_member") || !strings.Contains(r.logs.String(), "not_an_editor") {
		t.Errorf("no skip reasons in the log:\n%s", r.logs.String())
	}
}
