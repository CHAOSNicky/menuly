// Package ordering holds a restaurant's tables, their visits and the phones at
// them, the orders and the waiter calls (D-121 to D-126, D-170, D-171; doc 04
// §5.11 to §5.13).
package ordering

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/qr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// Service is the ordering module. The API's methods run as app_tenant in the
// restaurant's scope; a diner's run as app_diner.
type Service struct {
	Pool       *pgxpool.Pool // app_tenant
	Keys       identity.Keys
	Domain     string           // MENULY_DOMAIN
	OriginPort string           // MENULY_ORIGIN_PORT (local only)
	Now        func() time.Time // nil: the wall clock
	Logger     *slog.Logger
	Notifier   teamchange.Notifier // the Owner's email of the team's changes
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// MenuOrigin is https://<slug>.<domain>, the restaurant's host.
func (s *Service) MenuOrigin(slug string) string {
	host := slug + "." + s.Domain
	if s.OriginPort != "" {
		host += ":" + s.OriginPort
	}
	return "https://" + host
}

// tableLink is what a table's QR code holds: the main site, which redirects to
// the restaurant's address of the day.
func (s *Service) tableLink(code string) string {
	return qr.URL(httpx.Origin(httpx.GroupApex, s.Domain, s.OriginPort), code)
}

// inRestaurant runs fn as app_tenant in the scope of a restaurant.
func (s *Service) inRestaurant(ctx context.Context, scope db.Scope, fn func(pgx.Tx, *store.Queries) error) error {
	return db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// teamPass locks the restaurant row and answers whether a may change its
// tables or ordering settings now. The team needs the restaurant's recorded
// request after onboarding (D-144); before it, and for the restaurant itself,
// nothing else applies.
func teamPass(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, now time.Time) (teamchange.Pass, error) {
	if a.Internal {
		ended, err := teamchange.Ended(ctx, tx, rid)
		if err != nil {
			return teamchange.Pass{}, err
		}
		if ended {
			return teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, now)
		}
	}
	if _, err := store.New(tx).LockRestaurant(ctx, rid); err != nil {
		return teamchange.Pass{}, fmt.Errorf("lock restaurant: %w", err)
	}
	return teamchange.Pass{}, nil
}

// record writes an event of the restaurant and returns its ID.
func record(ctx context.Context, tx pgx.Tx, rid uuid.UUID, name, targetType string, target uuid.UUID, payload any) (uuid.UUID, error) {
	return audit.Record(ctx, tx, audit.Event{Name: name, RestaurantID: rid, TargetType: targetType, TargetID: target, Payload: payload})
}

// tell lists a change of the team for the Owner (D-144). It does nothing for
// the restaurant's own change and during onboarding.
func tell(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass,
	event uuid.UUID, detail teamchange.Detail, now time.Time) error {
	return pass.Tell(ctx, tx, rid, a, teamchange.Change{
		Kind: teamchange.KindSettings, SubjectType: "restaurant", SubjectID: rid, EventID: event, Detail: detail,
	}, now)
}
