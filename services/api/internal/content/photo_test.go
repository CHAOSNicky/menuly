package content_test

// The photo of a dish (Photos plan, design notes 3 to 8): its versions, who
// confirmed them, the rules of each save and what the database keeps true. They
// run against MENULY_TEST_DATABASE_URL and are skipped without it. Each save
// runs as its caller does: the team's rule (teamchange.Gate), the requests of
// the dishes, then SetPhotos.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

var (
	originalPoints = []string{"actual_dish", "no_added_or_removed_ingredients", "no_portion_change", "no_material_change"}
	aiPoints       = []string{"matches_description", "no_absent_ingredients", "resembles_actual_dish"}
)

func ticked(points []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range points {
		out[p] = true
	}
	return out
}

func ownerTerms() content.PhotoTerms { return content.PhotoTerms{Confirmed: true} }

// teamTerms are the team's for a photo of the restaurant, with its rights tick.
func teamTerms() content.PhotoTerms {
	return content.PhotoTerms{Source: content.SourceRestaurantOriginal, Confirmed: true, Checklist: ticked(originalPoints)}
}

func aiTerms() content.PhotoTerms {
	return content.PhotoTerms{Source: content.SourceAIGenerated, Checklist: ticked(aiPoints)}
}

// asset adds an upload of rid as the check leaves it.
func (f *apFx) asset(rid uuid.UUID, purpose, state string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	sum := make([]byte, 32)
	if _, err := rand.Read(sum); err != nil {
		f.t.Fatal(err)
	}
	f.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
		VALUES ($1, $2, $3, 'menuly-test', $4, $5, $6, $7)`, id, rid, purpose, "media/originals/"+id.String(), sum, state, f.admin)
	return id
}

func (f *apFx) photoAsset() uuid.UUID { return f.asset(f.a, "dish_photo", "valid") }

func (f *apFx) sumOf(asset uuid.UUID) []byte {
	f.t.Helper()
	var sum []byte
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT sha256 FROM media_assets WHERE id = $1`, asset).Scan(&sum); err != nil {
		f.t.Fatal(err)
	}
	return sum
}

// photoSave is one save of photos of restaurant rid.
type photoSave struct {
	by       uuid.UUID
	internal bool
	request  *uuid.UUID
	rid      uuid.UUID // zero: restaurant A
	notify   teamchange.Notifier
	terms    content.PhotoTerms
	hide     bool // the caller's change is a hide, which the gate asks no request for
}

func (f *apFx) save1(s photoSave, changes ...content.PhotoChange) error {
	rid := s.rid
	if rid == uuid.Nil {
		rid = f.a
	}
	kind := "restaurant"
	if s.internal {
		kind = "internal"
	}
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: kind, UserID: s.by})
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: s.by}, func(tx pgx.Tx) error {
		a := teamchange.Actor{UserID: s.by, Internal: s.internal, HoldsDraft: s.internal, Request: s.request, Notify: s.notify}
		p, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{Hide: s.hide}, t0)
		if err != nil {
			return err
		}
		items := make([]uuid.UUID, len(changes))
		for i, c := range changes {
			items[i] = c.Item
		}
		locked, err := content.LockRequestsOfItems(ctx, tx, rid, items)
		if err != nil {
			return err
		}
		return content.SetPhotos(ctx, tx, p, rid, a, locked, s.terms, changes, t0)
	})
}

// byOwner saves as the Owner with the tick.
func (f *apFx) byOwner(changes ...content.PhotoChange) error {
	return f.save1(photoSave{by: f.owner, terms: ownerTerms()}, changes...)
}

func (f *apFx) byTeam(terms content.PhotoTerms, request *uuid.UUID, changes ...content.PhotoChange) error {
	return f.save1(photoSave{by: f.admin, internal: true, request: request, terms: terms}, changes...)
}

// endOnboarding marks the menu of A as approved; the team then needs a request.
func (f *apFx) endOnboarding() {
	f.t.Helper()
	f.exec(`UPDATE restaurants SET onboarding_approved_at = $2, onboarding_approved_by = $3 WHERE id = $1`, f.a, t0.Add(-time.Hour), f.owner)
}

