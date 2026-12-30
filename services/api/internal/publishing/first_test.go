package publishing_test

// The first publication (D-42, D-116, D-143): the onboarding approval, or an
// Owner's or Manager's own Publish.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

func TestApprovalPublishes(t *testing.T) {
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	a.apiDish(a.admin, tiffin, "Idli")
	a.apiDish(a.admin, tiffin, "Vada")
	seen := a.sendForApproval()
	a.expect(a.owner, http.MethodPost, app(restA, "/onboarding-approvals/"+seen["id"].(string)+"/approve"),
		map[string]any{"menu_sha256": seen["menu_sha256"], "dietary": []any{}}, http.StatusNoContent, "")

	got := a.rows(`SELECT version_no || ' ' || kind || ' ' || (actor_user_id = $2)::text FROM publications WHERE restaurant_id = $1`,
		restA, a.owner.user)
	if !slices.Equal(got, []string{"1 first true"}) {
		t.Errorf("versions %v", got)
	}
	if n := a.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND onboarding_approved_by = $2`, restA, a.owner.user); n != 1 {
		t.Error("onboarding did not end")
	}
	jobs := a.renderJobs(restA)
	event := a.rows(`SELECT event_id::text FROM audit_logs WHERE event_name = 'onboarding.approved'`)
	if len(jobs) != 1 || len(event) != 1 || !strings.Contains(jobs[0], event[0]) || !strings.Contains(jobs[0], `"publish"`) {
		t.Fatalf("render jobs %v, approval %v", jobs, event)
	}
	a.render(restA)
	if d := a.dishes(restA); len(d) != 2 {
		t.Errorf("public dishes %v", d)
	}
}

func TestPublishOwnMenu(t *testing.T) {
	for _, who := range []string{"owner", "manager"} {
		t.Run(who, func(t *testing.T) {
			a := newAPIEnv(t)
			c := a.owner
			if who == "manager" {
				c = a.manager
			}
			a.apiDish(c, a.category(restA, "Tiffin", 0), "Idli")
			sum := a.preview(c)["menu_sha256"]
			body := map[string]any{"menu_sha256": sum}

			a.expect(a.staff, http.MethodGet, app(restA, "/publications/preview"), nil, http.StatusForbidden, "forbidden_capability")
			a.expect(a.staff, http.MethodPost, app(restA, "/publications"), body, http.StatusForbidden, "forbidden_capability")
			if a.current(a.staff)["state"] != "not_published" { // Staff see the dashboard (dashboard.view)
				t.Error("published by Staff")
			}

			a.expect(c, http.MethodPost, app(restA, "/publications"), body, http.StatusAccepted, "")
			got := a.rows(`SELECT kind || ' ' || (actor_user_id = $2)::text FROM publications WHERE restaurant_id = $1`, restA, c.user)
			if !slices.Equal(got, []string{"first true"}) {
				t.Errorf("versions %v", got)
			}
			if n := a.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND onboarding_approved_by = $2`, restA, c.user); n != 1 {
				t.Error("onboarding did not end")
			}
			// The change that asked is the publication, whose row names the person (PB-8).
			jobs := a.renderJobs(restA)
			event := a.rows(`SELECT event_id::text FROM audit_logs WHERE event_name = 'publication.activated' AND actor_user_id = $1`, c.user)
			if len(jobs) != 1 || len(event) != 1 || !strings.Contains(jobs[0], event[0]) {
				t.Errorf("render jobs %v, publication %v", jobs, event)
			}
		})
	}
}

