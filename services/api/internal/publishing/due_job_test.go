package publishing_test

// publishing.due: what reaches a live menu without a Save, and what is removed
// once no live menu uses it (doc 03 §9).

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

// due runs one pass of publishing.due at the clock of r.
func (r *renderEnv) due(pass string) {
	r.t.Helper()
	queue, err := jobs.NewInsertClient(r.d.Pools.Platform)
	if err != nil {
		r.t.Fatal(err)
	}
	worker := &publishing.DueWorker{Pool: r.d.Pools.Platform, Queue: queue, Storage: r.bucket, Dir: r.worker.Dir,
		Logger: slog.New(slog.DiscardHandler), Now: r.worker.Now}
	job := &river.Job[publishing.DueArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 1},
		Args: publishing.DueArgs{Pass: pass}}
	if err := worker.Work(audit.WithSource(context.Background(), "worker"), job); err != nil {
		r.t.Fatal(err)
	}
}

// waiting are the restaurants with a queued render, and forgets the jobs.
func (r *renderEnv) waiting() []uuid.UUID {
	r.t.Helper()
	var out []uuid.UUID
	for _, rid := range []uuid.UUID{restA, restB} {
		for range r.renders(rid) {
			out = append(out, rid)
		}
	}
	r.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	return out
}

// offered gives the dish an approved offer of paise for the window.
func (r *renderEnv) offered(rid, item uuid.UUID, name string, paise int64, from, to *time.Time) {
	r.t.Helper()
	r.detailed(rid, item, name, func(tx pgx.Tx, revision uuid.UUID) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET offer_valid_from = $2, offer_valid_to = $3 WHERE id = $1`,
			revision, from, to); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise)
			SELECT restaurant_id, $2, id, $3 FROM menu_item_price_entries WHERE item_id = $1`, item, revision, paise)
		return err
	})
}

// offer is the offer price the live menu shows for the dish; 0: none.
func (r *renderEnv) offer(rid uuid.UUID, name string) int64 {
	r.t.Helper()
	got := r.rows(`SELECT coalesce(d->'prices'->0->>'offer_paise', '0')
		FROM public_menus m
		JOIN public_snapshots s ON s.id = m.snapshot_id,
		jsonb_path_query(s.document, '$.categories[*].dishes[*]') AS d
		WHERE m.restaurant_id = $1 AND d->'names'->>'en' = $2`, rid, name)
	if len(got) != 1 {
		r.t.Fatalf("%d dishes %q", len(got), name)
	}
	var n int64
	for _, c := range got[0] {
		n = n*10 + int64(c-'0')
	}
	return n
}

func TestOfferStartsAndEnds(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	from, to := now.Add(10*time.Minute), now.Add(time.Hour)
	r.offered(restA, idli, "Idli", 7000, &from, &to)
	r.publish(restA)
	r.waiting()
	if got := r.offer(restA, "Idli"); got != 0 {
		t.Fatalf("offer %d before its start", got)
	}

	r.clock = from.Add(-time.Minute)
	r.due("")
	if got := r.waiting(); len(got) != 0 {
		t.Fatalf("renders %v before the start", got)
	}
	for _, step := range []struct {
		at     time.Time
		offer  int64
		change string
	}{{from, 7000, "started"}, {to, 0, "expired"}} {
		r.clock = step.at
		r.due("")
		r.due("") // one job waits, however often the pass runs before it is worked
		if got := r.waiting(); !slices.Equal(got, []uuid.UUID{restA}) {
			t.Fatalf("%s: renders %v", step.change, got)
		}
		r.render(restA)
		if got := r.offer(restA, "Idli"); got != step.offer {
			t.Errorf("%s: offer %d", step.change, got)
		}
		events := r.events("offer.window_changed")
		if len(events) == 0 || !strings.Contains(events[len(events)-1], `"`+step.change+`"`) ||
			!strings.Contains(events[len(events)-1], idli.String()) {
			t.Errorf("offer.window_changed %v, want %s of %s", events, step.change, idli)
		}
		r.clock = step.at.Add(time.Minute)
		r.due("")
		if got := r.waiting(); len(got) != 0 {
			t.Errorf("%s: renders %v after the render", step.change, got)
		}
		r.render(restA)
		if got := r.events("offer.window_changed"); len(got) != len(events) {
			t.Errorf("%s recorded again: %v", step.change, got)
		}
	}
}

