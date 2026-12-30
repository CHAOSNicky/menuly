package publishing_test

// The render job: from the newest version of a menu to the snapshot diners
// receive, on the worker's role and a real bucket.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// bucket is the test bucket, whose writes a test can fail or watch.
type bucket struct {
	media.Storage
	put  func(key string) error // before each write; nil: none
	body func(r io.Reader)      // sees what each write reads from; nil: none
}

func (b *bucket) Put(ctx context.Context, key, contentType string, r io.Reader) error {
	if b.put != nil {
		if err := b.put(key); err != nil {
			return err
		}
	}
	if b.body != nil {
		b.body(r)
	}
	return b.Storage.Put(ctx, key, contentType, r)
}

type renderEnv struct {
	*env
	bucket *bucket
	worker *publishing.RenderWorker
	clock  time.Time
}

func newRenderEnv(t *testing.T) *renderEnv {
	t.Helper()
	e := newEnv(t)
	r := &renderEnv{env: e, bucket: &bucket{Storage: mediatest.New(t)}, clock: now}
	r.worker = &publishing.RenderWorker{Pool: e.d.Pools.Platform, Storage: r.bucket, Dir: filepath.Join(t.TempDir(), "media"),
		Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return r.clock }}
	return r
}

// run works one render job of the restaurant, as its attempt of six.
func (r *renderEnv) run(rid uuid.UUID, attempt int) error {
	r.t.Helper()
	job := &river.Job[publishing.RenderArgs]{JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 6},
		Args: publishing.RenderArgs{RestaurantID: rid, Trigger: "change"}}
	return r.worker.Work(audit.WithSource(context.Background(), "worker"), job)
}

func (r *renderEnv) render(rid uuid.UUID) {
	r.t.Helper()
	if err := r.run(rid, 1); err != nil {
		r.t.Fatal(err)
	}
}

// publish makes the first version of the restaurant and renders it.
func (r *renderEnv) publish(rid uuid.UUID) {
	r.t.Helper()
	r.changed(rid, r.change(livemenu.KindFirst))
	r.render(rid)
}

// live is the document diners receive, as text.
func (r *renderEnv) live(rid uuid.UUID) string {
	r.t.Helper()
	rows := r.rows(`SELECT s.document::text FROM public_menus m JOIN public_snapshots s ON s.id = m.snapshot_id
		WHERE m.restaurant_id = $1`, rid)
	if len(rows) != 1 {
		return ""
	}
	return rows[0]
}

