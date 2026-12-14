package audit

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestLogEventWritesClassBEvent(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	LogEvent(context.Background(), logger, "job.failed",
		slog.String("kind", "k"), slog.Int("attempt", 1), slog.String("error_code", "unknown"))
	out := buf.String()
	if !strings.Contains(out, `"event":"job.failed"`) || !strings.Contains(out, `"kind":"k"`) {
		t.Fatalf("unexpected log line: %s", out)
	}
}

func TestLogEventPanicsOnBadNamesInTests(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	for _, name := range []string{"job.unregistered", "release.deployed"} { // unknown; class A
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("LogEvent(%q) must panic under test", name)
				}
			}()
			LogEvent(context.Background(), logger, name)
		}()
	}
}

// A class B payload is checked against its schema under test, as a class A
// payload is in Record: a missing or undeclared field fails the test.
func TestLogEventPanicsOnPayloadOutsideSchemaInTests(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	for name, attrs := range map[string][]slog.Attr{
		"missing error_code": {slog.String("kind", "k"), slog.Int("attempt", 1)},
		"undeclared field":   {slog.String("kind", "k"), slog.Int("attempt", 1), slog.String("error_code", "x"), slog.String("email", "a@b")},
		"wrong type":         {slog.String("kind", "k"), slog.String("attempt", "one"), slog.String("error_code", "x")},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: LogEvent must panic under test", name)
				}
			}()
			LogEvent(context.Background(), logger, "job.failed", attrs...)
		}()
	}
}
