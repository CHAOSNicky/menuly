import { describe, expect, it } from "vitest";
import { en } from "./en";
import { hi } from "./hi";
import { kn } from "./kn";
import { ta } from "./ta";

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
// Every area English has; a new one fails these tests until it has its other three files.
const allAreas = Object.keys(areasOf("en"));

describe("text areas", () => {
  it.each([
    ["en", en],
    ["kn", kn],
    ["hi", hi],
    ["ta", ta],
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

  it("every area has the same keys in en, kn, hi and ta", () => {
    expect(allAreas.length).toBeGreaterThan(0);
    for (const area of allAreas) {
      const english = keys(textsOf("en", area));
      expect(english.length, area).toBeGreaterThan(0);
      for (const language of ["kn", "hi", "ta"]) {
        expect(keys(textsOf(language, area)), `${language}/${area}`).toEqual(english);
      }
    }
  });

  it("no Kannada, Hindi or Tamil file is without an English one", () => {
    const extra = ["kn", "hi", "ta"].flatMap((language) =>
      Object.keys(areasOf(language)).filter((area) => !allAreas.includes(area)),
    );
    expect(extra).toEqual([]);
  });

  it("Hindi values are in Devanagari and Tamil values in Tamil script", () => {
    const wrong = (["hi", "ta"] as const).flatMap((language) =>
      allAreas.flatMap((area) =>
        Object.entries(textsOf(language, area))
          .filter(([, value]) => !sameInEveryLanguage.has(value) && !scripts[language].test(value))
          .map(([key]) => `${language}: ${key}`),
      ),
    );
    expect(wrong).toEqual([]);
    expect(scripts.hi.test("भाषा") && !scripts.hi.test("மொழி")).toBe(true);
    expect(scripts.ta.test("மொழி") && !scripts.ta.test("भाषा")).toBe(true);
  });

  // A case suffix glued to a placeholder breaks for any value. Hindi allows a
  // separate postposition after a space, but no letter directly after.
  const suffix = {
    kn: /\}\s?[\u0C80-\u0CFF]/,
    hi: /\}[\u0900-\u0963\u0966-\u097F]/,
    ta: /\}\s?[\u0B80-\u0BFF]/,
  };

  it("no letter follows a placeholder", () => {
    const wrong = allAreas.flatMap((area) =>
      (["kn", "hi", "ta"] as const).flatMap((language) =>
        Object.entries(textsOf(language, area))
          .filter(([, value]) => suffix[language].test(value))
          .map(([key]) => `${language}: ${key}`),
      ),
    );
    expect(wrong).toEqual([]);
    expect(suffix.ta.test("{language} க்கு") && suffix.hi.test("{n}में")).toBe(true);
    expect(suffix.hi.test("{name} को")).toBe(false);
    // The full stop (danda) is punctuation, not a letter.
    expect(suffix.hi.test("{n}।")).toBe(false);
  });

  it("placeholders match the English value", () => {
    const wrong = allAreas.flatMap((area) =>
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
