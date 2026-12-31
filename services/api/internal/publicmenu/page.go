package publicmenu

// The first page of a restaurant host (D-32): the built app's index.html,
// filled from the live menu, so that a phone shows the restaurant and its
// prices before the app has arrived, and without it.

import (
	"bytes"
	"context"
	_ "embed" // the template and the words
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/publicmenu/store"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// PageCSP is the Content-Security-Policy of a restaurant host's pages; Caddy
// sends the same with the files it serves (infra/instance/Caddyfile).
const PageCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// The places of index.html that are filled.
const (
	headStart = "<!--page:head-->"
	headEnd   = "<!--/page:head-->"
	bodyMark  = "<!--page:body-->"
	htmlTag   = `<html lang="en">`
)

//go:embed page.tmpl
var pageTemplate string

var pageTemplates = template.Must(template.New("page").Parse(pageTemplate))

//go:embed words.json
var wordsFile []byte

var words = func() map[string]map[string]string {
	var w map[string]map[string]string
	if err := json.Unmarshal(wordsFile, &w); err != nil {
		panic(fmt.Sprintf("publicmenu: words.json: %v", err))
	}
	return w
}()

// Words returns the words of the plain menu by language and key.
func Words() map[string]map[string]string { return words }

// CheckDir says whether dir holds the built app's index.html with the places
// the page fills.
func CheckDir(dir string) error {
	_, err := readIndex(dir)
	return err
}

func readIndex(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "index.html")) //nolint:gosec // G304: the folder comes from the configuration
	if err != nil {
		return "", fmt.Errorf("read the public menu page: %w", err)
	}
	page := string(raw)
	for _, mark := range []string{headStart, headEnd, bodyMark, htmlTag} {
		if !strings.Contains(page, mark) {
			return "", fmt.Errorf("the public menu page in %s has no %s", dir, mark)
		}
	}
	return page, nil
}

// Page answers GET /api/public/page behind the PublicPage rule, which takes the
// restaurant from the host.
type Page struct {
	Public *pgxpool.Pool // app_public
	Dir    string        // the built public menu app
	// Origin is https://<slug>.<domain> of a restaurant.
	Origin func(slug string) string
	Site   string // Menuly's own site
	Bucket *identity.Bucket
	Logger *slog.Logger
}

type text struct{ Lang, Text string }

type price struct {
	Label         *text
	Amount, Usual string
}

type dish struct {
	Name, Diet text
	Prices     []price
	Note       string
}

type category struct {
	Name   text
	Dishes []dish
}

// foot holds the links below the plain menu, like those below the design (D-38).
type foot struct{ Site, Privacy, PoweredBy string }

type pageData struct {
	Noindex                                             bool
	Title, Description, Canonical, Image, Preload, Lang string
	Name                                                *text
	Lines, Notes                                        []string
	Categories                                          []category
	Foot                                                *foot
}

func (h *Page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	slug, ok := authz.PageSlug(r.Context())
	if !ok {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	// The file is read on each request, so that it is always the one Caddy
	// serves beside it, also right after a release.
	index, err := readIndex(h.Dir)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	// An address over its limit gets the page as built: the app reads the menu
	// by itself.
	if !h.Bucket.AllowRequest(r) {
		write(w, http.StatusOK, true, index)
		return
	}
	data, status, err := h.load(r.Context(), slug, r.URL.Query().Get("lang"))
	if err != nil {
		h.Logger.ErrorContext(r.Context(), "public page: load failed", "error", err)
		httpx.WriteStatus(w, r, http.StatusServiceUnavailable, "unavailable")
		return
	}
	page, err := fill(index, data)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	write(w, status, data.Noindex, page)
}

func write(w http.ResponseWriter, status int, noindex bool, page string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", PageCSP)
	h.Set("Cache-Control", "no-cache")
	if noindex {
		h.Set("X-Robots-Tag", "noindex")
	}
	h.Set("Content-Length", strconv.Itoa(len(page)))
	w.WriteHeader(status)
	_, _ = w.Write([]byte(page)) //nolint:gosec // G705: the built page, filled through html/template
}

func fill(index string, data pageData) (string, error) {
	var head, body bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&head, "head", data); err != nil {
		return "", fmt.Errorf("write the head of the page: %w", err)
	}
	if err := pageTemplates.ExecuteTemplate(&body, "body", data); err != nil {
		return "", fmt.Errorf("write the plain menu: %w", err)
	}
	before, rest, _ := strings.Cut(index, headStart)
	_, after, _ := strings.Cut(rest, headEnd)
	page := before + head.String() + after
	page = strings.Replace(page, htmlTag, `<html lang="`+data.Lang+`">`, 1)
	return strings.Replace(page, bodyMark, body.String(), 1), nil
}

