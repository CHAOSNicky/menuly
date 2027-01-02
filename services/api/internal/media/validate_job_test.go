package media_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

type checks struct {
	*env
	admin   *client
	storage media.Storage
	logs    bytes.Buffer
}

func newChecks(t *testing.T) *checks {
	t.Helper()
	d := dbtest.New(t)
	s := mediatest.New(t)
	c := &checks{env: newEnvWith(t, d, s), storage: s}
	c.admin = c.internalUser("menuly_admin")
	return c
}

// stored records a confirmed upload of restaurant A and puts data where the
// browser would have posted it; nil data leaves the object out.
func (c *checks) stored(data []byte) uuid.UUID {
	c.t.Helper()
	id, _ := c.requested(c.admin, restA)
	c.send(c.admin, http.MethodPost, uploadsPath(restA)+"/"+id.String()+"/complete", nil)
	if data != nil {
		if err := c.storage.Put(context.Background(), quarantineKey(restA, id), "application/octet-stream", bytes.NewReader(data)); err != nil {
			c.t.Fatal(err)
		}
	}
	return id
}

func quarantineKey(rid, id uuid.UUID) string {
	return "media/quarantine/" + rid.String() + "/" + id.String()
}

func (c *checks) run(rid, id uuid.UUID) {
	c.t.Helper()
	w := &media.ValidateWorker{Pool: c.d.Pools.Platform, Storage: c.storage, Logger: logging.New(&c.logs, "test", "v1")}
	ctx := audit.WithSource(context.Background(), "worker")
	ctx, cancel := context.WithTimeout(ctx, w.Timeout(nil))
	defer cancel()
	err := w.Work(ctx, &river.Job[media.ValidateArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 25},
		Args: media.ValidateArgs{RestaurantID: rid, AssetID: id}})
	if err != nil {
		c.t.Fatalf("validate: %v", err)
	}
}

func (c *checks) check(data []byte) (uuid.UUID, map[string]any) {
	c.t.Helper()
	id := c.stored(data)
	c.run(restA, id)
	return id, c.state(id)
}

func (c *checks) state(id uuid.UUID) map[string]any {
	c.t.Helper()
	var purpose string
	if err := c.d.Admin.QueryRow(context.Background(), `SELECT purpose FROM media_assets WHERE id = $1`, id).Scan(&purpose); err != nil {
		c.t.Fatal(err)
	}
	// An upload is read only on the path of its purpose.
	path := map[string]func(uuid.UUID, ...string) string{
		media.PurposeMenuSource: uploadsPath, media.PurposeDishPhoto: adminPhotoPath, media.PurposeChangeProof: proofPath,
	}[purpose]
	rec := c.send(c.admin, http.MethodGet, path(restA, "/", id.String()), nil)
	expect(c.t, "state", rec, http.StatusOK, "")
	return decode(c.t, rec)
}

