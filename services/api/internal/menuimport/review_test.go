package menuimport_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// translator answers "<language>:<text>" and records what it was sent.
type translator struct {
	mu    sync.Mutex
	calls []string // "from>to text"
	err   error
	// refuse is a text the provider takes in no call.
	refuse string
	// singles limits how many texts sent alone are answered; then the provider is busy.
	singles int
	// during runs while a call is on its way.
	during func()
}

func (f *translator) Translate(_ context.Context, from, to string, texts []string) ([]string, error) {
	if during := f.during; during != nil {
		f.during = nil
		during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range texts {
		f.calls = append(f.calls, from+">"+to+" "+t)
	}
	if f.err != nil {
		return nil, f.err
	}
	if f.refuse != "" && slices.Contains(texts, f.refuse) {
		return nil, menuimport.ErrRefused
	}
	if f.singles > 0 && len(texts) == 1 {
		if f.singles--; f.singles == 0 {
			return nil, menuimport.ErrRateLimited
		}
	}
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = to + ":" + t
	}
	return out, nil
}

// sent returns the calls made since the last time, in a fixed order.
func (f *translator) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	slices.Sort(out)
	return out
}

type check struct {
	*suite
	translator *translator
	worker     *menuimport.TranslateWorker
	id         uuid.UUID
}

// dish is one dish of a made-up page: texts by "locale" for names and
// "description.locale" for descriptions, and the printed price.
func dish(price string, texts map[string]string) menuimport.PageItem {
	it := menuimport.PageItem{Names: map[string]menuimport.Field{}, Descriptions: map[string]menuimport.Field{},
		Prices: menuimport.Field{Text: price, Confidence: 1, Box: &[4]float64{0.5, 0.1, 0.6, 0.2}}}
	for k, v := range texts {
		m := it.Names
		if l, ok := strings.CutPrefix(k, "description."); ok {
			m, k = it.Descriptions, l
		}
		m[k] = menuimport.Field{Text: v, Confidence: 1, Box: &[4]float64{0.1, 0.1, 0.4, 0.2}}
	}
	return it
}

// newCheck reads one page with the section "Dosa" and the dishes.
func newCheck(t *testing.T, locales []string, dishes ...menuimport.PageItem) *check {
	t.Helper()
	return checkOf(newSuite(t), locales, dishes...)
}

// checkOf is newCheck for whoever acts in s.
func checkOf(s *suite, locales []string, dishes ...menuimport.PageItem) *check {
	t := s.t
	t.Helper()
	asset := s.upload(restA, 1, "valid")
	page := section("Dosa")
	page.Categories[0].Items = dishes
	s.reader.pages[key(asset, 1)] = page
	c := &check{suite: s, translator: &translator{}, id: s.start([]uuid.UUID{asset}, locales...)}
	s.read(c.id)
	queue, err := jobs.NewInsertClient(s.d.Pools.Platform)
	if err != nil {
		t.Fatal(err)
	}
	c.worker = &menuimport.TranslateWorker{Pool: s.d.Pools.Platform, Translator: c.translator, Queue: queue,
		Provider: "test", Model: "test-translate", Logger: logging.New(io.Discard, "test", "v1")}
	return c
}

func (c *check) rows() []row { return c.detail(c.id).Rows }

// named returns the row whose first name is name.
func (c *check) named(name string) row {
	c.t.Helper()
	for _, r := range c.rows() {
		for _, x := range r.Texts {
			if x.Field == "name" && x.Text == name {
				return r
			}
		}
	}
	c.t.Fatalf("no row %q", name)
	return row{}
}

func (c *check) rowVersion(id string) int {
	c.t.Helper()
	return c.count(`SELECT version FROM menu_import_rows WHERE id = $1`, id)
}

func (c *check) patch(id string, body map[string]any) *httptest.ResponseRecorder {
	c.t.Helper()
	if _, ok := body["version"]; !ok {
		body["version"] = c.rowVersion(id)
	}
	return c.send(c.by, http.MethodPatch, c.at(restA, "/", c.id.String(), "/rows/", id), body)
}

