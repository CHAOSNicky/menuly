package media_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/media/mediatest"
)

func TestUploadOverLimitRefusedByStorage(t *testing.T) {
	s := mediatest.New(t)
	ctx := context.Background()
	for name, c := range map[string]struct {
		size int
		ok   bool
	}{
		"at the limit":  {media.MaxUploadBytes, true},
		"one byte over": {media.MaxUploadBytes + 1, false},
		"an empty file": {0, false},
		"a single byte": {1, true},
	} {
		key := "media/quarantine/limit/" + name
		up, err := s.PresignUpload(ctx, key, "image/jpeg", media.MaxUploadBytes)
		if err != nil {
			t.Fatal(err)
		}
		status := mediatest.Post(t, up, make([]byte, c.size))
		if c.ok && status/100 != 2 {
			t.Errorf("%s: status %d, want 2xx", name, status)
		}
		if !c.ok && status/100 != 4 {
			t.Errorf("%s: status %d, want 4xx", name, status)
		}
		if !c.ok {
			if _, err := s.Open(ctx, key); err == nil {
				t.Errorf("%s: a refused file was stored", name)
			}
		}
	}
}

func TestStorageRoundTrip(t *testing.T) {
	s := mediatest.New(t)
	ctx := context.Background()
	const key = "media/menu-pages/r/a/1.jpg"
	// A reader that cannot seek, as a decoder's pipe.
	if err := s.Put(ctx, key, "image/jpeg", io.LimitReader(bytes.NewReader([]byte("page one")), 100)); err != nil {
		t.Fatal(err)
	}
	body, err := s.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || string(got) != "page one" {
		t.Fatalf("read %q, %v", got, err)
	}

	link, err := s.PresignView(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := get(t, link); status != http.StatusOK || body != "page one" {
		t.Fatalf("signed link answered %d %q", status, body)
	}

	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, key); err == nil {
		t.Fatal("the object is still there after Delete")
	}
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(body)
}
