package teamchange

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange/store"
)

// Field limits, in characters.
const (
	MaxAskedByLength = 100
	MaxNoteLength    = 2000
)

// futureSkew allows for a browser clock that runs a little ahead.
const futureSkew = time.Minute

var askedVia = []string{"phone", "whatsapp", "email", "in_person"}

// Requests records the restaurant's requests for changes.
type Requests struct {
	Pool *pgxpool.Pool    // app_tenant
	Now  func() time.Time // nil: time.Now
}

func (s *Requests) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Request is one recorded request.
type Request struct {
	ID         uuid.UUID
	AskedBy    string
	AskedVia   string
	AskedAt    time.Time
	Note       string
	RecordedAt time.Time
}

// RequestInput is what the team member writes down.
type RequestInput struct {
	AskedBy  string
	AskedVia string
	AskedAt  time.Time
	Note     string // required until a screenshot can be attached (Photos)
}

func (in RequestInput) validate(now time.Time) (RequestInput, error) {
	in.AskedBy, in.Note = strings.TrimSpace(in.AskedBy), strings.TrimSpace(in.Note)
	fields := map[string]string{}
	text := func(field, value string, max int) {
		switch {
		case value == "":
			fields[field] = "required"
		case !plaintext.Valid(value, max):
			fields[field] = "invalid"
		}
	}
	text("asked_by", in.AskedBy, MaxAskedByLength)
	text("note", in.Note, MaxNoteLength)
	if !slices.Contains(askedVia, in.AskedVia) {
		fields["asked_via"] = "invalid"
	}
	if in.AskedAt.After(now.Add(futureSkew)) {
		fields["asked_at"] = "in_future"
	}
	if len(fields) > 0 {
		return in, apperr.Invalid("validation", fields)
	}
	return in, nil
}

// Record stores a request of the restaurant, recorded by actor, and its event.
func (s *Requests) Record(ctx context.Context, rid, actor uuid.UUID, in RequestInput) (Request, error) {
	now := s.now().Truncate(time.Microsecond)
	in, err := in.validate(now)
	if err != nil {
		return Request{}, err
	}
	out := Request{ID: ids.New(), AskedBy: in.AskedBy, AskedVia: in.AskedVia, AskedAt: in.AskedAt, Note: in.Note, RecordedAt: now}
	err = db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		if err := store.New(tx).InsertChangeRequest(ctx, store.InsertChangeRequestParams{
			ID: out.ID, RestaurantID: rid, AskedBy: in.AskedBy, AskedVia: in.AskedVia, AskedAt: ts(in.AskedAt),
			Note: in.Note, RecordedBy: actor, RecordedAt: ts(now),
		}); err != nil {
			return fmt.Errorf("record change request: %w", err)
		}
		_, err := audit.Record(ctx, tx, audit.Event{
			Name: "change_request.recorded", RestaurantID: rid, TargetType: "change_request", TargetID: out.ID,
			Payload: map[string]any{"asked_via": in.AskedVia, "has_screenshot": false},
		})
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// Current lists the actor's own requests that still allow changes, newest first.
func (s *Requests) Current(ctx context.Context, rid, actor uuid.UUID) ([]Request, error) {
	var out []Request
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		rows, err := store.New(tx).RecentChangeRequests(ctx, store.RecentChangeRequestsParams{
			RestaurantID: rid, RecordedBy: actor, Since: ts(s.now().Add(-RequestLifetime)),
		})
		if err != nil {
			return fmt.Errorf("list change requests: %w", err)
		}
		for _, r := range rows {
			out = append(out, Request{ID: r.ID, AskedBy: r.AskedBy, AskedVia: r.AskedVia, AskedAt: r.AskedAt.Time,
				Note: r.Note, RecordedAt: r.RecordedAt.Time})
		}
		return nil
	})
	return out, err
}
