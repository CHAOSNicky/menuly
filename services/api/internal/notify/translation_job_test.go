package notify_test

// Emails of review requests of translations (T8a Task 7).

import (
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
)

var decided = time.Date(2026, 12, 21, 10, 0, 0, 123456789, time.UTC)

const trLink = "https://admin." + domain + "/restaurants/%s/translations/kn"

// translationRequest adds the Kannada request r.req.
func (r *rvEnv) translationRequest(state string, pending int) {
	r.t.Helper()
	creator := r.user("sender@example.com", "internal", "active", "en")
	r.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, target_count, pending_count, sent_at, locale)
	        VALUES ($1, $2, 'Kannada', $3, $4, $5, $5, now(), 'kn')`, r.req, r.rid, state, creator, pending)
}

// sentBack adds n translations of r.req, sent back at, that editor wrote.
func (r *rvEnv) sentBack(editor uuid.UUID, at time.Time, n int) {
	r.t.Helper()
	for range n {
		id := uuid.New()
		r.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, label_text, source_sha256, name, origin, content_sha256, state,
		                                  editors, review_comment, created_by, submitted_at)
		        VALUES ($1, $2, 'kn', 'price_label_custom', $3, decode(repeat('ab', 32), 'hex'), 'ರಹಸ್ಯ', 'human', decode(repeat('cd', 32), 'hex'),
		                'changes_requested', $4, 'Secret comment', $5, now())`, id, r.rid, "Secret "+id.String()[24:], []uuid.UUID{editor}, editor)
		r.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256, decision, comment, decided_at)
		        VALUES ($1, $2, $3, 'text_translation', $4, decode(repeat('cd', 32), 'hex'), 'changes_requested', 'Secret comment', $5)`,
			uuid.New(), r.rid, r.req, id, at)
	}
}

// translator is an active Menuly Admin.
func (r *rvEnv) translator(email string) uuid.UUID {
	r.t.Helper()
	u := r.user(email, "internal", "active", "en")
	r.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, r.roles["menuly_admin"])
	return u
}

func (r *rvEnv) notifyTranslations(at time.Time, users ...uuid.UUID) {
	r.t.Helper()
	if err := r.tenantTx(users[0], func(tx pgx.Tx) error {
		return r.queue.TranslationChanges(r.t.Context(), tx, r.rid, r.req, at, users)
	}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rvEnv) runTranslationJobs() {
	r.t.Helper()
	ctx := audit.WithSource(r.t.Context(), "worker")
	w := &notify.TranslationChangesEmailWorker{ReviewMailer: r.changes.ReviewMailer}
	for _, b := range r.jobArgs(notify.TranslationChangesEmailKind) {
		var a notify.TranslationChangesEmailArgs
		if err := json.Unmarshal(b, &a); err != nil {
			r.t.Fatal(err)
		}
		if err := w.Work(ctx, &river.Job[notify.TranslationChangesEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: notify.TranslationChangesEmailKind}, Args: a}); err != nil {
			r.t.Fatalf("translation changes job: %v", err)
		}
	}
}

func (r *rvEnv) wantSkip(reason string) {
	r.t.Helper()
	if n := len(r.sender.all()); n != 0 {
		r.t.Fatalf("sent %d messages", n)
	}
	if !strings.Contains(r.logs.String(), reason) {
		r.t.Errorf("no skip reason %s in the log:\n%s", reason, r.logs.String())
	}
}

func TestReviewEmailNamesLanguage(t *testing.T) {
	for _, c := range []struct {
		count int
		want  string
	}{{1, "1 Kannada translation "}, {12, "12 Kannada translations "}} {
		r := newRvEnv(t)
		owner := r.member("owner@example.com", "owner", "active")
		r.translationRequest("sent_to_owner", c.count)
		if err := r.tenantTx(owner, func(tx pgx.Tx) error {
			return r.queue.ReviewSent(r.t.Context(), tx, r.rid, r.req, []uuid.UUID{owner})
		}); err != nil {
			t.Fatal(err)
		}
		r.runReviewJobs()
		got := r.sender.all()
		if len(got) != 1 || !strings.Contains(got[0].Text, c.want) || strings.Contains(got[0].Text, "changes for") || strings.Contains(got[0].Text, "change for") {
			t.Errorf("count %d: %+v", c.count, got)
		}
	}
}

func TestReviewEmailForItemsUnchanged(t *testing.T) {
	r := newRvEnv(t)
	owner := r.member("owner@example.com", "owner", "active")
	r.request("sent_to_owner")
	if err := r.tenantTx(owner, func(tx pgx.Tx) error {
		return r.queue.ReviewSent(r.t.Context(), tx, r.rid, r.req, []uuid.UUID{owner})
	}); err != nil {
		t.Fatal(err)
	}
	r.runReviewJobs()
	got := r.sender.all()
	if len(got) != 1 || !strings.Contains(got[0].Text, "has sent 3 changes for Bistro A") {
		t.Errorf("%+v", got)
	}
}

func TestTranslationChangesEmailOncePerBatch(t *testing.T) {
	r := newRvEnv(t)
	a, b := r.translator("a@example.com"), r.translator("b@example.com")
	r.translationRequest("sent_to_owner", 2)
	r.sentBack(a, decided, 2)
	r.sentBack(b, decided, 1)
	r.notifyTranslations(decided, a, b)
	r.notifyTranslations(decided, a, b)
	if n := len(r.jobArgs(notify.TranslationChangesEmailKind)); n != 2 {
		t.Fatalf("jobs: %d, want one per editor", n)
	}
	r.runTranslationJobs()
	got := r.recipients(r.sender.all())
	if len(r.sender.all()) != 2 {
		t.Fatalf("sent %v", got)
	}
	m := got["a@example.com"]
	if !strings.Contains(m.Text, "2 Kannada translations ") || !strings.Contains(m.Text, fmt.Sprintf(trLink, r.rid)) {
		t.Errorf("email:\n%s\n%s", m.Subject, m.Text)
	}
	if !strings.Contains(got["b@example.com"].Text, "1 Kannada translation ") {
		t.Errorf("email:\n%s", got["b@example.com"].Text)
	}
	if n := r.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND payload->>'template' = 'translation_changes_requested'`); n != 2 {
		t.Errorf("email.sent events: %d", n)
	}
	later := decided.Add(time.Hour)
	r.sentBack(a, later, 1)
	r.notifyTranslations(later, a)
	if n := len(r.jobArgs(notify.TranslationChangesEmailKind)); n != 3 {
		t.Errorf("jobs after a later batch: %d", n)
	}
}

