package identity

import (
	"bytes"
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// rfcSecret is the SHA-1 test secret of RFC 6238 appendix B.
var rfcSecret = []byte("12345678901234567890")

func TestTOTPRFC6238Vectors(t *testing.T) {
	// The RFC lists 8-digit codes; the last 6 digits are the 6-digit code.
	vectors := []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, v := range vectors {
		step, ok := VerifyTOTP(rfcSecret, v.code, time.Unix(v.unix, 0), nil)
		if !ok || step != v.unix/30 {
			t.Errorf("t=%d code %s: step=%d ok=%v, want step %d", v.unix, v.code, step, ok, v.unix/30)
		}
	}
}

func TestTOTPAcceptsOneStepSkew(t *testing.T) {
	now := time.Unix(1111111111, 0) // step 37037037
	cur := now.Unix() / 30
	for _, d := range []int64{-1, 0, 1} {
		step, ok := VerifyTOTP(rfcSecret, totpCode(rfcSecret, cur+d), now, nil)
		if !ok || step != cur+d {
			t.Errorf("skew %d: step=%d ok=%v", d, step, ok)
		}
	}
}

func TestTOTPRejectsTwoStepSkew(t *testing.T) {
	now := time.Unix(1111111111, 0)
	cur := now.Unix() / 30
	for _, d := range []int64{-2, 2, -10} {
		if _, ok := VerifyTOTP(rfcSecret, totpCode(rfcSecret, cur+d), now, nil); ok {
			t.Errorf("skew %d must be rejected", d)
		}
	}
}

func TestTOTPRejectsReplayInSameStep(t *testing.T) {
	now := time.Unix(1111111111, 0)
	cur := now.Unix() / 30
	code := totpCode(rfcSecret, cur)

	step, ok := VerifyTOTP(rfcSecret, code, now, nil)
	if !ok {
		t.Fatal("first use must be accepted")
	}
	if _, ok := VerifyTOTP(rfcSecret, code, now, &step); ok {
		t.Fatal("the same step must be rejected once it is the last used step")
	}
	earlier := cur + 1
	if _, ok := VerifyTOTP(rfcSecret, code, now, &earlier); ok {
		t.Fatal("a step before the last used step must be rejected")
	}
	// A later step stays usable, and an earlier last step does not block it.
	before := cur - 1
	if s, ok := VerifyTOTP(rfcSecret, code, now, &before); !ok || s != cur {
		t.Fatalf("a step after lastStep must be accepted: %d %v", s, ok)
	}
	next := totpCode(rfcSecret, cur+1)
	if s, ok := VerifyTOTP(rfcSecret, next, now, &cur); !ok || s != cur+1 {
		t.Fatalf("the following step must be accepted: %d %v", s, ok)
	}
}

func TestTOTPCodeFormat(t *testing.T) {
	now := time.Unix(1111111111, 0)
	good := totpCode(rfcSecret, now.Unix()/30)
	for _, code := range []string{"", good[:5], good + "1", "abcdef", " " + good[:5], good[:5] + "x", "٠٠٠٠٠٠", good + " ", "12 456"} {
		if _, ok := VerifyTOTP(rfcSecret, code, now, nil); ok {
			t.Errorf("code %q must be rejected", code)
		}
	}
	if _, ok := VerifyTOTP(rfcSecret, good, now, nil); !ok {
		t.Fatal("the well-formed code must pass")
	}
	if _, ok := VerifyTOTP(nil, "000000", now, nil); ok {
		t.Fatal("an empty secret must never verify")
	}
}

func FuzzVerifyTOTPCode(f *testing.F) {
	for _, seed := range []string{"", "000000", "287082", "12345", "1234567", "abcdef", "\x00\xff", "٠٠٠٠٠٠"} {
		f.Add(seed, int64(59))
	}
	f.Fuzz(func(t *testing.T, code string, unix int64) {
		now := time.Unix(unix, 0)
		_, _ = VerifyTOTP(rfcSecret, code, now, nil)
		last := unix / 30
		_, _ = VerifyTOTP(rfcSecret, code, now, &last)
	})
}

func TestNewTOTPSecret(t *testing.T) {
	a, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewTOTPSecret()
	if len(a) != 20 || bytes.Equal(a, b) {
		t.Fatalf("secret must be 20 random bytes: %d", len(a))
	}
}

func TestSecretEncryptionRoundTripAndTamper(t *testing.T) {
	k := testKeys()
	secret, _ := NewTOTPSecret()
	enc, err := EncryptSecret(k, secret)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, secret) {
		t.Fatal("the ciphertext must not contain the secret")
	}
	got, err := DecryptSecret(k, enc)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("round trip: %v", err)
	}
	enc2, _ := EncryptSecret(k, secret)
	if bytes.Equal(enc, enc2) {
		t.Fatal("two encryptions must use different nonces")
	}

	for i := range enc {
		bad := bytes.Clone(enc)
		bad[i] ^= 0x01
		if _, err := DecryptSecret(k, bad); err == nil {
			t.Fatalf("flipping byte %d must fail (the version byte is checked too)", i)
		}
	}
	if _, err := DecryptSecret(k, enc[:5]); err == nil {
		t.Fatal("a truncated ciphertext must fail")
	}
	if _, err := DecryptSecret(k, nil); err == nil {
		t.Fatal("an empty ciphertext must fail")
	}
	other := DeriveKeys("CHANGE_ME_session_key_0123456789abcdef", "CHANGE_ME_a_different_totp_key_0123456")
	if _, err := DecryptSecret(other, enc); err == nil {
		t.Fatal("another key must fail")
	}
}