// asked records a request of the restaurant by the team member.
func (f *apFx) asked() *uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
		VALUES ($1, $2, 'The Owner', 'phone', $3, 'Asked on the phone', $4, $3)`, id, f.a, t0.Add(-time.Hour), f.admin)
	return &id
}

type versionRec struct {
	ID                    uuid.UUID
	No                    int
	State, Source         string
	SourceAsset           uuid.UUID
	Edited                *uuid.UUID
	Hash                  []byte
	Checklist             map[string]bool
	ConfirmedBy           *uuid.UUID
	ConfirmedAt           *time.Time
	ConfirmedVia, Comment *string
}

// photos are the versions of a dish, oldest first.
func (f *apFx) photos(item uuid.UUID) []versionRec {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(), `SELECT id, version_no, state, source, source_asset_id, edited_asset_id, content_sha256,
		integrity_checklist, confirmed_by, confirmed_at, confirmed_via, review_comment FROM photo_versions WHERE item_id = $1 ORDER BY version_no`, item)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []versionRec
	for rows.Next() {
		var v versionRec
		if err := rows.Scan(&v.ID, &v.No, &v.State, &v.Source, &v.SourceAsset, &v.Edited, &v.Hash, &v.Checklist, &v.ConfirmedBy,
			&v.ConfirmedAt, &v.ConfirmedVia, &v.Comment); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *apFx) states(item uuid.UUID) []string {
	f.t.Helper()
	var out []string
	for _, v := range f.photos(item) {
		out = append(out, v.State)
	}
	return out
}

// photoPointer is the approved photo of a dish.
func (f *apFx) photoPointer(item uuid.UUID) *uuid.UUID {
	f.t.Helper()
	var p *uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT approved_photo_version_id FROM menu_items WHERE id = $1`, item).Scan(&p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

// shown is the photo the dashboards show of a dish, nil without one.
func (f *apFx) shown(item uuid.UUID) *content.Photo {
	f.t.Helper()
	var all map[uuid.UUID]content.Photo
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) (err error) {
		all, err = content.ShownPhotos(ctx, tx, f.a)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	p, ok := all[item]
	if !ok {
		return nil
	}
	return &p
}

// adds puts a new photo on a dish.
func adds(item uuid.UUID, replaces *uuid.UUID, asset uuid.UUID) content.PhotoChange {
	return content.PhotoChange{Item: item, Replaces: replaces, Asset: &asset}
}

func removes(item uuid.UUID, replaces *uuid.UUID) content.PhotoChange {
	return content.PhotoChange{Item: item, Replaces: replaces}
}

// wantPhotoConflict checks a 409 that names the stale field.
func wantPhotoConflict(t *testing.T, what string, err error, code, field string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Conflict || ae.Code != code || ae.Fields[field] == "" {
		t.Errorf("%s: error %v (fields %v), want 409 %s naming %s", what, err, fieldsOf(err), code, field)
	}
}

func (f *apFx) nothingSaved(what string, items ...uuid.UUID) {
	f.t.Helper()
	for _, item := range items {
		if got := f.photos(item); len(got) != 0 {
			f.t.Errorf("%s: %d versions saved", what, len(got))
		}
	}
}

func TestRestaurantPhotoIsApprovedAtOnce(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	asset := f.photoAsset()
	if err := f.byOwner(adds(item, nil, asset)); err != nil {
		t.Fatal(err)
	}
	got := f.photos(item)
	if len(got) != 1 {
		t.Fatalf("%d versions", len(got))
	}
	v := got[0]
	if v.No != 1 || v.State != "approved" || v.Source != "restaurant_original" || v.SourceAsset != asset || v.Edited != nil {
		t.Errorf("version %+v", v)
	}
	if !slices.Equal(v.Hash, f.sumOf(asset)) {
		t.Error("the hash is not the file's")
	}
	if len(v.Checklist) != len(originalPoints) {
		t.Errorf("checklist %v", v.Checklist)
	}
	for _, p := range originalPoints {
		if !v.Checklist[p] {
			t.Errorf("point %s is not ticked", p)
		}
	}
	if v.ConfirmedBy == nil || *v.ConfirmedBy != f.owner || v.ConfirmedAt == nil || !v.ConfirmedAt.Equal(t0) || v.ConfirmedVia == nil || *v.ConfirmedVia != "in_app" {
		t.Errorf("confirmation %v %v %v", v.ConfirmedBy, v.ConfirmedAt, v.ConfirmedVia)
	}
	if p := f.photoPointer(item); p == nil || *p != v.ID {
		t.Errorf("pointer %v", p)
	}
	if n := f.n(`SELECT count(*) FROM approvals WHERE target_type = 'photo_version' AND target_id = $1 AND target_content_sha256 = $2
		AND approver_user_id = $3 AND approver_capacity = 'restaurant_approver' AND channel = 'in_app_save_and_approve'
		AND change_request_id IS NULL AND approved_at = $4`, v.ID, v.Hash, f.owner, t0); n != 1 {
		t.Errorf("%d approval rows", n)
	}
	shown := f.shown(item)
	if shown == nil || shown.ID != v.ID || shown.Item != item || shown.State != "approved" || shown.Comment != nil || !slices.Equal(shown.SHA256[:], v.Hash) {
		t.Errorf("shown %+v", shown)
	}
	created := f.events("photo_version.created", v.ID)
	if len(created) != 1 || created[0]["version_no"] != float64(1) || created[0]["source"] != "restaurant_original" ||
		created[0]["source_asset_id"] != asset.String() || created[0]["edited_asset_id"] != nil {
		t.Errorf("photo_version.created %v", created)
	}
	checked := f.events("photo_version.integrity_checklist_completed", v.ID)
	if len(checked) != 1 || len(checked[0]["checklist"].(map[string]any)) != len(originalPoints) {
		t.Errorf("checklist events %v", checked)
	}
	approved := f.events("approval.recorded", v.ID)
	if len(approved) != 1 || approved[0]["target_type"] != "photo_version" || approved[0]["approver_capacity"] != "restaurant_approver" {
		t.Errorf("approval.recorded %v", approved)
	}
	if n := f.n(`SELECT count(*) FROM team_changes`); n != 0 {
		t.Errorf("%d notices for the Owner's own photo", n)
	}
}

func TestTeamPhotoWaitsDuringOnboarding(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	terms := teamTerms()
	terms.Confirmed = false // the restaurant's approval confirms it
	if err := f.byTeam(terms, nil, adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	got := f.photos(item)
	if len(got) != 1 || got[0].State != "waiting" {
		t.Fatalf("versions %+v", got)
	}
	v := got[0]
	if v.ConfirmedBy != nil || v.ConfirmedAt != nil || v.ConfirmedVia != nil {
		t.Errorf("a waiting photo is confirmed: %v %v", v.ConfirmedBy, v.ConfirmedVia)
	}
	if f.photoPointer(item) != nil {
		t.Error("the item points at a waiting photo")
	}
	if n := f.n(`SELECT count(*) FROM approvals WHERE target_id = $1`, v.ID); n != 0 {
		t.Errorf("%d approval rows", n)
	}
	if n := f.n(`SELECT count(*) FROM team_changes`); n != 0 {
		t.Errorf("%d notices during onboarding", n)
	}
	if shown := f.shown(item); shown == nil || shown.ID != v.ID || shown.State != "waiting" {
		t.Errorf("shown %+v", shown)
	}
}

func TestTeamPhotoAfterOnboardingNeedsRequest(t *testing.T) {
	f := newApFx(t)
	dosa, _ := f.listed()
	idli, _ := f.listed()
	f.baseline(dosa, plain)
	f.baseline(idli, content.ItemContent{NameEN: "Idli"})
	f.endOnboarding()
	first, second := f.photoAsset(), f.photoAsset()
	err := f.byTeam(teamTerms(), nil, adds(dosa, nil, first), adds(idli, nil, second))
	wantApp(t, "without a request", err, apperr.Conflict, "change_request_required")
	f.nothingSaved("without a request", dosa, idli)

	queue, err := notify.NewReviewQueue(f.d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	request := f.asked()
	if err := f.save1(photoSave{by: f.admin, internal: true, request: request, notify: queue, terms: teamTerms()},
		adds(dosa, nil, first), adds(idli, nil, second)); err != nil {
		t.Fatal(err)
	}
	for _, item := range []uuid.UUID{dosa, idli} {
		got := f.photos(item)
		if len(got) != 1 || got[0].State != "approved" {
			t.Fatalf("versions %+v", got)
		}
		v := got[0]
		if v.ConfirmedVia == nil || *v.ConfirmedVia != "change_request" || v.ConfirmedBy == nil || *v.ConfirmedBy != f.admin {
			t.Errorf("confirmation %v %v", v.ConfirmedBy, v.ConfirmedVia)
		}
		if p := f.photoPointer(item); p == nil || *p != v.ID {
			t.Errorf("pointer %v", p)
		}
		if n := f.n(`SELECT count(*) FROM approvals WHERE target_id = $1 AND target_type = 'photo_version'
			AND approver_capacity = 'menuly_on_request' AND change_request_id = $2`, v.ID, *request); n != 1 {
			t.Errorf("%d approval rows on the request", n)
		}
		if n := f.n(`SELECT count(*) FROM team_changes WHERE kind = 'photo' AND subject_type = 'item' AND subject_id = $1
			AND change_request_id = $2 AND made_by = $3`, item, *request, f.admin); n != 1 {
			t.Errorf("%d notices for the dish", n)
		}
	}
	if n := f.n(`SELECT count(*) FROM team_changes`); n != 2 {
		t.Errorf("%d notices, want one per dish", n)
	}
	if n := f.n(`SELECT count(*) FROM river.river_job WHERE kind = $1`, notify.TeamChangesEmailKind); n != 1 {
		t.Errorf("%d email jobs, want 1", n)
	}

	sender := &recorder{}
	worker := &notify.TeamChangesEmailWorker{ReviewMailer: notify.ReviewMailer{Pool: f.d.Pools.Platform, Sender: sender,
		Domain: hxDomain, Logger: logging.New(&strings.Builder{}, "test", "v1")}}
	ctx := audit.WithSource(context.Background(), "worker")
	if err := worker.Work(ctx, &river.Job[notify.TeamChangesEmailArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: notify.TeamChangesEmailKind},
		Args: notify.TeamChangesEmailArgs{RestaurantID: f.a, Window: t0}}); err != nil {
		t.Fatal(err)
	}
	if len(sender.msgs) != 1 {
		t.Fatalf("%d emails", len(sender.msgs))
	}
	body := sender.msgs[0].Text
	for _, want := range []string{"Masala Dosa: photo changed", "Idli: photo changed"} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in:\n%s", want, body)
		}
	}
	// No link to a picture: only the dashboard's, which needs the login.
	for _, never := range []string{"media/", "X-Amz", "photo-versions", first.String(), second.String()} {
		if strings.Contains(body, never) {
			t.Errorf("%q in the email:\n%s", never, body)
		}
	}
}

