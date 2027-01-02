package menuimport

// What is to be translated (D-137, D-145): only into the ticked languages,
// never where a text is already there, and only from texts a person accepted.
// English is made first, from the printed text, when a dish has none; the
// other languages come from accepted English. A language that is not ticked is
// used for one thing only: to make a missing English name.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
)

// translateStale is how long a translating job may be silent before another
// may be started.
const translateStale = 10 * time.Minute

// The most one call translates, so one job stays within its time.
const (
	groupTexts = 25
	groupChars = 2000
)

type place struct {
	row      uuid.UUID
	field    string
	position int
}

// need is one text to translate, for every place that has it.
type need struct {
	from, to, text string
	places         []place
}

func translating(until pgtype.Timestamptz, now time.Time) bool {
	return until.Valid && until.Time.After(now)
}

// needs returns what can be translated now, and how many texts wait for their
// English to be accepted.
func needs(rows []Row, wanted []string) (out []*need, waiting int) {
	seen := map[[3]string]*need{}
	add := func(from, to, text string, p place) {
		text = strings.Join(strings.Fields(text), " ")
		k := [3]string{from, to, text}
		n := seen[k]
		if n == nil {
			n = &need{from: from, to: to, text: text}
			seen[k] = n
			out = append(out, n)
		}
		n.places = append(n.places, p)
	}
	// Ticked languages first: the best source for a missing English.
	sources := slices.Clone(wanted)
	for _, l := range locales {
		if !slices.Contains(sources, l) {
			sources = append(sources, l)
		}
	}
	for _, row := range rows {
		if row.ReviewState == reviewRejected {
			continue
		}
		if row.ParentRowID != nil {
			if c := rowByID(rows, *row.ParentRowID); c != nil && c.ReviewState == reviewRejected {
				continue
			}
		}
		texts := byPlace(row.Texts)
		for _, k := range places(row) {
			have := texts[k]
			p := place{row.ID, k.field, k.position}
			var missing []string
			for _, l := range wanted {
				if _, ok := have[l]; !ok && l != "en" {
					missing = append(missing, l)
				}
			}
			english, ok := have["en"]
			switch {
			case !ok:
				usable := false
				for _, l := range sources {
					t, ok := have[l]
					if !ok || (k.field != fieldName && !slices.Contains(wanted, l)) {
						continue
					}
					usable = true
					if t.State == reviewAccepted {
						add(l, "en", t.Text, p)
						break
					}
				}
				if !usable {
					continue // no English is made, so nothing waits for it
				}
			case english.State == reviewAccepted:
				for _, l := range missing {
					add("en", l, english.Text, p)
				}
				continue
			}
			if len(missing) > 0 {
				waiting++
			}
		}
	}
	return out, waiting
}

// places are the texts a row has in any language: name, description and the
// labels that are no standard ones.
func places(row Row) []textKey {
	texts := byPlace(row.Texts)
	keys := []textKey{{field: fieldName}, {field: fieldDescription}}
	for i, p := range row.Prices {
		if p.LabelCode == "" {
			keys = append(keys, textKey{field: fieldPriceLabel, position: i})
		}
	}
	return slices.DeleteFunc(keys, func(k textKey) bool { return len(texts[k]) == 0 })
}

// group takes the first texts of one pair of languages, as many as one call takes.
func group(all []*need) []*need {
	var out []*need
	size := 0
	for _, n := range all {
		length := utf8.RuneCountInString(n.text) + 1
		if len(out) > 0 && (n.from != out[0].from || n.to != out[0].to) {
			continue
		}
		if len(out) == groupTexts || (len(out) > 0 && size+length > groupChars) {
			break
		}
		out, size = append(out, n), size+length
	}
	return out
}

// TranslationEstimate is what translating would send now.
type TranslationEstimate struct {
	// Characters are exact, by target language.
	Characters map[string]int `json:"characters"`
	// WaitingForEnglish counts the texts that are translated after their
	// English draft is accepted.
	WaitingForEnglish int `json:"waiting_for_english"`
}

func estimateOf(all []*need, waiting int) TranslationEstimate {
	out := TranslationEstimate{Characters: map[string]int{}, WaitingForEnglish: waiting}
	for _, n := range all {
		out.Characters[n.to] += utf8.RuneCountInString(n.text)
	}
	return out
}

// TranslationEstimate counts the characters translating would send now.
func (s *Service) TranslationEstimate(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID) (TranslationEstimate, error) {
	var out TranslationEstimate
	err := s.inRestaurant(ctx, rid, who.User, func(_ pgx.Tx, q *store.Queries) error {
		imp, err := q.GetImport(ctx, store.GetImportParams{RestaurantID: rid, ID: id, Side: who.side()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errImportNotFound
		}
		if err != nil {
			return fmt.Errorf("read the import: %w", err)
		}
		rows, err := readRows(ctx, q, rid, id)
		if err != nil {
			return err
		}
		out = estimateOf(needs(rows, imp.Locales))
		return nil
	})
	return out, err
}

// Translate has the accepted rows translated. While a translating job runs, a
// second request changes nothing.
func (s *Service) Translate(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID) (TranslationEstimate, error) {
	var out TranslationEstimate
	err := s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		// Taken before the import's row, as every count of a limit is.
		if err := lockLimit(ctx, q, rid); err != nil {
			return err
		}
		imp, rows, err := openImport(ctx, q, rid, id, who.side())
		if err != nil {
			return err
		}
		all, waiting := needs(rows, imp.Locales)
		out = estimateOf(all, waiting)
		now := clock(s.Now)
		if len(all) == 0 || translating(imp.TranslateUntil, now) {
			return nil
		}
		if imp.Side == SideRestaurant {
			used, err := ownCharacters(ctx, q, rid, now)
			if err != nil {
				return err
			}
			for _, n := range out.Characters {
				used += n
			}
			if used > DailyTranslationLimit {
				return errTranslateLimit
			}
		}
		if err := q.SetTranslating(ctx, store.SetTranslatingParams{TranslateUntil: timestamp(now.Add(translateStale)),
			RestaurantID: rid, ID: id}); err != nil {
			return fmt.Errorf("mark the translating: %w", err)
		}
		if _, err := s.Queue.InsertTx(ctx, tx, TranslateArgs{RestaurantID: rid, ImportID: id}, nil); err != nil {
			return fmt.Errorf("enqueue %s: %w", TranslateKind, err)
		}
		return nil
	})
	return out, err
}
