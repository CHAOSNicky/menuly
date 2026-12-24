package sarvam_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/sarvam"
)

const testKey = "CHANGE_ME_PROVIDER_KEY"

// fake answers as the provider did for the made-up menu in testdata.
type fake struct {
	t        *testing.T
	mu       sync.Mutex
	statuses []string // one per status call; the last one repeats
	uploads  []map[string]string
	sent     []string // the input of each translation
	answer   func(input string) string
	fail     int   // status of every call, when not 0
	hiccups  []int // status of the next status and results calls
}

func newFake(t *testing.T) (*fake, *sarvam.Client) {
	f := &fake{t: t, statuses: []string{"pending", "completed"}, answer: strings.ToUpper}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := sarvam.New(testKey)
	c.BaseURL, c.Poll = srv.URL, time.Millisecond
	return f, c
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := r.Header.Get("api-subscription-key"); got != testKey {
		f.t.Errorf("%s: key %q", r.URL.Path, got)
	}
	if f.fail != 0 {
		// An answer that repeats what it was sent, the key included.
		w.WriteHeader(f.fail)
		_, _ = io.WriteString(w, `{"error":{"message":"bad `+testKey+` Masala Dosa"}}`)
		return
	}
	if r.Method == http.MethodGet && len(f.hiccups) > 0 {
		w.WriteHeader(f.hiccups[0])
		f.hiccups = f.hiccups[1:]
		return
	}
	switch r.URL.Path {
	case "/doc-ai/v1/job/extract":
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: bounded by MaxBytesReader above.
			f.t.Error(err)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			f.t.Error(err)
			return
		}
		data, _ := io.ReadAll(file)
		f.uploads = append(f.uploads, map[string]string{"language": r.FormValue("language"), "schema": r.FormValue("schema"),
			"file": string(data), "type": header.Header.Get("Content-Type")})
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"job_id":"job-1","status":"pending"}`)
	case "/doc-ai/v1/job/job-1/status":
		status := f.statuses[0]
		if len(f.statuses) > 1 {
			f.statuses = f.statuses[1:]
		}
		_, _ = io.WriteString(w, `{"job_id":"job-1","status":"`+status+`"}`)
	case "/doc-ai/v1/job/job-1/results":
		_, _ = w.Write(recorded(f.t))
	case "/translate":
		var in struct {
			Input  string `json:"input"`
			Source string `json:"source_language_code"`
			Target string `json:"target_language_code"`
			Model  string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			f.t.Error(err)
		}
		if in.Source != "en-IN" || in.Target != "kn-IN" || in.Model != "sarvam-translate:v1" {
			f.t.Errorf("translate %+v", in)
		}
		f.sent = append(f.sent, in.Input)
		_ = json.NewEncoder(w).Encode(map[string]string{"translated_text": f.answer(in.Input)})
	default:
		http.NotFound(w, r)
	}
}

// recorded is the answer for the made-up menu, with a signed link put back.
func recorded(t *testing.T) []byte {
	data, err := os.ReadFile("testdata/results.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m["documents"].([]any)[0].(map[string]any)["source_file"] = "https://files.example.test/menu.jpg?signature=CHANGE_ME"
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func page() menuimport.Page { return menuimport.Page{JPEG: []byte("jpeg bytes"), Locale: "kn"} }

func extract(t *testing.T) (*fake, menuimport.PageResult) {
	t.Helper()
	f, c := newFake(t)
	res, err := c.Extract(t.Context(), page())
	if err != nil {
		t.Fatal(err)
	}
	return f, res
}

func TestExtractSendsThePageAndTheSchema(t *testing.T) {
	f, res := extract(t)
	if len(f.uploads) != 1 {
		t.Fatalf("%d uploads", len(f.uploads))
	}
	u := f.uploads[0]
	if u["language"] != "kn-IN" || u["file"] != "jpeg bytes" || u["type"] != "image/jpeg" || u["schema"] != string(menuimport.Schema) {
		t.Errorf("sent language %q, type %q, file %q", u["language"], u["type"], u["file"])
	}
	if res.ProviderJobID != "job-1" {
		t.Errorf("job %q", res.ProviderJobID)
	}
}

func TestExtractMapsFieldsAndBoxes(t *testing.T) {
	_, res := extract(t)
	if len(res.Categories) != 4 {
		t.Fatalf("%d categories, want 4", len(res.Categories))
	}
	dosa := res.Categories[0]
	if dosa.Names["en"].Text != "Dosa" || dosa.Names["kn"].Text != "ದೋಸೆ" || len(dosa.Names) != 2 || len(dosa.Items) != 2 {
		t.Errorf("first category %+v", dosa)
	}
	masala := dosa.Items[0]
	if masala.Names["kn"].Text != "ಮಸಾಲೆ ದೋಸೆ" || masala.Prices.Text != "₹80" || len(masala.Descriptions) != 0 {
		t.Errorf("first dish %+v", masala)
	}
	if masala.Names["en"].Confidence <= 0 || masala.Names["en"].Confidence > 1 {
		t.Errorf("confidence %v", masala.Names["en"].Confidence)
	}
	box := masala.Names["en"].Box
	if box == nil || box[0] < 0 || box[2] > 1 || box[0] >= box[2] || box[1] >= box[3] {
		t.Errorf("box %v", box)
	}
	paneer := res.Categories[3].Items[0]
	if paneer.Descriptions["en"].Text != "Cottage cheese grilled in the tandoor" || paneer.Prices.Text != "Half 150 / Full 260" {
		t.Errorf("paneer %+v", paneer)
	}
}

func TestBoxPrefersTheTextOverItsRegion(t *testing.T) {
	_, res := extract(t)
	var m struct {
		Annotations struct {
			Categories []struct {
				Items []struct {
					Prices struct {
						Sources []struct {
							BBox   []float64 `json:"bbox_norm"`
							Region []float64 `json:"region_norm"`
						} `json:"sources"`
					} `json:"prices"`
				} `json:"items"`
			} `json:"categories"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(recorded(t), &m); err != nil {
		t.Fatal(err)
	}
	for i, c := range m.Annotations.Categories {
		for j, it := range c.Items {
			if len(it.Prices.Sources) == 0 {
				continue
			}
			want := it.Prices.Sources[0].BBox
			if want == nil {
				want = it.Prices.Sources[0].Region
			}
			got := res.Categories[i].Items[j].Prices.Box
			if got == nil || got[0] != want[0] || got[3] != want[3] {
				t.Errorf("category %d dish %d: box %v, want %v", i, j, got, want)
			}
		}
	}
}

