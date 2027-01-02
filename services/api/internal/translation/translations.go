package translation

// Drafting, Menuly's check and "Still correct" (D-17, D-64, D-111, D-120,
// D-144, D-161). Until the onboarding approval the team translates its own
// English draft into the languages picked for the menu, and the restaurant
// approves English and translations together. Afterwards each of the team's
// writes needs the restaurant's recorded request and is live at once.
//
// Every write locks in one order: the restaurant row (teamchange.Gate), the
// menu row, categories, items and translations, each by ascending ID. A refusal
// returns an error, and the caller's transaction writes nothing.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// MaxBatch is the most translations one check or decision names.
const MaxBatch = 300

// Who wrote a translation: a person, or the AI menu reader (D-137).
const (
	originHuman = "human"
	originDraft = "ai_draft"
)

// The capacity of a translation the restaurant makes live itself, and the
// capacity and channel of a team member's made on a request of the restaurant
// (doc 05 §3.5); content has the same values for revisions.
const (
	capacityRestaurant    = "restaurant_approver"
	capacityOnRequest     = "menuly_on_request"
	channelSaveAndApprove = "in_app_save_and_approve"
)

var (
	errNotFound           = apperr.New(apperr.NotFound, "not_found", "Not found.")
	errEnglishNotApproved = apperr.New(apperr.Conflict, "english_not_approved", "The English of this item is not approved yet.")
	errSourceChanged      = apperr.New(apperr.Conflict, "source_changed", "The English changed since you saw it; reload and look at it again.")
	errContentChanged     = apperr.New(apperr.Conflict, "content_changed", "The translation changed since you saw it; reload and look at it again.")
	errTranslationLocked  = apperr.New(apperr.Conflict, "translation_locked", "This translation is waiting for approval and cannot be changed now.")
	errTranslationState   = apperr.New(apperr.Conflict, "translation_state", "The translation is not in a state that allows this.")
	errTranslationOpen    = apperr.New(apperr.Conflict, "translation_open", "A newer translation is in progress; finish or discard it first.")
	errLanguageNotPicked  = apperr.New(apperr.Conflict, "language_not_picked", "The menu does not show this language. Pick it first.")
)

// StaleSave is a save over a version of the open translation that is no longer
// current. It is an ErrVersionConflict.
type StaleSave struct {
	ID               uuid.UUID
	Expected, Actual int32
}

func (e *StaleSave) Error() string { return ErrVersionConflict.Error() }

// Unwrap makes a StaleSave an ErrVersionConflict.
func (e *StaleSave) Unwrap() error { return ErrVersionConflict }

// Hash is a SHA-256, written as 64 hexadecimal digits.
type Hash [32]byte

// MarshalText writes the digits.
func (h Hash) MarshalText() ([]byte, error) { return hex.AppendEncode(nil, h[:]), nil }

// UnmarshalText reads exactly 64 digits.
func (h *Hash) UnmarshalText(b []byte) error {
	if len(b) != hex.EncodedLen(len(h)) {
		return errors.New("translation: a hash has 64 hexadecimal digits")
	}
	_, err := hex.Decode(h[:], b)
	return err
}

// Subject is what a translation translates: an item or a category by its ID, a
// custom price label by its text, the restaurant itself by the restaurant's ID.
type Subject struct {
	Type  string
	ID    uuid.UUID
	Label string
}

// Translation is one translation as its readers see it. State is "outdated" for
// an approved translation whose English changed; SourceChanged says that the
// English is no longer the one it was written for.
type Translation struct {
	ID      uuid.UUID `json:"id"`
	State   string    `json:"state"`
	Version int32     `json:"version"`
	Text
	ContentSHA256  Hash        `json:"content_sha256"`
	SourceChanged  bool        `json:"source_changed"`
	Comment        *string     `json:"comment"`
	OnlyEditorIsMe bool        `json:"only_editor_is_me"`
	Editors        []uuid.UUID `json:"-"`
}

// SaveInput is one draft: the text, the subject, the hash of the English it was
// written for and the open row it was written over (nil: there was none).
type SaveInput struct {
	Locale       string
	Subject      Subject
	SourceSHA256 [32]byte
	OpenID       *uuid.UUID
	Version      int32
	Text         Text
}

// Seen names a translation and the hash of the version the person saw (D-11).
// SourceSHA256 is the English they saw beside it; only Confirm reads it.
type Seen struct {
	ID           uuid.UUID
	SHA256       [32]byte
	SourceSHA256 [32]byte
}

// source is the current English of a subject.
type source struct {
	text     Text
	hash     [32]byte
	revision *uuid.UUID // the version of an item's English
	known    bool       // false: an item without English to translate
}

func itemText(name string, description pgtype.Text, ingredients []string, portion pgtype.Text) Text {
	return Text{Name: name, Description: description.String, Ingredients: list(ingredients), Portion: portion.String}
}

func nameSource(name string) source {
	text := Text{Name: name, Ingredients: []string{}}
	return source{text: text, hash: SourceHash(text), known: true}
}

