// Package menuimport turns a checked printed menu into a draft that a person
// checks (D-137, doc 03 §11). The provider is behind Extractor and Translator,
// so it can be replaced (D-25).
package menuimport

import (
	"context"
	"encoding/json"
	"errors"
)

// The errors of a provider. Their text is what a failed page records.
var (
	ErrRateLimited   = errors.New("provider_rate_limited") // the job tries again
	ErrProviderDown  = errors.New("provider_unavailable")  // the job tries again
	ErrRefused       = errors.New("provider_refused")      // the same request would fail again
	ErrNotConfigured = errors.New("provider_not_configured")
)

// Page is one clean page picture.
type Page struct {
	JPEG []byte
	// Locale is the language the page is mainly printed in: en, kn, hi or ta.
	Locale string
}

// Extractor reads one page of a menu.
type Extractor interface {
	Extract(ctx context.Context, page Page) (PageResult, error)
}

// Translator translates short texts. The answer has the same length and order.
type Translator interface {
	Translate(ctx context.Context, from, to string, texts []string) ([]string, error)
}

// Field is one printed text as it was read.
type Field struct {
	Text       string
	Confidence float64     // 0 to 1
	Box        *[4]float64 // left, top, right, bottom as parts of the page
}

// PageItem is one dish. The maps are keyed by locale and hold only printed texts.
type PageItem struct {
	Names, Descriptions map[string]Field
	Prices              Field
}

// PageCategory is one section of the menu.
type PageCategory struct {
	Names map[string]Field
	Items []PageItem
}

// PageResult is what was read on one page.
type PageResult struct {
	Categories    []PageCategory
	ProviderJobID string
	Raw           json.RawMessage // the provider's answer, without signed links
}
