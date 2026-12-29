package content_test

// The photos in the onboarding approval (Photos plan, design notes 3, 5 and 6):
// the team's waiting photos are sent with the menu, the restaurant approves
// them with a tick or sends one back with a comment.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// teamPhoto puts a waiting photo of the team on the dish and returns its
// version.
func (o *obFx) teamPhoto(item uuid.UUID) versionRec {
	o.t.Helper()
	var replaces *uuid.UUID
	if p := o.shown(item); p != nil {
		replaces = &p.ID
	}
	if err := o.byTeam(teamTerms(), nil, adds(item, replaces, o.photoAsset())); err != nil {
		o.t.Fatal(err)
	}
	return o.lastPhoto(item)
}

// ownerPhoto puts a photo of the Owner on the dish, which is approved at once.
func (o *obFx) ownerPhoto(item uuid.UUID) versionRec {
	o.t.Helper()
	var replaces *uuid.UUID
	if p := o.shown(item); p != nil {
		replaces = &p.ID
	}
	if err := o.byOwner(adds(item, replaces, o.photoAsset())); err != nil {
		o.t.Fatal(err)
	}
	return o.lastPhoto(item)
}

func (o *obFx) lastPhoto(item uuid.UUID) versionRec {
	o.t.Helper()
	all := o.photos(item)
	if len(all) == 0 {
		o.t.Fatal("the dish has no photo")
	}
	return all[len(all)-1]
}

// photoOfDish is the photo of a dish in the approval, nil without one.
func photoOfDish(t *testing.T, cur map[string]any, item uuid.UUID) map[string]any {
	t.Helper()
	photo, present := dishOf(t, cur, item)["photo"]
	if !present {
		t.Fatalf("dish %s has no photo field", item)
	}
	p, _ := photo.(map[string]any)
	return p
}

// approvePhotos approves cur with the photo tick.
func (o *obFx) approvePhotos(c *hxClient, cur map[string]any, confirmed bool) *httptest.ResponseRecorder {
	o.t.Helper()
	return o.send(c, http.MethodPost, o.obApp("/"+cur["id"].(string)+"/approve"),
		map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}, "photos_confirmed": confirmed})
}

// photoTargets are the photo versions the request holds, by target.
func (o *obFx) photoTargets(request string) map[uuid.UUID]uuid.UUID {
	o.t.Helper()
	rows, err := o.d.Admin.Query(context.Background(), `SELECT id, target_id FROM review_targets
		WHERE review_request_id = $1 AND target_type = 'photo_version'`, request)
	if err != nil {
		o.t.Fatal(err)
	}
	out := map[uuid.UUID]uuid.UUID{}
	var target, version uuid.UUID
	if _, err := pgx.ForEachRow(rows, []any{&target, &version}, func() error {
		out[version] = target
		return nil
	}); err != nil {
		o.t.Fatal(err)
	}
	return out
}

func (o *obFx) requestCounts(id string) string {
	o.t.Helper()
	return o.text(`SELECT concat_ws(' ', state, target_count, pending_count, approved_count, changes_requested_count, archived_count)
		FROM review_requests WHERE id = $1`, id)
}