// readSources returns the current English of the named subjects. An archived or
// foreign item or category is absent. With inUse, so is a label that no
// unarchived item has; otherwise a label is its own English. With drafts, a
// dish's open version counts (preparing).
func readSources(ctx context.Context, q *store.Queries, rid uuid.UUID, wanted subjects, inUse, drafts bool) (map[subjectKey]source, error) {
	items, categories, labels := wanted.items, wanted.categories, wanted.labels
	out := map[subjectKey]source{}
	if wanted.restaurant {
		s, ok, err := restaurantSource(ctx, q, rid, drafts)
		if err != nil {
			return nil, err
		}
		if ok {
			out[subjectKey{SubjectRestaurant, rid.String()}] = s
		}
	}
	if len(items) > 0 {
		rows, err := q.ItemsByID(ctx, store.ItemsByIDParams{RestaurantID: rid, Ids: items, Drafts: drafts})
		if err != nil {
			return nil, fmt.Errorf("load the items' English: %w", err)
		}
		for _, r := range rows {
			var s source
			if r.RevisionID.Valid {
				text := itemText(r.NameEn.String, r.DescriptionEn, r.IngredientsEn, r.PortionEn)
				s = source{text: text, hash: SourceHash(text), revision: &r.RevisionID.UUID, known: true}
			}
			out[subjectKey{SubjectItem, r.ID.String()}] = s
		}
	}
	if len(categories) > 0 {
		rows, err := q.CategoriesByID(ctx, store.CategoriesByIDParams{RestaurantID: rid, Ids: categories})
		if err != nil {
			return nil, fmt.Errorf("load the categories' English: %w", err)
		}
		for _, r := range rows {
			out[subjectKey{SubjectCategory, r.ID.String()}] = nameSource(r.NameEn)
		}
	}
	if len(labels) > 0 && inUse {
		used, err := q.LabelsInUse(ctx, store.LabelsInUseParams{RestaurantID: rid, Labels: labels})
		if err != nil {
			return nil, fmt.Errorf("load the price labels: %w", err)
		}
		labels = used
	}
	for _, l := range labels {
		out[subjectKey{SubjectLabel, l}] = nameSource(l)
	}
	return out, nil
}

// subjects names the subjects whose English is read.
type subjects struct {
	items, categories []uuid.UUID
	labels            []string
	restaurant        bool
}

// addRow adds the subject of a stored translation.
func (s *subjects) addRow(r store.Translation) {
	switch r.SubjectType {
	case SubjectItem:
		s.items = append(s.items, r.ItemID.UUID)
	case SubjectCategory:
		s.categories = append(s.categories, r.CategoryID.UUID)
	case SubjectRestaurant:
		s.restaurant = true
	default:
		s.labels = append(s.labels, r.LabelText.String)
	}
}

// RestaurantText is the English of the restaurant as it is translated.
func RestaurantText(name, description, slogan string) Text {
	return Text{Name: name, Description: description, Portion: slogan, Ingredients: []string{}}
}

// restaurantSource is the English of the restaurant; false: it has no branding.
func restaurantSource(ctx context.Context, q *store.Queries, rid uuid.UUID, drafts bool) (source, bool, error) {
	rows, err := q.RestaurantSource(ctx, store.RestaurantSourceParams{RestaurantID: rid, Drafts: drafts})
	if err != nil {
		return source{}, false, fmt.Errorf("load the restaurant's English: %w", err)
	}
	if len(rows) == 0 {
		return source{}, false, nil
	}
	text := RestaurantText(rows[0].DisplayName, rows[0].DescriptionEn.String, rows[0].SloganEn.String)
	return source{text: text, hash: SourceHash(text), known: true}, true, nil
}

// Source returns the current English of s, its hash and, for an item, the ID of
// the version it is from (preparing). An archived or foreign subject is not
// found, and an item without such a version is refused. With lock, the item or category row
// is held until tx ends. A label is its own English; whether an item still has
// it is LabelInUse.
func Source(ctx context.Context, tx pgx.Tx, rid uuid.UUID, s Subject, lock bool) (Text, [32]byte, *uuid.UUID, error) {
	drafts, err := preparing(ctx, tx, rid, true)
	if err != nil {
		return Text{}, [32]byte{}, nil, err
	}
	return sourceFor(ctx, tx, rid, s, lock, drafts)
}

