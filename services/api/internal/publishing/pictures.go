package publishing

// The public copies of pictures (doc 03 §8): the small pictures of the photos,
// logo and cover a version holds, under media/published/ in the bucket and in
// the folder of the disk that Caddy serves at /media/. A file is named by what
// it is, so it never changes, and no name can be guessed or says which
// restaurants share a picture. A copy is made before anything points to it, so
// these writes come before the transaction commits (doc 13 §4): making them
// twice gives the same files.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
)

// publishedPrefix is the bucket's folder of public pictures; the disk copy of
// the instance is restored from it (menuly-restore).
const publishedPrefix = "media/published/"

var errNoStorage = errors.New("no object storage is configured")

// pictureAssets maps each picture of the version, by the ID the menu names it
// with (a photo version, or the asset of a logo or cover), to its asset.
func pictureAssets(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32) (map[uuid.UUID]uuid.UUID, error) {
	q := store.New(tx)
	photos, err := q.VersionPhotos(ctx, store.VersionPhotosParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return nil, fmt.Errorf("load the photos of version %d: %w", version, err)
	}
	out := map[uuid.UUID]uuid.UUID{}
	for _, p := range photos {
		out[p.PhotoVersionID] = p.AssetID
	}
	id, err := q.VersionBranding(ctx, store.VersionBrandingParams{RestaurantID: rid, VersionNo: version})
	if err != nil || !id.Valid {
		return out, err
	}
	b, err := branding.ByID(ctx, tx, rid, id.UUID)
	if err != nil {
		return nil, err
	}
	for _, asset := range []*uuid.UUID{b.Logo, b.Cover} {
		if asset != nil {
			out[*asset] = *asset
		}
	}
	return out, nil
}

// renditionsOf are the small pictures of the assets, by asset, narrowest first.
func renditionsOf(ctx context.Context, tx pgx.Tx, rid uuid.UUID, assets map[uuid.UUID]uuid.UUID) (
	map[uuid.UUID][]store.RenditionsRow, error,
) {
	rows, err := store.New(tx).Renditions(ctx, store.RenditionsParams{RestaurantID: rid,
		AssetIds: slices.Collect(maps.Values(assets))})
	if err != nil {
		return nil, fmt.Errorf("load the small pictures: %w", err)
	}
	out := map[uuid.UUID][]store.RenditionsRow{}
	for _, r := range rows {
		out[r.AssetID] = append(out[r.AssetID], r)
	}
	return out, nil
}

// shownAssets are the assets of the pictures that the answer of the version
// shows at now: the logo, the cover and the photos of its dishes.
func shownAssets(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32, now time.Time,
	assets map[uuid.UUID]uuid.UUID,
) (map[uuid.UUID]bool, error) {
	m, err := ReadVersion(ctx, tx, rid, version)
	if err != nil {
		return nil, err
	}
	preview, err := content.PreviewOf(ctx, tx, rid, m, now)
	if err != nil {
		return nil, err
	}
	pictures := []*uuid.UUID{preview.Logo, preview.Cover}
	for _, c := range preview.Categories {
		for _, d := range c.Dishes {
			pictures = append(pictures, d.Photo)
		}
	}
	out := map[uuid.UUID]bool{}
	for _, id := range pictures {
		if id != nil {
			out[assets[*id]] = true
		}
	}
	return out, nil
}

// copyPictures makes the public copies of the version's pictures that are not
// there yet, one asset at a time, so that a retry goes on where it failed. The
// pictures the answer shows come first, and the first of them that cannot be
// copied ends the attempt: the bucket or the disk may be down. The version holds
// the pictures of hidden dishes too; one of those that cannot be copied is
// logged and passed by. missed is the first such failure, which counts if the
// dish is shown by the time the answer is built.
func (w *RenderWorker) copyPictures(ctx context.Context, rid uuid.UUID, version int32) (missed, err error) {
	var assets map[uuid.UUID]uuid.UUID
	var renditions map[uuid.UUID][]store.RenditionsRow
	err = db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		var err error
		if assets, err = pictureAssets(ctx, tx, rid, version); err != nil {
			return err
		}
		renditions, err = renditionsOf(ctx, tx, rid, assets)
		return err
	})
	if err != nil {
		return nil, err
	}
	var pending []uuid.UUID
	for asset, files := range renditions {
		if !w.copied(files) {
			pending = append(pending, asset)
		}
	}
	if len(pending) == 0 {
		return nil, nil
	}
	var shown map[uuid.UUID]bool
	err = db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		var err error
		shown, err = shownAssets(ctx, tx, rid, version, w.Now(), assets)
		return err
	})
	if err != nil {
		return nil, err
	}
	rank := func(asset uuid.UUID) int {
		if shown[asset] {
			return 0
		}
		return 1
	}
	slices.SortFunc(pending, func(a, b uuid.UUID) int { return cmp.Or(rank(a)-rank(b), bytes.Compare(a[:], b[:])) })
	for _, asset := range pending {
		if err := w.copyAsset(ctx, rid, asset, renditions[asset]); err != nil {
			// IDs only: the error's text may hold a storage key.
			w.Logger.WarnContext(ctx, "a picture was not copied", "restaurant_id", rid, "asset_id", asset)
			if shown[asset] || ctx.Err() != nil {
				return nil, err
			}
			if missed == nil {
				missed = err
			}
		}
	}
	return missed, nil
}

