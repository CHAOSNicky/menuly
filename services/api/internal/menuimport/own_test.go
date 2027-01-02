package menuimport_test

// The restaurant's own upload (D-116, D-137, D-202): an Owner or Manager
// uploads, reads and checks, and neither side sees the other's files.

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
)

// appPath is a menu upload route of the restaurant dashboard.
func appPath(rid uuid.UUID, rest ...string) string {
	return "/api/restaurants/" + rid.String() + "/menu-imports" + strings.Join(rest, "")
}

// filesTail marks a call on the restaurant's menu files, which stand beside
// the uploads.
const filesTail = "files:"

func filesPath(rid uuid.UUID, rest ...string) string {
	return "/api/restaurants/" + rid.String() + "/menu-import-files" + strings.Join(rest, "")
}

// route is the path of a call's tail, on the uploads or on their files.
func route(rid uuid.UUID, tail string) string {
	if rest, ok := strings.CutPrefix(tail, filesTail); ok {
		return filesPath(rid, rest)
	}
	return appPath(rid, tail)
}

// as makes c, a person of a restaurant, the one who acts.
func (s *suite) as(c *client) *suite {
	s.by, s.at, s.purpose = c, appPath, media.PurposeMenuSourceOwn
	return s
}

// team makes the team the one who acts.
func (s *suite) team() *suite {
	s.by, s.at, s.purpose = s.admin, path, media.PurposeMenuSource
	return s
}

func newOwnSuite(t *testing.T) (*suite, *client) {
	t.Helper()
	s := newSuite(t)
	owner := s.restaurantUser(restA, "owner")
	return s.as(owner), owner
}

// call is one request of the menu upload.
type call struct {
	method, tail string
	body         any
}

// importCalls are the routes on one import, but for adding it to the menu.
func importCalls(id, row string) []call {
	mid := "/" + id
	return []call{
		{http.MethodGet, mid, nil},
		{http.MethodPost, mid + "/retry", nil},
		{http.MethodPost, mid + "/discard", nil},
		{http.MethodPost, mid + "/rows", map[string]any{"kind": "category", "texts": []any{}}},
		{http.MethodPatch, mid + "/rows/" + row, map[string]any{"version": 1, "review_state": "rejected"}},
		{http.MethodGet, mid + "/translation-estimate", nil},
		{http.MethodPost, mid + "/translate", nil},
	}
}

func TestSidesDoNotMix(t *testing.T) {
	s, owner := newOwnSuite(t)
	own := s.upload(restA, 1, "valid")
	theirs := s.uploadOf(media.PurposeMenuSource, restA, 1, "valid")
	s.reader.pages[key(own, 1)] = section("Dosa", "Idli=40")
	s.reader.pages[key(theirs, 1)] = section("Dosa", "Vada=40")
	ownID := s.start([]uuid.UUID{own}, "en")
	s.read(ownID)
	ownRow := s.detail(ownID).Rows[0].ID
	teamID := s.team().start([]uuid.UUID{theirs}, "en")
	s.read(teamID)
	teamRow := s.detail(teamID).Rows[0].ID

	for _, c := range importCalls(teamID.String(), teamRow) {
		expect(t, "the restaurant on the team's: "+c.method+" "+c.tail,
			s.send(owner, c.method, route(restA, c.tail), c.body), http.StatusNotFound, "not_found")
	}
	for _, c := range append(importCalls(ownID.String(), ownRow), call{http.MethodPost, "/" + ownID.String() + "/apply", nil}) {
		expect(t, "the team on the restaurant's: "+c.method+" "+c.tail,
			s.send(s.admin, c.method, path(restA, c.tail), c.body), http.StatusNotFound, "not_found")
	}
	for who, want := range map[*client]struct {
		url      string
		has, not uuid.UUID
	}{owner: {appPath(restA), ownID, teamID}, s.admin: {path(restA), teamID, ownID}} {
		rec := s.send(who, http.MethodGet, want.url, nil)
		expect(t, "list", rec, http.StatusOK, "")
		if b := rec.Body.String(); !strings.Contains(b, want.has.String()) || strings.Contains(b, want.not.String()) {
			t.Errorf("%s lists %s", want.url, b)
		}
	}
	// Neither starts from, completes or reads the other's file.
	for name, c := range map[string]struct {
		by    *client
		base  string
		asset uuid.UUID
		files string
	}{
		"the restaurant": {owner, appPath(restA), theirs, filesPath(restA, "/")},
		"the team":       {s.admin, path(restA), own, "/api/admin/restaurants/" + restA.String() + "/uploads/"},
	} {
		expect(t, name+" starts", s.send(c.by, http.MethodPost, c.base,
			map[string]any{"asset_ids": []uuid.UUID{c.asset}, "locales": []string{"en"}}), http.StatusNotFound, "not_found")
		expect(t, name+" estimates", s.send(c.by, http.MethodGet, c.base+"/estimate?asset_ids="+c.asset.String(), nil),
			http.StatusNotFound, "not_found")
		expect(t, name+" reads", s.send(c.by, http.MethodGet, c.files+c.asset.String(), nil), http.StatusNotFound, "not_found")
		expect(t, name+" completes", s.send(c.by, http.MethodPost, c.files+c.asset.String()+"/complete", nil),
			http.StatusNotFound, "not_found")
	}
	if n := s.count(`SELECT count(*) FROM menu_imports`); n != 2 {
		t.Errorf("%d imports, want 2", n)
	}
}

