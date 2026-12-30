// Package livemenu is what the packages that write a menu call after a change,
// so that a live menu follows (doc 03 §7). It imports none of them.
package livemenu

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// The kinds of Change.
const (
	KindFirst   = "first"   // the first publication
	KindSave    = "save"    // a Save of governed content
	KindRestore = "restore" // going back to an earlier version
	KindFast    = "fast"    // price, sold out, hidden, tax or address: no content (D-63)
)

// Change is one change of a menu.
type Change struct {
	Kind         string // one of the Kind constants
	Actor        teamchange.Actor
	Request      *uuid.UUID // the restaurant's recorded request it was made on
	RestoredFrom int32      // the version a restore goes back to
	EventID      uuid.UUID  // the audit event of the change
}

// Hook takes a change into the live menu.
type Hook interface {
	// Changed runs in the transaction of the change and is its last call: it
	// takes the restaurant's publish lock, which comes after every other lock.
	Changed(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c Change, now time.Time) error
}