func TestPublishRefusals(t *testing.T) {
	publications := app(restA, "/publications")
	refused := func(t *testing.T, a *apiEnv, sum any, status int, code string) {
		t.Helper()
		before := a.count(`SELECT count(*) FROM publications`)
		a.expect(a.owner, http.MethodPost, publications, map[string]any{"menu_sha256": sum}, status, code)
		if after := a.count(`SELECT count(*) FROM publications`); after != before {
			t.Errorf("a refused Publish wrote a version")
		}
	}
	t.Run("menu_empty", func(t *testing.T) {
		a := newAPIEnv(t)
		a.apiDish(a.admin, a.category(restA, "Tiffin", 0), "Idli") // the team's draft only
		refused(t, a, a.preview(a.owner)["menu_sha256"], http.StatusUnprocessableEntity, "menu_empty")
		if n := a.count(`SELECT count(*) FROM restaurants WHERE onboarding_approved_at IS NOT NULL`); n != 0 {
			t.Error("a refused Publish ended onboarding")
		}
	})
	t.Run("content_changed", func(t *testing.T) {
		a := newAPIEnv(t)
		idli := a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
		sum := a.preview(a.owner)["menu_sha256"]
		a.exec(`UPDATE menu_item_price_entries SET amount_paise = 9900 WHERE item_id = $1`, idli)
		refused(t, a, sum, http.StatusConflict, "content_changed")
	})
	t.Run("approval_waiting", func(t *testing.T) {
		a := newAPIEnv(t)
		tiffin := a.category(restA, "Tiffin", 0)
		a.apiDish(a.owner, tiffin, "Idli")
		sum := a.preview(a.owner)["menu_sha256"]
		a.apiDish(a.admin, tiffin, "Vada")
		a.sendForApproval()
		if a.current(a.owner)["approval_waiting"] != true {
			t.Error("the waiting approval is not said")
		}
		refused(t, a, sum, http.StatusConflict, "approval_waiting")
	})
	t.Run("already_published", func(t *testing.T) {
		a := newAPIEnv(t)
		a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
		a.publishNow(a.owner)
		refused(t, a, a.preview(a.owner)["menu_sha256"], http.StatusConflict, "already_published")
	})
	t.Run("no hash", func(t *testing.T) {
		a := newAPIEnv(t)
		a.expect(a.owner, http.MethodPost, publications, map[string]any{}, http.StatusBadRequest, "")
		a.expect(a.owner, http.MethodPost, publications, map[string]any{"menu_sha256": "abc"}, http.StatusBadRequest, "")
	})
}

