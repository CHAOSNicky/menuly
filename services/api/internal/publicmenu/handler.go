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
)

// cacheControl lets a browser keep an answer for half a minute, the paused one
// too, so that a change or a resume shows quickly (doc 03 §7.3).
const cacheControl = "public, max-age=30"

const statePaused = "paused"

var errNotFound = apperr.New(apperr.NotFound, "not_found", "There is no menu at this address.")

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
	body, etag, err := h.read(r.Context(), chi.URLParam(r, "slug"), r.URL.Query().Get("locale"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", etag)
	if matches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body) //nolint:gosec // G705: JSON this handler encoded, sent as application/json
}

// read makes the answer of the restaurant at slug and its ETag, which covers
// the document, the language and whether the menu is shown or paused. Only an
// active restaurant shows its menu and only a paused one says so; any other,
// and one without a live menu, is not found.
func (h *Handler) read(ctx context.Context, slug, locale string) ([]byte, string, error) {
	row, err := store.New(h.Public).PublicMenuOfSlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", errNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("load the public menu: %w", err)
	}
	if row.Status != "active" && row.Status != statePaused {
		return nil, "", errNotFound
	}
	var doc publishing.Document
	if err := json.Unmarshal(row.Document, &doc); err != nil {
		return nil, "", fmt.Errorf("decode the public menu: %w", err)
	}
	doc = doc.In(locale)
	// The language the answer is in: In falls back to English alone.
	language := "en"
	if slices.Contains(doc.Languages, locale) {
		language = locale
	}
	state, answer := doc.State, any(doc)
	if row.Status == statePaused {
		state, answer = statePaused, paused{State: statePaused, Name: doc.Name}
	}
	body, err := json.Marshal(answer)
	if err != nil {
		return nil, "", fmt.Errorf("encode the public menu: %w", err)
	}
	return body, `"` + hex.EncodeToString(row.Sha256) + "-" + language + "-" + state + `"`, nil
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
