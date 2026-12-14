// Package apperr defines the errors services return to the HTTP layer.
//
// A service says what went wrong in terms of a Kind and a stable Code; the
// httpx package turns that into a problem details response (RFC 9457). The
// Message is written for the person using the product and must hold no
// internal detail. Any error that is not an *Error is an internal error: the
// response says nothing about it and the log has the details.
package apperr

import "errors"

// Kind is the class of an application error.
type Kind int

// Kinds. Unknown is the kind of every error that is not an *Error.
const (
	Unknown Kind = iota
	NotFound
	Validation
	Conflict
	Forbidden
	Unauthenticated
	TooMany
)

// Error is an application error with a stable machine-readable code.
type Error struct {
	Kind    Kind
	Code    string            // stable, e.g. "version_conflict"
	Message string            // safe to show to the user
	Fields  map[string]string // field name to error code, for Validation
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// New returns an *Error.
func New(kind Kind, code, msg string) error {
	return &Error{Kind: kind, Code: code, Message: msg}
}

// Invalid returns a Validation error with per-field codes.
func Invalid(code string, fields map[string]string) error {
	return &Error{Kind: Validation, Code: code, Message: "The request has invalid fields.", Fields: fields}
}

// KindOf returns the kind of err, or Unknown.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Unknown
}