func (c *checks) object(key string) []byte {
	c.t.Helper()
	body, err := c.storage.Open(context.Background(), key)
	if err != nil {
		c.t.Fatalf("read %s: %v", key, err)
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(body)
	if err != nil {
		c.t.Fatal(err)
	}
	return data
}

// page returns one clean page picture and its stored size.
func (c *checks) page(id uuid.UUID, no int) (image.Image, []byte) {
	c.t.Helper()
	key := "media/menu-pages/" + restA.String() + "/" + id.String() + "/" + strconv.Itoa(no) + ".jpg"
	data := c.object(key)
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		c.t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM media_pages WHERE restaurant_id = $1 AND asset_id = $2 AND page_no = $3
		AND storage_key = $4 AND width = $5 AND height = $6`, restA, id, no, key, img.Bounds().Dx(), img.Bounds().Dy()); n != 1 {
		c.t.Errorf("page %d: %d matching rows, want 1", no, n)
	}
	return img, data
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xc000 && g < 0x4000 && b < 0x4000
}

func size(t *testing.T, img image.Image, w, h int) {
	t.Helper()
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Errorf("page is %d by %d, want %d by %d", img.Bounds().Dx(), img.Bounds().Dy(), w, h)
	}
}

func TestRejectedUploads(t *testing.T) {
	good := jpegOf(t, corner(40, 40))
	heic := append(binary.BigEndian.AppendUint32(nil, 24), "ftypheic\x00\x00\x00\x00mif1heic"...)
	for name, tc := range map[string]struct {
		data   []byte
		reason string
	}{
		"over 25 MB":           {append(append([]byte{}, good...), make([]byte, media.MaxUploadBytes)...), "too_large"},
		"a web page named jpg": {[]byte("<!DOCTYPE html><html><body>menu</body></html>"), "wrong_type"},
		"a GIF":                {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), "wrong_type"},
		"a HEIC photo":         {heic, "heic_not_supported"},
		"over 50 megapixels":   {pngHeader(8000, 6300), "too_many_pixels"},
		"31 pages":             {pdfOf(31, 612, 792), "too_many_pages"},
		"a locked PDF":         {lockedPDF(), "password_protected"},
		"half a JPEG":          {good[:len(good)/2], "unreadable"},
		"a PDF of nothing":     {[]byte("%PDF-1.4\nnothing here"), "unreadable"},
		"a PDF without pages":  {pdfOf(0, 612, 792), "unreadable"},
		"nothing was uploaded": {nil, "unreadable"},
		"a PNG of zero width":  {pngHeader(0, 100), "unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newChecks(t)
			id, got := c.check(tc.data)
			if got["state"] != "rejected" || got["rejection_reason"] != tc.reason || got["page_count"] != nil {
				t.Fatalf("upload is %v, want rejected for %s", got, tc.reason)
			}
			if _, err := c.storage.Open(t.Context(), quarantineKey(restA, id)); !errors.Is(err, media.ErrNoObject) {
				t.Errorf("the refused file is still stored: %v", err)
			}
			if n := c.count(`SELECT count(*) FROM media_pages WHERE asset_id = $1`, id); n != 0 {
				t.Errorf("%d pages of a rejected file", n)
			}
			if !bytes.Contains(c.logs.Bytes(), []byte(`"event":"media.upload_rejected"`)) ||
				!bytes.Contains(c.logs.Bytes(), []byte(`"reason":"`+tc.reason+`"`)) {
				t.Errorf("no media.upload_rejected line with the reason: %s", c.logs.String())
			}
		})
	}
}

func TestBombRejectedBeforeDecode(t *testing.T) {
	c := newChecks(t)
	_, got := c.check(pngHeader(60000, 60000))
	if got["rejection_reason"] != "too_many_pixels" {
		t.Fatalf("upload is %v", got)
	}
}

func TestValidPhotoBecomesAPage(t *testing.T) {
	c := newChecks(t)
	data := jpegOf(t, corner(400, 200))
	id, got := c.check(data)
	if got["state"] != "valid" || got["page_count"] != float64(1) {
		t.Fatalf("upload is %v", got)
	}
	img, _ := c.page(id, 1)
	size(t, img, 400, 200)
	original := "media/originals/" + restA.String() + "/" + id.String()
	if !bytes.Equal(c.object(original), data) {
		t.Error("the original is not the uploaded file")
	}
	if _, err := c.storage.Open(context.Background(), quarantineKey(restA, id)); err == nil {
		t.Error("the file is still in quarantine")
	}
	if n := c.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND storage_key = $2 AND detected_type = 'image/jpeg'
		AND byte_size = $3 AND width = 400 AND height = 200 AND page_count = 1 AND octet_length(sha256) = 32`,
		id, original, len(data)); n != 1 {
		t.Error("the upload's row does not describe the file")
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'media.upload_validated' AND restaurant_id = $1
		AND target_id = $2 AND source_app = 'worker' AND payload->>'detected_type' = 'image/jpeg'
		AND (payload->>'megapixels')::numeric = 0.08 AND length(payload->>'sha256_prefix') = 12`, restA, id); n != 1 {
		t.Errorf("%d media.upload_validated events, want 1", n)
	}
}

func TestSidewaysPhotoIsTurned(t *testing.T) {
	c := newChecks(t)
	id, got := c.check(withExif(jpegOf(t, corner(400, 200)), 6))
	if got["state"] != "valid" {
		t.Fatalf("upload is %v", got)
	}
	img, _ := c.page(id, 1)
	size(t, img, 200, 400)
	// Turned a quarter clockwise, the top-left quarter is the top-right one.
	if !isRed(img.At(150, 100)) || isRed(img.At(50, 100)) || isRed(img.At(150, 300)) {
		t.Error("the picture was turned the wrong way")
	}
}

func TestMetadataIsGone(t *testing.T) {
	c := newChecks(t)
	id, _ := c.check(withExif(jpegOf(t, corner(100, 100)), 1))
	_, data := c.page(id, 1)
	if bytes.Contains(data, []byte("Exif")) || bytes.Contains(data, []byte("SecretCamera")) {
		t.Error("the page picture holds the photo's metadata")
	}
}

func TestLargePhotoIsScaled(t *testing.T) {
	c := newChecks(t)
	id, _ := c.check(jpegOf(t, corner(4000, 1000)))
	img, _ := c.page(id, 1)
	size(t, img, 3000, 750)
	if !isRed(img.At(700, 180)) || isRed(img.At(2300, 180)) || isRed(img.At(700, 560)) {
		t.Error("scaling moved the picture")
	}
}

func TestPNGAndWebPBecomePages(t *testing.T) {
	c := newChecks(t)
	// A clear PNG: paper is white, not black.
	id, _ := c.check(pngOf(t, image.NewRGBA(image.Rect(0, 0, 30, 20))))
	img, _ := c.page(id, 1)
	size(t, img, 30, 20)
	if r, g, b, _ := img.At(10, 10).RGBA(); r < 0xf000 || g < 0xf000 || b < 0xf000 {
		t.Error("a clear background did not become white")
	}
	id, got := c.check(tinyWebP(t))
	if got["state"] != "valid" {
		t.Fatalf("webp is %v", got)
	}
	img, _ = c.page(id, 1)
	size(t, img, 1, 1)
}

func TestPolyglotRejected(t *testing.T) {
	c := newChecks(t)
	// The name and the declared type say JPEG; the first bytes decide.
	id, got := c.check(pdfOf(1, 612, 792))
	if got["state"] != "valid" || c.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND detected_type = 'application/pdf'`, id) != 1 {
		t.Errorf("a PDF named .jpg is %v", got)
	}
	_, got = c.check([]byte("<html><script>alert(1)</script></html>"))
	if got["rejection_reason"] != "wrong_type" {
		t.Errorf("a web page named .jpg is %v", got)
	}
}

