import type { components } from "@menuly/api-client";
import { formatRupees } from "@menuly/approvals";
import { useLocale, useT } from "@menuly/i18n";
import { inLocale } from "./names";

export interface CartLine {
  key: string;
  itemId: string;
  priceId?: string;
  // The price typed for a dish whose price is on request.
  typed?: number;
  name: string;
  unitPaise: number;
  quantity: number;
  // How many of them to pack.
  pack: number;
  requests: string[];
  note: string;
}

// The lines as the server takes them: what is to pack is a line of its own.
export function lineBodies(lines: CartLine[]): components["schemas"]["StaffOrderLine"][] {
  return lines.flatMap((l) => {
    const body = {
      item_id: l.itemId,
      ...(l.priceId ? { price_entry_id: l.priceId } : {}),
      ...(l.typed ? { typed_price_paise: l.typed } : {}),
      ...(l.requests.length > 0 ? { request_codes: l.requests } : {}),
      ...(l.note.trim() ? { note: l.note.trim() } : {}),
    };
    return [
      ...(l.quantity > l.pack ? [{ ...body, quantity: l.quantity - l.pack }] : []),
      ...(l.pack > 0 ? [{ ...body, quantity: l.pack, takeaway: true }] : []),
    ];
  });
}

export function CartLines({
  menu,
  lines,
  onChange,
}: {
  menu: components["schemas"]["OrderMenu"];
  lines: CartLine[];
  onChange: (lines: CartLine[]) => void;
}) {
  const t = useT();
  const { locale } = useLocale();
  const set = (key: string, next: Partial<CartLine>) =>
    onChange(lines.map((l) => (l.key === key ? { ...l, ...next } : l)));
  const count = (l: CartLine, by: number) => {
    const quantity = l.quantity + by;
    if (quantity < 1) onChange(lines.filter((x) => x.key !== l.key));
    else set(l.key, { quantity: Math.min(50, quantity), pack: Math.min(l.pack, quantity) });
  };
  return (
    <ul className="ordering-cards">
      {lines.map((l) => (
        <li key={l.key} className="ordering-card">
          <div className="ordering-dish">
            <span className="ordering-dish-name">
              {l.quantity} × {l.name}
            </span>
            <span>{formatRupees(l.unitPaise * l.quantity)}</span>
          </div>
          <div className="ordering-actions">
            <button
              type="button"
              aria-label={t("ordering.take.less", { dish: l.name })}
              onClick={() => count(l, -1)}
            >
              −
            </button>
            <button
              type="button"
              aria-label={t("ordering.take.more", { dish: l.name })}
              onClick={() => count(l, 1)}
            >
              +
            </button>
            <label className="ordering-pack">
              {t("ordering.to_pack")}
              <select
                aria-label={t("ordering.to_pack_of", { dish: l.name })}
                value={l.pack}
                onChange={(e) => set(l.key, { pack: Number(e.target.value) })}
              >
                {Array.from({ length: l.quantity + 1 }, (_, n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {menu.cooking_requests.length > 0 ? (
            <fieldset className="ordering-choices">
              <legend>{t("ordering.take.requests", { dish: l.name })}</legend>
              {menu.cooking_requests.map((r) => (
                <label key={r.code}>
                  <input
                    type="checkbox"
                    checked={l.requests.includes(r.code)}
                    onChange={(e) =>
                      set(l.key, {
                        requests: e.target.checked
                          ? [...l.requests, r.code]
                          : l.requests.filter((c) => c !== r.code),
                      })
                    }
                  />
                  {inLocale(r.names, locale)}
                </label>
              ))}
            </fieldset>
          ) : null}
          <label className="ordering-field">
            {t("ordering.take.note_for", { dish: l.name })}
            <input
              value={l.note}
              maxLength={200}
              onChange={(e) => set(l.key, { note: e.target.value })}
            />
          </label>
        </li>
      ))}
    </ul>
  );
}