func (c *check) accept(ids ...string) {
	c.t.Helper()
	for _, id := range ids {
		expect(c.t, "accept", c.patch(id, map[string]any{"review_state": "accepted"}), http.StatusOK, "")
	}
}

// acceptAll accepts the sections, then the dishes, one at a time.
func (c *check) acceptAll() {
	c.t.Helper()
	rows := c.rows()
	for _, kind := range []string{"category", "item"} {
		for _, r := range rows {
			if r.Kind == kind {
				c.accept(r.ID)
			}
		}
	}
}

func (c *check) startTranslating() {
	c.t.Helper()
	expect(c.t, "translate", c.send(c.by, http.MethodPost, c.at(restA, "/", c.id.String(), "/translate"), nil), http.StatusAccepted, "")
}

func (c *check) workTranslate(attempt int) error {
	ctx, cancel := context.WithTimeout(audit.WithSource(context.Background(), "worker"), c.worker.Timeout(nil))
	defer cancel()
	return c.worker.Work(ctx, &river.Job[menuimport.TranslateArgs]{
		JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: menuimport.MaxAttempts},
		Args:   c.nextTranslate()})
}

// nextTranslate is the job enqueued last.
func (c *check) nextTranslate() menuimport.TranslateArgs {
	c.t.Helper()
	var raw []byte
	var args menuimport.TranslateArgs
	err := c.d.Admin.QueryRow(context.Background(), `SELECT args FROM river.river_job WHERE kind = $1 ORDER BY id DESC LIMIT 1`,
		menuimport.TranslateKind).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &args)
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return args
}

// run runs the translating job until it has nothing left.
func (c *check) run() {
	c.t.Helper()
	for range 40 {
		if c.count(`SELECT count(*) FROM menu_imports WHERE id = $1 AND translate_until IS NOT NULL`, c.id) == 0 {
			return
		}
		if err := c.workTranslate(1); err != nil {
			c.t.Fatal(err)
		}
	}
	c.t.Fatal("still translating")
}

func (c *check) translate() {
	c.t.Helper()
	c.startTranslating()
	c.run()
}

func (r row) text(field, locale string) (string, string) {
	for _, x := range r.Texts {
		if x.Field == field && x.Locale == locale {
			return x.Text, x.Origin
		}
	}
	return "", ""
}

type estimate struct {
	Characters map[string]int `json:"characters"`
	Waiting    int            `json:"waiting_for_english"`
}

func (c *check) estimate() estimate {
	c.t.Helper()
	rec := c.send(c.by, http.MethodGet, c.at(restA, "/", c.id.String(), "/translation-estimate"), nil)
	expect(c.t, "estimate", rec, http.StatusOK, "")
	var e estimate
	unmarshal(c.t, rec, &e)
	return e
}

func fieldError(t *testing.T, rec *httptest.ResponseRecorder, field string) string {
	t.Helper()
	expect(t, "refused", rec, http.StatusUnprocessableEntity, "validation")
	errs, _ := decode(t, rec)["errors"].(map[string]any)
	code, _ := errs[field].(string)
	return code
}

func TestOnlyTickedLanguagesSent(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli", "description.en": "Soft"}))
	c.acceptAll()
	c.translate()
	want := []string{"en>kn Dosa", "en>kn Idli", "en>kn Soft"}
	if got := c.translator.sent(); !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	idli := c.named("Idli")
	if text, origin := idli.text("name", "kn"); text != "kn:Idli" || origin != "ai_draft" {
		t.Errorf("kn %q %q", text, origin)
	}
	// A person checks every draft (D-145).
	if idli.ReviewState != "pending" {
		t.Errorf("review state %s", idli.ReviewState)
	}
	if n := c.count(`SELECT count(*) FROM ai_runs WHERE purpose = 'translation' AND finished_at IS NOT NULL
		AND input_ref::text NOT LIKE '%Idli%'`); n != 1 {
		t.Errorf("%d translation runs", n)
	}
}

