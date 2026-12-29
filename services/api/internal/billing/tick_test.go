package billing_test

// The clock of the trial and the subscription, and the notices to the Owner
// (D-04, D-198, D-199): the worker's tick on its own role, and the email job of
// each notice with a sender that keeps what it was given.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
)

// mailbox is the mail transport of the tests; its next fail sends fail.
type mailbox struct {
	mu   sync.Mutex
	msgs []notify.Message
	fail int
}

func (m *mailbox) Send(_ context.Context, msg notify.Message) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail > 0 {
		m.fail--
		return "", errors.New("send refused")
	}
	m.msgs = append(m.msgs, msg)
	return fmt.Sprintf("<%d@menuly.localhost>", len(m.msgs)), nil
}

// take returns the emails sent since the last take.
func (m *mailbox) take() []notify.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.msgs
	m.msgs = nil
	return out
}

// tickAt moves the clock and runs the worker's tick.
func (e *env) tickAt(t time.Time) {
	e.t.Helper()
	e.clock = t
	if err := billing.Tick(e.t.Context(), e.d.Pools.Platform, t); err != nil {
		e.t.Fatalf("tick at %v: %v", t, err)
	}
}

func (e *env) noticeWorker(box *mailbox) *notify.OwnerNoticeEmailWorker {
	return &notify.OwnerNoticeEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: e.d.Pools.Platform, Sender: box,
		Domain: testDomain, Logger: slog.New(slog.DiscardHandler)}, Now: e.now}
}

// emailJobs returns the queued email jobs of notices, oldest first.
func (e *env) emailJobs() (ids []int64, args []billing.OwnerNoticeArgs) {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT id, args FROM river.river_job WHERE kind = 'notify.owner_notice' ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	var raw []byte
	if _, err := pgx.ForEachRow(rows, []any{&id, &raw}, func() error {
		var a billing.OwnerNoticeArgs
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		ids, args = append(ids, id), append(args, a)
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	return ids, args
}

func (e *env) work(box *mailbox, a billing.OwnerNoticeArgs) error {
	e.t.Helper()
	return e.noticeWorker(box).Work(audit.WithSource(e.t.Context(), "worker"), &river.Job[billing.OwnerNoticeArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Kind: billing.OwnerNoticeKind}, Args: a})
}

// mail runs every queued email job, as the worker does, and returns what was
// sent. A job that fails stays for its retry.
func (e *env) mail(box *mailbox) []notify.Message {
	e.t.Helper()
	ids, args := e.emailJobs()
	for i, a := range args {
		if err := e.work(box, a); err != nil {
			e.t.Logf("email job: %v", err)
			continue
		}
		e.exec(`DELETE FROM river.river_job WHERE id = $1`, ids[i])
	}
	return box.take()
}

func subjects(msgs []notify.Message) []string {
	out := []string{}
	for _, m := range msgs {
		out = append(out, m.Subject)
	}
	return out
}

// notices are the notices of rid as "kind date state", by the day they were due.
func (e *env) notices(rid uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(), `SELECT kind || ' ' || to_char(event_on, 'MM-DD') || ' ' ||
		CASE WHEN emailed_at IS NOT NULL THEN 'sent' WHEN skipped_at IS NOT NULL THEN 'skipped' ELSE 'pending' END
		FROM owner_notices WHERE restaurant_id = $1 ORDER BY due_on, created_at, kind`, rid)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) wantNotices(rid uuid.UUID, want ...string) {
	e.t.Helper()
	if got := e.notices(rid); !slices.Equal(got, want) {
		e.t.Errorf("at %v: notices %q, want %q", e.clock.In(india), got, want)
	}
}

// step is a tick and the emails it leads to: the subject and a part of the text,
// or nothing.
type step struct {
	at            time.Time
	subject, text string
}

func (e *env) walk(box *mailbox, rid uuid.UUID, steps []step) {
	e.t.Helper()
	for _, s := range steps {
		e.tickAt(s.at)
		msgs := e.mail(box)
		switch {
		case s.subject == "" && len(msgs) == 0:
		case s.subject == "" || len(msgs) != 1:
			e.t.Errorf("at %v: emails %q, want %q", s.at, subjects(msgs), s.subject)
		case msgs[0].Subject != s.subject || !strings.Contains(msgs[0].Text, s.text):
			e.t.Errorf("at %v: %q\n%s\nwant %q with %q", s.at, msgs[0].Subject, msgs[0].Text, s.subject, s.text)
		case !strings.Contains(msgs[0].Text, "https://app.menuly.localhost/r/"+rid.String()) ||
			!strings.Contains(msgs[0].Text, "Test alpha"):
			e.t.Errorf("at %v: no link or restaurant:\n%s", s.at, msgs[0].Text)
		}
	}
}

