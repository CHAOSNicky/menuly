package plaintext

import (
	"strings"
	"testing"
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
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Valid(c.s, c.max); got != c.want {
				t.Errorf("Valid(%q, %d) = %v, want %v", c.s, c.max, got, c.want)
			}
		})
	}
}
