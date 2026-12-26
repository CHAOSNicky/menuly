package media_test

// Each purpose has its own upload paths, because each needs another
// capability: menu pages, dish photos and the screenshot of a request.

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func appPhotoPath(rid uuid.UUID, rest ...string) string {
	return "/api/restaurants/" + rid.String() + "/photos/uploads" + strings.Join(rest, "")
}

func adminPhotoPath(rid uuid.UUID, rest ...string) string {
	return "/api/admin/restaurants/" + rid.String() + "/photos/uploads" + strings.Join(rest, "")
}

func proofPath(rid uuid.UUID, rest ...string) string {
	return "/api/admin/restaurants/" + rid.String() + "/change-requests/uploads" + strings.Join(rest, "")
}

type uploadRoute struct {
	name, purpose string
	path          func(uuid.UUID, ...string) string
	c             *client
}

// uploadRoutes are the four upload paths of restaurant A, each with a user who
// may use it.
func (e *env) uploadRoutes() []uploadRoute {
	e.t.Helper()
	admin := e.internalUser("menuly_admin")
	return []uploadRoute{
		{"menu pages", "menu_source", uploadsPath, admin},
		{"dish photos of the restaurant", "dish_photo", appPhotoPath, e.restaurantUser(restA, "owner")},
		{"dish photos of the team", "dish_photo", adminPhotoPath, admin},
		{"screenshots", "change_request_proof", proofPath, admin},
	}
}

func upload(purpose, contentType string) map[string]any {
	return map[string]any{"purpose": purpose, "filename": "masala dosa.jpg", "content_type": contentType, "byte_size": 1000}
}

// uploaded asks for an upload on the route and returns the asset ID.
func (e *env) uploaded(r uploadRoute, rid uuid.UUID) uuid.UUID {
	e.t.Helper()
	rec := e.send(r.c, http.MethodPost, r.path(rid), upload(r.purpose, "image/jpeg"))
	expect(e.t, r.name+" requests", rec, http.StatusCreated, "")
	return uuid.MustParse(decode(e.t, rec)["asset_id"].(string))
}