// Every reminder goes on its day, from 10:00 in India, once.
func TestReminderDays(t *testing.T) {
	t.Run("the trial", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.walk(box, restA, []step{
			{at: at(1, 2, 12, 0)},
			{at: at(1, 23, 23, 0)},
			{at: at(1, 24, 9, 59)},
			{at(1, 24, 10, 0), "Your menu pauses on 31 January 2026", "Your free trial is over by then. To keep the menu online, tell Menuly before that day."},
			{at: at(1, 24, 10, 5)},
			{at: at(1, 27, 12, 0)},
			{at(1, 28, 10, 0), "Your menu pauses on 31 January 2026", "Your free trial is over by then."},
			{at(1, 30, 10, 0), "Your menu pauses on 31 January 2026", "Your free trial is over by then."},
			{at: at(1, 31, 10, 0)},
			{at(1, 31, 12, 0), "Your menu is paused", "Your free trial has ended. Diners see that the menu is not available. " +
				"Everything you entered is kept, and you can look at it until 1 March 2026. Tell Menuly to switch it on again."},
			{at: at(2, 22, 12, 0)},
			{at(2, 23, 10, 0), "Your dashboard closes on 2 March 2026", "Your menu is paused. From that day you can no longer " +
				"sign in to this restaurant. Your data is kept, and Menuly can switch everything on again."},
			{at: at(3, 1, 10, 0)},
			{at: at(3, 2, 12, 0)},
			{at: at(3, 3, 10, 0)},
		})
		e.wantNotices(restA, "trial_7 01-31 sent", "trial_3 01-31 sent", "trial_1 01-31 sent", "trial_paused 01-31 sent",
			"access_7 03-02 sent")
		e.wantStanding(restA, "paused none recovery_ended trial_ended")
	})
	t.Run("a subscription", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 20, 9, 0)
		e.pay(restA, "2026-02-10")
		e.walk(box, restA, []step{
			{at: at(1, 30, 12, 0)},
			{at: at(2, 10, 23, 0)},
			{at: at(2, 11, 9, 59)},
			{at(2, 11, 10, 0), "Your subscription has ended", "Your menu stays online until 17 February 2026."},
			{at: at(2, 16, 12, 0)},
			{at(2, 17, 10, 0), "Your menu pauses tomorrow", "Your subscription ended on 10 February 2026."},
			{at: at(2, 17, 23, 0)},
			{at(2, 18, 10, 0), "Your menu is paused", "Your subscription has ended. Diners see that the menu is not available. " +
				"Everything you entered is kept, and you can look at it until 19 March 2026. Tell Menuly to switch it on again."},
			{at: at(3, 12, 12, 0)},
			{at(3, 13, 10, 0), "Your dashboard closes on 20 March 2026", "Your menu is paused."},
		})
		e.wantNotices(restA, "grace_started 02-18 sent", "grace_last 02-18 sent", "lapse_paused 02-18 sent", "access_7 03-20 sent")
	})
}

// A reminder that is late is sent once with the true date; one that a later one
// replaces is skipped.
func TestLateReminders(t *testing.T) {
	const pauses = "Your menu pauses on 31 January 2026"
	t.Run("silent from 7 days before to 2 days before", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.walk(box, restA, []step{{at: at(1, 23, 12, 0)}, {at(1, 29, 11, 0), pauses, "Your free trial is over by then."},
			{at: at(1, 29, 11, 5)}})
		e.wantNotices(restA, "trial_7 01-31 skipped", "trial_3 01-31 sent")
	})
	// The pause dates from the trial's end, when it was due (billing.Work).
	t.Run("silent over the whole trial", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.walk(box, restA, []step{{at(2, 2, 11, 0), "Your menu is paused", "until 1 March 2026"}, {at: at(2, 3, 11, 0)}})
		e.wantNotices(restA, "trial_paused 01-31 sent")
	})
	t.Run("silent until the dashboard almost closed", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 31, 12, 0))
		e.exec(`DELETE FROM owner_notices`)
		e.exec(`DELETE FROM river.river_job WHERE kind = 'notify.owner_notice'`)
		e.walk(box, restA, []step{{at(2, 27, 11, 0), "Your dashboard closes on 2 March 2026", "Your menu is paused."}})
		e.wantNotices(restA, "trial_paused 01-31 skipped", "access_7 03-02 sent")
	})
	t.Run("a failed email that a later one replaces", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{fail: 1}
		e.publish(restA)
		e.walk(box, restA, []step{{at: at(1, 24, 10, 0)}})
		e.wantNotices(restA, "trial_7 01-31 pending")
		e.walk(box, restA, []step{{at(1, 28, 10, 0), pauses, "Your free trial is over by then."}})
		e.wantNotices(restA, "trial_7 01-31 skipped", "trial_3 01-31 sent")
	})
}