func TestApprovedWordReachesLiveMenus(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	r.dish(restA, tiffin, 0, "Idli")
	r.dish(restB, r.category(restB, "Sweets", 0), 0, "Laddu") // no live menu
	r.publish(restA)
	r.waiting()

	r.clock = now.Add(time.Minute)
	r.due("")
	if got := r.waiting(); len(got) != 0 {
		t.Fatalf("renders %v with no new word", got)
	}
	r.exec(`UPDATE vocab_labels SET reviewed_at = $1 WHERE ctid = (SELECT ctid FROM vocab_labels WHERE locale = 'kn' LIMIT 1)`,
		now.Add(30*time.Second))
	r.due("")
	if got := r.waiting(); !slices.Equal(got, []uuid.UUID{restA}) {
		t.Fatalf("renders %v after a word was approved", got)
	}
	r.render(restA)
	r.clock = now.Add(2 * time.Minute)
	r.due("")
	if got := r.waiting(); len(got) != 0 {
		t.Errorf("renders %v after the render", got)
	}
}

func TestFailedMenuIsTriedAgain(t *testing.T) {
	t.Parallel()
	broken := func(string) error { return context.DeadlineExceeded }

	t.Run("first publication", func(t *testing.T) {
		t.Parallel()
		r := newRenderEnv(t)
		idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
		r.pictured(restA, idli)
		r.changed(restA, r.change(livemenu.KindFirst))
		r.waiting()
		r.bucket.put = broken
		if err := r.run(restA, 6); err == nil {
			t.Fatal("the render did not fail")
		}
		r.due("retry")
		if got := r.waiting(); !slices.Equal(got, []uuid.UUID{restA}) {
			t.Fatalf("renders %v of a failed first publication", got)
		}
		r.bucket.put = nil
		r.render(restA)
		r.due("retry")
		if got := r.waiting(); len(got) != 0 {
			t.Errorf("renders %v of a live menu", got)
		}
	})

	t.Run("later change", func(t *testing.T) {
		t.Parallel()
		r := newRenderEnv(t)
		idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
		r.publish(restA)
		r.waiting()
		r.pictured(restA, idli)
		r.changed(restA, r.change(livemenu.KindSave))
		r.waiting()
		r.bucket.put = broken
		if err := r.run(restA, 6); err == nil {
			t.Fatal("the render did not fail")
		}
		// A menu that failed is left to the slower retry, not to the pass of each minute.
		r.due("")
		if got := r.waiting(); len(got) != 0 {
			t.Errorf("renders %v of a failed menu each minute", got)
		}
		r.due("retry")
		if got := r.waiting(); !slices.Equal(got, []uuid.UUID{restA}) {
			t.Errorf("renders %v of a failed change", got)
		}
	})

	t.Run("a version that is not live after ten minutes", func(t *testing.T) {
		t.Parallel()
		r := newRenderEnv(t)
		idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
		r.publish(restA)
		r.revise(restA, idli, "Rava idli")
		r.changed(restA, r.change(livemenu.KindSave)) // its job is lost
		r.waiting()
		r.clock = now.Add(9 * time.Minute)
		r.due("retry")
		if got := r.waiting(); len(got) != 0 {
			t.Errorf("renders %v after nine minutes", got)
		}
		r.clock = now.Add(11 * time.Minute)
		r.due("retry")
		if got := r.waiting(); !slices.Equal(got, []uuid.UUID{restA}) {
			t.Errorf("renders %v after eleven minutes", got)
		}
	})
}

// A price that falls to or below an offer is saved, so that it can be corrected
// during service; the offer is not shown until the price rises again.
func TestPriceAtOrBelowOffer(t *testing.T) {
	t.Parallel()
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	idli := a.apiDish(a.owner, tiffin, "Idli")
	entry := a.rows(`SELECT id::text FROM menu_item_price_entries WHERE item_id = $1`, idli)[0]
	approved := a.rows(`SELECT approved_revision_id::text FROM menu_items WHERE id = $1`, idli)[0]
	a.expect(a.owner, http.MethodPost, app(restA, "/items/"+idli.String()+"/revisions"), map[string]any{
		"draft_id": nil, "version": nil, "approved_id": approved, "content": map[string]any{"name_en": "Idli",
			"offers": []map[string]any{{"price_entry_id": entry, "amount_paise": 8000}}}}, http.StatusOK, "")
	a.publishNow(a.owner)
	a.render(restA)
	if got := a.offer(restA, "Idli"); got != 8000 {
		t.Fatalf("offer %d", got)
	}

	price := func(paise int64, off []any) {
		t.Helper()
		version := a.count(`SELECT version FROM menu_items WHERE id = $1`, idli)
		got := a.expect(a.staff, http.MethodPut, app(restA, "/items/"+idli.String()+"/prices"), map[string]any{
			"price_mode": "listed", "prices": []map[string]any{{"id": entry, "amount_paise": paise}}, "version": version},
			http.StatusOK, "")
		if list, ok := got["offers_off"].([]any); !ok || !slices.Equal(list, off) {
			t.Errorf("price %d: offers_off %v, want %v", paise, got["offers_off"], off)
		}
		a.render(restA)
	}
	price(8000, []any{idli.String()})
	if got := a.offer(restA, "Idli"); got != 0 {
		t.Errorf("offer %d at a price that is not above it", got)
	}
	price(8000, []any{idli.String()}) // unchanged: still told
	price(9500, []any{})
	if got := a.offer(restA, "Idli"); got != 8000 {
		t.Errorf("offer %d after the price rose", got)
	}
	events := a.events("item.prices_updated")
	if len(events) != 2 || !strings.Contains(events[0], `"in_published_baseline": true`) {
		t.Errorf("item.prices_updated %v", events)
	}
}

