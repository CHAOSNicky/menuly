package notify_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

const domain = "menuly.co.in"

// fakeSender keeps every message it is given; fail makes the next sends fail.
type fakeSender struct {
	mu   sync.Mutex
	msgs []notify.Message
	fail int
	n    int
}

func (f *fakeSender) Send(_ context.Context, m notify.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	if f.fail > 0 {
		f.fail--
		return "", errors.New("send refused")
	}
	f.n++
	return "<fake-" + strings.Repeat("x", f.n) + "@menuly.co.in>", nil
}

func (f *fakeSender) all() []notify.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]notify.Message(nil), f.msgs...)
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type env struct {
	t      *testing.T
	d      *dbtest.DB
	sender *fakeSender
	logs   *lockedBuffer
	w      *notify.AuthEmailWorker
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	e := &env{t: t, d: d, sender: &fakeSender{}, logs: &lockedBuffer{}}
	e.w = &notify.AuthEmailWorker{Pool: d.Pools.Platform, Sender: e.sender, Domain: domain,
		Logger: logging.New(e.logs, "test", "v1")}
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) user(email, kind, status, locale string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status, ui_locale) VALUES ($1, $2, 'Test User', $3, $4, $5)`,
		id, email, kind, status, locale)
	return id
}

func (e *env) token(user uuid.UUID, purpose string, expires time.Duration) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO auth_tokens (id, user_id, purpose, expires_at) VALUES ($1, $2, $3, $4)`,
		id, user, purpose, time.Now().Add(expires))
	return id
}

func (e *env) work(tokenID uuid.UUID) error {
	ctx := audit.WithSource(e.t.Context(), "worker")
	return e.w.Work(ctx, &river.Job[notify.AuthEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: "notify.auth_email"},
		Args: notify.AuthEmailArgs{TokenID: tokenID}})
}

var linkRe = regexp.MustCompile(`https://[a-z.]+/(reset|invite)#token=([A-Za-z0-9_-]{43})`)

// link returns the single link of a message and its raw token.
func link(t *testing.T, m notify.Message) (string, string) {
	t.Helper()
	all := linkRe.FindAllStringSubmatch(m.Text, -1)
	if len(all) == 0 {
		t.Fatalf("no link in %q", m.Text)
	}
	for _, l := range all[1:] {
		if l[0] != all[0][0] {
			t.Fatalf("two different links in %q", m.Text)
		}
	}
	return all[0][0], all[0][2]
}

