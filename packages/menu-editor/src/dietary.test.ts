import { describe, expect, it } from "vitest";
import { attributesChanged, dietaryChanged } from "./dietary";
import type { ItemContent } from "./menuApi";

const approved: ItemContent = {
  name_en: "Masala Dosa",
  description_en: null,
  ingredients_en: [],
  portion_en: null,
  dietary_class: "veg",
  jain_friendly: false,
  vegan: false,
  allergen_state: "contains",
  allergen_codes: ["milk", "eggs"],
  offers: [],
  offer_valid_from: null,
  offer_valid_to: null,
  cook_minutes: null,
  spice_level: null,
  serves_min: null,
  serves_max: null,
  calories_kcal: null,
  highlight: null,
  pairs_with: [],
};

describe("dietaryChanged", () => {
  it("is false for the same dietary data, whatever the order of the codes", () => {
    expect(dietaryChanged(approved, { ...approved, allergen_codes: ["eggs", "milk"] })).toBe(false);
    expect(dietaryChanged(approved, { ...approved, description_en: "Crisp" })).toBe(false);
  });

  it("is true when the class, a flag, the allergen state or a code changes", () => {
    expect(dietaryChanged(approved, { ...approved, dietary_class: "egg" })).toBe(true);
    expect(dietaryChanged(approved, { ...approved, jain_friendly: true })).toBe(true);
    expect(dietaryChanged(approved, { ...approved, allergen_state: "none_confirmed" })).toBe(true);
    expect(dietaryChanged(approved, { ...approved, allergen_codes: ["milk"] })).toBe(true);
  });

  it("compares a first revision with empty content", () => {
    expect(dietaryChanged(undefined, { name_en: "Tea" })).toBe(false);
    expect(dietaryChanged(undefined, { name_en: "Tea", jain_friendly: true })).toBe(true);
    expect(attributesChanged(undefined, { name_en: "Tea", vegan: true })).toBe(true);
    expect(attributesChanged(approved, { ...approved, dietary_class: "egg" })).toBe(false);
  });
});
