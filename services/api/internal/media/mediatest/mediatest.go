// Package mediatest gives tests the test bucket of a real S3-compatible
// server (SeaweedFS, scripts/seaweedfs.sh run), never a fake: size limits and
// signed URLs are what the server enforces. Without MENULY_TEST_S3_ENDPOINT
// the test is skipped.
package mediatest

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/media"
)

// One bucket for every test: a new bucket takes storage volumes of its own.
// Upload keys hold random IDs, so tests do not meet.
const bucket = "menuly-test"

// The public placeholder credentials of scripts/seaweedfs.sh.
const (
	accessKey = "CHANGE_ME_LOCAL_ACCESS_KEY"
	secretKey = "CHANGE_ME_LOCAL_SECRET_KEY"
)

// New returns the storage of the test bucket.
func New(t testing.TB) *media.S3 {
	t.Helper()
	endpoint := os.Getenv("MENULY_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("MENULY_TEST_S3_ENDPOINT not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := media.NewS3(ctx, media.S3Config{Bucket: bucket, Region: "ap-south-1",
		Endpoint: endpoint, AccessKeyID: accessKey, SecretAccessKey: secretKey})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateBucket(ctx); err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	return s
}

// Post sends size bytes to a presigned upload as a browser form does: the
// signed fields first, the file last. It returns the status.
func Post(t testing.TB, up media.Upload, body []byte) int {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range up.Fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile("file", "menu")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, up.URL, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}