func TestSendIncludesWaitingPhotos(t *testing.T) {
	o := newOb(t)
	waiting := o.dish(o.admin, obContent("Idli"))
	approved := o.dish(o.owner, obContent("Vada"))
	bare := o.dish(o.admin, obContent("Upma"))
	both := o.dish(o.owner, obContent("Masala Dosa"))
	first := o.teamPhoto(waiting)
	had := o.ownerPhoto(approved)
	o.ownerPhoto(both)
	second := o.teamPhoto(both)
	if got := o.states(both); !slices.Equal(got, []string{"approved", "waiting"}) {
		t.Fatalf("states %v", got)
	}

	sent := o.sendMenu()
	id := sent["id"].(string)
	// Two drafts and two photos.
	if sent["target_count"] != float64(4) {
		t.Errorf("target_count %v, want 4", sent["target_count"])
	}
	targets := o.photoTargets(id)
	if len(targets) != 2 || targets[first.ID] == uuid.Nil || targets[second.ID] == uuid.Nil {
		t.Errorf("photo targets %v, want the two waiting photos", targets)
	}
	for _, v := range []versionRec{first, second} {
		if o.n(`SELECT count(*) FROM review_targets WHERE target_id = $1 AND target_content_sha256 = $2`, v.ID, v.Hash) != 1 {
			t.Errorf("the target of %s does not hold its hash", v.ID)
		}
	}
	if e := o.events("onboarding.sent", uuid.MustParse(id)); len(e) != 1 || e[0]["photo_count"] != float64(2) || e[0]["revision_count"] != float64(2) {
		t.Errorf("onboarding.sent %v", e)
	}
	for name, cur := range map[string]map[string]any{
		"Owner": o.current(o.owner),
		"team":  o.ok(o.admin, http.MethodGet, o.obAdm("/current"), nil, http.StatusOK),
	} {
		for item, want := range map[uuid.UUID][2]any{
			waiting:  {first.ID.String(), targets[first.ID].String()},
			approved: {had.ID.String(), nil},
			both:     {second.ID.String(), targets[second.ID].String()},
		} {
			p := photoOfDish(t, cur, item)
			if p == nil || p["id"] != want[0] || p["target_id"] != want[1] {
				t.Errorf("%s: photo %v, want %v", name, p, want)
			}
		}
		if p := photoOfDish(t, cur, bare); p != nil {
			t.Errorf("%s: a dish without a photo shows %v", name, p)
		}
	}
}

// A dish the menu does not show (no open and no approved text) takes its photo
// with it: no target the Owner cannot see, no block and no tick. The approval
// ends onboarding, and with it the only way to approve such a photo, so the
// photo is taken off the dish instead of waiting for good.
func TestPhotoOfAnUnshownDishIsLeftOut(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	waiting := o.dish(o.admin, obContent("Vada"))
	commented := o.dish(o.admin, obContent("Upma"))
	o.teamPhoto(waiting)
	o.teamPhoto(commented)
	o.exec(`UPDATE photo_versions SET state = 'changes_requested', review_comment = 'Not ours' WHERE item_id = $1`, commented)
	o.exec(`UPDATE menu_item_revisions SET state = 'discarded' WHERE item_id IN ($1, $2)`, waiting, commented)

	sent := o.sendMenu()
	if got := o.photoTargets(sent["id"].(string)); len(got) != 0 || sent["target_count"] != float64(1) {
		t.Errorf("photo targets %v of %v", got, sent["target_count"])
	}
	left := []uuid.UUID{o.lastPhoto(waiting).ID, o.lastPhoto(commented).ID}
	if !slices.Equal(o.states(waiting), []string{"waiting"}) || !slices.Equal(o.states(commented), []string{"changes_requested"}) {
		t.Errorf("states before the approval %v, %v", o.states(waiting), o.states(commented))
	}
	o.approveNow(o.owner)
	for i, item := range []uuid.UUID{waiting, commented} {
		if got := o.states(item); !slices.Equal(got, []string{"superseded"}) {
			t.Errorf("states %v, want superseded", got)
		}
		if p := o.shown(item); p != nil {
			t.Errorf("the dish still shows %v", p)
		}
		if e := o.events("photo_version.removed", left[i]); len(e) != 1 || e[0]["item_id"] != item.String() {
			t.Errorf("photo_version.removed %v", e)
		}
	}
}

