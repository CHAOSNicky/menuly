package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func newLogger(buf *bytes.Buffer) *slog.Logger { return New(buf, "test", "v1") }

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &m); err != nil {
		t.Fatalf("not one JSON object: %q: %v", buf.String(), err)
	}
	return m
}

func TestLogLineFields(t *testing.T) {
	var buf bytes.Buffer
	rid := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	ctx := WithRequestID(context.Background(), "req-1")
	ctx = WithRestaurantID(ctx, rid)
	newLogger(&buf).InfoContext(ctx, "hello")
	m := decode(t, &buf)
	for _, k := range []string{"ts", "level", "msg", "app_version", "env", "request_id", "restaurant_id"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q in %v", k, m)
		}
	}
	if _, ok := m["time"]; ok {
		t.Error("key time must be renamed to ts")
	}
	if m["request_id"] != "req-1" || m["restaurant_id"] != rid.String() || m["app_version"] != "v1" || m["env"] != "test" {
		t.Errorf("unexpected values: %v", m)
	}
	if _, ok := m["user_id"]; ok {
		t.Error("user_id must be absent when unset")
	}
	if RequestID(ctx) != "req-1" {
		t.Error("RequestID accessor")
	}
}

func TestUserIDField(t *testing.T) {
	var buf bytes.Buffer
	uid := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	newLogger(&buf).InfoContext(WithUserID(context.Background(), uid), "x")
	if decode(t, &buf)["user_id"] != uid.String() {
		t.Error("user_id missing")
	}
}

func TestRedactsSensitiveKeys(t *testing.T) {
	keys := []string{"password", "token", "session", "cookie", "authorization", "secret", "link", "body", "user_agent", "email", "Password", "reset_link", "invite_link", "session_token"}
	for _, k := range keys {
		var buf bytes.Buffer
		newLogger(&buf).Info("x", k, "sensitive-value")
		if strings.Contains(buf.String(), "sensitive-value") {
			t.Errorf("key %q leaked: %s", k, buf.String())
		}
		if decode(t, &buf)[k] != "[redacted]" {
			t.Errorf("key %q not replaced", k)
		}
	}
}

func TestRedactsNestedAndDSN(t *testing.T) {
	var buf bytes.Buffer
	l := newLogger(&buf)
	l.Info("x", slog.Group("req", "Authorization", "Bearer x", "path", "/ok"))
	if strings.Contains(buf.String(), "Bearer x") {
		t.Fatalf("nested key leaked: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "/ok") {
		t.Fatalf("non-sensitive nested value lost: %s", buf.String())
	}

	buf.Reset()
	l.Error("x", "error", errors.New("connect postgres://menuly:CHANGE_ME@host/db: refused"))
	if strings.Contains(buf.String(), "CHANGE_ME") {
		t.Fatalf("DSN password leaked: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "[redacted]") || !strings.Contains(buf.String(), "host/db") {
		t.Fatalf("expected redaction marker and the rest kept: %s", buf.String())
	}

	buf.Reset()
	l.Info("x", "url", "postgres://menuly:CHANGE_ME@host/db")
	if strings.Contains(buf.String(), "CHANGE_ME") {
		t.Fatalf("string value leaked: %s", buf.String())
	}
}

func TestRedactsMessageAnyValuesAndMoreKeys(t *testing.T) {
	var buf bytes.Buffer
	l := newLogger(&buf)
	l.Info("failed for postgres://u:" + "CHANGE_ME" + "@h/db")
	if strings.Contains(buf.String(), "CHANGE_ME") {
		t.Fatalf("message leaked: %s", buf.String())
	}

	buf.Reset()
	type wrapper struct{ DSN string }
	l.Info("x", "panic", wrapper{DSN: "postgres://u:" + "CHANGE_ME" + "@h/db"})
	if strings.Contains(buf.String(), "CHANGE_ME") {
		t.Fatalf("struct value leaked: %s", buf.String())
	}

	for _, k := range []string{"otp", "totp_code", "csrf", "dsn", "uri", "query", "phone", "address", "ip", "jwt", "bearer"} {
		buf.Reset()
		l.Info("x", k, "sensitive-value")
		if strings.Contains(buf.String(), "sensitive-value") {
			t.Errorf("key %q leaked: %s", k, buf.String())
		}
	}
}

func TestRedactionAllowsHashedEmailAndClientIP(t *testing.T) {
	for _, k := range []string{"email_hash", "client_ip"} {
		var buf bytes.Buffer
		newLogger(&buf).Info("x", k, "kept-value")
		if got := decode(t, &buf)[k]; got != "kept-value" {
			t.Errorf("key %q = %v, want kept-value", k, got)
		}
	}
	// Only the exact spelling is allowed: a key that differs in case is redacted.
	for _, k := range []string{"Email_Hash", "CLIENT_IP", "Client_Ip"} {
		var buf bytes.Buffer
		newLogger(&buf).Info("x", k, "sensitive-value")
		if strings.Contains(buf.String(), "sensitive-value") || decode(t, &buf)[k] != "[redacted]" {
			t.Errorf("key %q not redacted: %s", k, buf.String())
		}
	}
	for _, k := range []string{"email", "owner_email", "ip"} {
		var buf bytes.Buffer
		newLogger(&buf).Info("x", k, "sensitive-value")
		if strings.Contains(buf.String(), "sensitive-value") || decode(t, &buf)[k] != "[redacted]" {
			t.Errorf("key %q not redacted: %s", k, buf.String())
		}
	}
}
