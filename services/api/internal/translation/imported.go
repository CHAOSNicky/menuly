package translation

// The translations that come with a menu read from an upload (D-137).

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// Imported is a translation that came with the upload of a subject just added.
type Imported struct {
	Locale  string
	Subject Subject
	Text    Text
	// FromAI: the reader read or made some of the text.
	FromAI bool
}

// ImportResult says what AddImported did.
type ImportResult int

// The results of AddImported.
const (
	ImportAdded ImportResult = iota
	// ImportKept: the subject already has a translation, which stays.
	ImportKept
	// ImportIncomplete: the translation would be live at once, and does not
	// translate everything its English has.
	ImportIncomplete
)

// AddEnabled adds languages to the ones the menu of rid shows and removes none.
// It returns the recorded event, the zero ID when nothing changed.
func AddEnabled(ctx context.Context, tx pgx.Tx, rid uuid.UUID, add []string) (uuid.UUID, error) {
	current, err := store.New(tx).EnabledLocalesForUpdate(ctx, rid)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock the restaurant: %w", err)
	}
	return SetEnabled(ctx, tx, rid, current, inOrder(append(add, current...)))
}

// AddImported keeps a translation of a subject that was just added, in the
// caller's transaction, after the caller passed the gate with pass. It is a
// draft for the English the subject has now. The restaurant's own is live at
// once (D-120); the team's is after onboarding, and told to the Owner. It never
// overwrites a translation.
func AddImported(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, in Imported,
	now time.Time) (ImportResult, error) {
	live := liveAtOnce(pass, a)
	english, hash, revision, err := sourceFor(ctx, tx, rid, in.Subject, true, !live)
	if err != nil {
		return 0, err
	}
	key := in.Subject.ID.String()
	if in.Subject.Type == SubjectLabel {
		key = in.Subject.Label
	}
	has, err := store.New(tx).HasTranslation(ctx, store.HasTranslationParams{RestaurantID: rid, SubjectType: in.Subject.Type,
		SubjectKey: text(key), Locale: in.Locale})
	if err != nil {
		return 0, fmt.Errorf("look for a translation: %w", err)
	}
	if has {
		return ImportKept, nil
	}
	// The paper can describe a dish in a language without doing so in English.
	if english.Description == "" {
		in.Text.Description = ""
	}
	t, err := Validate(in.Locale, in.Subject.Type, english, in.Text)
	if err != nil {
		return 0, err
	}
	if live && Complete(english, t) != nil {
		return ImportIncomplete, nil
	}
	p := newRow(rid, a.UserID, in.Locale, in.Subject, source{text: english, hash: hash, revision: revision}, t, StateDraft,
		[]uuid.UUID{a.UserID}, now)
	if in.FromAI {
		p.Origin = originDraft
	}
	row, err := insert(ctx, tx, p)
	if err != nil {
		return 0, err
	}
	if live {
		if err := publish(ctx, tx, row, a, pass, now); err != nil {
			return 0, err
		}
	}
	return ImportAdded, nil
}
