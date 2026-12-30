// Package teamchange holds the rule "may the Menuly team save now?" (D-143,
// D-144), the restaurant's recorded requests and the list of the team's changes
// that the Owner is told about.
package teamchange

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange/store"
)

// RequestLifetime is how long a recorded request allows its recorder's changes.
const RequestLifetime = 24 * time.Hour

// RequestHeader names, on an admin route that changes the menu, the change
// request the change is made on.
const RequestHeader = "X-Menuly-Change-Request"

// statusOnboarding is the restaurant status before its menu first goes out.
const statusOnboarding = "onboarding"

// Kind says what a change of the team changed.
type Kind string

// The kinds of team_changes.
const (
	KindText         Kind = "text"
	KindPrice        Kind = "price"
	KindAvailability Kind = "availability"
	KindStructure    Kind = "structure"
	KindVisibility   Kind = "visibility"
	KindSettings     Kind = "settings"
	KindTranslation  Kind = "translation"
	KindLanguages    Kind = "languages"
	KindDietary      Kind = "dietary"
	KindPhoto        Kind = "photo"
	KindBranding     Kind = "branding"
	KindRestored     Kind = "restored" // back to an earlier version of the live menu (D-197)
	KindContacts     Kind = "contacts" // the address, phone numbers, email and maps link
)

// Actor is who makes a change of the menu.
type Actor struct {
	UserID uuid.UUID
	// Internal is a member of the Menuly team.
	Internal bool
	// HoldsDraft: an internal user with restaurants.draft.edit, who prepares
	// menus; a price-only member does not.
	HoldsDraft bool
	// Request is the change request the team member named.
	Request *uuid.UUID
	// Notify emails the Owner about what Tell records; nil: no email.
	Notify Notifier
}

// Notifier asks for the email that tells the Owner of the team's changes, in
// the transaction of the change made at.
type Notifier interface {
	TeamChanged(ctx context.Context, tx pgx.Tx, rid uuid.UUID, at time.Time) error
}

// Op describes the change for the gate.
type Op struct {
	// Hide: hiding a category or a dish, or setting the restaurant's
	// unavailable default to hide. It needs no request (D-144).
	Hide bool
	// UpdatesRestaurant: the change writes the restaurant row, so it is locked
	// for update at once.
	UpdatesRestaurant bool
}

// Pass is what the gate found. It is zero for a restaurant actor.
type Pass struct {
	Ended   bool       // onboarding has ended
	Request *uuid.UUID // the request the change is made on
	asked   *bool      // the email was asked for in this transaction; nil: ask each time
	quiet   bool       // Tell records nothing
}

// Quiet is p for the writes of one larger change that is told as a whole: the
// gate's answer stands, and Tell records nothing.
func (p Pass) Quiet() Pass {
	p.quiet = true
	return p
}

var (
	errApprovalOpen = apperr.New(apperr.Conflict, "onboarding_approval_open",
		"The menu is waiting for the restaurant's approval. Cancel the approval first.")
	errNotEditor = apperr.New(apperr.Forbidden, "forbidden_capability",
		"Only the people who prepare the menu change it before the restaurant has approved it.")
	errRequestRequired = apperr.New(apperr.Conflict, "change_request_required",
		"Record the restaurant's request first.")
	// ErrRequestInvalid is a named request that cannot be used.
	ErrRequestInvalid = apperr.New(apperr.Conflict, "change_request_invalid",
		"That request cannot be used. Record the restaurant's request again.")
)

// Gate answers whether the actor may change the menu of rid now. It runs in the
// transaction of the change, before any other lock: it takes the restaurant row,
// so the answer holds until the transaction ends.
func Gate(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a Actor, op Op, now time.Time) (Pass, error) {
	q := store.New(tx)
	var status string
	var approved pgtype.Timestamptz
	if op.UpdatesRestaurant {
		row, err := q.OnboardingStateForUpdate(ctx, rid)
		if err != nil {
			return Pass{}, fmt.Errorf("lock restaurant: %w", err)
		}
		status, approved = row.Status, row.OnboardingApprovedAt
	} else {
		row, err := q.OnboardingStateShared(ctx, rid)
		if err != nil {
			return Pass{}, fmt.Errorf("lock restaurant: %w", err)
		}
		status, approved = row.Status, row.OnboardingApprovedAt
	}
	if !a.Internal {
		return Pass{}, nil
	}
	pass := Pass{Ended: ended(status, approved), asked: new(bool)}
	if op.Hide {
		return pass, nil
	}
	if !pass.Ended {
		open, err := q.OnboardingApprovalOpen(ctx, rid)
		if err != nil {
			return Pass{}, fmt.Errorf("check onboarding approval: %w", err)
		}
		if open {
			return Pass{}, errApprovalOpen
		}
		if !a.HoldsDraft {
			return Pass{}, errNotEditor
		}
		return pass, nil
	}
	if a.Request == nil {
		return Pass{}, errRequestRequired
	}
	ok, err := q.OwnChangeRequest(ctx, store.OwnChangeRequestParams{
		RestaurantID: rid, ID: *a.Request, RecordedBy: a.UserID, Since: ts(now.Add(-RequestLifetime)),
	})
	if err != nil {
		return Pass{}, fmt.Errorf("check change request: %w", err)
	}
	if !ok {
		return Pass{}, ErrRequestInvalid
	}
	pass.Request = a.Request
	return pass, nil
}

