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