// Nothing is said about a trial that was paid for or moved, also when the
// reminder was written already.
func TestPaymentStopsReminders(t *testing.T) {
	t.Run("paid", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 24, 10, 0))
		e.pay(restA, "2026-03-31")
		e.walk(box, restA, []step{{at: at(1, 24, 10, 5)}, {at: at(1, 28, 10, 0)}, {at: at(1, 30, 10, 0)}, {at: at(1, 31, 12, 0)}})
		e.wantNotices(restA, "trial_7 01-31 skipped")
	})
	t.Run("paid after the pause", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 31, 12, 0))
		e.pay(restA, "2026-03-31")
		if msgs := e.mail(box); len(msgs) != 0 {
			t.Errorf("emails %q after the payment", subjects(msgs))
		}
		e.wantNotices(restA, "trial_paused 01-31 skipped")
	})
	t.Run("a moved end of a test restaurant's trial", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 24, 10, 0))
		e.clock = at(1, 24, 10, 1)
		e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"),
			map[string]any{"ends_at": at(2, 14, 12, 0)}, 204, "")
		e.walk(box, restA, []step{{at: at(1, 24, 10, 5)}, {at(2, 7, 10, 0), "Your menu pauses on 14 February 2026", "Your free trial is over by then."}})
		e.wantNotices(restA, "trial_7 01-31 skipped", "trial_7 02-14 sent")
	})
}

// A restaurant that takes orders pauses at 05:00, and its reminders count from
// the day of that pause.
func TestPauseAtFive(t *testing.T) {
	e, box := newEnv(t), &mailbox{}
	e.publish(restA)
	e.floor(restA)
	const pauses = "Your menu pauses on 1 February 2026"
	e.walk(box, restA, []step{{at: at(1, 24, 10, 0)}, {at(1, 25, 10, 0), pauses, ""}, {at(1, 29, 10, 0), pauses, ""},
		{at(1, 31, 10, 0), pauses, ""}, {at: at(1, 31, 12, 0)}})
	e.wantStanding(restA, "active full - trial_ended")
	e.wantEvents(restA, "trial.expired")
	e.tickAt(at(2, 1, 4, 59))
	e.wantStanding(restA, "active full - trial_ended")
	e.tickAt(at(2, 1, 5, 0))
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	e.wantEvents(restA, "menu.paused", `{"by": "trial"}`)
	e.wantEvents(restA, "trial.expired",
		`{"trial_ends_at": "2026-01-31T06:30:00Z", "recovery_ends_at": "2026-03-02T23:30:00Z"}`)
	if msgs := e.mail(box); len(msgs) != 0 {
		t.Errorf("before 10:00: emails %q", subjects(msgs))
	}
	e.walk(box, restA, []step{{at(2, 1, 10, 0), "Your menu is paused", "until 2 March 2026"}})
}

