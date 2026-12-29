// Package identity holds the primitives of email and password login: limits,
// password hashing, random tokens, keyed hashes, TOTP and recovery codes.
package identity

import "time"

// Authentication limits (D-100, founder decision of 2026-12-15; doc 03 §10).
// They live here and nowhere else.
const (
	// AdminSessionIdle and AdminSessionAbsolute bound the internal dashboard session.
	AdminSessionIdle     = 2 * time.Hour
	AdminSessionAbsolute = 12 * time.Hour

	// AppSessionIdle and AppSessionAbsolute bound the restaurant dashboard session.
	AppSessionIdle     = 7 * 24 * time.Hour
	AppSessionAbsolute = 30 * 24 * time.Hour

	// ResetLinkLifetime and InvitationLifetime are the lifetimes of email links.
	ResetLinkLifetime  = 60 * time.Minute
	InvitationLifetime = 7 * 24 * time.Hour

	// ResetEmailsPerAccount is the password reset emails per account in
	// ResetEmailWindow (D-102); further requests answer as usual and send nothing.
	ResetEmailsPerAccount = 3
	ResetEmailWindow      = time.Hour

	// ThrottleWindow is the window in which failures are counted, and the time
	// an account or IP stays refused once it reached its limit.
	ThrottleWindow = 15 * time.Minute

	// MaxAccountFailures is the failed logins per account in ThrottleWindow.
	// Failed TOTP and recovery codes count towards the same limit.
	MaxAccountFailures = 5

	// MaxIPFailures is the failed logins per client IP in ThrottleWindow.
	MaxIPFailures = 30
)

// PurgeRetention is how long a session, an auth token or an auth_failures
// row is kept past its expiry before identity.purge_expired deletes it
// (doc 05 §6).
const PurgeRetention = 30 * 24 * time.Hour

// Password length bounds in characters (doc 03 §10).
const (
	MinPasswordLength = 10
	MaxPasswordLength = 128
)

// TOTP parameters: RFC 6238 with HMAC-SHA1, 6 digits and 30 seconds, the
// combination every authenticator app supports.
const (
	TOTPDigits     = 6
	TOTPPeriod     = 30 * time.Second
	TOTPSkewSteps  = 1
	TOTPSecretSize = 20
	// RecoveryCodeCount is the number of recovery codes issued with an enrolment.
	RecoveryCodeCount = 10
)

// The in-process request limit per client IP on the unsafe methods (POST, PUT,
// PATCH, DELETE) of /api/auth/* (doc 03 §10 **[R]**; safe methods take no
// token, R26): AuthRequestRate requests a second with a burst of
// AuthRequestBurst.
const (
	AuthRequestRate  = 1.0
	AuthRequestBurst = 10
)

// Argon2id concurrency (R1 of the T5 review; founder decision of 2026-12-15).
// Each computation allocates 19 MiB, so at most MaxConcurrentArgon run at
// once: 4 x 19 MiB, two per vCPU, well inside the service's MemoryMax. A
// caller waits up to ArgonWait for a slot, then gets ErrBusy (503 busy,
// Retry-After ArgonWait in seconds).
const (
	MaxConcurrentArgon = 4
	ArgonWait          = 5 * time.Second
)

// The limit per client IP on reads of a public menu: 600 a minute, high since
// all guests on a restaurant's Wi-Fi share one address (doc 03 §6).
const (
	PublicMenuReadRate  = 10.0
	PublicMenuReadBurst = 600
)

// The limit per client IP on what guests send to /api/public/*: 60 a minute,
// since all guests on a restaurant's Wi-Fi share one address. Reading is free.
const (
	PublicRequestRate  = 1.0
	PublicRequestBurst = 60
)