func TestRawHasNoSignedLink(t *testing.T) {
	_, res := extract(t)
	if !json.Valid(res.Raw) || strings.Contains(string(res.Raw), "source_file") || strings.Contains(string(res.Raw), "signature") {
		t.Errorf("raw answer: %.200s", res.Raw)
	}
	if !strings.Contains(string(res.Raw), "Masala Dosa") || !strings.Contains(string(res.Raw), "annotations") {
		t.Error("the raw answer lost its content")
	}
}

// A page is paid for and counted when it is sent, so a short failure while
// waiting asks again for the same job.
func TestExtractWaitsThroughAShortFailure(t *testing.T) {
	f, c := newFake(t)
	f.statuses, f.hiccups = []string{"completed"}, []int{429, 502}
	if _, err := c.Extract(t.Context(), page()); err != nil {
		t.Fatal(err)
	}
	if len(f.uploads) != 1 {
		t.Errorf("the page was sent %d times", len(f.uploads))
	}
	f.hiccups = []int{404}
	if _, err := c.Extract(t.Context(), page()); !errors.Is(err, menuimport.ErrRefused) {
		t.Errorf("a lost job: %v, want ErrRefused", err)
	}
}

func TestExtractTimesOut(t *testing.T) {
	if sarvam.New(testKey).Timeout != 90*time.Second {
		t.Error("the limit of one call is not 90 s")
	}
	f, c := newFake(t)
	f.statuses = []string{"running"}
	c.Timeout = 100 * time.Millisecond
	if _, err := c.Extract(t.Context(), page()); !errors.Is(err, menuimport.ErrProviderDown) {
		t.Fatalf("got %v, want ErrProviderDown", err)
	}
}

func TestFailedJobIsRefused(t *testing.T) {
	for _, status := range []string{"failed", "partially_completed", "cancelled"} {
		f, c := newFake(t)
		f.statuses = []string{status}
		_, err := c.Extract(t.Context(), page())
		// A partly read single page still has its result.
		if status == "partially_completed" {
			if err != nil {
				t.Errorf("%s: %v", status, err)
			}
			continue
		}
		if !errors.Is(err, menuimport.ErrRefused) {
			t.Errorf("%s: %v, want ErrRefused", status, err)
		}
	}
}