func TestPDFPagesBecomePictures(t *testing.T) {
	c := newChecks(t)
	id, got := c.check(pdfOf(2, 612, 792)) // US Letter
	if got["state"] != "valid" || got["page_count"] != float64(2) {
		t.Fatalf("upload is %v", got)
	}
	for no := 1; no <= 2; no++ {
		img, _ := c.page(id, no)
		size(t, img, 1700, 2200) // 200 dpi
		if r, g, b, _ := img.At(800, 800).RGBA(); r < 0xf000 || g < 0xf000 || b < 0xf000 {
			t.Error("an empty PDF page is not white")
		}
	}
	// A page of five metres is drawn no larger than a photo.
	id, _ = c.check(pdfOf(1, 14400, 7200))
	img, _ := c.page(id, 1)
	size(t, img, 3000, 1500)
}

func TestValidateTwiceSameResult(t *testing.T) {
	c := newChecks(t)
	id, first := c.check(pdfOf(2, 300, 300))
	_, page := c.page(id, 1)
	c.run(restA, id)
	_, again := c.page(id, 1)
	if second := c.state(id); second["state"] != first["state"] || second["page_count"] != first["page_count"] {
		t.Errorf("second run changed %v to %v", first, second)
	}
	if !bytes.Equal(page, again) {
		t.Error("the page picture changed")
	}
	if n := c.count(`SELECT count(*) FROM media_pages WHERE asset_id = $1`, id); n != 2 {
		t.Errorf("%d page rows, want 2", n)
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'media.upload_validated' AND target_id = $1`, id); n != 1 {
		t.Errorf("%d media.upload_validated events, want 1", n)
	}
}

// slow is a storage that answers only when the job's time is up.
type slow struct{ media.Storage }

func (slow) Open(ctx context.Context, _ string) (io.ReadCloser, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A file whose check takes too long, or fails every time, gets a result and
// does not hold up the worker again and again.
func TestCheckThatNeverEndsRefusesTheFile(t *testing.T) {
	if n := (media.ValidateArgs{}).InsertOpts().MaxAttempts; n < 3 || n > 8 {
		t.Errorf("%d attempts", n)
	}
	c := newChecks(t)
	work := func(id uuid.UUID, storage media.Storage, attempt int) error {
		w := &media.ValidateWorker{Pool: c.d.Pools.Platform, Storage: storage, Logger: logging.New(&c.logs, "test", "v1")}
		ctx, cancel := context.WithTimeout(audit.WithSource(context.Background(), "worker"), 200*time.Millisecond)
		defer cancel()
		return w.Work(ctx, &river.Job[media.ValidateArgs]{JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 3},
			Args: media.ValidateArgs{RestaurantID: restA, AssetID: id}})
	}
	id := c.stored(nil)
	if err := work(id, slow{c.storage}, 1); err == nil {
		t.Error("the late check reports no error")
	}
	if s := c.state(id); s["state"] != "rejected" || s["rejection_reason"] != "unreadable" {
		t.Errorf("after the time was up: %v", s)
	}
	id = c.stored(nil)
	for attempt := 1; attempt <= 3; attempt++ {
		if s := c.state(id); s["state"] != "pending" {
			t.Fatalf("before attempt %d: %v", attempt, s)
		}
		if err := work(id, broken{c.storage}, attempt); err == nil {
			t.Errorf("attempt %d reports no error", attempt)
		}
	}
	if s := c.state(id); s["state"] != "rejected" {
		t.Errorf("after the last attempt: %v", s)
	}
}

// late stores pages until the job's time is up.
type late struct{ media.Storage }

func (s late) Put(ctx context.Context, key, contentType string, r io.Reader) error {
	if strings.HasSuffix(key, "/2.jpg") {
		<-ctx.Done()
		return ctx.Err()
	}
	return s.Storage.Put(ctx, key, contentType, r)
}

type panicking struct{ media.Storage }

func (panicking) Open(context.Context, string) (io.ReadCloser, error) { panic("a decoder broke") }

func TestFailedCheckLeavesNoPicture(t *testing.T) {
	c := newChecks(t)
	for name, tc := range map[string]struct {
		storage media.Storage
		limit   time.Duration
	}{"out of time": {late{c.storage}, 8 * time.Second}, "a panic": {panicking{c.storage}, time.Minute}} {
		id := c.stored(pdfOf(2, 100, 100))
		w := &media.ValidateWorker{Pool: c.d.Pools.Platform, Storage: tc.storage, Logger: logging.New(&c.logs, "test", "v1")}
		ctx, cancel := context.WithTimeout(audit.WithSource(context.Background(), "worker"), tc.limit)
		err := w.Work(ctx, &river.Job[media.ValidateArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 6},
			Args: media.ValidateArgs{RestaurantID: restA, AssetID: id}})
		cancel()
		if err == nil {
			t.Errorf("%s: no error", name)
		}
		if s := c.state(id); s["rejection_reason"] != "unreadable" {
			t.Errorf("%s: %v", name, s)
		}
		for _, key := range []string{quarantineKey(restA, id), "media/menu-pages/" + restA.String() + "/" + id.String() + "/1.jpg"} {
			if _, err := c.storage.Open(t.Context(), key); !errors.Is(err, media.ErrNoObject) {
				t.Errorf("%s: %s is still stored: %v", name, key, err)
			}
		}
	}
}

type broken struct{ media.Storage }

func (broken) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("storage is down")
}

func TestValidateIgnoresOtherRestaurant(t *testing.T) {
	c := newChecks(t)
	id := c.stored(jpegOf(t, corner(40, 40)))
	c.run(restB, id)
	if got := c.state(id); got["state"] != "pending" {
		t.Errorf("another restaurant's job changed the upload: %v", got)
	}
	if n := c.count(`SELECT count(*) FROM media_pages`); n != 0 {
		t.Errorf("%d pages, want none", n)
	}
}

func TestValidateLogsNoFileName(t *testing.T) {
	c := newChecks(t)
	c.check(jpegOf(t, corner(40, 40)))
	c.check([]byte("not a picture"))
	if bytes.Contains(c.logs.Bytes(), []byte("menu page 1.jpg")) {
		t.Errorf("a file name was logged: %s", c.logs.String())
	}
}

// storedAs records a confirmed upload of restaurant A with the purpose, whose
// endpoint is not this package's, and puts data in quarantine.
func (c *checks) storedAs(purpose string, data []byte) uuid.UUID {
	c.t.Helper()
	queue, err := media.NewQueue(c.d.Pools.Tenant)
	if err != nil {
		c.t.Fatal(err)
	}
	s := &media.Service{Pool: c.d.Pools.Tenant, Storage: c.storage, Queue: queue}
	id, _, err := s.Request(c.t.Context(), restA, c.admin.user,
		media.NewUpload{Purpose: purpose, Filename: "dish 1.jpg", ContentType: "image/jpeg", ByteSize: 1000})
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := s.Complete(c.t.Context(), restA, c.admin.user, id, purpose); err != nil {
		c.t.Fatal(err)
	}
	if err := c.storage.Put(context.Background(), quarantineKey(restA, id), "application/octet-stream", bytes.NewReader(data)); err != nil {
		c.t.Fatal(err)
	}
	return id
}

func (c *checks) checkAs(purpose string, data []byte) (uuid.UUID, map[string]any) {
	c.t.Helper()
	id := c.storedAs(purpose, data)
	c.run(restA, id)
	return id, c.state(id)
}

func renditionKey(id uuid.UUID, name string) string {
	return "media/renditions/" + restA.String() + "/" + id.String() + "/" + name
}

func evidenceKey(id uuid.UUID) string {
	return "media/evidence/" + restA.String() + "/" + id.String() + ".jpg"
}

// renditions reads the small pictures of a dish photo and their rows.
func (c *checks) renditions(id uuid.UUID, widths ...int) map[string][]byte {
	c.t.Helper()
	out := map[string][]byte{}
	for _, w := range widths {
		for ext, format := range map[string]string{"webp": "webp", "jpg": "jpeg"} {
			name := strconv.Itoa(w) + "." + ext
			data := c.object(renditionKey(id, name))
			img := decodeRendition(c.t, format, data)
			if img.Bounds().Dx() != w {
				c.t.Errorf("%s is %d wide", name, img.Bounds().Dx())
			}
			if n := c.count(`SELECT count(*) FROM media_renditions WHERE restaurant_id = $1 AND asset_id = $2 AND format = $3
				AND width = $4 AND height = $5 AND byte_size = $6 AND storage_key = $7`,
				restA, id, format, w, img.Bounds().Dy(), len(data), renditionKey(id, name)); n != 1 {
				c.t.Errorf("%s: %d matching rows, want 1", name, n)
			}
			out[name] = data
		}
	}
	if n := c.count(`SELECT count(*) FROM media_renditions WHERE asset_id = $1`, id); n != 2*len(widths) {
		c.t.Errorf("%d rendition rows, want %d", n, 2*len(widths))
	}
	return out
}

func TestDishPhotoGetsRenditions(t *testing.T) {
	c := newChecks(t)
	data := jpegOf(t, corner(3000, 2000))
	id, got := c.checkAs(media.PurposeDishPhoto, data)
	if got["state"] != "valid" || got["page_count"] != nil {
		t.Fatalf("upload is %v", got)
	}
	for name, small := range c.renditions(id, 192, 320, 640, 1280) {
		format := "jpeg"
		if strings.HasSuffix(name, ".webp") {
			format = "webp"
		}
		corners(t, name, decodeRendition(t, format, small))
	}
	if n := c.count(`SELECT count(*) FROM media_pages`); n != 0 {
		t.Errorf("%d pages of a dish photo", n)
	}
	if !bytes.Equal(c.object("media/originals/"+restA.String()+"/"+id.String()), data) {
		t.Error("the original is not the uploaded file")
	}
	if _, err := c.storage.Open(t.Context(), quarantineKey(restA, id)); !errors.Is(err, media.ErrNoObject) {
		t.Errorf("the file is still in quarantine: %v", err)
	}
	if n := c.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND purpose = 'dish_photo' AND width = 3000
		AND height = 2000 AND page_count IS NULL`, id); n != 1 {
		t.Error("the upload's row does not describe the photo")
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'media.renditions_generated' AND event_version = 1
		AND restaurant_id = $1 AND target_id = $2 AND payload->>'asset_id' = $2::text
		AND payload->'formats' = '["webp","jpeg"]' AND payload->'widths' = '[192,320,640,1280]'
		AND (payload->>'ms')::int >= 0`, restA, id); n != 1 {
		t.Errorf("%d media.renditions_generated events, want 1", n)
	}
}

func TestSidewaysDishPhotoIsUpright(t *testing.T) {
	c := newChecks(t)
	id, got := c.checkAs(media.PurposeDishPhoto, withExif(jpegOf(t, corner(800, 400)), 6))
	if got["state"] != "valid" {
		t.Fatalf("upload is %v", got)
	}
	img := decodeRendition(t, "jpeg", c.renditions(id, 192, 320, 400)["400.jpg"])
	size(t, img, 400, 800)
	// Turned a quarter clockwise, the top-left quarter is the top-right one.
	if !isRed(img.At(300, 200)) || isRed(img.At(100, 200)) || isRed(img.At(300, 600)) {
		t.Error("the picture was turned the wrong way")
	}
}

func TestClearPNGBecomesWhite(t *testing.T) {
	c := newChecks(t)
	id, got := c.checkAs(media.PurposeDishPhoto, pngOf(t, image.NewRGBA(image.Rect(0, 0, 400, 300))))
	if got["state"] != "valid" {
		t.Fatalf("upload is %v", got)
	}
	small := c.renditions(id, 192, 320, 400)
	for name, format := range map[string]string{"320.webp": "webp", "320.jpg": "jpeg", "400.webp": "webp", "400.jpg": "jpeg"} {
		if img := decodeRendition(t, format, small[name]); !isWhite(img.At(100, 100)) {
			t.Errorf("%s: a clear background is %v, want white", name, img.At(100, 100))
		}
	}
}

func TestDishPhotoRefusesPDF(t *testing.T) {
	for _, purpose := range []string{media.PurposeDishPhoto, media.PurposeChangeProof} {
		t.Run(purpose, func(t *testing.T) {
			c := newChecks(t)
			id, got := c.checkAs(purpose, pdfOf(1, 612, 792))
			if got["state"] != "rejected" || got["rejection_reason"] != "wrong_type" {
				t.Fatalf("upload is %v, want rejected for wrong_type", got)
			}
			if n := c.count(`SELECT (SELECT count(*) FROM media_pages WHERE asset_id = $1)
				+ (SELECT count(*) FROM media_renditions WHERE asset_id = $1)`, id); n != 0 {
				t.Errorf("%d pictures of a refused PDF", n)
			}
		})
	}
}

func TestProofBecomesOnePicture(t *testing.T) {
	c := newChecks(t)
	data := withExif(jpegOf(t, corner(4000, 1000)), 1)
	id, got := c.checkAs(media.PurposeChangeProof, data)
	if got["state"] != "valid" || got["page_count"] != float64(1) {
		t.Fatalf("upload is %v", got)
	}
	picture := c.object(evidenceKey(id))
	img := decodeRendition(t, "jpeg", picture)
	size(t, img, 3000, 750)
	if bytes.Contains(picture, []byte("Exif")) || bytes.Contains(picture, []byte("SecretCamera")) {
		t.Error("the picture holds the screenshot's metadata")
	}
	if n := c.count(`SELECT count(*) FROM media_pages WHERE restaurant_id = $1 AND asset_id = $2 AND page_no = 1
		AND storage_key = $3 AND width = 3000 AND height = 750`, restA, id, evidenceKey(id)); n != 1 ||
		c.count(`SELECT count(*) FROM media_pages WHERE asset_id = $1`, id) != 1 {
		t.Errorf("%d matching page rows, want the one page", n)
	}
	if n := c.count(`SELECT count(*) FROM media_renditions`); n != 0 {
		t.Errorf("%d renditions of a screenshot", n)
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'media.renditions_generated'`); n != 0 {
		t.Errorf("%d media.renditions_generated events for a screenshot", n)
	}
	if !bytes.Equal(c.object("media/originals/"+restA.String()+"/"+id.String()), data) {
		t.Error("the original is not the uploaded file")
	}
}

