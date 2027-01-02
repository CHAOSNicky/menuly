package menuimport

// An upload as its side sees it: start, estimate, read, try again, discard.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// DailyPageLimit is the pages of one restaurant sent to the provider in a
// calendar day in India (D-137).
const DailyPageLimit = 30

// DailyTranslationLimit is the characters of one restaurant's own uploads sent
// for translating in 24 hours (D-202). The text menuImport.error of the
// dashboards names it.
const DailyTranslationLimit = 200_000

// The sides of an upload: the Menuly team's and the restaurant's own. Each
// sees only its own.
const (
	SideTeam       = "team"
	SideRestaurant = "restaurant"
)

// Who is the person acting and the side whose uploads they see.
type Who struct {
	User uuid.UUID
	Side string
}

// purpose is the purpose of the side's files.
func (w Who) purpose() string {
	if w.Side == SideRestaurant {
		return media.PurposeMenuSourceOwn
	}
	return media.PurposeMenuSource
}

// side filters a query to the side's uploads.
func (w Who) side() pgtype.Text { return pgtype.Text{String: w.Side, Valid: true} }

// Characters per page that the estimate shows, lowest and highest.
const (
	charactersPerPageFrom = 300
	charactersPerPageTo   = 2000
)

const viewTTL = 15 * time.Minute

// The states of an import (doc 04 §5.10).
const (
	stateUploaded  = "uploaded"
	stateReading   = "reading"
	stateReady     = "ready"
	stateFailed    = "failed"
	stateApplied   = "applied"
	stateDiscarded = "discarded"
)

// errTranslateLimitCode is also the reason a translating job stops with.
const errTranslateLimitCode = "daily_translation_limit"

var ist = time.FixedZone("IST", 5*3600+30*60)

var (
	errImportNotFound = apperr.New(apperr.NotFound, "not_found", "No such menu upload.")
	errClosed         = apperr.New(apperr.Conflict, "import_closed", "This menu upload is closed.")
	errNothingToRetry = apperr.New(apperr.Conflict, "nothing_to_retry", "No page is waiting to be read again.")
	errNoStorage      = errors.New("object storage is not configured (MENULY_S3_BUCKET)")
	errTranslateLimit = apperr.New(apperr.Conflict, errTranslateLimitCode,
		"This restaurant reached its limit of 200,000 translated characters in 24 hours.")
)

func limitReached(left int) error {
	return &apperr.Error{Kind: apperr.Conflict, Code: "daily_page_limit",
		Message: "This is more than the pages left for today.", Fields: map[string]string{"pages_left": strconv.Itoa(left)}}
}

// Service is a restaurant's menu imports. Every method runs in one transaction
// scoped to the restaurant.
type Service struct {
	Pool    *pgxpool.Pool
	Storage media.Storage // nil: object storage is not configured
	// Menu adds what was checked to the menu (Apply).
	Menu  *catalog.Service
	Queue *river.Client[pgx.Tx]
	Now   func() time.Time // nil: time.Now
}

func clock(now func() time.Time) time.Time {
	if now != nil {
		return now()
	}
	return time.Now()
}

func timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func (s *Service) inRestaurant(ctx context.Context, rid, user uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		return fn(tx, store.New(tx))
	})
}

// lockLimit makes the counting of a restaurant's pages one at a time.
func lockLimit(ctx context.Context, q *store.Queries, rid uuid.UUID) error {
	if err := q.LockPageLimit(ctx, "menu_pages:"+rid.String()); err != nil {
		return fmt.Errorf("lock the page limit: %w", err)
	}
	return nil
}

// sentToday counts the pages sent since midnight in India.
func sentToday(ctx context.Context, q *store.Queries, rid uuid.UUID, now time.Time) (int, error) {
	y, m, d := now.In(ist).Date()
	n, err := q.PagesSentSince(ctx, store.PagesSentSinceParams{RestaurantID: rid, Since: timestamp(time.Date(y, m, d, 0, 0, 0, 0, ist))})
	if err != nil {
		return 0, fmt.Errorf("count the pages of today: %w", err)
	}
	return int(n), nil
}

