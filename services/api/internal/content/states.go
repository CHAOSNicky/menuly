package content

// Revision states (doc 04 §5.1). The values are those of the database check on
// menu_item_revisions.state.
const (
	StateDraft            = "draft"
	StateInternalReview   = "internal_review"
	StateAwaitingApproval = "awaiting_approval"
	StateChangesRequested = "changes_requested"
	StateApproved         = "approved"
	StateSuperseded       = "superseded"
	StateDiscarded        = "discarded"
)

// transitions are the allowed moves of a revision, and nothing else: submit,
// internal review and its return, Save Changes & Approve (draft to approved),
// the decisions of an approver, the approval of a newer revision (superseded)
// and withdrawal (discarded). Superseded and discarded are final.
var transitions = map[string][]string{
	StateDraft:            {StateInternalReview, StateAwaitingApproval, StateApproved, StateDiscarded},
	StateInternalReview:   {StateDraft, StateAwaitingApproval, StateDiscarded},
	StateAwaitingApproval: {StateApproved, StateChangesRequested, StateDiscarded},
	StateChangesRequested: {StateDiscarded},
	StateApproved:         {StateSuperseded},
}

// CanTransition reports whether a revision may move from state from to state
// to. Who may make the move, and when, is the workflow's rule, not this one's.
func CanTransition(from, to string) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}
