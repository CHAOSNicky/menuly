// Package sarvam reads menu pages and translates texts with Sarvam AI
// (D-25): Document AI Extract and sarvam-translate:v1. Its errors never hold
// the key, a text of the menu or the provider's message.
package sarvam

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
)

const (
	baseURL = "https://api.sarvam.ai"
	// maxTranslate is the most characters one translation call takes.
	maxTranslate = 2000
	// maxAnswer bounds what is read from the provider.
	maxAnswer = 10 << 20
)

// languages maps our locales to the provider's codes.
var languages = map[string]string{"en": "en-IN", "kn": "kn-IN", "hi": "hi-IN", "ta": "ta-IN"}

// Client calls the provider. Without a key every call fails with
// menuimport.ErrNotConfigured.
type Client struct {
	BaseURL string
	Timeout time.Duration // of one Extract, or of one translation request
	Poll    time.Duration // between two status requests
	key     string
	http    *http.Client
}

var (
	_ menuimport.Extractor  = (*Client)(nil)
	_ menuimport.Translator = (*Client)(nil)
)

// ExtractModel names the reader in the record of each run.
const ExtractModel = "doc-ai-extract"

// TranslateModel is the translation model asked for.
const TranslateModel = "sarvam-translate:v1"

// New returns the client of the real service.
func New(key string) *Client {
	return &Client{BaseURL: baseURL, Timeout: 90 * time.Second, Poll: time.Second, key: key,
		// Go would send the key header on to a redirect's host.
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// send makes one request and returns the body of a 2xx answer.
func (c *Client) send(ctx context.Context, method, path, contentType string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("%w: build the request: %w", menuimport.ErrRefused, err)
	}
	req.Header.Set("api-subscription-key", c.key)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", menuimport.ErrProviderDown, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("%w: read the answer: %w", menuimport.ErrProviderDown, err)
	}
	switch {
	case res.StatusCode/100 == 2:
		return data, nil
	case res.StatusCode == http.StatusTooManyRequests:
		return nil, menuimport.ErrRateLimited
	case slices.Contains([]int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden}, res.StatusCode):
		// The key or the account, not what was sent.
		return nil, fmt.Errorf("%w: status %d", menuimport.ErrNotConfigured, res.StatusCode)
	case res.StatusCode >= http.StatusInternalServerError:
		return nil, fmt.Errorf("%w: status %d", menuimport.ErrProviderDown, res.StatusCode)
	default:
		return nil, fmt.Errorf("%w: status %d", menuimport.ErrRefused, res.StatusCode)
	}
}

// decode reads a JSON answer. A broken answer counts as the provider failing.
func decode(data []byte, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: the answer is not the expected JSON", menuimport.ErrProviderDown)
	}
	return nil
}

// ask reads from a job that was started. The page is paid for, so a short
// failure of the provider is waited out until the time of the call is up.
func (c *Client) ask(ctx context.Context, path string) ([]byte, error) {
	for {
		data, err := c.send(ctx, http.MethodGet, path, "", nil)
		if !errors.Is(err, menuimport.ErrRateLimited) && !errors.Is(err, menuimport.ErrProviderDown) {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(c.Poll):
		}
	}
}

