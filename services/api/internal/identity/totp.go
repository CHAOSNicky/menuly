package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default HMAC-SHA1, the algorithm every authenticator app supports
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// secretVersion is the first byte of an encrypted TOTP secret.
const secretVersion byte = 1

// NewTOTPSecret returns 20 random bytes (the RFC 4226 recommended size).
func NewTOTPSecret() ([]byte, error) {
	s := make([]byte, TOTPSecretSize)
	if _, err := rand.Read(s); err != nil {
		return nil, fmt.Errorf("identity: totp secret: %w", err)
	}
	return s, nil
}

// EncryptSecret seals a TOTP secret with AES-256-GCM under the TOTP key. The
// result is version byte, 12-byte nonce, ciphertext and tag; the version byte
// is authenticated.
func EncryptSecret(k Keys, s []byte) ([]byte, error) {
	aead, err := newAEAD(k)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 1, 1+aead.NonceSize()+len(s)+aead.Overhead())
	out[0] = secretVersion
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("identity: nonce: %w", err)
	}
	out = append(out, nonce...)
	return aead.Seal(out, nonce, s, out[:1]), nil
}

// DecryptSecret opens a value made by EncryptSecret. A wrong key, a changed
// byte or an unknown version is an error.
func DecryptSecret(k Keys, c []byte) ([]byte, error) {
	aead, err := newAEAD(k)
	if err != nil {
		return nil, err
	}
	n := aead.NonceSize()
	if len(c) < 1+n+aead.Overhead() || c[0] != secretVersion {
		return nil, errors.New("identity: invalid encrypted secret")
	}
	plain, err := aead.Open(nil, c[1:1+n], c[1+n:], c[:1])
	if err != nil {
		return nil, errors.New("identity: invalid encrypted secret")
	}
	return plain, nil
}

func newAEAD(k Keys) (cipher.AEAD, error) {
	block, err := aes.NewCipher(k.TOTP)
	if err != nil {
		return nil, fmt.Errorf("identity: totp key: %w", err)
	}
	return cipher.NewGCM(block)
}

// totpModulus is 10^TOTPDigits.
var totpModulus = func() uint32 {
	m := uint32(1)
	for range TOTPDigits {
		m *= 10
	}
	return m
}()

// totpCode returns the 6-digit code of one time step (RFC 6238 on RFC 4226).
func totpCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // steps are non-negative; callers skip negative ones
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", TOTPDigits, bin%totpModulus)
}

// VerifyTOTP checks a 6-digit code against the current step and one step
// either side. When lastStep is not nil, steps up to and including *lastStep
// are rejected (a code works once). It returns the matched step; the caller
// stores it with a conditional UPDATE so two concurrent uses cannot both win.
func VerifyTOTP(secret []byte, code string, now time.Time, lastStep *int64) (step int64, ok bool) {
	if len(secret) == 0 || !validCodeFormat(code) {
		return 0, false
	}
	current := now.Unix() / int64(TOTPPeriod/time.Second)
	// Every candidate is checked, so the time taken does not depend on which
	// step matches.
	matched := false
	for d := int64(-TOTPSkewSteps); d <= TOTPSkewSteps; d++ {
		s := current + d
		if s < 0 || (lastStep != nil && s <= *lastStep) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 && !matched {
			matched, step = true, s
		}
	}
	return step, matched
}

func validCodeFormat(code string) bool {
	if len(code) != TOTPDigits {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

// OTPAuthURI is the otpauth:// URI an authenticator app enrols from.
func OTPAuthURI(secret []byte, account string) string {
	const issuer = "Menuly"
	q := url.Values{}
	q.Set("secret", base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret))
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(TOTPDigits))
	q.Set("period", fmt.Sprint(int(TOTPPeriod/time.Second)))
	return (&url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + account, RawQuery: q.Encode()}).String()
}

// recoveryAlphabet has 32 characters without l, o, 0 and 1, so a code can be
// read and typed without mistakes and each random byte maps without bias.
const recoveryAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

const recoveryLength = 12

// NewRecoveryCodes returns RecoveryCodeCount unique codes (xxxx-xxxx-xxxx, 60
// bits each) and their Argon2id PHC hashes for storage (doc 05 §3.1).
func NewRecoveryCodes(ctx context.Context) (codes []string, hashes []string, err error) {
	seen := make(map[string]bool, RecoveryCodeCount)
	for len(codes) < RecoveryCodeCount {
		b := make([]byte, recoveryLength)
		if _, err := rand.Read(b); err != nil {
			return nil, nil, fmt.Errorf("identity: recovery code: %w", err)
		}
		var sb strings.Builder
		for i, v := range b {
			if i > 0 && i%4 == 0 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[v&31])
		}
		c := sb.String()
		if seen[c] {
			continue
		}
		seen[c] = true
		h, err := HashPassword(ctx, NormalizeRecoveryCode(c))
		if err != nil {
			return nil, nil, err
		}
		codes = append(codes, c)
		hashes = append(hashes, h)
	}
	return codes, hashes, nil
}

// NormalizeRecoveryCode lower-cases a typed code and removes spaces and
// hyphens; a code of the right length is returned as xxxx-xxxx-xxxx. Any
// other input is returned without separators, so it can never match a hash;
// input with a non-ASCII character gives "".
func NormalizeRecoveryCode(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return "" // never a code: slicing by byte would cut a character
		}
	}
	s = strings.ToLower(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, s))
	if len(s) != recoveryLength {
		return s
	}
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12]
}

// VerifyRecoveryCode reports whether code (as typed) matches an Argon2id hash
// from NewRecoveryCodes. The caller checks a user's unused codes one by one.
func VerifyRecoveryCode(ctx context.Context, hash, code string) (bool, error) {
	return VerifyPassword(ctx, hash, NormalizeRecoveryCode(code))
}
