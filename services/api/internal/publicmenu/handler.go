// Package publicmenu serves the menu a restaurant has put live (PB-9). It reads
// through the app_public role only, which sees the restaurant's address and
// status and the document its public menu points to.
package publicmenu

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/publicmenu/store"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// cacheControl lets a browser keep an answer for half a minute, the paused one
// too, so that a change or a resume shows quickly (doc 03 §7.3).
const cacheControl = "public, max-age=30"

// The states of an answer; a restaurant's status of the same names.
const (
	stateLive     = "live"
	statePaused   = "paused"
	statusActive  = "active"
	statusChurned = "churned"
)

// The same problem as the PublicMenu rule's, so that no refusal says more than
// another.
var errNotFound = apperr.New(apperr.NotFound, "not_found", "")

// Handler answers GET /api/public/menus/{slug} behind the PublicMenu rule,
// which has checked that the slug is the host's.
type Handler struct {
	Public *pgxpool.Pool // app_public
}

// paused is the answer of a paused restaurant: that, and its name.
type paused struct {
	State string           `json:"state"`
	Name  publishing.Words `json:"name"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	slug, locale := chi.URLParam(r, "slug"), r.URL.Query().Get("locale")
	// A held answer is confirmed from the stored hash alone, so that asking
	// again costs little.
	if held := r.Header.Get("If-None-Match"); held != "" {
		etag, err := h.tag(r.Context(), slug, locale)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if matches(held, etag) {
			cacheHeaders(w, etag)
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	body, etag, err := h.read(r.Context(), slug, locale)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	cacheHeaders(w, etag)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body) //nolint:gosec // G705: JSON this handler encoded, sent as application/json
}

func cacheHeaders(w http.ResponseWriter, etag string) {
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", etag)
}

// etagOf is the ETag of the answer: it covers the document, the language asked
// for and whether the menu is shown or paused. A language the product does not
// have is English. Only an active restaurant shows its menu; a paused one, and
// one that left (D-31), says it is paused; any other is not found.
func etagOf(status, locale string, sha []byte) (string, error) {
	state := stateLive
	switch status {
	case statusActive:
	case statePaused, statusChurned:
		state = statePaused
	default:
		return "", errNotFound
	}
	if !slices.Contains(translation.Locales, locale) {
		locale = "en"
	}
	return `"` + hex.EncodeToString(sha) + "-" + locale + "-" + state + `"`, nil
}

// tag is the ETag of the answer of the restaurant at slug, without reading its
// document.
func (h *Handler) tag(ctx context.Context, slug, locale string) (string, error) {
	row, err := store.New(h.Public).PublicMenuStamp(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load the stamp of the public menu: %w", err)
	}
	return etagOf(row.Status, locale, row.Sha256)
}

// read makes the answer of the restaurant at slug and its ETag. A restaurant
// without a live menu is not found.
func (h *Handler) read(ctx context.Context, slug, locale string) ([]byte, string, error) {
	row, err := store.New(h.Public).PublicMenuOfSlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", errNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("load the public menu: %w", err)
	}
	etag, err := etagOf(row.Status, locale, row.Sha256)
	if err != nil {
		return nil, "", err
	}
	var doc publishing.Document
	if err := json.Unmarshal(row.Document, &doc); err != nil {
		return nil, "", fmt.Errorf("decode the public menu: %w", err)
	}
	doc = doc.In(locale)
	answer := any(doc)
	if row.Status != statusActive {
		answer = paused{State: statePaused, Name: doc.Name}
	}
	body, err := json.Marshal(answer)
	if err != nil {
		return nil, "", fmt.Errorf("encode the public menu: %w", err)
	}
	return body, etag, nil
}

// matches says whether an If-None-Match header names etag. A weak tag counts,
// since a proxy that compresses an answer may mark it so.
func matches(header, etag string) bool {
	for tag := range strings.SplitSeq(header, ",") {
		tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
		if tag == etag || tag == "*" {
			return true
		}
	}
	return false
}
