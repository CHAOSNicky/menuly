package notify_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// tcEnv is the review fixture with the team changes worker, a dish with a name,
// an Owner and the team member who makes the changes.
type tcEnv struct {
	*rvEnv
	owner, team uuid.UUID
	worker      *notify.TeamChangesEmailWorker
}

func newTcEnv(t *testing.T) *tcEnv {
	t.Helper()
	r := newRvEnv(t)
	c := &tcEnv{rvEnv: r, owner: r.member("owner@example.com", "owner", "active"),
		team: r.user("maker@example.com", "internal", "active", "en")}
	r.revision("approved", c.team)
	r.exec(`UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, r.item, r.rev)
	c.worker = &notify.TeamChangesEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: r.d.Pools.Platform, Sender: r.sender,
		Domain: domain, Logger: logging.New(r.logs, "test", "v1")}}
	return c
}

// change records a change of the team, as teamchange does.
func (c *tcEnv) change(kind, subjectType string, subject uuid.UUID) uuid.UUID {
	c.t.Helper()
	id := uuid.New()
	c.exec(`INSERT INTO team_changes (id, restaurant_id, event_id, kind, subject_type, subject_id, made_by, made_at)
	        VALUES ($1, $2, $3, $4, $5, $6, $7, now())`, id, c.rid, uuid.New(), kind, subjectType, subject, c.team)
	return id
}

// told enqueues the email of a change made at.
func (c *tcEnv) told(at time.Time) {
	c.t.Helper()
	err := db.InRestaurantTx(context.Background(), c.d.Pools.Tenant, db.Scope{RestaurantID: c.rid, UserID: c.team}, func(tx pgx.Tx) error {
		return c.queue.TeamChanged(context.Background(), tx, c.rid, at)
	})
	if err != nil {
		c.t.Fatalf("enqueue: %v", err)
	}
}

func (c *tcEnv) run(w *notify.TeamChangesEmailWorker) {
	c.t.Helper()
	ctx := audit.WithSource(c.t.Context(), "worker")
	job := &river.Job[notify.TeamChangesEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: notify.TeamChangesEmailKind},
		Args: notify.TeamChangesEmailArgs{RestaurantID: c.rid, Window: time.Now().Truncate(10 * time.Minute)}}
	if err := w.Work(ctx, job); err != nil {
		c.t.Fatalf("team changes email job: %v", err)
	}
}

func (c *tcEnv) unsent() int {
	c.t.Helper()
	return c.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND emailed_at IS NULL`, c.rid)
}

func TestOneEmailPerWindow(t *testing.T) {
	c := newTcEnv(t)
	at := time.Date(2026, 12, 1, 10, 1, 0, 0, time.UTC)
	c.told(at)
	c.told(at.Add(8 * time.Minute))
	c.told(at.Add(10 * time.Minute))
	jobs := c.jobArgs(notify.TeamChangesEmailKind)
	if len(jobs) != 2 {
		t.Fatalf("%d jobs, want one for each window", len(jobs))
	}
	var a notify.TeamChangesEmailArgs
	if err := json.Unmarshal(jobs[0], &a); err != nil {
		t.Fatal(err)
	}
	window := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if a.RestaurantID != c.rid || !a.Window.Equal(window) {
		t.Errorf("args %+v, want the restaurant and the window %v", a, window)
	}
	if n := c.count(`SELECT count(*) FROM river.river_job WHERE kind = $1 AND scheduled_at = $2`,
		notify.TeamChangesEmailKind, window.Add(11*time.Minute)); n != 1 {
		t.Error("the job does not run one minute after its window ends")
	}
}

// hookSender does something while an email is on its way.
type hookSender struct {
	notify.Sender
	during func()
}

func (h hookSender) Send(ctx context.Context, m notify.Message) (string, error) {
	h.during()
	return h.Sender.Send(ctx, m)
}

func TestChangeDuringSendGoesToNextEmail(t *testing.T) {
	c := newTcEnv(t)
	c.change("text", "item", c.item)
	slow := *c.worker
	slow.Sender = hookSender{Sender: c.sender, during: func() { c.change("price", "item", c.item) }}
	c.run(&slow)
	if msgs := c.sender.all(); len(msgs) != 1 || strings.Contains(msgs[0].Text, "price") {
		t.Fatalf("first email: %+v", msgs)
	}
	if n := c.unsent(); n != 1 {
		t.Fatalf("%d changes unsent, want the one made during the send", n)
	}
	c.run(c.worker)
	msgs := c.sender.all()
	if len(msgs) != 2 || !strings.Contains(msgs[1].Text, "price changed") || strings.Contains(msgs[1].Text, "text changed") {
		t.Errorf("second email: %+v", msgs)
	}
}

