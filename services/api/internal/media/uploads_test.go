package media_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

func uploadsPath(rid uuid.UUID, rest ...string) string {
	return "/api/admin/restaurants/" + rid.String() + "/uploads" + strings.Join(rest, "")
}

func menuPage() map[string]any {
	return map[string]any{"purpose": "menu_source", "filename": "menu page 1.jpg", "content_type": "image/jpeg", "byte_size": 1000}
}

// requested asks for an upload as c and returns the asset ID and the answer.
func (e *env) requested(c *client, rid uuid.UUID) (uuid.UUID, map[string]any) {
	e.t.Helper()
	rec := e.send(c, http.MethodPost, uploadsPath(rid), menuPage())
	expect(e.t, "request an upload", rec, http.StatusCreated, "")
	m := decode(e.t, rec)
	return uuid.MustParse(m["asset_id"].(string)), m
}

func (e *env) validateJobs() int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'media.validate'`)
}

func TestUploadKeyIsUnderQuarantine(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, answer := e.requested(admin, restA)

	fields := map[string]string{}
	for k, v := range answer["fields"].(map[string]any) {
		fields[k] = v.(string)
	}
	want := "media/quarantine/" + restA.String() + "/" + id.String()
	if fields["key"] != want {
		t.Errorf("key %q, want %q", fields["key"], want)
	}
	if status := mediatest.Post(t, media.Upload{URL: answer["url"].(string), Fields: fields}, []byte("jpeg bytes")); status/100 != 2 {
		t.Errorf("the signed form answered %d", status)
	}
	if n := e.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND restaurant_id = $2 AND storage_key = $3
		AND purpose = 'menu_source' AND validation_state = 'pending' AND uploaded_by = $4
		AND original_filename = 'menu page 1.jpg' AND byte_size = 1000`, id, restA, want, admin.user); n != 1 {
		t.Errorf("%d stored uploads, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'media.upload_requested' AND restaurant_id = $1
		AND target_id = $2 AND actor_user_id = $3 AND payload = '{"purpose":"menu_source","declared_bytes":1000}'`,
		restA, id, admin.user); n != 1 {
		t.Errorf("%d media.upload_requested events, want 1", n)
	}
}

func TestUploadRefusesBadInput(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	for name, change := range map[string]struct {
		field string
		value any
	}{
		"another purpose": {"purpose", "logo"},
		// Their own paths need their own capabilities.
		"a dish photo here": {"purpose", "dish_photo"},
		"a screenshot here": {"purpose", "change_request_proof"},
		"an HTML file":      {"content_type", "text/html"},
		"an SVG picture":    {"content_type", "image/svg+xml"},
		"no size":           {"byte_size", 0},
		"over 25 MB":        {"byte_size", media.MaxUploadBytes + 1},
		"no file name":      {"filename", "  "},
		"a long file name":  {"filename", strings.Repeat("a", 256)},
		"a line break":      {"filename", "menu\n.jpg"},
	} {
		body := menuPage()
		body[change.field] = change.value
		rec := e.send(admin, http.MethodPost, uploadsPath(restA), body)
		expect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if errs, _ := decode(t, rec)["errors"].(map[string]any); errs[change.field] == nil {
			t.Errorf("%s: errors %v do not name %s", name, errs, change.field)
		}
	}
	if n := e.count(`SELECT count(*) FROM media_assets`); n != 0 {
		t.Errorf("%d uploads stored", n)
	}
	// HEIC is not accepted (D-181); its own code lets the page say what to do.
	for _, ct := range []string{"image/heic", "image/heif"} {
		body := menuPage()
		body["content_type"] = ct
		rec := e.do(admin, http.MethodPost, uploadsPath(restA), body)
		expect(t, ct, rec, http.StatusUnprocessableEntity, "validation")
		if errs, _ := decode(t, rec)["errors"].(map[string]any); errs["content_type"] != "heic_not_supported" {
			t.Errorf("%s: errors %v, want heic_not_supported", ct, errs)
		}
	}
	for _, ct := range []string{"image/png", "image/webp", "application/pdf"} {
		body := menuPage()
		body["content_type"] = ct
		expect(t, ct, e.send(admin, http.MethodPost, uploadsPath(restA), body), http.StatusCreated, "")
	}
}

func TestUploadNeedsDraftEdit(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, _ := e.requested(admin, restA)
	// Support sees every restaurant but edits no drafts. A Photographer sees no
	// restaurant through these routes (D-08), so for one it does not exist.
	for role, status := range map[string]int{"support": http.StatusForbidden, "photographer": http.StatusNotFound} {
		c := e.internalUser(role)
		expect(t, role+" requests", e.send(c, http.MethodPost, uploadsPath(restA), menuPage()), status, "")
		expect(t, role+" completes", e.send(c, http.MethodPost, uploadsPath(restA, "/", id.String(), "/complete"), nil), status, "")
		expect(t, role+" reads", e.send(c, http.MethodGet, uploadsPath(restA, "/", id.String()), nil), status, "")
	}
	owner := e.internalUser("platform_owner")
	expect(t, "platform owner requests", e.send(owner, http.MethodPost, uploadsPath(restA), menuPage()), http.StatusCreated, "")
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs enqueued by refused requests", n)
	}
}

func TestUploadOfOtherRestaurantNotFound(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, _ := e.requested(admin, restB)
	for name, path := range map[string]string{
		"another restaurant's upload": uploadsPath(restA, "/", id.String()),
		"an unknown upload":           uploadsPath(restA, "/", uuid.NewString()),
		"not an ID":                   uploadsPath(restA, "/nonsense"),
	} {
		expect(t, "read "+name, e.send(admin, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expect(t, "complete "+name, e.send(admin, http.MethodPost, path+"/complete", nil), http.StatusNotFound, "not_found")
	}
	expect(t, "unknown restaurant", e.send(admin, http.MethodPost, uploadsPath(uuid.New()), menuPage()), http.StatusNotFound, "not_found")
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs enqueued", n)
	}
}

func TestCompleteTwiceEnqueuesOnce(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, _ := e.requested(admin, restA)
	path := uploadsPath(restA, "/", id.String(), "/complete")
	for _, name := range []string{"first", "second"} {
		rec := e.send(admin, http.MethodPost, path, nil)
		expect(t, name, rec, http.StatusAccepted, "")
		if decode(t, rec)["state"] != "pending" {
			t.Errorf("%s answered %s", name, rec.Body.String())
		}
	}
	if n := e.validateJobs(); n != 1 {
		t.Fatalf("%d jobs, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'media.validate'
		AND args = jsonb_build_object('restaurant_id', $1::text, 'asset_id', $2::text)`, restA.String(), id.String()); n != 1 {
		t.Errorf("the job's args are not the restaurant and the upload")
	}
	// A job River has already finished and removed is not enqueued again.
	e.exec(`DELETE FROM river.river_job`)
	expect(t, "third", e.send(admin, http.MethodPost, path, nil), http.StatusAccepted, "")
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs after the third completion, want 0", n)
	}
}

