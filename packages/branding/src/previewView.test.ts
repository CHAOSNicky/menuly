import { describe, expect, it } from "vitest";
import { base, id, previewBody } from "./fixtures";
import { formOf, previewView } from "./previewView";

const saved = () => formOf(previewBody());

describe("previewView", () => {
  it("turns the API's menu into what a design draws", () => {
    const view = previewView(previewBody(), base);
    const [dosa, coffee] = view.categories[0]?.dishes ?? [];
    expect(view.place).toBe("Salem Road, Namakkal");
    expect(view.google).toEqual({ rating: "4.6", reviews: 120 });
    expect(view.words.diet).toEqual({
      veg: { en: "Vegetarian" },
      jain: { en: "Jain-friendly" },
    });
    expect(view.words.allergens).toEqual({ milk: { en: "Milk" } });
    expect(dosa).toMatchObject({
      name: { en: "Masala Dosa", kn: "ಮಸಾಲೆ ದೋಸೆ" },
      prices: [{ id: id(41), paise: 29900, offerPaise: 24900 }],
      serves: [1, 1],
      spice: 2,
      highlight: "bestseller",
      pairsWith: [id(22)],
    });
    expect(dosa?.photo?.src).toBe(`${base}/preview/photos/${id(31)}/image?w=640`);
    expect(coffee).toEqual({
      id: id(22),
      name: { en: "Filter Coffee" },
      ingredients: [],
      available: false,
      diet: null,
      jain: false,
      vegan: false,
      allergens: { state: "not_provided", codes: [] },
      prices: [],
      pairsWith: [],
    });
  });

  it("keeps the translations of what was not changed", () => {
    const view = previewView(previewBody(), base, saved());
    expect(view.name).toEqual({ en: "E2E Cafe", kn: "ಇ2ಇ ಕೆಫೆ" });
    expect(view.slogan).toEqual({ en: "Hot from the kitchen", kn: "ಅಡುಗೆಮನೆಯಿಂದ ಬಿಸಿ" });
  });

  it("shows what is not saved yet, in English until it is translated", () => {
    const view = previewView(previewBody(), base, {
      ...saved(),
      display_name: "E2E Bistro",
      slogan: "",
      template: "blossom",
      main_colour: "#3e5c3f",
      effects: true,
      logo: id(51),
      cover: id(52),
      google_rating: "",
      google_reviews: "",
    });
    expect(view).toMatchObject({
      name: { en: "E2E Bistro" },
      template: "blossom",
      mainColour: "#3e5c3f",
      effects: true,
    });
    expect(view.slogan).toBeUndefined();
    expect(view.google).toBeUndefined();
    expect(view.logo?.src).toBe(`${base}/pictures/${id(51)}/image?width=192`);
    expect(view.cover?.src).toBe(`${base}/pictures/${id(52)}/image?width=1280`);
  });
});