// The events of the subscription's end and of the recovery period's, and that a
// team action which settles first records them as the tick would.
func TestTickRecordsEvents(t *testing.T) {
	t.Run("a subscription and the recovery period", func(t *testing.T) {
		e := newEnv(t)
		e.publish(restA)
		e.login(e.owner)
		e.login(e.manager)
		e.clock = at(1, 20, 9, 0)
		e.pay(restA, "2026-02-10")
		e.tickAt(at(2, 11, 0, 0))
		e.wantStanding(restA, "active full - grace")
		e.wantEvents(restA, "subscription.grace_started", `{"grace_ends_at": "2026-02-17T18:30:00Z"}`)
		e.wantEvents(restA, "subscription.grace_ended")
		e.tickAt(at(2, 18, 0, 0))
		e.wantStanding(restA, "paused read_only paid_lapse lapsed")
		e.wantEvents(restA, "subscription.grace_ended", `{"grace_ends_at": "2026-02-17T18:30:00Z"}`)
		e.wantEvents(restA, "menu.paused", `{"by": "subscription"}`)
		e.wantEvents(restA, "trial.expired")
		e.wantEvents(restA, "trial.recovery_period_ended")
		e.tickAt(at(3, 20, 0, 0))
		e.wantStanding(restA, "paused none recovery_ended lapsed")
		e.wantEvents(restA, "trial.recovery_period_ended",
			`{"recovery_ends_at": "2026-03-19T18:30:00Z", "sessions_revoked": 2, "subscription_state": "lapsed"}`)
	})
	// The worker was silent through all the extra days, so it never saw them.
	t.Run("the extra days passed unseen", func(t *testing.T) {
		for _, orders := range []bool{false, true} {
			e := newEnv(t)
			e.publish(restA)
			if orders {
				e.floor(restA)
			}
			e.clock = at(1, 20, 9, 0)
			e.pay(restA, "2026-02-10")
			e.tickAt(at(2, 18, 1, 0))
			e.tickAt(at(2, 25, 12, 0))
			names := e.text(`SELECT string_agg(event_name, ' ' ORDER BY occurred_at, event_id) FROM audit_logs
				WHERE restaurant_id = $1 AND event_name IN ('subscription.grace_started', 'subscription.grace_ended', 'menu.paused')`,
				restA)
			if names != "subscription.grace_started subscription.grace_ended menu.paused" {
				t.Errorf("takes orders %v: events %q", orders, names)
			}
		}
	})
	t.Run("a team action settles first", func(t *testing.T) {
		e := newEnv(t)
		e.publish(restA)
		e.clock = at(1, 20, 9, 0)
		e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"),
			map[string]any{"ends_at": at(1, 19, 12, 0)}, 204, "")
		e.tickAt(at(1, 20, 9, 5))
		e.wantEvents(restA, "trial.expired",
			`{"trial_ends_at": "2026-01-19T06:30:00Z", "recovery_ends_at": "2026-02-18T06:30:00Z"}`)
		e.wantEvents(restA, "menu.paused", `{"by": "trial"}`)
	})
}

// A second tick, and two workers at once, change and write nothing more.
func TestTickTwiceIsQuiet(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	rows := func() string {
		return fmt.Sprint(e.count(`SELECT count(*) FROM owner_notices`), " notices, ",
			e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.owner_notice'`), " jobs, ",
			e.count(`SELECT count(*) FROM audit_logs WHERE event_name IN ('menu.paused', 'trial.expired')`), " events")
	}
	together := func(at time.Time) {
		t.Helper()
		e.clock = at
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := billing.Tick(context.Background(), e.d.Pools.Platform, at); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
	}
	e.tickAt(at(1, 24, 10, 0))
	e.tickAt(at(1, 24, 10, 0))
	if got := rows(); got != "2 notices, 2 jobs, 0 events" {
		t.Errorf("after two ticks: %s", got)
	}
	together(at(1, 28, 10, 0))
	if got := rows(); got != "4 notices, 4 jobs, 0 events" {
		t.Errorf("after two workers: %s", got)
	}
	together(at(1, 31, 12, 0))
	if got := rows(); got != "6 notices, 6 jobs, 4 events" {
		t.Errorf("after the pause: %s", got)
	}
}

// One restaurant's failure does not stop the others.
func TestTickGoesOnAfterAFailure(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	e.refuseUpdates(restA)
	e.clock = at(1, 31, 12, 0)
	if err := billing.Tick(t.Context(), e.d.Pools.Platform, e.clock); err == nil || !strings.Contains(err.Error(), restA.String()) {
		t.Errorf("tick: %v, want the failure of alpha", err)
	}
	e.wantStanding(restB, "paused read_only trial_ended trial_ended")
	e.wantStanding(restA, "active full - trialing")
	// No email says that a menu is paused which is not.
	e.wantNotices(restA)
}

