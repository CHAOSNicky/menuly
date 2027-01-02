package menuimport

// The job that translates an import, one group of texts per run (doc 03 §9).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// TranslateKind is the job that translates the accepted rows of an import.
const TranslateKind = "menuimport.translate"

// translateVersion names how texts are sent, in the record of each run.
const translateVersion = "translate.v1"

// TranslateArgs names the import to translate.
type TranslateArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	ImportID     uuid.UUID `json:"import_id"`
	// Refused are the texts the provider did not take since translating was
	// started: they are left out, so they hold up no other.
	Refused []RefusedText `json:"refused,omitempty"`
}

// RefusedText names a text that was not translated into Locale.
type RefusedText struct {
	Row      uuid.UUID `json:"row"`
	Field    string    `json:"field"`
	Position int       `json:"position"`
	Locale   string    `json:"locale"`
}

// textsRefused is the reason when only single texts were not translated.
const textsRefused = "texts_refused"

// Kind is the River job kind.
func (TranslateArgs) Kind() string { return TranslateKind }

// InsertOpts limits the attempts.
func (TranslateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: MaxAttempts}
}

// TranslateWorker sends one group of texts to the provider and writes the
// drafts. It runs as app_platform, so every query names the restaurant.
type TranslateWorker struct {
	river.WorkerDefaults[TranslateArgs]
	Pool       *pgxpool.Pool
	Translator Translator
	Queue      *river.Client[pgx.Tx]
	Provider   string // recorded with every run
	Model      string
	Logger     *slog.Logger
	Now        func() time.Time // nil: time.Now
}

// Timeout covers one group of texts.
func (w *TranslateWorker) Timeout(*river.Job[TranslateArgs]) time.Duration { return 2 * time.Minute }

// Work translates the next group and enqueues the one after. A repeated job
// writes nothing twice.
func (w *TranslateWorker) Work(ctx context.Context, job *river.Job[TranslateArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.ImportID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or import_id is missing")))
	}
	err := w.translateNext(ctx, job)
	if err != nil && job.Attempt >= job.MaxAttempts {
		// No job would finish this: stop it, so it can be started again.
		if stopErr := w.stop(ctx, a, "translate_failed"); stopErr != nil {
			return errors.Join(err, stopErr)
		}
	}
	return err
}

// locked runs fn with the import's row locked, unless it is closed or no
// translating was asked for.
func (w *TranslateWorker) locked(ctx context.Context, a TranslateArgs,
	fn func(pgx.Tx, *store.Queries, store.ImportForUpdateRow) error) error {
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Taken before the import's row: a round counts the characters sent.
		if err := lockLimit(ctx, q, a.RestaurantID); err != nil {
			return err
		}
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID, pgtype.Text{})
		if errors.Is(err, errImportNotFound) {
			return nil
		}
		if err != nil || !imp.TranslateUntil.Valid || imp.State == stateApplied || imp.State == stateDiscarded {
			return err
		}
		return fn(tx, q, imp)
	})
}

func (w *TranslateWorker) mark(ctx context.Context, q *store.Queries, a TranslateArgs, until pgtype.Timestamptz, code string) error {
	if err := q.SetTranslating(ctx, store.SetTranslatingParams{TranslateUntil: until,
		TranslateError: pgtype.Text{String: code, Valid: code != ""}, RestaurantID: a.RestaurantID, ID: a.ImportID}); err != nil {
		return fmt.Errorf("mark the translating: %w", err)
	}
	return nil
}

// stop ends the translating with the reason it failed.
func (w *TranslateWorker) stop(ctx context.Context, a TranslateArgs, code string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return w.locked(ctx, a, func(_ pgx.Tx, q *store.Queries, _ store.ImportForUpdateRow) error {
		return w.mark(ctx, q, a, pgtype.Timestamptz{}, code)
	})
}

// open leaves out what the provider refused before.
func (a TranslateArgs) open(all []*need) []*need {
	return slices.DeleteFunc(all, func(n *need) bool {
		return slices.ContainsFunc(n.places, func(p place) bool {
			return slices.Contains(a.Refused, RefusedText{p.row, p.field, p.position, n.to})
		})
	})
}

// taken is what the provider did with one text; neither: it was not asked.
type taken struct {
	text    string
	refused bool
}

// send translates a group. When the provider refuses it, the texts are sent
// one by one. A short failure then ends the round with what is known so far,
// and the next job sends the rest.
func (w *TranslateWorker) send(ctx context.Context, batch []*need) ([]taken, error) {
	call := func(batch []*need) ([]taken, error) {
		texts := make([]string, len(batch))
		for i, n := range batch {
			texts[i] = n.text
		}
		translated, err := w.Translator.Translate(ctx, batch[0].from, batch[0].to, texts)
		if err != nil {
			return nil, err
		}
		if len(translated) != len(batch) {
			return nil, ErrRefused
		}
		out := make([]taken, len(batch))
		for i, text := range translated {
			if out[i].text = clean(text); out[i].text == "" {
				return nil, ErrRefused
			}
		}
		return out, nil
	}
	out, err := call(batch)
	if !errors.Is(err, ErrRefused) {
		return out, err
	}
	out = make([]taken, len(batch))
	some := false
	for i := range batch {
		one, err := call(batch[i : i+1])
		switch {
		case err == nil:
			out[i], some = one[0], true
		case errors.Is(err, ErrRefused):
			out[i].refused = true
		case i == 0 || errors.Is(err, ErrNotConfigured):
			return nil, err
		default:
			return out, nil
		}
	}
	if !some && len(batch) > 2 {
		return nil, ErrRefused // it is not about single texts
	}
	return out, nil
}