func TestApprovalHashCoversPhotos(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.teamPhoto(item)
	o.sendMenu()
	seen := o.current(o.owner)

	o.ownerPhoto(item)
	changed := o.current(o.owner)
	if changed["menu_sha256"] == seen["menu_sha256"] {
		t.Error("a changed photo gives the same hash")
	}
	hxExpect(t, "approve the old photo", o.approvePhotos(o.owner, seen, true), http.StatusConflict, "content_changed")

	shown := o.shown(item)
	if err := o.byOwner(removes(item, &shown.ID)); err != nil {
		t.Fatal(err)
	}
	removed := o.current(o.owner)
	if removed["menu_sha256"] == changed["menu_sha256"] {
		t.Error("a removed photo gives the same hash")
	}
	if p := photoOfDish(t, removed, item); p != nil {
		t.Errorf("photo %v after the removal", p)
	}
	hxExpect(t, "approve the removed photo", o.approvePhotos(o.owner, changed, true), http.StatusConflict, "content_changed")
	o.approveNow(o.owner)
}

func TestApprovalNeedsThePhotoTick(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.teamPhoto(item)
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"no tick field": o.approveAs(o.owner, cur),
		"not ticked":    o.approvePhotos(o.owner, cur, false),
	} {
		hxExpect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if got := hxFieldErrors(t, rec); len(got) != 1 || got["photos_confirmed"] != "required" {
			t.Errorf("%s: fields %v", name, got)
		}
	}
	if !slices.Equal(o.states(item), []string{"waiting"}) || !slices.Equal(o.versions(item), []string{"awaiting_approval"}) ||
		o.n(`SELECT count(*) FROM approvals WHERE restaurant_id = $1`, o.a) != 0 || o.menu(o.owner)["onboarding"] != "waiting" {
		t.Errorf("a refused approval approved something: %v %v", o.states(item), o.versions(item))
	}
	if got := o.requestCounts(id); got != "sent_to_owner 2 2 0 0 0" {
		t.Errorf("request %s", got)
	}
	hxExpect(t, "ticked", o.approvePhotos(o.owner, cur, true), http.StatusNoContent, "")
}

func TestApprovalWithoutWaitingPhotoNeedsNoTick(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.ownerPhoto(item)
	o.sendMenu()
	o.approveNow(o.owner)
	if !slices.Equal(o.states(item), []string{"approved"}) {
		t.Errorf("states %v", o.states(item))
	}
}

func TestApprovalApprovesPhotos(t *testing.T) {
	o := newOb(t)
	single := o.dish(o.admin, obContent("Idli"))
	both := o.dish(o.owner, obContent("Masala Dosa"))
	o.teamPhoto(single)
	old := o.ownerPhoto(both)
	o.teamPhoto(both)
	sent := o.sendMenu()
	id := sent["id"].(string)
	targets := o.photoTargets(id)
	start := time.Now().Add(-time.Second)
	hxExpect(t, "approve", o.approvePhotos(o.manager, o.current(o.manager), true), http.StatusNoContent, "")

	if got := o.states(single); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("states %v", got)
	}
	if got := o.states(both); !slices.Equal(got, []string{"superseded", "approved"}) {
		t.Errorf("states of the dish with both %v", got)
	}
	if got := o.photos(both)[0]; got.ID != old.ID || *got.ConfirmedVia != "in_app" {
		t.Errorf("the replaced version changed: %+v", got)
	}
	for _, item := range []uuid.UUID{single, both} {
		v := o.lastPhoto(item)
		if p := o.photoPointer(item); p == nil || *p != v.ID {
			t.Errorf("pointer %v, want %s", p, v.ID)
		}
		if v.ConfirmedBy == nil || *v.ConfirmedBy != o.apFx.manager || v.ConfirmedVia == nil || *v.ConfirmedVia != "onboarding_approval" ||
			v.ConfirmedAt == nil || v.ConfirmedAt.Before(start) || v.ConfirmedAt.After(time.Now()) {
			t.Errorf("confirmation %+v", v)
		}
		if o.n(`SELECT count(*) FROM approvals WHERE target_type = 'photo_version' AND target_id = $1 AND target_content_sha256 = $2
			AND approver_user_id = $3 AND approver_capacity = 'restaurant_approver' AND channel = 'in_app_review'
			AND review_target_id = $4 AND change_request_id IS NULL`, v.ID, v.Hash, o.apFx.manager, targets[v.ID]) != 1 {
			t.Errorf("no approval row for %s", v.ID)
		}
		if o.n(`SELECT count(*) FROM review_targets t JOIN approvals a ON a.id = t.approval_id
			WHERE t.id = $1 AND t.decision = 'approved' AND t.decided_by = $2`, targets[v.ID], o.apFx.manager) != 1 {
			t.Errorf("the target of %s is not approved", v.ID)
		}
		e := o.events("approval.recorded", v.ID)
		if len(e) != 1 || e[0]["target_type"] != "photo_version" || e[0]["channel"] != "in_app_review" || e[0]["review_request_id"] != id ||
			e[0]["seconds_since_sent"] == nil || e[0]["change_request_id"] != nil {
			t.Errorf("approval.recorded %v", e)
		}
	}
	if got := o.requestCounts(id); got != "completed 3 0 3 0 0" { // one draft and two photos
		t.Errorf("request %s", got)
	}
	if e := o.events("onboarding.approved", uuid.MustParse(id)); len(e) != 1 || e[0]["photo_count"] != float64(2) || e[0]["revision_count"] != float64(1) {
		t.Errorf("onboarding.approved %v", e)
	}
}