// A restaurant that left is told nothing.
func TestNoReminderAfterLeaving(t *testing.T) {
	e, box := newEnv(t), &mailbox{}
	e.publish(restA)
	e.tickAt(at(1, 24, 10, 0))
	e.churn(restA)
	e.walk(box, restA, []step{{at: at(1, 28, 10, 0)}, {at: at(2, 2, 10, 0)}})
	e.wantNotices(restA, "trial_7 01-31 skipped")
}

// Without an active Owner a notice stays, and its job ends.
func TestNoticeWithoutAnOwner(t *testing.T) {
	e, box := newEnv(t), &mailbox{}
	e.publish(restA)
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, e.owner)
	e.tickAt(at(1, 24, 10, 0))
	if msgs := e.mail(box); len(msgs) != 0 {
		t.Errorf("emails %v", msgs)
	}
	e.tickAt(at(1, 24, 10, 5))
	e.wantNotices(restA, "trial_7 01-31 pending")
	if ids, _ := e.emailJobs(); len(ids) != 0 {
		t.Errorf("%d email jobs, want none", len(ids))
	}
}

// Menuly's pause is told each time (D-198), and the return only when the menu is
// really back.
func TestResumeNotice(t *testing.T) {
	const paused, back = "Menuly has paused your menu", "Your menu is online again"
	want := func(t *testing.T, msgs []notify.Message, subject ...string) {
		t.Helper()
		if got := subjects(msgs); !slices.Equal(got, subject) {
			t.Errorf("emails %q, want %q", got, subject)
		}
	}
	t.Run("twice on one day", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		for range 2 {
			e.pause(restA)
			msgs := e.mail(box)
			want(t, msgs, paused)
			if len(msgs) == 1 && (msgs[0].To != e.email(e.owner) || !strings.Contains(msgs[0].Text, "Diners see that the menu "+
				"is not available. You can still correct your menu and take orders by hand. Menuly switches it on again.")) {
				t.Errorf("to %s:\n%s", msgs[0].To, msgs[0].Text)
			}
			e.resume(restA)
			msgs = e.mail(box)
			want(t, msgs, back)
			if len(msgs) == 1 && !strings.Contains(msgs[0].Text, "Diners can open it now.") {
				t.Errorf("%s", msgs[0].Text)
			}
		}
		e.wantNotices(restA, "menuly_paused 01-10 sent", "menuly_resumed 01-10 sent", "menuly_paused 01-10 sent",
			"menuly_resumed 01-10 sent")
	})
	t.Run("the trial ended meanwhile", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		e.mail(box)
		e.tickAt(at(1, 31, 13, 0))
		e.resume(restA)
		want(t, e.mail(box), "Your menu is paused")
		e.wantNotices(restA, "menuly_paused 01-10 sent", "trial_paused 01-31 sent")
	})
	t.Run("overtaken before it was sent", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		e.resume(restA)
		want(t, e.mail(box), back)
		e.pause(restA)
		e.resume(restA)
		e.pause(restA)
		want(t, e.mail(box), paused)
		e.resume(restA)
		e.pause(restA)
		e.resume(restA)
		want(t, e.mail(box), back)
		e.wantNotices(restA, "menuly_paused 01-10 skipped", "menuly_resumed 01-10 sent", "menuly_paused 01-10 skipped",
			"menuly_resumed 01-10 skipped", "menuly_paused 01-10 sent", "menuly_resumed 01-10 skipped",
			"menuly_paused 01-10 skipped", "menuly_resumed 01-10 sent")
	})
	t.Run("a menu the trial paused already", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 31, 13, 0))
		e.mail(box)
		e.pause(restA)
		want(t, e.mail(box))
		e.wantNotices(restA, "trial_paused 01-31 sent")
	})
	t.Run("the trial ends before the email goes", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 31, 11, 0)
		e.pause(restA)
		e.tickAt(at(1, 31, 13, 0))
		want(t, e.mail(box), "Your menu is paused")
		e.wantNotices(restA, "menuly_paused 01-31 skipped", "trial_paused 01-31 sent")
	})
}

