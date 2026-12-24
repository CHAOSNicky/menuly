package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// One half of the worker ending early (River failing at start) must stop the
// other (the health server), so the process exits and systemd restarts it.
func TestRunTogetherStopsTheOtherWhenOneEnds(t *testing.T) {
	startErr := errors.New("river start failed")
	done := make(chan error, 1)
	go func() {
		done <- runTogether(context.Background(),
			func(ctx context.Context) error { <-ctx.Done(); return nil },
			func(context.Context) error { return startErr },
		)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, startErr) {
			t.Fatalf("runTogether returned %v, want %v", err, startErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runTogether did not return after one function ended")
	}
}

func TestRunTogetherEndsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	wait := func(ctx context.Context) error { <-ctx.Done(); return nil }
	done := make(chan error, 1)
	go func() { done <- runTogether(ctx, wait, wait) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runTogether returned %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runTogether did not return after cancel")
	}
}

// The worker picks its mail transport from the configuration; smtp needs
// SMTP_HOST and ses a region. No mail is sent.
func TestMailSender(t *testing.T) {
	from := "Menuly <noreply@menuly.localhost>"
	if _, err := mailSender(t.Context(), config.Config{MailTransport: config.MailSMTP, MailFrom: from}); err == nil {
		t.Error("smtp without SMTP_HOST was accepted")
	}
	if s, err := mailSender(t.Context(), config.Config{MailTransport: config.MailSMTP, MailFrom: from, SMTPAddr: "127.0.0.1:1025"}); err != nil {
		t.Errorf("smtp: %v", err)
	} else if _, ok := s.(*notify.SMTP); !ok {
		t.Errorf("smtp sender is %T", s)
	}
	if _, err := mailSender(t.Context(), config.Config{MailTransport: config.MailSES, MailFrom: from}); err == nil {
		t.Error("ses without a region was accepted")
	}
	if s, err := mailSender(t.Context(), config.Config{MailTransport: config.MailSES, MailFrom: from, AWSRegion: "ap-south-1"}); err != nil {
		t.Errorf("ses: %v", err)
	} else if _, ok := s.(*notify.SES); !ok {
		t.Errorf("ses sender is %T", s)
	}
}

// Without the bucket every upload's check would fail, so the worker does not
// start in production, as serve does not.
func TestWorkerNeedsTheBucketInProduction(t *testing.T) {
	err := worker(t.Context(), config.Config{Env: config.EnvProduction, DatabaseURL: "postgres://app_platform@127.0.0.1:1/menuly",
		MailTransport: config.MailSES, MailFrom: "Menuly <noreply@menuly.localhost>", AWSRegion: "ap-south-1"},
		logging.New(io.Discard, "production", "v1"))
	if err == nil || !strings.Contains(err.Error(), "MENULY_S3_BUCKET") {
		t.Fatalf("worker answered %v, want the missing bucket", err)
	}
}