func TestEmailRunTwiceSendsOnce(t *testing.T) {
	c := newTcEnv(t)
	c.change("text", "item", c.item)
	c.run(c.worker)
	c.run(c.worker)
	if n := len(c.sender.all()); n != 1 {
		t.Errorf("%d emails, want 1", n)
	}
	if n := c.unsent(); n != 0 {
		t.Errorf("%d changes not marked sent", n)
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND target_id = $1`, c.owner); n != 1 {
		t.Errorf("%d email.sent events, want 1", n)
	}
}

func TestEmailFailureLeavesChangesUnsent(t *testing.T) {
	c := newTcEnv(t)
	c.change("text", "item", c.item)
	c.sender.fail = 1
	ctx := audit.WithSource(t.Context(), "worker")
	err := c.worker.Work(ctx, &river.Job[notify.TeamChangesEmailArgs]{JobRow: &rivertype.JobRow{ID: 1},
		Args: notify.TeamChangesEmailArgs{RestaurantID: c.rid, Window: time.Now()}})
	if err == nil {
		t.Fatal("a refused send succeeded")
	}
	if n := c.unsent(); n != 1 {
		t.Errorf("%d changes unsent after a failed send, want 1", n)
	}
	c.run(c.worker)
	if n := c.unsent(); n != 0 {
		t.Errorf("%d changes unsent after the retry", n)
	}
}

func TestEmailOnlyToActiveOwner(t *testing.T) {
	c := newTcEnv(t)
	c.member("manager@example.com", "manager", "active")
	heir := c.member("heir@example.com", "manager", "active")
	// Ownership passes: the old Owner becomes a Manager.
	c.exec(`UPDATE restaurant_memberships SET is_owner = false, role_id = $2 WHERE user_id = $1`, c.owner, c.roles["manager"])
	c.exec(`UPDATE restaurant_memberships SET is_owner = true, role_id = $2 WHERE user_id = $1`, heir, c.roles["owner"])
	c.change("text", "item", c.item)
	c.run(c.worker)
	if msgs := c.sender.all(); len(msgs) != 1 || msgs[0].To != "heir@example.com" {
		t.Fatalf("emails %+v, want one to the new Owner", msgs)
	}

	c.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, heir)
	c.change("price", "item", c.item)
	c.run(c.worker)
	if n := len(c.sender.all()); n != 1 {
		t.Errorf("%d emails: one went to a disabled Owner", n)
	}
	if n := c.unsent(); n != 1 {
		t.Errorf("%d changes unsent, want the one nobody was told", n)
	}
}

func TestEmailHasNoPriceNoNoteNoAsker(t *testing.T) {
	c := newTcEnv(t)
	request := uuid.New()
	c.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
	        VALUES ($1, $2, 'Asker Person', 'phone', now(), 'a private note', $3, now())`, request, c.rid, c.team)
	c.change("price", "item", c.item)
	c.exec(`UPDATE team_changes SET change_request_id = $1, detail = '{"fields":["price"],"from":"12300","to":"45600"}'`, request)
	c.run(c.worker)
	msgs := c.sender.all()
	if len(msgs) != 1 {
		t.Fatalf("%d emails", len(msgs))
	}
	m := msgs[0]
	if !strings.Contains(m.Text, "Secret Special Dish: price changed") || !strings.Contains(m.Subject, "Bistro A") ||
		!strings.Contains(m.Text, "https://app."+domain+"/r/"+c.rid.String()) {
		t.Errorf("email %q\n%s", m.Subject, m.Text)
	}
	for _, leak := range []string{"123", "456", "Asker", "private note", "maker@example.com"} {
		if strings.Contains(m.Subject+m.Text, leak) {
			t.Errorf("the email holds %q:\n%s", leak, m.Text)
		}
	}
	for _, leak := range []string{"Secret Special Dish", "owner@example.com", "Asker", "private note"} {
		if strings.Contains(c.logs.String(), leak) {
			t.Errorf("the log holds %q", leak)
		}
	}
}

func TestEmailInOwnersLanguage(t *testing.T) {
	c := newTcEnv(t)
	c.exec(`UPDATE users SET ui_locale = 'kn' WHERE id = $1`, c.owner)
	c.change("text", "item", c.item)
	c.run(c.worker)
	msgs := c.sender.all()
	if len(msgs) != 1 || !strings.ContainsFunc(msgs[0].Subject, func(r rune) bool { return r >= 0x0C80 && r <= 0x0CFF }) ||
		strings.Contains(msgs[0].Text, "text changed") {
		t.Errorf("emails %+v, want Kannada", msgs)
	}
}

// Each subject is named as it is now, once per kind of change, at most 20
// lines.
func TestEmailLines(t *testing.T) {
	c := newTcEnv(t)
	cat := uuid.New()
	var menu uuid.UUID
	if err := c.d.Admin.QueryRow(t.Context(), `SELECT id FROM menus WHERE restaurant_id = $1`, c.rid).Scan(&menu); err != nil {
		t.Fatal(err)
	}
	c.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Sweets', 2)`, cat, c.rid, menu)
	c.change("text", "item", c.item)
	c.change("text", "item", c.item)
	c.change("visibility", "category", cat)
	c.change("languages", "restaurant", c.rid)
	c.run(c.worker)
	msgs := c.sender.all()
	if len(msgs) != 1 {
		t.Fatalf("%d emails", len(msgs))
	}
	if n := strings.Count(msgs[0].Text, "Secret Special Dish: text changed"); n != 1 {
		t.Errorf("the dish is named %d times:\n%s", n, msgs[0].Text)
	}
	for _, line := range []string{"Sweets: shown or hidden", "Menu languages changed"} {
		if !strings.Contains(msgs[0].Text, line) {
			t.Errorf("no line %q:\n%s", line, msgs[0].Text)
		}
	}

	for i := range 25 {
		id := uuid.New()
		c.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, $4, $5)`,
			id, c.rid, menu, fmt.Sprintf("Course %02d", i), 10+i)
		c.change("structure", "category", id)
	}
	c.run(c.worker)
	msgs = c.sender.all()
	if n := strings.Count(msgs[1].Text, "Course "); n != 20 || !strings.Contains(msgs[1].Text, "and 5 more") {
		t.Errorf("%d lines:\n%s", n, msgs[1].Text)
	}
	if n := c.unsent(); n != 0 {
		t.Errorf("%d changes unsent: the lines left out are not sent again", n)
	}
}
