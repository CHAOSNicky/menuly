package tenancy

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Slug errors (D-02). The service maps them to the field codes slug_invalid,
// slug_reserved, slug_taken and slug_unchanged.
var (
	// ErrSlugInvalid: not 3–40 characters of a–z, 0–9 and single hyphens.
	ErrSlugInvalid = errors.New("tenancy: slug is invalid")
	// ErrSlugReserved: the slug is on the reserved list (doc 03 §4).
	ErrSlugReserved = errors.New("tenancy: slug is reserved")
	// ErrSlugTaken: a restaurant holds the slug now or held it before; a slug
	// is never reused (D-02).
	ErrSlugTaken = errors.New("tenancy: slug is taken")
	// ErrSlugUnchanged: a slug change to the current slug.
	ErrSlugUnchanged = errors.New("tenancy: slug is unchanged")
)

// ValidateSlug trims and lower-cases s and checks it against the D-02 rule:
// 3–40 characters, a–z, 0–9 and hyphens, no leading, trailing or double
// hyphen. It returns the clean slug, or ErrSlugInvalid. The database holds the
// same rule as a check constraint (doc 05 §3.2).
func ValidateSlug(s string) (string, error) {
	s = strings.TrimSpace(s)
	// ASCII only, before lower-casing: strings.ToLower folds some non-ASCII
	// characters into ASCII ones (the Kelvin sign into "k").
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return "", ErrSlugInvalid
		}
	}
	s = strings.ToLower(s)
	if len(s) < minSlugLen || len(s) > maxSlugLen || !slugPattern.MatchString(s) {
		return "", ErrSlugInvalid
	}
	return s, nil
}

// The constraints whose unique violation means "slug taken": a second
// restaurant with the slug, a second history row for it.
var slugUniqueConstraints = map[string]bool{
	"restaurants_slug_key":             true,
	"restaurant_slug_history_slug_key": true,
	"restaurant_slug_history_pkey":     true,
}

// slugError maps what the database raises for a slug to ErrSlugReserved or
// ErrSlugTaken: the messages of the triggers restaurants_slug_rules and
// restaurant_slug_history_no_reuse (migration 00008), and a unique violation
// on a slug. Any other error comes back unchanged.
func slugError(err error) error {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return err
	}
	switch {
	case pe.Code == "P0001" && pe.Message == "slug_reserved":
		return ErrSlugReserved
	case pe.Code == "P0001" && pe.Message == "slug_taken":
		return ErrSlugTaken
	case pe.Code == "23505" && slugUniqueConstraints[pe.ConstraintName]:
		return ErrSlugTaken
	case pe.Code == "40P01":
		// Two changes took each other's slug locks: restaurants that swap
		// slugs at once. Serially either would fail, since the slug it wants is
		// held or retired, so the one the database ends has a taken slug.
		return ErrSlugTaken
	}
	return err
}