func TestPublishLeavesDraftsOut(t *testing.T) {
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	idli := a.apiDish(a.owner, tiffin, "Idli")
	vada := a.apiDish(a.admin, tiffin, "Vada")
	a.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		VALUES ($1, $2, $3, 2, 'Rava idli', decode(repeat('ab', 32), 'hex'), $4)`, uuid.New(), restA, idli, a.admin.user)
	photo, asset := a.teamPhoto(idli)
	look := a.teamBranding("Team look")

	cur := a.current(a.owner)
	left, _ := json.Marshal(cur["left_out"])
	if string(left) != `[{"item_id":"`+vada.String()+`","name":"Vada"}]` ||
		cur["left_out_photos"] != float64(1) || cur["left_out_branding"] != true {
		t.Errorf("left out %s, %v photos, branding %v", left, cur["left_out_photos"], cur["left_out_branding"])
	}
	a.publishNow(a.owner)

	if got := a.rows(`SELECT item_id::text FROM publication_items WHERE restaurant_id = $1`, restA); !slices.Equal(got, []string{idli.String()}) {
		t.Errorf("dishes of the version %v", got)
	}
	if got := a.rows(`SELECT state FROM photo_versions WHERE id = $1`, photo); got[0] != "superseded" {
		t.Errorf("the waiting photo is %s", got[0])
	}
	if got := a.rows(`SELECT state FROM branding_revisions WHERE id = $1`, look); got[0] != "superseded" {
		t.Errorf("the waiting branding is %s", got[0])
	}
	if n := a.count(`SELECT count(*) FROM menu_item_revisions WHERE state = 'draft'`); n != 2 {
		t.Errorf("%d drafts stay, want 2", n)
	}
	if n := a.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'photo_version.removed' AND target_id = $1`, photo); n != 1 {
		t.Errorf("%d records of the photo set aside", n)
	}
	if n := a.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'branding_revision.state_changed' AND target_id = $1`, look); n != 1 {
		t.Errorf("%d records of the branding set aside", n)
	}
	a.render(restA)
	doc := a.live(restA)
	if strings.Contains(doc, "Vada") || strings.Contains(doc, "Rava idli") || strings.Contains(doc, "Team look") {
		t.Errorf("the public answer: %s", doc)
	}
	if n := a.count(`SELECT count(*) FROM media_renditions WHERE asset_id = $1 AND published_name IS NOT NULL`, asset); n != 0 {
		t.Error("the waiting photo is public")
	}
}

func TestApprovedEarlierCanPublish(t *testing.T) {
	a := newAPIEnv(t)
	a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	earlier := now.Add(-48 * time.Hour)
	a.exec(`UPDATE restaurants SET onboarding_approved_at = $2, onboarding_approved_by = $3 WHERE id = $1`, restA, earlier, a.manager.user)
	if a.current(a.owner)["state"] != "not_published" {
		t.Fatal("published by the approval of the release before")
	}
	a.publishNow(a.owner)
	if n := a.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d versions", n)
	}
	// The approval stays as it was recorded.
	if n := a.count(`SELECT count(*) FROM restaurants WHERE id = $1 AND onboarding_approved_at = $2 AND onboarding_approved_by = $3`,
		restA, earlier, a.manager.user); n != 1 {
		t.Error("the approval was recorded again")
	}
}

func TestPublishTwiceAtOnce(t *testing.T) {
	a := newAPIEnv(t)
	a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	body := map[string]any{"menu_sha256": a.preview(a.owner)["menu_sha256"]}

	// Both wait for the restaurant row, then run one after the other. The row is
	// held on a connection of its own, so that the fixture's sees the waits.
	ctx := context.Background()
	hold, err := a.d.Pools.Platform.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, `SELECT 1 FROM restaurants WHERE id = $1 FOR UPDATE`, restA); err != nil {
		t.Fatal(err)
	}
	answers := make(chan *httptest.ResponseRecorder, 2)
	for _, c := range []*client{a.owner, a.manager} {
		go func() { answers <- a.send(c, http.MethodPost, app(restA, "/publications"), body, true) }()
	}
	a.waitForLocks(2)
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var got []string
	for range 2 {
		rec := <-answers
		var problem struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &problem)
		got = append(got, http.StatusText(rec.Code)+" "+problem.Code)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"Accepted ", "Conflict already_published"}) {
		t.Errorf("answers %q", got)
	}
	if n := a.count(`SELECT count(*) FROM publications`); n != 1 {
		t.Errorf("%d versions", n)
	}
}

// waitForLocks waits until n sessions of this database wait for a lock.
func (a *apiEnv) waitForLocks(n int) {
	a.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if a.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) >= n {
			return
		}
		if time.Now().After(deadline) {
			a.t.Fatalf("fewer than %d sessions wait for a lock", n)
		}
	}
}

func TestTeamCannotPublish(t *testing.T) {
	a := newAPIEnv(t)
	a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	body := map[string]any{"menu_sha256": a.preview(a.owner)["menu_sha256"]}
	for name, c := range map[string]*client{"menuly_admin": a.admin, "support": a.support, "photographer": a.photographer} {
		// There is no such route of the team, and its session is not one of the restaurant app.
		rec := a.send(c, http.MethodPost, adm(restA, "/publications"), body, false)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s on the admin route: %d", name, rec.Code)
		}
		asRestaurant := &client{user: c.user, app: a.owner.app, raw: c.raw, csrf: c.csrf}
		a.expect(asRestaurant, http.MethodPost, app(restA, "/publications"), body, http.StatusUnauthorized, "")
	}
	if n := a.count(`SELECT count(*) FROM publications`); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestPublicationIsolation(t *testing.T) {
	a := newAPIEnv(t)
	idli := a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	body := map[string]any{"menu_sha256": a.preview(a.owner)["menu_sha256"]}
	for _, call := range []struct{ method, tail string }{
		{http.MethodGet, "/publications/current"}, {http.MethodGet, "/publications/preview"}, {http.MethodPost, "/publications"},
	} {
		var send any
		if call.method == http.MethodPost {
			send = body
		}
		a.expect(a.stranger, call.method, app(restA, call.tail), send, http.StatusNotFound, "not_found")
	}
	// Bravo's own routes hold nothing of alpha.
	for _, tail := range []string{"/publications/current", "/publications/preview"} {
		rec := a.send(a.stranger, http.MethodGet, app(restB, tail), nil, true)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Idli") || strings.Contains(rec.Body.String(), idli.String()) {
			t.Errorf("%s of bravo: %d %s", tail, rec.Code, rec.Body.String())
		}
	}
	a.expect(a.stranger, http.MethodPost, app(restB, "/publications"), body, http.StatusConflict, "content_changed")
	if n := a.count(`SELECT count(*) FROM publications`); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestGateAfterPublish(t *testing.T) {
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	a.apiDish(a.admin, tiffin, "Vada") // free while the menu is prepared
	a.apiDish(a.owner, tiffin, "Idli")
	a.publishNow(a.owner)
	a.expect(a.admin, http.MethodPost, adm(restA, "/items"), map[string]any{"category_id": tiffin, "price_mode": "on_request",
		"content": map[string]any{"name_en": "Dosa"}, "prices": []any{}}, http.StatusConflict, "change_request_required")
}

func TestPreviewIsWhatGoesLive(t *testing.T) {
	a := newAPIEnv(t)
	tiffin := a.category(restA, "Tiffin", 0)
	idli := a.apiDish(a.owner, tiffin, "Idli")
	shown := a.photo(restA, idli)
	var shownAsset uuid.UUID
	if err := a.d.Admin.QueryRow(context.Background(), `SELECT source_asset_id FROM photo_versions WHERE id = $1`, shown).
		Scan(&shownAsset); err != nil {
		t.Fatal(err)
	}
	a.renditions(restA, shownAsset)
	a.branding(restA, "Alpha House")
	a.categoryName(restA, tiffin, "Tiffin", "ತಿಂಡಿ")
	// What waits and is not on the menu: a draft dish, a new name, a new photo, a new look.
	a.apiDish(a.admin, tiffin, "Vada")
	a.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		VALUES ($1, $2, $3, 2, 'Rava idli', decode(repeat('ab', 32), 'hex'), $4)`, uuid.New(), restA, idli, a.admin.user)
	waiting, _ := a.teamPhoto(idli)
	a.teamBranding("Team look")

	got := a.preview(a.owner)
	raw, err := json.Marshal(got["menu"])
	if err != nil {
		t.Fatal(err)
	}
	var preview content.Preview
	if err := json.Unmarshal(raw, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Name["en"] != "Alpha House" || len(preview.Categories) != 1 || len(preview.Categories[0].Dishes) != 1 {
		t.Fatalf("preview %s", raw)
	}
	dish := preview.Categories[0].Dishes[0]
	if dish.Names["en"] != "Idli" || dish.Photo == nil || *dish.Photo != shown || *dish.Photo == waiting {
		t.Fatalf("preview dish %+v", dish)
	}
	// What the team is told about before: the preview gives the first event.
	events := a.events("publication.preview_generated")
	if len(events) != 1 || !strings.Contains(events[0], `"items_added": 1`) {
		t.Errorf("preview events %v", events)
	}

	a.publishNow(a.owner)
	a.render(restA)

	// The version reads back as the preview showed it.
	a.do(restA, func(tx pgx.Tx) error {
		m, err := publishing.ReadVersion(context.Background(), tx, restA, 1)
		if err != nil {
			return err
		}
		version, err := content.PreviewOf(context.Background(), tx, restA, m, a.clock)
		if err != nil {
			return err
		}
		if want, have := asJSON(t, preview), asJSON(t, version); want != have {
			t.Errorf("preview %s\nversion %s", want, have)
		}
		return nil
	})
	// And the public answer is the preview, with its pictures named by their files.
	var live publishing.Document
	if err := json.Unmarshal([]byte(a.live(restA)), &live); err != nil {
		t.Fatal(err)
	}
	picture := live.Categories[0].Dishes[0].Photo
	if picture == nil {
		t.Fatal("the public dish has no picture")
	}
	name := a.rows(`SELECT DISTINCT split_part(published_name, '-', 1) FROM media_renditions WHERE asset_id = $1`, shownAsset)
	if len(name) != 1 || name[0] != picture.Name {
		t.Errorf("public picture %s, the approved photo is %v", picture.Name, name)
	}
	built, err := publishing.Build(preview, map[uuid.UUID]publishing.Picture{shown: *picture})
	if err != nil {
		t.Fatal(err)
	}
	if want, have := asJSON(t, built), asJSON(t, live); want != have {
		t.Errorf("preview %s\nlive    %s", want, have)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBehindAfterAFailedRender(t *testing.T) {
	a := newAPIEnv(t)
	idli := a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	a.pictured(restA, idli)
	is := func(step, state string, behind bool) {
		t.Helper()
		cur := a.current(a.owner)
		if cur["state"] != state || cur["behind"] != behind || (cur["published_at"] != nil) != (state != "not_published" && state != "going_live") {
			t.Errorf("%s: %v behind %v published %v", step, cur["state"], cur["behind"], cur["published_at"])
		}
	}
	is("before Publish", "not_published", false)
	a.publishNow(a.owner)
	is("before the render", "going_live", true)

	a.bucket.put = func(string) error { return errors.New("the bucket is away") }
	for attempt := 1; attempt <= 6; attempt++ {
		if err := a.run(restA, attempt); err == nil {
			t.Fatal("the render did not fail")
		}
	}
	is("after a failed render", "going_live", true)

	a.bucket.put = nil
	a.render(restA)
	is("after the retry", "live", false)

	// A later failure leaves the menu live and behind.
	a.exec(`UPDATE public_menus SET failed_at = now(), failed_code = 'copy_failed' WHERE restaurant_id = $1`, restA)
	is("after a later failure", "live", true)

	a.render(restA)

	// A Save whose new picture cannot be copied: a newer version than the live one.
	old := a.live(restA)
	a.pictured(restA, idli)
	a.changed(restA, a.change(livemenu.KindSave))
	is("saved, not rendered", "live", true)
	a.bucket.put = func(string) error { return errors.New("the bucket is away") }
	for attempt := 1; attempt <= 6; attempt++ {
		if err := a.run(restA, attempt); err == nil {
			t.Fatal("the render did not fail")
		}
	}
	is("after the Save failed", "live", true)
	if a.live(restA) != old {
		t.Error("a failed render changed the public answer")
	}
	a.bucket.put = nil
	a.render(restA)
	is("after the Save's retry", "live", false)
	if a.live(restA) == old {
		t.Error("the retry did not bring the Save out")
	}

	a.exec(`UPDATE restaurants SET status = 'paused' WHERE id = $1`, restA)
	is("paused", "paused", false)
}

// A menu on which a diner would see no dish is empty: it is not published, sent
// for approval or approved.
func TestMenuWithNothingToShow(t *testing.T) {
	for name, c := range map[string]struct{ hide, show string }{
		"dishes hidden": {`UPDATE menu_items SET visibility = 'hidden' WHERE restaurant_id = $1`,
			`UPDATE menu_items SET visibility = 'visible' WHERE restaurant_id = $1`},
		"category hidden": {`UPDATE menu_categories SET visibility = 'hidden' WHERE restaurant_id = $1`,
			`UPDATE menu_categories SET visibility = 'visible' WHERE restaurant_id = $1`},
		"sold out and not shown": {`UPDATE menu_items SET availability = 'unavailable', unavailable_display = 'hide'
				WHERE restaurant_id = $1`,
			`UPDATE menu_items SET availability = 'available', unavailable_display = NULL WHERE restaurant_id = $1`},
		"sold out, hidden by default": {`WITH d AS (UPDATE restaurants SET unavailable_default = 'hide' WHERE id = $1)
				UPDATE menu_items SET availability = 'unavailable' WHERE restaurant_id = $1`,
			`UPDATE menu_items SET availability = 'available' WHERE restaurant_id = $1`},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPIEnv(t)
			tiffin := a.category(restA, "Tiffin", 0)
			a.apiDish(a.owner, tiffin, "Idli")
			a.apiDish(a.admin, tiffin, "Vada")
			none := func(step string) {
				t.Helper()
				if n := a.count(`SELECT count(*) FROM publications`); n != 0 {
					t.Errorf("%s: %d versions", step, n)
				}
				if n := a.count(`SELECT count(*) FROM restaurants WHERE onboarding_approved_at IS NOT NULL`); n != 0 {
					t.Errorf("%s: onboarding ended", step)
				}
			}

			a.exec(c.hide, restA)
			a.expect(a.owner, http.MethodPost, app(restA, "/publications"),
				map[string]any{"menu_sha256": a.preview(a.owner)["menu_sha256"]}, http.StatusUnprocessableEntity, "menu_empty")
			none("Publish")
			a.expect(a.admin, http.MethodPost, adm(restA, "/onboarding-approvals"), map[string]any{}, http.StatusConflict, "menu_empty")
			none("send")

			// Sent while there was something to see, hidden before the decision.
			a.exec(c.show, restA)
			a.sendForApproval()
			a.exec(c.hide, restA)
			seen := a.expect(a.owner, http.MethodGet, app(restA, "/onboarding-approvals/current"), nil, http.StatusOK, "")
			a.expect(a.owner, http.MethodPost, app(restA, "/onboarding-approvals/"+seen["id"].(string)+"/approve"),
				map[string]any{"menu_sha256": seen["menu_sha256"], "dietary": []any{}}, http.StatusConflict, "menu_empty")
			none("approval")
			if n := a.count(`SELECT count(*) FROM review_requests WHERE state = 'sent_to_owner'`); n != 1 {
				t.Errorf("%d approvals still wait", n)
			}
		})
	}
}