type liveDish struct {
	Names        map[string]string `json:"names"`
	DietaryClass *string           `json:"dietary_class"`
	Jain         bool              `json:"jain_friendly"`
	Allergens    string            `json:"allergen_state"`
	Codes        []string          `json:"allergen_codes"`
	Photo        *struct {
		Name   string `json:"name"`
		Widths []int  `json:"widths"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"photo"`
	Pairs  []uuid.UUID `json:"pairs_with"`
	Prices []struct {
		AmountPaise int64 `json:"amount_paise"`
	} `json:"prices"`
}

// dishes are the dishes of the live document by English name.
func (r *renderEnv) dishes(rid uuid.UUID) map[string]liveDish {
	r.t.Helper()
	var doc struct {
		Categories []struct {
			Dishes []liveDish `json:"dishes"`
		} `json:"categories"`
	}
	if err := json.Unmarshal([]byte(r.live(rid)), &doc); err != nil {
		r.t.Fatal(err)
	}
	out := map[string]liveDish{}
	for _, c := range doc.Categories {
		for _, d := range c.Dishes {
			out[d.Names["en"]] = d
		}
	}
	return out
}

// renditions gives the picture of the asset its small files, as the upload
// check does: WebP and JPEG at two widths. It returns the asset.
func (r *renderEnv) renditions(rid, asset uuid.UUID) uuid.UUID {
	r.t.Helper()
	for _, width := range []int{320, 640} {
		for _, format := range []string{"webp", "jpeg"} {
			key := "test/renditions/" + asset.String() + "/" + uuid.NewString()
			data := []byte(asset.String() + format + strings.Repeat("x", width))
			if err := r.bucket.Storage.Put(context.Background(), key, "image/"+format, bytes.NewReader(data)); err != nil {
				r.t.Fatal(err)
			}
			r.exec(`INSERT INTO media_renditions (id, restaurant_id, asset_id, format, width, height, byte_size, storage_key)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, uuid.New(), rid, asset, format, width, width*3/4, len(data), key)
		}
	}
	return asset
}

// detailed stores name as the dish's new approved text, which extra filled while
// it was a draft: approved content cannot be changed.
func (r *renderEnv) detailed(rid, item uuid.UUID, name string, extra func(tx pgx.Tx, revision uuid.UUID) error) {
	r.t.Helper()
	r.do(rid, func(tx pgx.Tx) error {
		ctx := context.Background()
		id := uuid.New()
		if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'superseded' WHERE item_id = $1 AND state = 'approved'`, item); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, dietary_class,
				jain_friendly, allergen_state, allergen_codes, content_sha256, created_by)
			SELECT $1, $2, $3, max(revision_no) + 1, $4, 'veg', true, 'contains', '{milk}', decode(repeat('ab', 32), 'hex'), $5
			FROM menu_item_revisions WHERE item_id = $3`, id, rid, item, name, r.user); err != nil {
			return err
		}
		if extra != nil {
			if err := extra(tx, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, item, id)
		return err
	})
}

// pictured gives the dish a new approved photo with its small files.
func (r *renderEnv) pictured(rid, item uuid.UUID) (asset uuid.UUID) {
	r.t.Helper()
	version := r.photo(rid, item)
	if err := r.d.Admin.QueryRow(context.Background(), `SELECT source_asset_id FROM photo_versions WHERE id = $1`, version).
		Scan(&asset); err != nil {
		r.t.Fatal(err)
	}
	return r.renditions(rid, asset)
}

// files are the public files on the disk.
func (r *renderEnv) files() []string {
	r.t.Helper()
	entries, err := os.ReadDir(r.worker.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func (r *renderEnv) events(name string) []string {
	r.t.Helper()
	return r.rows(`SELECT payload::text FROM audit_logs WHERE event_name = $1 ORDER BY id`, name)
}

func TestUnconfirmedDietIsNotProvided(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.detailed(restA, idli, "Idli", nil)
	r.publish(restA)

	d := r.dishes(restA)["Idli"]
	if d.DietaryClass != nil || d.Jain || d.Allergens != "not_provided" || len(d.Codes) != 0 {
		t.Errorf("unconfirmed details are public: %+v", d)
	}

	r.exec(`UPDATE menu_item_revisions SET dietary_confirmed_by = $2, dietary_confirmed_at = now(), dietary_confirmed_via = 'app'
		WHERE item_id = $1 AND state = 'approved'`, idli, r.user)
	r.render(restA)
	d = r.dishes(restA)["Idli"]
	if d.DietaryClass == nil || *d.DietaryClass != "veg" || !d.Jain || d.Allergens != "contains" {
		t.Errorf("confirmed details are missing: %+v", d)
	}
}

func TestHiddenAndDraftNeverAppear(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	secret := r.dish(restA, tiffin, 1, "Secret dosa")
	r.draftDish(restA, tiffin, 2)
	r.pictured(restA, idli)
	r.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, secret)
	r.detailed(restA, idli, "Idli", func(tx pgx.Tx, revision uuid.UUID) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO menu_item_revision_pairs (restaurant_id, revision_id, position, item_id)
			VALUES ($1, $2, 1, $3)`, restA, revision, secret)
		return err
	})
	r.publish(restA)

	// A change that waits: a new name and a new photo, then a price change.
	r.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by)
		VALUES ($1, $2, $3, 9, 'Rava idli', decode(repeat('ab', 32), 'hex'), 'awaiting_approval', $4)`, uuid.New(), restA, idli, r.user)
	waiting := uuid.New()
	r.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'private', $3, $4)`, waiting, restA, "test/"+waiting.String(), r.user)
	r.renditions(restA, waiting)
	r.exec(`INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id, content_sha256,
			integrity_checklist, state, created_by)
		VALUES ($1, $2, $3, 2, 'restaurant_original', $4, decode(repeat('cd', 32), 'hex'), '{}', 'waiting', $5)`,
		uuid.New(), restA, idli, waiting, r.user)
	r.exec(`UPDATE menu_item_price_entries SET amount_paise = 7700 WHERE item_id = $1`, idli)
	r.changed(restA, r.change(livemenu.KindFast))
	r.render(restA)

	doc := r.live(restA)
	for _, hidden := range []string{"Rava idli", "Secret dosa", "Vada", secret.String(), waiting.String()} {
		if strings.Contains(doc, hidden) {
			t.Errorf("the public answer holds %q", hidden)
		}
	}
	d := r.dishes(restA)
	if len(d) != 1 || len(d["Idli"].Prices) != 1 || d["Idli"].Prices[0].AmountPaise != 7700 || len(d["Idli"].Pairs) != 0 {
		t.Errorf("dishes %+v", d)
	}
	if got := r.count(`SELECT count(*) FROM media_renditions WHERE asset_id = $1 AND published_name IS NOT NULL`, waiting); got != 0 {
		t.Errorf("%d files of the waiting photo are public", got)
	}
}

