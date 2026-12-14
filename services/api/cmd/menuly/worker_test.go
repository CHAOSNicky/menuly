package main

import (
	"context"
	"errors"
	"testing"
	"time"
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