// sourceFor is Source with the choice of English made: with drafts, a dish's
// open version counts.
func sourceFor(ctx context.Context, tx pgx.Tx, rid uuid.UUID, s Subject, lock, drafts bool) (Text, [32]byte, *uuid.UUID, error) {
	q := store.New(tx)
	var items, categories []uuid.UUID
	var labels []string
	var restaurant bool
	var key subjectKey
	switch s.Type {
	case SubjectItem:
		items, key = []uuid.UUID{s.ID}, subjectKey{s.Type, s.ID.String()}
		if lock {
			if _, err := q.LockItems(ctx, store.LockItemsParams{RestaurantID: rid, Ids: items}); err != nil {
				return Text{}, [32]byte{}, nil, fmt.Errorf("lock the item: %w", err)
			}
		}
	case SubjectCategory:
		categories, key = []uuid.UUID{s.ID}, subjectKey{s.Type, s.ID.String()}
		if lock {
			if _, err := q.LockCategories(ctx, store.LockCategoriesParams{RestaurantID: rid, Ids: categories}); err != nil {
				return Text{}, [32]byte{}, nil, fmt.Errorf("lock the category: %w", err)
			}
		}
	case SubjectLabel:
		labels, key = []string{s.Label}, subjectKey{s.Type, s.Label}
	case SubjectRestaurant:
		restaurant, key = true, subjectKey{s.Type, s.ID.String()}
	default:
		return Text{}, [32]byte{}, nil, apperr.Invalid("validation", map[string]string{"subject_type": "invalid"})
	}
	found, err := readSources(ctx, q, rid, subjects{items, categories, labels, restaurant}, false, drafts)
	if err != nil {
		return Text{}, [32]byte{}, nil, err
	}
	src, ok := found[key]
	switch {
	case !ok:
		return Text{}, [32]byte{}, nil, errNotFound
	case !src.known:
		return Text{}, [32]byte{}, nil, errEnglishNotApproved
	}
	return src.text, src.hash, src.revision, nil
}

// LabelInUse reports whether an unarchived item of rid has the custom price
// label.
func LabelInUse(ctx context.Context, tx pgx.Tx, rid uuid.UUID, label string) (bool, error) {
	used, err := store.New(tx).LabelsInUse(ctx, store.LabelsInUseParams{RestaurantID: rid, Labels: []string{label}})
	if err != nil {
		return false, fmt.Errorf("load the price label: %w", err)
	}
	return len(used) > 0, nil
}

// LabelsHash names the approved translations of the custom price labels, in all
// languages, also of labels that no dish has now.
func LabelsHash(ctx context.Context, tx pgx.Tx, rid uuid.UUID, labels []string) ([32]byte, error) {
	rows, err := store.New(tx).ApprovedLabelTexts(ctx, store.ApprovedLabelTextsParams{RestaurantID: rid, Labels: labels})
	if err != nil {
		return [32]byte{}, fmt.Errorf("load the price labels: %w", err)
	}
	h := sha256.New()
	for _, r := range rows {
		h.Write(r.ID[:])
		h.Write(r.ContentSha256)
	}
	var out [32]byte
	h.Sum(out[:0])
	return out, nil
}

func textOf(r store.Translation) Text {
	return Text{Name: r.Name.String, Description: r.Description.String, Portion: r.Portion.String, Ingredients: list(r.Ingredients)}
}

func keyOf(r store.Translation) subjectKey { return subjectKey{r.SubjectType, r.SubjectKey.String} }

// viewOf is a row as read beside the English with hash current.
func viewOf(r store.Translation, current [32]byte) Translation {
	t := Translation{ID: r.ID, State: r.State, Version: r.Version, Text: textOf(r), ContentSHA256: Hash(r.ContentSha256),
		SourceChanged: !bytes.Equal(r.SourceSha256, current[:]), Editors: r.Editors}
	if t.State == StateApproved && t.SourceChanged {
		t.State = StateOutdated
	}
	if r.ReviewComment.Valid {
		t.Comment = &r.ReviewComment.String
	}
	return t
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func nullID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func stamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// with is editors and by, each once.
func with(editors []uuid.UUID, by uuid.UUID) []uuid.UUID {
	out := slices.Clone(editors)
	if !slices.Contains(out, by) {
		out = append(out, by)
	}
	return out
}

// newRow is the row to insert for a text of subject s written for src.
func newRow(rid, by uuid.UUID, locale string, s Subject, src source, t Text, state string, editors []uuid.UUID, now time.Time) store.InsertTranslationParams {
	hash := ContentHash(locale, s.Type, src.hash, t)
	p := store.InsertTranslationParams{ID: ids.New(), RestaurantID: rid, Locale: locale, SubjectType: s.Type,
		SourceRevisionID: nullID(src.revision), SourceSha256: src.hash[:], Name: text(t.Name), Description: text(t.Description),
		Ingredients: list(t.Ingredients), Portion: text(t.Portion), Origin: originHuman, ContentSha256: hash[:], State: state, Editors: editors,
		CreatedBy: by, Now: stamp(now)}
	switch s.Type {
	case SubjectItem:
		p.ItemID = nullID(&s.ID)
	case SubjectCategory:
		p.CategoryID = nullID(&s.ID)
	case SubjectRestaurant: // no column of its own: the row's restaurant
	default:
		p.LabelText = text(s.Label)
	}
	return p
}

// insert adds a row and records translation.created.
func insert(ctx context.Context, tx pgx.Tx, p store.InsertTranslationParams) (store.Translation, error) {
	row, err := store.New(tx).InsertTranslation(ctx, p)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "one_open_translation" {
		// Another first save of this subject committed in the meantime.
		return store.Translation{}, ErrVersionConflict
	}
	if err != nil {
		return store.Translation{}, fmt.Errorf("insert the translation: %w", err)
	}
	return row, record(ctx, tx, "translation.created", row, nil, row.State)
}

func record(ctx context.Context, tx pgx.Tx, event string, row store.Translation, from any, to string) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: event, RestaurantID: row.RestaurantID, TargetType: "translation", TargetID: row.ID,
		Payload: map[string]any{"locale": row.Locale, "subject_type": row.SubjectType, "origin": row.Origin, "from": from, "to": to}})
	return err
}