func TestRenderHoldsOnlyItsRestaurant(t *testing.T) {
	r := newRenderEnv(t)
	a, b := r.category(restA, "Alpha tiffin", 0), r.category(restB, "Bravo sweets", 0)
	idli, laddu := r.dish(restA, a, 0, "Idli"), r.dish(restB, b, 0, "Laddu")
	r.pictured(restA, idli)
	other := r.pictured(restB, laddu)
	r.branding(restA, "Alpha House")
	r.branding(restB, "Bravo House")
	r.categoryName(restB, b, "Bravo sweets", "ಸಿಹಿ")
	r.publish(restB)
	r.publish(restA)

	doc := r.live(restA)
	for _, foreign := range []string{"Bravo", "Laddu", "ಸಿಹಿ", laddu.String(), b.String(), other.String()} {
		if strings.Contains(doc, foreign) {
			t.Errorf("the answer of alpha holds %q", foreign)
		}
	}
	if !strings.Contains(doc, "Alpha House") || !strings.Contains(doc, "Idli") {
		t.Errorf("the answer of alpha: %s", doc)
	}
	if got := r.count(`SELECT count(*) FROM public_snapshots WHERE restaurant_id = $1`, restA); got != 1 {
		t.Errorf("%d snapshots of alpha", got)
	}
}

