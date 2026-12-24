package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/netip"
	"strings"

	"golang.org/x/crypto/hkdf"
)

// Keys are the purpose-bound keys derived from the two root secrets.
type Keys struct {
	CSRF   []byte // HMAC key of the CSRF token (info "menuly csrf v1")
	Lookup []byte // HMAC key of email_hash and IP hashes (info "menuly lookup v1")
	TOTP   []byte // AES-256 key of the stored TOTP secrets (info "menuly totp v1")
	// TablePIN works out the PIN a waiting phone shows (info "menuly table pin v1").
	TablePIN []byte
}

// DeriveKeys derives the CSRF and lookup keys from sessionKey and the TOTP
// encryption key from totpKey, each with HKDF-SHA256 (32 bytes).
func DeriveKeys(sessionKey, totpKey string) Keys {
	return Keys{
		CSRF:   derive(sessionKey, "menuly csrf v1"),
		Lookup: derive(sessionKey, "menuly lookup v1"),
		TOTP:   derive(totpKey, "menuly totp v1"),

		TablePIN: derive(sessionKey, "menuly table pin v1"),
	}
}

func derive(root, info string) []byte {
	out := make([]byte, 32)
	// HKDF-SHA256 reads at most 255*32 bytes; 32 never fails.
	if _, err := io.ReadFull(hkdf.New(sha256.New, []byte(root), nil, []byte(info)), out); err != nil {
		panic("identity: hkdf: " + err.Error())
	}
	return out
}

// NewToken returns a random 256-bit token (base64url, unpadded) and its
// SHA-256 hash. Only the hash is stored; the raw token goes to its owner.
func NewToken() (raw string, hash []byte) {
	b := make([]byte, 32)
	// crypto/rand.Read does not return an error (Go 1.24+); it aborts instead.
	_, _ = rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw)
}

// HashToken returns the SHA-256 of a raw token. Tokens carry 256 bits of
// entropy, so a plain hash is enough.
func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// EmailHash is the hex HMAC-SHA256 of the lower-cased, trimmed email under the
// lookup key. Logs and events hold this, never the address (doc 09 §5.2).
func EmailHash(k Keys, email string) string {
	return keyedHash(k.Lookup, []byte(strings.ToLower(strings.TrimSpace(email))))
}

// IPPrefixHash is the hex HMAC-SHA256 of the full IPv4 address, or of the IPv6
// /64 (one subscriber's network), under the lookup key. An IPv4-mapped IPv6
// address counts as the IPv4 address. An invalid address has no network and
// is an error, so it never shares a bucket with other invalid addresses.
func IPPrefixHash(k Keys, ip netip.Addr) (string, error) {
	p, err := ipPrefix(ip)
	if err != nil {
		return "", err
	}
	return keyedHash(k.Lookup, p.AsSlice()), nil
}

func keyedHash(key, msg []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return hex.EncodeToString(m.Sum(nil))
}
