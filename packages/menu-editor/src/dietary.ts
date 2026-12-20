import type { ItemContent, ItemContentRequest } from "./menuApi";

// The dietary and allergen fields: a change to any of them cannot be approved from outside
// the app (D-12) and a Platform Owner's own edit then needs the restaurant's agreement as
// evidence. The server decides; the client uses this only to show the evidence fields.
type Dietary = Pick<
  ItemContent,
  "dietary_class" | "jain_friendly" | "vegan" | "allergen_state" | "allergen_codes"
>;

const EMPTY: Dietary = {
  dietary_class: null,
  jain_friendly: false,
  vegan: false,
  allergen_state: "not_provided",
  allergen_codes: [],
};

// The revision against the item's approved revision, or against empty content when none is.
export function dietaryChanged(
  approved: ItemContent | undefined,
  next: ItemContentRequest,
): boolean {
  const a: Dietary = approved ?? EMPTY;
  const codes = (list: readonly string[] | undefined) => [...(list ?? [])].sort().join(",");
  return (
    a.dietary_class !== (next.dietary_class ?? null) ||
    a.jain_friendly !== (next.jain_friendly ?? false) ||
    a.vegan !== (next.vegan ?? false) ||
    a.allergen_state !== (next.allergen_state ?? "not_provided") ||
    codes(a.allergen_codes) !== codes(next.allergen_codes)
  );
}

// Jain-friendly or Vegan set or changed against the approved revision (D-16).
export function attributesChanged(
  approved: ItemContent | undefined,
  next: ItemContentRequest,
): boolean {
  const a: Dietary = approved ?? EMPTY;
  return a.jain_friendly !== (next.jain_friendly ?? false) || a.vegan !== (next.vegan ?? false);
}
