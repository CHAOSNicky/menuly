import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { dish, fixture, picture } from "./fixture";
import { Menu } from "./Menu";
import type { MenuView } from "./types";

afterEach(() => cleanup());

async function mount(template: MenuView["template"], view: MenuView = fixture) {
  render(<Menu view={{ ...view, template }} locale="en" onLocale={() => {}} />);
  await screen.findByRole("heading", { level: 1, name: view.name.en });
}
// Text of the page on screen: the menu behind an open dish is hidden, not gone.
const shown = (text: string) => screen.getAllByText(text).filter((el) => !el.closest("[hidden]"));
const sections = () => screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
const menuWith = (...dishes: ReturnType<typeof dish>[]): MenuView => ({
  ...fixture,
  categories: [{ id: "all", name: { en: "Mains" }, dishes }],
});

describe("the order of the first design", () => {
  it("shows its sections in order", async () => {
    await mount("ember");
    expect(sections()).toEqual([
      "Choose a category",
      "Best sellers",
      "Top picks",
      "Today's offers",
      "Menu",
    ]);
    expect(screen.getByText("Salem Road, Namakkal")).toBeDefined();
    expect(screen.getByText("Categories: 2")).toBeDefined();
    expect(screen.getByText("Google rating 4.6 (2300 reviews)")).toBeDefined();
    expect(screen.getByText("Powered by Menuly")).toBeDefined();
  });
});

describe("the order of the second design", () => {
  it("shows its sections in order", async () => {
    await mount("blossom");
    expect(sections()).toEqual(["Today's offers", "Choose a category", "Menu"]);
    expect(screen.getByText("Salem Road, Namakkal")).toBeDefined();
    expect(screen.getByText("Google rating 4.6 (2300 reviews)")).toBeDefined();
    expect(screen.getByText("Breakfast · Drinks")).toBeDefined();
    expect(screen.getByText("Powered by Menuly")).toBeDefined();
  });

  it("keeps an offer on a dish without a photo", async () => {
    const offer = dish("rice", "Ghee Rice", { prices: [{ id: "p", paise: 200, offerPaise: 100 }] });
    await mount("blossom", menuWith(offer));
    const offers = screen.getByRole("region", { name: "Today's offers" });
    expect(within(offers).getByRole("button", { name: "Ghee Rice" })).toBeDefined();
  });

  it("puts the restaurant's name on the base of the house", async () => {
    await mount("blossom", {
      ...menuWith(dish("a", "A", { photo: picture(), highlight: "bestseller" })),
    });
    expect(document.querySelector(".mr-slab")?.textContent).toBe(fixture.name.en);
  });
});