func TestTranslationChangesEmailSkipsFormerReviewer(t *testing.T) {
	r := newRvEnv(t)
	former := r.user("former@example.com", "internal", "active", "en") // no role any more
	r.translationRequest("sent_to_owner", 1)
	r.sentBack(former, decided, 1)
	r.notifyTranslations(decided, former)
	r.runTranslationJobs()
	r.wantSkip("not_a_reviewer")
}

func TestTranslationChangesEmailSkipsUnassigned(t *testing.T) {
	r := newRvEnv(t)
	a := r.translator("a@example.com")
	r.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	r.translationRequest("sent_to_owner", 1)
	r.sentBack(a, decided, 1)
	r.notifyTranslations(decided, a)
	r.runTranslationJobs()
	r.wantSkip("not_a_reviewer")
}

func TestTranslationChangesEmailSkipsCorrected(t *testing.T) {
	r := newRvEnv(t)
	a := r.translator("a@example.com")
	r.translationRequest("sent_to_owner", 1)
	r.sentBack(a, decided, 1)
	r.notifyTranslations(decided, a)
	r.exec(`UPDATE translations SET state = 'discarded', version = version + 1 WHERE restaurant_id = $1`, r.rid)
	r.runTranslationJobs()
	r.wantSkip("nothing_to_correct")
}

func TestTranslationChangesEnqueuedByTenantRole(t *testing.T) {
	r := newRvEnv(t)
	a := r.translator("a@example.com")
	r.translationRequest("sent_to_owner", 1)
	r.notifyTranslations(decided, a)
	got := r.jobArgs(notify.TranslationChangesEmailKind)
	if len(got) != 1 {
		t.Fatalf("jobs: %d", len(got))
	}
	var args notify.TranslationChangesEmailArgs
	if err := json.Unmarshal(got[0], &args); err != nil {
		t.Fatal(err)
	}
	if args.RestaurantID != r.rid || args.ReviewRequestID != r.req || args.UserID != a || !args.DecidedAt.Equal(decided) {
		t.Errorf("args %+v", args)
	}
}

func TestTranslationTemplateHasNoContent(t *testing.T) {
	r := newRvEnv(t)
	a := r.translator("a@example.com")
	r.translationRequest("sent_to_owner", 1)
	r.sentBack(a, decided, 1)
	r.notifyTranslations(decided, a)
	r.runTranslationJobs()
	got := r.sender.all()
	if len(got) != 1 {
		t.Fatalf("sent %d", len(got))
	}
	for _, secret := range []string{"Secret", "ರಹಸ್ಯ", "{", "<no value>"} {
		if strings.Contains(got[0].Subject+got[0].Text, secret) {
			t.Errorf("the email holds %q:\n%s\n%s", secret, got[0].Subject, got[0].Text)
		}
	}
}