// move changes the state of row and records translation.state_changed.
func move(ctx context.Context, tx pgx.Tx, row store.Translation, to string, now time.Time) error {
	if !CanTransition(row.State, to) {
		return errTranslationState
	}
	if err := store.New(tx).SetTranslationState(ctx, store.SetTranslationStateParams{RestaurantID: row.RestaurantID, ID: row.ID, State: to, Now: stamp(now)}); err != nil {
		return fmt.Errorf("change the translation's state: %w", err)
	}
	return record(ctx, tx, "translation.state_changed", row, row.State, to)
}

// write opens a change of the translations of locale by a: the gate first
// (teamchange.Gate) and then only a language the menu shows. The team after
// onboarding translates any language, on the restaurant's request.
func write(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, locale string, now time.Time) (teamchange.Pass, error) {
	if !slices.Contains(Locales, locale) {
		return teamchange.Pass{}, errUnknownLocale
	}
	pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{}, now)
	if err != nil || pass.Ended {
		return pass, err
	}
	enabled, err := enabledLocales(ctx, store.New(tx), rid)
	if err != nil {
		return pass, err
	}
	if !slices.Contains(enabled, locale) {
		return pass, errLanguageNotPicked
	}
	return pass, nil
}

// publish makes row live: the restaurant's by its own say, the team's on the
// request the change is made on, which the Owner is told.
func publish(ctx context.Context, tx pgx.Tx, row store.Translation, a teamchange.Actor, pass teamchange.Pass, now time.Time) error {
	var event uuid.UUID
	capacity := capacityOnRequest
	if !a.Internal {
		capacity = capacityRestaurant
	}
	in := ApproveInput{ID: row.ID, SHA256: Hash(row.ContentSha256), Approver: a.UserID, Capacity: capacity,
		Channel: channelSaveAndApprove, ApprovedAt: now, ChangeRequest: pass.Request, Event: &event}
	if _, err := approveRow(ctx, tx, row, in, now); err != nil {
		return err
	}
	// The Owner's notice names the dish or category; a price label has no ID of
	// its own, so its translation stands for it.
	subjectType, subject := "translation", row.ID
	switch {
	case row.ItemID.Valid:
		subjectType, subject = "item", row.ItemID.UUID
	case row.CategoryID.Valid:
		subjectType, subject = "category", row.CategoryID.UUID
	case row.SubjectType == SubjectRestaurant:
		subjectType, subject = "restaurant", row.RestaurantID
	}
	return pass.Tell(ctx, tx, row.RestaurantID, a, teamchange.Change{Kind: teamchange.KindTranslation, SubjectType: subjectType,
		SubjectID: subject, EventID: event, Detail: teamchange.Detail{Fields: []string{row.Locale}}}, now)
}

// Save keeps the translation of a subject that a wrote. It
// updates the open draft or checked row, which is then an unchecked draft. A row
// whose text was sent, or has changes requested, is discarded and replaced by a
// new one that names its editors too, so that what was sent never changes. It is
// refused while the open row waits for approval, when the English is not the one
// named, and when the open row is not the one named. A Save that is live at once
// (liveAtOnce) must be complete; it is approved with the save, and the team's
// is told to the Owner. Otherwise it is a draft.
func Save(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, in SaveInput, now time.Time) (Translation, error) {
	pass, err := write(ctx, tx, rid, a, in.Locale, now)
	if err != nil {
		return Translation{}, err
	}
	by := a.UserID
	live := liveAtOnce(pass, a)
	english, hash, revision, err := sourceFor(ctx, tx, rid, in.Subject, true, !live)
	if err != nil {
		return Translation{}, err
	}
	key := in.Subject.ID.String()
	if in.Subject.Type == SubjectLabel {
		key = in.Subject.Label
		used, err := LabelInUse(ctx, tx, rid, key)
		if err != nil {
			return Translation{}, err
		}
		if !used {
			return Translation{}, errNotFound
		}
	}
	if in.SourceSHA256 != hash {
		return Translation{}, errSourceChanged
	}
	q := store.New(tx)
	open, err := q.OpenTranslation(ctx, store.OpenTranslationParams{RestaurantID: rid, SubjectType: in.Subject.Type, SubjectKey: key, Locale: in.Locale})
	found := err == nil
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return Translation{}, fmt.Errorf("load the open translation: %w", err)
	case !found && in.OpenID != nil:
		return Translation{}, ErrVersionConflict
	case found && open.State == StateAwaitingApproval:
		return Translation{}, errTranslationLocked
	case found && (in.OpenID == nil || *in.OpenID != open.ID || in.Version != open.Version):
		return Translation{}, &StaleSave{ID: open.ID, Expected: in.Version, Actual: open.Version}
	}
	t, err := Validate(in.Locale, in.Subject.Type, english, in.Text)
	if err != nil {
		return Translation{}, err
	}
	if live {
		if err := Complete(english, t); err != nil {
			return Translation{}, err
		}
	}
	editors := with(open.Editors, by)
	src := source{text: english, hash: hash, revision: revision}

	var row store.Translation
	if found && !open.SubmittedAt.Valid && (open.State == StateDraft || open.State == StateChecked) {
		content := ContentHash(in.Locale, in.Subject.Type, hash, t)
		row, err = q.UpdateDraft(ctx, store.UpdateDraftParams{RestaurantID: rid, ID: open.ID, Name: text(t.Name), Description: text(t.Description),
			Ingredients: list(t.Ingredients), Portion: text(t.Portion), SourceRevisionID: nullID(revision), SourceSha256: hash[:],
			ContentSha256: content[:], Editors: editors, Now: stamp(now)})
		if err != nil {
			return Translation{}, fmt.Errorf("update the draft: %w", err)
		}
		if open.State == StateChecked {
			if err := record(ctx, tx, "translation.state_changed", row, open.State, row.State); err != nil {
				return Translation{}, err
			}
		}
	} else {
		if found {
			if err := move(ctx, tx, open, StateDiscarded, now); err != nil {
				return Translation{}, err
			}
		}
		row, err = insert(ctx, tx, newRow(rid, by, in.Locale, in.Subject, src, t, StateDraft, editors, now))
		if err != nil {
			return Translation{}, err
		}
	}
	if live {
		if err := publish(ctx, tx, row, a, pass, now); err != nil {
			return Translation{}, err
		}
		if row, err = q.LockTranslationByID(ctx, store.LockTranslationByIDParams{RestaurantID: rid, ID: row.ID}); err != nil {
			return Translation{}, fmt.Errorf("load the translation: %w", err)
		}
	}
	out := viewOf(row, hash)
	out.OnlyEditorIsMe = slices.Equal(row.Editors, []uuid.UUID{by})
	return out, nil
}

