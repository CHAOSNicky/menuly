import { parseRupees, toInputRupees } from "@menuly/menu-editor";
import type { DietValue } from "@menuly/menu-editor";
import { MENU_LOCALES } from "./importApi";
import type { ImportRow, MenuLocale, RowEdit, TextEdit } from "./importApi";

// What a person has in the fields of one row, and what of it goes to the server.

type PriceDraft = { code: string; amount: string };
export type Draft = {
  texts: Record<string, string>;
  mode: "listed" | "on_request";
  prices: PriceDraft[];
  category: string;
  // Typed by the restaurant only; the team's screens never change it.
  diet: DietValue;
};

export const textKey = (field: TextEdit["field"], position: number, locale: MenuLocale) =>
  `${field}|${position}|${locale}`;

export function draftOf(row: ImportRow): Draft {
  return {
    texts: Object.fromEntries(
      row.texts.map((t) => [textKey(t.field, t.position, t.locale), t.text]),
    ),
    mode: row.price_mode ?? "listed",
    prices: (row.prices ?? []).map((p) => ({
      code: p.label_code ?? "",
      amount: p.amount_paise === 0 ? "" : toInputRupees(p.amount_paise),
    })),
    category: row.parent_row_id ?? "",
    diet: {
      dietary: row.dietary?.dietary_class ?? "",
      jain: row.dietary?.jain_friendly ?? false,
      vegan: row.dietary?.vegan ?? false,
      allergens: {
        state: row.dietary?.allergen_state ?? "not_provided",
        codes: row.dietary?.allergen_codes ?? [],
      },
    },
  };
}

// What a person typed on one row, over the row as it was on screen when they typed last.
export type Typed = {
  base: ImportRow;
  draft: Draft;
  // The version they began with; null after a conflict, when the newest one is on screen.
  seen: number | null;
};

// The typed fields over the newest row, so that a text that arrived meanwhile is on screen.
export function over(row: ImportRow, typed: Typed | undefined): Draft {
  const now = draftOf(row);
  if (!typed) return now;
  const { draft } = typed;
  const base = draftOf(typed.base);
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  // Labels stand at the place of their price, so they go with a changed number of prices.
  const recount = draft.prices.length !== base.prices.length;
  const mine = (key: string) =>
    (recount && key.startsWith("price_label|")) ||
    (draft.texts[key] ?? "") !== (base.texts[key] ?? "");
  const keys = [...new Set([...Object.keys(now.texts), ...Object.keys(draft.texts)])];
  return {
    texts: Object.fromEntries(
      keys
        .map((key) => [key, (mine(key) ? draft : now).texts[key] ?? ""] as const)
        .filter(([key, value]) => value !== "" || key in now.texts),
    ),
    mode: draft.mode === base.mode ? now.mode : draft.mode,
    prices: same(draft.prices, base.prices) ? now.prices : draft.prices,
    category: draft.category === base.category ? now.category : draft.category,
    diet: same(draft.diet, base.diet) ? now.diet : draft.diet,
  };
}

// The menu takes no line breaks, so they become spaces.
const tidy = (value: string) => value.trim().replace(/\s+/g, " ");

// The languages a field is shown in: English, the ticked ones, and any it has a text in.
export function localesOf(
  draft: Draft,
  ticked: string[],
  field: TextEdit["field"],
  position: number,
): MenuLocale[] {
  return MENU_LOCALES.filter(
    (l) => l === "en" || ticked.includes(l) || (draft.texts[textKey(field, position, l)] ?? ""),
  );
}

// The texts that differ from the row's. When the number of prices changes, every label goes
// with them, because the server drops the labels that are not sent.
function changedTexts(row: ImportRow, draft: Draft): TextEdit[] {
  const before = draftOf(row);
  const recount = draft.prices.length !== before.prices.length;
  return Object.entries(draft.texts).flatMap(([key, value]) => {
    const [field, position, locale] = key.split("|") as [TextEdit["field"], string, MenuLocale];
    const at = Number(position);
    const label = field === "price_label";
    // A price without a place on screen, or with a standard label, has no label of its own.
    if (label && (draft.mode === "on_request" || draft.prices[at]?.code !== "")) return [];
    const text = tidy(value);
    const changed = text !== tidy(before.texts[key] ?? "");
    if (!changed && !(label && recount && text !== "")) return [];
    return [{ field, position: at, locale, text }];
  });
}

export type Edit = { body: RowEdit } | { errors: Record<string, string> };

export function editOf(row: ImportRow, draft: Draft, state: "accepted" | "rejected"): Edit {
  const body: RowEdit = { version: row.version, review_state: state };
  if (state === "rejected") return { body };
  const before = draftOf(row);
  const texts = changedTexts(row, draft);
  if (texts.length > 0) body.texts = texts;
  if (row.kind !== "item") return { body };
  if (draft.category === "") return { errors: { category_row_id: "category_missing" } };
  if (draft.category !== before.category) body.category_row_id = draft.category;
  // All empty removes what was there.
  if (JSON.stringify(draft.diet) !== JSON.stringify(before.diet)) {
    const { dietary, jain, vegan, allergens } = draft.diet;
    body.dietary = {
      dietary_class: dietary === "" ? null : dietary,
      jain_friendly: jain,
      vegan,
      allergen_state: allergens.state,
      allergen_codes: allergens.codes,
    };
  }
  const onRequest = draft.mode === "on_request";
  const prices = onRequest ? [] : draft.prices;
  if (draft.mode === before.mode && JSON.stringify(prices) === JSON.stringify(before.prices)) {
    return { body };
  }
  const errors: Record<string, string> = {};
  body.price_mode = draft.mode;
  body.prices = prices.map((price, i) => {
    const amount = parseRupees(price.amount);
    if ("error" in amount) errors[`prices[${i}].amount`] = "amount_invalid";
    return {
      ...(price.code ? { label_code: price.code as "half" } : {}),
      amount_paise: "paise" in amount ? amount.paise : 0,
    };
  });
  return Object.keys(errors).length > 0 ? { errors } : { body };
}

export const nameOf = (row: ImportRow) =>
  (
    row.texts.find((x) => x.field === "name" && x.locale === "en") ??
    row.texts.find((x) => x.field === "name")
  )?.text ?? "";

const inEnglish = (row: ImportRow, field: TextEdit["field"] = "name", position = 0) =>
  row.texts.some((x) => x.field === field && x.position === position && x.locale === "en");

// A price with its own label, and none in English.
const lacksLabel = (row: ImportRow) =>
  (row.prices ?? []).some(
    (p, i) =>
      !p.label_code &&
      !inEnglish(row, "price_label", i) &&
      row.texts.some((x) => x.field === "price_label" && x.position === i),
  );

// What adding the upload to the menu takes, by the server's rule, and how many rows that are
// not rejected stay out.
export function countRows(rows: ImportRow[]) {
  const accepted = (r: ImportRow) => r.review_state === "accepted" && inEnglish(r);
  const sections = new Set(
    rows.filter((r) => r.kind === "category" && accepted(r)).map((r) => r.id),
  );
  const dishes = rows.filter(
    (r) =>
      r.kind === "item" && accepted(r) && sections.has(r.parent_row_id ?? "") && !lacksLabel(r),
  ).length;
  const kept = rows.filter((r) => r.review_state !== "rejected").length;
  return { sections: sections.size, dishes, left: kept - sections.size - dishes };
}
