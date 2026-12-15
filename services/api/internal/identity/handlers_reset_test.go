package identity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// mailbox runs the notify.auth_email jobs the API enqueued, with a fake
// sender, as the worker would.
type mailbox struct {
	msgs []notify.Message
}

func (m *mailbox) Send(_ context.Context, msg notify.Message) (string, error) {
	m.msgs = append(m.msgs, msg)
	return "<fake@menuly.co.in>", nil
}

var resetLinkRe = regexp.MustCompile(`https://(app|admin)\.menuly\.co\.in/reset#token=([A-Za-z0-9_-]{43})`)

// deliver runs every pending auth email job and returns the reset tokens
// sent, in order.
func (e *authEnv) deliver() []string {
	e.t.Helper()
	var tokens []string
	for _, m := range e.deliverMessages() {
		for _, l := range resetLinkRe.FindAllStringSubmatch(m.Text, 1) {
			tokens = append(tokens, l[2])
		}
	}
	return tokens
}

// deliverMessages runs every pending auth email job and returns the messages
// sent, in order.
func (e *authEnv) deliverMessages() []notify.Message {
	e.t.Helper()
	box := &mailbox{}
	w := &notify.AuthEmailWorker{Pool: e.d.Pools.Platform, Sender: box, Domain: authDomain, Logger: logging.New(e.logs, "test", "v1")}
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT id, (args->>'token_id')::uuid FROM river.river_job WHERE kind = 'notify.auth_email' AND state = 'available' ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	type job struct {
		id    int64
		token uuid.UUID
	}
	var todo []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.token); err != nil {
			e.t.Fatal(err)
		}
		todo = append(todo, j)
	}
	rows.Close()
	for _, j := range todo {
		err := w.Work(audit.WithSource(e.t.Context(), "worker"), &river.Job[notify.AuthEmailArgs]{
			JobRow: &rivertype.JobRow{ID: j.id, Kind: "notify.auth_email"}, Args: notify.AuthEmailArgs{TokenID: j.token}})
		if err != nil {
			e.t.Fatal(err)
		}
		e.exec(`UPDATE river.river_job SET state = 'completed', finalized_at = now() WHERE id = $1`, j.id)
	}
	return box.msgs
}

func (e *authEnv) requestReset(app identity.App, email string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.send(&cl{app: app}, http.MethodPost, "/api/auth/password-reset", map[string]any{"email": email})
}

func (e *authEnv) completeReset(app identity.App, token, password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.send(&cl{app: app}, http.MethodPost, "/api/auth/password-reset/complete",
		map[string]any{"token": token, "password": password})
}

// resetToken requests a reset for email and returns the token of the email.
func (e *authEnv) resetToken(app identity.App, email string) string {
	e.t.Helper()
	expect(e.t, "request", e.requestReset(app, email), http.StatusAccepted, "")
	tokens := e.deliver()
	if len(tokens) != 1 {
		e.t.Fatalf("reset emails: %d", len(tokens))
	}
	return tokens[0]
}

// resetTo is the placeholder password a reset sets.
const resetTo = "CHANGE_ME_test_reset_value"