func TestReplaceKeepsTheOldVersion(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	old, next := f.photoAsset(), f.photoAsset()
	if err := f.byOwner(adds(item, nil, old)); err != nil {
		t.Fatal(err)
	}
	first := f.photos(item)[0]
	if err := f.byOwner(adds(item, &first.ID, next)); err != nil {
		t.Fatal(err)
	}
	got := f.photos(item)
	if len(got) != 2 || got[0].State != "superseded" || got[1].State != "approved" || got[1].No != 2 || got[0].SourceAsset != old || got[1].SourceAsset != next {
		t.Fatalf("versions %+v", got)
	}
	if got[0].ConfirmedVia == nil {
		t.Error("the old version lost its confirmation")
	}
	if p := f.photoPointer(item); p == nil || *p != got[1].ID {
		t.Errorf("pointer %v", p)
	}
	if n := f.n(`SELECT count(*) FROM media_assets WHERE id = ANY($1) AND deleted_at IS NULL`, []uuid.UUID{old, next}); n != 2 {
		t.Errorf("%d files kept", n)
	}
}

func TestRemovePhoto(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	f.baseline(item, plain)
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	first := f.photos(item)[0]
	f.endOnboarding()
	err := f.byTeam(content.PhotoTerms{}, nil, removes(item, &first.ID))
	wantApp(t, "a removal by the team without a request", err, apperr.Conflict, "change_request_required")

	request := f.asked()
	if err := f.byTeam(content.PhotoTerms{}, request, removes(item, &first.ID)); err != nil {
		t.Fatal(err)
	}
	if got := f.states(item); !slices.Equal(got, []string{"superseded"}) {
		t.Errorf("states %v", got)
	}
	if f.photoPointer(item) != nil || f.shown(item) != nil {
		t.Error("the dish still has a photo")
	}
	if n := f.n(`SELECT count(*) FROM media_assets WHERE id = $1 AND deleted_at IS NULL`, first.SourceAsset); n != 1 {
		t.Error("the file is gone")
	}
	removed := f.events("photo_version.removed", first.ID)
	if len(removed) != 1 || removed[0]["item_id"] != item.String() {
		t.Errorf("photo_version.removed %v", removed)
	}
	if n := f.n(`SELECT count(*) FROM team_changes WHERE kind = 'photo' AND subject_id = $1`, item); n != 1 {
		t.Errorf("%d notices", n)
	}
	// A dish without a photo has nothing to remove.
	if err := f.byOwner(removes(item, nil)); err != nil {
		t.Errorf("removing nothing: %v", err)
	}
	if n := f.n(`SELECT count(*) FROM audit_logs WHERE event_name = 'photo_version.removed'`); n != 1 {
		t.Errorf("%d removal events", n)
	}
}