func TestProviderStatuses(t *testing.T) {
	for status, want := range map[int]error{
		429: menuimport.ErrRateLimited, 500: menuimport.ErrProviderDown, 503: menuimport.ErrProviderDown,
		400: menuimport.ErrRefused, 401: menuimport.ErrNotConfigured, 403: menuimport.ErrNotConfigured,
	} {
		f, c := newFake(t)
		f.fail = status
		if _, err := c.Extract(t.Context(), page()); !errors.Is(err, want) {
			t.Errorf("extract %d: %v, want %v", status, err, want)
		}
		if _, err := c.Translate(t.Context(), "en", "kn", []string{"Tea"}); !errors.Is(err, want) {
			t.Errorf("translate %d: %v, want %v", status, err, want)
		}
	}
}

func TestKeyNeverInError(t *testing.T) {
	f, c := newFake(t)
	f.fail = 401
	_, err := c.Extract(t.Context(), page())
	if err == nil || strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "Masala") {
		t.Errorf("error: %v", err)
	}
	c.BaseURL = "http://127.0.0.1:1" // nothing listens
	_, err = c.Translate(t.Context(), "en", "kn", []string{"Tea"})
	if !errors.Is(err, menuimport.ErrProviderDown) || strings.Contains(err.Error(), testKey) {
		t.Errorf("error: %v", err)
	}
}

// Go sends custom headers on to a redirect's host.
func TestKeyNotSentToARedirect(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the redirect was followed")
	}))
	t.Cleanup(other.Close)
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	t.Cleanup(srv.Close)
	c := sarvam.New(testKey)
	c.BaseURL = srv.URL
	if _, err := c.Translate(t.Context(), "en", "kn", []string{"Tea"}); err == nil {
		t.Error("a redirect was accepted")
	}
}

func TestNoKeyIsNotConfigured(t *testing.T) {
	c := sarvam.New("")
	c.BaseURL = "http://127.0.0.1:1"
	if _, err := c.Extract(t.Context(), page()); !errors.Is(err, menuimport.ErrNotConfigured) {
		t.Errorf("extract: %v", err)
	}
	if _, err := c.Translate(t.Context(), "en", "kn", []string{"Tea"}); !errors.Is(err, menuimport.ErrNotConfigured) {
		t.Errorf("translate: %v", err)
	}
}

func TestExtractStopsWithItsContext(t *testing.T) {
	f, c := newFake(t)
	f.statuses = []string{"pending"}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Extract(ctx, page()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestTranslateKeepsOrder(t *testing.T) {
	f, c := newFake(t)
	got, err := c.Translate(t.Context(), "en", "kn", []string{"tea", "", "coffee\nwith milk", "lassi"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"TEA", "", "COFFEE WITH MILK", "LASSI"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(f.sent) != 1 || f.sent[0] != "tea\ncoffee with milk\nlassi" {
		t.Errorf("sent %q", f.sent)
	}
}

func TestTranslateSplitsAt2000Characters(t *testing.T) {
	f, c := newFake(t)
	f.answer = func(s string) string { return s }
	// Kannada letters take three bytes each: the limit counts characters.
	texts := []string{strings.Repeat("ಅ", 999), strings.Repeat("ಆ", 1000), "x", strings.Repeat("ಇ", 1500)}
	got, err := c.Translate(t.Context(), "en", "kn", texts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != strings.Join(texts, "|") {
		t.Error("texts changed or moved")
	}
	if len(f.sent) != 2 {
		t.Fatalf("%d calls, want 2", len(f.sent))
	}
	for _, s := range f.sent {
		if n := len([]rune(s)); n > 2000 {
			t.Errorf("a call of %d characters", n)
		}
	}
	if _, err := c.Translate(t.Context(), "en", "kn", []string{strings.Repeat("a", 2001)}); !errors.Is(err, menuimport.ErrRefused) {
		t.Errorf("a text over the limit: %v", err)
	}
}

func TestTranslateSendsOneByOneWhenLinesDoNotMatch(t *testing.T) {
	f, c := newFake(t)
	// The service joins the lines of a group.
	f.answer = func(s string) string { return strings.ToUpper(strings.ReplaceAll(s, "\n", " ")) }
	got, err := c.Translate(t.Context(), "en", "kn", []string{"tea", "coffee"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "TEA|COFFEE" || len(f.sent) != 3 {
		t.Errorf("got %q after %q", got, f.sent)
	}
}

func TestTranslateRefusesAnEmptyAnswer(t *testing.T) {
	f, c := newFake(t)
	f.answer = func(string) string { return " " }
	if _, err := c.Translate(t.Context(), "en", "kn", []string{"tea"}); !errors.Is(err, menuimport.ErrRefused) {
		t.Errorf("got %v", err)
	}
	if _, err := c.Translate(t.Context(), "en", "fr", []string{"tea"}); !errors.Is(err, menuimport.ErrRefused) {
		t.Errorf("an unknown language: %v", err)
	}
}