func TestPhotoSentBack(t *testing.T) {
	o := obFrom(newEmailHx(t))
	item := o.dish(o.admin, obContent("Idli"))
	other := o.dish(o.admin, obContent("Vada"))
	wrong := o.teamPhoto(item)
	fine := o.teamPhoto(other)
	sent := o.sendMenu()
	id := sent["id"].(string)
	target := photoOfDish(t, o.current(o.owner), item)["target_id"]

	hxExpect(t, "send back", o.sendBack(o.owner, id, map[string]any{"target_id": target, "comment": "Not our idli"}), http.StatusNoContent, "")

	v := o.lastPhoto(item)
	if v.ID != wrong.ID || v.State != "changes_requested" || v.Comment == nil || *v.Comment != "Not our idli" || v.ConfirmedBy != nil {
		t.Errorf("version %+v", v)
	}
	if !slices.Equal(o.states(other), []string{"waiting"}) || !slices.Equal(o.versions(item), []string{"awaiting_approval"}) {
		t.Errorf("states %v, text %v", o.states(other), o.versions(item))
	}
	if o.n(`SELECT count(*) FROM approvals WHERE restaurant_id = $1`, o.a) != 0 {
		t.Error("something was approved")
	}
	if got := o.requestCounts(id); got != "partially_completed 4 3 0 1 0" {
		t.Errorf("request %s", got)
	}
	if o.n(`SELECT count(*) FROM review_targets WHERE target_id = $1 AND decision = 'changes_requested' AND comment = 'Not our idli'`, wrong.ID) != 1 {
		t.Error("the target is not sent back")
	}
	e := o.events("review.changes_requested", wrong.ID)
	if len(e) != 1 || e[0]["target_type"] != "photo_version" || e[0]["review_request_id"] != id || e[0]["on_behalf"] != false {
		t.Errorf("review.changes_requested %v", e)
	}
	if e := o.events("onboarding.changes_requested", uuid.MustParse(id)); len(e) != 1 || e[0]["photo_count"] != float64(1) ||
		e[0]["revision_count"] != float64(0) || e[0]["translation_count"] != float64(0) {
		t.Errorf("onboarding.changes_requested %v", e)
	}
	// Its uploader is told.
	if users := o.jobUsers("notify.menu_sent_back_email"); len(users) != 1 || users[o.apFx.admin] != 1 {
		t.Errorf("sent back emails to %v", users)
	}
	if got := o.runEmailJobs(); len(got) != 1 || got[0].To != o.emailOf(o.apFx.admin) {
		t.Errorf("emails %+v", got)
	}

	hxExpect(t, "send again", o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}), http.StatusConflict, "changes_open")
	replaced := o.teamPhoto(item)
	again := o.sendMenu()
	if targets := o.photoTargets(again["id"].(string)); len(targets) != 2 || targets[replaced.ID] == uuid.Nil || targets[fine.ID] == uuid.Nil {
		t.Errorf("photo targets after the replacement %v", targets)
	}

	// Removing the photo corrects it too.
	o.ok(o.admin, http.MethodPost, o.obAdm("/"+again["id"].(string)+"/cancel"), map[string]any{"version": again["version"]}, http.StatusNoContent)
	o.exec(`UPDATE photo_versions SET state = 'changes_requested', review_comment = 'Not ours' WHERE id = $1`, replaced.ID)
	hxExpect(t, "send with a comment", o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}), http.StatusConflict, "changes_open")
	if err := o.byTeam(teamTerms(), nil, removes(item, &replaced.ID)); err != nil {
		t.Fatal(err)
	}
	last := o.sendMenu()
	if targets := o.photoTargets(last["id"].(string)); len(targets) != 1 || targets[fine.ID] == uuid.Nil {
		t.Errorf("photo targets after the removal %v", targets)
	}
}