// ownCharacters counts the characters of the restaurant's own uploads sent for
// translating in the last 24 hours. The caller holds lockLimit.
func ownCharacters(ctx context.Context, q *store.Queries, rid uuid.UUID, now time.Time) (int, error) {
	n, err := q.OwnCharactersSince(ctx, store.OwnCharactersSinceParams{RestaurantID: rid, Since: timestamp(now.Add(-24 * time.Hour))})
	if err != nil {
		return 0, fmt.Errorf("count the translated characters: %w", err)
	}
	return int(n), nil
}

// pagesLeft is what a new start may still send today: pages already waiting to
// be read are taken off.
func (s *Service) pagesLeft(ctx context.Context, q *store.Queries, rid uuid.UUID) (int, error) {
	sent, err := sentToday(ctx, q, rid, clock(s.Now))
	if err != nil {
		return 0, err
	}
	waiting, err := q.PagesWaiting(ctx, rid)
	if err != nil {
		return 0, fmt.Errorf("count the waiting pages: %w", err)
	}
	return max(0, DailyPageLimit-sent-int(waiting)), nil
}

type pageRef struct {
	asset uuid.UUID
	page  media.Page
}

// uploadPages returns the pages of the uploads, in the order given.
func uploadPages(ctx context.Context, tx pgx.Tx, rid uuid.UUID, purpose string, assets []uuid.UUID) ([]pageRef, error) {
	if len(assets) == 0 || len(assets) > DailyPageLimit {
		return nil, apperr.Invalid("validation", map[string]string{"asset_ids": "invalid"})
	}
	pages, err := media.CheckedPages(ctx, tx, rid, assets, purpose)
	if err != nil {
		return nil, err
	}
	var out []pageRef
	seen := map[uuid.UUID]bool{}
	for _, a := range assets {
		if seen[a] {
			continue
		}
		seen[a] = true
		for _, p := range pages[a] {
			out = append(out, pageRef{a, p})
		}
	}
	return out, nil
}