// What the events of a mark say about the live menu is true.
func TestEventsSayWhetherTheDishIsPublished(t *testing.T) {
	t.Parallel()
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	idli := a.apiDish(a.owner, tiffin, "Idli")
	mark := func(value string) {
		t.Helper()
		version := a.count(`SELECT version FROM menu_items WHERE id = $1`, idli)
		a.expect(a.owner, http.MethodPatch, app(restA, "/items/"+idli.String()+"/availability"),
			map[string]any{"availability": value, "version": version}, http.StatusOK, "")
	}
	mark("unavailable")
	a.publishNow(a.owner)
	mark("available")
	got := a.events("item.availability_updated")
	if len(got) != 2 || !strings.Contains(got[0], `"in_published_baseline": false`) ||
		!strings.Contains(got[1], `"in_published_baseline": true`) {
		t.Errorf("item.availability_updated %v", got)
	}
}

// onDisk and inBucket say how many public files of the asset there are.
func (r *renderEnv) publicFiles(asset uuid.UUID) (disk, bucket int) {
	r.t.Helper()
	files := r.files()
	for _, name := range r.rows(`SELECT published_name FROM media_renditions WHERE asset_id = $1 AND published_name IS NOT NULL`,
		asset) {
		if slices.Contains(files, name) {
			disk++
		}
		if body, err := r.bucket.Open(context.Background(), "media/published/"+name); err == nil {
			_ = body.Close()
			bucket++
		}
	}
	return disk, bucket
}

// stored says whether the files of names are still on the disk or in the bucket.
func (r *renderEnv) stored(names []string) (n int) {
	r.t.Helper()
	files := r.files()
	for _, name := range names {
		if slices.Contains(files, name) {
			n++
		}
		if body, err := r.bucket.Open(context.Background(), "media/published/"+name); err == nil {
			_ = body.Close()
			n++
		}
	}
	return n
}

func (r *renderEnv) publishedNames(asset uuid.UUID) []string {
	r.t.Helper()
	return r.rows(`SELECT published_name FROM media_renditions WHERE asset_id = $1 AND published_name IS NOT NULL`, asset)
}

// unpicture takes the dish's photo away with a Save, and renders.
func (r *renderEnv) unpicture(rid, item uuid.UUID) {
	r.t.Helper()
	r.exec(`UPDATE menu_items SET approved_photo_version_id = NULL WHERE id = $1`, item)
	r.changed(rid, r.change(livemenu.KindSave))
	r.render(rid)
}

func TestUnusedPictureLeavesAfterADay(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli, secret := r.dish(restA, tiffin, 0, "Idli"), r.dish(restA, tiffin, 1, "Secret dosa")
	gone, kept := r.pictured(restA, idli), r.pictured(restA, secret)
	r.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, secret)
	r.publish(restA)
	r.unpicture(restA, idli)
	names := r.publishedNames(gone)
	if len(names) != 4 || r.stored(names) != 8 {
		t.Fatalf("%d names, %d files of the picture", len(names), r.stored(names))
	}

	for _, at := range []time.Duration{0, 23 * time.Hour} {
		r.clock = now.Add(at)
		r.due("cleanup")
		if got := r.stored(names); got != 8 {
			t.Fatalf("after %v: %d files of 8", at, got)
		}
	}
	r.clock = now.Add(25 * time.Hour)
	r.due("cleanup")
	if got := r.stored(names); got != 0 {
		t.Errorf("%d files of the unused picture are left", got)
	}
	if got := r.publishedNames(gone); len(got) != 0 {
		t.Errorf("public names %v are left", got)
	}
	if disk, bucket := r.publicFiles(kept); disk != 4 || bucket != 4 {
		t.Errorf("the picture of the hidden dish: %d on the disk, %d in the bucket", disk, bucket)
	}
	removed := r.events("media.renditions_removed")
	if len(removed) != 1 || !strings.Contains(removed[0], `"count": 4`) {
		t.Errorf("media.renditions_removed %v", removed)
	}
	if released := r.events("media.renditions_released"); len(released) != 2 {
		t.Errorf("media.renditions_released %v", released)
	}
	r.due("cleanup")
	if got := r.events("media.renditions_removed"); len(got) != 1 {
		t.Errorf("removed twice: %v", got)
	}
}

