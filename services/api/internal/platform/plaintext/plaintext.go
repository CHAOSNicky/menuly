// Package plaintext checks text that restaurants type into the catalog:
// names, labels, descriptions. It is one rule in one place (doc 03 §10:
// validate size, type and format at the edge).
package plaintext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The two joiners shape Kannada and other Indic scripts, so they are the only
// invisible format characters the rule lets through.
const (
	zwnj = '\u200C' // zero-width non-joiner
	zwj  = '\u200D' // zero-width joiner
)

// refused is a character the rule refuses: a control character (line break,
// tab, NUL) or an invisible format character (category Cf: bidirectional
// overrides and isolates, zero-width space, byte order mark, soft hyphen),
// which would let a text read differently from what is stored.
func refused(r rune) bool {
	return unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != zwnj && r != zwj)
}

// Valid reports whether s is valid UTF-8 of at most max characters without
// control or invisible format characters. The database counts characters
// (char_length), so the limit is in characters, not bytes.
func Valid(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsFunc(s, refused)
}