func TestOTPAuthURI(t *testing.T) {
	uri := OTPAuthURI(rfcSecret, "owner@example.test")
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "otpauth" || u.Host != "totp" || q.Get("issuer") != "Menuly" ||
		q.Get("secret") != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || q.Get("digits") != "6" || q.Get("period") != "30" {
		t.Fatalf("unexpected URI %q", uri)
	}
	if !strings.Contains(u.Path, "owner@example.test") || !strings.HasPrefix(u.Path, "/Menuly:") {
		t.Fatalf("unexpected label %q", u.Path)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes, err := NewRecoveryCodes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("want 10 codes and hashes, got %d and %d", len(codes), len(hashes))
	}
	format := regexp.MustCompile(`^[a-z2-9]{4}-[a-z2-9]{4}-[a-z2-9]{4}$`)
	seen := map[string]bool{}
	for i, c := range codes {
		if !format.MatchString(c) {
			t.Errorf("code %q has the wrong format", c)
		}
		if seen[c] {
			t.Errorf("duplicate code or hash %q", c)
		}
		seen[c] = true
		if !strings.HasPrefix(hashes[i], "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(hashes[i], c) {
			t.Errorf("hash %q is not an argon2id PHC string", hashes[i])
		}
		if ok, err := VerifyRecoveryCode(context.Background(), hashes[i], c); err != nil || !ok {
			t.Errorf("code %q must verify: ok=%v err=%v", c, ok, err)
		}
		if ok, err := VerifyRecoveryCode(context.Background(), hashes[i], codes[(i+1)%len(codes)]); err != nil || ok {
			t.Errorf("another code must not verify: ok=%v err=%v", ok, err)
		}
		// Lower case, upper case, no hyphens and spaces all name the same code.
		for _, variant := range []string{strings.ToUpper(c), strings.ReplaceAll(c, "-", ""), " " + strings.ReplaceAll(c, "-", " ") + " "} {
			if ok, err := VerifyRecoveryCode(context.Background(), hashes[i], variant); err != nil || !ok {
				t.Errorf("variant %q must verify: ok=%v err=%v", variant, ok, err)
			}
			if NormalizeRecoveryCode(variant) != c {
				t.Errorf("variant %q normalizes to %q, want %q", variant, NormalizeRecoveryCode(variant), c)
			}
		}
	}
	if NormalizeRecoveryCode("short") == NormalizeRecoveryCode("shorter") {
		t.Error("distinct invalid inputs must not collapse")
	}
}

// Input with a multi-byte character is never sliced into a code: it
// normalizes to the empty string, whatever its byte length.
func TestNormalizeRecoveryCodeRejectsNonASCII(t *testing.T) {
	for _, in := range []string{"абвгде", "abcd-efgh-jkm\u00e9", "ａｂｃｄ-ｅｆｇｈ-ｊｋｍｎ", "abcdefghijk\u0130", "\u1e9e\u1e9e\u1e9e\u1e9e"} {
		if got := NormalizeRecoveryCode(in); got != "" {
			t.Errorf("NormalizeRecoveryCode(%q) = %q, want \"\"", in, got)
		}
	}
}
