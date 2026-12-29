import type { CategoryView, DishView, Locale, MenuView, Words } from "./types";

const MAX_SLIDES = 6;

/** The text in the language on screen, else in English, with the language it is in. */
export function say(words: Words, locale: Locale): { text: string; lang: Locale } {
  const text = words[locale];
  return text ? { text, lang: locale } : { text: words.en, lang: "en" };
}

const dishesOf = (view: MenuView) => view.categories.flatMap((c) => c.dishes);

export const onOffer = (dish: DishView) => dish.prices.some((p) => p.offerPaise !== undefined);

/** The price a card shows: the one on offer, else the first. */
export const leadPrice = (dish: DishView) =>
  dish.prices.find((p) => p.offerPaise !== undefined) ?? dish.prices[0];

/** The dishes of the slides at the top: offers, then best sellers, then top picks. */
export function slidesOf(view: MenuView): DishView[] {
  const shown = dishesOf(view).filter((d) => d.available && d.photo);
  const ordered = [
    ...shown.filter(onOffer),
    ...shown.filter((d) => d.highlight === "bestseller"),
    ...shown.filter((d) => d.highlight === "top_pick"),
  ];
  return [...new Set(ordered)].slice(0, MAX_SLIDES);
}

// Case and Latin accents are ignored. The signs of Indian scripts lie outside this range.
const plain = (text: string) =>
  text
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .normalize("NFC")
    .toLocaleLowerCase("en");

/** The categories and dishes that pass the search and the filters; empty categories are dropped. */
export function find(
  view: MenuView,
  filter: { category?: string; query: string; vegOnly: boolean },
  locale: Locale,
): CategoryView[] {
  const query = plain(filter.query.trim());
  const passes = (d: DishView) =>
    (!filter.vegOnly || d.diet === "veg") &&
    (query === "" || [say(d.name, locale).text, d.name.en].some((n) => plain(n).includes(query)));
  return view.categories
    .filter((c) => filter.category === undefined || c.id === filter.category)
    .map((c) => ({ ...c, dishes: c.dishes.filter(passes) }))
    .filter((c) => c.dishes.length > 0);
}

/** The "Pairs well with" dishes that are in the menu. */
export function pairsOf(view: MenuView, dish: DishView): DishView[] {
  const byId = new Map(dishesOf(view).map((d) => [d.id, d]));
  return dish.pairsWith.flatMap((id) => byId.get(id) ?? []);
}