// TestTeamPhotoNeedsTheRecordedRequest: a gate that asked for no request, as
// the one of a hide, does not let the team change or remove a photo (D-144).
func TestTeamPhotoNeedsTheRecordedRequest(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	f.baseline(item, plain)
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	first := f.photos(item)[0]
	f.endOnboarding()
	for _, c := range []struct {
		name   string
		change content.PhotoChange
	}{
		{"a change", adds(item, &first.ID, f.photoAsset())},
		{"a removal", removes(item, &first.ID)},
	} {
		err := f.save1(photoSave{by: f.admin, internal: true, terms: teamTerms(), hide: true}, c.change)
		if err == nil || !strings.Contains(err.Error(), "needs a recorded request") {
			t.Errorf("%s through a hide: %v", c.name, err)
		}
	}
	if got := f.states(item); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("states %v", got)
	}
	if n := f.n(`SELECT count(*) FROM team_changes`); n != 0 {
		t.Errorf("%d notices", n)
	}
}

// twoVersions gives a dish an approved photo (the Owner's) and a waiting one
// (the team's, during onboarding) and returns both.
func (f *apFx) twoVersions() (uuid.UUID, versionRec, versionRec) {
	f.t.Helper()
	item, _ := f.listed()
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		f.t.Fatal(err)
	}
	approved := f.photos(item)[0]
	if err := f.byTeam(teamTerms(), nil, adds(item, &approved.ID, f.photoAsset())); err != nil {
		f.t.Fatal(err)
	}
	got := f.photos(item)
	if got[0].State != "approved" || got[1].State != "waiting" {
		f.t.Fatalf("versions %v", f.states(item))
	}
	return item, got[0], got[1]
}

func TestRemoveAndReplaceWithTwoVersions(t *testing.T) {
	t.Run("remove leaves none", func(t *testing.T) {
		f := newApFx(t)
		item, _, waiting := f.twoVersions()
		if err := f.byOwner(removes(item, &waiting.ID)); err != nil {
			t.Fatal(err)
		}
		if got := f.states(item); !slices.Equal(got, []string{"superseded", "superseded"}) {
			t.Errorf("states %v", got)
		}
		if f.photoPointer(item) != nil || f.shown(item) != nil {
			t.Error("the dish still has a photo")
		}
	})
	t.Run("the team's remove during onboarding leaves the approved one", func(t *testing.T) {
		for _, open := range []string{"waiting", "changes_requested"} {
			f := newApFx(t)
			item, approved, theirs := f.twoVersions()
			f.exec(`UPDATE photo_versions SET state = $2 WHERE id = $1`, theirs.ID, open)
			if err := f.byTeam(content.PhotoTerms{}, nil, removes(item, &theirs.ID)); err != nil {
				t.Fatal(err)
			}
			if got := f.states(item); !slices.Equal(got, []string{"approved", "superseded"}) {
				t.Errorf("%s: states %v", open, got)
			}
			if p := f.photoPointer(item); p == nil || *p != approved.ID {
				t.Errorf("%s: pointer %v, want the approved photo", open, p)
			}
			if shown := f.shown(item); shown == nil || shown.ID != approved.ID {
				t.Errorf("%s: shown %+v, want the approved photo", open, shown)
			}
			if e := f.events("photo_version.removed", theirs.ID); len(e) != 1 {
				t.Errorf("%s: photo_version.removed %v", open, e)
			}
			// The original is back, so the dish takes no AI image (D-99).
			wantPhotoConflict(t, "an AI image over the original", f.byTeam(aiTerms(), nil, adds(item, &approved.ID, f.photoAsset())),
				"photo_original_exists", "photos[0].item_id")
		}
	})
	t.Run("the team's remove without a photo of its own takes the approved one", func(t *testing.T) {
		f := newApFx(t)
		item, _ := f.listed()
		if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
			t.Fatal(err)
		}
		if err := f.byTeam(content.PhotoTerms{}, nil, removes(item, &f.photos(item)[0].ID)); err != nil {
			t.Fatal(err)
		}
		if f.photoPointer(item) != nil || f.shown(item) != nil {
			t.Error("the dish still has a photo")
		}
	})
	t.Run("an Owner's new photo leaves only itself", func(t *testing.T) {
		f := newApFx(t)
		item, _, waiting := f.twoVersions()
		if err := f.byOwner(adds(item, &waiting.ID, f.photoAsset())); err != nil {
			t.Fatal(err)
		}
		if got := f.states(item); !slices.Equal(got, []string{"superseded", "superseded", "approved"}) {
			t.Errorf("states %v", got)
		}
		if p := f.photoPointer(item); p == nil || *p != f.photos(item)[2].ID {
			t.Errorf("pointer %v", p)
		}
	})
	t.Run("a team's new photo replaces only the waiting one", func(t *testing.T) {
		f := newApFx(t)
		item, approved, waiting := f.twoVersions()
		if err := f.byTeam(teamTerms(), nil, adds(item, &waiting.ID, f.photoAsset())); err != nil {
			t.Fatal(err)
		}
		if got := f.states(item); !slices.Equal(got, []string{"approved", "superseded", "waiting"}) {
			t.Errorf("states %v", got)
		}
		if p := f.photoPointer(item); p == nil || *p != approved.ID {
			t.Errorf("pointer %v", p)
		}
		if shown := f.shown(item); shown == nil || shown.ID != f.photos(item)[2].ID {
			t.Errorf("shown %+v", shown)
		}
	})
}

