import { describe, expect, it } from "vitest";
import { FOUR_LANGUAGE_AREAS } from "./areas";
import { en } from "./en";
import { kn } from "./kn";

type Texts = Record<string, string>;

const files = import.meta.glob<Record<string, Texts>>("./{en,kn,hi,ta}/*.ts", { eager: true });

// byLanguage[language][area] is what ./<language>/<area>.ts exports.
const byLanguage: Record<string, Record<string, Texts>> = { en: {}, kn: {}, hi: {}, ta: {} };
for (const [path, module] of Object.entries(files)) {
  const [, language = "", area = ""] = path.match(/^\.\/(\w+)\/(\w+)\.ts$/) ?? [];
  (byLanguage[language] as Record<string, Texts>)[area] = Object.values(module)[0] as Texts;
}
const areasOf = (language: string) => byLanguage[language] as Record<string, Texts>;
const textsOf = (language: string, area: string) => areasOf(language)[area] ?? {};

const sameInEveryLanguage = new Set(["Menuly"]);
const scripts = { hi: /[\u0900-\u097F]/, ta: /[\u0B80-\u0BFF]/ };
const placeholders = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join();
const keys = (texts: Texts) => Object.keys(texts).sort();

describe("text areas", () => {
  it.each([
    ["en", en],
    ["kn", kn],
  ])("%s is exactly the merge of its areas", (language, merged) => {
    const fromAreas = Object.values(areasOf(language)).flatMap((texts) => Object.keys(texts));
    expect(fromAreas.length).toBeGreaterThan(0);
    expect(fromAreas.sort()).toEqual(keys(merged));
  });

  it("no key is defined in two areas", () => {
    const misplaced = Object.entries(byLanguage).flatMap(([language, areas]) =>
      Object.entries(areas).flatMap(([area, texts]) =>
        Object.keys(texts)
          .filter((key) => !key.startsWith(`${area}.`))
          .map((key) => `${language}/${area}: ${key}`),
      ),
    );
    expect(misplaced).toEqual([]);
  });

  it("every area listed in FOUR_LANGUAGE_AREAS has the same keys in en, kn, hi and ta", () => {
    for (const area of FOUR_LANGUAGE_AREAS) {
      const english = keys(textsOf("en", area));
      expect(english.length, area).toBeGreaterThan(0);
      for (const language of ["kn", "hi", "ta"]) {
        expect(keys(textsOf(language, area)), `${language}/${area}`).toEqual(english);
      }
    }
  });

  it("every Hindi or Tamil file belongs to a listed area", () => {
    const unlisted = [...Object.keys(areasOf("hi")), ...Object.keys(areasOf("ta"))].filter(
      (area) => !FOUR_LANGUAGE_AREAS.includes(area),
    );
    expect(unlisted).toEqual([]);
  });

  it("Hindi values are in Devanagari and Tamil values in Tamil script", () => {
    const wrong = (["hi", "ta"] as const).flatMap((language) =>
      FOUR_LANGUAGE_AREAS.flatMap((area) =>
        Object.entries(textsOf(language, area))
          .filter(([, value]) => !sameInEveryLanguage.has(value) && !scripts[language].test(value))
          .map(([key]) => `${language}: ${key}`),
      ),
    );
    expect(wrong).toEqual([]);
    expect(scripts.hi.test("भाषा") && !scripts.hi.test("மொழி")).toBe(true);
    expect(scripts.ta.test("மொழி") && !scripts.ta.test("भाषा")).toBe(true);
  });

  it("placeholders match the English value", () => {
    const wrong = FOUR_LANGUAGE_AREAS.flatMap((area) =>
      ["kn", "hi", "ta"].flatMap((language) =>
        Object.entries(textsOf(language, area))
          .filter(
            ([key, value]) => placeholders(value) !== placeholders(textsOf("en", area)[key] ?? ""),
          )
          .map(([key]) => `${language}: ${key}`),
      ),
    );
    expect(wrong).toEqual([]);
  });
});