// copied says whether every file has a public copy that the disk still holds; a
// disk that was built again may not.
func (w *RenderWorker) copied(files []store.RenditionsRow) bool {
	for _, f := range files {
		if !f.PublishedName.Valid {
			return false
		}
		info, err := os.Stat(filepath.Join(w.Dir, filepath.Base(f.PublishedName.String)))
		if err != nil || info.Size() != f.ByteSize {
			return false
		}
	}
	return true
}

// copyAsset writes the small pictures of one asset to the bucket, then to the
// disk, and records their public names, under the lock of the picture, so that
// the cleanup does not remove what is being written. Each file is streamed to a
// temporary file of the disk and written to the bucket from there, so that a
// set of files is never held in memory: a render runs beside the heavy jobs.
func (w *RenderWorker) copyAsset(ctx context.Context, rid, asset uuid.UUID, files []store.RenditionsRow) error {
	if w.Storage == nil {
		return errNoStorage
	}
	staged := make([]string, 0, len(files))
	defer func() {
		for _, path := range staged {
			_ = os.Remove(path) // gone already when it was put under its name
		}
	}()
	hash := sha256.New()
	hash.Write(asset[:])
	for _, f := range files {
		path, err := stage(ctx, w.Storage, f.StorageKey, w.Dir, hash)
		if err != nil {
			return err
		}
		staged = append(staged, path)
	}
	name := hex.EncodeToString(hash.Sum(nil))[:32]
	names := make([]string, len(files))
	for i, f := range files {
		extension := f.Format
		if f.Format == "jpeg" {
			extension = "jpg"
		}
		names[i] = fmt.Sprintf("%s-%d.%s", name, f.Width, extension)
	}
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.PictureCopyLock(ctx, asset); err != nil {
			return fmt.Errorf("take the picture's lock: %w", err)
		}
		for i, f := range files {
			if err := w.publish(ctx, staged[i], names[i], "image/"+f.Format); err != nil {
				return err
			}
		}
		for i, f := range files {
			if err := q.MarkPublished(ctx, store.MarkPublishedParams{RestaurantID: rid, ID: f.ID, PublishedName: names[i],
				Now: pgtype.Timestamptz{Time: w.Now(), Valid: true}}); err != nil {
				return fmt.Errorf("record a public picture: %w", err)
			}
		}
		_, err := audit.Record(ctx, tx, audit.Event{Name: "media.renditions_released", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"count": len(files)}})
		return err
	})
}

// stage streams the object at key into a temporary file in dir, adding its
// bytes to sum, and returns the file's path.
func stage(ctx context.Context, s media.Storage, key, dir string, sum io.Writer) (path string, err error) {
	body, err := s.Open(ctx, key)
	if err != nil {
		return "", fmt.Errorf("read a small picture: %w", err)
	}
	defer func() { _ = body.Close() }()
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: Caddy, another user, serves the public pictures
		return "", fmt.Errorf("write a public picture: %w", err)
	}
	f, err := os.CreateTemp(dir, ".publish-*")
	if err != nil {
		return "", fmt.Errorf("write a public picture: %w", err)
	}
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := io.Copy(io.MultiWriter(f, sum), body); err != nil {
		return "", fmt.Errorf("copy a small picture: %w", err)
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("write a public picture: %w", err)
	}
	return f.Name(), f.Close()
}

// publish writes the staged file to the bucket under its public name, then puts
// it on the disk under that name in one step, so that Caddy never serves half a
// picture. Caddy runs as another user and only reads.
func (w *RenderWorker) publish(ctx context.Context, staged, name, contentType string) error {
	f, err := os.Open(filepath.Clean(staged))
	if err != nil {
		return fmt.Errorf("read a staged picture: %w", err)
	}
	defer func() { _ = f.Close() }()
	if err := w.Storage.Put(ctx, publishedPrefix+name, contentType, f); err != nil {
		return fmt.Errorf("store a public picture: %w", err)
	}
	if err := f.Chmod(0o644); err != nil { //nolint:gosec // G302: public picture, read by Caddy
		return fmt.Errorf("write a public picture: %w", err)
	}
	if err := os.Rename(staged, filepath.Join(w.Dir, name)); err != nil {
		return fmt.Errorf("write a public picture: %w", err)
	}
	return nil
}

// publicPictures names the public files of the version's pictures, by the ID
// the menu names each with. A picture whose files are not all public and on the
// disk is left out, and Build then refuses a menu that shows it.
func (w *RenderWorker) publicPictures(assets map[uuid.UUID]uuid.UUID, renditions map[uuid.UUID][]store.RenditionsRow,
) map[uuid.UUID]Picture {
	out := map[uuid.UUID]Picture{}
	for id, asset := range assets {
		if !w.copied(renditions[asset]) {
			continue
		}
		var p Picture
		formats := map[int]int{} // by width
		for _, r := range renditions[asset] {
			name, _, _ := strings.Cut(r.PublishedName.String, "-")
			width := int(r.Width)
			if formats[width]++; formats[width] == 1 {
				p.Widths = append(p.Widths, width)
			}
			p.Name, p.Width, p.Height = name, width, int(r.Height) // the last is the widest
		}
		complete := len(formats) > 0
		for _, n := range formats {
			complete = complete && n == 2 // WebP and JPEG (D-30)
		}
		if complete {
			out[id] = p
		}
	}
	return out
}
