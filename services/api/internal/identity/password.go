package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters: the OWASP minimum configuration (19 MiB, 2 iterations,
// 1 lane). Doc 03 §10.
const (
	argonMemoryKiB = 19456
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32
	// maxArgonMemoryKiB bounds the cost a stored hash can demand when verified.
	maxArgonMemoryKiB = 1 << 20
)

var errBadHash = errors.New("identity: malformed password hash")

// ErrBusy means every Argon2id slot stayed taken for ArgonWait (or the
// context ended first): the server is busy, not the credential wrong. The
// handlers answer 503 busy and release any reserved throttle attempt.
var ErrBusy = errors.New("identity: busy")

// argonLimiter bounds the Argon2id computations running at once; each holds
// argonMemoryKiB of memory.
type argonLimiter struct {
	slots chan struct{}
	wait  time.Duration
}

func newArgonLimiter(n int, wait time.Duration) *argonLimiter {
	return &argonLimiter{slots: make(chan struct{}, n), wait: wait}
}

// acquire takes a slot, waiting until ctx ends or the limiter's wait passes;
// either gives ErrBusy. The returned function frees the slot.
func (l *argonLimiter) acquire(ctx context.Context) (release func(), err error) {
	timer := time.NewTimer(l.wait)
	defer timer.Stop()
	select {
	case l.slots <- struct{}{}:
		return func() { <-l.slots }, nil
	case <-timer.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
	}
}

// argonSlots is the process-wide limiter of every Argon2id computation.
var argonSlots = newArgonLimiter(MaxConcurrentArgon, ArgonWait)

// argonKey is argon2.IDKey under the process-wide limit.
func argonKey(ctx context.Context, pw string, salt []byte, iterations, memory uint32, threads uint8, keyLen uint32) ([]byte, error) {
	release, err := argonSlots.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return argon2.IDKey([]byte(pw), salt, iterations, memory, threads, keyLen), nil
}

// HashPassword returns the PHC string of an Argon2id hash with a random salt.
// It returns ErrBusy when no computation slot frees up in time.
func HashPassword(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("identity: salt: %w", err)
	}
	return encodePHC(ctx, pw, salt, argonMemoryKiB, argonTime, argonThreads)
}

func encodePHC(ctx context.Context, pw string, salt []byte, memory, iterations uint32, threads uint8) (string, error) {
	sum, err := argonKey(ctx, pw, salt, iterations, memory, threads, argonKeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum)), nil
}

// VerifyPassword reports whether pw matches the PHC hash, in constant time. A
// malformed hash is an error; a wrong password is (false, nil); ErrBusy means
// the check did not run.
func VerifyPassword(ctx context.Context, hash, pw string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil ||
		memory == 0 || memory > maxArgonMemoryKiB || iterations == 0 || iterations > 16 || threads == 0 {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	if len(want) > 1024 {
		return false, errBadHash
	}
	got, err := argonKey(ctx, pw, salt, iterations, memory, threads, uint32(len(want))) //nolint:gosec // length is at most 1024, checked above
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

var (
	dummyMu   sync.Mutex
	dummyHash string
)

// dummyPHC is the hash DummyVerify checks against, computed on first use and
// kept once it succeeded (a busy server computes it again at the next call).
func dummyPHC(ctx context.Context) (string, error) {
	dummyMu.Lock()
	defer dummyMu.Unlock()
	if dummyHash == "" {
		// Placeholder values only; the hash is never compared with anything real.
		h, err := encodePHC(ctx, "CHANGE_ME_dummy_password", []byte("menuly-dummy-sal")[:argonSaltLen], argonMemoryKiB, argonTime, argonThreads)
		if err != nil {
			return "", err
		}
		dummyHash = h
	}
	return dummyHash, nil
}

// DummyVerify does the work of one failed password check. Login calls it for
// an unknown email so that the response time does not reveal the account. It
// returns ErrBusy when no computation slot frees up in time.
func DummyVerify(ctx context.Context) error {
	h, err := dummyPHC(ctx)
	if err != nil {
		return err
	}
	if _, err := VerifyPassword(ctx, h, "CHANGE_ME_dummy_attempt"); errors.Is(err, ErrBusy) {
		return err
	}
	return nil
}

// ValidatePassword checks the length (10 to 128 characters). No composition
// rules: length is what matters (doc 03 §10).
func ValidatePassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < MinPasswordLength || n > MaxPasswordLength {
		return fmt.Errorf("password must be %d to %d characters", MinPasswordLength, MaxPasswordLength)
	}
	return nil
}