func TestOwnersPhotoWhileMenuWaits(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	other := o.dish(o.admin, obContent("Vada"))
	waiting := o.teamPhoto(item)
	o.teamPhoto(other)
	sent := o.sendMenu()
	id := sent["id"].(string)
	target := o.photoTargets(id)[waiting.ID]
	if got := o.requestCounts(id); got != "sent_to_owner 4 4 0 0 0" {
		t.Fatalf("request %s", got)
	}

	own := o.ownerPhoto(item)
	if got := o.states(item); !slices.Equal(got, []string{"superseded", "approved"}) {
		t.Errorf("states %v", got)
	}
	if got := o.text(`SELECT decision FROM review_targets WHERE id = $1`, target); got != "replaced" {
		t.Errorf("target %s", got)
	}
	if got := o.requestCounts(id); got != "sent_to_owner 4 3 0 0 1" {
		t.Errorf("request %s", got)
	}
	cur := o.current(o.owner)
	if p := photoOfDish(t, cur, item); p == nil || p["id"] != own.ID.String() || p["target_id"] != nil {
		t.Errorf("photo %v", p)
	}
	hxExpect(t, "approve", o.approvePhotos(o.owner, cur, true), http.StatusNoContent, "")
	if got := o.requestCounts(id); got != "completed 4 0 3 0 1" {
		t.Errorf("request %s", got)
	}
}

func TestCancelKeepsPhotosWaiting(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	v := o.teamPhoto(item)
	sent := o.sendMenu()
	o.ok(o.admin, http.MethodPost, o.obAdm("/"+sent["id"].(string)+"/cancel"), map[string]any{"version": sent["version"]}, http.StatusNoContent)
	if got := o.states(item); !slices.Equal(got, []string{"waiting"}) {
		t.Errorf("states %v", got)
	}
	again := o.sendMenu()
	if targets := o.photoTargets(again["id"].(string)); len(targets) != 1 || targets[v.ID] == uuid.Nil {
		t.Errorf("photo targets %v", targets)
	}
}

// The approval holds its locks first: the Owner's photo Save waits, then
// supersedes the version just approved.
func TestPhotoSaveRacesOnboardingApproval(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	seen := o.teamPhoto(item)
	id := o.sendMenu()["id"].(string)
	change := adds(item, &seen.ID, o.photoAsset())
	release := o.approveInTx(o.current(o.owner))
	saved := make(chan error, 1)
	go func() { saved <- o.byOwner(change) }()
	o.waitBlocked("%from restaurants%", saved)
	if err := release(); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := <-saved; err != nil {
		t.Fatalf("save after the approval: %v", err)
	}
	if got := o.states(item); !slices.Equal(got, []string{"superseded", "approved"}) {
		t.Fatalf("states %v", got)
	}
	versions := o.photos(item)
	if via := versions[0].ConfirmedVia; via == nil || *via != "onboarding_approval" {
		t.Errorf("the replaced version was not approved by the approval: %v", via)
	}
	if p := o.photoPointer(item); p == nil || *p != versions[1].ID {
		t.Errorf("pointer %v, want %s", p, versions[1].ID)
	}
	if got := o.requestCounts(id); got != "completed 2 0 2 0 0" {
		t.Errorf("request %s", got)
	}
}

