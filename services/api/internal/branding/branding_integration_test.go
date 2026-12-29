package branding_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

func appPath(rid uuid.UUID, rest ...string) string {
	return "/api/restaurants/" + rid.String() + "/branding" + strings.Join(rest, "")
}

func adminPath(rid uuid.UUID, rest ...string) string {
	return "/api/admin/restaurants/" + rid.String() + "/branding" + strings.Join(rest, "")
}

// path is the branding path of rid in the dashboard of c.
func path(c *client, rid uuid.UUID, rest ...string) string {
	if c.app == identity.AppAdmin {
		return adminPath(rid, rest...)
	}
	return appPath(rid, rest...)
}

// body is a Save of the whole branding: the defaults, changed by with.
func body(replaces any, with ...map[string]any) map[string]any {
	m := map[string]any{"display_name": "E2E Cafe", "slogan": "", "description": "", "template": "ember",
		"main_colour": "", "accent_colour": "", "effects": true, "logo": nil, "cover": nil,
		"google_rating": "", "google_reviews": 0, "replaces": replaces, "confirmed": false}
	for _, w := range with {
		for k, v := range w {
			m[k] = v
		}
	}
	return m
}

// saved saves the branding of restaurant A as c and returns the version.
func (e *env) saved(c *client, m map[string]any) map[string]any {
	e.t.Helper()
	rec := e.send(c, http.MethodPut, path(c, restA), m)
	expect(e.t, "save", rec, http.StatusOK, "")
	return decode(e.t, rec)
}

// asset records a checked upload of rid with its small pictures.
func (e *env) asset(rid uuid.UUID, purpose, state string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
		VALUES ($1, $2, $3, 'menuly-test', $4, $5, $6, $7)`,
		id, rid, purpose, "media/originals/"+id.String(), append(id[:], id[:]...), state, e.user("internal"))
	for _, width := range []int{96, 192, 384} {
		e.exec(`INSERT INTO media_renditions (id, restaurant_id, asset_id, format, width, height, byte_size, storage_key)
			VALUES ($1, $2, $3, 'webp', $4, $4, 1, $5)`,
			uuid.New(), rid, id, width, "media/renditions/"+id.String()+"/"+strconv.Itoa(width)+".webp")
	}
	return id
}

func (e *env) endOnboarding(rid uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, rid, e.user("restaurant"))
}

// changeRequest records a request of rid by c, which c then names.
func (e *env) changeRequest(c *client, rid uuid.UUID) string {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
		VALUES ($1, $2, 'The Owner', 'phone', now(), 'Asked on the phone', $3, now())`, id, rid, c.user)
	c.request = id.String()
	return c.request
}

func (e *env) name(rid uuid.UUID) (name string) {
	e.t.Helper()
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT display_name FROM restaurants WHERE id = $1`, rid).Scan(&name); err != nil {
		e.t.Fatal(err)
	}
	return name
}

func (e *env) events(name string) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM audit_logs WHERE event_name = $1 AND restaurant_id = $2`, name, restA)
}

