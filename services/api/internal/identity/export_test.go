package identity

import (
	"context"
	"time"
)

// CountDummyVerify makes DummyVerify count its calls into n until restore.
func CountDummyVerify(n *int) (restore func()) {
	prev := dummyVerify
	dummyVerify = func(ctx context.Context) error {
		*n++
		return prev(ctx)
	}
	return func() { dummyVerify = prev }
}

// TOTPCode is the code of the time step of now.
func TOTPCode(secret []byte, now time.Time) string {
	return totpCode(secret, now.Unix()/int64(TOTPPeriod/time.Second))
}

// CountHashPassword makes the reset handlers count their password hashes
// into n until restore.
func CountHashPassword(n *int) (restore func()) {
	prev := hashPassword
	hashPassword = func(ctx context.Context, pw string) (string, error) {
		*n++
		return prev(ctx, pw)
	}
	return func() { hashPassword = prev }
}

// SetArgonLimit replaces the process-wide Argon2id limiter with one of n slots
// and the given wait, until restore.
func SetArgonLimit(n int, wait time.Duration) (restore func()) {
	prev := argonSlots
	argonSlots = newArgonLimiter(n, wait)
	return func() { argonSlots = prev }
}

// HoldArgon takes every slot of the Argon2id limiter, so each computation
// waits (and with a short wait answers ErrBusy), until release.
func HoldArgon() (release func()) {
	var rels []func()
	for range cap(argonSlots.slots) {
		rel, err := argonSlots.acquire(context.Background())
		if err != nil {
			panic(err)
		}
		rels = append(rels, rel)
	}
	return func() {
		for _, r := range rels {
			r()
		}
	}
}
