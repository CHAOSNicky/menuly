import { formatRupees } from "@menuly/approvals";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { MenuItem } from "./menuApi";

// The prices of an item as one line: "₹60 Half · ₹100 Full".
export function PriceLine({ item }: { item: MenuItem }) {
  const t = useT();
  if (item.price_mode === "on_request") return <span>{t("menu.item.price_on_request")}</span>;
  const text = item.prices
    .map((p) => {
      const label = p.label_code ? t(`label.${p.label_code}` as MessageKey) : p.label_custom;
      return label ? `${formatRupees(p.amount_paise)} ${label}` : formatRupees(p.amount_paise);
    })
    .join(" · ");
  return <span>{text}</span>;
}
