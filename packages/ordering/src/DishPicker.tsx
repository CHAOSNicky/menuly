import { useState } from "react";
import type { components } from "@menuly/api-client";
import { formatRupees } from "@menuly/approvals";
import { useT } from "@menuly/i18n";
import { parseRupees } from "@menuly/menu-editor";
import type { CartLine } from "./Cart";
import { inLocale } from "./names";

type Menu = components["schemas"]["OrderMenu"];
type Dish = components["schemas"]["OrderMenuDish"];

// The published menu's dishes by category, each with a button for every price.
export function DishPicker({
  menu,
  locale,
  onAdd,
}: {
  menu: Menu;
  locale: string;
  onAdd: (line: CartLine) => void;
}) {
  return (
    <>
      {menu.categories.map((c) => (
        <section key={c.id}>
          <h2>{inLocale(c.names, locale)}</h2>
          <ul className="ordering-picker">
            {c.dishes.map((d) => (
              <DishRow key={d.id} dish={d} locale={locale} onAdd={onAdd} />
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

function DishRow({
  dish,
  locale,
  onAdd,
}: {
  dish: Dish;
  locale: string;
  onAdd: (line: CartLine) => void;
}) {
  const t = useT();
  const name = inLocale(dish.names, locale);
  const [typing, setTyping] = useState(false);
  const [price, setPrice] = useState("");
  const [wrong, setWrong] = useState(false);
  const line = (label: string, unitPaise: number, rest: Partial<CartLine>): CartLine => ({
    key: `${dish.id}/${rest.priceId ?? String(unitPaise)}`,
    itemId: dish.id,
    name: label,
    unitPaise,
    quantity: 1,
    pack: 0,
    requests: [],
    note: "",
    ...rest,
  });

  const addTyped = () => {
    const parsed = parseRupees(price);
    if (!("paise" in parsed)) {
      setWrong(true);
      return;
    }
    setTyping(false);
    setPrice("");
    setWrong(false);
    onAdd(line(`${name} (${formatRupees(parsed.paise)})`, parsed.paise, { typed: parsed.paise }));
  };

  return (
    <li>
      <span className="ordering-dish-name">{name}</span>
      {dish.is_available ? null : (
        <span className="menu-badge">{t("ordering.reason.sold_out")}</span>
      )}
      {dish.is_on_request ? (
        <span className="ordering-price">
          <span>{t("ordering.take.on_request")}</span>
          <button
            type="button"
            disabled={!dish.is_available}
            aria-label={t("ordering.take.add_dish", { dish: name })}
            onClick={() => setTyping(true)}
          >
            {t("ordering.take.add")}
          </button>
        </span>
      ) : (
        dish.prices.map((p) => {
          const label = p.label ? `${name} (${inLocale(p.label, locale)})` : name;
          const amount = p.offer_paise ?? p.amount_paise;
          return (
            <span key={p.id} className="ordering-price">
              <span>
                {p.label ? `${inLocale(p.label, locale)} ` : ""}
                {formatRupees(amount)}
              </span>
              <button
                type="button"
                disabled={!dish.is_available}
                aria-label={t("ordering.take.add_dish", { dish: label })}
                onClick={() => onAdd(line(label, amount, { priceId: p.id }))}
              >
                {t("ordering.take.add")}
              </button>
            </span>
          );
        })
      )}
      {typing ? (
        <span className="ordering-typed">
          <label>
            {t("ordering.take.price_of", { dish: name })}
            <input
              value={price}
              inputMode="decimal"
              autoFocus
              onChange={(e) => setPrice(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  addTyped();
                }
              }}
            />
          </label>
          <button type="button" onClick={addTyped}>
            {t("ordering.take.add_to_order")}
          </button>
          {wrong ? (
            <span role="alert" className="auth-error">
              {t("ordering.take.price_wrong")}
            </span>
          ) : null}
        </span>
      ) : null}
    </li>
  );
}