func TestSameContentKeepsTheSnapshot(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	r.dish(restA, tiffin, 0, "Idli")
	r.publish(restA)
	first := r.rows(`SELECT snapshot_id::text FROM public_menus WHERE restaurant_id = $1`, restA)

	r.clock = now.Add(time.Hour)
	r.exec(`UPDATE public_menus SET failed_at = now(), failed_code = 'storage_unavailable' WHERE restaurant_id = $1`, restA)
	r.render(restA)

	if got := r.rows(`SELECT snapshot_id::text FROM public_menus WHERE restaurant_id = $1`, restA); got[0] != first[0] {
		t.Errorf("the pointer moved from %s to %s", first[0], got[0])
	}
	if got := r.count(`SELECT count(*) FROM public_snapshots`); got != 1 {
		t.Errorf("%d snapshots", got)
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE checked_at = $1 AND failed_at IS NULL AND failed_code IS NULL`,
		r.clock); got != 1 {
		t.Error("checked_at or failed was not written")
	}
	if len(r.events("public_snapshot.rendered")) != 1 || len(r.events("public_snapshot.skipped_no_change")) != 1 {
		t.Errorf("events %v %v", r.events("public_snapshot.rendered"), r.events("public_snapshot.skipped_no_change"))
	}

	// A newer version whose answer is the same: the live menu is of that version.
	hidden := r.dish(restA, tiffin, 1, "Vada")
	r.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, hidden)
	r.changed(restA, r.change(livemenu.KindSave))
	r.render(restA)
	if got := r.count(`SELECT count(*) FROM public_menus m WHERE m.version_no = 2 AND m.snapshot_id = $1
		AND m.version_no = (SELECT max(version_no) FROM publications p WHERE p.restaurant_id = m.restaurant_id)`, first[0]); got != 1 {
		t.Errorf("version %v of the live menu", r.rows(`SELECT version_no::text FROM public_menus`))
	}
}

// A picture goes from the bucket to the public copies through files of the
// disk, so that no set of small pictures is held in memory; a copy that fails
// leaves none of those files behind.
func TestPicturesAreCopiedThroughTheDisk(t *testing.T) {
	r := newRenderEnv(t)
	idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
	r.pictured(restA, idli)
	r.changed(restA, r.change(livemenu.KindFirst))
	r.bucket.put = func(string) error { return errors.New("down") }
	if err := r.run(restA, 1); err == nil {
		t.Fatal("the render did not fail")
	}
	if got := r.files(); len(got) != 0 {
		t.Errorf("left behind: %v", got)
	}
	r.bucket.put = nil
	var held []string
	r.bucket.body = func(body io.Reader) {
		if _, ok := body.(*os.File); !ok {
			held = append(held, fmt.Sprintf("%T", body))
		}
	}
	r.render(restA)
	if len(held) != 0 {
		t.Errorf("written from memory: %v", held)
	}
	if got := r.files(); len(got) != 4 {
		t.Errorf("public files %v, want the four of the photo", got)
	}
}

func TestFailedRenderKeepsTheLiveMenu(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.publish(restA)
	live := r.live(restA)

	r.pictured(restA, idli)
	r.changed(restA, r.change(livemenu.KindSave))
	var logged bytes.Buffer
	r.worker.Logger = slog.New(slog.NewJSONHandler(&logged, nil))
	broken := errors.New("the bucket is down: secret detail")
	r.bucket.put = func(string) error { return broken }
	if err := r.run(restA, 1); !errors.Is(err, broken) {
		t.Fatalf("render: %v", err)
	}
	if r.live(restA) != live {
		t.Error("a failed render changed the live menu")
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE failed_at IS NOT NULL`); got != 0 {
		t.Error("failed_at is set after the first attempt")
	}
	line := regexp.MustCompile(`(?m)^.*"event":"publication.failed".*$`).FindString(logged.String())
	if !strings.Contains(line, `"version_no":2`) {
		t.Errorf("the log line does not name the version: %s", line)
	}
	failed := r.events("publication.failed")
	if len(failed) != 1 || !strings.Contains(failed[0], `"copy_images"`) || !strings.Contains(failed[0], `"attempt": 1`) ||
		strings.Contains(failed[0], "secret detail") {
		t.Errorf("publication.failed %v", failed)
	}

	if err := r.run(restA, 6); err == nil {
		t.Fatal("the last attempt did not fail")
	}
	if got := r.rows(`SELECT failed_code FROM public_menus WHERE restaurant_id = $1 AND failed_at = $2`, restA, r.clock); len(got) != 1 {
		t.Errorf("failed after the last attempt: %v", got)
	}

	// The disk cannot be written: the folder would lie below a file.
	r.bucket.put = nil
	taken := filepath.Join(t.TempDir(), "taken")
	if err := os.WriteFile(taken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := r.worker.Dir
	r.worker.Dir = filepath.Join(taken, "media")
	if err := r.run(restA, 1); !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("render with no disk: %v", err)
	}
	r.worker.Dir = dir
	if r.live(restA) != live || r.count(`SELECT count(*) FROM media_renditions WHERE published_name IS NOT NULL`) != 0 {
		t.Error("a failed disk write was recorded as a copy")
	}
	if failed = r.events("publication.failed"); !strings.Contains(failed[len(failed)-1], `"copy_images"`) {
		t.Errorf("publication.failed %v", failed)
	}

	// A value the schema refuses: nothing is stored.
	r.exec(`ALTER TABLE restaurants DROP CONSTRAINT restaurants_tax_display_check`)
	r.exec(`UPDATE restaurants SET tax_display = 'bogus' WHERE id = $1`, restA)
	if err := r.run(restA, 1); err == nil {
		t.Fatal("a document that fails the schema was rendered")
	}
	if r.live(restA) != live || r.count(`SELECT count(*) FROM public_snapshots`) != 1 {
		t.Error("a schema failure changed the live menu")
	}
	if failed = r.events("publication.failed"); !strings.Contains(failed[len(failed)-1], `"validate"`) {
		t.Errorf("publication.failed %v", failed)
	}

	r.exec(`UPDATE restaurants SET tax_display = 'inclusive' WHERE id = $1`, restA)
	r.render(restA)
	if r.live(restA) == live || r.dishes(restA)["Idli"].Photo == nil {
		t.Errorf("the retry did not finish: %s", r.live(restA))
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE failed_at IS NULL AND failed_code IS NULL`); got != 1 {
		t.Error("the failure was not cleared")
	}
}

// A menu whose very first render fails has a row without a snapshot.
func TestFailedFirstRenderIsRecorded(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	r.pictured(restA, r.dish(restA, tiffin, 0, "Idli"))
	r.changed(restA, r.change(livemenu.KindFirst))
	r.bucket.put = func(string) error { return errors.New("down") }
	if err := r.run(restA, 6); err == nil {
		t.Fatal("rendered")
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE restaurant_id = $1 AND snapshot_id IS NULL
		AND first_published_at IS NULL AND failed_at IS NOT NULL AND failed_code <> ''`, restA); got != 1 {
		t.Error("no row of the failure")
	}
	r.bucket.put = nil
	r.render(restA)
	if got := r.count(`SELECT count(*) FROM public_menus WHERE restaurant_id = $1 AND snapshot_id IS NOT NULL
		AND first_published_at IS NOT NULL AND failed_at IS NULL`, restA); got != 1 {
		t.Error("the retry did not publish")
	}
}

