package identity

import (
	"bytes"
	"net/netip"
	"testing"
)

func testKeys() Keys {
	return DeriveKeys("CHANGE_ME_session_key_0123456789abcdef", "CHANGE_ME_totp_key_0123456789abcdefgh")
}

func TestDeriveKeys(t *testing.T) {
	k := testKeys()
	for name, v := range map[string][]byte{"CSRF": k.CSRF, "Lookup": k.Lookup, "TOTP": k.TOTP} {
		if len(v) != 32 {
			t.Errorf("%s key is %d bytes, want 32", name, len(v))
		}
	}
	if bytes.Equal(k.CSRF, k.Lookup) || bytes.Equal(k.CSRF, k.TOTP) || bytes.Equal(k.Lookup, k.TOTP) {
		t.Fatal("keys of different purposes must differ")
	}
	again := testKeys()
	if !bytes.Equal(k.CSRF, again.CSRF) || !bytes.Equal(k.TOTP, again.TOTP) {
		t.Fatal("derivation must be deterministic")
	}
}

func TestNewTokenAndHash(t *testing.T) {
	raw, hash := NewToken()
	raw2, _ := NewToken()
	if raw == raw2 || len(raw) < 43 {
		t.Fatalf("tokens must be unique and at least 256 bits: %q %q", raw, raw2)
	}
	if !bytes.Equal(hash, HashToken(raw)) || len(hash) != 32 {
		t.Fatal("HashToken must reproduce the hash returned by NewToken")
	}
	if bytes.Equal(hash, HashToken(raw2)) {
		t.Fatal("different tokens must hash differently")
	}
}

func TestEmailHashNormalizes(t *testing.T) {
	k := testKeys()
	a := EmailHash(k, "Owner@Example.test")
	if a != EmailHash(k, "  owner@example.test\n") {
		t.Fatal("EmailHash must lower-case and trim")
	}
	if a == EmailHash(k, "other@example.test") || len(a) != 64 {
		t.Fatalf("unexpected hash %q", a)
	}
	other := DeriveKeys("CHANGE_ME_another_session_key_0123456789", "x")
	if a == EmailHash(other, "owner@example.test") {
		t.Fatal("the hash must depend on the key")
	}
}

func TestIPPrefixHash(t *testing.T) {
	k := testKeys()
	hash := func(ip netip.Addr) string {
		t.Helper()
		h, err := IPPrefixHash(k, ip)
		if err != nil {
			t.Fatalf("IPPrefixHash(%v): %v", ip, err)
		}
		return h
	}
	v4 := netip.MustParseAddr("192.0.2.10")
	if hash(v4) == hash(netip.MustParseAddr("192.0.2.11")) {
		t.Fatal("IPv4 uses the full address")
	}
	if hash(v4) != hash(netip.MustParseAddr("::ffff:192.0.2.10")) {
		t.Fatal("an IPv4-mapped address is the IPv4 address")
	}
	a := netip.MustParseAddr("2001:db8:1:2:aaaa::1")
	b := netip.MustParseAddr("2001:db8:1:2:bbbb::2")
	c := netip.MustParseAddr("2001:db8:1:3::1")
	if hash(a) != hash(b) {
		t.Fatal("two addresses in one IPv6 /64 are one subscriber")
	}
	if hash(a) == hash(c) {
		t.Fatal("different /64 networks must differ")
	}
}

// An invalid address has no network: it is an error, never a bucket shared
// with every other invalid address.
func TestIPPrefixHashRefusesAnInvalidAddress(t *testing.T) {
	if h, err := IPPrefixHash(testKeys(), netip.Addr{}); err == nil || h != "" {
		t.Fatalf("IPPrefixHash(invalid) = %q, %v; want an error", h, err)
	}
	if _, err := ipPrefix(netip.Addr{}); err == nil {
		t.Fatal("ipPrefix(invalid) must fail")
	}
}
