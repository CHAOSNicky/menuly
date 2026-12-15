package identity_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var jobNow = time.Date(2027, 3, 1, 21, 0, 0, 0, time.UTC) // 02:30 IST on 2027-03-02

// jobFixture is a database with the system roles and one restaurant.
type jobFixture struct {
	*fixture
	rest uuid.UUID
}

func newJobFixture(t *testing.T) *jobFixture {
	t.Helper()
	f := newFixture(t)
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
	jf := &jobFixture{fixture: f, rest: uuid.New()}
	jf.exec(t, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha')`, jf.rest)
	return jf
}

func (f *jobFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f *jobFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// invitation inserts an invited membership of a new user and its invitation
// token, expiring at expires.
func (f *jobFixture) invitation(t *testing.T, expires time.Time) (token, membership uuid.UUID) {
	t.Helper()
	user, token, membership := uuid.New(), uuid.New(), uuid.New()
	f.exec(t, `INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Invited', 'restaurant', 'invited')`, user, user.String()+"@example.test")
	f.exec(t, `INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, status)
		VALUES ($1, $2, $3, (SELECT id FROM roles WHERE key = 'staff'), 'invited')`, membership, f.rest, user)
	f.exec(t, `INSERT INTO auth_tokens (id, user_id, purpose, token_hash, membership_ids, expires_at, created_at)
		VALUES ($1, $2, 'invitation', $3, $4, $5, $6)`, token, user, token[:], []uuid.UUID{membership}, expires, expires.Add(-7*24*time.Hour))
	return token, membership
}

func (f *jobFixture) expiredEvents(t *testing.T, token uuid.UUID) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_expired' AND payload->>'invitation_id' = $1`, token.String())
}

func TestExpireInvitationsOnce(t *testing.T) {
	f := newJobFixture(t)
	ctx := context.Background()
	expired, membership := f.invitation(t, jobNow.Add(-time.Hour))
	live, _ := f.invitation(t, jobNow.Add(time.Hour))
	used, _ := f.invitation(t, jobNow.Add(-time.Hour))
	f.exec(t, `UPDATE auth_tokens SET used_at = $2 WHERE id = $1`, used, jobNow.Add(-48*time.Hour))
	reset := uuid.New()
	f.exec(t, `INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'password_reset', $3, $4)`,
		reset, f.user, reset[:], jobNow.Add(-time.Hour))

	for run := 1; run <= 2; run++ {
		n, err := identity.ExpireInvitations(ctx, f.d.Pools.Platform, jobNow)
		if err != nil {
			t.Fatal(err)
		}
		if want := map[int]int{1: 1, 2: 0}[run]; n != want {
			t.Errorf("run %d expired %d tokens, want %d", run, n, want)
		}
	}
	if got := f.expiredEvents(t, expired); got != 1 {
		t.Errorf("expired invitation: %d events, want 1", got)
	}
	for name, id := range map[string]uuid.UUID{"live": live, "used": used, "reset": reset} {
		if got := f.expiredEvents(t, id); got != 0 {
			t.Errorf("%s token: %d events, want 0", name, got)
		}
	}
	// The event is a restaurant event of the invited membership's restaurant,
	// acting as the system.
	var rid uuid.UUID
	var kind, source string
	if err := f.d.Admin.QueryRow(ctx, `SELECT restaurant_id, actor_kind, source_app FROM audit_logs WHERE event_name = 'user.invitation_expired'`).
		Scan(&rid, &kind, &source); err != nil {
		t.Fatal(err)
	}
	if rid != f.rest || kind != "system" {
		t.Errorf("event restaurant %s actor %s, want %s system", rid, kind, f.rest)
	}
	// The token is marked, and no longer works: a use needs a live token.
	if f.count(t, `SELECT count(*) FROM auth_tokens WHERE id = $1 AND expired_at IS NOT NULL`, expired) != 1 ||
		f.count(t, `SELECT count(*) FROM auth_tokens WHERE id = ANY($1) AND expired_at IS NOT NULL`, []uuid.UUID{live, used, reset}) != 0 {
		t.Error("expired_at is set on the wrong tokens")
	}
	// The invited membership stays invited: doc 05 §3.2 gives an invitation's
	// expiry no effect on it, and a new invitation reuses it.
	if got := f.count(t, `SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND status = 'invited'`, membership); got != 1 {
		t.Error("the invited membership changed")
	}
}

func TestExpireInvitationsConcurrentRunsRecordOnce(t *testing.T) {
	f := newJobFixture(t)
	var tokens []uuid.UUID
	for range 5 {
		tok, _ := f.invitation(t, jobNow.Add(-time.Hour))
		tokens = append(tokens, tok)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	total := make(chan int, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := identity.ExpireInvitations(context.Background(), f.d.Pools.Platform, jobNow)
			errs <- err
			total <- n
		}()
	}
	wg.Wait()
	close(errs)
	close(total)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	sum := 0
	for n := range total {
		sum += n
	}
	if sum != len(tokens) {
		t.Errorf("runs expired %d tokens in total, want %d", sum, len(tokens))
	}
	for _, tok := range tokens {
		if got := f.expiredEvents(t, tok); got != 1 {
			t.Errorf("token %s: %d events, want 1", tok, got)
		}
	}
}

func TestExpireInvitationWithoutMembershipIsAPlatformEvent(t *testing.T) {
	f := newJobFixture(t)
	user, tok := uuid.New(), uuid.New()
	f.exec(t, `INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, 'staff@example.test', 'Invited', 'internal', 'invited')`, user)
	f.exec(t, `INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'invitation', $3, $4)`,
		tok, user, tok[:], jobNow.Add(-time.Minute))
	if _, err := identity.ExpireInvitations(context.Background(), f.d.Pools.Platform, jobNow); err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, `SELECT count(*) FROM audit_logs WHERE event_name = 'user.invitation_expired' AND restaurant_id IS NULL AND payload->>'invitation_id' = $1`, tok.String()); got != 1 {
		t.Errorf("%d platform events, want 1", got)
	}
}