func TestUploadPathTakesOnlyItsPurpose(t *testing.T) {
	e := newEnv(t)
	routes := e.uploadRoutes()
	for _, r := range routes {
		for _, purpose := range []string{"menu_source", "dish_photo", "change_request_proof", "logo", ""} {
			name := purpose + " on " + r.name
			rec := e.send(r.c, http.MethodPost, r.path(restA), upload(purpose, "image/jpeg"))
			if purpose != r.purpose {
				expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
				if errs, _ := decode(t, rec)["errors"].(map[string]any); errs["purpose"] != "unknown" {
					t.Errorf("%s: errors %v, want purpose unknown", name, errs)
				}
				continue
			}
			expect(t, name, rec, http.StatusCreated, "")
			id := decode(t, rec)["asset_id"].(string)
			if n := e.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND restaurant_id = $2 AND purpose = $3
				AND uploaded_by = $4`, id, restA, purpose, r.c.user); n != 1 {
				t.Errorf("%s: %d stored uploads, want 1", name, n)
			}
		}
	}
	if n := e.count(`SELECT count(*) FROM media_assets`); n != len(routes) {
		t.Errorf("%d uploads stored, want %d", n, len(routes))
	}
}

func TestUploadOfOtherPurposeNotFound(t *testing.T) {
	e := newEnv(t)
	routes := e.uploadRoutes()
	ids := make([]uuid.UUID, len(routes))
	for i, r := range routes {
		ids[i] = e.uploaded(r, restA)
	}
	for i, made := range routes {
		for _, r := range routes {
			if r.purpose == made.purpose {
				continue
			}
			name := "the upload of " + made.name + " on " + r.name
			path := r.path(restA, "/", ids[i].String())
			expect(t, "read "+name, e.send(r.c, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
			expect(t, "complete "+name, e.send(r.c, http.MethodPost, path+"/complete", nil), http.StatusNotFound, "not_found")
		}
	}
	if n := e.count(`SELECT count(*) FROM media_assets WHERE completed_at IS NOT NULL`); n != 0 {
		t.Errorf("%d uploads confirmed through another path", n)
	}
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs enqueued", n)
	}
	// Its own path reads and completes it; the two dish photo paths share them.
	for i, made := range routes {
		for _, r := range routes {
			if r.purpose != made.purpose {
				continue
			}
			name := "the upload of " + made.name + " on " + r.name
			path := r.path(restA, "/", ids[i].String())
			expect(t, "read "+name, e.send(r.c, http.MethodGet, path, nil), http.StatusOK, "")
			expect(t, "complete "+name, e.send(r.c, http.MethodPost, path+"/complete", nil), http.StatusAccepted, "")
		}
	}
	if n := e.validateJobs(); n != len(routes) {
		t.Errorf("%d jobs, want %d", n, len(routes))
	}
}

func TestPhotoUploadRefusesPDFAndHEIC(t *testing.T) {
	e := newEnv(t)
	for _, r := range e.uploadRoutes() {
		if r.purpose == "menu_source" {
			continue
		}
		for content, code := range map[string]string{
			"application/pdf": "unsupported", "image/heic": "heic_not_supported", "image/heif": "heic_not_supported",
		} {
			name := content + " as " + r.name
			rec := e.send(r.c, http.MethodPost, r.path(restA), upload(r.purpose, content))
			expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
			if errs, _ := decode(t, rec)["errors"].(map[string]any); errs["content_type"] != code {
				t.Errorf("%s: errors %v, want content_type %s", name, errs, code)
			}
		}
		for _, content := range []string{"image/png", "image/webp"} {
			expect(t, content+" as "+r.name, e.send(r.c, http.MethodPost, r.path(restA), upload(r.purpose, content)),
				http.StatusCreated, "")
		}
	}
	if n := e.count(`SELECT count(*) FROM media_assets`); n != 6 {
		t.Errorf("%d uploads stored, want the 6 pictures", n)
	}
}

// refusedUpload checks that c gets status on the three endpoints of path, for
// an upload that exists.
func (e *env) refusedUpload(name string, c *client, path func(uuid.UUID, ...string) string, purpose string, id uuid.UUID, status int) {
	e.t.Helper()
	expect(e.t, name+" requests", e.send(c, http.MethodPost, path(restA), upload(purpose, "image/jpeg")), status, "")
	expect(e.t, name+" completes", e.send(c, http.MethodPost, path(restA, "/", id.String(), "/complete"), nil), status, "")
	expect(e.t, name+" reads", e.send(c, http.MethodGet, path(restA, "/", id.String()), nil), status, "")
}

// allowedUpload checks that c gets through on the three endpoints of path.
func (e *env) allowedUpload(name string, c *client, path func(uuid.UUID, ...string) string, purpose string) {
	e.t.Helper()
	id := e.uploaded(uploadRoute{name, purpose, path, c}, restA)
	expect(e.t, name+" reads", e.send(c, http.MethodGet, path(restA, "/", id.String()), nil), http.StatusOK, "")
	expect(e.t, name+" completes", e.send(c, http.MethodPost, path(restA, "/", id.String(), "/complete"), nil), http.StatusAccepted, "")
}

func TestPhotoUploadPermissions(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	id := e.uploaded(uploadRoute{"owner", "dish_photo", appPhotoPath, owner}, restA)
	e.refusedUpload("staff", e.restaurantUser(restA, "staff"), appPhotoPath, "dish_photo", id, http.StatusForbidden)
	// Support sees every restaurant but uploads no photos. A Photographer sees
	// no restaurant through these routes (doc 04 §6.1, D-41a), so for one it
	// does not exist.
	e.refusedUpload("support", e.internalUser("support"), adminPhotoPath, "dish_photo", id, http.StatusForbidden)
	e.refusedUpload("photographer", e.internalUser("photographer"), adminPhotoPath, "dish_photo", id, http.StatusNotFound)
	if n := e.count(`SELECT count(*) FROM media_assets`); n != 1 {
		t.Errorf("%d uploads stored by refused requests", n-1)
	}
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs enqueued by refused requests", n)
	}
	e.allowedUpload("owner", owner, appPhotoPath, "dish_photo")
	e.allowedUpload("manager", e.restaurantUser(restA, "manager"), appPhotoPath, "dish_photo")
	for _, role := range []string{"platform_owner", "menuly_admin"} {
		e.allowedUpload(role, e.internalUser(role), adminPhotoPath, "dish_photo")
	}
}

func TestProofUploadPermissions(t *testing.T) {
	e := newEnv(t)
	support := e.internalUser("support")
	for name, c := range map[string]*client{
		"support": support, "menuly admin": e.internalUser("menuly_admin"), "platform owner": e.internalUser("platform_owner"),
	} {
		e.allowedUpload(name, c, proofPath, "change_request_proof")
	}
	id := e.uploaded(uploadRoute{"support", "change_request_proof", proofPath, support}, restA)
	before := e.count(`SELECT count(*) FROM media_assets`)
	e.refusedUpload("photographer", e.internalUser("photographer"), proofPath, "change_request_proof", id, http.StatusNotFound)
	if n := e.count(`SELECT count(*) FROM media_assets`); n != before {
		t.Errorf("%d uploads stored by refused requests", n-before)
	}
	// Recording requests opens no menu upload.
	menu, _ := e.requested(e.internalUser("menuly_admin"), restA)
	expect(t, "support reads a menu upload", e.send(support, http.MethodGet, uploadsPath(restA, "/", menu.String()), nil),
		http.StatusForbidden, "")
	expect(t, "support reads it as a screenshot", e.send(support, http.MethodGet, proofPath(restA, "/", menu.String()), nil),
		http.StatusNotFound, "not_found")
}

func TestPhotoUploadOfOtherRestaurantNotFound(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	ownerA, ownerB := e.restaurantUser(restA, "owner"), e.restaurantUser(restB, "owner")
	photo := e.uploaded(uploadRoute{"owner B", "dish_photo", appPhotoPath, ownerB}, restB)
	proof := e.uploaded(uploadRoute{"team", "change_request_proof", proofPath, admin}, restB)
	routes := []struct {
		uploadRoute
		id uuid.UUID
	}{
		{uploadRoute{"owner A", "dish_photo", appPhotoPath, ownerA}, photo},
		{uploadRoute{"team photos", "dish_photo", adminPhotoPath, admin}, photo},
		{uploadRoute{"team screenshots", "change_request_proof", proofPath, admin}, proof},
	}
	for _, r := range routes {
		for name, id := range map[string]string{
			"another restaurant's upload": r.id.String(), "an unknown upload": uuid.NewString(), "not an ID": "nonsense",
		} {
			path := r.path(restA, "/", id)
			expect(t, r.name+" reads "+name, e.send(r.c, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
			expect(t, r.name+" completes "+name, e.send(r.c, http.MethodPost, path+"/complete", nil), http.StatusNotFound, "not_found")
		}
		unknown := r.path(uuid.New())
		expect(t, r.name+" requests at an unknown restaurant",
			e.send(r.c, http.MethodPost, unknown, upload(r.purpose, "image/jpeg")), http.StatusNotFound, "not_found")
	}
	// The owner of restaurant A is no member of B.
	e.refusedUpload("owner A at restaurant B", ownerA, func(_ uuid.UUID, rest ...string) string {
		return appPhotoPath(restB, rest...)
	}, "dish_photo", photo, http.StatusNotFound)
	if n := e.count(`SELECT count(*) FROM media_assets`); n != 2 {
		t.Errorf("%d uploads stored, want 2", n)
	}
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs enqueued", n)
	}
}

// earlier stores n uploads of the purpose for rid, asked for age ago.
func (e *env) earlier(rid uuid.UUID, purpose string, n int, age string) {
	e.t.Helper()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by, created_at)
		SELECT gen_random_uuid(), $1, $2, 'menuly-test', 'media/quarantine/' || gen_random_uuid(), (SELECT id FROM users LIMIT 1),
			now() - $4::interval
		FROM generate_series(1, $3)`, rid, purpose, n, age)
}

// TestPhotoUploadLimit (D-186): one restaurant asks for at most 400 dish photos
// in 24 hours, the restaurant and the team together.
func TestPhotoUploadLimit(t *testing.T) {
	e := newEnv(t)
	owner, ownerB, admin := e.restaurantUser(restA, "owner"), e.restaurantUser(restB, "owner"), e.internalUser("menuly_admin")
	photo := upload("dish_photo", "image/jpeg")
	e.earlier(restA, "dish_photo", 399, "23 hours 59 minutes")
	e.earlier(restA, "dish_photo", 50, "24 hours 1 minute") // no longer counted
	e.earlier(restA, "menu_source", 50, "1 hour")           // not dish photos
	expect(t, "photo 400", e.send(owner, http.MethodPost, appPhotoPath(restA), photo), http.StatusCreated, "")
	before := e.count(`SELECT count(*) FROM media_assets`)
	expect(t, "photo 401", e.send(owner, http.MethodPost, appPhotoPath(restA), photo), http.StatusTooManyRequests, "photo_limit")
	expect(t, "photo 401 by the team", e.send(admin, http.MethodPost, adminPhotoPath(restA), photo), http.StatusTooManyRequests, "photo_limit")
	if n := e.count(`SELECT count(*) FROM media_assets`); n != before {
		t.Errorf("%d uploads stored by refused requests", n-before)
	}
	// The other uploads and the other restaurants go on.
	expect(t, "a menu page", e.send(admin, http.MethodPost, uploadsPath(restA), upload("menu_source", "image/jpeg")), http.StatusCreated, "")
	expect(t, "a screenshot", e.send(admin, http.MethodPost, proofPath(restA), upload("change_request_proof", "image/jpeg")), http.StatusCreated, "")
	expect(t, "restaurant B", e.send(ownerB, http.MethodPost, appPhotoPath(restB), photo), http.StatusCreated, "")
}

// TestPhotoUploadLimitAtOnce: the requests of one restaurant are counted one
// after the other, so several at once do not pass the limit together.
func TestPhotoUploadLimitAtOnce(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	e.earlier(restA, "dish_photo", 398, "1 hour")
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.send(owner, http.MethodPost, appPhotoPath(restA), upload("dish_photo", "image/jpeg")).Code
		}()
	}
	wg.Wait()
	got := map[int]int{}
	for _, c := range codes {
		got[c]++
	}
	if got[http.StatusCreated] != 2 || got[http.StatusTooManyRequests] != 6 {
		t.Errorf("answers %v, want 2 created and 6 refused", got)
	}
}