// menuLocales returns the languages asked for, with English, in a fixed order.
func menuLocales(asked []string) ([]string, error) {
	for _, l := range asked {
		if !slices.Contains(locales, l) {
			return nil, apperr.Invalid("validation", map[string]string{"locales": "unknown"})
		}
	}
	var out []string
	for _, l := range locales {
		if l == "en" || slices.Contains(asked, l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// Estimate is what reading the uploads would use.
type Estimate struct {
	Pages          int `json:"pages"`
	CharactersFrom int `json:"characters_from"`
	CharactersTo   int `json:"characters_to"`
	PagesLeft      int `json:"pages_left"`
}

// Estimate counts the pages of the uploads and the pages left today.
func (s *Service) Estimate(ctx context.Context, rid uuid.UUID, who Who, assets []uuid.UUID) (Estimate, error) {
	var out Estimate
	err := s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		pages, err := uploadPages(ctx, tx, rid, who.purpose(), assets)
		if err != nil {
			return err
		}
		left, err := s.pagesLeft(ctx, q, rid)
		out = Estimate{Pages: len(pages), CharactersFrom: len(pages) * charactersPerPageFrom,
			CharactersTo: len(pages) * charactersPerPageTo, PagesLeft: left}
		return err
	})
	return out, err
}

// Start records an import of the uploads and has it read.
func (s *Service) Start(ctx context.Context, rid uuid.UUID, who Who, assets []uuid.UUID, asked []string) (uuid.UUID, error) {
	wanted, err := menuLocales(asked)
	if err != nil {
		return uuid.Nil, err
	}
	id := ids.New()
	err = s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		if err := lockLimit(ctx, q, rid); err != nil {
			return err
		}
		pages, err := uploadPages(ctx, tx, rid, who.purpose(), assets)
		if err != nil {
			return err
		}
		if len(pages) == 0 || len(pages) > DailyPageLimit {
			return apperr.Invalid("validation", map[string]string{"asset_ids": "too_many_pages"})
		}
		left, err := s.pagesLeft(ctx, q, rid)
		if err != nil {
			return err
		}
		if len(pages) > left {
			return limitReached(left)
		}
		if err := q.InsertImport(ctx, store.InsertImportParams{ID: id, RestaurantID: rid, Side: who.Side, Locales: wanted,
			CreatedBy: who.User, CreatedAt: timestamp(clock(s.Now))}); err != nil {
			return fmt.Errorf("record the import: %w", err)
		}
		var files []uuid.UUID
		for i, p := range pages {
			if !slices.Contains(files, p.asset) {
				files = append(files, p.asset)
				if err := q.InsertSource(ctx, store.InsertSourceParams{RestaurantID: rid, ImportID: id, AssetID: p.asset,
					SortOrder: int32(len(files))}); err != nil { //nolint:gosec // G115: at most 30
					return fmt.Errorf("record a source: %w", err)
				}
			}
			if err := q.InsertImportPage(ctx, store.InsertImportPageParams{RestaurantID: rid, ImportID: id,
				Seq: int32(i + 1), AssetID: p.asset, PageNo: int32(p.page.No)}); err != nil { //nolint:gosec // G115: at most 30
				return fmt.Errorf("record a page: %w", err)
			}
		}
		if _, err := s.Queue.InsertTx(ctx, tx, ReadArgs{RestaurantID: rid, ImportID: id}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", ReadKind, err)
		}
		_, err = audit.Default.Record(ctx, tx, audit.Event{Name: "import.created", RestaurantID: rid,
			TargetType: "menu_import", TargetID: id,
			Payload: map[string]any{"files": len(files), "pages": len(pages), "locales": wanted, "side": who.Side}})
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Summary is one import in the list.
type Summary struct {
	ID          uuid.UUID `json:"id"`
	State       string    `json:"state"`
	Locales     []string  `json:"locales"`
	CreatedAt   time.Time `json:"created_at"`
	Pages       int       `json:"pages"`
	PagesFailed int       `json:"pages_failed"`
}

// List returns the restaurant's latest imports.
func (s *Service) List(ctx context.Context, rid uuid.UUID, who Who) ([]Summary, error) {
	out := []Summary{}
	err := s.inRestaurant(ctx, rid, who.User, func(_ pgx.Tx, q *store.Queries) error {
		rows, err := q.ListImports(ctx, store.ListImportsParams{RestaurantID: rid, Side: who.Side})
		if err != nil {
			return fmt.Errorf("list the imports: %w", err)
		}
		for _, r := range rows {
			out = append(out, Summary{ID: r.ID, State: r.State, Locales: r.Locales, CreatedAt: r.CreatedAt.Time,
				Pages: int(r.Pages), PagesFailed: int(r.PagesFailed)})
		}
		return nil
	})
	return out, err
}

// ImportPage is one page of an import and its picture.
type ImportPage struct {
	Seq     int       `json:"seq"`
	AssetID uuid.UUID `json:"asset_id"`
	PageNo  int       `json:"page_no"`
	State   string    `json:"state"`
	Error   *string   `json:"error"`
	URL     string    `json:"url"`
	Width   int       `json:"width"`
	Height  int       `json:"height"`
}

// Text is one text of a row. Doubtful: the reader is unsure of it, or it has
// no place on the page and may not be printed there.
type Text struct {
	Field      string      `json:"field"`
	Position   int         `json:"position"`
	Locale     string      `json:"locale"`
	Text       string      `json:"text"`
	Origin     string      `json:"origin"`
	Confidence *float64    `json:"confidence"`
	Box        *[4]float64 `json:"box"`
	State      string      `json:"state"`
	Doubtful   bool        `json:"doubtful"`
	madeFrom   string      // of a draft: the language it was translated from
}

// Row is a section or a dish for a person to check.
type Row struct {
	ID            uuid.UUID   `json:"id"`
	Kind          string      `json:"kind"`
	ParentRowID   *uuid.UUID  `json:"parent_row_id"`
	Page          *int        `json:"page"` // nil: added by a person
	Flags         []string    `json:"flags"`
	PriceMode     *string     `json:"price_mode"`
	Prices        []Price     `json:"prices"`
	PricePrinted  *string     `json:"price_printed"`
	PriceDoubtful bool        `json:"price_doubtful"`
	Box           *[4]float64 `json:"box"`
	PriceBox      *[4]float64 `json:"price_box"`
	DoubleOf      *Double     `json:"double_of"`
	Dietary       *Dietary    `json:"dietary,omitempty"` // nil: none typed
	ReviewState   string      `json:"review_state"`
	Version       int         `json:"version"`
	Texts         []Text      `json:"texts"`

	corrected bool
	order     int32
}

// Double names the dish a row may repeat: one on the menu or an earlier row.
type Double struct {
	Name   string     `json:"name"`
	ItemID *uuid.UUID `json:"item_id,omitempty"`
	RowID  *uuid.UUID `json:"row_id,omitempty"`
}

// sourceRef is where a row was read.
type sourceRef struct {
	AssetID  uuid.UUID   `json:"asset_id"`
	PageNo   int         `json:"page_no"`
	Box      *[4]float64 `json:"box"`
	PriceBox *[4]float64 `json:"price_box"`
}

// Detail is an import with its pages and rows.
type Detail struct {
	ID               uuid.UUID    `json:"id"`
	State            string       `json:"state"`
	Locales          []string     `json:"locales"`
	CreatedAt        time.Time    `json:"created_at"`
	Translating      bool         `json:"translating"`
	TranslationError *string      `json:"translation_error"`
	Pages            []ImportPage `json:"pages"`
	Rows             []Row        `json:"rows"`
}

func optional[T any](valid bool, v T) *T {
	if !valid {
		return nil
	}
	return &v
}

// Get returns one import with signed links to its page pictures.
func (s *Service) Get(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID) (Detail, error) {
	if s.Storage == nil {
		return Detail{}, errNoStorage
	}
	var out Detail
	err := s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		imp, err := q.GetImport(ctx, store.GetImportParams{RestaurantID: rid, ID: id, Side: who.side()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errImportNotFound
		}
		if err != nil {
			return fmt.Errorf("read the import: %w", err)
		}
		out = Detail{ID: imp.ID, State: imp.State, Locales: imp.Locales, CreatedAt: imp.CreatedAt.Time,
			Translating:      translating(imp.TranslateUntil, clock(s.Now)),
			TranslationError: optional(imp.TranslateError.Valid, imp.TranslateError.String)}
		if out.Pages, err = s.pages(ctx, tx, q, rid, id); err != nil {
			return err
		}
		out.Rows, err = readRows(ctx, q, rid, id)
		return err
	})
	return out, err
}

func (s *Service) pages(ctx context.Context, tx pgx.Tx, q *store.Queries, rid, id uuid.UUID) ([]ImportPage, error) {
	rows, err := q.ImportPages(ctx, store.ImportPagesParams{RestaurantID: rid, ImportID: id})
	if err != nil {
		return nil, fmt.Errorf("read the pages: %w", err)
	}
	var assets []uuid.UUID
	for _, r := range rows {
		assets = append(assets, r.AssetID)
	}
	pictures, err := media.Pages(ctx, tx, rid, assets)
	if err != nil {
		return nil, err
	}
	out := make([]ImportPage, 0, len(rows))
	for _, r := range rows {
		p := ImportPage{Seq: int(r.Seq), AssetID: r.AssetID, PageNo: int(r.PageNo), State: r.State, Error: optional(r.Error.Valid, r.Error.String)}
		for _, picture := range pictures[r.AssetID] {
			if picture.No == p.PageNo {
				p.Width, p.Height = picture.Width, picture.Height
				if p.URL, err = s.Storage.PresignView(ctx, picture.Key, viewTTL); err != nil {
					return nil, fmt.Errorf("sign a page link: %w", err)
				}
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func readRows(ctx context.Context, q *store.Queries, rid, id uuid.UUID) ([]Row, error) {
	rows, err := q.ImportRows(ctx, store.ImportRowsParams{RestaurantID: rid, ImportID: id})
	if err != nil {
		return nil, fmt.Errorf("read the rows: %w", err)
	}
	texts, err := q.ImportTexts(ctx, store.ImportTextsParams{RestaurantID: rid, ImportID: id})
	if err != nil {
		return nil, fmt.Errorf("read the texts: %w", err)
	}
	byRow := map[uuid.UUID][]Text{}
	for _, t := range texts {
		x := Text{Field: t.Field, Position: int(t.Position), Locale: t.Locale, Text: t.Text, Origin: t.Origin, madeFrom: t.MadeFrom.String,
			Confidence: optional(t.Confidence.Valid, float64(t.Confidence.Float32)), State: t.State}
		if err := unmarshalIf(t.Box, &x.Box); err != nil {
			return nil, err
		}
		x.Doubtful = t.Origin == originPrinted && (x.Box == nil || x.Confidence == nil || *x.Confidence < doubtful)
		byRow[t.RowID] = append(byRow[t.RowID], x)
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		row := Row{ID: r.ID, Kind: r.Kind, ParentRowID: optional(r.ParentRowID.Valid, r.ParentRowID.UUID),
			Page: optional(r.PageSeq.Valid, int(r.PageSeq.Int32)), Flags: r.Flags,
			PriceMode: optional(r.PriceMode.Valid, r.PriceMode.String), PricePrinted: optional(r.PricePrinted.Valid, r.PricePrinted.String),
			ReviewState: r.ReviewState, Version: int(r.Version), Texts: byRow[r.ID], corrected: r.Corrected, order: r.SortOrder}
		var source sourceRef
		if err := errors.Join(unmarshalIf(r.Prices, &row.Prices), unmarshalIf(r.SourceRef, &source), unmarshalIf(r.DoubleOf, &row.DoubleOf), unmarshalIf(r.Dietary, &row.Dietary)); err != nil {
			return nil, err
		}
		row.Box, row.PriceBox = source.Box, source.PriceBox
		row.PriceDoubtful = r.PricePrinted.Valid && (source.PriceBox == nil || float64(r.PriceConfidence.Float32) < doubtful)
		if row.Texts == nil {
			row.Texts = []Text{}
		}
		out = append(out, row)
	}
	return out, nil
}

func unmarshalIf(b []byte, v any) error {
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("read a stored value: %w", err)
	}
	return nil
}

// State is an import after a change.
type State struct {
	ID    uuid.UUID `json:"id"`
	State string    `json:"state"`
}

// forUpdate locks the import of the side; the jobs name none.
func forUpdate(ctx context.Context, q *store.Queries, rid, id uuid.UUID, side pgtype.Text) (store.ImportForUpdateRow, error) {
	imp, err := q.ImportForUpdate(ctx, store.ImportForUpdateParams{RestaurantID: rid, ID: id, Side: side})
	if errors.Is(err, pgx.ErrNoRows) {
		return imp, errImportNotFound
	}
	if err != nil {
		return imp, fmt.Errorf("read the import: %w", err)
	}
	return imp, nil
}

// Retry has the failed pages read again, within today's limit.
func (s *Service) Retry(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID) (State, error) {
	err := s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		if err := lockLimit(ctx, q, rid); err != nil {
			return err
		}
		imp, err := forUpdate(ctx, q, rid, id, who.side())
		if err != nil {
			return err
		}
		switch imp.State {
		case stateApplied, stateDiscarded:
			return errClosed
		case stateUploaded, stateReading:
			return errNothingToRetry
		}
		left, err := s.pagesLeft(ctx, q, rid)
		if err != nil {
			return err
		}
		n, err := q.RetryFailedPages(ctx, store.RetryFailedPagesParams{RestaurantID: rid, ImportID: id})
		if err != nil {
			return fmt.Errorf("mark the pages: %w", err)
		}
		if n == 0 {
			return errNothingToRetry
		}
		if n > int64(left) {
			return limitReached(left) // the transaction rolls the marks back
		}
		if err := q.SetImportState(ctx, store.SetImportStateParams{State: stateReading, RestaurantID: rid, ID: id}); err != nil {
			return fmt.Errorf("set the state: %w", err)
		}
		if _, err := s.Queue.InsertTx(ctx, tx, ReadArgs{RestaurantID: rid, ImportID: id}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", ReadKind, err)
		}
		return nil
	})
	return State{ID: id, State: stateReading}, err
}

// Discard closes an import: nothing of it is read or added after this.
func (s *Service) Discard(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID) (State, error) {
	err := s.inRestaurant(ctx, rid, who.User, func(_ pgx.Tx, q *store.Queries) error {
		imp, err := forUpdate(ctx, q, rid, id, who.side())
		if err != nil {
			return err
		}
		if imp.State == stateApplied {
			return errClosed
		}
		if err := q.SetImportState(ctx, store.SetImportStateParams{State: stateDiscarded, RestaurantID: rid, ID: id}); err != nil {
			return fmt.Errorf("set the state: %w", err)
		}
		return nil
	})
	return State{ID: id, State: stateDiscarded}, err
}