// batch is the locked rows of a list, in the list's order, and the current
// English of their subjects.
type batch struct {
	rows    []store.Translation
	sources map[subjectKey]source
}

// current is the English of the subject of row, which row must have been
// written for.
func (b batch) current(row store.Translation) (source, error) {
	src, ok := b.sources[keyOf(row)]
	switch {
	case !ok:
		return source{}, errNotFound
	case !bytes.Equal(row.SourceSha256, src.hash[:]):
		return source{}, errSourceChanged
	}
	return src, nil
}

// readBatch says what lockBatch locks and reads besides the rows.
type readBatch int

const (
	rowsOnly    readBatch = iota // the translations alone
	withEnglish                  // and their subjects' English
	withUse                      // and only the labels that are still in use
)

// errBatchSize refuses a list with no entry or more than MaxBatch.
func errBatchSize() error {
	return apperr.Invalid("validation", map[string]string{"translations": "count"})
}

// lockBatch locks the translations of list, of one locale, all of which must be
// the restaurant's, and before them their subjects. team says whose English is
// read (preparing).
func lockBatch(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string, list []Seen, what readBatch, team bool) (batch, error) {
	q := store.New(tx)
	if !slices.Contains(Locales, locale) {
		return batch{}, errUnknownLocale
	}
	if len(list) == 0 || len(list) > MaxBatch {
		return batch{}, errBatchSize()
	}
	wanted := make([]uuid.UUID, len(list))
	named := map[uuid.UUID]bool{}
	for i, e := range list {
		if named[e.ID] {
			return batch{}, apperr.Invalid("validation", map[string]string{fmt.Sprintf("translations[%d]", i): "duplicate"})
		}
		named[e.ID], wanted[i] = true, e.ID
	}
	refs, err := q.TranslationsByID(ctx, store.TranslationsByIDParams{RestaurantID: rid, Locale: locale, Ids: wanted})
	if err != nil {
		return batch{}, fmt.Errorf("load the translations: %w", err)
	}
	if len(refs) != len(list) {
		return batch{}, errNotFound
	}

	var out batch
	if what != rowsOnly {
		var wanted subjects
		for _, r := range refs {
			wanted.addRow(r)
		}
		if err := lockSubjects(ctx, q, rid, wanted.items, wanted.categories); err != nil {
			return batch{}, err
		}
		drafts, err := preparing(ctx, tx, rid, team)
		if err != nil {
			return batch{}, err
		}
		if out.sources, err = readSources(ctx, q, rid, wanted, what == withUse, drafts); err != nil {
			return batch{}, err
		}
	}

	rows, err := q.LockTranslations(ctx, store.LockTranslationsParams{RestaurantID: rid, Locale: locale, Ids: wanted})
	if err != nil {
		return batch{}, fmt.Errorf("lock the translations: %w", err)
	}
	byID := make(map[uuid.UUID]store.Translation, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out.rows = make([]store.Translation, len(list))
	for i, e := range list {
		r, ok := byID[e.ID]
		if !ok {
			return batch{}, errNotFound
		}
		out.rows[i] = r
	}
	return out, nil
}

// lockSubjects locks the items and categories of a batch, with the categories
// the items are in: a reorder of a category's items and a move hold a category
// while they lock items.
func lockSubjects(ctx context.Context, q *store.Queries, rid uuid.UUID, items, categories []uuid.UUID) error {
	if _, err := q.LockMenuForShare(ctx, rid); err != nil {
		return fmt.Errorf("lock the menu: %w", err)
	}
	all := slices.Clone(categories)
	if len(items) > 0 {
		parents, err := q.ItemCategories(ctx, store.ItemCategoriesParams{RestaurantID: rid, Ids: items})
		if err != nil {
			return fmt.Errorf("load the items' categories: %w", err)
		}
		all = append(all, parents...)
	}
	if _, err := q.LockCategories(ctx, store.LockCategoriesParams{RestaurantID: rid, Ids: all}); err != nil {
		return fmt.Errorf("lock the categories: %w", err)
	}
	if _, err := q.LockItems(ctx, store.LockItemsParams{RestaurantID: rid, Ids: items}); err != nil {
		return fmt.Errorf("lock the items: %w", err)
	}
	return nil
}

// entryError names the fields of a validation error under translations[i].
func entryError(i int, err error) error {
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		return err
	}
	fields := map[string]string{}
	for f, code := range ae.Fields {
		fields[fmt.Sprintf("translations[%d].%s", i, f)] = code
	}
	return apperr.Invalid("validation", fields)
}