func TestResetRequestSameForUnknownEmail(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.user("disabled@example.test", "restaurant", "disabled")
	e.user("invited@example.test", "restaurant", "invited")
	e.user("staff@example.test", "internal", "active")
	var dummies, hashes int
	defer identity.CountDummyVerify(&dummies)()
	defer identity.CountHashPassword(&hashes)()

	// The answers must not differ in status, body or any header. No header
	// legitimately differs per request here (the request ID is not echoed).
	type answer struct {
		status  int
		body    string
		headers string
	}
	var want *answer
	for _, email := range []string{"owner@example.test", "nobody@example.test", "disabled@example.test",
		"invited@example.test", "staff@example.test", " OWNER@example.test "} {
		rec := e.requestReset(identity.AppRestaurant, email)
		got := answer{rec.Code, rec.Body.String(), fmt.Sprint(headersOf(rec))}
		if got.status != http.StatusAccepted {
			t.Fatalf("%s: %d %s", email, rec.Code, rec.Body.String())
		}
		if want == nil {
			want = &got
		} else if got != *want {
			t.Fatalf("%s: %+v, want %+v", email, got, *want)
		}
	}
	if dummies != 0 || hashes != 0 {
		t.Fatalf("a reset request hashed a password: %d dummy verifications, %d hashes", dummies, hashes)
	}
	// Only the known, active user of this app gets a token, an email job and
	// a class A event (one per active membership).
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND purpose = 'password_reset' AND token_hash IS NULL`, u); n != 2 {
		t.Fatalf("tokens of the known user: %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens`); n != 2 {
		t.Fatalf("tokens: %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 2 {
		t.Fatalf("email jobs: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_reset_requested'
		AND restaurant_id = $1 AND actor_user_id = $2 AND payload ? 'email_hash' AND NOT payload ? 'reason'`, authRestA, u); n != 2 {
		t.Fatalf("class A events: %d", n)
	}
	// The other requests are class B log lines with the email hash.
	logs := e.logs.String()
	for _, reason := range []string{"unknown_user", "disabled", "invited", "wrong_app"} {
		found := false
		for _, line := range strings.Split(logs, "\n") {
			if strings.Contains(line, `"event":"auth.password_reset_requested"`) && strings.Contains(line, `"reason":"`+reason+`"`) &&
				strings.Contains(line, `"email_hash":"`) && strings.Contains(line, `"client_ip":"`) {
				found = true
			}
		}
		if !found {
			t.Errorf("no class B line with reason %s", reason)
		}
	}
	if !strings.Contains(logs, identity.EmailHash(e.keys, "nobody@example.test")) || strings.Contains(logs, "nobody@example.test") {
		t.Error("the unknown email is not logged as its hash only")
	}
	// The newest request ends the earlier token.
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND expires_at > now()`, u); n != 1 {
		t.Fatalf("live tokens: %d, want 1", n)
	}
}

func TestResetRequestValidates(t *testing.T) {
	e := newAuthEnv(t)
	c := &cl{app: identity.AppRestaurant}
	for name, body := range map[string]any{
		"no email":      map[string]any{},
		"unknown field": map[string]any{"email": "owner@example.test", "x": 1},
		"long email":    map[string]any{"email": strings.Repeat("a", 321)},
		"not json":      "{",
	} {
		expect(t, name, e.send(c, http.MethodPost, "/api/auth/password-reset", body), http.StatusBadRequest, "invalid_request")
	}
	for name, body := range map[string]any{
		"no token":   map[string]any{"password": resetTo},
		"long token": map[string]any{"token": strings.Repeat("a", 257), "password": resetTo},
		"long input": map[string]any{"token": "x", "password": strings.Repeat("a", 1025)},
	} {
		expect(t, name, e.send(c, http.MethodPost, "/api/auth/password-reset/complete", body), http.StatusBadRequest, "invalid_request")
	}
}

func TestResetCompletes(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	tok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	expect(t, "complete", e.completeReset(identity.AppRestaurant, tok, resetTo), http.StatusNoContent, "")
	if rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", testPassword, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("the old password still works: %d", rec.Code)
	}
	if rec, _ := e.login(&cl{app: identity.AppRestaurant}, "owner@example.test", resetTo, nil); rec.Code != http.StatusOK {
		t.Fatalf("the new password does not work: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_reset_completed'
		AND restaurant_id = $1 AND actor_user_id = $2 AND target_id = $2`, authRestA, u); n != 1 {
		t.Fatalf("completed events: %d", n)
	}
	if strings.Contains(e.logs.String(), tok) {
		t.Fatal("the token reached the log")
	}
}

func TestResetTokenExpiresAfter60Minutes(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	tok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	e.offset = identity.ResetLinkLifetime + time.Second
	expect(t, "after 60 minutes", e.completeReset(identity.AppRestaurant, tok, resetTo), http.StatusBadRequest, "invalid_token")

	tok2 := e.resetToken(identity.AppRestaurant, "owner@example.test")
	e.offset += identity.ResetLinkLifetime - time.Second
	expect(t, "just inside 60 minutes", e.completeReset(identity.AppRestaurant, tok2, resetTo), http.StatusNoContent, "")
}

func TestResetTokenWorksOnce(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	tok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	expect(t, "first use", e.completeReset(identity.AppRestaurant, tok, resetTo), http.StatusNoContent, "")
	expect(t, "second use", e.completeReset(identity.AppRestaurant, tok, "CHANGE_ME_other_password"), http.StatusBadRequest, "invalid_token")
	expect(t, "unknown token", e.completeReset(identity.AppRestaurant, "CHANGE_ME_not_a_token", resetTo), http.StatusBadRequest, "invalid_token")
	// A token of a restaurant user does not work on admin.
	tok2 := e.resetToken(identity.AppRestaurant, "owner@example.test")
	expect(t, "other app", e.completeReset(identity.AppAdmin, tok2, resetTo), http.StatusBadRequest, "invalid_token")
	expect(t, "own app", e.completeReset(identity.AppRestaurant, tok2, resetTo), http.StatusNoContent, "")
}

// An earlier link stops working once a retry of its job minted a new token.
func TestResetRetryInvalidatesEarlierLink(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	expect(t, "request", e.requestReset(identity.AppRestaurant, "owner@example.test"), http.StatusAccepted, "")
	var tokenID uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT id FROM auth_tokens`).Scan(&tokenID); err != nil {
		t.Fatal(err)
	}
	first := e.deliver()
	// The send was not recorded (as after a failure): the retry mints again.
	e.exec(`UPDATE auth_tokens SET sent_at = NULL WHERE id = $1`, tokenID)
	e.exec(`UPDATE river.river_job SET state = 'available', finalized_at = NULL`)
	second := e.deliver()
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] {
		t.Fatalf("tokens %v then %v", first, second)
	}
	expect(t, "earlier link", e.completeReset(identity.AppRestaurant, first[0], resetTo), http.StatusBadRequest, "invalid_token")
	expect(t, "newer link", e.completeReset(identity.AppRestaurant, second[0], resetTo), http.StatusNoContent, "")
}

