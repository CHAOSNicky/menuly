import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// Read from disk: the test runner empties CSS imports.
const sheet = (path: string) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
const ember = sheet("./ember/ember.css");
const blossom = sheet("./blossom/blossom.css");

// A selector list split at its own commas, not at those inside :not() or :where().
function split(list: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let from = 0;
  for (let i = 0; i < list.length; i++) {
    if (list[i] === "(") depth++;
    if (list[i] === ")") depth--;
    if (list[i] === "," && depth === 0) {
      out.push(list.slice(from, i).trim());
      from = i + 1;
    }
  }
  return [...out, list.slice(from).trim()];
}

const selectors = (css: string) =>
  [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{/g)]
    .map((m) => ((m[1] as string).split(";").at(-1) ?? "").trim())
    .filter((s) => !s.startsWith("@") && !/^(from|to|\d+%)/.test(s))
    .flatMap(split);

// Both sheets stay on the page once both designs were drawn (the preview, when the design
// is switched), so no rule of one may reach into the other.
describe.each([
  ["ember", ember],
  ["blossom", blossom],
])("the %s sheet", (design, css) => {
  it("styles only its own design", () => {
    const own = new RegExp(`^(:where\\()?\\.mr-${design}(?![\\w-])`);
    expect(selectors(css).length).toBeGreaterThan(20);
    expect(selectors(css).filter((s) => !own.test(s))).toEqual([]);
  });
});