// TestApprovedPhotoPointerRule: the database keeps the pointer on an approved
// photo of the same dish, whoever writes it.
func TestApprovedPhotoPointerRule(t *testing.T) {
	f := newApFx(t)
	item, _, waiting := f.twoVersions()
	other, _ := f.listed()
	if err := f.byOwner(adds(other, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	others := f.photos(other)[0]
	point := func(version uuid.UUID) error {
		return f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_photo_version_id = $2 WHERE id = $1`, item, version)
			return err
		})
	}
	for name, version := range map[string]uuid.UUID{"another dish's": others.ID, "a waiting one": waiting.ID} {
		if err := point(version); err == nil || !strings.Contains(err.Error(), "approved_photo_rule") {
			t.Errorf("%s: %v, want approved_photo_rule", name, err)
		}
	}
	approved := f.photos(item)[0]
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE photo_versions SET state = 'superseded' WHERE id = $1`, approved.ID)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "approved_photo_rule") {
		t.Errorf("superseding the photo the dish points at: %v", err)
	}
}

func TestPhotoChangedMeanwhile(t *testing.T) {
	f := newApFx(t)
	var items []uuid.UUID
	for range 3 {
		item, _ := f.listed()
		items = append(items, item)
	}
	if err := f.byOwner(adds(items[1], nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	current := f.photos(items[1])[0]
	gone := uuid.New()
	for name, replaces := range map[string]*uuid.UUID{"saw no photo": nil, "saw another one": &gone} {
		err := f.byOwner(adds(items[1], replaces, f.photoAsset()))
		wantPhotoConflict(t, name, err, "photo_changed", "photos[0].replaces")
	}
	wantPhotoConflict(t, "a photo that is not there", f.byOwner(adds(items[0], &current.ID, f.photoAsset())), "photo_changed", "photos[0].replaces")
	wantPhotoConflict(t, "a removal", f.byOwner(removes(items[1], nil)), "photo_changed", "photos[0].replaces")

	err := f.byOwner(adds(items[0], nil, f.photoAsset()), adds(items[1], nil, f.photoAsset()), adds(items[2], nil, f.photoAsset()))
	wantPhotoConflict(t, "one stale of three", err, "photo_changed", "photos[1].replaces")
	if fields := fieldsOf(err); len(fields) != 1 {
		t.Errorf("fields %v", fields)
	}
	f.nothingSaved("one stale of three", items[0], items[2])
	if got := f.states(items[1]); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("states %v", got)
	}
}

func TestSameDishTwice(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	other, _ := f.listed()
	err := f.byOwner(adds(item, nil, f.photoAsset()), adds(item, nil, f.photoAsset()))
	wantField(t, "the same dish twice", err, "photos[1].item_id", "duplicate")
	if fields := fieldsOf(err); len(fields) != 1 {
		t.Errorf("fields %v", fields)
	}
	f.nothingSaved("the same dish twice", item)

	wantField(t, "no photo at all", f.byOwner(), "photos", "required")
	many := make([]content.PhotoChange, content.MaxPhotos+1)
	for i := range many {
		many[i] = adds(uuid.New(), nil, f.photoAsset())
	}
	wantField(t, "too many", f.byOwner(many...), "photos", "too_many")
	f.nothingSaved("too many", other)
}

func TestTermsRequired(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	change := adds(item, nil, f.photoAsset())
	without := func(terms content.PhotoTerms, point string) content.PhotoTerms {
		list := ticked(originalPoints)
		if terms.Source == content.SourceAIGenerated {
			list = ticked(aiPoints)
		}
		delete(list, point)
		terms.Checklist = list
		return terms
	}
	untrue := teamTerms()
	untrue.Checklist = ticked(originalPoints)
	untrue.Checklist["no_portion_change"] = false
	wrongList := teamTerms()
	wrongList.Checklist = ticked(aiPoints)
	noSource := teamTerms()
	noSource.Source = ""
	strange := teamTerms()
	strange.Source = "menuly_original" // not in this phase (D-182)
	for name, c := range map[string]struct {
		s     photoSave
		field string
		code  string
	}{
		"restaurant without the tick": {photoSave{by: f.owner}, "confirmed", "required"},
		"team without a source":       {photoSave{by: f.admin, internal: true, terms: noSource}, "source", "required"},
		"team with a strange source":  {photoSave{by: f.admin, internal: true, terms: strange}, "source", "invalid"},
		"no checklist":                {photoSave{by: f.admin, internal: true, terms: content.PhotoTerms{Source: content.SourceRestaurantOriginal}}, "checklist", "incomplete"},
		"a missing point":             {photoSave{by: f.admin, internal: true, terms: without(teamTerms(), "actual_dish")}, "checklist", "incomplete"},
		"a false point":               {photoSave{by: f.admin, internal: true, terms: untrue}, "checklist", "incomplete"},
		"the AI points":               {photoSave{by: f.admin, internal: true, terms: wrongList}, "checklist", "incomplete"},
		"a missing AI point":          {photoSave{by: f.admin, internal: true, terms: without(aiTerms(), "resembles_actual_dish")}, "checklist", "incomplete"},
	} {
		wantField(t, name, f.save1(c.s, change), c.field, c.code)
	}
	f.nothingSaved("refused", item)

	// A removal needs none, from either side.
	if err := f.byOwner(change); err != nil {
		t.Fatal(err)
	}
	current := f.photos(item)[0]
	if err := f.save1(photoSave{by: f.owner}, removes(item, &current.ID)); err != nil {
		t.Errorf("the restaurant's removal without the tick: %v", err)
	}
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	current = f.photos(item)[1]
	if err := f.byTeam(content.PhotoTerms{}, nil, removes(item, &current.ID)); err != nil {
		t.Errorf("the team's removal without terms: %v", err)
	}

	// After onboarding the restaurant's rights are ticked for its own photos;
	// an AI image has none.
	f.endOnboarding()
	request := f.asked()
	noRights := teamTerms()
	noRights.Confirmed = false
	wantField(t, "no rights tick after onboarding", f.byTeam(noRights, request, adds(item, nil, f.photoAsset())), "confirmed", "required")
	if err := f.byTeam(aiTerms(), request, adds(item, nil, f.photoAsset())); err != nil {
		t.Errorf("an AI image without the rights tick: %v", err)
	}
}

func TestRestaurantCannotSendASource(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	for _, source := range []string{content.SourceAIGenerated, content.SourceRestaurantOriginal} {
		terms := ownerTerms()
		terms.Source = source
		wantField(t, source, f.save1(photoSave{by: f.owner, terms: terms}, adds(item, nil, f.photoAsset())), "source", "not_allowed")
	}
	terms := ownerTerms()
	terms.Checklist = ticked(aiPoints)
	wantField(t, "a checklist", f.save1(photoSave{by: f.owner, terms: terms}, adds(item, nil, f.photoAsset())), "checklist", "not_allowed")
	asset := f.photoAsset()
	change := adds(item, nil, asset)
	change.Original = &asset
	wantField(t, "a photo as received", f.byOwner(change), "photos[0].original_asset_id", "not_allowed")
	f.nothingSaved("refused", item)
}

func TestAIImageOnlyWithoutOriginal(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	other, _ := f.listed()
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	original := f.photos(item)[0]
	err := f.byTeam(aiTerms(), nil, adds(other, nil, f.photoAsset()), adds(item, &original.ID, f.photoAsset()))
	wantPhotoConflict(t, "over an original", err, "photo_original_exists", "photos[1].item_id")
	f.nothingSaved("over an original", other)

	// Over an AI image, and an original replaces an AI image.
	if err := f.byTeam(aiTerms(), nil, adds(other, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	ai := f.photos(other)[0]
	if err := f.byTeam(aiTerms(), nil, adds(other, &ai.ID, f.photoAsset())); err != nil {
		t.Errorf("an AI image over an AI image: %v", err)
	}
	ai = f.photos(other)[1]
	if ai.Source != "ai_generated" || len(ai.Checklist) != len(aiPoints) {
		t.Errorf("AI version %+v", ai)
	}
	if err := f.byOwner(adds(other, &ai.ID, f.photoAsset())); err != nil {
		t.Errorf("an original over an AI image: %v", err)
	}
	if got := f.states(other); !slices.Equal(got, []string{"superseded", "superseded", "approved"}) {
		t.Errorf("states %v", got)
	}
}

func TestEditedPhotoKeepsBothFiles(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	received, edited := f.photoAsset(), f.photoAsset()
	change := adds(item, nil, edited)
	change.Original = &received
	if err := f.byTeam(teamTerms(), nil, change); err != nil {
		t.Fatal(err)
	}
	v := f.photos(item)[0]
	if v.SourceAsset != received || v.Edited == nil || *v.Edited != edited || !slices.Equal(v.Hash, f.sumOf(edited)) {
		t.Errorf("version %+v", v)
	}
	created := f.events("photo_version.created", v.ID)
	if len(created) != 1 || created[0]["source_asset_id"] != received.String() || created[0]["edited_asset_id"] != edited.String() {
		t.Errorf("photo_version.created %v", created)
	}
}

// TestEditedPhotoIsAnotherFile: the file as received and the edited one are two
// files; one sent as both is not an edit.
func TestEditedPhotoIsAnotherFile(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	asset := f.photoAsset()
	change := adds(item, nil, asset)
	change.Original = &asset
	wantField(t, "one file as both", f.byTeam(teamTerms(), nil, change), "photos[0].original_asset_id", "duplicate")
	f.nothingSaved("one file as both", item)
}

func TestPhotoMustBeChecked(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	for name, asset := range map[string]uuid.UUID{
		"pending":            f.asset(f.a, "dish_photo", "pending"),
		"refused":            f.asset(f.a, "dish_photo", "rejected"),
		"a screenshot":       f.asset(f.a, "change_request_proof", "valid"),
		"a menu page":        f.asset(f.a, "menu_source", "valid"),
		"another restaurant": f.asset(f.b, "dish_photo", "valid"),
		"unknown":            uuid.New(),
		"the zero ID":        uuid.Nil,
	} {
		wantField(t, name, f.byOwner(adds(item, nil, asset)), "photos[0].asset_id", "not_ready")
		change := adds(item, nil, f.photoAsset())
		change.Original = &asset
		wantField(t, name+" as received", f.byTeam(teamTerms(), nil, change), "photos[0].original_asset_id", "not_ready")
	}
	f.nothingSaved("refused", item)
}

func TestArchivedDishTakesNoPhoto(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	gone, _ := f.listed()
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, gone)
	err := f.byOwner(adds(item, nil, f.photoAsset()), adds(gone, nil, f.photoAsset()))
	wantField(t, "an archived dish", err, "photos[1].item_id", "item_unknown")
	wantField(t, "an unknown dish", f.byOwner(adds(uuid.New(), nil, f.photoAsset())), "photos[0].item_id", "item_unknown")
	f.nothingSaved("refused", item, gone)
	if f.shown(gone) != nil {
		t.Error("an archived dish shows a photo")
	}
}

// waitingInApproval puts a waiting photo of the team on a dish and a sent
// onboarding approval that holds it: Task 6 adds the send, so the rows are made
// here.
func waitingInApproval(t *testing.T, f *apFx, item uuid.UUID) (versionRec, uuid.UUID) {
	t.Helper()
	if err := f.byTeam(teamTerms(), nil, adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	v := f.photos(item)[len(f.photos(item))-1]
	request := uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, created_by, state, kind, sent_at, target_count, pending_count)
		VALUES ($1, $2, 'Menu', $3, 'sent_to_owner', 'onboarding', $4, 1, 1)`, request, f.a, f.admin, t0)
	f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'photo_version', $4, $5)`, uuid.New(), f.a, request, v.ID, v.Hash)
	return v, request
}

// targetAndCounts is the decision of the request's one target and its counts.
func targetAndCounts(t *testing.T, f *apFx, request uuid.UUID) (string, string) {
	t.Helper()
	var decision, state string
	var pending, archived int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT t.decision, r.state, r.pending_count, r.archived_count
		FROM review_targets t JOIN review_requests r ON r.id = t.review_request_id WHERE r.id = $1`, request).
		Scan(&decision, &state, &pending, &archived); err != nil {
		t.Fatal(err)
	}
	return decision, fmt.Sprintf("%s %d pending %d set aside", state, pending, archived)
}

// TestPhotoSaveSetsWaitingTargetAside: a photo that replaces or removes a
// waiting one takes it out of the sent approval (decision replaced).
func TestPhotoSaveSetsWaitingTargetAside(t *testing.T) {
	for name, change := range map[string]func(f *apFx, item uuid.UUID, v versionRec) content.PhotoChange{
		"replaced": func(f *apFx, item uuid.UUID, v versionRec) content.PhotoChange {
			return adds(item, &v.ID, f.photoAsset())
		},
		"removed": func(_ *apFx, item uuid.UUID, v versionRec) content.PhotoChange { return removes(item, &v.ID) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newApFx(t)
			item, _ := f.listed()
			v, request := waitingInApproval(t, f, item)
			if err := f.byOwner(change(f, item, v)); err != nil {
				t.Fatal(err)
			}
			decision, counts := targetAndCounts(t, f, request)
			if decision != "replaced" || counts != "sent_to_owner 0 pending 1 set aside" {
				t.Errorf("target %s, request %s", decision, counts)
			}
			if f.states(item)[0] != "superseded" {
				t.Errorf("states %v", f.states(item))
			}
		})
	}
}

// TestArchiveSetsPhotoTargetAside: the archive of the dish takes its waiting
// photo out of the sent approval.
func TestArchiveSetsPhotoTargetAside(t *testing.T) {
	o := newOb(t)
	f := o.apFx
	item := o.dish(o.admin, obContent("Idli"))
	_, request := waitingInApproval(t, f, item)
	var version int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT version FROM menu_items WHERE id = $1`, item).Scan(&version); err != nil {
		t.Fatal(err)
	}
	// The team cannot change a menu that waits, so the Owner archives.
	o.ok(o.owner, http.MethodPost, o.app("/items/"+item.String()+"/archive"), map[string]any{"version": version}, http.StatusNoContent)
	decision, counts := targetAndCounts(t, f, request)
	if decision != "item_archived" || counts != "sent_to_owner 0 pending 1 set aside" {
		t.Errorf("target %s, request %s", decision, counts)
	}
}

func TestTwoSavesAtOnce(t *testing.T) {
	for _, have := range []bool{false, true} {
		t.Run(fmt.Sprintf("with a photo %t", have), func(t *testing.T) {
			f := newApFx(t)
			item, _ := f.listed()
			var replaces *uuid.UUID
			want := []string{"approved"}
			if have {
				if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
					t.Fatal(err)
				}
				replaces, want = &f.photos(item)[0].ID, []string{"superseded", "approved"}
			}
			const n = 6
			assets := make([]uuid.UUID, n)
			for i := range assets {
				assets[i] = f.photoAsset()
			}
			errs := make([]error, n)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i := range n {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					by := f.owner
					if i%2 == 1 {
						by = f.manager
					}
					errs[i] = f.save1(photoSave{by: by, terms: ownerTerms()}, adds(item, replaces, assets[i]))
				}()
			}
			close(start)
			wg.Wait()
			won := 0
			for i, err := range errs {
				if err == nil {
					won++
					continue
				}
				wantPhotoConflict(t, fmt.Sprintf("save %d", i), err, "photo_changed", "photos[0].replaces")
			}
			if won != 1 {
				t.Errorf("%d saves won, want 1", won)
			}
			if got := f.states(item); !slices.Equal(got, want) {
				t.Errorf("states %v, want %v", got, want)
			}
		})
	}
}

