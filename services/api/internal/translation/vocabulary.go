package translation

// The fixed public words of the platform in Kannada, Hindi and Tamil (D-114):
// dietary classes and attributes, allergens and the standard price labels. A
// label is public only after a Platform Owner approves it; an unapproved one is
// shown in English.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

const (
	maxVocabularyLabel = 60
	maxVocabularyBatch = 100
)

var errLabelChanged = apperr.New(apperr.Conflict, "content_changed", "A label changed since you read it.")

// Term is a fixed public word: its English label and its label per locale.
type Term struct {
	Kind    string           `json:"kind"`
	Code    string           `json:"code"`
	English string           `json:"english"`
	Labels  map[string]Label `json:"labels"`
}

// Label is a term in one language. Approved is false until a Platform Owner
// approves it.
type Label struct {
	Text     string `json:"text"`
	Approved bool   `json:"approved"`
}

// VocabLabel is one label to approve: Seen is the stored label the approver
// read, Label the one to store.
type VocabLabel struct {
	Kind  string `json:"kind"`
	Code  string `json:"code"`
	Seen  string `json:"seen"`
	Label string `json:"label"`
}

// Vocabulary returns every term in use, grouped by kind.
func Vocabulary(ctx context.Context, tx pgx.Tx) ([]Term, error) {
	rows, err := store.New(tx).VocabularyRows(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the vocabulary: %w", err)
	}
	var out []Term
	for _, r := range rows {
		if n := len(out); n == 0 || out[n-1].Kind != r.Kind || out[n-1].Code != r.Code {
			out = append(out, Term{Kind: r.Kind, Code: r.Code, Labels: map[string]Label{}})
		}
		t := &out[len(out)-1]
		if r.Locale == "en" {
			t.English = r.Label
			continue
		}
		t.Labels[r.Locale] = Label{Text: r.Label, Approved: r.Approved}
	}
	return out, nil
}

// ApproveVocabulary stores and approves labels of locale, all or none. The
// caller's transaction is db.InVocabularyTx.
func ApproveVocabulary(ctx context.Context, tx pgx.Tx, by uuid.UUID, locale string, labels []VocabLabel, now time.Time) error {
	if !slices.Contains(Locales, locale) {
		return apperr.New(apperr.NotFound, "not_found", "Unknown language.")
	}
	if len(labels) == 0 {
		return apperr.Invalid("validation", map[string]string{"labels": "labels_required"})
	}
	if len(labels) > maxVocabularyBatch {
		return apperr.Invalid("validation", map[string]string{"labels": "too_many_labels"})
	}
	q := store.New(tx)
	rows, err := q.LockVocabularyLabels(ctx, locale)
	if err != nil {
		return fmt.Errorf("lock the labels: %w", err)
	}
	type key struct{ kind, code string }
	stored := make(map[key]string, len(rows))
	for _, r := range rows {
		stored[key{r.Kind, r.Code}] = r.Label
	}

	fields := map[string]string{}
	seen := make(map[key]bool, len(labels))
	stale := false
	texts := make([]string, len(labels))
	for i, l := range labels {
		k := key{l.Kind, l.Code}
		field := fmt.Sprintf("labels[%d]", i)
		current, known := stored[k]
		switch {
		case !known:
			fields[field] = "unknown_term"
			continue
		case seen[k]:
			fields[field] = "duplicate"
			continue
		}
		seen[k] = true
		texts[i] = strings.TrimSpace(l.Label)
		if texts[i] == "" {
			fields[field+".label"] = "label_required"
		} else if code := textError(locale, texts[i], maxVocabularyLabel); code != "" {
			fields[field+".label"] = code
		}
		stale = stale || l.Seen != current
	}
	if err := invalid(fields); err != nil {
		return err
	}
	if stale {
		return errLabelChanged
	}
	for i, l := range labels {
		n, err := q.ApproveVocabularyLabel(ctx, store.ApproveVocabularyLabelParams{Kind: l.Kind, Code: l.Code, Locale: locale, Label: texts[i],
			ReviewedBy: uuid.NullUUID{UUID: by, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return fmt.Errorf("approve a label: %w", err)
		}
		if n != 1 {
			return errLabelChanged
		}
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "vocabulary.label_approved", TargetType: "user", TargetID: by,
			Payload: map[string]any{"kind": l.Kind, "code": l.Code, "locale": locale, "text_changed": texts[i] != l.Seen}}); err != nil {
			return err
		}
	}
	return nil
}
