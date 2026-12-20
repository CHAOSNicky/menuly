import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { isoToIst } from "@menuly/approvals";
import { useEntryLabel } from "./OfferEditor";
import type { ItemContent, PriceEntry } from "./menuApi";
import { formatRupees } from "./rupees";

// An item's content as read-only text, for a revision that is in review: nobody edits it.
export function ContentView({ content, prices }: { content: ItemContent; prices: PriceEntry[] }) {
  const t = useT();
  const entryLabel = useEntryLabel();
  const none = t("item.dietary.none");
  const row = (label: MessageKey, value: string | null | undefined) =>
    value ? (
      <>
        <dt>{t(label)}</dt>
        <dd>{value}</dd>
      </>
    ) : null;
  const date = (iso: string | null) => isoToIst(iso).replace("T", " ");
  const flags = [content.jain_friendly ? t("item.jain") : "", content.vegan ? t("item.vegan") : ""]
    .filter((s) => s !== "")
    .join(", ");
  return (
    <dl className="menu-content-view">
      {row("item.name", content.name_en)}
      {row("item.description", content.description_en)}
      {row("item.portion", content.portion_en)}
      {row("item.ingredients", content.ingredients_en.join(", "))}
      {row(
        "item.dietary",
        content.dietary_class ? t(`dietary.${content.dietary_class}` as MessageKey) : none,
      )}
      {row("item.dietary_flags", flags)}
      {row(
        "allergen.title",
        [
          t(`allergen.state.${content.allergen_state}` as MessageKey),
          ...content.allergen_codes.map((c) => t(`allergen.${c}` as MessageKey)),
        ].join(", "),
      )}
      {content.offers.length > 0 ? (
        <>
          <dt>{t("view.offers")}</dt>
          <dd>
            <ul>
              {content.offers.map((o) => {
                const index = prices.findIndex((p) => p.id === o.price_entry_id);
                const price = prices[index];
                return (
                  <li key={o.price_entry_id}>
                    {price ? `${entryLabel(price, index)}: ` : ""}
                    {formatRupees(o.amount_paise)}
                  </li>
                );
              })}
            </ul>
          </dd>
        </>
      ) : null}
      {row("offers.from", date(content.offer_valid_from))}
      {row("offers.to", date(content.offer_valid_to))}
    </dl>
  );
}
