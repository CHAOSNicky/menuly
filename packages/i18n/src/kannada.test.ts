import { describe, expect, it } from "vitest";
import { en } from "./en";
import { kn } from "./kn";

// Brand and format strings that read the same in both languages (emails are English
// only, D-103, so there is no Kannada email test).
const sameInBothLanguages = new Set<string>(["Menuly"]);

const entries = Object.keys(en) as (keyof typeof en)[];
const placeholders = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();

describe("Kannada strings", () => {
  it("every Kannada value differs from its English value", () => {
    const same = entries.filter((k) => !sameInBothLanguages.has(en[k]) && kn[k] === en[k]);
    expect(same).toEqual([]);
  });

  it("every Kannada value is written in Kannada script", () => {
    const missing = entries.filter((k) => !sameInBothLanguages.has(en[k]) && !/[ಀ-೿]/.test(kn[k]));
    expect(missing).toEqual([]);
  });

  it("every key has no extra or missing Kannada key", () => {
    expect(Object.keys(kn).sort()).toEqual([...entries].sort());
  });

  it("placeholders match the English value", () => {
    const wrong = entries.filter((k) => placeholders(kn[k]).join() !== placeholders(en[k]).join());
    expect(wrong).toEqual([]);
  });

  it("no Kannada letter follows a placeholder directly", () => {
    const suffixed = entries.filter((k) => /\}[ಀ-೿]/.test(kn[k]));
    expect(suffixed).toEqual([]);
  });
});
