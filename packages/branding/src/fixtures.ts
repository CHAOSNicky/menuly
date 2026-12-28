import type { components } from "@menuly/api-client";

// What the preview and the branding answers look like. Values are placeholders.
export const rid = "00000000-0000-0000-0000-0000000000a1";
export const base = `/api/restaurants/${rid}`;
export const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;

export function previewBody(
  over: Partial<components["schemas"]["MenuPreview"]> = {},
): components["schemas"]["MenuPreview"] {
  return {
    template: "ember",
    main_colour: "",
    accent_colour: "",
    effects: false,
    logo: null,
    cover: null,
    google_rating: "4.6",
    google_reviews: 120,
    name: { en: "E2E Cafe", kn: "ಇ2ಇ ಕೆಫೆ" },
    slogan: { en: "Hot from the kitchen", kn: "ಅಡುಗೆಮನೆಯಿಂದ ಬಿಸಿ" },
    description: null,
    languages: ["en", "kn"],
    locality: "Salem Road",
    city: "Namakkal",
    tax_display: "inclusive",
    categories: [
      {
        id: id(11),
        names: { en: "Breakfast" },
        dishes: [
          {
            id: id(21),
            names: { en: "Masala Dosa", kn: "ಮಸಾಲೆ ದೋಸೆ" },
            descriptions: { en: "Crisp dosa with potato filling." },
            portions: null,
            ingredients: [{ en: "Rice" }, { en: "Potato" }],
            photo: id(31),
            available: true,
            dietary_class: "veg",
            jain_friendly: true,
            vegan: false,
            allergen_state: "contains",
            allergen_codes: ["milk"],
            prices: [{ id: id(41), label: null, amount_paise: 29900, offer_paise: 24900 }],
            cook_minutes: 15,
            spice_level: 2,
            serves_min: 1,
            serves_max: null,
            calories_kcal: 420,
            highlight: "bestseller",
            pairs_with: [id(22)],
          },
          {
            id: id(22),
            names: { en: "Filter Coffee" },
            descriptions: null,
            portions: null,
            ingredients: [],
            photo: null,
            available: false,
            dietary_class: null,
            jain_friendly: false,
            vegan: false,
            allergen_state: "not_provided",
            allergen_codes: [],
            prices: [],
            cook_minutes: null,
            spice_level: null,
            serves_min: null,
            serves_max: null,
            calories_kcal: null,
            highlight: null,
            pairs_with: [],
          },
        ],
      },
    ],
    words: {
      dietary: { veg: { en: "Vegetarian" } },
      dietary_attribute: { jain_friendly: { en: "Jain-friendly" } },
      allergen: { milk: { en: "Milk" } },
    },
    ...over,
  };
}
