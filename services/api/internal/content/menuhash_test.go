package content_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content"
)

// fixedMenu is a menu with no branding, so that its hash is a constant.
func fixedMenu() content.MenuForApproval {
	id := func(n byte) uuid.UUID { return uuid.UUID{15: n} }
	label := "Half"
	return content.MenuForApproval{
		TaxDisplay: "included", UnavailableDefault: "mark", Languages: []string{"en", "kn"},
		Categories: []content.MenuCategory{{ID: id(1), Name: "Starters", Visibility: "visible", Dishes: []content.MenuDish{{
			ID: id(2), Visibility: "visible", Availability: "available", PriceMode: "listed",
			Prices:       []content.PriceEntry{{ID: id(3), LabelCustom: &label, AmountPaise: 9000}},
			SHA256:       [32]byte{1},
			Translations: []content.MenuTranslation{{Locale: "kn", SHA256: [32]byte{2}}},
		}}}},
		Labels: []content.MenuLabel{{Label: label}},
	}
}

// An approval sent before a release names the hash of its menu: a menu without
// branding must hash as it did before branding existed.
func TestMenuHashWithoutBranding(t *testing.T) {
	sum := content.MenuHash(fixedMenu())
	const before = "492ffe6a4e557ba62d2418703c46554bef84fee4b078c75ce131f957006e9f23"
	if got := fmt.Sprintf("%x", sum); got != before {
		t.Fatalf("hash %s, want %s", got, before)
	}
}

func TestMenuHashCoversBranding(t *testing.T) {
	with := func(colour string) [32]byte {
		m := fixedMenu()
		c := branding.Content{DisplayName: "E2E Cafe", Template: branding.TemplateEmber, MainColour: colour}
		m.Branding = &branding.Revision{Content: c, SHA256: c.Hash()}
		return content.MenuHash(m)
	}
	if with("#112233") == with("#445566") {
		t.Error("a changed colour keeps the hash")
	}
	if with("#112233") == content.MenuHash(fixedMenu()) {
		t.Error("branding is not in the hash")
	}
}
