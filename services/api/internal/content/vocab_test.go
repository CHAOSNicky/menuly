package content_test

import (
	"context"
	"slices"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

// TestVocabListsMatch: the Go code lists are the seeded vocabulary terms, so
// a code the code accepts is a code the database knows. The OpenAPI enums join
// this check where the schemas that use them are introduced (Tasks 3 to 5).
func TestVocabListsMatch(t *testing.T) {
	d := dbtest.New(t)
	for kind, goList := range map[string][]string{
		"allergen":    content.AllergenCodes,
		"dietary":     content.DietaryClasses,
		"price_label": catalog.PriceLabelCodes,
	} {
		var seeded []string
		if err := d.Admin.QueryRow(context.Background(), `SELECT array_agg(code ORDER BY code) FROM vocab_terms WHERE kind = $1`, kind).Scan(&seeded); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		sorted := slices.Sorted(slices.Values(goList))
		if !slices.Equal(sorted, seeded) {
			t.Errorf("%s: Go list %v, seeded terms %v", kind, sorted, seeded)
		}
	}

	// The English texts the duplicate-label rule compares with are the seeded labels.
	rows, err := d.Admin.Query(context.Background(), `SELECT code, label FROM vocab_labels WHERE kind = 'price_label' AND locale = 'en'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var code, label string
		if err := rows.Scan(&code, &label); err != nil {
			t.Fatal(err)
		}
		if catalog.PriceLabelEnglish[code] != label {
			t.Errorf("price label %s: Go text %q, seeded %q", code, catalog.PriceLabelEnglish[code], label)
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen != len(catalog.PriceLabelCodes) {
		t.Errorf("%d seeded labels, want %d", seen, len(catalog.PriceLabelCodes))
	}
}