// Menuly's pause says nothing while the trial's pause is on. When that one is
// lifted and Menuly's stays, the Owner is told then, unless told already.
func TestMenulyPauseToldWhenTheOtherEnds(t *testing.T) {
	const paused = "Menuly has paused your menu"
	// trialThenMenuly is a menu the trial paused and Menuly paused after it.
	trialThenMenuly := func(t *testing.T) (*env, *mailbox) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 31, 13, 0))
		e.mail(box)
		e.pause(restA)
		if msgs := e.mail(box); len(msgs) != 0 {
			t.Fatalf("emails %q while the trial's pause is on", subjects(msgs))
		}
		return e, box
	}
	told := func(e *env, box *mailbox, want ...string) {
		e.t.Helper()
		if got := subjects(e.mail(box)); !slices.Equal(got, want) {
			e.t.Errorf("emails %q, want %q", got, want)
		}
	}
	t.Run("a payment", func(t *testing.T) {
		e, box := trialThenMenuly(t)
		e.pay(restA, "2026-03-31")
		e.wantStanding(restA, "paused full - active")
		told(e, box, paused)
		e.wantNotices(restA, "trial_paused 01-31 sent", "menuly_paused 01-31 sent")
		// A later payment lifts nothing and tells nothing.
		e.pay(restA, "2026-04-30")
		told(e, box)
	})
	t.Run("a moved end of a test restaurant's trial", func(t *testing.T) {
		e, box := trialThenMenuly(t)
		e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"),
			map[string]any{"ends_at": at(3, 10, 12, 0)}, 204, "")
		told(e, box, paused)
	})
	t.Run("told before the trial ended", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		told(e, box, paused)
		e.tickAt(at(1, 31, 13, 0))
		told(e, box, "Your menu is paused")
		e.pay(restA, "2026-03-31")
		told(e, box)
	})
	// An earlier pause's email does not count for this one.
	t.Run("told of an earlier pause only", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		e.resume(restA)
		told(e, box, "Your menu is online again")
		e.pause(restA)
		told(e, box, paused)
		e.resume(restA)
		told(e, box, "Your menu is online again")
		e.tickAt(at(1, 31, 13, 0))
		told(e, box, "Your menu is paused")
		e.pause(restA)
		e.pay(restA, "2026-03-31")
		told(e, box, paused)
	})
}

// While Menuly's pause is on, the reminders of a coming end keep their days and
// say what that end takes away: changing the menu.
func TestRemindersWhileMenulyPaused(t *testing.T) {
	const trial = "Menuly has paused your menu at the moment. When the trial is over, nothing can be changed any more. " +
		"To go on, tell Menuly before that day."
	t.Run("the trial", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		e.mail(box)
		const ends = "Your free trial ends on 31 January 2026"
		e.walk(box, restA, []step{{at(1, 24, 10, 0), ends, trial}, {at(1, 28, 10, 0), ends, trial},
			{at(1, 30, 10, 0), ends, trial}})
	})
	// The date is the day of the pause, as in the normal text, so that the last
	// reminder comes the day before.
	t.Run("a restaurant that takes orders", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.floor(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		e.mail(box)
		const ends = "Your free trial ends on 1 February 2026"
		e.walk(box, restA, []step{{at(1, 25, 10, 0), ends, trial}, {at(1, 29, 10, 0), ends, trial},
			{at(1, 31, 10, 0), ends, trial}})
	})
	t.Run("the extra days", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 20, 9, 0)
		e.pay(restA, "2026-02-10")
		e.pause(restA)
		e.mail(box)
		e.walk(box, restA, []step{
			{at(2, 11, 10, 0), "Your subscription has ended",
				"Menuly has paused your menu at the moment. You can change it until 17 February 2026."},
			{at(2, 17, 10, 0), "From tomorrow your menu cannot be changed",
				"Your subscription ended on 10 February 2026. To go on, tell Menuly."},
		})
	})
	t.Run("the text is chosen when the email is sent", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 24, 10, 0))
		e.pause(restA)
		if got := subjects(e.mail(box)); !slices.Equal(got,
			[]string{"Your free trial ends on 31 January 2026", "Menuly has paused your menu"}) {
			t.Errorf("paused after the reminder was written: %q", got)
		}
		e.tickAt(at(1, 28, 10, 0))
		e.resume(restA)
		if got := subjects(e.mail(box)); !slices.Equal(got,
			[]string{"Your menu pauses on 31 January 2026", "Your menu is online again"}) {
			t.Errorf("resumed after the reminder was written: %q", got)
		}
	})
}

