import { describe, expect, it } from "vitest";
import { en } from "./en";
import { hiMenuImport } from "./hi.menuImport";
import { taMenuImport } from "./ta.menuImport";

// The menu reader's texts exist in all four languages (D-139). Hindi and Tamil are
// here until Four languages gives them their dictionaries.
const keys = Object.keys(en)
  .filter((k) => k.startsWith("menuImport."))
  .sort();

describe.each([
  ["Hindi", hiMenuImport as Record<string, string>, /[ऀ-ॿ]/],
  ["Tamil", taMenuImport as Record<string, string>, /[஀-௿]/],
])("%s menu reader strings", (_, strings, script) => {
  it("has every key of the English block and no other", () => {
    expect(keys.length).toBeGreaterThan(0);
    expect(Object.keys(strings).sort()).toEqual(keys);
  });

  it("is written in its own script", () => {
    expect(Object.entries(strings).filter(([, value]) => !script.test(value))).toEqual([]);
  });
});
