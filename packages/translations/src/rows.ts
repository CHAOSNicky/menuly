import type { SheetRowData, TranslationText } from "./translationsApi";

// The rules of one sheet row: what its fields start from, what is unsaved and what is complete.

export const keyOf = (row: SheetRowData) => `${row.subject_type}:${row.subject_id ?? row.label}`;

// The row's stored text in the shape of the English: one ingredient per English one, and no
// description or portion where the English has none.
export function baseText(row: SheetRowData): TranslationText {
  const stored = row.open ?? row.live;
  return {
    name: stored?.name ?? "",
    description: row.source.description === "" ? "" : (stored?.description ?? ""),
    portion: row.source.portion === "" ? "" : (stored?.portion ?? ""),
    ingredients: row.source.ingredients.map((_, i) => stored?.ingredients[i] ?? ""),
  };
}

export const sameText = (a: TranslationText, b: TranslationText) =>
  a.name === b.name &&
  a.description === b.description &&
  a.portion === b.portion &&
  a.ingredients.length === b.ingredients.length &&
  a.ingredients.every((value, i) => value === b.ingredients[i]);

// Whether the open row translates everything the English has, as a check or an approval needs.
export function isComplete(row: SheetRowData): boolean {
  const { open, source } = row;
  if (!open || open.name === "") return false;
  if ((source.description === "") !== (open.description === "")) return false;
  if ((source.portion === "") !== (open.portion === "")) return false;
  return (
    open.ingredients.length === source.ingredients.length && open.ingredients.every((i) => i !== "")
  );
}

export const FILTERS = [
  "all",
  "missing",
  "draft",
  "checked",
  "waiting",
  "changes_requested",
  "outdated",
  "approved",
] as const;
export type Filter = (typeof FILTERS)[number];

const isOutdated = (row: SheetRowData) =>
  row.live !== null && (row.live.state === "outdated" || row.live.source_changed);

export function matches(row: SheetRowData, filter: Filter): boolean {
  switch (filter) {
    case "all":
      return true;
    case "missing":
      return row.open === null && row.live === null;
    case "waiting":
      return row.open?.state === "awaiting_approval";
    case "outdated":
      return isOutdated(row);
    case "approved":
      return row.open === null && row.live?.state === "approved" && !row.live.source_changed;
    default:
      return row.open?.state === filter;
  }
}

// The one state a row's badge shows: the row in progress, else the approved one.
export function stateOf(row: SheetRowData): Exclude<Filter, "all"> {
  if (row.open) {
    if (row.open.state === "awaiting_approval") return "waiting";
    if (row.open.state === "draft" || row.open.state === "checked") return row.open.state;
    return "changes_requested";
  }
  if (row.live === null) return "missing";
  return isOutdated(row) ? "outdated" : "approved";
}
