import { describe, expect, it } from "vitest";
import { dish, fixture, picture } from "./fixture";
import { find, pairsOf, say, slidesOf } from "./view";
import type { DishView, MenuView } from "./types";

const menu = (...dishes: DishView[]): MenuView => ({
  ...fixture,
  categories: [{ id: "all", name: { en: "All" }, dishes }],
});
const ids = (list: { id: string }[]) => list.map((d) => d.id);
const shown = (categories: MenuView["categories"]) => categories.flatMap((c) => ids(c.dishes));

describe("say", () => {
  it("gives the language, and English where it is missing", () => {
    const words = { en: "Dosa", kn: "ದೋಸೆ", hi: "" };
    expect(say(words, "kn")).toEqual({ text: "ದೋಸೆ", lang: "kn" });
    expect(say(words, "ta")).toEqual({ text: "Dosa", lang: "en" });
    expect(say(words, "hi")).toEqual({ text: "Dosa", lang: "en" });
  });
});

describe("slidesOf", () => {
  const offer = dish("offer", "Offer", {
    photo: picture(),
    prices: [{ id: "p", paise: 200, offerPaise: 100 }],
  });
  const best = dish("best", "Best", { photo: picture(), highlight: "bestseller" });
  const top = dish("top", "Top", { photo: picture(), highlight: "top_pick" });

  it("is offers, then best sellers, then top picks", () => {
    expect(ids(slidesOf(menu(top, best, offer)))).toEqual(["offer", "best", "top"]);
  });

  it("takes a dish once", () => {
    const both = { ...offer, id: "both", highlight: "bestseller" as const };
    expect(ids(slidesOf(menu(both, top)))).toEqual(["both", "top"]);
  });

  it("takes at most six", () => {
    const many = Array.from({ length: 9 }, (_, i) => ({ ...best, id: `b${i}` }));
    expect(slidesOf(menu(...many))).toHaveLength(6);
  });

  it("leaves out a dish without a photo or that is sold out", () => {
    const bare = dish("bare", "Bare", { highlight: "bestseller" });
    const gone = { ...best, id: "gone", available: false };
    expect(slidesOf(menu(bare, gone))).toEqual([]);
  });

  it("leaves out a dish with no offer and no mark", () => {
    expect(slidesOf(menu(dish("plain", "Plain", { photo: picture() })))).toEqual([]);
  });
});

describe("find", () => {
  const all = { query: "", vegOnly: false };

  it("finds by part of the English name", () => {
    expect(shown(find(fixture, { ...all, query: "dosa" }, "en"))).toEqual(["dosa"]);
  });

  it("finds in the language on screen and in English", () => {
    expect(shown(find(fixture, { ...all, query: "ದೋಸೆ" }, "kn"))).toEqual(["dosa"]);
    expect(shown(find(fixture, { ...all, query: "Masala" }, "kn"))).toEqual(["dosa"]);
    expect(shown(find(fixture, { ...all, query: "ದೋಸೆ" }, "en"))).toEqual([]);
  });

  it("ignores case, accents and spaces around", () => {
    expect(shown(find(fixture, { ...all, query: "  CAFE " }, "en"))).toEqual(["coffee"]);
  });

  it("keeps the vowel signs of Indian scripts", () => {
    expect(shown(find(fixture, { ...all, query: "ದಸ" }, "kn"))).toEqual([]);
  });

  it("veg only leaves out egg and unconfirmed dishes", () => {
    const view = menu(
      dish("veg", "Veg"),
      dish("egg", "Egg", { diet: "egg" }),
      dish("meat", "Meat", { diet: "non_veg" }),
      dish("unknown", "Unknown", { diet: null }),
    );
    expect(shown(find(view, { query: "", vegOnly: true }, "en"))).toEqual(["veg"]);
  });

  it("keeps one category and drops empty ones", () => {
    expect(find(fixture, { ...all, category: "drinks" }, "en").map((c) => c.id)).toEqual([
      "drinks",
    ]);
    expect(find(fixture, { ...all, query: "coffee" }, "en").map((c) => c.id)).toEqual(["drinks"]);
  });
});

describe("pairsOf", () => {
  it("gives the paired dishes and leaves out one that is not in the menu", () => {
    const a = dish("a", "A", { pairsWith: ["gone", "b"] });
    expect(ids(pairsOf(menu(a, dish("b", "B")), a))).toEqual(["b"]);
  });
});