// waitForBlocked waits until a statement waits for a lock on the table.
func (r *renderEnv) waitForBlocked(table string) {
	r.t.Helper()
	for range 500 {
		if r.count(`SELECT count(*) FROM pg_locks WHERE NOT granted AND relation = $1::text::regclass`, table) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatalf("nothing waits for %s", table)
}

func TestLateChangeIsNotLost(t *testing.T) {
	r := newRenderEnv(t)
	ctx := context.Background()
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.changed(restA, r.change(livemenu.KindFirst))

	// The render has read its version and built from it when it waits to store
	// the snapshot; the Save commits then.
	other, err := r.d.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close(ctx) }()
	held, err := other.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.Exec(ctx, `LOCK TABLE public_snapshots IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- r.run(restA, 1) }()
	r.waitForBlocked("public_snapshots")
	r.revise(restA, idli, "Rava idli")
	r.changed(restA, r.change(livemenu.KindSave))
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if _, ok := r.dishes(restA)["Idli"]; !ok {
		t.Errorf("the first render did not build the version it read: %s", r.live(restA))
	}
	if got := r.renders(restA); len(got) != 2 {
		t.Fatalf("jobs %v: the late change has none of its own", got)
	}
	r.render(restA)
	if _, ok := r.dishes(restA)["Rava idli"]; !ok {
		t.Errorf("the late change is lost: %s", r.live(restA))
	}
}

// checked_at is taken before the newest version is read, so a Save committed
// before that time is in the answer.
func TestSaveBeforeTheVersionIsReadIsRendered(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.changed(restA, r.change(livemenu.KindFirst))

	saved := false
	r.worker.Now = func() time.Time {
		// The first time asked for under the render lock.
		if !saved && r.count(`SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND l.granted`) > 0 {
			saved = true
			r.revise(restA, idli, "Rava idli")
			r.changed(restA, r.change(livemenu.KindSave))
		}
		return r.clock
	}
	r.render(restA)
	if _, ok := r.dishes(restA)["Rava idli"]; !saved || !ok {
		t.Errorf("saved %v, live %s", saved, r.live(restA))
	}
}

func TestFirstRenderStartsOnce(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")

	r.render(restA) // no version: nothing to do
	if got := r.count(`SELECT count(*) FROM public_menus`); got != 0 {
		t.Fatal("a restaurant without a version got a public menu")
	}
	r.publish(restA)
	if got := r.rows(`SELECT status FROM restaurants WHERE id = $1`, restA); got[0] != "active" {
		t.Errorf("status %v", got)
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE first_published_at = $1 AND version_no = 1`, now); got != 1 {
		t.Error("first_published_at was not set")
	}
	trial := func() int {
		return r.count(`SELECT count(*) FROM subscriptions WHERE restaurant_id = $1 AND state = 'trialing'
			AND trial_starts_at = $2 AND trial_ends_at = $3`, restA, now, now.Add(30*24*time.Hour))
	}
	if trial() != 1 {
		t.Error("the trial did not start")
	}

	r.exec(`UPDATE restaurants SET status = 'paused' WHERE id = $1`, restA)
	r.clock = now.Add(24 * time.Hour)
	r.revise(restA, idli, "Rava idli")
	r.changed(restA, r.change(livemenu.KindSave))
	r.render(restA)
	if got := r.count(`SELECT count(*) FROM public_menus WHERE first_published_at = $1 AND version_no = 2`, now); got != 1 {
		t.Error("first_published_at changed")
	}
	if got := r.rows(`SELECT status FROM restaurants WHERE id = $1`, restA); got[0] != "paused" {
		t.Errorf("a later render changed the status to %v", got)
	}
	if trial() != 1 || r.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'trial.started'`) != 1 {
		t.Error("the trial started again")
	}
}

var publicName = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestPicturesAreCopiedBeforeTheyShow(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	old := r.pictured(restA, idli)
	logo := uuid.New()
	r.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by)
		VALUES ($1, $2, 'logo', 'private', $3, $4)`, logo, restA, "test/"+logo.String(), r.user)
	r.renditions(restA, logo)
	look := uuid.New()
	r.exec(`INSERT INTO branding_revisions (id, restaurant_id, revision_no, template_key, display_name, effects, logo_asset_id,
			content_sha256, state, confirmed_by, confirmed_at, confirmed_via, created_by)
		VALUES ($1, $2, 1, 'ember', 'Alpha House', false, $3, decode(repeat('ef', 32), 'hex'), 'approved', $4, now(), 'in_app', $4)`,
		look, restA, logo, r.user)
	r.exec(`UPDATE restaurants SET approved_branding_revision_id = $2, display_name = 'Alpha House' WHERE id = $1`, restA, look)
	r.changed(restA, r.change(livemenu.KindFirst))

	// A new photo commits while the old one is being copied.
	var replaced uuid.UUID
	r.bucket.put = func(string) error {
		if replaced == uuid.Nil {
			replaced = old
			replaced = r.pictured(restA, idli)
			r.changed(restA, r.change(livemenu.KindSave))
		}
		return nil
	}
	r.render(restA)

	photo := r.dishes(restA)["Idli"].Photo
	if photo == nil || !publicName.MatchString(photo.Name) || len(photo.Widths) != 2 || photo.Width != 640 || photo.Height != 480 {
		t.Fatalf("photo %+v", photo)
	}
	got := r.rows(`SELECT DISTINCT asset_id::text FROM media_renditions WHERE published_name LIKE $1`, photo.Name+"-%")
	if len(got) != 1 || got[0] != replaced.String() {
		t.Errorf("the live photo is of asset %v, want %s", got, replaced)
	}
	var doc struct {
		Logo *struct{ Name string } `json:"logo"`
	}
	if err := json.Unmarshal([]byte(r.live(restA)), &doc); err != nil || doc.Logo == nil {
		t.Fatalf("logo %v", err)
	}
	for _, name := range []string{photo.Name, doc.Logo.Name} {
		for _, file := range []string{name + "-320.webp", name + "-320.jpg", name + "-640.webp", name + "-640.jpg"} {
			info, err := os.Stat(filepath.Join(r.worker.Dir, file))
			if err != nil || info.Mode().Perm() != 0o644 {
				t.Errorf("%s on the disk: %v %v", file, info, err)
			}
			body, err := r.bucket.Open(context.Background(), "media/published/"+file)
			if err != nil {
				t.Errorf("%s in the bucket: %v", file, err)
				continue
			}
			_ = body.Close()
		}
	}
	for _, f := range r.files() {
		if strings.HasPrefix(f, ".") {
			t.Errorf("a temporary file stays: %s", f)
		}
	}

	// A file the disk lost, after a rebuild say, is copied again.
	lost := filepath.Join(r.worker.Dir, photo.Name+"-320.jpg")
	if err := os.Remove(lost); err != nil {
		t.Fatal(err)
	}
	r.render(restA)
	if _, err := os.Stat(lost); err != nil {
		t.Errorf("not copied again: %v", err)
	}
}