// At a test restaurant that paid, a trial moved past the paid time is what ends:
// the reminders and the pause are the trial's.
func TestTrialMovedPastThePaidTime(t *testing.T) {
	e, box := newEnv(t), &mailbox{}
	e.publish(restA)
	e.clock = at(1, 20, 9, 0)
	e.pay(restA, "2026-02-10")
	e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"),
		map[string]any{"ends_at": at(3, 10, 12, 0)}, 204, "")
	e.walk(box, restA, []step{{at: at(2, 11, 10, 0)}, {at: at(2, 17, 10, 0)}})
	e.wantStanding(restA, "active full - trialing")
	e.walk(box, restA, []step{
		{at(3, 3, 10, 0), "Your menu pauses on 10 March 2026", "Your free trial is over by then."},
		{at(3, 10, 12, 0), "Your menu is paused", "Your free trial has ended."},
	})
	e.wantStanding(restA, "paused read_only trial_ended trial_ended")
	e.wantEvents(restA, "menu.paused", `{"by": "trial"}`)
	e.wantEvents(restA, "subscription.grace_started")
	e.wantEvents(restA, "subscription.grace_ended")
}

// A reminder skipped because a test trial's end moved is due again when the end
// moves back; one that a later reminder replaced stays skipped.
func TestReminderWhenTheEndMovesBack(t *testing.T) {
	move := func(e *env, to time.Time) {
		e.t.Helper()
		e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"), map[string]any{"ends_at": to}, 204, "")
	}
	t.Run("moved away and back", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 24, 10, 0))
		e.clock = at(1, 24, 10, 1)
		move(e, at(2, 14, 12, 0))
		if msgs := e.mail(box); len(msgs) != 0 {
			t.Errorf("emails %q of an end that moved", subjects(msgs))
		}
		move(e, trialEnd)
		e.walk(box, restA, []step{{at(1, 24, 10, 5), "Your menu pauses on 31 January 2026", ""}, {at: at(1, 24, 10, 10)}})
		e.wantNotices(restA, "trial_7 01-31 sent")
	})
	t.Run("replaced", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.walk(box, restA, []step{{at(1, 29, 11, 0), "Your menu pauses on 31 January 2026", ""}})
		move(e, at(2, 14, 12, 0))
		move(e, trialEnd)
		e.walk(box, restA, []step{{at: at(1, 29, 11, 5)}})
		e.wantNotices(restA, "trial_7 01-31 skipped", "trial_3 01-31 sent")
	})
}

// The job logs which restaurant failed, with a code and not the error's text.
func TestTickWorkerLogsTheFailedRestaurant(t *testing.T) {
	e := newEnv(t)
	e.publish(restA)
	e.publish(restB)
	e.refuseUpdates(restA)
	e.clock = at(1, 31, 12, 0)
	var logs bytes.Buffer
	w := &billing.TickWorker{Pool: e.d.Pools.Platform, Logger: slog.New(slog.NewJSONHandler(&logs, nil)), Now: e.now}
	if err := w.Work(t.Context(), &river.Job[billing.TickArgs]{}); err == nil {
		t.Error("the job did not fail")
	}
	got := logs.String()
	if !strings.Contains(got, `"restaurant_id":"`+restA.String()+`"`) || !strings.Contains(got, `"error_code":"tick_failed"`) ||
		strings.Contains(got, "refused") || strings.Contains(got, restB.String()) {
		t.Errorf("logged %s", got)
	}
}

// refuseUpdates makes every change of rid's subscription fail.
func (e *env) refuseUpdates(rid uuid.UUID) {
	e.t.Helper()
	e.exec(fmt.Sprintf(`CREATE FUNCTION refuse_updates() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.restaurant_id = '%s' THEN RAISE EXCEPTION 'refused'; END IF; RETURN NEW; END $$`, rid))
	e.exec(`CREATE TRIGGER refuse_updates BEFORE UPDATE ON subscriptions FOR EACH ROW EXECUTE FUNCTION refuse_updates()`)
}

func (e *env) email(user uuid.UUID) string {
	e.t.Helper()
	return e.text(`SELECT email FROM users WHERE id = $1`, user)
}