// seedPurgeRows inserts one row of each table at each of the two ages: past
// its expiry by 31 days, and by 29 days.
func (f *jobFixture) seedPurgeRows(t *testing.T) {
	t.Helper()
	for _, age := range []time.Duration{31 * 24 * time.Hour, 29 * 24 * time.Hour} {
		past := jobNow.Add(-age)
		f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, app, created_at, last_seen_at, idle_expires_at, absolute_expires_at)
			VALUES ($1, $2, $3, 'restaurant', $4, $4, $5, $5)`, uuid.New(), f.user, []byte(uuid.NewString()), past.Add(-24*time.Hour), past)
		f.exec(t, `INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'password_reset', $3, $4)`,
			uuid.New(), f.user, []byte(uuid.NewString()), past)
		f.exec(t, `INSERT INTO auth_failures (key, window_start, count) VALUES ($1, $2, 3), ($3, $2, 5)`,
			"user:"+f.user.String(), past, "lock:user:"+f.user.String())
	}
	// A session revoked 31 days ago is purged though its expiry is later; a
	// live session and a recent failure stay.
	f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, app, created_at, last_seen_at, idle_expires_at, absolute_expires_at, revoked_at)
		VALUES ($1, $2, 'revoked-old', 'restaurant', $3, $3, $4, $4, $5)`, uuid.New(), f.user, jobNow.Add(-40*24*time.Hour), jobNow.Add(24*time.Hour), jobNow.Add(-31*24*time.Hour))
	f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, app, created_at, last_seen_at, idle_expires_at, absolute_expires_at)
		VALUES ($1, $2, 'live', 'restaurant', $3, $3, $4, $4)`, uuid.New(), f.user, jobNow.Add(-time.Hour), jobNow.Add(24*time.Hour))
	f.exec(t, `INSERT INTO auth_failures (key, window_start, count) VALUES ('user:recent', $1, 1)`, jobNow.Add(-time.Minute))
}

func (f *jobFixture) state(t *testing.T) string {
	t.Helper()
	var s string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT
		(SELECT coalesce(string_agg(token_hash::text, ',' ORDER BY token_hash), '') FROM sessions) || '|' ||
		(SELECT count(*) FROM auth_tokens) || '|' ||
		(SELECT coalesce(string_agg(key || '@' || window_start::text, ',' ORDER BY key, window_start), '') FROM auth_failures)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPurgeKeepsRecentRows(t *testing.T) {
	f := newJobFixture(t)
	f.seedPurgeRows(t)
	got, err := identity.PurgeExpired(context.Background(), f.d.Pools.Platform, jobNow)
	if err != nil {
		t.Fatal(err)
	}
	if got != (identity.PurgeCounts{Sessions: 2, Tokens: 1, AuthFailures: 2}) {
		t.Errorf("purged %+v", got)
	}
	// Left: the session expired 29 days ago and the live one; one token; the
	// failures of 29 days ago and the recent one.
	if n := f.count(t, `SELECT count(*) FROM sessions`); n != 2 {
		t.Errorf("%d sessions left, want 2", n)
	}
	if n := f.count(t, `SELECT count(*) FROM auth_tokens`); n != 1 {
		t.Errorf("%d tokens left, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM auth_failures`); n != 3 {
		t.Errorf("%d auth_failures left, want 3", n)
	}
	if n := f.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Errorf("%d users left, want 1: the purge deletes sessions, tokens and failures only", n)
	}
}

