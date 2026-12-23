package menuimport

// The job that reads an import, one page per run (doc 03 §9).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// ReadKind is the job that reads the next page of an import.
const ReadKind = "menuimport.read"

// MaxAttempts is how often a page is sent when the provider is busy or down.
// Every send counts towards the day's limit.
const MaxAttempts = 4

const originPrinted = "printed"

// ReadArgs names the import to read.
type ReadArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	ImportID     uuid.UUID `json:"import_id"`
}

// Kind is the River job kind.
func (ReadArgs) Kind() string { return ReadKind }

// InsertOpts limits the attempts.
func (ReadArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: MaxAttempts} }

// ReadWorker sends one page to the provider and writes what was read. It runs
// as app_platform, so every query names the restaurant.
type ReadWorker struct {
	river.WorkerDefaults[ReadArgs]
	Pool      *pgxpool.Pool
	Storage   media.Storage
	Extractor Extractor
	Queue     *river.Client[pgx.Tx]
	Provider  string // recorded with every run
	Model     string
	Logger    *slog.Logger
	Now       func() time.Time // nil: time.Now
}

// Timeout covers one page: the provider client gives up after 90 seconds.
func (w *ReadWorker) Timeout(*river.Job[ReadArgs]) time.Duration { return 2 * time.Minute }

// sending is one page on its way to the provider.
type sending struct {
	seq     int32
	asset   uuid.UUID
	pageNo  int32
	run     uuid.UUID
	locales []string
	picture []byte
	started time.Time
}

// Work reads the next waiting page of the import, then enqueues the one after
// or finishes the import. A repeated job writes nothing twice.
func (w *ReadWorker) Work(ctx context.Context, job *river.Job[ReadArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ImportID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or import_id is missing")))
	}
	err := w.readNext(ctx, job)
	if err != nil && job.Attempt >= job.MaxAttempts {
		// No job would read this import again: stop it, so it can be retried.
		if stopErr := w.giveUp(ctx, a); stopErr != nil {
			return errors.Join(err, stopErr)
		}
	}
	return err
}

// giveUp fails every waiting page and finishes the import.
func (w *ReadWorker) giveUp(ctx context.Context, a ReadArgs) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID)
		if errors.Is(err, errImportNotFound) {
			return nil
		}
		if err != nil || (imp.State != stateUploaded && imp.State != stateReading) {
			return err
		}
		pages, err := q.ImportPages(ctx, store.ImportPagesParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
		if err != nil {
			return fmt.Errorf("read the pages: %w", err)
		}
		for _, p := range pages {
			if err := w.pageFailed(ctx, q, a, p.Seq, "read_failed"); err != nil {
				return err
			}
		}
		return w.advance(ctx, tx, q, a)
	})
}

func (w *ReadWorker) readNext(ctx context.Context, job *river.Job[ReadArgs]) error {
	a := job.Args
	s, err := w.prepare(ctx, a)
	if err != nil || s == nil {
		return err
	}
	res, sendErr := w.Extractor.Extract(ctx, Page{JPEG: s.picture, Locale: pageLocale(s.locales)})
	// What the provider answered is recorded even when the job's time is up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if sendErr != nil {
		code, again := failure(sendErr)
		if again && job.Attempt < job.MaxAttempts {
			err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
				return w.finishRun(ctx, tx, a, s, res, code)
			})
			if err != nil {
				return err
			}
			return jobs.Coded(code, sendErr)
		}
		w.Logger.WarnContext(ctx, "menu page not read", "restaurant_id", a.RestaurantID, "import_id", a.ImportID,
			"page", s.seq, "error_code", code)
		return w.settle(ctx, a, s, res, code)
	}
	return w.settle(ctx, a, s, res, "")
}

func failure(err error) (code string, again bool) {
	switch {
	case errors.Is(err, ErrRefused):
		return ErrRefused.Error(), false
	case errors.Is(err, ErrNotConfigured):
		return ErrNotConfigured.Error(), false
	case errors.Is(err, ErrRateLimited):
		return ErrRateLimited.Error(), true
	}
	return ErrProviderDown.Error(), true
}

// pageLocale is the language to read a page as: the menu's first Indian one.
func pageLocale(wanted []string) string {
	for _, l := range wanted {
		if l != "en" {
			return l
		}
	}
	return "en"
}