// seenIn checks that row i is a draft or a checked row with the text the person
// saw, complete for the current English.
func (b batch) seenIn(i int, e Seen) error {
	row := b.rows[i]
	if row.State != StateDraft && row.State != StateChecked {
		return errTranslationState
	}
	if Hash(row.ContentSha256) != e.SHA256 {
		return errContentChanged
	}
	src, err := b.current(row)
	if err != nil {
		return err
	}
	return entryError(i, Complete(src.text, textOf(row)))
}

// Check takes complete drafts as checked (D-64), all or none. Where a Save is
// live at once (liveAtOnce), so where a draft is left over from before, the
// check also approves them.
func Check(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, locale string, list []Seen, now time.Time) error {
	pass, err := write(ctx, tx, rid, a, locale, now)
	if err != nil {
		return err
	}
	q := store.New(tx)
	live := liveAtOnce(pass, a)
	b, err := lockBatch(ctx, tx, rid, locale, list, withUse, a.Internal)
	if err != nil {
		return err
	}
	for i, row := range b.rows {
		if row.State != StateDraft {
			return errTranslationState
		}
		if err := b.seenIn(i, list[i]); err != nil {
			return err
		}
		if err := q.MarkChecked(ctx, store.MarkCheckedParams{RestaurantID: rid, ID: row.ID, CheckedBy: nullID(&a.UserID), Now: stamp(now)}); err != nil {
			return fmt.Errorf("mark the translation checked: %w", err)
		}
		if err := record(ctx, tx, "translation.state_changed", row, row.State, StateChecked); err != nil {
			return err
		}
		if !live {
			continue
		}
		row.State = StateChecked
		if err := publish(ctx, tx, row, a, pass, now); err != nil {
			return err
		}
	}
	return nil
}

// Discard drops drafts, checked rows and rows with changes requested, all or
// none. A live translation of the same subject stays.
func Discard(ctx context.Context, tx pgx.Tx, rid, _ uuid.UUID, locale string, list []Seen, now time.Time) error {
	b, err := lockBatch(ctx, tx, rid, locale, list, rowsOnly, false)
	if err != nil {
		return err
	}
	for i, row := range b.rows {
		if row.State == StateAwaitingApproval {
			return errTranslationLocked
		}
		if Hash(row.ContentSha256) != list[i].SHA256 {
			return errContentChanged
		}
		if err := move(ctx, tx, row, StateDiscarded, now); err != nil {
			return err
		}
	}
	return nil
}

// Evidence says how and when an approval given outside the app, or one given on
// the restaurant's behalf, was agreed (D-108). The caller has validated it.
type Evidence struct {
	Method   string
	AgreedBy uuid.UUID
	AgreedAt time.Time
	Note     string
}

// ApproveInput is one approval of the translation ID, of the text with hash
// SHA256. ReviewTarget, ReviewRequest and SentAt name the review request that
// asked, when one did; ChangeRequest the restaurant's recorded request of a
// team member's approval. Event, when set, receives the approval's audit event.
type ApproveInput struct {
	ID                          uuid.UUID
	SHA256                      [32]byte
	Approver                    uuid.UUID
	Capacity, Channel           string
	ChangeRequest               *uuid.UUID
	Event                       *uuid.UUID
	ApprovedAt                  time.Time
	Evidence                    *Evidence
	ReviewTarget, ReviewRequest *uuid.UUID
	SentAt                      *time.Time
}

