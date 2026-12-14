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
	LogEvent(context.Background(), logger, "job.failed", slog.String("kind", "k"), slog.Int("attempt", 1))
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
