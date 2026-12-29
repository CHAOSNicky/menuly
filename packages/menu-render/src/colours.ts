import type { MenuView } from "./types";

// What each design fixes; a restaurant chooses only the main and accent colours (design note 2).
const DESIGNS = {
  ember: {
    bg: "#0d0a08",
    card: "#1e1712",
    "card-2": "#251b14",
    text: "#fff3e2",
    muted: "#c9b299",
    line: "rgba(255, 180, 110, 0.16)",
    veg: "#3ecf6e",
    "non-veg": "#ff4b3e",
    egg: "#e8b34b",
    main: "#ff6a1a",
    accent: "#e8b34b",
    dark: "#0d0a08",
  },
  blossom: {
    bg: "#fbf6ec",
    card: "#fffdf8",
    "card-2": "#fffdf8",
    text: "#2e2a24",
    muted: "#7a7264",
    line: "rgba(62, 92, 63, 0.16)",
    veg: "#2e7d32",
    "non-veg": "#a33b2e",
    egg: "#8a5a00",
    main: "#3e5c3f",
    accent: "#d97f9b",
    dark: "#2e2a24",
  },
} as const;

// The share of lightness a button may lose before it takes dark text instead (design note 12).
const MAX_DARKENING = 20;
const READABLE = 4.5;

type Rgb = [number, number, number];

const rgb = (hex: string): Rgb => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as Rgb;

const toHex = (colour: Rgb) =>
  `#${colour.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;

function luminance(hex: string): number {
  const [r, g, b] = rgb(hex).map((v) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as Rgb;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** The WCAG contrast ratio of two colours written #rrggbb. */
export function contrast(a: string, b: string): number {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (light + 0.05) / (dark + 0.05);
}

const mix = (from: string, to: string, share: number) => {
  const end = rgb(to);
  return toHex(rgb(from).map((v, i) => v + ((end[i] as number) - v) * share) as Rgb);
};

// The colour, moved towards the design's text colour until it reads on every surface.
function readable(colour: string, text: string, surfaces: string[]): string {
  for (let step = 0; step < 100; step++) {
    const mixed = mix(colour, text, step / 100);
    if (surfaces.every((s) => contrast(mixed, s) >= READABLE)) return mixed;
  }
  return text;
}

// The colour with its lightness lowered by some points of HSL, hue and saturation kept.
function darker(colour: string, points: number): string {
  const [r, g, b] = rgb(colour).map((v) => v / 255) as Rgb;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const lightness = (max + min) / 2;
  const next = Math.max(0, lightness - points / 100);
  const span = (l: number) => 1 - Math.abs(2 * l - 1);
  const scale = span(lightness) === 0 ? 0 : span(next) / span(lightness);
  return toHex([r, g, b].map((v) => (next + (v - lightness) * scale) * 255) as Rgb);
}

// White on the button where a little darkening is enough, else dark text on the colour itself.
function button(main: string, dark: string): { fill: string; text: string } {
  let points = 0;
  while (points < 100 && contrast(darker(main, points), "#ffffff") < READABLE) points++;
  if (points > MAX_DARKENING) {
    // Black reads on every colour on which white does not.
    for (const text of [dark, "#000000"]) {
      if (contrast(main, text) >= READABLE) return { fill: main, text };
    }
  }
  return { fill: darker(main, points), text: "#ffffff" };
}

// What a main colour needs against its design's background, as the API asks it.
const MIN_MAIN = 3;

/** Whether a main colour (#rrggbb) stands out enough on a design's background (QR-5). */
export const mainColourReads = (template: MenuView["template"], colour: string): boolean =>
  contrast(colour, DESIGNS[template].bg) >= MIN_MAIN;

const chosen = (value: string | undefined, own: string) =>
  value && /^#[0-9a-f]{6}$/i.test(value) ? value.toLowerCase() : own;

/** The design's CSS variables with the restaurant's colours, every text readable (QR-5). */
export function palette(
  template: MenuView["template"],
  main?: string,
  accent?: string,
): Record<`--mr-${string}`, string> {
  const d = DESIGNS[template];
  const surfaces = [d.bg, d.card, d["card-2"]];
  const chosenMain = chosen(main, d.main);
  const chosenAccent = chosen(accent, d.accent);
  const { fill, text } = button(chosenMain, d.dark);
  return {
    "--mr-bg": d.bg,
    "--mr-card": d.card,
    "--mr-card-2": d["card-2"],
    "--mr-text": d.text,
    "--mr-muted": readable(d.muted, d.text, surfaces),
    "--mr-line": d.line,
    "--mr-veg": d.veg,
    "--mr-non-veg": d["non-veg"],
    "--mr-egg": d.egg,
    "--mr-main": chosenMain,
    "--mr-main-text": readable(chosenMain, d.text, surfaces),
    "--mr-accent": chosenAccent,
    "--mr-accent-text": readable(chosenAccent, d.text, surfaces),
    "--mr-button": fill,
    "--mr-on-button": text,
  };
}
