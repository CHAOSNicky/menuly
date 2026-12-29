package media_test

// The logo and the cover of a restaurant's branding: what may be uploaded, the
// pictures made of them and how many a day.

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/media"
)

func appBrandingPath(rid uuid.UUID, rest ...string) string {
	return "/api/restaurants/" + rid.String() + "/branding/uploads" + strings.Join(rest, "")
}

func adminBrandingPath(rid uuid.UUID, rest ...string) string {
	return "/api/admin/restaurants/" + rid.String() + "/branding/uploads" + strings.Join(rest, "")
}

// checkedPicture uploads data as the purpose by the restaurant's Owner, runs
// the check and returns the asset and its state.
func (c *checks) checkedPicture(owner *client, purpose string, data []byte) (uuid.UUID, map[string]any) {
	c.t.Helper()
	id := c.uploaded(uploadRoute{"the " + purpose, purpose, appBrandingPath, owner}, restA)
	rec := c.send(owner, http.MethodPost, appBrandingPath(restA, "/", id.String(), "/complete"), nil)
	expect(c.t, "complete", rec, http.StatusAccepted, "")
	if err := c.storage.Put(context.Background(), quarantineKey(restA, id), "application/octet-stream", bytes.NewReader(data)); err != nil {
		c.t.Fatal(err)
	}
	c.run(restA, id)
	rec = c.send(owner, http.MethodGet, appBrandingPath(restA, "/", id.String()), nil)
	expect(c.t, "state", rec, http.StatusOK, "")
	return id, decode(c.t, rec)
}

// rendition reads one small picture of an upload of restaurant A.
func (c *checks) rendition(id uuid.UUID, format string, width int) image.Image {
	c.t.Helper()
	ext := format
	if format == "jpeg" {
		ext = "jpg"
	}
	key := "media/renditions/" + restA.String() + "/" + id.String() + "/" + strconv.Itoa(width) + "." + ext
	if n := c.count(`SELECT count(*) FROM media_renditions WHERE restaurant_id = $1 AND asset_id = $2 AND format = $3
		AND width = $4 AND storage_key = $5`, restA, id, format, width, key); n != 1 {
		c.t.Fatalf("%d %s renditions of width %d, want 1", n, format, width)
	}
	return decodeRendition(c.t, format, c.object(key))
}

func TestLogoKeepsTransparency(t *testing.T) {
	c := newChecks(t)
	owner := c.restaurantUser(restA, "owner")
	// A red top-left quarter; the rest is clear, not white.
	logo := image.NewNRGBA(image.Rect(0, 0, 500, 500))
	for y := range 250 {
		for x := range 250 {
			logo.SetNRGBA(x, y, color.NRGBA{R: 0xff, A: 0xff})
		}
	}
	id, got := c.checkedPicture(owner, "logo", pngOf(t, logo))
	if got["state"] != "valid" {
		t.Fatalf("upload is %v", got)
	}
	for _, width := range []int{96, 192, 384} {
		webp := c.rendition(id, "webp", width)
		size(t, webp, width, width)
		if _, _, _, a := webp.At(width*3/4, width*3/4).RGBA(); a != 0 {
			t.Errorf("width %d: the clear corner of the webp has alpha %d, want 0", width, a)
		}
		if at := webp.At(width/4, width/4); !isRed(at) {
			t.Errorf("width %d: the webp's top left is %v, want red", width, at)
		}
		corners(t, "jpeg "+strconv.Itoa(width), c.rendition(id, "jpeg", width))
	}
	if n := c.count(`SELECT count(*) FROM media_renditions WHERE asset_id = $1`, id); n != 6 {
		t.Errorf("%d renditions, want 6", n)
	}
	if n := c.count(`SELECT count(*) FROM media_pages WHERE asset_id = $1`, id); n != 0 {
		t.Errorf("%d pages of a logo", n)
	}
}

func TestCoverRenditions(t *testing.T) {
	c := newChecks(t)
	owner := c.restaurantUser(restA, "owner")
	id, got := c.checkedPicture(owner, "cover", jpegOf(t, corner(1600, 900)))
	if got["state"] != "valid" {
		t.Fatalf("upload is %v", got)
	}
	for width, height := range map[int]int{640: 360, 1280: 720} {
		for _, format := range []string{"webp", "jpeg"} {
			size(t, c.rendition(id, format, width), width, height)
		}
	}
	if n := c.count(`SELECT count(*) FROM media_renditions WHERE asset_id = $1`, id); n != 4 {
		t.Errorf("%d renditions, want 4", n)
	}
}

