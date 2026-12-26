package content

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// Limits of the evidence note and the changes-requested comment, in characters.
// The database holds the note limit as a check constraint (migration 00010).
const (
	MaxEvidenceNoteChars = 2000
	MaxCommentChars      = 1000
)

// EvidenceMethods are the ways an approval was given outside the app (D-108).
var EvidenceMethods = []string{"whatsapp", "phone", "in_person", "email"}

// Evidence records an approval given outside the app, or on the restaurant's
// behalf: who agreed, how, when and a note (D-108). A screenshot belongs to the
// change request, which the approval names by change_request_id.
type Evidence struct {
	Method   string    // one of EvidenceMethods
	AgreedBy uuid.UUID // an active Owner or Manager; the database check is the caller's
	AgreedAt time.Time
	Note     string
}

// ValidateEvidence checks the method, the note and the time of agreement and
// returns the evidence normalized: note trimmed, time in UTC. The agreed_at must
// not be after now, nor before notBefore (the revision's submitted_at; nil for
// a Platform Owner's own edit, which has no lower bound). Field names are
// "method", "note" and "agreed_at"; whether AgreedBy is an active Owner or
// Manager (agreed_by_invalid) needs the database and is not checked here.
func ValidateEvidence(e Evidence, notBefore *time.Time, now time.Time) (Evidence, error) {
	errs := map[string]string{}
	out := e
	if !slices.Contains(EvidenceMethods, e.Method) {
		errs["method"] = "method_invalid"
	}
	out.Note = strings.TrimSpace(e.Note)
	if out.Note == "" || !plaintext.Valid(out.Note, MaxEvidenceNoteChars) {
		errs["note"] = "note_invalid"
	}
	out.AgreedAt = e.AgreedAt.UTC()
	if e.AgreedAt.IsZero() || e.AgreedAt.After(now) || (notBefore != nil && e.AgreedAt.Before(*notBefore)) {
		errs["agreed_at"] = "agreed_at_invalid"
	}
	if len(errs) != 0 {
		return Evidence{}, apperr.Invalid("validation", errs)
	}
	return out, nil
}

// ValidateComment checks the comment of a changes-requested decision: trimmed,
// 1 to 1,000 characters, plain text. The error is on the field "comment" with
// comment_required (empty) or comment_invalid.
func ValidateComment(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", apperr.Invalid("validation", map[string]string{"comment": "comment_required"})
	case !plaintext.Valid(s, MaxCommentChars):
		return "", apperr.Invalid("validation", map[string]string{"comment": "comment_invalid"})
	}
	return s, nil
}

// EvidenceRequest is the evidence object of a request body (doc 03 §5): the
// service validates every field, so a missing one is a field error, not a bad
// request.
type EvidenceRequest struct {
	Method         *string    `json:"method"`
	AgreedByUserID *uuid.UUID `json:"agreed_by_user_id"`
	AgreedAt       *time.Time `json:"agreed_at"`
	Note           *string    `json:"note"`
}

// Evidence returns the request's evidence, nil when the request has none.
func (r *EvidenceRequest) Evidence() *Evidence {
	if r == nil {
		return nil
	}
	e := &Evidence{}
	if r.Method != nil {
		e.Method = *r.Method
	}
	if r.AgreedByUserID != nil {
		e.AgreedBy = *r.AgreedByUserID
	}
	if r.AgreedAt != nil {
		e.AgreedAt = *r.AgreedAt
	}
	if r.Note != nil {
		e.Note = *r.Note
	}
	return e
}