func TestUploadStateReadable(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, _ := e.requested(admin, restA)
	read := func() map[string]any {
		t.Helper()
		rec := e.send(admin, http.MethodGet, uploadsPath(restA, "/", id.String()), nil)
		expect(t, "read", rec, http.StatusOK, "")
		return decode(t, rec)
	}
	if m := read(); m["state"] != "pending" || m["rejection_reason"] != nil || m["page_count"] != nil {
		t.Errorf("a new upload reads %v", m)
	}
	e.exec(`UPDATE media_assets SET validation_state = 'rejected', rejection_reason = 'wrong_type' WHERE id = $1`, id)
	if m := read(); m["state"] != "rejected" || m["rejection_reason"] != "wrong_type" {
		t.Errorf("a rejected upload reads %v", m)
	}
	// A checked upload is not checked again.
	expect(t, "complete after the check", e.send(admin, http.MethodPost, uploadsPath(restA, "/", id.String(), "/complete"), nil), http.StatusAccepted, "")
	if n := e.validateJobs(); n != 0 {
		t.Errorf("%d jobs for a checked upload", n)
	}
	e.exec(`UPDATE media_assets SET validation_state = 'valid', rejection_reason = NULL, page_count = 3 WHERE id = $1`, id)
	if m := read(); m["state"] != "valid" || m["page_count"] != float64(3) {
		t.Errorf("a valid upload reads %v", m)
	}
}

func TestUploadWithoutStorageFails(t *testing.T) {
	e := newEnvWith(t, dbtest.New(t), nil)
	admin := e.internalUser("menuly_admin")
	// Not through send: the contract describes no 500.
	if rec := e.do(admin, http.MethodPost, uploadsPath(restA), menuPage()); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM media_assets`); n != 0 {
		t.Errorf("%d uploads stored", n)
	}
}

// The API's role reads a restaurant's uploads and confirms them; only the
// worker says what a file is.
func TestTenantCannotMarkUploadValid(t *testing.T) {
	e := newEnv(t)
	admin := e.internalUser("menuly_admin")
	id, _ := e.requested(admin, restA)
	ctx := context.Background()
	as := func(rid uuid.UUID, sql string) (rows int64, err error) {
		err = db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: rid}, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, sql, id)
			rows = tag.RowsAffected()
			return err
		})
		return rows, err
	}
	for name, sql := range map[string]string{
		"mark it valid": `UPDATE media_assets SET validation_state = 'valid' WHERE id = $1`,
		"delete it":     `DELETE FROM media_assets WHERE id = $1`,
		"add a page": `INSERT INTO media_pages (restaurant_id, asset_id, page_no, storage_key, width, height)
			VALUES (app_current_restaurant(), $1, 1, 'media/menu-pages/x.jpg', 1, 1)`,
	} {
		_, err := as(restA, sql)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("%s: %v, want permission denied", name, err)
		}
	}
	if n, err := as(restB, `UPDATE media_assets SET completed_at = now() WHERE id = $1`); err != nil || n != 0 {
		t.Errorf("another restaurant confirmed %d rows, %v", n, err)
	}
	if n, err := as(restB, `SELECT 1 FROM media_assets WHERE id = $1`); err != nil || n != 0 {
		t.Errorf("another restaurant sees %d rows, %v", n, err)
	}
}
