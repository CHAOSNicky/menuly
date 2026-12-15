package identity_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

// reserve takes n attempts at the time and fails the test on a refusal.
func reserve(t *testing.T, q db.Beginner, account, ip string, at time.Time, n int) {
	t.Helper()
	var th identity.Throttle
	for i := range n {
		if _, err := th.Reserve(context.Background(), q, account, ip, at); err != nil {
			t.Fatalf("attempt %d at %v refused: %v", i+1, at, err)
		}
	}
}

func refused(t *testing.T, q db.Beginner, account, ip string, at time.Time) bool {
	t.Helper()
	var th identity.Throttle
	_, err := th.Reserve(context.Background(), q, account, ip, at)
	if err != nil && !errors.Is(err, identity.ErrThrottled) {
		t.Fatal(err)
	}
	return err != nil
}

func TestThrottleAccountLimit(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	q := d.Pools.Tenant
	var th identity.Throttle
	acct, ip := identity.UserKey(uuid.New()), identity.IPKey("a1")
	reserve(t, q, acct, ip, t0, identity.MaxAccountFailures)
	if !refused(t, q, acct, ip, t0.Add(time.Minute)) {
		t.Fatal("6th attempt allowed")
	}
	// Another account from the same IP is not refused (6 of 30 IP attempts).
	if refused(t, q, identity.EmailKey("other"), ip, t0.Add(time.Minute)) {
		t.Fatal("other account refused")
	}
	later := t0.Add(identity.ThrottleWindow + 5*time.Second)
	if refused(t, q, acct, ip, later) {
		t.Fatal("refused after the lock")
	}
	// Clear removes the account's failures and lock, not the IP's.
	// The attempt at later and these 4 lock the account again.
	reserve(t, q, acct, ip, later, identity.MaxAccountFailures-1)
	if !refused(t, q, acct, ip, later) {
		t.Fatal("not locked again")
	}
	if err := th.Clear(ctx, q, acct); err != nil {
		t.Fatal(err)
	}
	reserve(t, q, acct, ip, later, identity.MaxAccountFailures)
	// Refused attempts count nothing: 5 + other 1 + later 1 + 4 + 5.
	if n := sumFailures(t, d, ip); n != 16 {
		t.Errorf("IP failures after Clear: %d", n)
	}
}

