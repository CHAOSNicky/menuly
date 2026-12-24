package menuimport

// Every call to the provider is recorded in ai_runs, without the menu's text
// in what the logs and events see.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
)

const (
	purposeExtraction  = "extraction"
	purposeTranslation = "translation"
)

// aiRun is one call to the provider.
type aiRun struct {
	id              uuid.UUID
	restaurant      uuid.UUID
	purpose         string
	provider, model string
	prompt          string // the version of the schema or instructions
	started         time.Time
}

// start records the call before it is made.
func (r aiRun) start(ctx context.Context, q *store.Queries, input map[string]any) error {
	ref, err := json.Marshal(input)
	if err != nil {
		return err
	}
	var pages pgtype.Int4
	if r.purpose == purposeExtraction {
		pages = pgtype.Int4{Int32: 1, Valid: true}
	}
	if err := q.InsertRun(ctx, store.InsertRunParams{ID: r.id, RestaurantID: r.restaurant, Purpose: r.purpose,
		Provider: r.provider, Model: r.model, PromptVersion: r.prompt, InputRef: ref, Pages: pages,
		StartedAt: timestamp(r.started)}); err != nil {
		return fmt.Errorf("record the run: %w", err)
	}
	return nil
}

// finish records the end of the call; code is empty when it succeeded.
func (r aiRun) finish(ctx context.Context, tx pgx.Tx, now time.Time, jobID string, raw []byte, code string) error {
	// jsonb takes no NUL character.
	if !json.Valid(raw) || strings.Contains(string(raw), `\u0000`) {
		raw = nil
	}
	jobID = clean(jobID)
	if err := store.New(tx).FinishRun(ctx, store.FinishRunParams{FinishedAt: timestamp(now),
		ProviderJobID: pgtype.Text{String: jobID, Valid: jobID != ""}, RawOutput: raw,
		Error: pgtype.Text{String: code, Valid: code != ""}, RestaurantID: r.restaurant, ID: r.id}); err != nil {
		return fmt.Errorf("finish the run: %w", err)
	}
	payload := map[string]any{"provider": r.provider, "model": r.model, "prompt_version": r.prompt,
		"latency_ms": max(0, now.Sub(r.started).Milliseconds())}
	if r.purpose == purposeExtraction {
		payload["pages"] = 1
	}
	if code != "" {
		payload["error_code"] = code
	}
	_, err := audit.Default.Record(ctx, tx, audit.Event{Name: "ai_run.completed", RestaurantID: r.restaurant,
		TargetType: "ai_run", TargetID: r.id, Payload: payload})
	return err
}

// clean drops what the database or the menu does not take from a text of the
// provider: control characters and invisible marks, except the two joiners
// that shape Indic scripts.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		if unicode.Is(unicode.Cf, r) && r != '\u200C' && r != '\u200D' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}
