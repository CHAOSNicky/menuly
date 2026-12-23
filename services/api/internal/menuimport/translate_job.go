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
}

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
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID)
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
		if batch = group(all); len(batch) == 0 {
			return w.mark(ctx, q, a, pgtype.Timestamptz{}, "")
		}
		run.started = clock(w.Now)
		if err := w.mark(ctx, q, a, timestamp(run.started.Add(translateStale)), ""); err != nil {
			return err
		}
		characters := 0
		for _, n := range batch {
			characters += utf8.RuneCountInString(n.text)
		}
		return run.start(ctx, q, map[string]any{"import_id": a.ImportID, "from": batch[0].from, "to": batch[0].to,
			"texts": len(batch), "characters": characters})
	})
	if err != nil || len(batch) == 0 {
		return err
	}
	texts := make([]string, len(batch))
	for i, n := range batch {
		texts[i] = n.text
	}
	translated, sendErr := w.Translator.Translate(ctx, batch[0].from, batch[0].to, texts)
	// What the provider answered is recorded even when the job's time is up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	code, again := "", false
	switch {
	case sendErr != nil:
		code, again = failure(sendErr)
	case len(translated) != len(batch) || slices.ContainsFunc(translated, func(s string) bool { return clean(s) == "" }):
		code = ErrRefused.Error()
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
	return w.write(ctx, a, run, batch, translated)
}

// write stores the drafts where they are still wanted: a person may have
// changed a row meanwhile.
func (w *TranslateWorker) write(ctx context.Context, a TranslateArgs, run aiRun, batch []*need, translated []string) error {
	raw, err := json.Marshal(map[string]any{"translated_texts": translated})
	if err != nil {
		return err
	}
	return db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		imp, err := forUpdate(ctx, q, a.RestaurantID, a.ImportID)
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
			drafts[[3]string{n.from, n.to, n.text}] = clean(translated[i])
		}
		reopened := map[uuid.UUID]bool{}
		for _, n := range wanted {
			draft, ok := drafts[[3]string{n.from, n.to, n.text}]
			if !ok {
				continue
			}
			for _, p := range n.places {
				if err := q.InsertText(ctx, store.InsertTextParams{RestaurantID: a.RestaurantID, RowID: p.row, Field: p.field,
					Position: int32(p.position), Locale: n.to, Text: draft, Origin: originDraft}); err != nil { //nolint:gosec // G115: at most 6 prices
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
