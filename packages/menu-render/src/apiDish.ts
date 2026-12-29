import type { components } from "@menuly/api-client";
import type { DishView, Picture, Words } from "./types";

type PublicDish = components["schemas"]["PublicDish"];
type PublicPrice = components["schemas"]["PublicPrice"];

// A dish as the API gives it, in the public answer or a preview; the two name
// their pictures and price labels differently.
export type ApiDish<Photo, Label> = Omit<PublicDish, "photo" | "prices"> & {
  photo: Photo | null;
  prices: (Omit<PublicPrice, "label"> & { label: Label | null })[];
};

export function dishView<Photo, Label>(
  dish: ApiDish<Photo, Label>,
  pictureOf: (photo: Photo) => Picture,
  labelOf: (label: Label) => Words | undefined,
): DishView {
  const serves = dish.serves_min ?? dish.serves_max;
  return {
    id: dish.id,
    name: dish.names,
    ...(dish.descriptions ? { description: dish.descriptions } : {}),
    ingredients: dish.ingredients,
    ...(dish.portions ? { portion: dish.portions } : {}),
    ...(dish.photo !== null ? { photo: pictureOf(dish.photo) } : {}),
    available: dish.available,
    diet: dish.dietary_class,
    jain: dish.jain_friendly,
    vegan: dish.vegan,
    allergens: { state: dish.allergen_state, codes: dish.allergen_codes },
    prices: dish.prices.map((p) => {
      const label = p.label === null ? undefined : labelOf(p.label);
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

// The diet marks of a view: the dietary words, with those of "Jain" and "Vegan".
export function dietWords(
  dietary: Record<string, Words> | undefined,
  attribute: Record<string, Words> | undefined,
): Record<string, Words> {
  const diet = { ...dietary };
  if (attribute?.["jain_friendly"]) diet["jain"] = attribute["jain_friendly"];
  if (attribute?.["vegan"]) diet["vegan"] = attribute["vegan"];
  return diet;
}