func TestDishPhotoTwiceSameResult(t *testing.T) {
	c := newChecks(t)
	id, _ := c.checkAs(media.PurposeDishPhoto, jpegOf(t, corner(700, 500)))
	first := c.renditions(id, 192, 320, 640, 700)
	c.run(restA, id)
	for name, again := range c.renditions(id, 192, 320, 640, 700) {
		if !bytes.Equal(first[name], again) {
			t.Errorf("%s changed", name)
		}
	}
	if got := c.state(id); got["state"] != "valid" {
		t.Errorf("upload is %v", got)
	}
	for _, event := range []string{"media.upload_validated", "media.renditions_generated"} {
		if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = $1 AND target_id = $2`, event, id); n != 1 {
			t.Errorf("%d %s events, want 1", n, event)
		}
	}
}

// lateAt stores until a key holds part, then says so and answers only when the
// job's time is up.
type lateAt struct {
	media.Storage
	part    string
	stalled *atomic.Bool
}

func (s lateAt) Put(ctx context.Context, key, contentType string, r io.Reader) error {
	if strings.Contains(key, s.part) {
		s.stalled.Store(true)
		<-ctx.Done()
		return ctx.Err()
	}
	return s.Storage.Put(ctx, key, contentType, r)
}

func TestFailedDishPhotoLeavesNoPicture(t *testing.T) {
	c := newChecks(t)
	type failure struct {
		name, purpose, part string
		id                  uuid.UUID
		stalled             atomic.Bool
		err                 error
	}
	cases := []*failure{
		{name: "between two small pictures", purpose: media.PurposeDishPhoto, part: "/640.webp"},
		{name: "when the original moves", purpose: media.PurposeDishPhoto, part: "media/originals/"},
		{name: "a screenshot's original move", purpose: media.PurposeChangeProof, part: "media/originals/"},
	}
	// Wide enough for every small picture and low, so the encoder is soon at the
	// stall even with the race detector.
	for _, tc := range cases {
		tc.id = c.storedAs(tc.purpose, jpegOf(t, corner(700, 60)))
	}
	// Each check waits out its own time, so they run at the same time.
	var wg sync.WaitGroup
	for _, tc := range cases {
		wg.Go(func() {
			w := &media.ValidateWorker{Pool: c.d.Pools.Platform, Storage: lateAt{c.storage, tc.part, &tc.stalled},
				Logger: logging.New(io.Discard, "test", "v1")}
			ctx, cancel := context.WithTimeout(audit.WithSource(context.Background(), "worker"), 4*time.Second)
			defer cancel()
			tc.err = w.Work(ctx, &river.Job[media.ValidateArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 6},
				Args: media.ValidateArgs{RestaurantID: restA, AssetID: tc.id}})
		})
	}
	wg.Wait()
	for _, tc := range cases {
		name, id := tc.name, tc.id
		if !tc.stalled.Load() {
			t.Errorf("%s: the check never reached %s", name, tc.part)
		}
		if tc.err == nil {
			t.Errorf("%s: no error", name)
		}
		if s := c.state(id); s["rejection_reason"] != "unreadable" {
			t.Errorf("%s: %v", name, s)
		}
		keys := []string{quarantineKey(restA, id), evidenceKey(id)}
		for _, w := range []string{"192", "320", "640", "700"} {
			keys = append(keys, renditionKey(id, w+".webp"), renditionKey(id, w+".jpg"))
		}
		for _, key := range keys {
			if _, err := c.storage.Open(t.Context(), key); !errors.Is(err, media.ErrNoObject) {
				t.Errorf("%s: %s is still stored: %v", name, key, err)
			}
		}
		if n := c.count(`SELECT (SELECT count(*) FROM media_pages WHERE asset_id = $1)
			+ (SELECT count(*) FROM media_renditions WHERE asset_id = $1)`, id); n != 0 {
			t.Errorf("%s: %d rows of pictures", name, n)
		}
	}
}

func TestRenditionsHoldNoMetadata(t *testing.T) {
	c := newChecks(t)
	id, _ := c.checkAs(media.PurposeDishPhoto, withExif(jpegOf(t, corner(800, 600)), 1))
	for name, data := range c.renditions(id, 192, 320, 640, 800) {
		for _, mark := range []string{"Exif", "EXIF", "XMP ", "ICCP", "SecretCamera"} {
			if bytes.Contains(data, []byte(mark)) {
				t.Errorf("%s holds %q", name, mark)
			}
		}
	}
}

// The worker runs one job at a time: a batch of photos must not hold back a
// login code.
func TestChecksWaitBehindEmails(t *testing.T) {
	c := newChecks(t)
	c.storedAs(media.PurposeDishPhoto, jpegOf(t, corner(40, 40)))
	if n := c.count(`SELECT count(*) FROM river.river_job WHERE kind = 'media.validate' AND priority = 2`); n != 1 {
		t.Errorf("%d checks of priority 2, want 1", n)
	}
}

func TestCheckedAssets(t *testing.T) {
	c := newChecks(t)
	data := jpegOf(t, corner(40, 40))
	photo, _ := c.checkAs(media.PurposeDishPhoto, data)
	proof, _ := c.checkAs(media.PurposeChangeProof, data)
	refused, _ := c.checkAs(media.PurposeDishPhoto, []byte("not a picture"))
	pending := c.storedAs(media.PurposeDishPhoto, data)
	all := []uuid.UUID{photo, proof, refused, pending, uuid.New()}
	for name, tc := range map[string]struct {
		rid     uuid.UUID
		purpose string
		want    []uuid.UUID
	}{
		"dish photos":        {restA, media.PurposeDishPhoto, []uuid.UUID{photo}},
		"screenshots":        {restA, media.PurposeChangeProof, []uuid.UUID{proof}},
		"menu pages":         {restA, media.PurposeMenuSource, nil},
		"another restaurant": {restB, media.PurposeDishPhoto, nil},
	} {
		var got map[uuid.UUID][32]byte
		err := db.InRestaurantTx(t.Context(), c.d.Pools.Tenant, db.Scope{RestaurantID: tc.rid}, func(tx pgx.Tx) (err error) {
			got, err = media.CheckedAssets(t.Context(), tx, tc.rid, all, tc.purpose)
			return err
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := map[uuid.UUID][32]byte{}
		for _, id := range tc.want {
			want[id] = sha256.Sum256(data)
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: %x, want %x", name, got, want)
		}
	}
}

func TestRenditionKey(t *testing.T) {
	c := newChecks(t)
	photo, _ := c.checkAs(media.PurposeDishPhoto, jpegOf(t, corner(700, 500)))
	proof, _ := c.checkAs(media.PurposeChangeProof, jpegOf(t, corner(40, 40)))
	for name, tc := range map[string]struct {
		rid, asset uuid.UUID
		width      int
		want       string // "": no object
	}{
		"just that wide":       {restA, photo, 640, renditionKey(photo, "640.webp")},
		"the next wider one":   {restA, photo, 321, renditionKey(photo, "640.webp")},
		"the narrowest":        {restA, photo, 1, renditionKey(photo, "192.webp")},
		"wider than them all":  {restA, photo, 1280, renditionKey(photo, "700.webp")},
		"no small pictures":    {restA, proof, 320, ""},
		"another restaurant's": {restB, photo, 320, ""},
		"an unknown upload":    {restA, uuid.New(), 320, ""},
	} {
		var got string
		err := db.InRestaurantTx(t.Context(), c.d.Pools.Tenant, db.Scope{RestaurantID: tc.rid}, func(tx pgx.Tx) (err error) {
			got, err = media.RenditionKey(t.Context(), tx, tc.rid, tc.asset, tc.width)
			return err
		})
		switch {
		case tc.want == "" && !errors.Is(err, media.ErrNoObject):
			t.Errorf("%s: %q, %v, want ErrNoObject", name, got, err)
		case tc.want != "" && (err != nil || got != tc.want):
			t.Errorf("%s: %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

// A restaurant's own menu file may be a PDF, like the team's.
func TestOwnMenuFileMayBeAPDF(t *testing.T) {
	c := newChecks(t)
	id := c.stored(pdfOf(2, 612, 792))
	c.exec(`UPDATE media_assets SET purpose = 'menu_source_own' WHERE id = $1`, id)
	c.run(restA, id)
	if n := c.count(`SELECT count(*) FROM media_assets WHERE id = $1 AND validation_state = 'valid' AND page_count = 2`, id); n != 1 {
		t.Error("the PDF did not become pages")
	}
}

// A dish photo and a screenshot are pictures only.
func TestDeclaredPDFIsForMenusOnly(t *testing.T) {
	c := newChecks(t)
	s := &media.Service{Pool: c.d.Pools.Tenant, Storage: c.storage}
	for _, purpose := range []string{media.PurposeDishPhoto, media.PurposeChangeProof} {
		for content, code := range map[string]string{"application/pdf": "unsupported", "image/heic": "heic_not_supported"} {
			_, _, err := s.Request(t.Context(), restA, c.admin.user,
				media.NewUpload{Purpose: purpose, Filename: "dish.pdf", ContentType: content, ByteSize: 1000})
			var refused *apperr.Error
			if !errors.As(err, &refused) || refused.Fields["content_type"] != code {
				t.Errorf("%s as %s: %v, want content_type %s", content, purpose, err, code)
			}
		}
	}
	if n := c.count(`SELECT count(*) FROM media_assets`); n != 0 {
		t.Errorf("%d uploads stored", n)
	}
}