func sumFailures(t *testing.T, d *dbtest.DB, key string) int {
	t.Helper()
	var n int
	if err := d.Admin.QueryRow(context.Background(), `SELECT coalesce(sum(count), 0) FROM auth_failures WHERE key = $1`, key).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// D-100: the limit reached locks the key for 15 minutes from the failure that
// reached it, whenever the earlier failures were.
func TestThrottleLocksFifteenMinutesFromTheLimit(t *testing.T) {
	d := dbtest.New(t)
	q := d.Pools.Tenant
	for _, c := range []struct {
		name string
		max  int
		keys func(i int) (string, string)
	}{
		{"account", identity.MaxAccountFailures, func(int) (string, string) { return identity.UserKey(uuid.Nil), identity.IPKey("acct-test") }},
		{"ip", identity.MaxIPFailures, func(i int) (string, string) { return identity.EmailKey(fmt.Sprint("e", i)), identity.IPKey("ip-test") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, ip := c.keys(0)
			reserve(t, q, a, ip, t0, 1)
			for i := 1; i < c.max; i++ {
				a, ip := c.keys(i)
				reserve(t, q, a, ip, t0.Add(14*time.Minute), 1)
			}
			a, ip = c.keys(c.max)
			if !refused(t, q, a, ip, t0.Add(16*time.Minute)) {
				t.Fatal("allowed at 16 min; the lock started at 14 min")
			}
			if !refused(t, q, a, ip, t0.Add(28*time.Minute)) {
				t.Fatal("allowed at 28 min")
			}
			if refused(t, q, a, ip, t0.Add(29*time.Minute+time.Second)) {
				t.Fatal("refused after the 15-minute lock")
			}
		})
	}
}

// A released attempt (the password was right) is no failure and undoes the
// lock it would have started.
func TestThrottleReleaseUndoesAttempt(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	q := d.Pools.Tenant
	var th identity.Throttle
	acct, ip := identity.UserKey(uuid.New()), identity.IPKey("r1")
	reserve(t, q, acct, ip, t0, identity.MaxAccountFailures-1)
	att, err := th.Reserve(ctx, q, acct, ip, t0.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := att.Release(ctx, q); err != nil {
		t.Fatal(err)
	}
	if n := sumFailures(t, d, acct); n != identity.MaxAccountFailures-1 {
		t.Errorf("account failures after Release: %d", n)
	}
	if refused(t, q, acct, ip, t0.Add(2*time.Second)) {
		t.Fatal("refused after a released 5th attempt")
	}
	if !refused(t, q, acct, ip, t0.Add(3*time.Second)) {
		t.Fatal("the 5th real failure did not lock")
	}
}

// Concurrent attempts are serialized per key: never more than the limit.
func TestThrottleConcurrentReservations(t *testing.T) {
	d := dbtest.New(t)
	q := d.Pools.Tenant
	var th identity.Throttle
	acct := identity.UserKey(uuid.New())
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := th.Reserve(context.Background(), q, acct, identity.IPKey(fmt.Sprint("c", i)), t0)
			if err == nil {
				mu.Lock()
				allowed++
				mu.Unlock()
			} else if !errors.Is(err, identity.ErrThrottled) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if allowed != identity.MaxAccountFailures {
		t.Fatalf("%d attempts allowed, want %d", allowed, identity.MaxAccountFailures)
	}
}

func TestBucketAllowsBurstThenRate(t *testing.T) {
	now := t0
	b := identity.NewBucket(1, 10)
	b.Now = func() time.Time { return now }
	for i := range 10 {
		if !b.Allow("k") {
			t.Fatalf("request %d of the burst refused", i+1)
		}
	}
	if b.Allow("k") {
		t.Fatal("11th request allowed")
	}
	if !b.Allow("other") {
		t.Fatal("another key refused")
	}
	now = now.Add(time.Second)
	if !b.Allow("k") || b.Allow("k") {
		t.Fatal("one token per second expected")
	}
}

func TestBucketMiddlewareOnAuthPathsOnly(t *testing.T) {
	b := identity.NewBucket(1, 1)
	b.Now = func() time.Time { return t0 }
	h := b.Middleware("/api/auth/")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	send := func(method, path, peer string) int {
		req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
		req.RemoteAddr = peer
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	post := func(path, peer string) int { return send(http.MethodPost, path, peer) }
	if c := post("/api/auth/login", "192.0.2.1:1"); c != http.StatusNoContent {
		t.Fatalf("first: %d", c)
	}
	if c := post("/api/auth/login", "192.0.2.1:2"); c != http.StatusTooManyRequests {
		t.Fatalf("second from the same IP: %d", c)
	}
	if c := post("/api/auth/login", "192.0.2.2:1"); c != http.StatusNoContent {
		t.Fatalf("another IP: %d", c)
	}
	if c := post("/api/auth/login", "[2001:db8:1:2::1]:1"); c != http.StatusNoContent {
		t.Fatalf("IPv6 first: %d", c)
	}
	if c := post("/api/auth/login", "[2001:db8:1:2::ffff]:1"); c != http.StatusTooManyRequests {
		t.Fatalf("same IPv6 /64: %d", c)
	}
	if c := post("/api/restaurants", "192.0.2.1:3"); c != http.StatusNoContent {
		t.Fatalf("outside /api/auth/: %d", c)
	}
}

// R26: safe methods take no token, so a dashboard page load (GET
// /api/auth/session) is never refused because the burst is spent; each unsafe
// method takes one.
func TestBucketMiddlewareCountsUnsafeMethodsOnly(t *testing.T) {
	b := identity.NewBucket(1, 1)
	b.Now = func() time.Time { return t0 }
	h := b.Middleware("/api/auth/")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	send := func(method string) int {
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/auth/session", nil)
		req.RemoteAddr = "192.0.2.1:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodGet} {
		if c := send(m); c != http.StatusNoContent {
			t.Fatalf("%s before the burst is spent: %d", m, c)
		}
	}
	if c := send(http.MethodPost); c != http.StatusNoContent {
		t.Fatalf("first POST: %d", c)
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if c := send(m); c != http.StatusTooManyRequests {
			t.Fatalf("%s after the burst is spent: %d", m, c)
		}
	}
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		if c := send(m); c != http.StatusNoContent {
			t.Fatalf("%s after the burst is spent: %d", m, c)
		}
	}
}