// A picture that was used again within the day starts its day anew.
func TestPictureUsedAgainStays(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
	asset := r.pictured(restA, idli)
	photo := r.rows(`SELECT approved_photo_version_id::text FROM menu_items WHERE id = $1`, idli)[0]
	r.publish(restA)
	r.unpicture(restA, idli)
	r.due("cleanup")
	r.exec(`UPDATE menu_items SET approved_photo_version_id = $2 WHERE id = $1`, idli, photo)
	r.changed(restA, r.change(livemenu.KindSave))
	r.render(restA)
	r.clock = now.Add(25 * time.Hour)
	r.due("cleanup")
	if disk, bucket := r.publicFiles(asset); disk != 4 || bucket != 4 {
		t.Errorf("%d on the disk, %d in the bucket", disk, bucket)
	}
}

func TestPictureOfAnotherMenuStays(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	idli := r.dish(restA, r.category(restA, "Tiffin", 0), 0, "Idli")
	laddu := r.dish(restB, r.category(restB, "Sweets", 0), 0, "Laddu")
	gone, other := r.pictured(restA, idli), r.pictured(restB, laddu)
	r.publish(restA)
	r.publish(restB)
	r.unpicture(restA, idli)
	// The day counts from the render that stopped using it, not from a cleanup.
	r.clock = now.Add(25 * time.Hour)
	r.due("cleanup")
	if got := r.publishedNames(gone); len(got) != 0 {
		t.Errorf("alpha's unused picture: %v", got)
	}
	if disk, bucket := r.publicFiles(other); disk != 4 || bucket != 4 {
		t.Errorf("bravo's picture: %d on the disk, %d in the bucket", disk, bucket)
	}
}

func TestOldSnapshotsGo(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	tiffin := r.category(restA, "Tiffin", 0)
	idli := r.dish(restA, tiffin, 0, "Idli")
	day := 24 * time.Hour
	price := int64(9000)
	// snapshot renders a new answer at the time, of a new version when save.
	snapshot := func(at time.Time, save bool) {
		t.Helper()
		r.clock = at
		price += 100
		r.exec(`UPDATE menu_item_price_entries SET amount_paise = $2 WHERE item_id = $1`, idli, price)
		if save {
			r.revise(restA, idli, "Idli "+at.Format(time.RFC3339))
			r.changed(restA, r.change(livemenu.KindSave))
		}
		r.render(restA)
	}
	r.publish(restA)                           // 1st, version 1: goes
	snapshot(now.Add(time.Hour), false)        // 2nd: the last of version 1
	snapshot(now.Add(2*time.Hour), true)       // 3rd, version 2: goes
	snapshot(now.Add(40*day), false)           // 4th: younger than 90 days at the cleanup
	snapshot(now.Add(40*day+time.Hour), false) // 5th: live
	all := r.rows(`SELECT id::text FROM public_snapshots ORDER BY created_at`)
	if len(all) != 5 {
		t.Fatalf("%d snapshots", len(all))
	}

	r.clock = now.Add(100 * day)
	r.due("cleanup")
	got := r.rows(`SELECT id::text FROM public_snapshots ORDER BY created_at`)
	if want := []string{all[1], all[3], all[4]}; !slices.Equal(got, want) {
		t.Errorf("left %v, want %v of %v", got, want, all)
	}
	// The last of a version stays at any age, the live one too.
	r.clock = now.Add(400 * day)
	r.due("cleanup")
	got = r.rows(`SELECT id::text FROM public_snapshots ORDER BY created_at`)
	if want := []string{all[1], all[4]}; !slices.Equal(got, want) {
		t.Errorf("a year on: left %v, want %v", got, want)
	}
}
