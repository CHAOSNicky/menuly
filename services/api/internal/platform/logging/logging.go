// Package logging builds the structured JSON logger (doc 09 §5.2, doc 03 §10).
//
// Logs go to stdout and from there to journald. Every line has ts, level, msg,
// app_version and env, plus request_id, restaurant_id and user_id when the
// context carries them. Sensitive keys are replaced and the password of a
// URL inside a string value is removed, so a DSN in an error text cannot leak.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

const redacted = "[redacted]"

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyRestaurantID
	keyUserID
)

// WithRequestID returns a context whose log lines carry request_id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyRequestID, id)
}

// WithRestaurantID returns a context whose log lines carry restaurant_id.
func WithRestaurantID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, keyRestaurantID, id.String())
}

// WithUserID returns a context whose log lines carry user_id.
func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, keyUserID, id.String())
}

// RequestID returns the request ID in ctx, or "".
func RequestID(ctx context.Context) string {
	s, _ := ctx.Value(keyRequestID).(string)
	return s
}

// allowed lists exact, lower-case keys that are never redacted, though a
// fragment below would match them: email_hash is an HMAC, never the address,
// and client_ip is the caller address of an auth request. It is checked
// before the fragments and the exact keys. The spelling must match: a key
// that differs only in case (Email_Hash, CLIENT_IP) is redacted, like any
// other key.
var allowed = map[string]bool{"email_hash": true, "client_ip": true}

// sensitive lists key fragments; a key is redacted when it contains one
// (case-insensitive), so reset_link and session_token match too.
var sensitive = []string{
	"password", "passwd", "token", "session", "cookie", "authorization",
	"secret", "link", "body", "user_agent", "email", "otp", "totp", "csrf",
	"query", "phone", "address", "bearer",
}

// sensitiveExact lists short keys that are matched whole, because as
// fragments they would hit harmless keys ("ip" in "description").
var sensitiveExact = map[string]bool{"ip": true, "dsn": true, "uri": true, "jwt": true}

func isSensitive(key string) bool {
	if allowed[key] {
		return false
	}
	k := strings.ToLower(key)
	if allowed[k] {
		return true // an allowed key in another case
	}
	if sensitiveExact[k] {
		return true
	}
	for _, s := range sensitive {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// urlPassword matches the password in scheme://user:password@host.
var urlPassword = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]*:)[^\s@/]*(@)`)

func scrub(s string) string {
	return urlPassword.ReplaceAllString(s, "${1}"+redacted+"${2}")
}

func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 {
		switch a.Key {
		case slog.TimeKey:
			a.Key = "ts"
			return a
		case slog.LevelKey, slog.MessageKey:
			return a
		}
	}
	if isSensitive(a.Key) {
		return slog.String(a.Key, redacted)
	}
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(scrub(a.Value.String()))
	case slog.KindAny:
		// Errors and any other value (a struct, a map, a panic value) are
		// logged as scrubbed text.
		a.Value = slog.StringValue(scrub(fmt.Sprint(a.Value.Any())))
	default:
	}
	return a
}

// New returns a JSON logger writing to w.
func New(w io.Writer, env, version string) *slog.Logger {
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: replaceAttr})
	return slog.New(&contextHandler{Handler: base}).With("app_version", version, "env", env)
}

// contextHandler appends the context fields to each record.
type contextHandler struct{ slog.Handler }

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	r.Message = scrub(r.Message)
	for _, f := range []struct {
		key  ctxKey
		name string
	}{{keyRequestID, "request_id"}, {keyRestaurantID, "restaurant_id"}, {keyUserID, "user_id"}} {
		if v, ok := ctx.Value(f.key).(string); ok && v != "" {
			r.AddAttrs(slog.String(f.name, v))
		}
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}