func TestPrintedTextNotSent(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli", "kn": "ಇಡ್ಲಿ"}))
	c.acceptAll()
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>kn Dosa"}) {
		t.Errorf("sent %v", got)
	}
	if text, origin := c.named("Idli").text("name", "kn"); text != "ಇಡ್ಲಿ" || origin != "printed" {
		t.Errorf("printed text became %q %q", text, origin)
	}
}

func TestEnglishNotMadeWhenPrinted(t *testing.T) {
	c := newCheck(t, []string{"en", "kn", "hi"}, dish("40", map[string]string{"en": "Idli", "kn": "ಇಡ್ಲಿ"}))
	c.acceptAll()
	c.translate()
	for _, call := range c.translator.sent() {
		if strings.Contains(call, ">en ") {
			t.Errorf("English was made: %s", call)
		}
	}
}

func TestHindiWaitsForAcceptedEnglish(t *testing.T) {
	c := newCheck(t, []string{"en", "kn", "hi"}, dish("40", map[string]string{"kn": "ಇಡ್ಲಿ"}))
	c.acceptAll()
	c.translate()
	got := c.translator.sent()
	if want := []string{"en>hi Dosa", "en>kn Dosa", "kn>en ಇಡ್ಲಿ"}; !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	// Not before a person has accepted the English draft.
	c.translate()
	if got := c.translator.sent(); len(got) != 0 {
		t.Errorf("sent %v", got)
	}
	if e := c.estimate(); e.Waiting != 1 {
		t.Errorf("waiting %d", e.Waiting)
	}
	c.acceptAll() // the sections first: they have new drafts too
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>hi en:ಇಡ್ಲಿ"}) {
		t.Errorf("sent %v", got)
	}
}

func TestHumanTextKept(t *testing.T) {
	c := newCheck(t, []string{"en", "kn", "ta"}, dish("40", map[string]string{"en": "Idli"}))
	id := c.named("Idli").ID
	expect(t, "type the Kannada name", c.patch(id, map[string]any{"texts": []map[string]any{{"field": "name", "locale": "kn", "text": "ಇಡ್ಲಿ"}}}), http.StatusOK, "")
	c.acceptAll()
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>kn Dosa", "en>ta Dosa", "en>ta Idli"}) {
		t.Errorf("sent %v", got)
	}
	if text, origin := c.named("Idli").text("name", "kn"); text != "ಇಡ್ಲಿ" || origin != "human" {
		t.Errorf("%q %q", text, origin)
	}
}

func TestTranslateTwiceSendsOnce(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}), dish("30", map[string]string{"en": "Vada"}))
	c.acceptAll()
	c.startTranslating()
	c.startTranslating()
	if n := c.count(`SELECT count(*) FROM river.river_job WHERE kind = 'menuimport.translate'`); n != 1 {
		t.Errorf("%d jobs", n)
	}
	c.run()
	if got := c.translator.sent(); len(got) != 3 {
		t.Errorf("sent %v", got)
	}
	if err := c.workTranslate(1); err != nil {
		t.Fatal(err)
	}
	c.translate()
	if got := c.translator.sent(); len(got) != 0 {
		t.Errorf("sent again %v", got)
	}
}

func TestSameTextSentOnce(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"},
		dish("6 pcs 40 / 12 pcs 70", map[string]string{"en": "Idli"}), dish("6 pcs 50 / 12 pcs 90", map[string]string{"en": "Vada"}))
	c.acceptAll()
	c.translate()
	want := []string{"en>kn 12 pcs", "en>kn 6 pcs", "en>kn Dosa", "en>kn Idli", "en>kn Vada"}
	if got := c.translator.sent(); !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	if text, _ := c.named("Vada").text("price_label", "kn"); text == "" {
		t.Error("the label of the second dish is missing")
	}
}

func TestRejectedRowNotSent(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}), dish("30", map[string]string{"en": "Vada"}))
	c.acceptAll()
	expect(t, "reject", c.patch(c.named("Vada").ID, map[string]any{"review_state": "rejected"}), http.StatusOK, "")
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>kn Dosa", "en>kn Idli"}) {
		t.Errorf("sent %v", got)
	}
}

