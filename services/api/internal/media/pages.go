package media

// The pictures of checked uploads, for the modules that read them. Every
// function works in the caller's transaction and names the restaurant.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/media/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

var (
	errNotReady = apperr.New(apperr.Conflict, "upload_not_ready", "A file is still being checked.")
	errRejected = apperr.New(apperr.Validation, "upload_rejected", "A file was refused. Upload another one.")
)

// Page is one clean page picture of an upload.
type Page struct {
	No            int
	Key           string
	Width, Height int
}

// CheckedPages returns the pages of checked uploads of the purpose, by upload.
// The first of assets that is unknown gives not found; one before or after a
// failed check gives upload_not_ready or upload_rejected.
func CheckedPages(ctx context.Context, tx pgx.Tx, rid uuid.UUID, assets []uuid.UUID, purpose string) (map[uuid.UUID][]Page, error) {
	rows, err := store.New(tx).AssetStates(ctx, store.AssetStatesParams{RestaurantID: rid, Ids: assets, Purpose: purpose})
	if err != nil {
		return nil, fmt.Errorf("read the uploads: %w", err)
	}
	states := map[uuid.UUID]string{}
	for _, r := range rows {
		states[r.ID] = r.ValidationState
	}
	for _, a := range assets {
		switch states[a] {
		case "":
			return nil, errUploadNotFound
		case "pending":
			return nil, errNotReady
		case "rejected":
			return nil, errRejected
		}
	}
	return Pages(ctx, tx, rid, assets)
}

// Pages returns the page pictures of uploads, by upload and in page order.
func Pages(ctx context.Context, tx pgx.Tx, rid uuid.UUID, assets []uuid.UUID) (map[uuid.UUID][]Page, error) {
	rows, err := store.New(tx).PagesOfAssets(ctx, store.PagesOfAssetsParams{RestaurantID: rid, Ids: assets})
	if err != nil {
		return nil, fmt.Errorf("read the pages: %w", err)
	}
	out := map[uuid.UUID][]Page{}
	for _, p := range rows {
		out[p.AssetID] = append(out[p.AssetID], Page{No: int(p.PageNo), Key: p.StorageKey, Width: int(p.Width), Height: int(p.Height)})
	}
	return out, nil
}

// CheckedAssets returns the SHA-256 of each of the assets that is a checked,
// valid upload of the purpose; the others are missing from the map.
func CheckedAssets(ctx context.Context, tx pgx.Tx, rid uuid.UUID, assets []uuid.UUID, purpose string) (map[uuid.UUID][32]byte, error) {
	rows, err := store.New(tx).ValidAssets(ctx, store.ValidAssetsParams{RestaurantID: rid, Ids: assets, Purpose: purpose})
	if err != nil {
		return nil, fmt.Errorf("read the uploads: %w", err)
	}
	out := make(map[uuid.UUID][32]byte, len(rows))
	for _, r := range rows {
		out[r.ID] = [32]byte(r.Sha256) // the check always records it
	}
	return out, nil
}

// RenditionKey returns the key of the WebP picture of a dish photo that is at
// least width wide, else of the widest. It gives ErrNoObject when the upload
// has no small pictures.
func RenditionKey(ctx context.Context, tx pgx.Tx, rid, asset uuid.UUID, width int) (string, error) {
	key, err := store.New(tx).WebPRendition(ctx, store.WebPRenditionParams{
		RestaurantID: rid, AssetID: asset,
		Width: int32(min(width, maxSide)), //nolint:gosec // G115: at most maxSide, which is wider than any rendition.
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoObject
	}
	if err != nil {
		return "", fmt.Errorf("read the small picture: %w", err)
	}
	return key, nil
}