func TestLogoRefusesPDF(t *testing.T) {
	c := newChecks(t)
	owner := c.restaurantUser(restA, "owner")
	_, got := c.checkedPicture(owner, "logo", pdfOf(1, 612, 792))
	if got["state"] != "rejected" || got["rejection_reason"] != "wrong_type" {
		t.Fatalf("upload is %v, want rejected for wrong_type", got)
	}
}

func TestLogoAndCoverUploadTypes(t *testing.T) {
	e := newEnv(t)
	owner, admin := e.restaurantUser(restA, "owner"), e.internalUser("menuly_admin")
	for _, purpose := range []string{"logo", "cover"} {
		for _, typ := range []string{"image/jpeg", "image/png", "image/webp"} {
			expect(t, purpose+" "+typ, e.send(owner, http.MethodPost, appBrandingPath(restA), upload(purpose, typ)), http.StatusCreated, "")
		}
		for _, typ := range []string{"application/pdf", "image/heic", "image/gif"} {
			expect(t, purpose+" "+typ, e.send(owner, http.MethodPost, appBrandingPath(restA), upload(purpose, typ)),
				http.StatusUnprocessableEntity, "validation")
		}
		expect(t, purpose+" by the team", e.send(admin, http.MethodPost, adminBrandingPath(restA), upload(purpose, "image/png")),
			http.StatusCreated, "")
	}
	// The branding paths take no other purpose, and the others take neither.
	expect(t, "a dish photo as branding", e.send(owner, http.MethodPost, appBrandingPath(restA), upload("dish_photo", "image/jpeg")),
		http.StatusUnprocessableEntity, "validation")
	expect(t, "a logo as a dish photo", e.send(owner, http.MethodPost, appPhotoPath(restA), upload("logo", "image/jpeg")),
		http.StatusUnprocessableEntity, "validation")
	rec := e.send(owner, http.MethodPost, appPhotoPath(restA), upload("dish_photo", "image/jpeg"))
	expect(t, "a dish photo", rec, http.StatusCreated, "")
	photo := decode(t, rec)["asset_id"].(string)
	expect(t, "a dish photo read as branding", e.send(owner, http.MethodGet, appBrandingPath(restA, "/", photo), nil),
		http.StatusNotFound, "not_found")
	expect(t, "another restaurant", e.send(owner, http.MethodPost, appBrandingPath(restB), upload("logo", "image/png")),
		http.StatusNotFound, "not_found")
}

// TestBrandingUploadLimit: one restaurant asks for at most 40 logos and covers
// together in 24 hours.
func TestBrandingUploadLimit(t *testing.T) {
	e := newEnv(t)
	owner, ownerB := e.restaurantUser(restA, "owner"), e.restaurantUser(restB, "owner")
	e.earlier(restA, media.PurposeLogo, 20, "1 hour")
	e.earlier(restA, media.PurposeCover, 19, "23 hours 59 minutes")
	e.earlier(restA, media.PurposeLogo, 20, "24 hours 1 minute") // no longer counted
	e.earlier(restA, media.PurposeDishPhoto, 50, "1 hour")       // not branding
	expect(t, "upload 40", e.send(owner, http.MethodPost, appBrandingPath(restA), upload("cover", "image/jpeg")), http.StatusCreated, "")
	before := e.count(`SELECT count(*) FROM media_assets`)
	for _, purpose := range []string{"logo", "cover"} {
		expect(t, "upload 41, a "+purpose, e.send(owner, http.MethodPost, appBrandingPath(restA), upload(purpose, "image/jpeg")),
			http.StatusTooManyRequests, "branding_upload_limit")
	}
	if n := e.count(`SELECT count(*) FROM media_assets`); n != before {
		t.Errorf("%d uploads stored by refused requests", n-before)
	}
	expect(t, "a dish photo", e.send(owner, http.MethodPost, appPhotoPath(restA), upload("dish_photo", "image/jpeg")), http.StatusCreated, "")
	expect(t, "restaurant B", e.send(ownerB, http.MethodPost, appBrandingPath(restB), upload("logo", "image/png")), http.StatusCreated, "")
}
