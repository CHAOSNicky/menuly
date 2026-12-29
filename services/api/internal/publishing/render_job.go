package publishing

import (
	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

// RenderKind is the job kind that makes the public menu of a restaurant.
const RenderKind = "publishing.render"

const renderAttempts = 6

// RenderArgs asks for the public menu of a restaurant. Trigger is that of
// public_snapshots, and EventID the audit event of the change that asked.
type RenderArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	Trigger      string    `json:"trigger"`
	EventID      uuid.UUID `json:"event_id"`
}

// Kind is the River job kind.
func (RenderArgs) Kind() string { return RenderKind }

// InsertOpts gives the job its attempts. It is not unique: a change that
// commits while a job runs gets a job of its own and is never lost.
func (RenderArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: renderAttempts}
}
