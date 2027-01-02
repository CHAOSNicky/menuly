import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { DietFields as Fields } from "@menuly/menu-editor";
import type { DietValue } from "@menuly/menu-editor";
import { fieldKey } from "./codes";

const ERRORS: Record<string, MessageKey> = {
  dietary_conflict: "item.error.dietary_conflict",
  vegan_conflict: "item.error.vegan_conflict",
  allergen_codes_required: "item.error.allergen_codes_required",
};

// The diet and allergens of a dish on the restaurant's own upload (D-117): optional, and
// never read or suggested by the AI reader (D-137).
export function DietFields({
  value,
  onChange,
  problems,
}: {
  value: DietValue;
  onChange: (value: DietValue) => void;
  problems: Record<string, string>;
}) {
  const t = useT();
  const said = (...fields: string[]) => {
    const code = fields.map((f) => problems[f]).find(Boolean);
    return code ? t(ERRORS[code] ?? fieldKey(code)) : null;
  };
  return (
    <Fields
      value={value}
      onChange={(patch) => onChange({ ...value, ...patch })}
      problem={said("jain_friendly", "vegan", "dietary_class")}
      allergenProblem={said("allergen_codes", "allergen_codes[0]", "allergen_state")}
    />
  );
}
