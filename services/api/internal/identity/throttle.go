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
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// ErrThrottled means the account or the client IP is locked: it reached its
// failure limit within ThrottleWindow less than ThrottleWindow ago (D-100).
var ErrThrottled = errors.New("identity: too many failed attempts")

// UserKey is the throttle key of an existing user's account.
func UserKey(id uuid.UUID) string { return "user:" + id.String() }

// EmailKey is the throttle key of an email that names no user (EmailHash).
func EmailKey(emailHash string) string { return "email:" + emailHash }

// IPKey is the throttle key of a client IP (IPPrefixHash).
func IPKey(ipHash string) string { return "ip:" + ipHash }

// lockKey is the key of the lock row of a throttle key.
func lockKey(key string) string { return "lock:" + key }

// Throttle counts failed logins in auth_failures (D-100): an account key
// (UserKey or EmailKey) reaching MaxAccountFailures, or an IP key reaching
// MaxIPFailures, within ThrottleWindow is locked for ThrottleWindow from the
// failure that reached the limit (a lock row under lockKey). Password, TOTP
// and recovery-code failures share the account key.
//
// An attempt is reserved, counted as a failure, before the credential is
// checked, under a transaction-scoped advisory lock per key, so concurrent
// attempts never get more checks than the limit; an attempt whose credential
// was right is released.
type Throttle struct{}

// Attempt is a reserved attempt: counted as a failure until Release.
type Attempt struct {
	keys   []string
	at     time.Time
	locked []string // the lock rows this attempt started
}

// Reserve counts an attempt for both keys, or returns ErrThrottled, counting
// nothing, while either key is locked. The attempt that reaches a limit is
// allowed and starts the key's lock.
func (Throttle) Reserve(ctx context.Context, pool db.Beginner, account, ip string, now time.Time) (Attempt, error) {
	return reserve(ctx, pool, []string{account, ip}, []int32{MaxAccountFailures, MaxIPFailures}, now)
}

// ReserveIP is Reserve for a request that has no account to count against
// (an emailed token): only the client IP key counts, with MaxIPFailures.
func (Throttle) ReserveIP(ctx context.Context, pool db.Beginner, ip string, now time.Time) (Attempt, error) {
	return reserve(ctx, pool, []string{ip}, []int32{MaxIPFailures}, now)
}

func reserve(ctx context.Context, pool db.Beginner, keys []string, limits []int32, now time.Time) (Attempt, error) {
	att := Attempt{keys: keys, at: now}
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Always account before IP: one order, so the locks never deadlock.
		for _, k := range att.keys {
			if err := q.LockThrottleKey(ctx, k); err != nil {
				return fmt.Errorf("lock throttle key: %w", err)
			}
		}
		since := ts(now.Add(-ThrottleWindow))
		for _, k := range att.keys {
			locked, err := q.ThrottleLocked(ctx, store.ThrottleLockedParams{LockKey: lockKey(k), Since: since})
			if err != nil {
				return fmt.Errorf("read throttle lock: %w", err)
			}
			if locked {
				return ErrThrottled
			}
		}
		for i, k := range att.keys {
			if err := q.AddFailure(ctx, store.AddFailureParams{Key: k, Now: ts(now)}); err != nil {
				return fmt.Errorf("add failure: %w", err)
			}
			n, err := q.CountFailures(ctx, store.CountFailuresParams{Key: k, Since: since})
			if err != nil {
				return fmt.Errorf("count failures: %w", err)
			}
			if n >= limits[i] {
				if err := q.AddLock(ctx, store.AddLockParams{LockKey: lockKey(k), Now: ts(now)}); err != nil {
					return fmt.Errorf("add throttle lock: %w", err)
				}
				att.locked = append(att.locked, k)
			}
		}
		return nil
	})
	if err != nil {
		return Attempt{}, err
	}
	return att, nil
}