func TestRenderRefusesBadArguments(t *testing.T) {
	r := newRenderEnv(t)
	for _, a := range []publishing.RenderArgs{{Trigger: "change"}, {RestaurantID: restA, Trigger: "other"}} {
		err := r.worker.Work(context.Background(), &river.Job[publishing.RenderArgs]{
			JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 6}, Args: a})
		var cancel *river.JobCancelError
		if !errors.As(err, &cancel) {
			t.Errorf("args %+v: %v", a, err)
		}
	}
}

// translated adds an approved Kannada translation of a dish or of the
// restaurant's own words.
func (r *renderEnv) translated(rid uuid.UUID, subject string, item *uuid.UUID, english translation.Text, name string) {
	r.t.Helper()
	hash := translation.SourceHash(english)
	// A dish's translation names the version it was written for.
	r.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, source_revision_id, source_sha256, name,
			origin, content_sha256, state, created_by)
		VALUES ($1, $2, 'kn', $3, $4, (SELECT approved_revision_id FROM menu_items WHERE id = $4), $5, $6, 'human',
			decode(repeat('ab', 32), 'hex'), 'approved', $7)`,
		uuid.New(), rid, subject, item, hash[:], name, r.user)
}

func TestRenderShowsTheTranslations(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.priceLabel(idli, "Jumbo")
	r.branding(restA, "Alpha House")
	r.categoryName(restA, tiffin, "Tiffin", "ತಿಂಡಿ")
	r.do(restA, func(tx pgx.Tx) error {
		_, err := r.labelName(tx, restA, "Jumbo", "ದೊಡ್ಡ")
		return err
	})
	r.translated(restA, translation.SubjectItem, &idli, translation.Text{Name: "Idli", Ingredients: []string{}}, "ಇಡ್ಲಿ")
	r.translated(restA, translation.SubjectRestaurant, nil, translation.RestaurantText("Alpha House", "", ""), "ಆಲ್ಫಾ ಮನೆ")
	r.publish(restA)

	kannada := []string{"ತಿಂಡಿ", "ದೊಡ್ಡ", "ಇಡ್ಲಿ", "ಆಲ್ಫಾ ಮನೆ"}
	doc := r.live(restA)
	for _, word := range kannada {
		if !strings.Contains(doc, word) {
			t.Errorf("%q is missing: %s", word, doc)
		}
	}

	// Today's languages: a language switched off leaves the answer at once.
	r.exec(`UPDATE restaurants SET enabled_locales = '{en}' WHERE id = $1`, restA)
	r.render(restA)
	doc = r.live(restA)
	for _, word := range kannada {
		if strings.Contains(doc, word) {
			t.Errorf("%q stays: %s", word, doc)
		}
	}
}

// ReadVersion is what a version held, with today's prices and marks. The API
// reads it too.
func TestReadVersionKeepsTodaysPricesAndMarks(t *testing.T) {
	e := newEnv(t)
	tiffin := e.category(restA, "Tiffin", 0)
	idli := e.dish(restA, tiffin, 0, "Idli")
	vada := e.dish(restA, tiffin, 1, "Vada")
	e.changed(restA, e.change(livemenu.KindFirst))

	e.revise(restA, idli, "Rava idli")
	e.exec(`UPDATE menu_categories SET name_en = 'Breakfast' WHERE id = $1`, tiffin)
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, vada)
	e.exec(`UPDATE menu_item_price_entries SET amount_paise = 5500 WHERE item_id = $1`, idli)
	e.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, idli)
	e.changed(restA, e.change(livemenu.KindSave))

	var first, second content.MenuForApproval
	e.do(restA, func(tx pgx.Tx) (err error) {
		if first, err = publishing.ReadVersion(context.Background(), tx, restA, 1); err != nil {
			return err
		}
		second, err = publishing.ReadVersion(context.Background(), tx, restA, 2)
		return err
	})
	describe := func(m content.MenuForApproval) (out []string) {
		for _, c := range m.Categories {
			for _, d := range c.Dishes {
				out = append(out, fmt.Sprintf("%s/%s %s %d", c.Name, d.Content.NameEN, d.Visibility, d.Prices[0].AmountPaise))
			}
		}
		return out
	}
	if got, want := describe(first), []string{"Tiffin/Idli hidden 5500", "Tiffin/Vada visible 9000"}; !slices.Equal(got, want) {
		t.Errorf("version 1: %v, want %v", got, want)
	}
	if got, want := describe(second), []string{"Breakfast/Rava idli hidden 5500"}; !slices.Equal(got, want) {
		t.Errorf("version 2: %v, want %v", got, want)
	}

	err := e.in(restA, func(tx pgx.Tx) error {
		_, err := publishing.ReadVersion(context.Background(), tx, restA, 3)
		return err
	})
	if apperr.KindOf(err) != apperr.NotFound {
		t.Errorf("an unknown version: %v", err)
	}
}

// An old job that fails for the last time after a newer one made the menu live
// does not mark the menu as failed.
func TestLastFailureDoesNotOverrideANewerRender(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.publish(restA)
	r.pictured(restA, idli)
	r.changed(restA, r.change(livemenu.KindSave))

	r.bucket.put = func(string) error {
		r.bucket.put = nil
		r.clock = now.Add(time.Minute)
		r.render(restA) // the newer job
		r.exec(`ALTER TABLE restaurants DROP CONSTRAINT restaurants_tax_display_check`)
		r.exec(`UPDATE restaurants SET tax_display = 'bogus' WHERE id = $1`, restA)
		return nil
	}
	if err := r.run(restA, 6); err == nil {
		t.Fatal("the old job did not fail")
	}
	if got := r.count(`SELECT count(*) FROM public_menus WHERE failed_at IS NULL AND failed_code IS NULL`); got != 1 {
		t.Error("the live menu is marked as failed")
	}
	if len(r.events("publication.failed")) != 1 {
		t.Error("the failed attempt is not recorded")
	}
}

func TestRenderNamesTheChangeItFollows(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	r.publish(restA)
	var event uuid.UUID
	var occurred time.Time
	if err := r.d.Admin.QueryRow(context.Background(),
		`SELECT event_id, occurred_at FROM audit_logs WHERE event_name = 'publication.activated'`).Scan(&event, &occurred); err != nil {
		t.Fatal(err)
	}

	r.exec(`UPDATE menu_item_price_entries SET amount_paise = 7700 WHERE item_id = $1`, idli)
	c := r.change(livemenu.KindFast)
	c.EventID = event
	r.changed(restA, c)
	queued := r.rows(`SELECT args->>'event_id' FROM river.river_job WHERE kind = 'publishing.render' ORDER BY id DESC LIMIT 1`)
	if queued[0] != event.String() {
		t.Fatalf("the job names %s, not %s", queued[0], event)
	}
	r.clock = occurred.Add(1500 * time.Millisecond)
	job := &river.Job[publishing.RenderArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 6},
		Args: publishing.RenderArgs{RestaurantID: restA, Trigger: "change", EventID: event}}
	for range 2 { // the second finds the same answer
		if err := r.worker.Work(audit.WithSource(context.Background(), "worker"), job); err != nil {
			t.Fatal(err)
		}
	}

	type payload struct {
		SourceEventID *uuid.UUID `json:"source_event_id"`
		LagMS         *int64     `json:"lag_ms"`
	}
	read := func(line string) (p payload) {
		t.Helper()
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rendered := r.events("public_snapshot.rendered")
	if p := read(rendered[len(rendered)-1]); p.SourceEventID == nil || *p.SourceEventID != event || p.LagMS == nil || *p.LagMS != 1500 {
		t.Errorf("rendered %s", rendered[len(rendered)-1])
	}
	skipped := r.events("public_snapshot.skipped_no_change")
	if p := read(skipped[0]); p.SourceEventID == nil || *p.SourceEventID != event {
		t.Errorf("skipped %s", skipped[0])
	}
}

// With the bucket down, the first picture the answer shows ends the attempt.
func TestOutageEndsTheAttemptAtTheFirstShownPicture(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	for i, name := range []string{"Idli", "Vada", "Upma"} {
		r.pictured(restA, r.dish(restA, tiffin, i, name))
	}
	for i, name := range []string{"Secret dosa", "Secret rice"} {
		hidden := r.dish(restA, tiffin, 10+i, name)
		r.pictured(restA, hidden)
		r.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, hidden)
	}
	r.changed(restA, r.change(livemenu.KindFirst))
	down := errors.New("the bucket is down")
	tries := 0
	r.bucket.put = func(string) error {
		tries++
		return down
	}
	if err := r.run(restA, 1); !errors.Is(err, down) {
		t.Fatalf("render: %v", err)
	}
	if tries != 1 {
		t.Errorf("%d writes were tried", tries)
	}
}

// A picture that no diner is shown cannot stop the menu.
func TestBrokenPictureOfAHiddenDishDoesNotStopTheRender(t *testing.T) {
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli, secret := r.dish(restA, tiffin, 0, "Idli"), r.dish(restA, tiffin, 1, "Secret dosa")
	r.pictured(restA, idli)
	broken := r.pictured(restA, secret)
	r.exec(`UPDATE media_renditions SET storage_key = storage_key || '-gone' WHERE asset_id = $1`, broken)
	r.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, secret)
	var logs bytes.Buffer
	r.worker.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	r.publish(restA)

	if d := r.dishes(restA); len(d) != 1 || d["Idli"].Photo == nil {
		t.Errorf("dishes %+v", d)
	}
	logged := logs.String()
	if !strings.Contains(logged, broken.String()) || !strings.Contains(logged, restA.String()) ||
		strings.Contains(logged, "-gone") || strings.Contains(logged, "no such object") {
		t.Errorf("logged %s", logged)
	}

	// Shown again, its picture is needed.
	live := r.live(restA)
	r.exec(`UPDATE menu_items SET visibility = 'visible' WHERE id = $1`, secret)
	if err := r.run(restA, 1); !errors.Is(err, media.ErrNoObject) {
		t.Fatalf("render: %v", err)
	}
	if r.live(restA) != live {
		t.Error("a failed render changed the live menu")
	}
	if failed := r.events("publication.failed"); len(failed) != 1 || !strings.Contains(failed[0], `"copy_images"`) ||
		!strings.Contains(failed[0], `"copy_failed"`) {
		t.Errorf("publication.failed %v", failed)
	}
}
