package ids

import (
	"testing"

	"github.com/google/uuid"
)

func TestNewIDIsV7(t *testing.T) {
	a, b := New(), New()
	if a.Version() != 7 || a.Variant() != uuid.RFC4122 {
		t.Fatalf("%s is not a v7 UUID", a)
	}
	if a == b || a == uuid.Nil {
		t.Fatal("IDs must be unique and non-nil")
	}
}
