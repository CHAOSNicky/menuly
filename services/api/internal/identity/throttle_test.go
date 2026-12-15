package identity_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

func TestThrottleAccountLimit(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	q := d.Pools.Tenant
	var th identity.Throttle
	acct, ip := identity.UserKey(uuid.New()), identity.IPKey("a1")
	for i := range identity.MaxAccountFailures {
		if err := th.Check(ctx, q, acct, ip, t0); err != nil {
			t.Fatalf("attempt %d refused: %v", i+1, err)
		}
		if err := th.Fail(ctx, q, acct, ip, t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := th.Check(ctx, q, acct, ip, t0.Add(time.Minute)); !errors.Is(err, identity.ErrThrottled) {
		t.Fatalf("6th attempt: %v, want ErrThrottled", err)
	}
	// Another account from the same IP is not refused (5 of 30 IP failures).
	if err := th.Check(ctx, q, identity.EmailKey("other"), ip, t0.Add(time.Minute)); err != nil {
		t.Fatalf("other account: %v", err)
	}
	// Once the failures are older than the window, the account is allowed.
	later := t0.Add(identity.ThrottleWindow + 5*time.Second)
	if err := th.Check(ctx, q, acct, ip, later); err != nil {
		t.Fatalf("after the window: %v", err)
	}
	// Clear removes the account's failures, not the IP's.
	for range identity.MaxAccountFailures {
		if err := th.Fail(ctx, q, acct, ip, later); err != nil {
			t.Fatal(err)
		}
	}
	if err := th.Clear(ctx, q, acct); err != nil {
		t.Fatal(err)
	}
	if err := th.Check(ctx, q, acct, ip, later); err != nil {
		t.Fatalf("after Clear: %v", err)
	}
	var n int
	if err := d.Admin.QueryRow(ctx, `SELECT coalesce(sum(count), 0) FROM auth_failures WHERE key = $1`, ip).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2*identity.MaxAccountFailures {
		t.Errorf("IP failures after Clear: %d", n)
	}
}

func TestThrottleIPLimit(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	q := d.Pools.Tenant
	var th identity.Throttle
	ip := identity.IPKey("b2")
	for i := range identity.MaxIPFailures {
		if err := th.Fail(ctx, q, identity.EmailKey(string(rune('a'+i%26))+"x"+string(rune('a'+i/26))), ip, t0); err != nil {
			t.Fatal(err)
		}
	}
	if err := th.Check(ctx, q, identity.EmailKey("fresh"), ip, t0.Add(time.Minute)); !errors.Is(err, identity.ErrThrottled) {
		t.Fatalf("31st email: %v, want ErrThrottled", err)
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
	send := func(path, peer string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.RemoteAddr = peer
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := send("/api/auth/session", "192.0.2.1:1"); c != http.StatusNoContent {
		t.Fatalf("first: %d", c)
	}
	if c := send("/api/auth/session", "192.0.2.1:2"); c != http.StatusTooManyRequests {
		t.Fatalf("second from the same IP: %d", c)
	}
	if c := send("/api/auth/session", "192.0.2.2:1"); c != http.StatusNoContent {
		t.Fatalf("another IP: %d", c)
	}
	if c := send("/api/auth/session", "[2001:db8:1:2::1]:1"); c != http.StatusNoContent {
		t.Fatalf("IPv6 first: %d", c)
	}
	if c := send("/api/auth/session", "[2001:db8:1:2::ffff]:1"); c != http.StatusTooManyRequests {
		t.Fatalf("same IPv6 /64: %d", c)
	}
	if c := send("/api/restaurants", "192.0.2.1:3"); c != http.StatusNoContent {
		t.Fatalf("outside /api/auth/: %d", c)
	}
}