func TestStaleRowConflicts(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	r := c.named("Idli")
	name := func(s string) map[string]any {
		return map[string]any{"version": 1, "texts": []map[string]any{{"field": "name", "locale": "en", "text": s}}}
	}
	expect(t, "first", c.patch(r.ID, name("Idly")), http.StatusOK, "")
	expect(t, "stale", c.patch(r.ID, name("Iddli")), http.StatusConflict, "version_conflict")
	if text, origin := c.named("Idly").text("name", "en"); text != "Idly" || origin != "human" {
		t.Errorf("%q %q", text, origin)
	}
}

func TestAcceptRefusesUnlabelledPrices(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("150/260", map[string]string{"en": "Meals"}))
	c.accept(c.named("Dosa").ID)
	id := c.named("Meals").ID
	rec := c.patch(id, map[string]any{"review_state": "accepted"})
	if code := fieldError(t, rec, "prices[0].label"); code != "label_required" {
		t.Errorf("%q: %s", code, rec.Body.String())
	}
	expect(t, "label and accept", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"label_code": "half", "amount_paise": 15000}, {"amount_paise": 26000}},
		"texts":  []map[string]any{{"field": "price_label", "position": 1, "locale": "en", "text": "Family"}}}), http.StatusOK, "")
	r := c.named("Meals")
	if r.ReviewState != "accepted" || len(r.Prices) != 2 || r.Prices[0].LabelCode != "half" {
		t.Errorf("%+v", r)
	}
	// Without prices a dish is accepted only as "price on request".
	body := map[string]any{"review_state": "accepted", "prices": []map[string]any{}}
	if code := fieldError(t, c.patch(id, body), "prices"); code != "entries_count" {
		t.Errorf("no price: %q", code)
	}
	expect(t, "on request", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "on_request", "prices": []map[string]any{}}),
		http.StatusOK, "")
}

func label(position int, text string) map[string]any {
	return map[string]any{"field": "price_label", "position": position, "locale": "en", "text": text}
}

func (r row) labels() []string {
	var out []string
	for _, x := range r.Texts {
		if x.Field == "price_label" {
			out = append(out, x.Text)
		}
	}
	return out
}

// A label whose price is gone is dropped with it.
func TestLabelWithoutItsPriceIsDropped(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("", map[string]string{"en": "Fish"}))
	c.accept(c.named("Dosa").ID)
	id := c.named("Fish").ID
	expect(t, "on request", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "on_request",
		"prices": []map[string]any{}, "texts": []map[string]any{label(0, "Whole")}}), http.StatusOK, "")
	if got := c.named("Fish").labels(); len(got) != 0 {
		t.Errorf("labels %v", got)
	}
}

func TestSentLabelsStayWhenThePricesChange(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("Plain 100 / Family 180", map[string]string{"en": "Meals"}))
	c.accept(c.named("Dosa").ID)
	id := c.named("Meals").ID
	if got := c.named("Meals").labels(); !slices.Equal(got, []string{"Plain", "Family"}) {
		t.Fatalf("read labels %v", got)
	}
	expect(t, "add a price", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 10000}, {"amount_paise": 18000}, {"amount_paise": 25000}},
		"texts":  []map[string]any{label(0, "Plain"), label(1, "Family"), label(2, "Party")}}), http.StatusOK, "")
	expect(t, "remove two", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 10000}}, "texts": []map[string]any{label(0, "Plain")}}), http.StatusOK, "")
	if got := c.named("Meals").labels(); !slices.Equal(got, []string{"Plain"}) {
		t.Errorf("labels %v", got)
	}
}

func TestStandardLabelReplacesATypedOne(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("Plain 100", map[string]string{"en": "Meals"}))
	c.accept(c.named("Dosa").ID)
	expect(t, "accept", c.patch(c.named("Meals").ID, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"label_code": "half", "amount_paise": 10000}},
		"texts":  []map[string]any{label(0, "Halff")}}), http.StatusOK, "")
	if got := c.named("Meals").labels(); len(got) != 0 {
		t.Errorf("labels %v", got)
	}
}

