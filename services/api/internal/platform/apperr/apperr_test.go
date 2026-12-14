package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestKindAndCode(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", New(NotFound, "menu_not_found", "No such menu."))
	var e *Error
	if !errors.As(err, &e) || e.Kind != NotFound || e.Code != "menu_not_found" || e.Message != "No such menu." {
		t.Fatalf("unexpected error: %+v", e)
	}
	if got := KindOf(err); got != NotFound {
		t.Fatalf("KindOf = %v", got)
	}
	if got := KindOf(errors.New("plain")); got != Unknown {
		t.Fatalf("KindOf(plain) = %v", got)
	}
}

func TestInvalidCarriesFields(t *testing.T) {
	err := Invalid("validation_failed", map[string]string{"slug": "too_short"})
	var e *Error
	if !errors.As(err, &e) || e.Kind != Validation || e.Fields["slug"] != "too_short" {
		t.Fatalf("unexpected error: %+v", e)
	}
}
