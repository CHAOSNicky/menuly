import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { ItemContent, ReviewPriceEntry } from "./approvalsApi";
import { formatIst, formatRupees } from "./format";
import { DETAIL_ROWS, detailRowOf, detailValue } from "./dishDetails";
import type { DetailRow } from "./dishDetails";

const ALL_FIELDS: string[] = [
  "name_en",
  "description_en",
  "ingredients_en",
  "portion_en",
  "dietary_class",
  "jain_friendly",
  "vegan",
  "allergen_state",
  "offers",
];

// The rows of the diff: the form's fields, with the allergen state and codes in one row and
// the offers and their dates in one row.
type Row =
  | "name_en"
  | "description_en"
  | "ingredients_en"
  | "portion_en"
  | "dietary_class"
  | "jain_friendly"
  | "vegan"
  | "allergens"
  | "offers"
  | DetailRow;

function rowsOf(changed: string[]): Row[] {
  const set = new Set<string>(changed);
  const rows: Row[] = [];
  for (const field of ALL_FIELDS) {
    if (field === "allergen_state") {
      if (set.has("allergen_state") || set.has("allergen_codes")) rows.push("allergens");
    } else if (field === "offers") {
      if (set.has("offers") || set.has("offer_valid_from") || set.has("offer_valid_to")) {
        rows.push("offers");
      }
    } else if (set.has(field)) rows.push(field as Row);
  }
  const details = new Set(changed.map(detailRowOf));
  return [...rows, ...DETAIL_ROWS.filter((row) => details.has(row))];
}

const isDetail = (row: Row): row is DetailRow => (DETAIL_ROWS as string[]).includes(row);

// What an item's content looks like to the person who decides on it: the fields that changed
// (every field for a new item), the approved value beside the proposed one. An allergen state
// of `not_provided` is shown as "not provided", never as "none" (D-16).
export function RevisionDiff({
  approved,
  revision,
  changedFields,
  entries,
  dishNames,
}: {
  approved: ItemContent | null;
  revision: ItemContent;
  changedFields: string[];
  entries: ReviewPriceEntry[];
  // The names of the dishes "Pairs well with" may point to, by ID.
  dishNames?: ReadonlyMap<string, string>;
}) {
  const t = useT();
  const { locale } = useLocale();
  const empty = t("review.empty_value");
  const yesNo = (v: boolean) => t(v ? "review.yes" : "review.no");

  const entryLabel = (entry: ReviewPriceEntry, index: number): string =>
    entry.label_code
      ? t(`label.${entry.label_code}` as MessageKey)
      : (entry.label_custom ?? t("offers.entry", { n: String(index + 1) }));

  function offers(c: ItemContent): string[] {
    const lines = c.offers.map((o) => {
      const index = entries.findIndex((e) => e.id === o.price_entry_id);
      const entry = entries[index];
      const label = entry ? entryLabel(entry, index) : "";
      const to = formatRupees(o.amount_paise);
      const line = entry
        ? t("review.offer.change", { label, from: formatRupees(entry.amount_paise), to })
        : to;
      const dates = [
        c.offer_valid_from
          ? t("review.offer.from", { date: formatIst(c.offer_valid_from, locale) })
          : "",
        c.offer_valid_to
          ? t("review.offer.until", { date: formatIst(c.offer_valid_to, locale) })
          : "",
      ].filter((s) => s !== "");
      return dates.length > 0 ? `${line}, ${dates.join(" ")}` : line;
    });
    return lines.length > 0 ? lines : [t("review.offer.none")];
  }

  function allergens(c: ItemContent): string[] {
    const state = t(`allergen.state.${c.allergen_state}` as MessageKey);
    return c.allergen_state === "contains"
      ? [state, ...c.allergen_codes.map((code) => t(`allergen.${code}` as MessageKey))]
      : [state];
  }

  function values(row: Row, c: ItemContent): string[] {
    if (isDetail(row)) return [detailValue(row, c, t, (id) => dishNames?.get(id)) ?? empty];
    switch (row) {
      case "name_en":
      case "description_en":
      case "portion_en":
        return c[row] ? [c[row]] : [empty];
      case "ingredients_en":
        return c.ingredients_en.length > 0 ? [c.ingredients_en.join(", ")] : [empty];
      case "dietary_class":
        return [
          c.dietary_class ? t(`dietary.${c.dietary_class}` as MessageKey) : t("item.dietary.none"),
        ];
      case "jain_friendly":
        return [yesNo(c.jain_friendly)];
      case "vegan":
        return [yesNo(c.vegan)];
      case "allergens":
        return allergens(c);
      case "offers":
        return offers(c);
    }
  }

  const label = (row: Row) => t(`review.field.${row}` as MessageKey);
  // A new item shows every field; an edited one only what changed.
  const rows =
    approved === null
      ? [
          ...ALL_FIELDS.map((f) => (f === "allergen_state" ? "allergens" : f) as Row),
          ...DETAIL_ROWS.filter((row) => detailValue(row, revision, t, () => "") !== null),
        ]
      : rowsOf(changedFields);

  return (
    <div className="review-diff">
      {approved === null ? <p className="menu-badge">{t("review.new_item")}</p> : null}
      <dl className="menu-content-view">
        {rows.map((row) => (
          <div key={row} className="review-diff-row">
            <dt>{label(row)}</dt>
            {approved !== null ? (
              <dd className="review-was">
                <span className="auth-hint">{t("review.approved_value")}: </span>
                {values(row, approved).map((v, i) => (
                  <span key={i} className="review-value">
                    {v}
                  </span>
                ))}
              </dd>
            ) : null}
            <dd>
              {approved !== null ? (
                <span className="auth-hint">{t("review.proposed_value")}: </span>
              ) : null}
              {values(row, revision).map((v, i) => (
                <span key={i} className="review-value">
                  {v}
                </span>
              ))}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