// TestTwoSavesOfTwoDishesAtOnce: two saves that name the same two dishes in
// opposite order do not wait for each other; one wins and the other is told the
// photos changed.
func TestTwoSavesOfTwoDishesAtOnce(t *testing.T) {
	f := newApFx(t)
	for round := range 8 {
		dosa, _ := f.listed()
		idli, _ := f.listed()
		saves := [2][]content.PhotoChange{
			{adds(dosa, nil, f.photoAsset()), adds(idli, nil, f.photoAsset())},
			{adds(idli, nil, f.photoAsset()), adds(dosa, nil, f.photoAsset())},
		}
		var errs [2]error
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, by := range []uuid.UUID{f.owner, f.manager} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = f.save1(photoSave{by: by, terms: ownerTerms()}, saves[i]...)
			}()
		}
		close(start)
		wg.Wait()
		won := 0
		for i, err := range errs {
			if err == nil {
				won++
				continue
			}
			wantPhotoConflict(t, fmt.Sprintf("round %d, save %d", round, i), err, "photo_changed", "photos[0].replaces")
		}
		if won != 1 {
			t.Fatalf("round %d: %d saves won, want 1", round, won)
		}
		for _, item := range []uuid.UUID{dosa, idli} {
			if got := f.states(item); !slices.Equal(got, []string{"approved"}) {
				t.Errorf("round %d: states %v", round, got)
			}
		}
	}
}

