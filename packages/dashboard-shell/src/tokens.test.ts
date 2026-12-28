import { readFileSync, readdirSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// Not `new URL(…, import.meta.url)`: the bundler reads that as an asset.
const root = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");
const tokensPath = join(root, "packages/dashboard-shell/src/tokens.css");

const tokens = new Map(
  [...readFileSync(tokensPath, "utf8").matchAll(/(--ui-[\w-]+):\s*(#[0-9a-f]{6});/gi)].map((m) => [
    m[1] as string,
    (m[2] as string).toLowerCase(),
  ]),
);

function luminance(colour: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(colour.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const one = tokens.get(`--ui-${a}`);
  const two = tokens.get(`--ui-${b}`);
  if (!one || !two) throw new Error(`no token --ui-${a} or --ui-${b}`);
  const [light, dark] = [luminance(one), luminance(two)].sort((x, y) => y - x) as [number, number];
  return (light + 0.05) / (dark + 0.05);
}

// Each text colour with every background it is drawn on.
const LIGHT = ["page", "surface", "paper"];
const TEXT: [string, string[]][] = [
  ["ink", [...LIGHT, "live", "action", "highlight"]],
  ["muted", LIGHT],
  ["link", LIGHT],
  ["danger", LIGHT],
  ["on-dark", ["button-dark", "sidebar", "sidebar-raised"]],
  ["on-dark-muted", ["sidebar", "sidebar-raised"]],
];

describe("the dashboards' tokens", () => {
  it.each(TEXT.flatMap(([text, backs]) => backs.map((back) => [text, back] as const)))(
    "%s on %s reads",
    (text, back) => {
      expect(contrast(text, back)).toBeGreaterThanOrEqual(4.5);
    },
  );

  // Field borders and the focus ring are controls: 3:1 against what is around them.
  it.each(LIGHT)("a field's edge shows on %s", (back) => {
    expect(contrast("field-line", back)).toBeGreaterThanOrEqual(3);
  });

  it.each(LIGHT)("the vegetarian mark shows on %s", (back) => {
    expect(contrast("veg", back)).toBeGreaterThanOrEqual(3);
  });
});

const PARTS = [
  "packages/dashboard-shell/src",
  "packages/auth-ui/src",
  "packages/menu-editor/src",
  "packages/ordering/src",
  "packages/approvals/src",
  "packages/branding/src",
  "apps/restaurant-dashboard/src",
  "apps/admin-dashboard/src",
];

const sources = PARTS.flatMap((part) =>
  readdirSync(join(root, part), { recursive: true, encoding: "utf8" })
    .filter((f) => /\.(css|tsx)$/.test(f) && !f.includes(".test."))
    .map((f) => join(root, part, f)),
).filter((f) => f !== tokensPath);

const offending = (pattern: RegExp) =>
  sources.filter((f) => pattern.test(readFileSync(f, "utf8"))).map((f) => relative(root, f));

describe("the dashboards' styles", () => {
  it("name no colour of their own", () => {
    expect(sources.length).toBeGreaterThan(40);
    expect(
      offending(/(#[0-9a-f]{8}|#[0-9a-f]{6}|#[0-9a-f]{3})\b(?![-\w])|\b(rgb|rgba|hsl|hsla)\(/i),
    ).toEqual([]);
  });

  it("use none of the old placeholder names", () => {
    expect(offending(/--auth-/)).toEqual([]);
  });
});
