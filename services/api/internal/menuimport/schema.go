package menuimport

import _ "embed"

// SchemaVersion names the schema a page was read with.
const SchemaVersion = "menu.v1"

// Schema is what a provider is asked to fill in: each text exactly as printed,
// never translated. Diet and allergen details are not asked for.
//
//go:embed schema/menu.v1.json
var Schema []byte