describe.each(["ember", "blossom"] as const)("the %s design", (template) => {
  it("signs the menu with Menuly's mark beside the words", async () => {
    await mount(template);
    const line = screen.getByText("Powered by Menuly");
    expect(line.querySelector("svg.mr-menuly-mark")?.getAttribute("aria-hidden")).toBe("true");
  });

  it.each([
    ["inclusive", "Prices include tax"],
    ["exclusive", "Prices exclude tax"],
    ["not_specified", null],
  ] as const)("says the tax note for %s", async (taxDisplay, note) => {
    await mount(template, { ...fixture, taxDisplay });
    if (note) expect(screen.getByText(note)).toBeDefined();
    else expect(screen.queryByText(/tax/i)).toBeNull();
  });

  it("draws no empty section", async () => {
    await mount(template, menuWith(dish("plain", "Plain Rice")));
    expect(sections()).toEqual(["Choose a category", "Menu"]);
    expect(screen.queryByRole("region", { name: "Today's offers" })).toBeNull();
  });

  it("filters the page by category, search and veg", async () => {
    await mount(template);
    fireEvent.click(screen.getByRole("button", { name: /^Drinks/ }));
    expect(screen.queryByRole("heading", { name: "Masala Dosa" })).toBeNull();
    expect(screen.getByRole("heading", { level: 4, name: /Café Coffee/ })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /^All/ }));
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "zzz" } });
    expect(screen.getByText("No dishes match your search.")).toBeDefined();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Veg only" }));
    expect(screen.queryByRole("heading", { level: 4, name: /Omelette/ })).toBeNull();
    expect(screen.getByRole("heading", { level: 4, name: /Idli/ })).toBeDefined();
  });

  it.each(["Escape", "Back"])(
    "opens a dish, moves the focus to it and returns it on %s",
    async (way) => {
      await mount(template);
      const list = screen.getByRole("region", { name: "Menu" });
      const opener = within(list).getByRole("button", { name: "Masala Dosa" });
      opener.focus();
      fireEvent.click(opener);
      const heading = screen.getByRole("heading", { level: 1, name: "Masala Dosa" });
      expect(document.activeElement).toBe(heading);
      expect(screen.queryByRole("searchbox")).toBeNull();
      if (way === "Escape") fireEvent.keyDown(heading, { key: "Escape" });
      else fireEvent.click(screen.getByRole("button", { name: "Back to menu" }));
      expect(screen.queryByRole("heading", { level: 1, name: "Masala Dosa" })).toBeNull();
      expect(document.activeElement).toBe(opener);
    },
  );

  it("shows everything of a dish on its page, and opens a paired dish", async () => {
    await mount(template);
    fireEvent.click(
      within(screen.getByRole("region", { name: "Menu" })).getByRole("button", {
        name: "Masala Dosa",
      }),
    );
    for (const text of [
      "Crisp dosa with potato filling.",
      "Cooking time (min): 15",
      "Serves: 1",
      "Calories (kcal): 420",
      "Spice: Medium",
      "Rice, Potato",
      "Contains: Milk",
    ]) {
      expect(shown(text), text).toHaveLength(1);
    }
    fireEvent.click(screen.getByRole("button", { name: /Café Coffee/ }));
    expect(screen.getByRole("heading", { level: 1, name: "Café Coffee" })).toBeDefined();
    expect(shown("Price on request")).toHaveLength(1);
  });

  it("a bare dish shows its name, price and placeholder only", async () => {
    await mount(template, menuWith(dish("plain", "Plain Rice", { diet: null })));
    const list = screen.getByRole("region", { name: "Menu" });
    expect(within(list).getByText("₹90")).toBeDefined();
    expect(list.querySelector(".mr-placeholder")).not.toBeNull();
    expect(list.querySelector("img, .mr-mark, .mr-facts")).toBeNull();
    fireEvent.click(within(list).getByRole("button", { name: "Plain Rice" }));
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(shown("Allergen information not provided — please ask staff")).toHaveLength(1);
    expect(shown("Diet not provided")).toHaveLength(1);
  });

  it("writes the confirmed diet out on the dish page", async () => {
    await mount(template, menuWith(dish("curry", "Egg Curry", { diet: "egg" })));
    fireEvent.click(screen.getByRole("button", { name: "Egg Curry" }));
    const words = shown("Contains egg").filter((el) => !el.closest(".mr-sr, [aria-hidden]"));
    expect(words).toHaveLength(1);
    expect(screen.queryByText("Diet not provided")).toBeNull();
  });

  it("shows the price that is on offer wherever it says Offer", async () => {
    const prices = [
      { id: "half", paise: 6000, label: { en: "Half" } },
      { id: "full", paise: 10000, offerPaise: 8000, label: { en: "Full" } },
    ];
    await mount(template, menuWith(dish("dosa", "Dosa", { photo: picture(), prices })));
    for (const name of ["Highlights", "Today's offers", "Menu"]) {
      const region = screen.getByRole("region", { name });
      expect(within(region).getByText("Offer price ₹80, usual price ₹100"), name).toBeDefined();
    }
  });

  it("says sold out in every row that shows the dish", async () => {
    const gone = dish("gone", "Gone Curry", {
      available: false,
      highlight: "bestseller",
      prices: [{ id: "p", paise: 200, offerPaise: 100 }],
    });
    await mount(template, menuWith(gone));
    const rows = template === "ember" ? ["Best sellers", "Today's offers"] : ["Today's offers"];
    for (const name of [...rows, "Menu"]) {
      expect(
        within(screen.getByRole("region", { name })).getByText("Sold out"),
        name,
      ).toBeDefined();
    }
  });

  it("says when a dish is sold out", async () => {
    await mount(template, menuWith(dish("gone", "Gone Curry", { available: false })));
    expect(screen.getByText("Sold out")).toBeDefined();
  });
});