// Extract sends one page, waits for the job and returns what was read.
func (c *Client) Extract(ctx context.Context, page menuimport.Page) (menuimport.PageResult, error) {
	var none menuimport.PageResult
	if c.key == "" {
		return none, menuimport.ErrNotConfigured
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	job, err := c.start(ctx, page)
	if err != nil {
		return none, err
	}
	for {
		data, err := c.ask(ctx, "/doc-ai/v1/job/"+job+"/status")
		if err != nil {
			return none, err
		}
		var s struct {
			Status string `json:"status"`
		}
		if err := decode(data, &s); err != nil {
			return none, err
		}
		switch s.Status {
		case "completed", "partially_completed":
			data, err := c.ask(ctx, "/doc-ai/v1/job/"+job+"/results")
			if err != nil {
				return none, err
			}
			res, err := parseResult(data)
			res.ProviderJobID = job
			return res, err
		case "failed", "cancelled":
			return none, fmt.Errorf("%w: the job %s", menuimport.ErrRefused, s.Status)
		}
		select {
		case <-ctx.Done():
			return none, fmt.Errorf("%w: %w", menuimport.ErrProviderDown, ctx.Err())
		case <-time.After(c.Poll):
		}
	}
}

// start uploads the page and returns the job's ID.
func (c *Client) start(ctx context.Context, page menuimport.Page) (string, error) {
	language, ok := languages[page.Locale]
	if !ok {
		return "", fmt.Errorf("%w: unknown language", menuimport.ErrRefused)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="page.jpg"`},
		"Content-Type":        {"image/jpeg"},
	})
	if err == nil {
		_, err = part.Write(page.JPEG)
	}
	if err == nil {
		err = w.WriteField("schema", string(menuimport.Schema))
	}
	if err == nil {
		err = w.WriteField("language", language)
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return "", fmt.Errorf("build the upload: %w", err)
	}
	data, err := c.send(ctx, http.MethodPost, "/doc-ai/v1/job/extract", w.FormDataContentType(), &body)
	if err != nil {
		return "", err
	}
	var started struct {
		JobID string `json:"job_id"`
	}
	if err := decode(data, &started); err != nil {
		return "", err
	}
	// The ID becomes part of a path.
	if started.JobID == "" || strings.ContainsAny(started.JobID, "/?#.") {
		return "", fmt.Errorf("%w: no usable job ID", menuimport.ErrProviderDown)
	}
	return started.JobID, nil
}

// annotation is how sure the provider is of one field, and where it read it.
type annotation struct {
	Confidence float64 `json:"confidence"`
	Sources    []struct {
		BBox   []float64 `json:"bbox_norm"`
		Region []float64 `json:"region_norm"`
	} `json:"sources"`
}

// node is one object of the result or of its annotations: a category or a dish.
type node map[string]json.RawMessage

// parseResult maps the answer; a field with no printed text is left out.
func parseResult(data []byte) (menuimport.PageResult, error) {
	var none menuimport.PageResult
	var answer struct {
		Result *struct {
			Categories []node `json:"categories"`
		} `json:"result"`
		Annotations struct {
			Categories []node `json:"categories"`
		} `json:"annotations"`
	}
	if err := decode(data, &answer); err != nil {
		return none, err
	}
	if answer.Result == nil {
		return none, fmt.Errorf("%w: no result", menuimport.ErrRefused)
	}
	raw, err := withoutLinks(data)
	if err != nil {
		return none, err
	}
	out := menuimport.PageResult{Raw: raw}
	for i, c := range answer.Result.Categories {
		marks := at(answer.Annotations.Categories, i)
		category := menuimport.PageCategory{Names: fields(c, marks, "name_")}
		var items, itemMarks []node
		// A section without dishes has no list; annotations may lack one too.
		_ = json.Unmarshal(c["items"], &items)
		_ = json.Unmarshal(marks["items"], &itemMarks)
		for j, it := range items {
			m := at(itemMarks, j)
			category.Items = append(category.Items, menuimport.PageItem{
				Names: fields(it, m, "name_"), Descriptions: fields(it, m, "description_"),
				Prices: field(it, m, "prices"),
			})
		}
		out.Categories = append(out.Categories, category)
	}
	return out, nil
}

func at(nodes []node, i int) node {
	if i < len(nodes) {
		return nodes[i]
	}
	return nil
}

// fields returns the printed texts of prefix+locale, keyed by locale.
func fields(value, marks node, prefix string) map[string]menuimport.Field {
	out := map[string]menuimport.Field{}
	for locale := range languages {
		if f := field(value, marks, prefix+locale); f.Text != "" {
			out[locale] = f
		}
	}
	return out
}

func field(value, marks node, key string) menuimport.Field {
	var text string
	// null, or anything but a text, is not printed.
	if json.Unmarshal(value[key], &text) != nil || strings.TrimSpace(text) == "" {
		return menuimport.Field{}
	}
	f := menuimport.Field{Text: strings.TrimSpace(text)}
	var a annotation
	// Without an annotation the confidence stays 0, so a person looks.
	if json.Unmarshal(marks[key], &a) != nil {
		return f
	}
	f.Confidence = a.Confidence
	if len(a.Sources) > 0 {
		box := a.Sources[0].BBox
		if len(box) != 4 {
			box = a.Sources[0].Region
		}
		if len(box) == 4 {
			f.Box = &[4]float64{box[0], box[1], box[2], box[3]}
		}
	}
	return f
}

// withoutLinks drops every source_file, the signed link to the uploaded page.
func withoutLinks(data []byte) (json.RawMessage, error) {
	var v any
	if err := decode(data, &v); err != nil {
		return nil, err
	}
	var strip func(any)
	strip = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			delete(v, "source_file")
			for _, child := range v {
				strip(child)
			}
		case []any:
			for _, child := range v {
				strip(child)
			}
		}
	}
	strip(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("write the answer: %w", err)
	}
	return out, nil
}

// Translate sends the texts joined by line breaks, up to the limit of one
// call. A line break inside a text becomes a space. Empty texts stay empty and
// are not sent.
func (c *Client) Translate(ctx context.Context, from, to string, texts []string) ([]string, error) {
	if c.key == "" {
		return nil, menuimport.ErrNotConfigured
	}
	source, target := languages[from], languages[to]
	if source == "" || target == "" {
		return nil, fmt.Errorf("%w: unknown language", menuimport.ErrRefused)
	}
	out := make([]string, len(texts))
	var group []string
	var places []int // where each text of the group belongs
	size := 0
	flush := func() error {
		if len(group) == 0 {
			return nil
		}
		translated, err := c.translateGroup(ctx, source, target, group)
		if err != nil {
			return err
		}
		for i, place := range places {
			out[place] = translated[i]
		}
		group, places, size = nil, nil, 0
		return nil
	}
	for i, text := range texts {
		text = strings.Join(strings.Fields(text), " ")
		n := utf8.RuneCountInString(text)
		switch {
		case n == 0:
			continue
		case n > maxTranslate:
			return nil, fmt.Errorf("%w: a text of %d characters", menuimport.ErrRefused, n)
		case len(group) > 0 && size+1+n > maxTranslate:
			if err := flush(); err != nil {
				return nil, err
			}
		}
		if len(group) > 0 {
			size++ // the line break
		}
		group, places, size = append(group, text), append(places, i), size+n
	}
	return out, flush()
}

// translateGroup translates one group. When the answer does not have a line
// for each text, the texts are sent one by one.
func (c *Client) translateGroup(ctx context.Context, source, target string, group []string) ([]string, error) {
	answer, err := c.translate(ctx, source, target, strings.Join(group, "\n"))
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	if len(group) == 1 {
		lines = []string{strings.Join(strings.Fields(answer), " ")}
	}
	if len(lines) == len(group) {
		complete := true
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
			complete = complete && lines[i] != ""
		}
		if complete {
			return lines, nil
		}
	}
	if len(group) == 1 {
		return nil, fmt.Errorf("%w: an empty translation", menuimport.ErrRefused)
	}
	out := make([]string, len(group))
	for i, text := range group {
		one, err := c.translateGroup(ctx, source, target, []string{text})
		if err != nil {
			return nil, err
		}
		out[i] = one[0]
	}
	return out, nil
}

func (c *Client) translate(ctx context.Context, source, target, input string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"input": input, "source_language_code": source,
		"target_language_code": target, "model": TranslateModel})
	if err != nil {
		return "", fmt.Errorf("write the request: %w", err)
	}
	data, err := c.send(ctx, http.MethodPost, "/translate", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"translated_text"`
	}
	if err := decode(data, &out); err != nil {
		return "", err
	}
	return out.Text, nil
}