func (e *env) storedHash(tokenID uuid.UUID) []byte {
	e.t.Helper()
	var h []byte
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT token_hash FROM auth_tokens WHERE id = $1`, tokenID).Scan(&h); err != nil {
		e.t.Fatal(err)
	}
	return h
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// The link of an invitation names the account's language after the token, in
// the fragment, so the page opens in it; a password reset link does not.
func TestInvitationLinkCarriesTheLanguage(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ email, status, purpose, locale, want string }{
		{"new@example.test", "invited", "invitation", "kn", "&lang=kn"},
		{"old@example.test", "active", "invitation", "en", "&lang=en"},
		{"reset@example.test", "active", "password_reset", "ta", ""},
	} {
		u := e.user(c.email, "restaurant", c.status, c.locale)
		if err := e.work(e.token(u, c.purpose, time.Hour)); err != nil {
			t.Fatal(err)
		}
		msgs := e.sender.all()
		m := msgs[len(msgs)-1]
		l, _ := link(t, m)
		if !strings.Contains(m.Text, l+c.want+"\n") {
			t.Errorf("%s: want %q right after the token in:\n%s", c.email, c.want, m.Text)
		}
	}
}

func TestAuthEmailJobMintsTokenAndSends(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")
	tok := e.token(u, "password_reset", identity.ResetLinkLifetime)
	if err := e.work(tok); err != nil {
		t.Fatal(err)
	}
	msgs := e.sender.all()
	if len(msgs) != 1 || msgs[0].To != "owner@example.test" || msgs[0].Subject == "" {
		t.Fatalf("messages: %+v", msgs)
	}
	l, raw := link(t, msgs[0])
	if !strings.HasPrefix(l, "https://app."+domain+"/reset#token=") {
		t.Fatalf("link %q", l)
	}
	if !bytes.Equal(e.storedHash(tok), identity.HashToken(raw)) {
		t.Fatal("the stored hash is not the hash of the sent token")
	}
	// The raw token is in no table: not in auth_tokens, not in the job table,
	// not in the audit log.
	for _, q := range []string{
		`SELECT count(*) FROM auth_tokens t WHERE t::text LIKE '%' || $1 || '%'`,
		`SELECT count(*) FROM river.river_job j WHERE j::text LIKE '%' || $1 || '%'`,
		`SELECT count(*) FROM audit_logs a WHERE a::text LIKE '%' || $1 || '%'`,
	} {
		if n := e.count(q, raw); n != 0 {
			t.Errorf("%s: %d rows hold the raw token", q, n)
		}
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND sent_at IS NOT NULL`, tok); n != 1 {
		t.Error("sent_at is not set")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND restaurant_id IS NULL
		AND actor_kind = 'system' AND source_app = 'worker' AND target_id = $1
		AND payload = '{"template": "password_reset", "provider_message_id": "<fake-x@menuly.co.in>"}'::jsonb`, u); n != 1 {
		t.Errorf("email.sent events: %d", n)
	}
}

func TestInternalLinksUseAdminHost(t *testing.T) {
	e := newEnv(t)
	staff := e.user("staff@example.test", "internal", "active", "en")
	invited := e.user("invited@example.test", "internal", "invited", "en")
	for _, c := range []struct {
		user    uuid.UUID
		purpose string
		prefix  string
	}{
		{staff, "password_reset", "https://admin." + domain + "/reset#token="},
		{invited, "invitation", "https://admin." + domain + "/invite#token="},
	} {
		tok := e.token(c.user, c.purpose, time.Hour)
		if err := e.work(tok); err != nil {
			t.Fatal(err)
		}
		msgs := e.sender.all()
		if l, _ := link(t, msgs[len(msgs)-1]); !strings.HasPrefix(l, c.prefix) {
			t.Errorf("%s link %q, want prefix %q", c.purpose, l, c.prefix)
		}
	}
	// A restaurant user's invitation goes to app.
	owner := e.user("owner@example.test", "restaurant", "invited", "en")
	if err := e.work(e.token(owner, "invitation", time.Hour)); err != nil {
		t.Fatal(err)
	}
	msgs := e.sender.all()
	if l, _ := link(t, msgs[len(msgs)-1]); !strings.HasPrefix(l, "https://app."+domain+"/invite#token=") {
		t.Errorf("restaurant invitation link %q", l)
	}
}

func TestLinksCarryTheLocalPort(t *testing.T) {
	e := newEnv(t)
	e.w.OriginPort = "8443"
	u := e.user("owner@example.test", "restaurant", "active", "en")
	if err := e.work(e.token(u, "password_reset", time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.sender.all()[0].Text, "https://app."+domain+":8443/reset#token=") {
		t.Fatalf("text %q", e.sender.all()[0].Text)
	}
}

func TestAuthEmailJobTwice(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")

	// A second run after sent_at sends nothing.
	tok := e.token(u, "password_reset", time.Hour)
	for i := 0; i < 2; i++ {
		if err := e.work(tok); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if n := len(e.sender.all()); n != 1 {
		t.Fatalf("two runs sent %d messages", n)
	}
	_, raw := link(t, e.sender.all()[0])
	if !bytes.Equal(e.storedHash(tok), identity.HashToken(raw)) {
		t.Fatal("the second run changed the token")
	}

	// A retry after a failed send mints a new token; the earlier one no
	// longer matches.
	e.sender.fail = 1
	tok2 := e.token(u, "password_reset", time.Hour)
	if err := e.work(tok2); err == nil {
		t.Fatal("a failed send did not fail the job")
	}
	_, raw1 := link(t, e.sender.all()[1])
	if err := e.work(tok2); err != nil {
		t.Fatal(err)
	}
	_, raw2 := link(t, e.sender.all()[2])
	if raw1 == raw2 {
		t.Fatal("the retry reused the token")
	}
	if !bytes.Equal(e.storedHash(tok2), identity.HashToken(raw2)) {
		t.Fatal("the stored hash is not the retry's")
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE token_hash = $1`, identity.HashToken(raw1)); n != 0 {
		t.Fatal("the earlier token still matches")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent'`); n != 2 {
		t.Fatalf("email.sent events: %d, want 2", n)
	}
}