func TestPhotoVersionsIsolated(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	mine := f.photos(item)[0]
	// Restaurant B sees nothing of A's and changes nothing.
	err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
		for _, rid := range []uuid.UUID{f.a, f.b} {
			got, err := content.ShownPhotos(ctx, tx, rid)
			if err != nil {
				return err
			}
			if len(got) != 0 {
				return fmt.Errorf("shown photos of %s from B: %v", rid, got)
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM photo_versions`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("B reads %d versions", n)
		}
		tag, err := tx.Exec(ctx, `UPDATE photo_versions SET state = 'superseded' WHERE id = $1`, mine.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return fmt.Errorf("B changed %d rows", tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	err = f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id, content_sha256,
			integrity_checklist, state, created_by) VALUES ($1, $2, $3, 9, 'ai_generated', $4, $5, '{}', 'waiting', $6)`,
			uuid.New(), f.a, item, mine.SourceAsset, mine.Hash, f.owner)
		return err
	})
	if err == nil {
		t.Error("B inserted a version of A")
	}
	// A dish of A is unknown in B's transaction.
	theirs := f.asset(f.b, "dish_photo", "valid")
	wantField(t, "A's dish from B", f.save1(photoSave{by: f.foreign, rid: f.b, terms: ownerTerms()}, adds(item, &mine.ID, theirs)),
		"photos[0].item_id", "item_unknown")
	if got := f.states(item); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("states %v", got)
	}
}

