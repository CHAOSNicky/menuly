package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const fixtureLogin = "CHANGE_ME correct horse"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword(context.Background(), fixtureLogin)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword(context.Background(), hash, fixtureLogin); err != nil || !ok {
		t.Fatalf("correct password: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyPassword(context.Background(), hash, fixtureLogin+"x"); err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
	other, err := HashPassword(context.Background(), fixtureLogin)
	if err != nil || other == hash {
		t.Fatalf("two hashes of one password must differ (salt): %v", err)
	}
	if _, err := VerifyPassword(context.Background(), "not a hash", fixtureLogin); err == nil {
		t.Fatal("a malformed hash must be an error")
	}
	if _, err := VerifyPassword(context.Background(), "$argon2id$v=19$m=19456,t=2,p=1$!!$!!", fixtureLogin); err == nil {
		t.Fatal("a hash with invalid base64 must be an error")
	}
}

func TestPasswordParameters(t *testing.T) {
	hash, err := HashPassword(context.Background(), fixtureLogin)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC prefix: %q", hash)
	}
	if strings.Contains(hash, fixtureLogin) {
		t.Fatal("the hash must not contain the password")
	}
}

func TestValidatePasswordLength(t *testing.T) {
	cases := []struct {
		length int
		ok     bool
	}{{9, false}, {10, true}, {128, true}, {129, false}}
	for _, c := range cases {
		err := ValidatePassword(strings.Repeat("a", c.length))
		if (err == nil) != c.ok {
			t.Errorf("length %d: err=%v, want ok=%v", c.length, err, c.ok)
		}
	}
	// Length counts characters, not bytes.
	if err := ValidatePassword(strings.Repeat("ಕ", 10)); err != nil {
		t.Errorf("10 Kannada characters must be accepted: %v", err)
	}
}

func TestDummyVerifyDoesNotPanic(t *testing.T) {
	_ = DummyVerify(context.Background())
}

// DummyVerify does the same Argon2id work as a real check: its hash has the
// parameters of HashPassword (m=19456, t=2, p=1).
func TestDummyHashUsesHashPasswordParameters(t *testing.T) {
	_ = DummyVerify(context.Background())
	real, err := HashPassword(context.Background(), fixtureLogin)
	if err != nil {
		t.Fatal(err)
	}
	params := func(h string) string {
		parts := strings.Split(h, "$")
		if len(parts) != 6 {
			t.Fatalf("not a PHC string: %q", h)
		}
		return strings.Join(parts[1:4], "$")
	}
	if got, want := params(dummyHash), params(real); got != want || want != "argon2id$v=19$m=19456,t=2,p=1" {
		t.Fatalf("dummy hash parameters %q, HashPassword %q", got, want)
	}
	if len(strings.Split(dummyHash, "$")[4]) != len(strings.Split(real, "$")[4]) {
		t.Error("salt lengths differ")
	}
}

// With the limit reached, another computation waits for a free slot.
func TestArgonLimiterBlocksTheFifthUntilARelease(t *testing.T) {
	l := newArgonLimiter(4, time.Minute)
	var releases []func()
	for range 4 {
		rel, err := l.acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, rel)
	}
	got := make(chan error, 1)
	go func() {
		rel, err := l.acquire(context.Background())
		if err == nil {
			rel()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("the fifth acquire returned while 4 were held: %v", err)
	default:
	}
	releases[0]()
	if err := <-got; err != nil {
		t.Fatalf("acquire after a release: %v", err)
	}
}

func TestArgonLimiterTimesOutWithErrBusy(t *testing.T) {
	l := newArgonLimiter(1, 10*time.Millisecond)
	rel, err := l.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	if _, err := l.acquire(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

func TestArgonLimiterEndsWithTheContext(t *testing.T) {
	l := newArgonLimiter(1, time.Minute)
	rel, err := l.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.acquire(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

// Every Argon2id computation goes through the limiter: with it full, hashing,
// verifying, the dummy check and recovery codes all answer ErrBusy.
func TestEveryArgonComputationIsLimited(t *testing.T) {
	hash, err := HashPassword(context.Background(), fixtureLogin)
	if err != nil {
		t.Fatal(err)
	}
	prev := argonSlots
	argonSlots = newArgonLimiter(1, 10*time.Millisecond)
	defer func() { argonSlots = prev }()
	rel, err := argonSlots.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	ctx := context.Background()
	if _, err := HashPassword(ctx, fixtureLogin); !errors.Is(err, ErrBusy) {
		t.Errorf("HashPassword: %v", err)
	}
	if _, err := VerifyPassword(ctx, hash, fixtureLogin); !errors.Is(err, ErrBusy) {
		t.Errorf("VerifyPassword: %v", err)
	}
	if err := DummyVerify(ctx); !errors.Is(err, ErrBusy) {
		t.Errorf("DummyVerify: %v", err)
	}
	if _, err := VerifyRecoveryCode(ctx, hash, "abcd-efgh-jkmn"); !errors.Is(err, ErrBusy) {
		t.Errorf("VerifyRecoveryCode: %v", err)
	}
	if _, _, err := NewRecoveryCodes(ctx); !errors.Is(err, ErrBusy) {
		t.Errorf("NewRecoveryCodes: %v", err)
	}
}