// A photo that waits outside the open request (the release before sends no
// photo) is not part of it: the approval shows the approved one, and none for a
// dish without.
func TestPhotoWaitingOutsideTheRequest(t *testing.T) {
	o := newOb(t)
	had := o.dish(o.owner, obContent("Masala Dosa"))
	bare := o.dish(o.admin, obContent("Idli"))
	approved := o.ownerPhoto(had)
	o.sendMenu()
	for _, item := range []uuid.UUID{had, bare} {
		asset := o.photoAsset()
		o.exec(`INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id, content_sha256,
			integrity_checklist, state, created_by) VALUES ($1, $2, $3, 2, 'restaurant_original', $4, $5, '{}', 'waiting', $6)`,
			uuid.New(), o.a, item, asset, o.sumOf(asset), o.apFx.admin)
	}
	cur := o.current(o.owner)
	if p := photoOfDish(t, cur, had); p == nil || p["id"] != approved.ID.String() || p["target_id"] != nil {
		t.Errorf("photo %v, want the approved one", p)
	}
	if p := photoOfDish(t, cur, bare); p != nil {
		t.Errorf("photo %v, want none", p)
	}
	hxExpect(t, "approve", o.approveAs(o.owner, cur), http.StatusNoContent, "")
	// Nothing can approve it after onboarding, so it does not stay open.
	if got := o.states(had); !slices.Equal(got, []string{"approved", "superseded"}) {
		t.Errorf("states %v", got)
	}
}

// Approving a photo needs the capabilities for it, beside content.approve.
func TestApprovalOfPhotosNeedsThePhotoCapabilities(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.teamPhoto(item)
	o.sendMenu()
	cur := o.current(o.owner)
	for name, caps := range map[string][]string{
		"without photos.approve":        {"content.approve", "photos.rights.confirm"},
		"without photos.rights.confirm": {"content.approve", "photos.approve"},
	} {
		role := uuid.New()
		o.exec(`INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, $2, 'restaurant', false, 'Test role')`, role, name)
		for _, c := range caps {
			o.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, $2)`, role, c)
		}
		o.exec(`UPDATE restaurant_memberships SET role_id = $3 WHERE restaurant_id = $1 AND user_id = $2`, o.a, o.apFx.manager, role)
		hxExpect(t, name, o.approvePhotos(o.manager, cur, true), http.StatusForbidden, "forbidden_capability")
	}
	if !slices.Equal(o.states(item), []string{"waiting"}) || o.n(`SELECT count(*) FROM approvals WHERE restaurant_id = $1`, o.a) != 0 {
		t.Errorf("a refused approval approved something: %v", o.states(item))
	}
}

// A target of a type this release does not know stops the read and the
// decision: it is never taken for another type.
func TestUnknownTargetTypeFails(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)
	// Every type the table allows is known to this release: stand in for a later
	// one that widens the check.
	o.exec(`ALTER TABLE review_targets DROP CONSTRAINT review_targets_target_type_check`)
	o.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
		VALUES ($1, $2, $3, 'later_type', $4, $5)`, uuid.New(), o.a, id, uuid.New(), make([]byte, 32))

	for name, c := range map[string]struct {
		method, path string
		body         any
	}{
		"read":    {http.MethodGet, o.obApp("/current"), nil},
		"approve": {http.MethodPost, o.obApp("/" + id + "/approve"), map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}}},
		"send back": {http.MethodPost, o.obApp("/" + id + "/request-changes"),
			map[string]any{"comments": []map[string]any{{"target_id": uuid.New(), "comment": "x"}}}},
	} {
		if rec := o.sendWith(o.owner, c.method, c.path, c.body, false); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: %d %s, want 500", name, rec.Code, rec.Body.String())
		}
	}
	if o.menu(o.owner)["onboarding"] != "waiting" {
		t.Error("the approval was decided")
	}
}
