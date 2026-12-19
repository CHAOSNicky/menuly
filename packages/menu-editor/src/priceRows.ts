import type { MessageKey } from "@menuly/i18n";
import { parseRupees, toInputRupees } from "./rupees";
import type { PriceEntry, PriceLabelCode, PriceUpdateEntry } from "./menuApi";

// The rows of the price editor: what the person typed, before it is turned into the
// entries the API takes (D-14, D-43).
export type PriceMode = "listed" | "on_request";
export interface PriceRow {
  key: string; // React key, not the entry's ID
  id?: string; // the stored entry this row edits; a new row has none
  choice: "" | PriceLabelCode | "custom";
  custom: string;
  amount: string;
}
export type PriceErrors = Record<string, MessageKey>;

export const MAX_PRICES = 6;
export const MAX_CUSTOM_LABEL = 30;

let counter = 0;
export function blankRow(): PriceRow {
  counter += 1;
  return { key: `row-${counter}`, choice: "", custom: "", amount: "" };
}

export function rowsFrom(prices: PriceEntry[]): PriceRow[] {
  if (prices.length === 0) return [blankRow()];
  return prices.map((p) => ({
    ...blankRow(),
    id: p.id,
    choice: p.label_code ?? (p.label_custom !== null ? "custom" : ""),
    custom: p.label_custom ?? "",
    amount: toInputRupees(p.amount_paise),
  }));
}

const AMOUNT_ERROR = {
  invalid: "prices.error.amount_invalid",
  zero: "prices.error.amount_zero",
  too_large: "prices.error.amount_too_large",
} as const;

// The entries to send, or the field errors to show; nothing is sent when a field is wrong.
// The server checks the same rules (and the duplicate rule) again.
export function buildPrices(
  mode: PriceMode,
  rows: PriceRow[],
): { body: { price_mode: PriceMode; prices: PriceUpdateEntry[] } } | { errors: PriceErrors } {
  if (mode === "on_request") return { body: { price_mode: mode, prices: [] } };
  const errors: PriceErrors = {};
  if (rows.length < 1 || rows.length > MAX_PRICES) errors["prices"] = "prices.error.entries_count";
  const prices: PriceUpdateEntry[] = [];
  rows.forEach((row, i) => {
    const amount = parseRupees(row.amount);
    if ("error" in amount) errors[`prices[${i}].amount`] = AMOUNT_ERROR[amount.error];
    const custom = row.custom.trim();
    if (row.choice === "custom" && custom.length > MAX_CUSTOM_LABEL) {
      errors[`prices[${i}].label`] = "prices.error.label_invalid";
    } else if (
      rows.length >= 2 &&
      (row.choice === "" || (row.choice === "custom" && custom === ""))
    ) {
      errors[`prices[${i}].label`] = "prices.error.label_required";
    }
    if ("paise" in amount) {
      prices.push({
        ...(row.id !== undefined ? { id: row.id } : {}),
        label_code: row.choice === "" || row.choice === "custom" ? null : row.choice,
        label_custom: row.choice === "custom" && custom !== "" ? custom : null,
        amount_paise: amount.paise,
      });
    }
  });
  return Object.keys(errors).length > 0 ? { errors } : { body: { price_mode: mode, prices } };
}

const API_ERROR: Record<string, MessageKey> = {
  amount_invalid: "prices.error.amount_invalid",
  label_required: "prices.error.label_required",
  label_duplicate: "prices.error.label_duplicate",
  label_both: "prices.error.label_invalid",
  label_unknown: "prices.error.label_invalid",
  label_invalid: "prices.error.label_invalid",
  entries_count: "prices.error.entries_count",
  entry_unknown: "prices.error.version_conflict",
};

// The `errors` map of a 422 answer as messages; a field the screen does not know is kept
// under "prices" so the person still sees that something is wrong.
export function pricesErrorsFrom(errors: Record<string, string>): PriceErrors {
  const out: PriceErrors = {};
  for (const [field, code] of Object.entries(errors)) {
    const known = field === "prices" || /^prices\[\d+\]\.(amount|label)$/.test(field);
    out[known ? field : "prices"] = API_ERROR[code] ?? "prices.error.entries_count";
  }
  return out;
}