func TestRestaurantUploadsAndReads(t *testing.T) {
	s := newSuite(t)
	for _, role := range []string{"owner", "manager"} {
		who := s.restaurantUser(restA, role)
		s.as(who)
		for _, kind := range []string{"image/jpeg", "application/pdf"} {
			rec := s.send(who, http.MethodPost, filesPath(restA),
				map[string]any{"purpose": "menu_source_own", "filename": "menu", "content_type": kind, "byte_size": 1000})
			expect(t, role+" asks to upload "+kind, rec, http.StatusCreated, "")
		}
		// The team's kind of file is not the restaurant's to make.
		expect(t, role+" asks for the team's kind", s.send(who, http.MethodPost, filesPath(restA),
			map[string]any{"purpose": "menu_source", "filename": "menu", "content_type": "image/jpeg", "byte_size": 1000}),
			http.StatusUnprocessableEntity, "validation")

		asset := s.upload(restA, 1, "valid")
		s.reader.pages[key(asset, 1)] = section("Dosa", "Masala Dosa=₹80")
		rec := s.send(who, http.MethodGet, appPath(restA, "/estimate?asset_ids=", asset.String()), nil)
		expect(t, role+" estimates", rec, http.StatusOK, "")
		if m := decode(t, rec); m["pages"] != float64(1) {
			t.Errorf("%s: estimate %v", role, m)
		}
		id := s.start([]uuid.UUID{asset}, "en")
		s.read(id)
		d := s.detail(id)
		if d.State != "ready" || len(d.Rows) != 2 || d.Pages[0].URL == "" {
			t.Fatalf("%s: %+v", role, d)
		}
		dishRow := d.Rows[1]
		expect(t, role+" corrects", s.send(who, http.MethodPatch, appPath(restA, "/", id.String(), "/rows/", dishRow.ID),
			map[string]any{"version": 1, "prices": []any{map[string]any{"label_code": "", "amount_paise": 9000}}}), http.StatusOK, "")
		expect(t, role+" accepts the section", s.send(who, http.MethodPatch, appPath(restA, "/", id.String(), "/rows/", d.Rows[0].ID),
			map[string]any{"version": 1, "review_state": "accepted"}), http.StatusOK, "")
		expect(t, role+" accepts the dish", s.send(who, http.MethodPatch, appPath(restA, "/", id.String(), "/rows/", dishRow.ID),
			map[string]any{"version": 2, "review_state": "accepted"}), http.StatusOK, "")
		expect(t, role+" adds a row", s.send(who, http.MethodPost, appPath(restA, "/", id.String(), "/rows"),
			map[string]any{"kind": "category", "texts": []any{map[string]any{"field": "name", "position": 0, "locale": "en", "text": "Soups"}}}),
			http.StatusCreated, "")
	}
	if n := s.count(`SELECT count(*) FROM menu_imports WHERE side = 'restaurant'`); n != 2 {
		t.Errorf("%d restaurant imports, want 2", n)
	}
	if n := s.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'import.created' AND payload->>'side' = 'restaurant'`); n != 2 {
		t.Errorf("%d events name the side, want 2", n)
	}
}

func TestPageLimitIsShared(t *testing.T) {
	s, owner := newOwnSuite(t)
	s.used(20, time.Now())
	asset := s.upload(restA, 11, "valid")
	rec := s.send(owner, http.MethodPost, appPath(restA), map[string]any{"asset_ids": []uuid.UUID{asset}, "locales": []string{"en"}})
	expect(t, "over the limit", rec, http.StatusConflict, "daily_page_limit")
	if left := pagesLeft(t, decode(t, rec)); left != "10" {
		t.Errorf("pages_left %q", left)
	}
}

func TestImportPermissions(t *testing.T) {
	s, owner := newOwnSuite(t)
	asset := s.upload(restA, 1, "valid")
	s.reader.pages[key(asset, 1)] = section("Dosa", "Idli=40")
	id := s.start([]uuid.UUID{asset}, "en", "kn")
	s.read(id)
	rowID := s.detail(id).Rows[0].ID
	mid := "/" + id.String()
	start := map[string]any{"asset_ids": []uuid.UUID{asset}, "locales": []string{"en"}}
	file := map[string]any{"purpose": "menu_source_own", "filename": "menu.jpg", "content_type": "image/jpeg", "byte_size": 1000}
	reads := []call{
		{http.MethodGet, "", nil},
		{http.MethodGet, "/estimate?asset_ids=" + asset.String(), nil},
		{http.MethodGet, mid, nil},
		{http.MethodGet, mid + "/translation-estimate", nil},
		{http.MethodGet, filesTail + "/" + asset.String(), nil},
	}
	writes := []call{
		{http.MethodPost, "", start},
		{http.MethodPost, mid + "/retry", nil},
		{http.MethodPost, mid + "/discard", nil},
		{http.MethodPost, mid + "/rows", map[string]any{"kind": "category", "texts": []any{}}},
		{http.MethodPatch, mid + "/rows/" + rowID, map[string]any{"version": 1, "review_state": "rejected"}},
		{http.MethodPost, mid + "/translate", nil},
		{http.MethodPost, filesTail, file},
		{http.MethodPost, filesTail + "/" + asset.String() + "/complete", nil},
	}
	staff, other := s.restaurantUser(restA, "staff"), s.restaurantUser(restB, "owner")
	for _, c := range append(slices.Clone(reads), writes...) {
		name := c.method + " " + c.tail
		expect(t, "Staff "+name, s.send(staff, c.method, route(restA, c.tail), c.body), http.StatusForbidden, "")
		expect(t, "another restaurant "+name, s.send(other, c.method, route(restA, c.tail), c.body), http.StatusNotFound, "")
	}
	// Their own restaurant's paths do not reach this one's upload or files.
	for _, c := range importCalls(id.String(), rowID) {
		expect(t, "by another restaurant's id "+c.method+" "+c.tail,
			s.send(other, c.method, appPath(restB, c.tail), c.body), http.StatusNotFound, "not_found")
	}
	expect(t, "another restaurant's file", s.send(other, http.MethodGet, filesPath(restB, "/", asset.String()), nil),
		http.StatusNotFound, "not_found")

	s.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)
	for _, c := range reads {
		expect(t, "read-only "+c.method+" "+c.tail, s.send(owner, c.method, route(restA, c.tail), c.body), http.StatusOK, "")
	}
	for _, c := range writes {
		expect(t, "read-only "+c.method+" "+c.tail, s.send(owner, c.method, route(restA, c.tail), c.body),
			http.StatusForbidden, "restaurant_read_only")
	}
	if n := s.count(`SELECT count(*) FROM menu_imports WHERE state <> 'ready'`); n != 0 {
		t.Error("a refused request changed the upload")
	}
}

func TestMenuFileLimit(t *testing.T) {
	s, owner := newOwnSuite(t)
	add := func(n int, at time.Time) {
		for range n {
			s.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by, created_at)
				VALUES ($1, $2, 'menu_source_own', $3, $4, $5, $6)`, uuid.New(), restA, s.storage.Bucket(), uuid.NewString(), owner.user, at)
		}
	}
	add(5, time.Now().Add(-25*time.Hour))
	add(99, time.Now())
	file := map[string]any{"purpose": "menu_source_own", "filename": "menu.jpg", "content_type": "image/jpeg", "byte_size": 1000}
	expect(t, "the 100th", s.send(owner, http.MethodPost, filesPath(restA), file), http.StatusCreated, "")
	expect(t, "the 101st", s.send(owner, http.MethodPost, filesPath(restA), file), http.StatusTooManyRequests, "menu_file_limit")
	file["purpose"] = "menu_source"
	expect(t, "the team's", s.send(s.admin, http.MethodPost, "/api/admin/restaurants/"+restA.String()+"/uploads", file),
		http.StatusCreated, "")
}

