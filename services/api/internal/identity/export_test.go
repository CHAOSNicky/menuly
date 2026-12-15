package identity

import "time"

// CountDummyVerify makes DummyVerify count its calls into n until restore.
func CountDummyVerify(n *int) (restore func()) {
	prev := dummyVerify
	dummyVerify = func() {
		*n++
		prev()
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
	hashPassword = func(pw string) (string, error) {
		*n++
		return prev(pw)
	}
	return func() { hashPassword = prev }
}
