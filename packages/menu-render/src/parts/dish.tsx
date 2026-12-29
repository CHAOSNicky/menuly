import { t } from "../strings";
import { leadPrice, say } from "../view";
import type { DishView, Locale, MenuView, Slots } from "../types";
import { Price } from "./Price";

// The small pieces of a dish's card that both designs draw.

export type CardProps = {
  view: MenuView;
  locale: Locale;
  slots: Slots | undefined;
  onOpen: (id: string, from: HTMLElement) => void;
  dish: DishView;
};

export const categoryOf = (view: MenuView, dish: DishView) =>
  view.categories.find((c) => c.dishes.some((d) => d.id === dish.id))?.name;

// A dish's name as the way to its page; the design stretches it over the whole card.
export function Name({ dish, locale, onOpen }: Pick<CardProps, "dish" | "locale" | "onOpen">) {
  const name = say(dish.name, locale);
  return (
    <button
      type="button"
      className="mr-open"
      lang={name.lang}
      onClick={(e) => onOpen(dish.id, e.currentTarget)}
    >
      {name.text}
    </button>
  );
}

// The price of a dish on its card, or that it is asked for.
export function From({ dish, locale }: Pick<CardProps, "dish" | "locale">) {
  const price = leadPrice(dish);
  return price ? (
    <Price price={price} locale={locale} />
  ) : (
    <span className="mr-on-request">{t(locale, "onRequest")}</span>
  );
}

export function SoldOut({ dish, locale }: Pick<CardProps, "dish" | "locale">) {
  return dish.available ? null : <span className="mr-sold-out">{t(locale, "soldOut")}</span>;
}

export function Ribbon({ dish, locale }: Pick<CardProps, "dish" | "locale">) {
  if (!dish.highlight) return null;
  return (
    <span className="mr-ribbon">
      {t(locale, dish.highlight === "bestseller" ? "bestseller" : "topPick")}
    </span>
  );
}