// TestPhotoVersionFrozen: the database lets only the state, the comment and,
// once, the confirmation of a version change.
func TestPhotoVersionFrozen(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	if err := f.byTeam(teamTerms(), nil, adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	v := f.photos(item)[0]
	other, _ := f.listed()
	set := func(sql string, args ...any) error {
		return f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE photo_versions SET "+sql+" WHERE id = $1", append([]any{v.ID}, args...)...)
			return err
		})
	}
	for name, c := range map[string]struct {
		sql string
		arg any
	}{
		"item":         {"item_id = $2", other},
		"number":       {"version_no = $2", 7},
		"source":       {"source = $2", "ai_generated"},
		"source file":  {"source_asset_id = $2", f.photoAsset()},
		"edited file":  {"edited_asset_id = $2", f.photoAsset()},
		"hash":         {"content_sha256 = $2", make([]byte, 32)},
		"checklist":    {"integrity_checklist = $2", map[string]bool{"actual_dish": false}},
		"who made it":  {"created_by = $2", f.owner},
		"when it was":  {"created_at = $2", t0.Add(time.Hour)},
		"a new row ID": {"id = $2", uuid.New()},
	} {
		if err := set(c.sql, c.arg); err == nil || !strings.Contains(err.Error(), "photo_version_frozen") {
			t.Errorf("%s: %v, want photo_version_frozen", name, err)
		}
	}
	// A confirmation is set whole, once.
	if err := set("confirmed_by = $2", f.owner); err == nil {
		t.Error("a half confirmation was stored")
	}
	if err := set("state = 'approved'"); err == nil {
		t.Error("an approved version without a confirmation")
	}
	if err := set("state = 'changes_requested', review_comment = $2", "Not our dish"); err != nil {
		t.Errorf("state and comment: %v", err)
	}
	if err := set("confirmed_by = $2, confirmed_at = now(), confirmed_via = 'onboarding_approval'", f.owner); err != nil {
		t.Errorf("the confirmation: %v", err)
	}
	for name, c := range map[string]struct {
		sql string
		arg any
	}{
		"who":     {"confirmed_by = $2", f.manager},
		"when":    {"confirmed_at = $2", t0},
		"how":     {"confirmed_via = $2", "in_app"},
		"cleared": {"confirmed_by = $2, confirmed_at = NULL, confirmed_via = NULL", nil},
	} {
		if err := set(c.sql, c.arg); err == nil || !strings.Contains(err.Error(), "photo_version_frozen") {
			t.Errorf("confirmation %s: %v, want photo_version_frozen", name, err)
		}
	}
	if err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM photo_versions WHERE id = $1`, v.ID)
		return err
	}); err == nil {
		t.Error("a version was deleted")
	}
}

// TestApprovedPhotoRuleUnderConcurrentSupersede: one transaction points a dish
// at an approved photo while another supersedes that photo, as
// TestApprovedRevisionRuleUnderConcurrentSupersede for texts. The deferred
// rule's FOR SHARE locks let at most one of them commit.
func TestApprovedPhotoRuleUnderConcurrentSupersede(t *testing.T) {
	f := newApFx(t)
	item, _ := f.listed()
	if err := f.byOwner(adds(item, nil, f.photoAsset())); err != nil {
		t.Fatal(err)
	}
	version := f.photos(item)[0].ID
	f.exec(`UPDATE menu_items SET approved_photo_version_id = NULL WHERE id = $1`, item)

	pointed, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeRelease() // a failed test must not leave the transaction open
	pointDone := make(chan error, 1)
	go func() {
		pointDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE menu_items SET approved_photo_version_id = $1 WHERE id = $2`, version, item); err != nil {
				return err
			}
			close(pointed)
			<-release
			return nil
		})
	}()
	select {
	case <-pointed:
	case err := <-pointDone:
		t.Fatalf("the pointer update failed: %v", err)
	}

	supersedeDone := make(chan error, 1)
	go func() {
		supersedeDone <- f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE photo_versions SET state = 'superseded' WHERE id = $1`, version)
			return err
		})
	}()
	f.waitBlocked("commit", supersedeDone)

	closeRelease()
	errs := []error{<-pointDone, <-supersedeDone}
	if errs[0] != nil && errs[1] != nil {
		t.Logf("both transactions failed: %v; %v", errs[0], errs[1])
	}
	var ok bool
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT i.approved_photo_version_id IS NULL OR r.state = 'approved'
		FROM menu_items i JOIN photo_versions r ON r.item_id = i.id AND r.id = $2 WHERE i.id = $1`, item, version).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Errorf("the item points at a photo that is no longer approved (errors: %v; %v)", errs[0], errs[1])
	}
	if errs[0] == nil && errs[1] == nil {
		t.Error("both transactions committed")
	}
	refused := false
	for _, err := range errs {
		if err != nil && (wfState(err) == "40P01" || strings.Contains(err.Error(), "approved_photo_rule")) {
			refused = true
		}
	}
	if !refused {
		t.Errorf("neither error is a deadlock (40P01) or approved_photo_rule: %v; %v", errs[0], errs[1])
	}
}

// TestPhotoTablesGrants: the API writes the photo versions and only reads the
// small pictures; the worker writes the small pictures and only reads the
// versions, to make the public menu (migration 00059).
func TestPhotoTablesGrants(t *testing.T) {
	f := newApFx(t)
	for table, roles := range map[string]map[string]string{ // role -> privileges held, and no others
		"photo_versions":   {"app_tenant": "SELECT INSERT UPDATE", "app_platform": "SELECT", "app_readonly": "SELECT", "app_public": ""},
		"media_renditions": {"app_tenant": "SELECT", "app_platform": "SELECT INSERT", "app_readonly": "SELECT", "app_public": ""},
	} {
		for role, held := range roles {
			for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
				var ok bool
				if err := f.d.Admin.QueryRow(context.Background(), `SELECT has_table_privilege($1, $2, $3)`, role, table, priv).Scan(&ok); err != nil {
					t.Fatal(err)
				}
				if want := strings.Contains(held, priv); ok != want {
					t.Errorf("%s %s on %s: held %v, want %v", role, priv, table, ok, want)
				}
			}
		}
	}
}