// The preview shows diet and allergen details only once they are confirmed, so
// confirming them after the look changes what Publish would put out.
func TestPublishAfterADietConfirmation(t *testing.T) {
	a := newAPIEnv(t)
	idli := a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	a.detailed(restA, idli, "Idli", nil)
	seen := a.preview(a.owner)["menu_sha256"]
	a.exec(`UPDATE menu_item_revisions SET dietary_confirmed_by = $2, dietary_confirmed_at = now(), dietary_confirmed_via = 'app'
		WHERE item_id = $1 AND state = 'approved'`, idli, a.owner.user)
	a.expect(a.owner, http.MethodPost, app(restA, "/publications"), map[string]any{"menu_sha256": seen},
		http.StatusConflict, "content_changed")
	a.publishNow(a.owner)
}

func TestPublishAgainstTheApproval(t *testing.T) {
	for _, first := range []string{"publish", "approval"} {
		t.Run(first+" first", func(t *testing.T) {
			a := newAPIEnv(t)
			tiffin := a.category(restA, "Tiffin", 0)
			a.apiDish(a.owner, tiffin, "Idli")
			a.apiDish(a.admin, tiffin, "Vada")
			seen := a.sendForApproval()
			sum := a.preview(a.manager)["menu_sha256"]

			// Both wait for the restaurant row, in the order they are sent.
			ctx := context.Background()
			hold, err := a.d.Pools.Platform.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = hold.Rollback(ctx) }()
			if _, err := hold.Exec(ctx, `SELECT 1 FROM restaurants WHERE id = $1 FOR UPDATE`, restA); err != nil {
				t.Fatal(err)
			}
			published, approved := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
			calls := []func(){
				func() {
					published <- a.send(a.manager, http.MethodPost, app(restA, "/publications"), map[string]any{"menu_sha256": sum}, true)
				},
				func() {
					approved <- a.send(a.owner, http.MethodPost, app(restA, "/onboarding-approvals/"+seen["id"].(string)+"/approve"),
						map[string]any{"menu_sha256": seen["menu_sha256"], "dietary": []any{}}, true)
				},
			}
			want := "approval_waiting"
			if first == "approval" {
				slices.Reverse(calls)
				want = "already_published"
			}
			for n, call := range calls {
				go call()
				a.waitForLocks(n + 1)
			}
			if err := hold.Commit(ctx); err != nil {
				t.Fatal(err)
			}

			if rec := <-approved; rec.Code != http.StatusNoContent {
				t.Errorf("approve: %d %s", rec.Code, rec.Body.String())
			}
			if rec := <-published; rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), want) {
				t.Errorf("publish: %d %s, want %s", rec.Code, rec.Body.String(), want)
			}
			got := a.rows(`SELECT version_no || ' ' || kind || ' ' || (actor_user_id = $1)::text FROM publications`, a.owner.user)
			if !slices.Equal(got, []string{"1 first true"}) || len(a.renderJobs(restA)) != 1 {
				t.Errorf("versions %v, render jobs %v", got, a.renderJobs(restA))
			}
		})
	}
}
