import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import { strings } from "./strings";

// The design's code does not arrive: a weak signal, or an old page after a release.
vi.mock("../../../packages/menu-render/src/ember/Ember", () => {
  throw new Error("Failed to fetch dynamically imported module");
});

const menu = {
  state: "live",
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: null,
  cover: null,
  google_rating: "",
  google_reviews: 0,
  name: { en: "Idli House" },
  slogan: null,
  description: null,
  languages: ["en"],
  locality: null,
  city: null,
  tax_display: "inclusive",
  categories: [],
  price_labels: {},
  words: { dietary: {}, dietary_attribute: {}, allergen: {} },
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("a design that does not load", () => {
  it("says so, and Try again reloads the page", async () => {
    // React reports the caught error on the console.
    vi.spyOn(console, "error").mockImplementation(() => {});
    const reload = vi.fn();
    vi.stubGlobal("location", { pathname: "/", hostname: "alpha.menuly.co.in", reload });
    vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify(menu))));
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: strings.en.failed })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: strings.en.tryAgain }));
    expect(reload).toHaveBeenCalled();
  });
});