func (w *TranslateWorker) translateNext(ctx context.Context, job *river.Job[TranslateArgs]) error {
	a := job.Args
	var batch []*need
	run := aiRun{id: ids.New(), restaurant: a.RestaurantID, purpose: purposeTranslation,
		provider: w.Provider, model: w.Model, prompt: translateVersion}
	err := w.locked(ctx, a, func(_ pgx.Tx, q *store.Queries, imp store.ImportForUpdateRow) error {
		rows, err := readRows(ctx, q, a.RestaurantID, a.ImportID)
		if err != nil {
			return err
		}
		all, _ := needs(rows, imp.Locales)
		if batch = group(a.open(all)); len(batch) == 0 {
			code := ""
			if len(a.Refused) > 0 {
				code = textsRefused
			}
			return w.mark(ctx, q, a, pgtype.Timestamptz{}, code)
		}
		run.started = clock(w.Now)
		if err := w.mark(ctx, q, a, timestamp(run.started.Add(translateStale)), ""); err != nil {
			return err
		}
		characters := 0
		for _, n := range batch {
			characters += utf8.RuneCountInString(n.text)
		}
		if imp.Side == SideRestaurant {
			used, err := ownCharacters(ctx, q, a.RestaurantID, run.started)
			if err != nil {
				return err
			}
			if used+characters > DailyTranslationLimit {
				batch = nil
				return w.mark(ctx, q, a, pgtype.Timestamptz{}, errTranslateLimitCode)
			}
		}
		return run.start(ctx, q, map[string]any{"import_id": a.ImportID, "from": batch[0].from, "to": batch[0].to,
			"texts": len(batch), "characters": characters})
	})
	if err != nil || len(batch) == 0 {
		return err
	}
	answers, sendErr := w.send(ctx, batch)
	// What the provider answered is recorded even when the job's time is up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	code, again := "", false
	if sendErr != nil {
		code, again = failure(sendErr)
	}
	if code != "" {
		w.Logger.WarnContext(ctx, "menu texts not translated", "restaurant_id", a.RestaurantID, "import_id", a.ImportID,
			"error_code", code)
		err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
			return run.finish(ctx, tx, clock(w.Now), "", nil, code)
		})
		if err != nil {
			return err
		}
		if again && job.Attempt < job.MaxAttempts {
			return jobs.Coded(code, sendErr)
		}
		return w.stop(ctx, a, code)
	}
	return w.write(ctx, a, run, batch, answers)
}

// write stores the drafts where they are still wanted: a person may have
// changed a row meanwhile.
func (w *TranslateWorker) write(ctx context.Context, a TranslateArgs, run aiRun, batch []*need, answers []taken) error {
	texts := make([]string, len(answers))
	for i, a := range answers {
		texts[i] = a.text
	}
	raw, err := json.Marshal(map[string]any{"translated_texts": texts})
	if err != nil {
		return err
	}
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID, pgtype.Text{})
		if err != nil {
			return err
		}
		if err := run.finish(ctx, tx, clock(w.Now), "", raw, ""); err != nil {
			return err
		}
		if !imp.TranslateUntil.Valid || imp.State == stateApplied || imp.State == stateDiscarded {
			return nil
		}
		rows, err := readRows(ctx, q, a.RestaurantID, a.ImportID)
		if err != nil {
			return err
		}
		wanted, _ := needs(rows, imp.Locales)
		drafts := map[[3]string]string{}
		for i, n := range batch {
			if answers[i].text != "" {
				drafts[[3]string{n.from, n.to, n.text}] = answers[i].text
			}
			if !answers[i].refused {
				continue
			}
			for _, p := range n.places {
				a.Refused = append(a.Refused, RefusedText{p.row, p.field, p.position, n.to})
			}
		}
		reopened := map[uuid.UUID]bool{}
		for _, n := range wanted {
			draft, ok := drafts[[3]string{n.from, n.to, n.text}]
			if !ok {
				continue
			}
			for _, p := range n.places {
				if err := q.InsertText(ctx, store.InsertTextParams{RestaurantID: a.RestaurantID, RowID: p.row, Field: p.field,
					Position: int32(p.position), Locale: n.to, Text: draft, Origin: originDraft, //nolint:gosec // G115: at most 6 prices
					MadeFrom: pgtype.Text{String: n.from, Valid: true}}); err != nil {
					return fmt.Errorf("record a draft: %w", err)
				}
				if reopened[p.row] {
					continue
				}
				reopened[p.row] = true
				if err := q.ReopenRow(ctx, store.ReopenRowParams{RestaurantID: a.RestaurantID, ID: p.row}); err != nil {
					return fmt.Errorf("reopen a row: %w", err)
				}
			}
		}
		if _, err := w.Queue.InsertTx(ctx, tx, a, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", TranslateKind, err)
		}
		return nil
	})
}