func TestOwnerSaveIsApprovedAtOnce(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	rec := e.send(owner, http.MethodGet, appPath(restA), nil)
	expect(t, "read", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["version"] != nil || got["display_name"] != "Test alpha" || got["onboarding"] != "open" || len(got["templates"].([]any)) != 2 {
		t.Fatalf("an unsaved branding is %v", got)
	}
	v := e.saved(owner, body(nil, map[string]any{"slogan": " Since 1998 "}))
	if v["state"] != "approved" || v["revision_no"] != float64(1) || v["slogan"] != "Since 1998" {
		t.Fatalf("saved %v", v)
	}
	if e.name(restA) != "E2E Cafe" || e.name(restB) != "Test bravo" {
		t.Errorf("the names are %q and %q", e.name(restA), e.name(restB))
	}
	id := v["id"]
	if n := e.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND approved_branding_revision_id = $2`, restA, id); n != 1 {
		t.Errorf("the version is not the restaurant's")
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions WHERE id = $1 AND confirmed_by = $2 AND confirmed_via = 'in_app'`,
		id, owner.user); n != 1 {
		t.Errorf("the save is not the Owner's confirmation")
	}
	if n := e.count(`SELECT count(*) FROM approvals WHERE restaurant_id = $1 AND target_type = 'branding_revision' AND target_id = $2
		AND approver_user_id = $3 AND approver_capacity = 'restaurant_approver' AND channel = 'in_app_save_and_approve'
		AND change_request_id IS NULL`, restA, id, owner.user); n != 1 {
		t.Errorf("%d approvals, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'branding_revision.created' AND target_id = $1
		AND payload = '{"revision_no": 1, "fields_changed": ["display_name", "slogan"]}'`, id); n != 1 {
		t.Errorf("%d created events naming the changed fields, want 1", n)
	}
	if e.events("approval.recorded") != 1 || e.count(`SELECT count(*) FROM team_changes`) != 0 {
		t.Errorf("%d approval events, %d team changes", e.events("approval.recorded"), e.count(`SELECT count(*) FROM team_changes`))
	}

	// The same content again stores nothing.
	again := e.saved(owner, body(id, map[string]any{"slogan": "Since 1998"}))
	if again["id"] != id || e.count(`SELECT count(*) FROM branding_revisions`) != 1 {
		t.Errorf("a save that changes nothing answered %v", again)
	}
	// A Manager saves the next version; the earlier one ends.
	next := e.saved(e.member(restA, "manager"), body(id, map[string]any{"effects": false}))
	if next["revision_no"] != float64(2) || next["effects"] != false || next["slogan"] != "" {
		t.Fatalf("saved %v", next)
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions WHERE id = $1 AND state = 'superseded'`, id); n != 1 {
		t.Errorf("the earlier version did not end")
	}
	if e.events("branding_revision.state_changed") != 1 {
		t.Errorf("%d state changes", e.events("branding_revision.state_changed"))
	}
}

func TestTeamSaveWaitsDuringOnboarding(t *testing.T) {
	e := newEnv(t)
	admin := e.team("menuly_admin")
	first := e.saved(admin, body(nil))
	if first["state"] != "waiting" {
		t.Fatalf("saved %v", first)
	}
	if e.name(restA) != "Test alpha" || e.count(`SELECT count(*) FROM approvals`) != 0 || e.count(`SELECT count(*) FROM team_changes`) != 0 {
		t.Errorf("a waiting version is live, approved or told")
	}
	second := e.saved(admin, body(first["id"], map[string]any{"slogan": "New"}))
	if second["state"] != "waiting" || second["revision_no"] != float64(2) {
		t.Fatalf("saved %v", second)
	}
	// The Owner saves the same content: it is approved as theirs.
	owner := e.member(restA, "owner")
	mine := e.saved(owner, body(second["id"], map[string]any{"slogan": "New"}))
	if mine["state"] != "approved" || mine["revision_no"] != float64(3) || e.name(restA) != "E2E Cafe" {
		t.Fatalf("saved %v", mine)
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions WHERE state = 'superseded'`); n != 2 {
		t.Errorf("%d versions ended, want 2", n)
	}
	// The team's next version waits beside the approved one, which stays live.
	waiting := e.saved(admin, body(mine["id"], map[string]any{"display_name": "Team Cafe"}))
	if waiting["state"] != "waiting" || e.name(restA) != "E2E Cafe" {
		t.Fatalf("saved %v, live name %q", waiting, e.name(restA))
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions WHERE id = $1 AND state = 'approved'`, mine["id"]); n != 1 {
		t.Errorf("the approved version ended")
	}
}

func TestTeamSaveAfterOnboardingNeedsRequest(t *testing.T) {
	e := newEnv(t)
	e.endOnboarding(restA)
	owner, admin := e.member(restA, "owner"), e.team("menuly_admin")
	rec := e.send(admin, http.MethodPut, adminPath(restA), body(nil))
	expect(t, "no request", rec, http.StatusConflict, "change_request_required")
	admin.request = uuid.NewString()
	rec = e.send(admin, http.MethodPut, adminPath(restA), body(nil))
	expect(t, "an unknown request", rec, http.StatusConflict, "change_request_invalid")
	if e.count(`SELECT count(*) FROM branding_revisions`) != 0 {
		t.Fatal("a refused save was stored")
	}

	request := e.changeRequest(admin, restA)
	v := e.saved(admin, body(nil))
	if v["state"] != "approved" || e.name(restA) != "E2E Cafe" {
		t.Fatalf("saved %v", v)
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions WHERE id = $1 AND confirmed_via = 'change_request'`, v["id"]); n != 1 {
		t.Errorf("not confirmed by the request")
	}
	if n := e.count(`SELECT count(*) FROM approvals WHERE target_id = $1 AND approver_capacity = 'menuly_on_request'
		AND change_request_id = $2 AND approver_user_id = $3`, v["id"], request, admin.user); n != 1 {
		t.Errorf("%d approvals on the request, want 1", n)
	}
	if n := e.events("approval.recorded"); n != 1 {
		t.Errorf("%d approval events, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND kind = 'branding' AND subject_type = 'restaurant'
		AND subject_id = $1 AND change_request_id = $2`, restA, request); n != 1 {
		t.Errorf("%d changes told, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = $1`, notify.TeamChangesEmailKind); n != 1 {
		t.Errorf("%d emails asked for, want 1", n)
	}
	rec = e.send(owner, http.MethodGet, "/api/restaurants/"+restA.String()+"/notices", nil)
	expect(t, "notices", rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"kind":"branding"`) {
		t.Errorf("the notice is missing: %s", rec.Body.String())
	}
}

func TestStaleSave(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	rec := e.send(owner, http.MethodPut, appPath(restA), body(uuid.NewString()))
	expect(t, "a version that does not exist", rec, http.StatusConflict, "branding_changed")
	e.saved(owner, body(nil))
	rec = e.send(owner, http.MethodPut, appPath(restA), body(nil, map[string]any{"slogan": "late"}))
	expect(t, "none named", rec, http.StatusConflict, "branding_changed")
	rec = e.send(owner, http.MethodPut, appPath(restA), body(uuid.NewString()))
	expect(t, "another version", rec, http.StatusConflict, "branding_changed")
	if n := e.count(`SELECT count(*) FROM branding_revisions`); n != 1 {
		t.Errorf("%d versions, want 1", n)
	}
}

func TestTwoSavesAtOnce(t *testing.T) {
	e := newEnv(t)
	owner, manager := e.member(restA, "owner"), e.member(restA, "manager")
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, c := range []*client{owner, manager} {
		m := body(nil, map[string]any{"slogan": strconv.Itoa(i)})
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rec := e.call(c, http.MethodPut, appPath(restA), m)
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusOK+http.StatusConflict {
		t.Errorf("answers %v, want one 200 and one 409", codes)
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions`); n != 1 {
		t.Errorf("%d versions, want 1", n)
	}
}

func TestTemplateSwitchChecksColour(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	// A dark red reads on the light design and not on the dark one.
	v := e.saved(owner, body(nil, map[string]any{"template": "blossom", "main_colour": "#7A1010"}))
	if v["main_colour"] != "#7a1010" {
		t.Fatalf("saved %v", v)
	}
	rec := e.send(owner, http.MethodPut, appPath(restA), body(v["id"], map[string]any{"main_colour": "#7a1010"}))
	expectFields(t, "switch", rec, http.StatusUnprocessableEntity, "validation", map[string]string{"main_colour": "colour_too_close"})
}

func TestPictureNeedsTick(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	logo, cover := e.asset(restA, "logo", "valid"), e.asset(restA, "cover", "valid")
	for name, c := range map[string]*client{"the restaurant": owner, "the team": e.team("menuly_admin")} {
		rec := e.send(c, http.MethodPut, path(c, restA), body(nil, map[string]any{"logo": logo}))
		expectFields(t, name, rec, http.StatusUnprocessableEntity, "validation", map[string]string{"confirmed": "required"})
	}
	v := e.saved(owner, body(nil, map[string]any{"logo": logo, "confirmed": true}))
	if v["logo"] != logo.String() || v["cover"] != nil {
		t.Fatalf("saved %v", v)
	}
	// A picture that stays needs no new tick.
	v = e.saved(owner, body(v["id"], map[string]any{"logo": logo, "slogan": "Hello"}))
	for name, id := range map[string]uuid.UUID{
		"a logo":                      logo,
		"another restaurant's":        e.asset(restB, "cover", "valid"),
		"an unchecked upload":         e.asset(restA, "cover", "pending"),
		"a refused upload":            e.asset(restA, "cover", "rejected"),
		"an upload that is not there": uuid.New(),
	} {
		rec := e.send(owner, http.MethodPut, appPath(restA), body(v["id"], map[string]any{"logo": logo, "cover": id, "confirmed": true}))
		expectFields(t, name, rec, http.StatusUnprocessableEntity, "validation", map[string]string{"cover": "not_ready"})
	}
	v = e.saved(owner, body(v["id"], map[string]any{"logo": logo, "cover": cover, "confirmed": true}))
	if v["cover"] != cover.String() {
		t.Fatalf("saved %v", v)
	}
}

// The team's tick is not the restaurant's: a waiting picture is new to the Owner's
// Save, which approves it, and the page says which pictures need no tick.
func TestOwnerTicksTheTeamsPicture(t *testing.T) {
	e := newEnv(t)
	owner, admin := e.member(restA, "owner"), e.team("menuly_admin")
	logo := e.asset(restA, "logo", "valid")
	ticked := func(c *client) string {
		t.Helper()
		rec := e.send(c, http.MethodGet, path(c, restA), nil)
		expect(t, "read", rec, http.StatusOK, "")
		return fmt.Sprint(decode(t, rec)["ticked_pictures"])
	}
	waiting := e.saved(admin, body(nil, map[string]any{"logo": logo, "confirmed": true}))
	if of, team := ticked(owner), ticked(admin); of != "[]" || team != "["+logo.String()+"]" {
		t.Errorf("ticked for the Owner %s, for the team %s", of, team)
	}
	change := map[string]any{"logo": logo, "slogan": "Hello"}
	rec := e.send(owner, http.MethodPut, appPath(restA), body(waiting["id"], change))
	expectFields(t, "the Owner without the tick", rec, http.StatusUnprocessableEntity, "validation", map[string]string{"confirmed": "required"})
	mine := e.saved(owner, body(waiting["id"], change, map[string]any{"confirmed": true}))
	if of := ticked(owner); of != "["+logo.String()+"]" {
		t.Errorf("ticked after the Owner's save: %s", of)
	}
	// Once approved it needs no tick again, also beside a later waiting version.
	next := e.saved(admin, body(mine["id"], map[string]any{"logo": logo, "slogan": "Team"}))
	e.saved(owner, body(next["id"], map[string]any{"logo": logo, "slogan": "Mine"}))
}

// Putting a picture live asks for what approving a photo asks for.
func TestNewPictureNeedsPhotoCapabilities(t *testing.T) {
	e := newEnv(t)
	caps := []string{"dashboard.view", "branding.draft.edit", "branding.approve"}
	logo := e.asset(restA, "logo", "valid")
	with := body(nil, map[string]any{"logo": logo, "confirmed": true})
	for name, more := range map[string][]string{
		"neither": nil, "approve only": {"photos.approve"}, "rights only": {"photos.rights.confirm"},
	} {
		c := e.memberWith(restA, append(append([]string{}, caps...), more...)...)
		expect(t, name, e.send(c, http.MethodPut, appPath(restA), with), http.StatusForbidden, "forbidden_capability")
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions`); n != 0 {
		t.Fatalf("%d versions saved by refused users", n)
	}
	v := e.saved(e.memberWith(restA, append(append([]string{}, caps...), "photos.approve", "photos.rights.confirm")...), with)
	// A picture that stays, and words, need neither.
	e.saved(e.memberWith(restA, caps...), body(v["id"], map[string]any{"logo": logo, "slogan": "Hello"}))
}

// The database, not only the service, keeps the live name to what was approved
// and a version to what was saved.
func TestNameNeedsApprovedVersion(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	v := e.saved(owner, body(nil))
	waiting := e.saved(e.team("menuly_admin"), body(v["id"], map[string]any{"display_name": "Team Cafe"}))
	for name, tc := range map[string]struct {
		sql  string
		args []any
	}{
		"a name alone":            {`UPDATE restaurants SET display_name = 'Another' WHERE id = $1`, []any{restA}},
		"a name of a waiting one": {`UPDATE restaurants SET approved_branding_revision_id = $2, display_name = 'Team Cafe' WHERE id = $1`, []any{restA, waiting["id"]}},
		"no version":              {`UPDATE restaurants SET approved_branding_revision_id = NULL WHERE id = $1`, []any{restA}},
		"the approved one ended":  {`UPDATE branding_revisions SET state = 'superseded' WHERE restaurant_id = $1 AND state = 'approved'`, []any{restA}},
		"a changed version":       {`UPDATE branding_revisions SET slogan_en = 'x' WHERE restaurant_id = $1`, []any{restA}},
	} {
		err := db.InRestaurantTx(context.Background(), e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: owner.user},
			func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), tc.sql, tc.args...)
				return err
			})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" {
			t.Errorf("%s: %v, want a check violation", name, err)
		}
	}
	if e.name(restA) != "E2E Cafe" {
		t.Errorf("the name is %q", e.name(restA))
	}
}

func TestBrandingIsolation(t *testing.T) {
	e := newEnv(t)
	owner, ownerB, admin := e.member(restA, "owner"), e.member(restB, "owner"), e.team("menuly_admin")
	logo := e.asset(restA, "logo", "valid")
	e.saved(owner, body(nil, map[string]any{"logo": logo, "confirmed": true}))
	upload := map[string]any{"purpose": "logo", "filename": "logo.png", "content_type": "image/png", "byte_size": 1000}
	picture := "/pictures/" + logo.String() + "/image?width=96"
	pending := "/uploads/" + e.asset(restA, "logo", "pending").String()
	for name, rec := range map[string]int{
		"confirm an upload":              e.send(ownerB, http.MethodPost, appPath(restA, pending, "/complete"), nil).Code,
		"confirm theirs through our own": e.send(ownerB, http.MethodPost, appPath(restB, pending, "/complete"), nil).Code,
		"an upload's state":              e.send(ownerB, http.MethodGet, appPath(restA, pending), nil).Code,
		"theirs through our own":         e.send(ownerB, http.MethodGet, appPath(restB, pending), nil).Code,
		"team, save, unknown restaurant": e.send(admin, http.MethodPut, adminPath(uuid.New()), body(nil)).Code,
		"read":                           e.send(ownerB, http.MethodGet, appPath(restA), nil).Code,
		"save":                           e.send(ownerB, http.MethodPut, appPath(restA), body(nil)).Code,
		"upload":                         e.send(ownerB, http.MethodPost, appPath(restA, "/uploads"), upload).Code,
		"picture":                        e.send(ownerB, http.MethodGet, appPath(restA, picture), nil).Code,
		"their picture through our own restaurant": e.send(ownerB, http.MethodGet, appPath(restB, picture), nil).Code,
		"team, unknown restaurant":                 e.send(admin, http.MethodGet, adminPath(uuid.New()), nil).Code,
		"team, their picture through B":            e.send(admin, http.MethodGet, adminPath(restB, picture), nil).Code,
	} {
		if rec != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", name, rec)
		}
	}
	rec := e.send(ownerB, http.MethodGet, appPath(restB), nil)
	expect(t, "B reads its own", rec, http.StatusOK, "")
	if got := decode(t, rec); got["version"] != nil || got["display_name"] != "Test bravo" {
		t.Errorf("B sees %v", got)
	}
}

func TestBrandingPermissions(t *testing.T) {
	e := newEnv(t)
	logo := e.asset(restA, "logo", "valid")
	picture := "/pictures/" + logo.String() + "/image?width=96"
	upload := map[string]any{"purpose": "logo", "filename": "logo.png", "content_type": "image/png", "byte_size": 1000}
	// A photographer reaches no restaurant here yet: the answer is that there is
	// none, as for the photos.
	photographer := e.team("photographer")
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"reads":   e.send(photographer, http.MethodGet, adminPath(restA), nil),
		"saves":   e.send(photographer, http.MethodPut, adminPath(restA), body(nil)),
		"uploads": e.send(photographer, http.MethodPost, adminPath(restA, "/uploads"), upload),
	} {
		expect(t, "Photographer "+name, rec, http.StatusNotFound, "not_found")
	}
	for name, tc := range map[string]struct {
		c    *client
		read int
	}{
		"Staff":                                 {e.member(restA, "staff"), http.StatusForbidden},
		"Support":                               {e.team("support"), http.StatusForbidden},
		"a member who may edit but not approve": {e.memberWith(restA, "dashboard.view", "branding.draft.edit"), http.StatusOK},
	} {
		expect(t, name+" reads", e.send(tc.c, http.MethodGet, path(tc.c, restA), nil), tc.read, "")
		expect(t, name+" opens a picture", e.send(tc.c, http.MethodGet, path(tc.c, restA, picture), nil), http.StatusFound, "")
		expect(t, name+" saves", e.send(tc.c, http.MethodPut, path(tc.c, restA), body(nil)), http.StatusForbidden, "forbidden_capability")
		if name != "a member who may edit but not approve" {
			expect(t, name+" uploads", e.send(tc.c, http.MethodPost, path(tc.c, restA, "/uploads"), upload),
				http.StatusForbidden, "forbidden_capability")
		}
	}
	if n := e.count(`SELECT count(*) FROM branding_revisions`); n != 0 {
		t.Errorf("%d versions saved by refused users", n)
	}
}

func TestPictureLinks(t *testing.T) {
	e := newEnv(t)
	owner := e.member(restA, "owner")
	logo := e.asset(restA, "logo", "valid")
	rec := e.send(owner, http.MethodGet, appPath(restA, "/pictures/", logo.String(), "/image?width=192"), nil)
	expect(t, "the picture", rec, http.StatusFound, "")
	if at := rec.Header().Get("Location"); !strings.Contains(at, logo.String()+"/192.webp") || !strings.Contains(at, "X-Amz-Expires=900") {
		t.Errorf("Location %q", at)
	}
	expectFields(t, "a width that is not made", e.send(owner, http.MethodGet, appPath(restA, "/pictures/", logo.String(), "/image?width=5"), nil),
		http.StatusUnprocessableEntity, "validation", map[string]string{"width": "invalid"})
	for name, id := range map[string]uuid.UUID{
		"a dish photo":        e.asset(restA, "dish_photo", "valid"),
		"an unchecked upload": e.asset(restA, "logo", "pending"),
	} {
		expect(t, name, e.send(owner, http.MethodGet, appPath(restA, "/pictures/", id.String(), "/image?width=96"), nil),
			http.StatusNotFound, "not_found")
	}
}

// The migration rolls back with a saved branding, a team change and uploaded
// pictures in place, and applies again.
func TestBrandingMigrationDownAndUp(t *testing.T) {
	e := newEnv(t)
	e.endOnboarding(restA)
	admin := e.team("menuly_admin")
	e.changeRequest(admin, restA)
	e.saved(admin, body(nil, map[string]any{"logo": e.asset(restA, "logo", "valid"), "confirmed": true}))

	ctx := context.Background()
	url, err := e.d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 45); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('menu_templates', 'branding_revisions')`); n != 0 {
		t.Errorf("%d branding tables after down", n)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	// The name stays; the branding starts afresh.
	if e.name(restA) != "E2E Cafe" {
		t.Errorf("the name is %q", e.name(restA))
	}
	e.saved(e.member(restA, "owner"), body(nil))
}
