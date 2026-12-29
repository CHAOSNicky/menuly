import type { components } from "@menuly/api-client";
import type { DishView, MenuView, Picture, Words } from "./types";

// The public answer of a live menu, as a diner's page receives it.
export type PublicMenu = components["schemas"]["PublicMenu"];
type Dish = components["schemas"]["PublicDish"];
type PublicPicture = components["schemas"]["PublicPicture"];

// The public files of a picture, at each of its widths; the widest is the one a
// browser without a choice shows.
function picture(of: PublicPicture): Picture {
  const file = (width: number, type: string) => `/media/${of.name}-${width}.${type}`;
  const set = (type: string) => of.widths.map((w) => `${file(w, type)} ${w}w`).join(", ");
  return {
    src: file(of.width, "jpg"),
    srcSet: set("jpg"),
    webpSrcSet: set("webp"),
    width: of.width,
    height: of.height,
  };
}

function dishView(dish: Dish, labels: Record<string, Words>): DishView {
  const serves = dish.serves_min ?? dish.serves_max;
  return {
    id: dish.id,
    name: dish.names,
    ...(dish.descriptions ? { description: dish.descriptions } : {}),
    ingredients: dish.ingredients,
    ...(dish.portions ? { portion: dish.portions } : {}),
    ...(dish.photo ? { photo: picture(dish.photo) } : {}),
    available: dish.available,
    diet: dish.dietary_class,
    jain: dish.jain_friendly,
    vegan: dish.vegan,
    allergens: { state: dish.allergen_state, codes: dish.allergen_codes },
    prices: dish.prices.map((p) => {
      const label = p.label === null ? undefined : labels[p.label];
      return {
        id: p.id,
        ...(label ? { label } : {}),
        paise: p.amount_paise,
        ...(p.offer_paise !== null ? { offerPaise: p.offer_paise } : {}),
      };
    }),
    ...(dish.cook_minutes !== null ? { cookMinutes: dish.cook_minutes } : {}),
    ...(dish.spice_level !== null ? { spice: dish.spice_level as 1 | 2 | 3 | 4 | 5 } : {}),
    ...(serves !== null ? { serves: [serves, dish.serves_max ?? serves] as [number, number] } : {}),
    ...(dish.calories_kcal !== null ? { kcal: dish.calories_kcal } : {}),
    ...(dish.highlight ? { highlight: dish.highlight } : {}),
    pairsWith: dish.pairs_with,
  };
}

/**
 * The public answer as a design draws it. `locale` is the language the answer was
 * asked in; its words are in the answer beside the English ones, and the design
 * picks them when it draws.
 */
export function fromDocument(
  doc: PublicMenu,
  // eslint-disable-next-line @typescript-eslint/no-unused-vars -- part of the interface: the answer is already in this language
  locale: string,
): MenuView {
  const place = [doc.locality, doc.city].filter(Boolean).join(", ");
  const attribute = doc.words.dietary_attribute;
  const diet: Record<string, Words> = { ...doc.words.dietary };
  if (attribute["jain_friendly"]) diet["jain"] = attribute["jain_friendly"];
  if (attribute["vegan"]) diet["vegan"] = attribute["vegan"];
  return {
    template: doc.template,
    name: doc.name,
    ...(doc.slogan ? { slogan: doc.slogan } : {}),
    ...(doc.description ? { description: doc.description } : {}),
    ...(place ? { place } : {}),
    ...(doc.logo ? { logo: picture(doc.logo) } : {}),
    ...(doc.cover ? { cover: picture(doc.cover) } : {}),
    ...(doc.main_colour ? { mainColour: doc.main_colour } : {}),
    ...(doc.accent_colour ? { accentColour: doc.accent_colour } : {}),
    effects: doc.effects,
    ...(doc.google_rating && doc.google_reviews > 0
      ? { google: { rating: doc.google_rating, reviews: doc.google_reviews } }
      : {}),
    languages: doc.languages,
    taxDisplay: doc.tax_display,
    categories: doc.categories.map((c) => ({
      id: c.id,
      name: c.names,
      dishes: c.dishes.map((d) => dishView(d, doc.price_labels)),
    })),
    words: { diet, allergens: doc.words.allergen },
  };
}