func TestRefusedTextNamesItsField(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	id := c.named("Idli").ID
	for field, e := range map[string]map[string]any{
		"description.en":     {"field": "description", "locale": "en", "text": "Soft\nwhite"},
		"name.kn":            {"field": "name", "locale": "kn", "text": strings.Repeat("a", 1001)},
		"prices[0].label.en": label(0, "a\nb"),
	} {
		want := "invalid"
		if field == "name.kn" {
			want = "too_long"
		}
		if code := fieldError(t, c.patch(id, map[string]any{"texts": []map[string]any{e}}), field); code != want {
			t.Errorf("%s: %q, want %q", field, code, want)
		}
	}
}

func TestAcceptRefusesLongName(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": strings.Repeat("a", 101), "kn": "Idli ಇಡ್ಲಿ"}))
	c.accept(c.named("Dosa").ID)
	r := c.rows()[1]
	if code := fieldError(t, c.patch(r.ID, map[string]any{"review_state": "accepted"}), "name.en"); code != "too_long" {
		t.Errorf("%q", code)
	}
	body := map[string]any{"review_state": "accepted", "texts": []map[string]any{
		{"field": "name", "locale": "en", "text": "Idli"}, {"field": "name", "locale": "kn", "text": "इडली"}}}
	if code := fieldError(t, c.patch(r.ID, body), "name.kn"); code != "wrong_script" {
		t.Errorf("%q", code)
	}
	// Nothing was saved by a refused request.
	if text, _ := c.rows()[1].text("name", "en"); len(text) != 101 {
		t.Errorf("name %q", text)
	}
	empty := map[string]any{"review_state": "accepted", "texts": []map[string]any{
		{"field": "name", "locale": "en", "text": ""}, {"field": "name", "locale": "kn", "text": ""}}}
	if code := fieldError(t, c.patch(r.ID, empty), "name.en"); code != "name_required" {
		t.Errorf("%q", code)
	}
}

func TestAcceptNeedsAcceptedCategory(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	id := c.named("Idli").ID
	if code := fieldError(t, c.patch(id, map[string]any{"review_state": "accepted"}), "category_row_id"); code != "category_not_accepted" {
		t.Errorf("%q", code)
	}
	c.accept(c.named("Dosa").ID, id)
}

func TestEstimateEqualsCharactersSent(t *testing.T) {
	c := newCheck(t, []string{"en", "kn", "hi"},
		dish("40", map[string]string{"en": "Idli", "description.en": "Soft  and   white"}), dish("30", map[string]string{"kn": "ವಡೆ"}))
	c.acceptAll()
	e := c.estimate()
	c.translate()
	got := map[string]int{}
	for _, call := range c.translator.sent() {
		lang, text, _ := strings.Cut(call, " ")
		_, to, _ := strings.Cut(lang, ">")
		got[to] += utf8.RuneCountInString(text)
	}
	a, _ := json.Marshal(e.Characters)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Errorf("estimate %s, sent %s", a, b)
	}
}

func TestEditedEnglishDropsOldDrafts(t *testing.T) {
	c := newCheck(t, []string{"en", "kn", "hi"}, dish("40", map[string]string{"en": "Idli", "hi": "इडली"}))
	c.acceptAll()
	c.translate()
	c.translator.sent()
	id := c.named("Idli").ID
	// A section with new drafts is accepted again before its dishes.
	if code := fieldError(t, c.patch(id, map[string]any{"review_state": "accepted"}), "category_row_id"); code != "category_not_accepted" {
		t.Errorf("%q", code)
	}
	c.acceptAll()
	// A price change translates nothing.
	expect(t, "price", c.patch(id, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 4500}}}), http.StatusOK, "")
	c.translate()
	if got := c.translator.sent(); len(got) != 0 {
		t.Errorf("sent after a price change %v", got)
	}
	expect(t, "rename", c.patch(id, map[string]any{"texts": []map[string]any{{"field": "name", "locale": "en", "text": "Idly"}}}), http.StatusOK, "")
	r := c.named("Idly")
	if text, _ := r.text("name", "kn"); text != "" || r.ReviewState != "pending" {
		t.Errorf("old draft %q, %s", text, r.ReviewState)
	}
	if text, _ := r.text("name", "hi"); text != "इडली" {
		t.Errorf("printed text %q", text)
	}
	c.accept(id)
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>kn Idly"}) {
		t.Errorf("sent %v", got)
	}
}