func TestResetRevokesAllSessions(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("staff@example.test", "internal", "active")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles["support"])
	a, b := &cl{app: identity.AppAdmin}, &cl{app: identity.AppAdmin}
	for _, c := range []*cl{a, b} {
		if rec, _ := e.login(c, "staff@example.test", testPassword, nil); rec.Code != http.StatusOK {
			t.Fatalf("login: %d", rec.Code)
		}
	}
	tok := e.resetToken(identity.AppAdmin, "staff@example.test")
	expect(t, "complete", e.completeReset(identity.AppAdmin, tok, resetTo), http.StatusNoContent, "")
	for _, c := range []*cl{a, b} {
		expect(t, "old session", e.send(c, http.MethodGet, "/api/auth/session", nil), http.StatusUnauthorized, "unauthenticated")
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, u); n != 0 {
		t.Fatalf("live sessions: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_reset_completed'
		AND restaurant_id IS NULL AND actor_role = 'support'`); n != 1 {
		t.Fatalf("platform completed events: %d", n)
	}
}

func TestResetPasswordLength(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	tok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	for name, pw := range map[string]string{
		"9 characters":   strings.Repeat("a", identity.MinPasswordLength-1),
		"129 characters": strings.Repeat("a", identity.MaxPasswordLength+1),
	} {
		rec := e.completeReset(identity.AppRestaurant, tok, pw)
		expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		var p struct {
			Errors map[string]string `json:"errors"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if p.Errors["password"] != "length" {
			t.Errorf("%s: errors %v", name, p.Errors)
		}
	}
	// A refused password leaves the token usable.
	expect(t, "10 characters", e.completeReset(identity.AppRestaurant, tok, strings.Repeat("b", identity.MinPasswordLength)), http.StatusNoContent, "")
}