// load gathers what the page of the restaurant at slug says to a diner who
// asks for lang, and its status.
func (h *Page) load(ctx context.Context, slug, lang string) (pageData, int, error) {
	row, err := store.New(h.Public).PublicPageOfSlug(ctx, slug)
	missing := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !missing {
		return pageData{}, 0, err
	}
	if missing || (row.Status != statusActive && row.Status != statePaused && row.Status != statusChurned) {
		// Which languages a restaurant has is not told, so any may be asked for.
		if !slices.Contains(translation.Locales, lang) {
			lang = "en"
		}
		title := words[lang]["notFound"]
		return pageData{Noindex: true, Lang: lang, Title: title, Name: &text{lang, title}}, http.StatusNotFound, nil
	}
	var doc publishing.Document
	if err := json.Unmarshal(row.Document, &doc); err != nil {
		return pageData{}, 0, fmt.Errorf("decode the public menu: %w", err)
	}
	lang = doc.Language(lang)
	say := func(w publishing.Words) text {
		if s, ok := w[lang]; ok && s != "" {
			return text{lang, s}
		}
		return text{"en", w["en"]}
	}
	name, origin, w := say(doc.Name), h.Origin(slug), words[lang]
	data := pageData{Lang: lang, Name: &name, Canonical: origin + "/", Preload: "/api/public/menus/" + slug,
		Noindex: !row.ListedInSearch.Bool || row.Status != statusActive}
	if lang != "en" {
		data.Preload += "?locale=" + lang
	}
	if row.Status != statusActive {
		data.Title, data.Lines = name.Text, []string{w["paused"], w["askStaff"]}
		return data, http.StatusOK, nil
	}
	data.Title = name.Text + " · " + w["menu"]
	if doc.Slogan != nil {
		data.Description = say(doc.Slogan).Text
	} else if doc.Description != nil {
		data.Description = say(doc.Description).Text
	}
	if picture := doc.Cover; picture != nil {
		data.Image = origin + "/media/" + picture.Name + "-" + strconv.Itoa(picture.Width) + ".jpg"
	} else if picture := doc.Logo; picture != nil {
		data.Image = origin + "/media/" + picture.Name + "-" + strconv.Itoa(picture.Width) + ".jpg"
	}
	for _, c := range doc.Categories {
		if len(c.Dishes) == 0 {
			continue
		}
		out := category{Name: say(c.Names)}
		for _, d := range c.Dishes {
			out.Dishes = append(out.Dishes, plainDish(doc, d, say, w, lang))
		}
		data.Categories = append(data.Categories, out)
	}
	if len(data.Categories) == 0 {
		data.Lines = []string{w["noDishes"]}
	}
	switch doc.TaxDisplay {
	case "inclusive":
		data.Notes = append(data.Notes, w["taxInclusive"])
	case "exclusive":
		data.Notes = append(data.Notes, w["taxExclusive"])
	}
	data.Notes = append(data.Notes, w["allergenNote"])
	data.Foot = &foot{Site: h.Site, Privacy: w["privacy"], PoweredBy: w["poweredBy"]}
	return data, http.StatusOK, nil
}

// plainDish is a dish of the plain menu: its name, diet word, prices and
// whether it is sold out.
func plainDish(doc publishing.Document, d publishing.Dish, say func(publishing.Words) text,
	w map[string]string, lang string) dish {
	out := dish{Name: say(d.Names), Diet: text{lang, w["dietUnknown"]}}
	if d.DietaryClass != nil {
		if word, ok := doc.Words.Dietary[*d.DietaryClass]; ok {
			out.Diet = say(word)
		}
	}
	for _, p := range d.Prices {
		line := price{Amount: rupees(p.AmountPaise)}
		if p.OfferPaise != nil {
			line.Amount, line.Usual = rupees(*p.OfferPaise), rupees(p.AmountPaise)
		}
		if p.Label != nil {
			label := say(doc.PriceLabels[*p.Label])
			line.Label = &label
		}
		out.Prices = append(out.Prices, line)
	}
	if len(d.Prices) == 0 {
		out.Prices = []price{{Amount: w["onRequest"]}}
	}
	if !d.Available {
		out.Note = w["soldOut"]
	}
	return out
}

// rupees writes an amount as the menu does, grouped the Indian way: ₹1,20,000,
// with paise only when there are some.
func rupees(paise int64) string {
	digits := strconv.FormatInt(paise/100, 10)
	if n := len(digits); n > 3 {
		head, tail := digits[:n-3], digits[n-3:]
		for i := len(head) - 2; i > 0; i -= 2 {
			head = head[:i] + "," + head[i:]
		}
		digits = head + "," + tail
	}
	if rest := paise % 100; rest != 0 {
		digits += fmt.Sprintf(".%02d", rest)
	}
	return "₹" + digits
}