// Only the drafts made from the changed text go: correcting a translation
// keeps the checked English it was made from.
func TestCorrectedTranslationKeepsItsEnglish(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"hi": "इडली"}))
	for range 2 { // English from Hindi, then Kannada from English
		c.acceptAll()
		c.translate()
	}
	c.accept(c.named("Dosa").ID)
	id := c.named("इडली").ID
	name := func(locale, text string) map[string]any {
		return map[string]any{"review_state": "accepted", "texts": []map[string]any{{"field": "name", "locale": locale, "text": text}}}
	}
	for _, text := range []string{"ಇಡ್ಲಿ", "ಇಡ್ಡಲಿ"} { // corrected twice
		expect(t, "correct the Kannada", c.patch(id, name("kn", text)), http.StatusOK, "")
		if english, _ := c.named("इडली").text("name", "en"); english != "en:इडली" {
			t.Fatalf("English %q after %q", english, text)
		}
	}
	expect(t, "correct the Hindi", c.patch(id, name("hi", "इडलि")), http.StatusOK, "")
	r := c.named("इडलि")
	if english, _ := r.text("name", "en"); english != "" {
		t.Errorf("English %q of the old Hindi", english)
	}
	if kannada, _ := r.text("name", "kn"); kannada != "ಇಡ್ಡಲಿ" {
		t.Errorf("typed Kannada %q", kannada)
	}
}

func TestAddMissedDishAndRowReviewed(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	category := c.named("Dosa")
	add := func(body map[string]any) *httptest.ResponseRecorder {
		return c.send(c.admin, http.MethodPost, path(restA, "/", c.id.String(), "/rows"), body)
	}
	rec := add(map[string]any{"kind": "item", "category_row_id": category.ID, "price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 3000}}, "texts": []map[string]any{{"field": "name", "locale": "en", "text": "Vada"}}})
	expect(t, "add a dish", rec, http.StatusCreated, "")
	r := c.named("Vada")
	if r.Parent != category.ID || r.ReviewState != "pending" || r.Page != 0 || c.rows()[2].ID != r.ID {
		t.Errorf("%+v", r)
	}
	expect(t, "add a section", add(map[string]any{"kind": "category", "texts": []map[string]any{{"field": "name", "locale": "en", "text": "Drinks"}}}),
		http.StatusCreated, "")
	if code := fieldError(t, add(map[string]any{"kind": "item", "category_row_id": r.ID}), "category_row_id"); code != "unknown" {
		t.Errorf("%q", code)
	}
	c.accept(category.ID, c.named("Idli").ID, r.ID)
	for where, want := range map[string]int{
		`payload->>'kind' = 'item' AND payload->>'decision' = 'accepted' AND payload->>'corrected' = 'false' AND payload->>'added' = 'false'`: 1,
		`payload->>'added' = 'true'`: 1,
	} {
		if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'import.row_reviewed' AND ` + where); n != want {
			t.Errorf("%s: %d, want %d", where, n, want)
		}
	}
	idli := c.named("Idli").ID
	expect(t, "correct", c.patch(idli, map[string]any{"review_state": "accepted", "price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 4500}}}), http.StatusOK, "")
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'import.row_reviewed' AND payload->>'corrected' = 'true' AND payload->>'added' = 'false'`); n != 1 {
		t.Errorf("%d corrected", n)
	}
}

func TestTranslatingFails(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}))
	c.acceptAll()
	c.translator.err = menuimport.ErrProviderDown
	c.startTranslating()
	for attempt := 1; attempt < menuimport.MaxAttempts; attempt++ {
		if err := c.workTranslate(attempt); !errors.Is(err, menuimport.ErrProviderDown) {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
	}
	if err := c.workTranslate(menuimport.MaxAttempts); err != nil {
		t.Fatalf("last attempt: %v", err)
	}
	var d struct {
		Translating bool   `json:"translating"`
		Error       string `json:"translation_error"`
	}
	get := func() {
		d.Error = ""
		unmarshal(t, c.send(c.admin, http.MethodGet, path(restA, "/", c.id.String()), nil), &d)
	}
	if get(); d.Translating || d.Error != "provider_unavailable" {
		t.Errorf("%+v", d)
	}
	c.translator.err = nil
	c.startTranslating()
	if get(); !d.Translating || d.Error != "" {
		t.Errorf("started again: %+v", d)
	}
	c.run()
	if text, _ := c.named("Idli").text("name", "kn"); text != "kn:Idli" {
		t.Errorf("%q", text)
	}
}

