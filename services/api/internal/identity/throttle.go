package identity

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
)

// ErrThrottled means the account or the client IP reached its failure limit
// in the last ThrottleWindow (D-100).
var ErrThrottled = errors.New("identity: too many failed attempts")

// UserKey is the throttle key of an existing user's account.
func UserKey(id uuid.UUID) string { return "user:" + id.String() }

// EmailKey is the throttle key of an email that names no user (EmailHash).
func EmailKey(emailHash string) string { return "email:" + emailHash }

// IPKey is the throttle key of a client IP (IPPrefixHash).
func IPKey(ipHash string) string { return "ip:" + ipHash }

// Throttle counts failed logins in auth_failures (D-100): an account key
// (UserKey or EmailKey) is refused after MaxAccountFailures and an IP key
// after MaxIPFailures in the last ThrottleWindow. The window slides: each
// row holds the failures of one instant, and a key's count is the sum of its
// rows newer than ThrottleWindow, so a refused key is allowed again once its
// failures age out. Password, TOTP and recovery-code failures share the
// account key.
type Throttle struct{}

// Check returns ErrThrottled when either key reached its limit.
func (Throttle) Check(ctx context.Context, q store.DBTX, account, ip string, now time.Time) error {
	for _, k := range []struct {
		key string
		max int32
	}{{account, MaxAccountFailures}, {ip, MaxIPFailures}} {
		n, err := store.New(q).CountFailures(ctx, store.CountFailuresParams{Key: k.key, Since: ts(now.Add(-ThrottleWindow))})
		if err != nil {
			return fmt.Errorf("count failures: %w", err)
		}
		if n >= k.max {
			return ErrThrottled
		}
	}
	return nil
}

// Fail counts one failure for both keys.
func (Throttle) Fail(ctx context.Context, q store.DBTX, account, ip string, now time.Time) error {
	for _, k := range []string{account, ip} {
		if err := store.New(q).AddFailure(ctx, store.AddFailureParams{Key: k, Now: ts(now)}); err != nil {
			return fmt.Errorf("add failure: %w", err)
		}
	}
	return nil
}

// Clear removes the failures of an account key. It is called only after a
// completed login (password and, where required, the second factor), never
// after a correct password alone. IP failures are not cleared.
func (Throttle) Clear(ctx context.Context, q store.DBTX, account string) error {
	if err := store.New(q).ClearFailures(ctx, account); err != nil {
		return fmt.Errorf("clear failures: %w", err)
	}
	return nil
}

// bucketSweepSize is the number of tracked IPs above which full buckets are
// dropped, so the map stays bounded.
const bucketSweepSize = 10000

// Bucket is an in-process token bucket per key: rate tokens a second, at
// most burst. The zero Now uses the wall clock; tests set it.
type Bucket struct {
	Now func() time.Time

	rate  float64
	burst float64
	mu    sync.Mutex
	state map[string]*tokens
}

type tokens struct {
	n    float64
	last time.Time
}

// NewBucket returns a bucket of rate tokens a second with a burst of burst.
func NewBucket(rate float64, burst int) *Bucket {
	return &Bucket{rate: rate, burst: float64(burst), state: map[string]*tokens{}}
}

func (b *Bucket) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// Allow takes a token for key and reports whether one was left.
func (b *Bucket) Allow(key string) bool {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.state) >= bucketSweepSize {
		for k, t := range b.state {
			if b.refill(t, now) >= b.burst {
				delete(b.state, k)
			}
		}
	}
	t, ok := b.state[key]
	if !ok {
		t = &tokens{n: b.burst, last: now}
		b.state[key] = t
	}
	t.n = b.refill(t, now)
	t.last = now
	if t.n < 1 {
		return false
	}
	t.n--
	return true
}

func (b *Bucket) refill(t *tokens, now time.Time) float64 {
	elapsed := now.Sub(t.last).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	return math.Min(b.burst, t.n+elapsed*b.rate)
}

// Middleware limits the requests whose path starts with prefix, per client
// client (httpx.ClientIP: the IPv4 address or the IPv6 /64, as IPPrefixHash);
// a refused request gets 429 throttled with Retry-After.
func (b *Bucket) Middleware(prefix string) func(http.Handler) http.Handler {
	retry := strconv.Itoa(int(math.Ceil(1 / b.rate)))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) && !b.Allow(ipPrefix(httpx.ClientIP(r)).String()) {
				w.Header().Set("Retry-After", retry)
				httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ipPrefix is the IPv4 address, or the IPv6 /64 (one subscriber's network).
func ipPrefix(ip netip.Addr) netip.Addr {
	ip = ip.Unmap()
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	return ip
}
