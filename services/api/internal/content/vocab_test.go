package content_test

import (
	"context"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

// TestVocabListsMatch: the Go code lists are the seeded vocabulary terms, so
// a code the code accepts is a code the database knows; the OpenAPI enums of
// the dietary classes, the allergen codes and the price labels are the same
// sets.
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

	doc, err := openapi3.NewLoader().LoadFromFile("../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	props := doc.Components.Schemas["ItemContent"].Value.Properties
	var dietary, allergens []string
	for _, v := range props["dietary_class"].Value.Enum {
		if s, ok := v.(string); ok {
			dietary = append(dietary, s)
		}
	}
	for _, v := range props["allergen_codes"].Value.Items.Value.Enum {
		allergens = append(allergens, v.(string))
	}
	for _, schema := range []string{"PriceEntry", "PriceEntryRequest", "PriceUpdateEntry"} {
		var labels []string
		for _, v := range doc.Components.Schemas[schema].Value.Properties["label_code"].Value.Enum {
			if s, ok := v.(string); ok {
				labels = append(labels, s)
			}
		}
		if got := slices.Sorted(slices.Values(labels)); !slices.Equal(got, slices.Sorted(slices.Values(catalog.PriceLabelCodes))) {
			t.Errorf("%s.label_code: OpenAPI enum %v, Go list %v", schema, got, catalog.PriceLabelCodes)
		}
	}
	if got := slices.Sorted(slices.Values(dietary)); !slices.Equal(got, slices.Sorted(slices.Values(content.DietaryClasses))) {
		t.Errorf("dietary_class: OpenAPI enum %v, Go list %v", got, content.DietaryClasses)
	}
	if got := slices.Sorted(slices.Values(allergens)); !slices.Equal(got, slices.Sorted(slices.Values(content.AllergenCodes))) {
		t.Errorf("allergen_codes: OpenAPI enum %v, Go list %v", got, content.AllergenCodes)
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
