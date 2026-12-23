import { describe, expect, it } from "vitest";
import { formatIst } from "./format";

describe("formatIst", () => {
  it.each([
    ["hi", /[ऀ-ॿ]/],
    ["ta", /[஀-௿]/],
  ] as const)("writes a date in %s with Latin digits", (locale, script) => {
    const day = formatIst("2026-12-31T04:30:00Z", locale);
    expect(day).toMatch(/^31 /);
    expect(day).toMatch(script);
    const full = formatIst("2026-12-31T04:30:00Z", locale, true);
    expect(full).toContain("2026");
    expect(full).toMatch(/10:00$/);
  });
});
