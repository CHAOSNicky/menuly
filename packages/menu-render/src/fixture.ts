import type { DishView, MenuView } from "./types";

// A drawn picture, so tests and the development page need no file.
const drawn = (colour: string) =>
  `data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480"><rect width="640" height="480" fill="${colour}"/><circle cx="320" cy="240" r="150" fill="#fff" opacity=".35"/></svg>`,
  )}`;

export const picture = (colour = "#b5622d") => ({ src: drawn(colour), width: 640, height: 480 });

export function dish(id: string, english: string, over: Partial<DishView> = {}): DishView {
  return {
    id,
    name: { en: english },
    ingredients: [],
    available: true,
    diet: "veg",
    jain: false,
    vegan: false,
    allergens: { state: "not_provided", codes: [] },
    prices: [{ id: `${id}-price`, paise: 9000 }],
    pairsWith: [],
    ...over,
  };
}

export const fixture: MenuView = {
  template: "ember",
  name: { en: "E2E Cafe", kn: "ಇಟುಇ ಕೆಫೆ", hi: "ईटूई कैफ़े", ta: "ஈடூஈ கஃபே" },
  slogan: { en: "Hot from the kitchen", kn: "ಅಡುಗೆಮನೆಯಿಂದ ಬಿಸಿಬಿಸಿ" },
  description: { en: "Home food, cooked to order." },
  place: "Salem Road, Namakkal",
  cover: picture("#6b3f2a"),
  effects: true,
  google: { rating: "4.6", reviews: 2300 },
  languages: ["en", "kn", "hi", "ta"],
  taxDisplay: "inclusive",
  categories: [
    {
      id: "breakfast",
      name: { en: "Breakfast", kn: "ಬೆಳಗಿನ ಉಪಾಹಾರ" },
      dishes: [
        dish("dosa", "Masala Dosa", {
          name: { en: "Masala Dosa", kn: "ಮಸಾಲೆ ದೋಸೆ" },
          description: { en: "Crisp dosa with potato filling." },
          photo: picture(),
          highlight: "bestseller",
          prices: [{ id: "dosa-price", paise: 29900, offerPaise: 24900 }],
          cookMinutes: 15,
          spice: 2,
          serves: [1, 1],
          kcal: 420,
          pairsWith: ["coffee"],
          ingredients: [{ en: "Rice" }, { en: "Potato" }],
          allergens: { state: "contains", codes: ["milk"] },
        }),
        dish("idli", "Idli", { photo: picture("#d9c8a5"), highlight: "top_pick" }),
        dish("omelette", "Omelette", { diet: "egg" }),
      ],
    },
    {
      id: "drinks",
      name: { en: "Drinks" },
      dishes: [dish("coffee", "Café Coffee", { diet: "veg", prices: [] })],
    },
  ],
  words: {
    diet: { veg: { en: "Veg" }, non_veg: { en: "Non-veg" }, egg: { en: "Contains egg" } },
    allergens: { milk: { en: "Milk" } },
  },
};