func TestAuthEmailJobSkipsDeadTokens(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")
	disabled := e.user("disabled@example.test", "restaurant", "disabled", "en")
	expired := e.token(u, "password_reset", -time.Minute)
	used := e.token(u, "password_reset", time.Hour)
	e.exec(`UPDATE auth_tokens SET used_at = now() WHERE id = $1`, used)
	for _, tok := range []uuid.UUID{expired, used, e.token(disabled, "password_reset", time.Hour), uuid.New()} {
		if err := e.work(tok); err != nil {
			t.Fatalf("%s: %v", tok, err)
		}
	}
	if n := len(e.sender.all()); n != 0 {
		t.Fatalf("sent %d messages for dead tokens", n)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE token_hash IS NOT NULL`); n != 0 {
		t.Fatalf("minted %d tokens for dead tokens", n)
	}
	if err := e.work(uuid.Nil); err == nil {
		t.Fatal("a nil token ID was accepted")
	}
}

// The email of an auth link is in the language of the account (D-139), whatever
// the browser that asked for it; the event keeps the template's name.
func TestAuthEmailInTheUsersLanguage(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "ta")
	if err := e.work(e.token(u, "password_reset", time.Hour)); err != nil {
		t.Fatal(err)
	}
	m := e.sender.all()[0]
	l, _ := link(t, m)
	want, err := notify.Compose(notify.TemplatePasswordReset, "ta", m.To, l)
	if err != nil {
		t.Fatal(err)
	}
	en, err := notify.Compose(notify.TemplatePasswordReset, "en", m.To, l)
	if err != nil {
		t.Fatal(err)
	}
	if m != want || m.Subject == en.Subject {
		t.Fatalf("message %+v, want the Tamil template %+v", m, want)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND payload->>'template' = 'password_reset'`); n != 1 {
		t.Errorf("email.sent events: %d", n)
	}
}

func TestAuthEmailJobLogsNoLink(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")
	e.sender.fail = 1
	tok := e.token(u, "password_reset", time.Hour)
	_ = e.work(tok)
	if err := e.work(tok); err != nil {
		t.Fatal(err)
	}
	logs := e.logs.String()
	if !strings.Contains(logs, `"auth_id":"`+tok.String()) {
		t.Fatalf("the job logged nothing about the token: %s", logs)
	}
	for _, m := range e.sender.all() {
		_, raw := link(t, m)
		if strings.Contains(logs, raw) {
			t.Fatal("a raw token reached the log")
		}
	}
	for _, bad := range []string{"#token=", "owner@example.test", "/reset"} {
		if strings.Contains(logs, bad) {
			t.Fatalf("the log holds %q: %s", bad, logs)
		}
	}
}

