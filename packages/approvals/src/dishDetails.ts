import type { MessageKey } from "@menuly/i18n";
import type { ItemContent } from "./approvalsApi";

// The details of a dish (cooking time, spice level, serves, calories, mark, "Pairs well
// with") as the approval screens show them: one label and value per detail.

export type DetailRow =
  "cook_minutes" | "spice_level" | "serves" | "calories_kcal" | "highlight" | "pairs_with";

export const DETAIL_ROWS: DetailRow[] = [
  "cook_minutes",
  "spice_level",
  "serves",
  "calories_kcal",
  "highlight",
  "pairs_with",
];

type T = (key: MessageKey) => string;

// The row a changed field belongs to.
export function detailRowOf(field: string): DetailRow | undefined {
  if (field === "serves_min" || field === "serves_max") return "serves";
  return DETAIL_ROWS.find((row) => row === field);
}

// The value of one detail, or null when the dish does not have it. A paired dish whose
// name the screen does not have is still counted.
export function detailValue(
  row: DetailRow,
  c: ItemContent,
  t: T,
  dishName: (id: string) => string | undefined,
): string | null {
  switch (row) {
    case "cook_minutes":
      return c.cook_minutes == null ? null : String(c.cook_minutes);
    case "spice_level":
      return c.spice_level == null ? null : t(`item.spice.${c.spice_level}` as MessageKey);
    case "serves":
      if (c.serves_min == null || c.serves_max == null) return null;
      return c.serves_min === c.serves_max
        ? String(c.serves_min)
        : `${c.serves_min}–${c.serves_max}`;
    case "calories_kcal":
      return c.calories_kcal == null ? null : String(c.calories_kcal);
    case "highlight":
      return c.highlight == null ? null : t(`item.mark.${c.highlight}` as MessageKey);
    case "pairs_with":
      return c.pairs_with.length === 0
        ? null
        : c.pairs_with.map((id) => dishName(id) ?? t("review.value.another_dish")).join(", ");
  }
}
