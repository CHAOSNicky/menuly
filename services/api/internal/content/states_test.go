package content

import "testing"

func TestCanTransition(t *testing.T) {
	states := []string{StateDraft, StateInternalReview, StateAwaitingApproval, StateChangesRequested, StateApproved, StateSuperseded, StateDiscarded}
	if StateDraft != "draft" || StateInternalReview != "internal_review" || StateAwaitingApproval != "awaiting_approval" ||
		StateChangesRequested != "changes_requested" || StateApproved != "approved" || StateSuperseded != "superseded" || StateDiscarded != "discarded" {
		t.Fatal("a state constant does not match the database value")
	}
	// The plan's list, and nothing else.
	allowed := map[[2]string]bool{
		{StateDraft, StateInternalReview}:              true,
		{StateDraft, StateAwaitingApproval}:            true,
		{StateDraft, StateApproved}:                    true,
		{StateInternalReview, StateDraft}:              true,
		{StateInternalReview, StateAwaitingApproval}:   true,
		{StateAwaitingApproval, StateApproved}:         true,
		{StateAwaitingApproval, StateChangesRequested}: true,
		{StateApproved, StateSuperseded}:               true,
		{StateDraft, StateDiscarded}:                   true,
		{StateInternalReview, StateDiscarded}:          true,
		{StateAwaitingApproval, StateDiscarded}:        true,
		{StateChangesRequested, StateDiscarded}:        true,
	}
	for _, from := range states {
		for _, to := range states {
			t.Run(from+" to "+to, func(t *testing.T) {
				if got, want := CanTransition(from, to), allowed[[2]string{from, to}]; got != want {
					t.Errorf("CanTransition(%s, %s) = %v, want %v", from, to, got, want)
				}
			})
		}
	}
	t.Run("unknown states", func(t *testing.T) {
		for _, p := range [][2]string{{"", StateDraft}, {StateDraft, ""}, {"open", "closed"}, {"Draft", StateApproved}} {
			if CanTransition(p[0], p[1]) {
				t.Errorf("CanTransition(%q, %q) = true", p[0], p[1])
			}
		}
	})
	t.Run("terminal states have no way out", func(t *testing.T) {
		for _, from := range []string{StateSuperseded, StateDiscarded} {
			for _, to := range states {
				if CanTransition(from, to) {
					t.Errorf("%s to %s allowed", from, to)
				}
			}
		}
	})
}