// One text the provider does not take holds up no other.
func TestRefusedTextIsLeftOut(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}), dish("30", map[string]string{"en": "Vada"}),
		dish("50", map[string]string{"en": "Poori"}))
	c.acceptAll()
	c.translator.refuse = "Vada"
	c.translator.singles = 2 // busy after the first text: what is known is kept
	c.startTranslating()
	if err := c.workTranslate(1); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM menu_import_texts WHERE origin = 'ai_draft'`); n != 1 {
		t.Errorf("%d drafts after the busy round, want 1", n)
	}
	c.run()
	for _, name := range []string{"Dosa", "Idli", "Poori"} {
		if text, _ := c.named(name).text("name", "kn"); text != "kn:"+name {
			t.Errorf("%s: %q", name, text)
		}
	}
	if text, _ := c.named("Vada").text("name", "kn"); text != "" {
		t.Errorf("refused text %q", text)
	}
	var d struct {
		Error string `json:"translation_error"`
	}
	unmarshal(t, c.send(c.admin, http.MethodGet, path(restA, "/", c.id.String()), nil), &d)
	if d.Error != "texts_refused" {
		t.Errorf("error %q", d.Error)
	}
}

// When nothing of a group is taken, it is the provider that refuses.
func TestEverythingRefusedStopsTranslating(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}), dish("30", map[string]string{"en": "Vada"}))
	c.acceptAll()
	c.translator.err = menuimport.ErrRefused
	c.translate()
	if n := c.count(`SELECT count(*) FROM menu_imports WHERE id = $1 AND translate_error = 'provider_refused'`, c.id); n != 1 {
		t.Error("the reason is not provider_refused")
	}
}

func TestChecksOfOtherRestaurantNotFound(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	id := c.named("Idli").ID
	other := path(restB, "/", c.id.String())
	body := map[string]any{"version": 1, "review_state": "rejected"}
	expect(t, "change", c.send(c.admin, http.MethodPatch, other+"/rows/"+id, body), http.StatusNotFound, "")
	expect(t, "add", c.send(c.admin, http.MethodPost, other+"/rows", map[string]any{"kind": "category"}), http.StatusNotFound, "")
	expect(t, "estimate", c.send(c.admin, http.MethodGet, other+"/translation-estimate", nil), http.StatusNotFound, "")
	expect(t, "translate", c.send(c.admin, http.MethodPost, other+"/translate", nil), http.StatusNotFound, "")
	expect(t, "unknown row", c.send(c.by, http.MethodPatch, c.at(restA, "/", c.id.String(), "/rows/", uuid.NewString()), body), http.StatusNotFound, "")
	support := c.internalUser("support")
	mine := path(restA, "/", c.id.String())
	expect(t, "support changes", c.send(support, http.MethodPatch, mine+"/rows/"+id, body), http.StatusForbidden, "")
	expect(t, "support translates", c.send(support, http.MethodPost, mine+"/translate", nil), http.StatusForbidden, "")
	expect(t, "discard", c.send(c.admin, http.MethodPost, mine+"/discard", nil), http.StatusOK, "")
	expect(t, "changed after discard", c.patch(id, map[string]any{"review_state": "rejected"}), http.StatusConflict, "import_closed")
	expect(t, "translated after discard", c.send(c.admin, http.MethodPost, mine+"/translate", nil), http.StatusConflict, "import_closed")
}

// Every route of an import needs restaurants.draft.edit.
func TestImportRoutesNeedDraftEdit(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli"}))
	mine := path(restA, "/", c.id.String())
	// A photographer sees no restaurant without a shoot there.
	for role, status := range map[string]int{"support": http.StatusForbidden, "photographer": http.StatusNotFound} {
		user := c.internalUser(role)
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, path(restA), nil},
			{http.MethodPost, path(restA), map[string]any{"asset_ids": []string{uuid.NewString()}, "locales": []string{"en"}}},
			{http.MethodGet, path(restA, "/estimate?asset_ids=", uuid.NewString()), nil},
			{http.MethodGet, mine, nil},
			{http.MethodPost, mine + "/retry", nil},
			{http.MethodPost, mine + "/discard", nil},
			{http.MethodPost, mine + "/rows", map[string]any{"kind": "category"}},
			{http.MethodPatch, mine + "/rows/" + c.named("Idli").ID, map[string]any{"version": 1, "review_state": "rejected"}},
			{http.MethodGet, mine + "/translation-estimate", nil},
			{http.MethodPost, mine + "/translate", nil},
			{http.MethodPost, mine + "/apply", nil},
		} {
			expect(t, role+" "+r.method+" "+r.path, c.send(user, r.method, r.path, r.body), status, "")
		}
	}
}

func TestEditWhileTranslating(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}))
	c.acceptAll()
	id := c.named("Idli").ID
	c.translator.during = func() {
		expect(t, "rename", c.patch(id, map[string]any{"texts": []map[string]any{{"field": "name", "locale": "en", "text": "Idly"}}}),
			http.StatusOK, "")
	}
	c.translate()
	// The draft of the old name is not written.
	if text, _ := c.named("Idly").text("name", "kn"); text != "" {
		t.Errorf("draft %q", text)
	}
	if text, _ := c.named("Dosa").text("name", "kn"); text != "kn:Dosa" {
		t.Errorf("section %q", text)
	}
}

func TestDiscardWhileTranslating(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli"}))
	c.acceptAll()
	c.translator.during = func() {
		expect(t, "discard", c.send(c.admin, http.MethodPost, path(restA, "/", c.id.String(), "/discard"), nil), http.StatusOK, "")
	}
	c.startTranslating()
	if err := c.workTranslate(1); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM menu_import_texts WHERE origin = 'ai_draft'`); n != 0 {
		t.Errorf("%d drafts", n)
	}
	if n := c.count(`SELECT count(*) FROM ai_runs WHERE purpose = 'translation' AND finished_at IS NOT NULL`); n != 1 {
		t.Errorf("%d finished runs", n)
	}
}

// The founder, 2026-12-23: a language that is not ticked is used only to make
// a missing English name, which a person checks. Nothing is translated into it.
func TestUntickedPrintedTextOnlyMakesTheEnglishName(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("6 pcs 40 / 12 pcs 70", map[string]string{"ta": "வடை", "description.ta": "மொறுமொறு"}))
	c.acceptAll()
	if e := c.estimate(); e.Waiting != 1 {
		t.Errorf("waiting %d, want the name only", e.Waiting)
	}
	c.translate()
	want := []string{"en>kn 12 pcs", "en>kn 6 pcs", "en>kn Dosa", "ta>en வடை"}
	if got := c.translator.sent(); !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	r := c.named("வடை")
	if _, origin := r.text("name", "en"); origin != "ai_draft" || r.ReviewState != "pending" {
		t.Errorf("English %q, row %s", origin, r.ReviewState)
	}
	c.acceptAll()
	c.translate()
	if got := c.translator.sent(); !slices.Equal(got, []string{"en>kn en:வடை"}) {
		t.Errorf("sent %v", got)
	}
}
