import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { strings } from "../strings";

const root = resolve(import.meta.dirname, "../..");

// The signs each face of a CSS file is loaded for.
function faces(file: string): Set<number>[] {
  const css = readFileSync(resolve(root, file), "utf8");
  return [...css.matchAll(/unicode-range:([^;]+);/g)].map(
    ([, list = ""]) =>
      new Set(
        list.split(",").flatMap((part) => {
          const [first = "", last = first] = part.trim().slice(2).split("-");
          const from = parseInt(first, 16);
          return Array.from({ length: parseInt(last, 16) - from + 1 }, (_, i) => from + i);
        }),
      ),
  );
}

describe.each([400, 700])("the Devanagari font in weight %i", (weight) => {
  const published = faces(
    `node_modules/@fontsource/noto-sans-devanagari/devanagari-${weight}.css`,
  )[0];
  const [hindi, rest] = faces(`src/fonts/devanagari-${weight}.css`);

  it("covers every sign of the published font, each in one file", () => {
    expect(new Set([...(hindi ?? []), ...(rest ?? [])])).toEqual(published);
    expect([...(hindi ?? [])].filter((sign) => rest?.has(sign))).toEqual([]);
  });

  it("has the menu's own Hindi words in the small file", () => {
    const signs = [...Object.values(strings.hi).join("")].map((c) => c.codePointAt(0) ?? 0);
    expect(signs.filter((sign) => published?.has(sign) && !hindi?.has(sign))).toEqual([]);
  });
});

// A space stands between Kannada, Hindi and Tamil words too, so it may not load the whole font.
it.each([
  ["caveat", 600],
  ["great-vibes", 400],
])("%s has its space in a file of its own", (name, weight) => {
  const published = faces(`node_modules/@fontsource/${name}/latin-${weight}.css`)[0];
  const [space, rest] = faces(`src/fonts/${name}-${weight}.css`);
  expect(space).toEqual(new Set([0x20]));
  expect(rest?.has(0x20)).toBe(false);
  expect(new Set([0x20, ...(rest ?? [])])).toEqual(published);
});