// approveRow makes row the live translation of its subject: it supersedes the
// earlier one, approves the row, inserts the approval and records
// approval.recorded and translation.state_changed. It returns the approval's ID.
func approveRow(ctx context.Context, tx pgx.Tx, row store.Translation, in ApproveInput, now time.Time) (uuid.UUID, error) {
	q, rid := store.New(tx), row.RestaurantID
	live, err := q.LiveTranslation(ctx, store.LiveTranslationParams{RestaurantID: rid, SubjectType: row.SubjectType, SubjectKey: row.SubjectKey.String, Locale: row.Locale})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return uuid.Nil, fmt.Errorf("load the live translation: %w", err)
	default:
		if err := move(ctx, tx, live, StateSuperseded, now); err != nil {
			return uuid.Nil, err
		}
	}
	if err := q.MarkApproved(ctx, store.MarkApprovedParams{RestaurantID: rid, ID: row.ID, Approver: nullID(&in.Approver), Now: stamp(now)}); err != nil {
		return uuid.Nil, fmt.Errorf("approve the translation: %w", err)
	}
	id, err := recordApproval(ctx, tx, row, in, now)
	if err != nil {
		return uuid.Nil, err
	}
	return id, record(ctx, tx, "translation.state_changed", row, row.State, StateApproved)
}

// recordApproval inserts the approval of row and records approval.recorded. It
// returns the approval's ID.
func recordApproval(ctx context.Context, tx pgx.Tx, row store.Translation, in ApproveInput, now time.Time) (uuid.UUID, error) {
	q, rid := store.New(tx), row.RestaurantID
	target := targetType(row.SubjectType)
	id := ids.New()
	p := store.InsertTranslationApprovalParams{ID: id, RestaurantID: rid, TargetType: target, TargetID: row.ID, TargetContentSha256: row.ContentSha256,
		ApproverUserID: in.Approver, ApproverCapacity: in.Capacity, ApprovedAt: stamp(in.ApprovedAt), Channel: in.Channel,
		Now: stamp(now), ReviewTargetID: nullID(in.ReviewTarget), ChangeRequestID: nullID(in.ChangeRequest)}
	var method, agreedBy, request, seconds, changeRequest any
	if in.ChangeRequest != nil {
		changeRequest = in.ChangeRequest.String()
	}
	if e := in.Evidence; e != nil {
		p.EvidenceMethod, p.EvidenceNote, p.EvidenceAgreedAt = text(e.Method), text(e.Note), stamp(e.AgreedAt)
		p.EvidenceAgreedByUserID = nullID(&e.AgreedBy)
		method, agreedBy = e.Method, e.AgreedBy.String()
	}
	if in.ReviewRequest != nil {
		request = in.ReviewRequest.String()
	}
	if in.SentAt != nil {
		seconds = int64(now.Sub(*in.SentAt).Seconds())
	}
	if err := q.InsertTranslationApproval(ctx, p); err != nil {
		return uuid.Nil, fmt.Errorf("insert approval: %w", err)
	}
	event, err := audit.Record(ctx, tx, audit.Event{Name: "approval.recorded", RestaurantID: rid, TargetType: "translation", TargetID: row.ID, Payload: map[string]any{
		"approval_id": id.String(), "target_type": target, "target_id": row.ID.String(), "target_content_sha256": hex.EncodeToString(row.ContentSha256),
		"approver_user_id": in.Approver.String(), "approver_capacity": in.Capacity, "channel": in.Channel, "approved_at": in.ApprovedAt.UTC().Format(time.RFC3339),
		"recorded_by_user_id": nil, "evidence_asset_id": nil, "evidence_method": method, "agreed_by_user_id": agreedBy,
		"review_request_id": request, "seconds_since_sent": seconds, "change_request_id": changeRequest}})
	if err != nil {
		return uuid.Nil, err
	}
	if in.Event != nil {
		*in.Event = event
	}
	return id, nil
}

// targetType is the type of an approval or review target of a translation.
func targetType(subject string) string {
	if subject == SubjectItem {
		return "item_translation"
	}
	return "text_translation"
}

