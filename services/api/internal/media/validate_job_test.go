package media_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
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
	rec := c.send(c.admin, http.MethodGet, uploadsPath(restA)+"/"+id.String(), nil)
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
