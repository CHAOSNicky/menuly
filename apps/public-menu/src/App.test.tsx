import type { components } from "@menuly/api-client";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import indexHtml from "../index.html?raw";
import { App } from "./App";
import { strings } from "./strings";

const photo = { name: "b".repeat(32), widths: [320], width: 320, height: 240 };

const dish = (id: string, name: string, highlight: "bestseller" | null) => ({
  id,
  names: { en: name },
  descriptions: null,
  portions: null,
  ingredients: [],
  photo,
  available: true,
  dietary_class: "veg" as const,
  jain_friendly: false,
  vegan: false,
  allergen_state: "not_provided" as const,
  allergen_codes: [],
  prices: [{ id: `${id}-price`, label: null, amount_paise: 9000, offer_paise: null }],
  cook_minutes: null,
  spice_level: null,
  serves_min: null,
  serves_max: null,
  calories_kcal: null,
  highlight,
  pairs_with: [],
});

const menu: components["schemas"]["PublicMenu"] = {
  state: "live",
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: { ...photo, name: "a".repeat(32) },
  cover: null,
  google_rating: "",
  google_reviews: 0,
  name: { en: "Idli House" },
  slogan: null,
  description: null,
  languages: ["en", "kn"],
  locality: null,
  city: null,
  tax_display: "inclusive",
  categories: [
    {
      id: "c1",
      names: { en: "Tiffin" },
      dishes: [
        dish("d1", "Masala Dosa", "bestseller"),
        dish("d2", "Vada", "bestseller"),
        dish("d3", "Idli", null),
      ],
    },
  ],
  price_labels: {},
  words: { dietary: { veg: { en: "Veg" } }, dietary_attribute: {}, allergen: {} },
};

const fetchMock = vi.fn<typeof fetch>();
const answer = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status }));

const at = (path: string) => window.history.pushState({}, "", path);

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  at("/");
});
afterEach(() => {
  cleanup();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("the public menu page", () => {
  it("draws a live menu in English, with no language picker yet", async () => {
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    expect(screen.getByRole("status").textContent).toBe(strings.en.loading);
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(screen.getAllByRole("button", { name: "Masala Dosa" }).length).toBeGreaterThan(0);
    expect(screen.queryByRole("group", { name: "Language" })).toBeNull();
    expect(document.title).toBe("Idli House");
    expect(fetchMock.mock.calls[0]?.[0]).toBe(`/api/public/menus/${window.location.hostname}`);
  });

  it("uses WebP with JPEG as fallback and loads only the first pictures at once", async () => {
    fetchMock.mockImplementation(() => answer(200, menu));
    const { container } = render(<App />);
    await screen.findByRole("heading", { level: 1, name: "Idli House" });
    const pictures = [...container.querySelectorAll("picture")];
    for (const picture of pictures) {
      expect(picture.querySelector("source")?.type).toBe("image/webp");
      expect(picture.querySelector("source")?.srcset).toContain(".webp 320w");
      expect(picture.querySelector("img")?.getAttribute("src")).toMatch(/^\/media\/.+-320\.jpg$/);
    }
    // The logo and the first slide; every other picture waits until it is near.
    const eager = pictures.filter((p) => p.querySelector("img")?.getAttribute("loading") === null);
    expect(eager).toHaveLength(2);
    expect(pictures.length).toBeGreaterThan(4);
  });

  it("says that a paused menu is not available, with the restaurant's name", async () => {
    fetchMock.mockImplementation(() => answer(200, { state: "paused", name: menu.name }));
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(screen.getByText(strings.en.paused)).toBeDefined();
    expect(screen.getByText(strings.en.askStaff)).toBeDefined();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that there is no menu at an address without one", async () => {
    fetchMock.mockImplementation(() => answer(404, { code: "not_found" }));
    render(<App />);
    expect(
      await screen.findByRole("heading", { level: 1, name: strings.en.notFound }),
    ).toBeDefined();
  });

  it("says the same for a path that is not the menu, without a read", () => {
    at("/somewhere");
    render(<App />);
    expect(screen.getByRole("heading", { level: 1, name: strings.en.notFound })).toBeDefined();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    ["an error answer", () => answer(500, { code: "internal" })],
    ["too many reads from one address", () => answer(429, { code: "throttled" })],
    ["no answer", () => Promise.reject(new TypeError("offline"))],
  ])("offers to try again after %s", async (_, failure) => {
    fetchMock.mockImplementationOnce(failure).mockImplementation(() => answer(200, menu));
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: strings.en.failed })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: strings.en.tryAgain }));
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
  });

  it("is kept out of search engines", () => {
    expect(indexHtml).toMatch(/<meta name="robots" content="noindex" \/>/);
  });

  it("has every text in the four languages", () => {
    for (const locale of ["kn", "hi", "ta"] as const) {
      expect(Object.keys(strings[locale]).sort()).toEqual(Object.keys(strings.en).sort());
      for (const [key, text] of Object.entries(strings[locale])) {
        expect(text, `${locale}.${key}`).not.toBe(strings.en[key as keyof typeof strings.en]);
      }
    }
  });
});
