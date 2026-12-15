package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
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

// HashPassword returns the PHC string of an Argon2id hash with a random salt.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("identity: salt: %w", err)
	}
	return encodePHC(pw, salt, argonMemoryKiB, argonTime, argonThreads), nil
}

func encodePHC(pw string, salt []byte, memory, iterations uint32, threads uint8) string {
	sum := argon2.IDKey([]byte(pw), salt, iterations, memory, threads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum))
}

// VerifyPassword reports whether pw matches the PHC hash, in constant time. A
// malformed hash is an error; a wrong password is (false, nil).
func VerifyPassword(hash, pw string) (bool, error) {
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
	got := argon2.IDKey([]byte(pw), salt, iterations, memory, threads, uint32(len(want))) //nolint:gosec // length is at most 1024, checked above
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// DummyVerify does the work of one failed password check. Login calls it for
// an unknown email so that the response time does not reveal the account.
func DummyVerify() {
	dummyOnce.Do(func() {
		// Placeholder values only; the hash is never compared with anything real.
		dummyHash = encodePHC("CHANGE_ME_dummy_password", []byte("menuly-dummy-sal")[:argonSaltLen], argonMemoryKiB, argonTime, argonThreads)
	})
	_, _ = VerifyPassword(dummyHash, "CHANGE_ME_dummy_attempt")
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
