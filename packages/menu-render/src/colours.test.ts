import cases from "./contrast-cases.json";
import { describe, expect, it } from "vitest";
import { contrast, palette, mainColourReads } from "./colours";

const designs = ["ember", "blossom"] as const;
const backgrounds = { ember: "#0d0a08", blossom: "#fbf6ec" };
const cards = { ember: ["#1e1712", "#251b14"], blossom: ["#fffdf8"] };

const hex = (r: number, g: number, b: number) =>
  `#${[r, g, b].map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;

function fromHsl(h: number, s: number, l: number) {
  const f = (n: number) => {
    const k = (n + h / 30) % 12;
    return 255 * (l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1)));
  };
  return hex(f(0), f(8), f(4));
}

function hueOf(colour: string) {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => parseInt(colour.slice(i, i + 2), 16));
  const max = Math.max(r, g, b);
  const d = max - Math.min(r, g, b);
  if (d === 0) return 0;
  const h = max === r ? (g - b) / d : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return (h * 60 + 360) % 360;
}

// 200 colours spread over the wheel, of those the API would accept for the design.
function accepted(design: (typeof designs)[number]) {
  const list: string[] = [];
  for (let n = 0; list.length < 200 && n < 2000; n++) {
    const colour = fromHsl((n * 137.508) % 360, 0.35 + (n % 7) * 0.1, 0.12 + (n % 17) * 0.05);
    if (contrast(colour, backgrounds[design]) >= 3) list.push(colour);
  }
  return list;
}

// The same cases as the API's test: the page refuses what the server refuses.
describe("mainColourReads", () => {
  it.each(cases)("$template takes $colour: $reads", ({ template, colour, reads }) => {
    expect(mainColourReads(template as "ember" | "blossom", colour)).toBe(reads);
  });
});

describe("contrast", () => {
  it("is the WCAG ratio", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrast("#ffffff", "#ffffff")).toBe(1);
  });
});

describe.each(designs)("palette of %s", (design) => {
  const colours = accepted(design);

  it("has enough accepted colours to test", () => {
    expect(colours).toHaveLength(200);
  });

  it("keeps button text and accent text readable for every accepted colour", () => {
    const poor: string[] = [];
    for (const colour of colours) {
      const p = palette(design, colour, colour);
      const surfaces = [backgrounds[design], ...cards[design]];
      const ratios = [
        contrast(p["--mr-on-button"] as string, p["--mr-button"] as string),
        ...surfaces.map((s) => contrast(p["--mr-accent-text"] as string, s)),
        ...surfaces.map((s) => contrast(p["--mr-main-text"] as string, s)),
        ...surfaces.map((s) => contrast(p["--mr-muted"] as string, s)),
      ];
      if (ratios.some((r) => r < 4.5)) poor.push(colour);
    }
    expect(poor).toEqual([]);
  });

  it("keeps the hue of its own colours", () => {
    const p = palette(design);
    for (const name of ["main", "accent"] as const) {
      const own = p[`--mr-${name}`] as string;
      expect(Math.abs(hueOf(p[`--mr-${name}-text`] as string) - hueOf(own))).toBeLessThan(25);
    }
    expect(
      Math.abs(hueOf(p["--mr-button"] as string) - hueOf(p["--mr-main"] as string)),
    ).toBeLessThan(3);
  });

  it("ignores a value that is not a colour", () => {
    expect(palette(design, "red;}", "")).toEqual(palette(design));
  });
});

it("the first design's default button is its orange, a little darker, with white text", () => {
  const p = palette("ember");
  expect(p["--mr-main"]).toBe("#ff6a1a");
  expect(p["--mr-on-button"]).toBe("#ffffff");
  expect(contrast("#ffffff", p["--mr-button"] as string)).toBeLessThan(5);
});

it("a light main colour keeps itself and takes dark text", () => {
  const p = palette("ember", "#ffe14d");
  expect(p["--mr-button"]).toBe("#ffe14d");
  expect(p["--mr-on-button"]).toBe("#0d0a08");
});