// translated records characters sent for translating an upload.
func (s *suite) translated(importID uuid.UUID, characters int, at time.Time) {
	s.t.Helper()
	s.exec(`INSERT INTO ai_runs (id, restaurant_id, purpose, provider, model, prompt_version, input_ref, started_at)
		VALUES ($1, $2, 'translation', 'test', 'test-translate', 'translate.v1', $3, $4)`, uuid.New(), restA,
		map[string]any{"import_id": importID, "characters": characters}, at)
}

func (c *check) jobsWaiting() int {
	c.t.Helper()
	return c.count(`SELECT count(*) FROM river.river_job WHERE kind = $1`, menuimport.TranslateKind)
}

func TestTranslationLimit(t *testing.T) {
	s, owner := newOwnSuite(t)
	own := checkOf(s, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}))
	own.acceptAll()
	translate := appPath(restA, "/", own.id.String(), "/translate")

	// "Dosa" and "Idli" are 8 characters: 199,993 used leaves no room for them.
	s.translated(own.id, 199_993, time.Now())
	expect(t, "over the limit", s.send(owner, http.MethodPost, translate, nil), http.StatusConflict, "daily_translation_limit")
	if n := own.jobsWaiting(); n != 0 {
		t.Fatalf("%d jobs queued", n)
	}
	// What was sent more than 24 hours ago does not count.
	s.exec(`UPDATE ai_runs SET started_at = now() - interval '25 hours' WHERE purpose = 'translation'`)
	s.translated(own.id, 199_992, time.Now())
	expect(t, "at the limit", s.send(owner, http.MethodPost, translate, nil), http.StatusAccepted, "")

	// A second upload uses the rest before the job runs: nothing is sent.
	s.translated(own.id, 1, time.Now())
	own.run()
	if sent := own.translator.sent(); len(sent) != 0 {
		t.Errorf("sent %v", sent)
	}
	if n := s.count(`SELECT count(*) FROM menu_imports WHERE id = $1 AND translate_error = 'daily_translation_limit'
		AND translate_until IS NULL`, own.id); n != 1 {
		t.Error("the job did not stop with the reason")
	}

	// The team is not refused, and what it sends does not count.
	s.team()
	theirs := checkOf(s, []string{"en", "kn"}, dish("40", map[string]string{"en": "Vada"}))
	theirs.acceptAll()
	theirs.translate()
	if got := theirs.translator.sent(); !slices.Equal(got, []string{"en>kn Dosa", "en>kn Vada"}) {
		t.Errorf("the team sent %v", got)
	}
	s.exec(`DELETE FROM ai_runs WHERE purpose = 'translation'`)
	s.translated(theirs.id, 500_000, time.Now())
	s.as(owner)
	expect(t, "after the team", s.send(owner, http.MethodPost, translate, nil), http.StatusAccepted, "")
	own.run()
	if len(own.translator.sent()) == 0 {
		t.Error("nothing sent for the restaurant")
	}
}
