import type { MessageKey } from "@menuly/i18n";
import { isoToIst, istToIso } from "@menuly/approvals";
import { parseRupees, toInputRupees } from "./rupees";
import type { ItemContent, Offer, PriceEntry } from "./menuApi";

// What is typed in the offer fields: one amount per price entry (by the entry's ID), and
// the optional start and end as `datetime-local` values in India time.
export interface OfferValues {
  amounts: Record<string, string>;
  from: string;
  to: string;
}

// Field errors: an entry's ID, `from`, `to` or `offers`.
export type OfferErrors = Record<string, MessageKey>;

export function offerValuesOf(c: ItemContent | undefined): OfferValues {
  return {
    amounts: Object.fromEntries(
      (c?.offers ?? []).map((o) => [o.price_entry_id, toInputRupees(o.amount_paise)]),
    ),
    from: isoToIst(c?.offer_valid_from),
    to: isoToIst(c?.offer_valid_to),
  };
}

// The offers as saved, for telling whether the form changed: blanks do not count and an
// amount is its value in paise, so 50 and 50.00 are the same.
export function offersKey(v: OfferValues): string {
  const amounts = Object.entries(v.amounts)
    .map(([id, amount]) => {
      const parsed = parseRupees(amount);
      return [id, "paise" in parsed ? String(parsed.paise) : amount.trim()] as const;
    })
    .filter(([, amount]) => amount !== "")
    .sort(([a], [b]) => (a < b ? -1 : 1));
  return JSON.stringify({ amounts, from: v.from, to: v.to });
}

// The offers to send, in price order, or the field errors to show; nothing is sent when a
// field is wrong. The server checks the same rules again (and the entries and dates it alone
// can). `ids` maps the position of each offer to its entry, for the server's `offers[i]`.
export function buildOffers(
  prices: PriceEntry[],
  v: OfferValues,
):
  | { offers: Offer[]; ids: string[]; from: string | null; to: string | null }
  | { errors: OfferErrors } {
  const errors: OfferErrors = {};
  const offers: Offer[] = [];
  const ids: string[] = [];
  for (const price of prices) {
    const text = (v.amounts[price.id] ?? "").trim();
    if (text === "") continue;
    const amount = parseRupees(text);
    if ("error" in amount) errors[price.id] = "offers.error.amount_invalid";
    else if (amount.paise >= price.amount_paise) errors[price.id] = "offers.error.not_below_price";
    else {
      offers.push({ price_entry_id: price.id, amount_paise: amount.paise });
      ids.push(price.id);
    }
  }
  const from = v.from === "" ? null : istToIso(v.from);
  const to = v.to === "" ? null : istToIso(v.to);
  if (v.from !== "" && from === null) errors["from"] = "offers.error.date_invalid";
  if (v.to !== "" && to === null) errors["to"] = "offers.error.date_invalid";
  if (from !== null && to !== null && Date.parse(to) <= Date.parse(from)) {
    errors["to"] = "offers.error.dates_invalid";
  }
  if ((from !== null || to !== null) && offers.length === 0 && Object.keys(errors).length === 0) {
    errors["from"] = "offers.error.dates_without_offer";
  }
  return Object.keys(errors).length > 0 ? { errors } : { offers, ids, from, to };
}

const CODE_MESSAGE: Record<string, MessageKey> = {
  offer_entry_unknown: "offers.error.entry_unknown",
  offer_duplicate: "offers.error.duplicate",
  offer_amount_invalid: "offers.error.amount_invalid",
  offer_not_below_price: "offers.error.not_below_price",
  offers_not_allowed: "offers.error.not_allowed",
  offer_dates_invalid: "offers.error.dates_invalid",
  offer_dates_without_offer: "offers.error.dates_without_offer",
};

// Whether a 422 field belongs to the offers.
export const isOfferField = (field: string) =>
  field.startsWith("offers") || field.startsWith("offer_valid");

// The offer entries of a 422 `errors` map as messages by field. `ids[i]` is the entry of
// the i-th offer that was sent; `offer_valid_from` and `offer_valid_to` show under their own
// field, `offers` alone under the group.
export function offerErrorsFrom(errors: Record<string, string>, ids: string[]): OfferErrors {
  const out: OfferErrors = {};
  for (const [field, code] of Object.entries(errors)) {
    if (!isOfferField(field)) continue;
    const message = CODE_MESSAGE[code] ?? "item.error.invalid";
    const row = /^offers\[(\d+)\]/.exec(field);
    if (row) out[ids[Number(row[1])] ?? "offers"] = message;
    else if (field === "offer_valid_from") out["from"] = message;
    else if (field === "offer_valid_to") out["to"] = message;
    else out["offers"] = message;
  }
  return out;
}