// An invitation nobody has recorded as expired yet keeps its token, however
// old: purging it would lose its user.invitation_expired event. A used or an
// already recorded one goes.
func TestPurgeKeepsUnrecordedExpiredInvitations(t *testing.T) {
	f := newJobFixture(t)
	old := jobNow.Add(-40 * 24 * time.Hour)
	unrecorded, _ := f.invitation(t, old)
	recorded, _ := f.invitation(t, old)
	used, _ := f.invitation(t, old)
	f.exec(t, `UPDATE auth_tokens SET expired_at = $2 WHERE id = $1`, recorded, old)
	f.exec(t, `UPDATE auth_tokens SET used_at = $2 WHERE id = $1`, used, old)

	got, err := identity.PurgeExpired(context.Background(), f.d.Pools.Platform, jobNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tokens != 2 {
		t.Errorf("purged %d tokens, want 2", got.Tokens)
	}
	if n := f.count(t, `SELECT count(*) FROM auth_tokens WHERE id = $1`, unrecorded); n != 1 {
		t.Error("the unrecorded expired invitation was purged")
	}
	// Once the expiry job has recorded it, the next purge may delete it.
	if _, err := identity.ExpireInvitations(context.Background(), f.d.Pools.Platform, jobNow); err != nil {
		t.Fatal(err)
	}
	if f.expiredEvents(t, unrecorded) != 1 {
		t.Fatal("the expiry job did not record the invitation")
	}
	if _, err := identity.PurgeExpired(context.Background(), f.d.Pools.Platform, jobNow); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM auth_tokens`); n != 0 {
		t.Errorf("%d tokens left after the recorded one was purged", n)
	}
}

// A session whose idle expiry is long past is purged though its absolute
// expiry is still ahead.
func TestPurgeUsesTheIdleExpiry(t *testing.T) {
	f := newJobFixture(t)
	f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, app, created_at, last_seen_at, idle_expires_at, absolute_expires_at)
		VALUES ($1, $2, 'idle-old', 'restaurant', $3, $3, $4, $5)`, uuid.New(), f.user, jobNow.Add(-40*24*time.Hour), jobNow.Add(-31*24*time.Hour), jobNow.Add(24*time.Hour))
	got, err := identity.PurgeExpired(context.Background(), f.d.Pools.Platform, jobNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sessions != 1 || f.count(t, `SELECT count(*) FROM sessions`) != 0 {
		t.Errorf("purged %+v, want the idle-expired session gone", got)
	}
}

func TestPurgeTwiceSameState(t *testing.T) {
	f := newJobFixture(t)
	f.seedPurgeRows(t)
	ctx := context.Background()
	if _, err := identity.PurgeExpired(ctx, f.d.Pools.Platform, jobNow); err != nil {
		t.Fatal(err)
	}
	after := f.state(t)
	again, err := identity.PurgeExpired(ctx, f.d.Pools.Platform, jobNow)
	if err != nil {
		t.Fatal(err)
	}
	if again != (identity.PurgeCounts{}) || f.state(t) != after {
		t.Errorf("second run purged %+v or changed the state", again)
	}
}

func TestPurgeBatchesLargeBacklog(t *testing.T) {
	f := newJobFixture(t)
	f.exec(t, `INSERT INTO auth_failures (key, window_start, count)
		SELECT 'ip:' || g, $1, 1 FROM generate_series(1, 2500) g`, jobNow.Add(-40*24*time.Hour))
	got, err := identity.PurgeExpired(context.Background(), f.d.Pools.Platform, jobNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.AuthFailures != 2500 || f.count(t, `SELECT count(*) FROM auth_failures`) != 0 {
		t.Errorf("purged %+v, want all 2500 failures", got)
	}
}

// The schedules are in IST (UTC+05:30, no daylight saving).
func TestJobSchedulesAreDailyInIST(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	for _, tc := range []struct {
		name  string
		sched interface{ Next(time.Time) time.Time }
		after time.Time
		want  time.Time
	}{
		{"expire before 02:30", identity.ExpireInvitationsSchedule, time.Date(2027, 3, 2, 1, 0, 0, 0, ist), time.Date(2027, 3, 2, 2, 30, 0, 0, ist)},
		{"expire at 02:30 exactly", identity.ExpireInvitationsSchedule, time.Date(2027, 3, 2, 2, 30, 0, 0, ist), time.Date(2027, 3, 3, 2, 30, 0, 0, ist)},
		{"expire after 02:30", identity.ExpireInvitationsSchedule, time.Date(2027, 3, 2, 12, 0, 0, 0, ist), time.Date(2027, 3, 3, 2, 30, 0, 0, ist)},
		{"expire from UTC, day rolls", identity.ExpireInvitationsSchedule, time.Date(2027, 3, 1, 21, 0, 0, 0, time.UTC), time.Date(2027, 3, 3, 2, 30, 0, 0, ist)},
		{"purge before 03:00", identity.PurgeExpiredSchedule, time.Date(2027, 3, 2, 2, 31, 0, 0, ist), time.Date(2027, 3, 2, 3, 0, 0, 0, ist)},
		{"purge from UTC", identity.PurgeExpiredSchedule, time.Date(2027, 3, 1, 21, 29, 59, 0, time.UTC), time.Date(2027, 3, 1, 21, 30, 0, 0, time.UTC)},
		{"purge after 03:00", identity.PurgeExpiredSchedule, time.Date(2027, 3, 2, 3, 0, 1, 0, ist), time.Date(2027, 3, 3, 3, 0, 0, 0, ist)},
	} {
		got := tc.sched.Next(tc.after)
		if got.Location().String() != "IST" {
			t.Errorf("%s: zone %s, want IST", tc.name, got.Location())
		}
		if !got.Equal(tc.want) {
			t.Errorf("%s: next %s, want %s", tc.name, got.In(ist), tc.want.In(ist))
		}
	}
}

// Both jobs run through River from the periodic table's workers, with empty
// args, and do their work.
func TestIdentityJobsRunThroughRiver(t *testing.T) {
	f := newJobFixture(t)
	tok, _ := f.invitation(t, time.Now().Add(-time.Hour))
	f.exec(t, `INSERT INTO auth_failures (key, window_start, count) VALUES ('ip:old', $1, 1)`, time.Now().Add(-40*24*time.Hour))

	workers := river.NewWorkers()
	identity.RegisterJobs(workers, f.d.Pools.Platform, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- jobs.Run(ctx, f.d.Pools.Platform, workers, logging.New(&syncLog{}, "test", "v1"), time.Second, identity.PeriodicJobs()...)
	}()
	pc, err := jobs.NewInsertClient(f.d.Pools.Platform)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []river.JobArgs{identity.ExpireInvitationsArgs{}, identity.PurgeExpiredArgs{}} {
		raw, _ := json.Marshal(args)
		if string(raw) != "{}" {
			t.Errorf("%s args = %s, want {}", args.Kind(), raw)
		}
		if _, err := pc.Insert(ctx, args, nil); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(15 * time.Second)
	for f.expiredEvents(t, tok) == 0 || f.count(t, `SELECT count(*) FROM auth_failures`) != 0 {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the jobs did not run")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type syncLog struct{ mu sync.Mutex }

func (s *syncLog) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return len(p), nil }