// A failed send leaves the notice for River's retry, and a second run sends
// nothing again.
func TestFailedEmailIsRetried(t *testing.T) {
	e, box := newEnv(t), &mailbox{fail: 1}
	e.publish(restA)
	e.tickAt(at(1, 24, 10, 0))
	_, args := e.emailJobs()
	if len(args) != 1 || args[0].RestaurantID != restA || args[0].NoticeID == uuid.Nil {
		t.Fatalf("jobs %+v, want one of alpha's notice", args)
	}
	if err := e.work(box, args[0]); err == nil {
		t.Fatal("a refused send did not fail the job")
	}
	e.wantNotices(restA, "trial_7 01-31 pending")
	e.wantEvents(restA, "trial.reminder_sent")
	for range 2 {
		if err := e.work(box, args[0]); err != nil {
			t.Fatal(err)
		}
	}
	if msgs := box.take(); len(msgs) != 1 || msgs[0].To != e.email(e.owner) {
		t.Errorf("emails %+v, want one to the Owner", msgs)
	}
	e.wantNotices(restA, "trial_7 01-31 sent")
	e.wantEvents(restA, "trial.reminder_sent", `{"channel": "email", "days_before_end": 7}`)
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND target_id = $1
		AND payload->>'template' = 'owner_notice'`, e.owner); n != 1 {
		t.Errorf("%d email.sent events", n)
	}
}

// The email is in the Owner's language, its date too.
func TestNoticeInTheOwnersLanguage(t *testing.T) {
	for locale, want := range map[string]string{
		"en": "31 January 2026", "kn": "ಜನವರಿ 31, 2026", "hi": "31 जनवरी 2026", "ta": "31 ஜனவரி, 2026",
	} {
		t.Run(locale, func(t *testing.T) {
			e, box := newEnv(t), &mailbox{}
			e.publish(restA)
			e.exec(`UPDATE users SET ui_locale = $2 WHERE id = $1`, e.owner, locale)
			e.tickAt(at(1, 24, 10, 0))
			if msgs := e.mail(box); len(msgs) != 1 || !strings.Contains(msgs[0].Subject, want) {
				t.Errorf("emails %+v, want %q in the subject", msgs, want)
			}
		})
	}
}

// Menuly resumes while the trial has paused the menu, which the Owner is not
// told of: they hear that the menu is back when a payment or a moved end of the
// trial makes it live (D-198).
func TestMenulyResumeToldWhenTheOtherPauseEnds(t *testing.T) {
	const paused, back, trial = "Menuly has paused your menu", "Your menu is online again", "Your menu is paused"
	told := func(e *env, box *mailbox, want ...string) {
		e.t.Helper()
		if got := subjects(e.mail(box)); !slices.Equal(got, want) {
			e.t.Errorf("emails %q, want %q", got, want)
		}
	}
	// pausedTrialResumed is a menu Menuly paused, the trial paused after it and
	// Menuly resumed then.
	pausedTrialResumed := func(t *testing.T) (*env, *mailbox) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		told(e, box, paused)
		e.tickAt(at(1, 31, 13, 0))
		told(e, box, trial)
		e.resume(restA)
		told(e, box)
		return e, box
	}
	t.Run("a payment", func(t *testing.T) {
		e, box := pausedTrialResumed(t)
		e.pay(restA, "2026-03-31")
		e.wantStanding(restA, "active full - active")
		told(e, box, back)
		e.wantNotices(restA, "menuly_paused 01-10 sent", "trial_paused 01-31 sent", "menuly_resumed 01-31 sent")
		// A later payment makes nothing live again.
		e.pay(restA, "2026-04-30")
		told(e, box)
	})
	t.Run("a moved end of a test restaurant's trial", func(t *testing.T) {
		e, box := pausedTrialResumed(t)
		e.expect(e.login(e.platform), "PUT", adm(restA, "/subscription/trial-end"),
			map[string]any{"ends_at": at(3, 10, 12, 0)}, 204, "")
		told(e, box, back)
	})
	t.Run("a payment without a pause of Menuly's", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.tickAt(at(1, 31, 13, 0))
		told(e, box, trial)
		e.pay(restA, "2026-03-31")
		told(e, box)
	})
	t.Run("told that it was back already", func(t *testing.T) {
		e, box := newEnv(t), &mailbox{}
		e.publish(restA)
		e.clock = at(1, 10, 9, 0)
		e.pause(restA)
		told(e, box, paused)
		e.resume(restA)
		told(e, box, back)
		e.tickAt(at(1, 31, 13, 0))
		told(e, box, trial)
		e.pay(restA, "2026-03-31")
		told(e, box)
	})
}
