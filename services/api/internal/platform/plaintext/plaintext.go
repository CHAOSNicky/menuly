// Package plaintext checks text that restaurants type into the catalog:
// names, labels, descriptions. It is one rule in one place (doc 03 §10:
// validate size, type and format at the edge).
package plaintext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Valid reports whether s is valid UTF-8 of at most max characters without
// control characters: no line breaks, tabs or NUL. The database counts
// characters (char_length), so the limit is in characters, not bytes.
func Valid(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsFunc(s, unicode.IsControl)
}