// prepare picks the next page, counts it against the day's limit and records
// the run, all before anything is sent. It returns nil when nothing is to be
// sent.
func (w *ReadWorker) prepare(ctx context.Context, a ReadArgs) (*sending, error) {
	var s sending
	var key string
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		next, err := store.New(tx).NextPendingPage(ctx, store.NextPendingPageParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the next page: %w", err)
		}
		s.seq, s.asset, s.pageNo = next.Seq, next.AssetID, next.PageNo
		pages, err := media.Pages(ctx, tx, a.RestaurantID, []uuid.UUID{s.asset})
		for _, p := range pages[s.asset] {
			if p.No == int(s.pageNo) {
				key = p.Key
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	// The picture is loaded first: a page is counted only when it can be sent.
	if key != "" {
		if s.picture, err = w.load(ctx, key); err != nil {
			return nil, err
		}
	}
	send := false
	err = db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := lockLimit(ctx, q, a.RestaurantID); err != nil {
			return err
		}
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID)
		if errors.Is(err, errImportNotFound) {
			return nil
		}
		if err != nil || (imp.State != stateUploaded && imp.State != stateReading) {
			return err
		}
		next, err := q.NextPendingPage(ctx, store.NextPendingPageParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
		if errors.Is(err, pgx.ErrNoRows) {
			return w.advance(ctx, tx, q, a)
		}
		if err != nil {
			return fmt.Errorf("read the next page: %w", err)
		}
		if next.Seq != s.seq {
			return errors.New("the next page changed, read it again")
		}
		sent, err := sentToday(ctx, q, a.RestaurantID, clock(w.Now))
		if err != nil {
			return err
		}
		if s.picture == nil || sent >= DailyPageLimit {
			code := "daily_page_limit"
			if s.picture == nil {
				code = "page_missing"
			}
			if err := w.pageFailed(ctx, q, a, s.seq, code); err != nil {
				return err
			}
			return w.advance(ctx, tx, q, a)
		}
		if err := q.SetImportState(ctx, store.SetImportStateParams{State: stateReading, RestaurantID: a.RestaurantID, ID: a.ImportID}); err != nil {
			return fmt.Errorf("set the state: %w", err)
		}
		s.run, s.locales, s.started, send = ids.New(), imp.Locales, clock(w.Now), true
		ref, err := json.Marshal(map[string]any{"import_id": a.ImportID, "asset_id": s.asset, "page_no": s.pageNo})
		if err != nil {
			return err
		}
		if err := q.InsertRun(ctx, store.InsertRunParams{ID: s.run, RestaurantID: a.RestaurantID, Purpose: "extraction",
			Provider: w.Provider, Model: w.Model, PromptVersion: SchemaVersion, InputRef: ref,
			Pages: pgtype.Int4{Int32: 1, Valid: true}, StartedAt: timestamp(s.started)}); err != nil {
			return fmt.Errorf("record the run: %w", err)
		}
		return nil
	})
	if err != nil || !send {
		return nil, err
	}
	return &s, nil
}

// load reads a page picture; a missing one is nil.
func (w *ReadWorker) load(ctx context.Context, key string) ([]byte, error) {
	r, err := w.Storage.Open(ctx, key)
	if errors.Is(err, media.ErrNoObject) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open a page: %w", err)
	}
	defer func() { _ = r.Close() }()
	b, err := io.ReadAll(io.LimitReader(r, media.MaxUploadBytes))
	if err != nil {
		return nil, fmt.Errorf("read a page: %w", err)
	}
	return b, nil
}

func (w *ReadWorker) pageFailed(ctx context.Context, q *store.Queries, a ReadArgs, seq int32, code string) error {
	_, err := q.SetPageState(ctx, store.SetPageStateParams{State: stateFailed, Error: pgtype.Text{String: code, Valid: true},
		RestaurantID: a.RestaurantID, ImportID: a.ImportID, Seq: seq})
	if err != nil {
		return fmt.Errorf("mark the page failed: %w", err)
	}
	return nil
}

// finishRun records the end of one call to the provider.
func (w *ReadWorker) finishRun(ctx context.Context, tx pgx.Tx, a ReadArgs, s *sending, res PageResult, code string) error {
	now := clock(w.Now)
	raw := []byte(res.Raw)
	// jsonb takes no NUL character.
	if !json.Valid(raw) || strings.Contains(string(raw), `\u0000`) {
		raw = nil
	}
	if err := store.New(tx).FinishRun(ctx, store.FinishRunParams{FinishedAt: timestamp(now),
		ProviderJobID: pgtype.Text{String: clean(res.ProviderJobID), Valid: res.ProviderJobID != ""}, RawOutput: raw,
		Error: pgtype.Text{String: code, Valid: code != ""}, RestaurantID: a.RestaurantID, ID: s.run}); err != nil {
		return fmt.Errorf("finish the run: %w", err)
	}
	payload := map[string]any{"provider": w.Provider, "model": w.Model, "prompt_version": SchemaVersion,
		"pages": 1, "latency_ms": max(0, now.Sub(s.started).Milliseconds())}
	if code != "" {
		payload["error_code"] = code
	}
	_, err := audit.Default.Record(ctx, tx, audit.Event{Name: "ai_run.completed", RestaurantID: a.RestaurantID,
		TargetType: "ai_run", TargetID: s.run, Payload: payload})
	return err
}

