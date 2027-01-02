package menuimport

// A dish's diet and allergens as an Owner or Manager types them while checking
// (D-16, D-117). The reader never reads or suggests them (D-137); they become
// confirmed only with the tick at Publish.

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

// Dietary is the diet and allergen details of a dish, as in its content.
type Dietary struct {
	DietaryClass  *string  `json:"dietary_class"`
	JainFriendly  bool     `json:"jain_friendly"`
	Vegan         bool     `json:"vegan"`
	AllergenState string   `json:"allergen_state"`
	AllergenCodes []string `json:"allergen_codes"`
}

// into puts the details into c.
func (d *Dietary) into(c *content.ItemContent) {
	if d == nil {
		return
	}
	if d.DietaryClass != nil {
		c.DietaryClass = *d.DietaryClass
	}
	c.JainFriendly, c.Vegan, c.AllergenState, c.AllergenCodes = d.JainFriendly, d.Vegan, d.AllergenState, d.AllergenCodes
}

// normalise checks the details by the rules of the dish form and returns them
// as the menu stores them; nil: the dish has none.
func (d Dietary) normalise() (*Dietary, error) {
	c := content.ItemContent{NameEN: "x"} // only the details are checked here
	d.into(&c)
	c, err := content.Validate(c)
	var bad *apperr.Error
	if errors.As(err, &bad) {
		fields := map[string]string{}
		for f, code := range bad.Fields {
			if f == "dietary_class" || f == "jain_friendly" || f == "vegan" || strings.HasPrefix(f, "allergen") {
				fields[f] = code
			}
		}
		return nil, apperr.Invalid("validation", fields)
	}
	if err != nil {
		return nil, err
	}
	if content.DietaryState(c, nil) == content.DietaryNone {
		return nil, nil
	}
	out := &Dietary{JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState, AllergenCodes: c.AllergenCodes}
	if c.DietaryClass != "" {
		out.DietaryClass = &c.DietaryClass
	}
	return out, nil
}

// column is the stored form; nil for a dish without details.
func (d *Dietary) column() ([]byte, error) {
	if d == nil {
		return nil, nil
	}
	return json.Marshal(d)
}
