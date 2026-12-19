package plaintext

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestValid(t *testing.T) {
	cases := []struct {
		name string
		s    string
		max  int
		want bool
	}{
		{"empty", "", 10, true},
		{"ascii", "Masala Dosa", 11, true},
		{"too long", "Masala Dosa", 10, false},
		{"counts characters, not bytes", strings.Repeat("ಅ", 30), 30, true},
		{"one character over in Kannada", strings.Repeat("ಅ", 31), 30, false},
		{"line break", "a\nb", 10, false},
		{"tab", "a\tb", 10, false},
		{"NUL", "a\x00b", 10, false},
		{"invalid UTF-8", "a\xffb", 10, false},
		{"unicode control", "a\u0085b", 10, false},
		{"right-to-left override", "Tea\u202Eeeffoc", 30, false},
		{"bidi isolate", "a\u2066b", 10, false},
		{"zero-width space", "Full\u200B", 10, false},
		{"byte order mark", "\uFEFFFull", 10, false},
		{"soft hyphen", "Dosa\u00AD", 10, false},
		{"zero-width non-joiner in Kannada", "ಕ\u200Cಕ", 10, true},
		{"zero-width joiner in Kannada", "ಕ\u200Dಕ", 10, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Valid(c.s, c.max); got != c.want {
				t.Errorf("Valid(%q, %d) = %v, want %v", c.s, c.max, got, c.want)
			}
		})
	}
}

// FuzzValid checks that whatever Valid accepts is valid UTF-8 within the
// limit and holds no control or invisible format character but the two
// joiners.
func FuzzValid(f *testing.F) {
	for _, seed := range []string{"Masala Dosa", "a\nb", "Tea\u202Eeeffoc", "Full\u200B", "ಕ\u200Dಕ", "a\xffb", "\uFEFF"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if !Valid(s, 100) {
			return
		}
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 100 {
			t.Fatalf("accepted %q", s)
		}
		for _, r := range s {
			if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != 0x200C && r != 0x200D) {
				t.Fatalf("accepted %q with %U", s, r)
			}
		}
	})
}
