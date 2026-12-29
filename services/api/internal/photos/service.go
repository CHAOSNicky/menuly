// Package photos holds the Photos page's Save and the private picture links of
// dish photos (D-99, D-183, D-184). The photos themselves are governed content
// (internal/content); the photo in a dish's one Save is saved by
// internal/catalog with the same functions.
package photos

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/photos/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// pictureTTL is how long the link to a picture works (D-184).
const pictureTTL = 15 * time.Minute

var errNoPhoto = apperr.New(apperr.NotFound, "not_found", "No such photo.")

// Service saves the photos of many dishes and signs the links to them.
type Service struct {
	Pool     *pgxpool.Pool       // app_tenant
	Storage  media.Storage       // nil: object storage is not configured
	Now      func() time.Time    // nil: time.Now
	Notifier teamchange.Notifier // the Owner's email of the team's changes; nil: none
	Live     livemenu.Hook       // takes the approved photos into the live menu; required
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Save saves the photos of changes as a, all or none, in one transaction: the
// team's rule first (its lock on the restaurant comes before every other), then
// the requests of the dishes, then content.SetPhotos, whose errors it returns.
func (s *Service) Save(ctx context.Context, rid uuid.UUID, a teamchange.Actor, terms content.PhotoTerms,
	changes []content.PhotoChange) error {
	a.Notify = s.Notifier
	items := make([]uuid.UUID, len(changes))
	for i, c := range changes {
		items[i] = c.Item
	}
	now := s.now()
	return db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: a.UserID}, func(tx pgx.Tx) error {
		p, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{}, now)
		if err != nil {
			return err
		}
		locked, err := content.LockRequestsOfItems(ctx, tx, rid, items)
		if err != nil {
			return err
		}
		if err := content.SetPhotos(ctx, tx, p, rid, a, locked, terms, changes, now); err != nil {
			return err
		}
		return s.Live.Changed(ctx, tx, rid, livemenu.Change{Kind: livemenu.KindSave, Actor: a, Request: p.Request}, now)
	})
}

// Picture returns a link that reads the small picture of a photo version of the
// restaurant for pictureTTL: the narrowest of at least width, else the widest.
// The handler's route has checked who may look.
func (s *Service) Picture(ctx context.Context, rid, user, version uuid.UUID, width int) (string, error) {
	var key string
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		asset, err := store.New(tx).PhotoAsset(ctx, store.PhotoAssetParams{RestaurantID: rid, ID: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoPhoto
		}
		if err != nil {
			return fmt.Errorf("read photo %s: %w", version, err)
		}
		key, err = media.RenditionKey(ctx, tx, rid, asset, width)
		if errors.Is(err, media.ErrNoObject) {
			return errNoPhoto
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if s.Storage == nil {
		return "", errors.New("object storage is not configured (MENULY_S3_BUCKET)")
	}
	return s.Storage.PresignView(ctx, key, pictureTTL)
}
