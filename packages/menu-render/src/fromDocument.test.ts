import { describe, expect, it } from "vitest";
import { fromDocument } from "./fromDocument";
import type { PublicMenu } from "./fromDocument";

const picture = { name: "a".repeat(32), widths: [320, 640], width: 640, height: 480 };

const doc: PublicMenu = {
  state: "live",
  template: "blossom",
  main_colour: "#112233",
  accent_colour: "",
  effects: true,
  logo: null,
  cover: picture,
  google_rating: "4.6",
  google_reviews: 12,
  name: { en: "Idli House", kn: "ಇಡ್ಲಿ ಮನೆ" },
  slogan: null,
  description: { en: "Home food." },
  languages: ["en", "kn"],
  locality: "Salem Road",
  city: "Namakkal",
  tax_display: "inclusive",
  categories: [
    {
      id: "c1",
      names: { en: "Tiffin" },
      dishes: [
        {
          id: "d1",
          names: { en: "Masala Dosa" },
          descriptions: null,
          portions: { en: "1 piece" },
          ingredients: [{ en: "Rice" }],
          photo: picture,
          available: false,
          dietary_class: "veg",
          jain_friendly: true,
          vegan: false,
          allergen_state: "contains",
          allergen_codes: ["milk"],
          prices: [
            { id: "p1", label: "Half", amount_paise: 9000, offer_paise: 8000 },
            { id: "p2", label: null, amount_paise: 12000, offer_paise: null },
          ],
          cook_minutes: 15,
          spice_level: 2,
          serves_min: null,
          serves_max: 2,
          calories_kcal: null,
          highlight: "bestseller",
          pairs_with: ["d2"],
        },
      ],
    },
  ],
  price_labels: { Half: { en: "Half", kn: "ಅರ್ಧ" } },
  words: {
    dietary: { veg: { en: "Veg" } },
    dietary_attribute: { jain_friendly: { en: "Jain" } },
    allergen: { milk: { en: "Milk" } },
  },
};

const files = `/media/${picture.name}`;
const drawn = {
  src: `${files}-640.jpg`,
  srcSet: `${files}-320.jpg 320w, ${files}-640.jpg 640w`,
  webpSrcSet: `${files}-320.webp 320w, ${files}-640.webp 640w`,
  width: 640,
  height: 480,
};

describe("fromDocument", () => {
  it("draws the public answer as a view", () => {
    expect(fromDocument(doc, "en")).toEqual({
      template: "blossom",
      name: doc.name,
      description: { en: "Home food." },
      place: "Salem Road, Namakkal",
      cover: drawn,
      mainColour: "#112233",
      effects: true,
      google: { rating: "4.6", reviews: 12 },
      languages: ["en", "kn"],
      taxDisplay: "inclusive",
      categories: [
        {
          id: "c1",
          name: { en: "Tiffin" },
          dishes: [
            {
              id: "d1",
              name: { en: "Masala Dosa" },
              ingredients: [{ en: "Rice" }],
              portion: { en: "1 piece" },
              photo: drawn,
              available: false,
              diet: "veg",
              jain: true,
              vegan: false,
              allergens: { state: "contains", codes: ["milk"] },
              prices: [
                { id: "p1", label: { en: "Half", kn: "ಅರ್ಧ" }, paise: 9000, offerPaise: 8000 },
                { id: "p2", paise: 12000 },
              ],
              cookMinutes: 15,
              spice: 2,
              serves: [2, 2],
              highlight: "bestseller",
              pairsWith: ["d2"],
            },
          ],
        },
      ],
      words: {
        diet: { veg: { en: "Veg" }, jain: { en: "Jain" } },
        allergens: { milk: { en: "Milk" } },
      },
    });
  });
});
