package identity

import (
	"strings"
	"testing"
)

const fixtureLogin = "CHANGE_ME correct horse"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword(fixtureLogin)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword(hash, fixtureLogin); err != nil || !ok {
		t.Fatalf("correct password: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyPassword(hash, fixtureLogin+"x"); err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
	other, err := HashPassword(fixtureLogin)
	if err != nil || other == hash {
		t.Fatalf("two hashes of one password must differ (salt): %v", err)
	}
	if _, err := VerifyPassword("not a hash", fixtureLogin); err == nil {
		t.Fatal("a malformed hash must be an error")
	}
	if _, err := VerifyPassword("$argon2id$v=19$m=19456,t=2,p=1$!!$!!", fixtureLogin); err == nil {
		t.Fatal("a hash with invalid base64 must be an error")
	}
}

func TestPasswordParameters(t *testing.T) {
	hash, err := HashPassword(fixtureLogin)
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
	DummyVerify()
}
