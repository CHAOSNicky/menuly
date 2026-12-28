import { describe, expect, it } from "vitest";
import { strings, t } from "./strings";

const scripts = { kn: /[ಀ-೿]/, hi: /[ऀ-ॿ]/, ta: /[஀-௿]/ };
const keys = Object.keys(strings.en) as (keyof typeof strings.en)[];
const placeholders = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();

describe.each(["kn", "hi", "ta"] as const)("%s words of the menu", (locale) => {
  it("has every key and no other", () => {
    expect(Object.keys(strings[locale]).sort()).toEqual([...keys].sort());
  });

  it("is written in its own script", () => {
    expect(keys.filter((k) => !scripts[locale].test(strings[locale][k]))).toEqual([]);
  });

  it("keeps the placeholders and puts no letter of its script after one", () => {
    const suffixed = new RegExp(`\\}\\s?${scripts[locale].source}`);
    for (const key of keys) {
      expect(placeholders(strings[locale][key]), key).toEqual(placeholders(strings.en[key]));
      expect(suffixed.test(strings[locale][key]), key).toBe(false);
    }
  });
});

it("fills the placeholders", () => {
  expect(t("en", "offerPrice", { offer: "₹249", usual: "₹299" })).toBe(
    "Offer price ₹249, usual price ₹299",
  );
});
