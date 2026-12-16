package tenancy

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestValidateSlug(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in, want string
		valid          bool
	}{
		{"two characters", "ab", "", false},
		{"three characters", "abc", "abc", true},
		{"forty characters", strings.Repeat("a", 40), strings.Repeat("a", 40), true},
		{"forty-one characters", strings.Repeat("a", 41), "", false},
		{"leading hyphen", "-ab", "", false},
		{"trailing hyphen", "ab-", "", false},
		{"double hyphen", "a--b", "", false},
		{"space inside", "Ab C", "", false},
		{"trimmed and lower-cased", " Cafe-1 ", "cafe-1", true},
		{"digits only", "123", "123", true},
		{"underscore", "a_c", "", false},
		{"empty", "", "", false},
		{"only spaces", "   ", "", false},
		{"Arabic-Indic digits", "٣٣٣", "", false},
		{"Kannada digits", "೩೩೩", "", false},
		{"fullwidth letters", "ａｂｃ", "", false},
		{"Kelvin sign folds to k", "Kaf", "", false},
		{"newline inside", "ab\nc", "", false},
		{"dot", "a.b", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateSlug(tt.in)
			if tt.valid {
				if err != nil || got != tt.want {
					t.Fatalf("ValidateSlug(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
				}
				return
			}
			if !errors.Is(err, ErrSlugInvalid) || got != "" {
				t.Fatalf("ValidateSlug(%q) = %q, %v; want ErrSlugInvalid", tt.in, got, err)
			}
		})
	}
}

func FuzzValidateSlug(f *testing.F) {
	for _, s := range []string{"", "ab", "abc", "-ab", "a--b", " Cafe-1 ", "Kaf", "٣٣٣", "ab\x00c", strings.Repeat("a", 41)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		got, err := ValidateSlug(in)
		if err != nil {
			if !errors.Is(err, ErrSlugInvalid) || got != "" {
				t.Fatalf("ValidateSlug(%q) = %q, %v", in, got, err)
			}
			return
		}
		// Whatever is accepted is a clean D-02 slug.
		if !utf8.ValidString(got) || len(got) < minSlugLen || len(got) > maxSlugLen || !slugPattern.MatchString(got) {
			t.Fatalf("ValidateSlug(%q) accepted %q", in, got)
		}
	})
}