// settle records the answer of the last attempt for a page: its rows, or why
// there are none.
func (w *ReadWorker) settle(ctx context.Context, a ReadArgs, s *sending, res PageResult, code string) error {
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID)
		if err != nil {
			return err
		}
		if err := w.finishRun(ctx, tx, a, s, res, code); err != nil {
			return err
		}
		if imp.State != stateReading {
			return nil // discarded meanwhile
		}
		if code != "" {
			if err := w.pageFailed(ctx, q, a, s.seq, code); err != nil {
				return err
			}
			return w.advance(ctx, tx, q, a)
		}
		n, err := q.SetPageState(ctx, store.SetPageStateParams{State: "done", RestaurantID: a.RestaurantID, ImportID: a.ImportID, Seq: s.seq})
		if err != nil {
			return fmt.Errorf("mark the page read: %w", err)
		}
		if n == 0 {
			return nil // another run of this job wrote the rows
		}
		if err := writeRows(ctx, tx, q, a, s, res); err != nil {
			return err
		}
		return w.advance(ctx, tx, q, a)
	})
}

// advance enqueues the next page, or finishes the import.
func (w *ReadWorker) advance(ctx context.Context, tx pgx.Tx, q *store.Queries, a ReadArgs) error {
	pages, err := q.ImportPages(ctx, store.ImportPagesParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
	if err != nil {
		return fmt.Errorf("read the pages: %w", err)
	}
	done, failed := 0, 0
	for _, p := range pages {
		switch p.State {
		case "pending":
			if _, err := w.Queue.InsertTx(ctx, tx, a, nil); err != nil {
				return fmt.Errorf("enqueue %s: %w", ReadKind, err)
			}
			return nil
		case stateFailed:
			failed++
		default:
			done++
		}
	}
	state, event := stateReady, "import.extraction_completed"
	payload := map[string]any{"pages": len(pages), "pages_failed": failed}
	if done == 0 {
		state, event = stateFailed, "import.extraction_failed"
	} else {
		rows, err := q.ImportRows(ctx, store.ImportRowsParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
		if err != nil {
			return fmt.Errorf("count the rows: %w", err)
		}
		payload["rows"] = len(rows)
	}
	if err := q.SetImportState(ctx, store.SetImportStateParams{State: state, RestaurantID: a.RestaurantID, ID: a.ImportID}); err != nil {
		return fmt.Errorf("set the state: %w", err)
	}
	_, err = audit.Default.Record(ctx, tx, audit.Event{Name: event, RestaurantID: a.RestaurantID,
		TargetType: "menu_import", TargetID: a.ImportID, Payload: payload})
	return err
}

// standardLabels maps each standard price label, in every language, to its code.
func standardLabels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	terms, err := translation.Vocabulary(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for code, english := range catalog.PriceLabelEnglish {
		out[strings.ToLower(english)] = code
	}
	for _, t := range terms {
		if t.Kind != "price_label" {
			continue
		}
		for _, l := range t.Labels {
			out[strings.ToLower(l.Text)] = t.Code
		}
	}
	return out, nil
}

// sameName makes two spellings that differ in case or spaces equal.
func sameName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

// knownDishes returns the dishes a new row may repeat: those on the menu, then
// those read earlier in this import.
func knownDishes(ctx context.Context, tx pgx.Tx, q *store.Queries, a ReadArgs) (map[string]Double, error) {
	out := map[string]Double{}
	add := func(name string, d Double) {
		if _, ok := out[sameName(name)]; !ok {
			d.Name = name
			out[sameName(name)] = d
		}
	}
	english, err := catalog.DishNames(ctx, tx, a.RestaurantID)
	if err != nil {
		return nil, err
	}
	for _, d := range english {
		add(d.Name, Double{ItemID: &d.ItemID})
	}
	translated, err := translation.DishNames(ctx, tx, a.RestaurantID)
	if err != nil {
		return nil, err
	}
	for _, d := range translated {
		add(d.Name, Double{ItemID: &d.ItemID})
	}
	read, err := q.ReadDishNames(ctx, store.ReadDishNamesParams{RestaurantID: a.RestaurantID, ImportID: a.ImportID})
	if err != nil {
		return nil, fmt.Errorf("read the earlier rows: %w", err)
	}
	for _, d := range read {
		add(d.Text, Double{RowID: &d.RowID})
	}
	return out, nil
}

// clean drops what the database does not take from a text of the provider.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}

// writeRows stores what was read on one page.
func writeRows(ctx context.Context, tx pgx.Tx, q *store.Queries, a ReadArgs, s *sending, res PageResult) error {
	standard, err := standardLabels(ctx, tx)
	if err != nil {
		return err
	}
	known, err := knownDishes(ctx, tx, q, a)
	if err != nil {
		return err
	}
	n := s.seq * 10000 // rows are in the order of the pages, however late a page is read
	insert := func(row draftRow, parent uuid.NullUUID, double *Double) (uuid.UUID, error) {
		id := ids.New()
		n++
		return id, insertRow(ctx, q, a, s, row, id, parent, n, double)
	}
	for _, category := range draftPage(res, standard) {
		var parent uuid.NullUUID
		if category.continues {
			previous, err := q.LastCategoryBefore(ctx, store.LastCategoryBeforeParams{
				RestaurantID: a.RestaurantID, ImportID: a.ImportID, PageSeq: s.seq})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("read the last section: %w", err)
			}
			parent = uuid.NullUUID{UUID: previous, Valid: err == nil}
		}
		continued := parent.Valid
		if !continued {
			id, err := insert(category.row, uuid.NullUUID{}, nil)
			if err != nil {
				return err
			}
			parent = uuid.NullUUID{UUID: id, Valid: true}
		}
		for _, item := range category.items {
			if continued {
				item.flag(flagCategoryUnsure)
			}
			var double *Double
			for _, name := range item.names() {
				if d, ok := known[sameName(name.text)]; ok {
					double = &d
					item.flag(flagPossibleDouble)
					break
				}
			}
			id, err := insert(item, parent, double)
			if err != nil {
				return err
			}
			for _, name := range item.names() {
				if _, ok := known[sameName(name.text)]; !ok {
					known[sameName(name.text)] = Double{Name: name.text, RowID: &id}
				}
			}
		}
	}
	return nil
}

func insertRow(ctx context.Context, q *store.Queries, a ReadArgs, s *sending, row draftRow, id uuid.UUID,
	parent uuid.NullUUID, order int32, double *Double) error {
	source := sourceRef{AssetID: s.asset, PageNo: int(s.pageNo), PriceBox: row.priceBox}
	if names := row.names(); len(names) > 0 {
		source.Box = names[0].box
	}
	prices := row.prices
	if prices == nil {
		prices = []Price{}
	}
	sourceJSON, err1 := json.Marshal(source)
	pricesJSON, err2 := json.Marshal(prices)
	var doubleJSON []byte
	var err3 error
	if double != nil {
		doubleJSON, err3 = json.Marshal(double)
	}
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	printed := clean(row.pricePrinted)
	flags := row.flags
	if flags == nil {
		flags = []string{}
	}
	if err := q.InsertRow(ctx, store.InsertRowParams{ID: id, RestaurantID: a.RestaurantID, ImportID: a.ImportID,
		AiRunID: uuid.NullUUID{UUID: s.run, Valid: true}, Kind: row.kind, ParentRowID: parent, SortOrder: order,
		PageSeq: pgtype.Int4{Int32: s.seq, Valid: true}, SourceRef: sourceJSON, Flags: flags,
		PriceMode: pgtype.Text{String: row.priceMode, Valid: row.priceMode != ""}, Prices: pricesJSON,
		PricePrinted:    pgtype.Text{String: printed, Valid: printed != ""},
		PriceConfidence: pgtype.Float4{Float32: float32(row.priceConfidence), Valid: printed != ""}, DoubleOf: doubleJSON}); err != nil {
		return fmt.Errorf("record a row: %w", err)
	}
	for _, t := range row.texts {
		text := clean(t.text)
		if text == "" {
			continue
		}
		var box []byte
		if t.box != nil {
			var err error
			if box, err = json.Marshal(t.box); err != nil {
				return err
			}
		}
		if err := q.InsertText(ctx, store.InsertTextParams{RestaurantID: a.RestaurantID, RowID: id, Field: t.field,
			Position: int32(t.position), Locale: t.locale, Text: text, Origin: originPrinted, //nolint:gosec // G115: at most 6 prices
			Confidence: pgtype.Float4{Float32: float32(t.confidence), Valid: true}, Box: box}); err != nil {
			return fmt.Errorf("record a text: %w", err)
		}
	}
	return nil
}