// Hold locks the restaurant row, as Gate does for a change that does not write
// it, for a change that needs no gate: the restaurant comes first in the lock
// order, and the publish lock last.
func Hold(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	if _, err := store.New(tx).OnboardingStateShared(ctx, rid); err != nil {
		return fmt.Errorf("lock restaurant: %w", err)
	}
	return nil
}

// Where the restaurant's onboarding stands, as the menu read gives it.
const (
	OnboardingOpen    = "open"    // the team prepares the menu
	OnboardingWaiting = "waiting" // the menu waits for the restaurant's approval
	OnboardingEnded   = "ended"
)

// State is where the onboarding of rid stands.
func State(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (string, error) {
	row, err := store.New(tx).OnboardingStanding(ctx, rid)
	if err != nil {
		return "", fmt.Errorf("load onboarding state: %w", err)
	}
	switch {
	case ended(row.Status, row.OnboardingApprovedAt):
		return OnboardingEnded, nil
	case row.Waiting:
		return OnboardingWaiting, nil
	}
	return OnboardingOpen, nil
}

// Ended reports whether onboarding has ended for rid: the menu was approved, or
// the restaurant is past that status (doc 06 §1.1). Both ways to the first
// publication set onboarding_approved_at: the approval of the whole menu and
// the restaurant's own Publish.
func Ended(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (bool, error) {
	row, err := store.New(tx).OnboardingState(ctx, rid)
	if err != nil {
		return false, fmt.Errorf("load restaurant: %w", err)
	}
	return ended(row.Status, row.OnboardingApprovedAt), nil
}

func ended(status string, approved pgtype.Timestamptz) bool {
	return approved.Valid || status != statusOnboarding
}

// Change is one change of the team, as the Owner's notices tell it.
type Change struct {
	Kind        Kind
	SubjectType string
	SubjectID   uuid.UUID
	EventID     uuid.UUID // the audit event of the change
	Detail      Detail
}

// Detail says what changed. It holds no menu text.
type Detail struct {
	Fields []string `json:"fields,omitempty"`
	From   string   `json:"from,omitempty"`
	To     string   `json:"to,omitempty"`
}

// Tell records the change for the Owner, in the transaction of the change.
// Nothing is recorded for a restaurant actor, or before onboarding ended; a
// diet confirmation the team recorded is told always (D-117).
func (p Pass) Tell(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a Actor, c Change, now time.Time) error {
	if p.quiet || !a.Internal || (!p.Ended && c.Kind != KindDietary) {
		return nil
	}
	detail, err := json.Marshal(c.Detail)
	if err != nil {
		return fmt.Errorf("encode change detail: %w", err)
	}
	var request uuid.NullUUID
	if p.Request != nil {
		request = uuid.NullUUID{UUID: *p.Request, Valid: true}
	}
	if err := store.New(tx).InsertTeamChange(ctx, store.InsertTeamChangeParams{
		ID: ids.New(), RestaurantID: rid, ChangeRequestID: request, EventID: c.EventID, Kind: string(c.Kind),
		SubjectType: c.SubjectType, SubjectID: c.SubjectID, Detail: detail, MadeBy: a.UserID, MadeAt: ts(now),
	}); err != nil {
		return fmt.Errorf("record team change: %w", err)
	}
	if a.Notify == nil || (p.asked != nil && *p.asked) {
		return nil
	}
	if err := a.Notify.TeamChanged(ctx, tx, rid, now); err != nil {
		return fmt.Errorf("ask for the Owner's email: %w", err)
	}
	if p.asked != nil {
		*p.asked = true // one email job, however many changes the transaction tells
	}
	return nil
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