// Two uses of one token at once: one sets the password, the other is refused.
func TestResetTokenWorksOnceConcurrently(t *testing.T) {
	e := newAuthEnv(t)
	e.user("owner@example.test", "restaurant", "active")
	tok := e.resetToken(identity.AppRestaurant, "owner@example.test")
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, pw := range []string{resetTo, "CHANGE_ME_other_password"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rec := e.serve(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/password-reset/complete",
				map[string]any{"token": tok, "password": pw})
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	if got[http.StatusNoContent] != 1 || got[http.StatusBadRequest] != 1 {
		t.Fatalf("statuses %v, want one 204 and one 400", got)
	}
}

// ResetEmailsPerAccount requests in ResetEmailWindow get an email; the next
// ones answer as usual and write nothing (D-102).
func TestResetEmailsLimitedPerAccount(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	e.member(u, authRestA, "owner", "active")
	e.user("other@example.test", "restaurant", "active")

	var first *httptest.ResponseRecorder
	for i := 0; i < identity.ResetEmailsPerAccount; i++ {
		rec := e.requestReset(identity.AppRestaurant, "owner@example.test")
		expect(t, "within the limit", rec, http.StatusAccepted, "")
		first = rec
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND purpose = 'password_reset'`, u); n != 3 {
		t.Fatalf("tokens: %d, want 3", n)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 3 {
		t.Fatalf("jobs: %d, want 3", n)
	}
	events := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_reset_requested'`)

	over := e.requestReset(identity.AppRestaurant, "owner@example.test")
	unknown := e.requestReset(identity.AppRestaurant, "nobody@example.test")
	if over.Code != http.StatusAccepted || over.Body.String() != first.Body.String() ||
		over.Code != unknown.Code || over.Body.String() != unknown.Body.String() ||
		!reflect.DeepEqual(headersOf(over), headersOf(unknown)) || !reflect.DeepEqual(headersOf(over), headersOf(first)) {
		t.Fatalf("over the limit: %d %q %v, unknown: %d %q %v", over.Code, over.Body.String(), over.Header(),
			unknown.Code, unknown.Body.String(), unknown.Header())
	}
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND purpose = 'password_reset'`, u); n != 3 {
		t.Fatalf("tokens after the limit: %d, want 3", n)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 3 {
		t.Fatalf("jobs after the limit: %d, want 3", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.password_reset_requested'`); n != events {
		t.Fatalf("class A events: %d, want %d", n, events)
	}
	found := false
	for _, line := range strings.Split(e.logs.String(), "\n") {
		if strings.Contains(line, `"event":"auth.password_reset_requested"`) && strings.Contains(line, `"reason":"reset_limited"`) &&
			strings.Contains(line, `"email_hash":"`+identity.EmailHash(e.keys, "owner@example.test")+`"`) &&
			strings.Contains(line, `"user_id":"`+u.String()+`"`) {
			found = true
			if strings.Contains(line, "owner@example.test") {
				t.Error("the limited line holds the email")
			}
		}
	}
	if !found {
		t.Error("no class B line with reason reset_limited")
	}
	// Another account has its own count.
	expect(t, "other account", e.requestReset(identity.AppRestaurant, "other@example.test"), http.StatusAccepted, "")
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != 4 {
		t.Fatalf("jobs: %d, want 4", n)
	}

	// The window moves on: the requests of the last hour count.
	e.offset = identity.ResetEmailWindow + time.Second
	expect(t, "after the window", e.requestReset(identity.AppRestaurant, "owner@example.test"), http.StatusAccepted, "")
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND purpose = 'password_reset'`, u); n != 4 {
		t.Fatalf("tokens after the window: %d, want 4", n)
	}
}

// Parallel requests for one account never pass the limit.
func TestResetEmailsLimitConcurrently(t *testing.T) {
	e := newAuthEnv(t)
	u := e.user("owner@example.test", "restaurant", "active")
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rec := e.serve(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/password-reset",
				map[string]any{"email": "owner@example.test"})
			if rec.Code != http.StatusAccepted {
				t.Errorf("status %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND purpose = 'password_reset'`, u); n != identity.ResetEmailsPerAccount {
		t.Fatalf("tokens: %d, want %d", n, identity.ResetEmailsPerAccount)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email'`); n != identity.ResetEmailsPerAccount {
		t.Fatalf("jobs: %d, want %d", n, identity.ResetEmailsPerAccount)
	}
}

// Whatever the email, a reset request runs a transaction of one shape: the
// advisory lock first. An email that gets no token waits for the lock keyed by
// its hash, and writes nothing.
func TestResetRequestForIneligibleEmailTakesTheAdvisoryLock(t *testing.T) {
	e := newAuthEnv(t)
	e.user("disabled@example.test", "restaurant", "disabled")
	e.user("invited@example.test", "restaurant", "invited")
	e.user("staff@example.test", "internal", "active")
	for _, email := range []string{"nobody@example.test", "disabled@example.test", "invited@example.test", "staff@example.test"} {
		ctx := context.Background()
		holder, err := e.d.Admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		key := "reset:email:" + identity.EmailHash(e.keys, email)
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, key); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			_, rec := e.serve(&cl{app: identity.AppRestaurant}, http.MethodPost, "/api/auth/password-reset", map[string]any{"email": email})
			done <- rec
		}()
		deadline := time.Now().Add(10 * time.Second)
		for e.count(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`) == 0 {
			select {
			case rec := <-done:
				t.Fatalf("%s: answered %d without waiting for the advisory lock", email, rec.Code)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: no request waits for the advisory lock", email)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if err := holder.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if rec := <-done; rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d", email, rec.Code)
		}
	}
	for table, where := range map[string]string{"auth_tokens": "true", "river.river_job": "kind = 'notify.auth_email'",
		"audit_logs": "event_name = 'auth.password_reset_requested'"} {
		if n := e.count(`SELECT count(*) FROM ` + table + ` WHERE ` + where); n != 0 {
			t.Errorf("%s rows written for ineligible emails: %d", table, n)
		}
	}
}

// headersOf is the response headers without X-Request-Id, the one header that
// legitimately differs from request to request.
func headersOf(rec *httptest.ResponseRecorder) http.Header {
	h := rec.Header().Clone()
	h.Del("X-Request-Id")
	return h
}