// The API enqueues in a tenant transaction (app_tenant, no restaurant): the
// job row passes the auth_email policy only for the token the transaction
// names; the worker started by jobs.Run sends it.
func TestEnqueueFromTenantRunsInWorker(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")
	tok := e.token(u, "password_reset", time.Hour)
	q, err := notify.NewQueue(e.d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ { // unique by token: the second insert adds no row
		if err := db.InTenantTx(ctx, e.d.Pools.Tenant, db.Scope{UserID: u}, func(tx pgx.Tx) error {
			return q.Enqueue(ctx, tx, tok)
		}); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 1 {
		t.Fatalf("job rows: %d", n)
	}
	// Another tenant transaction does not see the job.
	other := e.user("other@example.test", "restaurant", "active", "en")
	if err := db.InTenantTx(ctx, e.d.Pools.Tenant, db.Scope{UserID: other}, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM river.river_job`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("another transaction sees %d jobs", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Nor can a transaction enqueue a job for a token it did not name, or
	// with more args than the token (auth_email). This transaction names no
	// restaurant; TestTenantIsolationExcludesAuthEmailJobs covers one that
	// does.
	for _, c := range []struct{ name, setting, args string }{
		{"no token named", "", `{"token_id": "` + tok.String() + `"}`},
		{"more args than the token", tok.String(), `{"token_id": "` + tok.String() + `", "x": 1}`},
	} {
		err := db.InTenantTx(ctx, e.d.Pools.Tenant, db.Scope{UserID: other}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.auth_token_id', $1, true)`, c.setting); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO river.river_job (kind, args) VALUES ('notify.auth_email', $1::jsonb)`, c.args)
			return err
		})
		if err == nil {
			t.Errorf("%s: the job was enqueued", c.name)
		}
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, e.w)
	runCtx, cancel := context.WithCancel(audit.WithSource(ctx, "worker"))
	done := make(chan error, 1)
	go func() {
		done <- jobs.Run(runCtx, e.d.Pools.Platform, workers, logging.New(e.logs, "test", "v1"), time.Second)
	}()
	deadline := time.Now().Add(15 * time.Second)
	for e.count(`SELECT count(*) FROM auth_tokens WHERE id = $1 AND sent_at IS NOT NULL`, tok) == 0 {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the worker did not send the email")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := len(e.sender.all()); n != 1 {
		t.Fatalf("sent %d messages", n)
	}
}

// tenant_isolation admits no notify.auth_email job, also one whose args carry
// the transaction's restaurant: the policy auth_email is the only way for
// app_tenant to insert, read or write that kind.
func TestTenantIsolationExcludesAuthEmailJobs(t *testing.T) {
	e := newEnv(t)
	u := e.user("owner@example.test", "restaurant", "active", "en")
	tok := e.token(u, "password_reset", time.Hour)
	rest := uuid.New()
	e.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'Test alpha')`, rest)
	ctx := context.Background()
	scope := db.Scope{RestaurantID: rest, UserID: u}
	withRestaurant := `{"token_id": "` + tok.String() + `", "restaurant_id": "` + rest.String() + `"}`
	tenantTx := func(setting string, fn func(tx pgx.Tx) error) error {
		return db.InTenantTx(ctx, e.d.Pools.Tenant, scope, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.auth_token_id', $1, true)`, setting); err != nil {
				return err
			}
			return fn(tx)
		})
	}

	for _, setting := range []string{"", tok.String()} {
		err := tenantTx(setting, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO river.river_job (kind, args) VALUES ('notify.auth_email', $1::jsonb)`, withRestaurant)
			return err
		})
		if err == nil {
			t.Errorf("token named %q: a notify.auth_email job with the restaurant was enqueued", setting)
		}
	}

	// One written by the platform is not visible through tenant_isolation.
	e.exec(`INSERT INTO river.river_job (kind, args) VALUES ('notify.auth_email', $1::jsonb)`, withRestaurant)
	if err := tenantTx("", func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("the restaurant's transaction sees %d notify.auth_email jobs", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// The restaurant's own jobs of other kinds are still admitted, and cannot
	// be turned into notify.auth_email.
	var id int64
	if err := tenantTx("", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO river.river_job (kind, args) VALUES ('test_x', $1::jsonb) RETURNING id`,
			`{"restaurant_id": "`+rest.String()+`"}`).Scan(&id)
	}); err != nil {
		t.Fatalf("a job of the restaurant: %v", err)
	}
	err := tenantTx(tok.String(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE river.river_job SET kind = 'notify.auth_email', args = args || jsonb_build_object('token_id', $2::text) WHERE id = $1`,
			id, tok.String())
		return err
	})
	if err == nil {
		t.Error("a job of the restaurant was turned into notify.auth_email")
	}
}