// Release takes back a reserved attempt whose credential was right: its
// failures and any lock it started. Releasing is not clearing: the earlier
// failures of the account stay until Clear.
func (a Attempt) Release(ctx context.Context, q store.DBTX) error {
	s := store.New(q)
	for _, k := range a.keys {
		if err := s.RemoveFailure(ctx, store.RemoveFailureParams{Key: k, At: ts(a.at)}); err != nil {
			return fmt.Errorf("remove failure: %w", err)
		}
		if err := s.DeleteEmptyFailures(ctx, k); err != nil {
			return fmt.Errorf("remove failure: %w", err)
		}
	}
	for _, k := range a.locked {
		if err := s.RemoveLock(ctx, store.RemoveLockParams{LockKey: lockKey(k), At: ts(a.at)}); err != nil {
			return fmt.Errorf("remove throttle lock: %w", err)
		}
	}
	return nil
}

// Clear removes the failures and the lock of an account key. It is called
// only after a completed login (password and, where required, the second
// factor), never after a correct password alone. IP failures are not cleared.
func (Throttle) Clear(ctx context.Context, q store.DBTX, account string) error {
	if err := store.New(q).ClearFailures(ctx, account); err != nil {
		return fmt.Errorf("clear failures: %w", err)
	}
	return nil
}

// bucketSweepSize is the number of tracked IPs above which full buckets are
// dropped, at most once per bucketSweepInterval, so the map stays bounded
// without a walk of it on every request.
const (
	bucketSweepSize     = 10000
	bucketSweepInterval = time.Minute
)

// Bucket is an in-process token bucket per key: rate tokens a second, at
// most burst. The zero Now uses the wall clock; tests set it.
type Bucket struct {
	Now func() time.Time

	rate      float64
	burst     float64
	mu        sync.Mutex
	state     map[string]*tokens
	lastSweep time.Time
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
	if len(b.state) >= bucketSweepSize && now.Sub(b.lastSweep) >= bucketSweepInterval {
		b.lastSweep = now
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

// AllowRequest takes a token for the client of r, keyed as Limit keys it, and
// reports whether one was left; true when the client cannot be told.
func (b *Bucket) AllowRequest(r *http.Request) bool {
	p, err := ipPrefix(httpx.ClientIP(r))
	return err != nil || b.Allow(p.String())
}

func (b *Bucket) refill(t *tokens, now time.Time) float64 {
	elapsed := now.Sub(t.last).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	return math.Min(b.burst, t.n+elapsed*b.rate)
}

// Middleware limits the unsafe requests (POST, PUT, PATCH, DELETE) whose path
// starts with prefix, per client (httpx.ClientIP: the IPv4 address or the IPv6
// /64, as IPPrefixHash); a refused request gets 429 throttled with
// Retry-After. Safe methods pass without a token (R26): every dashboard page
// load reads GET /api/auth/session, and people behind one shared address
// would otherwise be refused in normal use.
func (b *Bucket) Middleware(prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		limited := b.Limit(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) && unsafeMethod(r.Method) {
				limited.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Limit is Middleware for every request of one handler, a read too.
func (b *Bucket) Limit(next http.Handler) http.Handler {
	retry := strconv.Itoa(int(math.Ceil(1 / b.rate)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := ipPrefix(httpx.ClientIP(r))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !b.Allow(p.String()) {
			w.Header().Set("Retry-After", retry)
			httpx.WriteStatus(w, r, http.StatusTooManyRequests, "throttled")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// ipPrefix is the IPv4 address, or the IPv6 /64 (one subscriber's network).
// An invalid address is an error.
func ipPrefix(ip netip.Addr) (netip.Addr, error) {
	if !ip.IsValid() {
		return netip.Addr{}, errors.New("identity: invalid client address")
	}
	ip = ip.Unmap()
	if ip.Is6() {
		p, err := ip.Prefix(64)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("identity: client network: %w", err)
		}
		return p.Addr(), nil
	}
	return ip, nil
}

// clientIPKey is the throttle key of the request's client network.
func (h *AuthHandlers) clientIPKey(r *http.Request) (string, error) {
	hash, err := IPPrefixHash(h.Keys, httpx.ClientIP(r))
	if err != nil {
		return "", err
	}
	return IPKey(hash), nil
}
