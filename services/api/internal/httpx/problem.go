// Package httpx holds the HTTP foundation: the router with its middleware and
// the problem details error responses (RFC 9457, doc 03 §5).
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// ProblemContentType is the media type of every error response.
const ProblemContentType = "application/problem+json"

// Problem is the body of an error response. It never holds internal detail.
type Problem struct {
	Type      string            `json:"type"`
	Title     string            `json:"title"`
	Status    int               `json:"status"`
	Code      string            `json:"code"`
	Detail    string            `json:"detail,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
	Errors    map[string]string `json:"errors,omitempty"`
	// CSRFToken is set only by the closed-access answer of GET /api/auth/session,
	// so the page can still log out (doc 03 §12).
	CSRFToken string `json:"csrf_token,omitempty"`
}

var kindStatus = map[apperr.Kind]int{
	apperr.NotFound:        http.StatusNotFound,
	apperr.Validation:      http.StatusUnprocessableEntity,
	apperr.Conflict:        http.StatusConflict,
	apperr.Forbidden:       http.StatusForbidden,
	apperr.Unauthenticated: http.StatusUnauthorized,
	apperr.TooMany:         http.StatusTooManyRequests,
}

// WriteError writes err as a problem details response. An *apperr.Error maps
// to the status of its kind. Any other error is logged and answered with a
// plain 500 "internal": the response never carries its text.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apperr.Error
	if errors.As(err, &ae) && kindStatus[ae.Kind] != 0 {
		writeProblem(w, r, Problem{
			Status: kindStatus[ae.Kind], Code: ae.Code, Detail: ae.Message, Errors: ae.Fields,
		})
		return
	}
	loggerFrom(r).ErrorContext(r.Context(), "unhandled error", "error", err)
	writeProblem(w, r, Problem{Status: http.StatusInternalServerError, Code: "internal"})
}

// writeProblem fills the common fields and writes p.
func writeProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	p.Type = "about:blank"
	p.Title = http.StatusText(p.Status)
	p.RequestID = logging.RequestID(r.Context())
	w.Header().Set("Content-Type", ProblemContentType)
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// loggerFrom returns the request logger (set by NewRouter) or the default.
func loggerFrom(r *http.Request) *slog.Logger {
	if l, ok := r.Context().Value(loggerKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

type loggerKey struct{}

// Logger returns the request logger: its lines carry the request ID and the
// user and restaurant the access middleware put in the context.
func Logger(r *http.Request) *slog.Logger { return loggerFrom(r) }

// WriteStatus writes a problem for a status that has no application error
// kind, such as 503, with a fixed code.
func WriteStatus(w http.ResponseWriter, r *http.Request, status int, code string) {
	writeProblem(w, r, Problem{Status: status, Code: code})
}

// WriteStatusWithCSRF is WriteStatus for a session request that is answered with
// an error but still holds a live session: the body carries the session's CSRF
// token so that the page can log out.
func WriteStatusWithCSRF(w http.ResponseWriter, r *http.Request, status int, code, csrfToken string) {
	writeProblem(w, r, Problem{Status: status, Code: code, CSRFToken: csrfToken})
}
