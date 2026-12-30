package branding

// The branding of an earlier version of the live menu, put back (D-197).

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Restore makes the branding of rid read as its version id again: what differs
// is stored as a new approved version, by a on the request of pass. With no id
// the version had no branding, which reads as the plain design; approved
// branding cannot be taken off a restaurant, so that design is stored, under the
// name of now. It returns the version it stored, nil when none, and the versions
// that one replaced. The caller holds the restaurant row.
func Restore(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, id uuid.NullUUID,
	now time.Time,
) (*Revision, []uuid.UUID, error) {
	current, err := Approved(ctx, tx, rid)
	if err != nil || (current == nil && !id.Valid) {
		return nil, nil, err
	}
	var target Content
	if id.Valid {
		held, err := ByID(ctx, tx, rid, id.UUID)
		if err != nil {
			return nil, nil, err
		}
		target = held.Content
	} else {
		target = Plain(current.DisplayName)
	}
	if current != nil && current.SHA256 == target.Hash() {
		return nil, nil, nil
	}
	shown, err := Shown(ctx, tx, rid)
	if err != nil {
		return nil, nil, err
	}
	saved, ended, _, err := write(ctx, tx, rid, a, pass, shown, target, StateApproved, now)
	if err != nil {
		return nil, nil, err
	}
	return &saved, ended, nil
}

// Plain is the design a version without branding comes back with, under name.
func Plain(name string) Content {
	return Content{DisplayName: name, Template: TemplateEmber, Effects: true}
}