// Confirm is "Still correct": the text of an outdated translation is copied to
// the current English, without retyping (D-111). Where a Save is live at once
// (liveAtOnce) the copy is approved at once. For the team while the menu is
// being prepared it is checked and waits for the onboarding approval, and the
// live row stays as it is. All or none.
func Confirm(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, locale string, list []Seen, now time.Time) error {
	pass, err := write(ctx, tx, rid, a, locale, now)
	if err != nil {
		return err
	}
	by, live := a.UserID, liveAtOnce(pass, a)
	q := store.New(tx)
	b, err := lockBatch(ctx, tx, rid, locale, list, withUse, a.Internal)
	if err != nil {
		return err
	}
	for i, row := range b.rows {
		src, ok := b.sources[keyOf(row)]
		if !ok {
			return errNotFound
		}
		stale := !bytes.Equal(row.SourceSha256, src.hash[:])
		if row.State != StateOutdated && (row.State != StateApproved || !stale) {
			return errTranslationState
		}
		if Hash(row.ContentSha256) != list[i].SHA256 {
			return errContentChanged
		}
		if src.hash != list[i].SourceSHA256 {
			return errSourceChanged
		}
		_, err := q.OpenTranslation(ctx, store.OpenTranslationParams{RestaurantID: rid, SubjectType: row.SubjectType, SubjectKey: row.SubjectKey.String, Locale: locale})
		if err == nil {
			return errTranslationOpen
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("load the open translation: %w", err)
		}
		t, err := Validate(locale, row.SubjectType, src.text, textOf(row))
		if err != nil {
			return entryError(i, err)
		}
		if err := Complete(src.text, t); err != nil {
			return entryError(i, err)
		}
		// A draft of the English never marks an approved translation outdated.
		if row.State == StateApproved && live {
			if err := move(ctx, tx, row, StateOutdated, now); err != nil {
				return err
			}
		}
		s := Subject{Type: row.SubjectType, ID: row.ItemID.UUID, Label: row.LabelText.String}
		switch {
		case row.CategoryID.Valid:
			s.ID = row.CategoryID.UUID
		case row.SubjectType == SubjectRestaurant:
			s.ID = rid
		}
		p := newRow(rid, by, locale, s, src, t, StateChecked, with(row.Editors, by), now)
		p.CheckedBy, p.CheckedAt = nullID(&by), stamp(now)
		copied, err := insert(ctx, tx, p)
		if err != nil {
			return err
		}
		if !live {
			continue
		}
		if err := publish(ctx, tx, copied, a, pass, now); err != nil {
			return err
		}
	}
	return nil
}

// Sheet is everything there is to translate into one language: the restaurant,
// then in menu order each category with its items, then the custom price labels.
type Sheet struct {
	WaitingForEnglish int   `json:"waiting_for_english"` // items without English to translate
	Rows              []Row `json:"rows"`
}

// Row is one subject of the sheet: its English, the approved translation and
// the one in progress.
type Row struct {
	SubjectType  string       `json:"subject_type"`
	SubjectID    *uuid.UUID   `json:"subject_id"`
	Label        *string      `json:"label"`
	Source       Text         `json:"source"`
	SourceSHA256 Hash         `json:"source_sha256"`
	Live         *Translation `json:"live"`
	Open         *Translation `json:"open"`
}

// LoadSheet reads the sheet of locale, with the English that a translates, with
// a fixed number of queries.
func LoadSheet(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, locale string) (Sheet, error) {
	if !slices.Contains(Locales, locale) {
		return Sheet{}, errUnknownLocale
	}
	drafts, err := preparing(ctx, tx, rid, a.Internal)
	if err != nil {
		return Sheet{}, err
	}
	q := store.New(tx)
	menu, err := q.SheetMenu(ctx, store.SheetMenuParams{RestaurantID: rid, Drafts: drafts})
	if err != nil {
		return Sheet{}, fmt.Errorf("load the menu: %w", err)
	}
	labels, err := q.LabelSources(ctx, rid)
	if err != nil {
		return Sheet{}, fmt.Errorf("load the price labels: %w", err)
	}
	restaurant, hasBranding, err := restaurantSource(ctx, q, rid, drafts)
	if err != nil {
		return Sheet{}, err
	}
	translations, err := q.SheetTranslations(ctx, store.SheetTranslationsParams{RestaurantID: rid, Locale: locale})
	if err != nil {
		return Sheet{}, fmt.Errorf("load the translations: %w", err)
	}
	live, open := map[subjectKey]store.Translation{}, map[subjectKey]store.Translation{}
	for _, t := range translations {
		if t.State == StateApproved || t.State == StateOutdated {
			live[keyOf(t)] = t
		} else {
			open[keyOf(t)] = t
		}
	}

	out := Sheet{Rows: []Row{}}
	add := func(row Row, key subjectKey, src Text) {
		row.Source, row.SourceSHA256 = src, SourceHash(src)
		if t, ok := live[key]; ok {
			v := viewOf(t, row.SourceSHA256)
			row.Live = &v
		}
		if t, ok := open[key]; ok {
			v := viewOf(t, row.SourceSHA256)
			row.Open = &v
		}
		out.Rows = append(out.Rows, row)
	}
	if hasBranding {
		id := rid
		add(Row{SubjectType: SubjectRestaurant, SubjectID: &id}, subjectKey{SubjectRestaurant, rid.String()}, restaurant.text)
	}
	var category uuid.UUID
	for _, m := range menu {
		if m.CategoryID != category {
			category = m.CategoryID
			id := category
			add(Row{SubjectType: SubjectCategory, SubjectID: &id}, subjectKey{SubjectCategory, id.String()}, Text{Name: m.CategoryName, Ingredients: []string{}})
		}
		switch {
		case !m.ItemID.Valid: // an empty category
		case !m.NameEn.Valid:
			out.WaitingForEnglish++
		default:
			id := m.ItemID.UUID
			add(Row{SubjectType: SubjectItem, SubjectID: &id}, subjectKey{SubjectItem, id.String()},
				itemText(m.NameEn.String, m.DescriptionEn, m.IngredientsEn, m.PortionEn))
		}
	}
	for _, l := range labels {
		add(Row{SubjectType: SubjectLabel, Label: &l}, subjectKey{SubjectLabel, l}, Text{Name: l, Ingredients: []string{}})
	}
	return out, nil
}
