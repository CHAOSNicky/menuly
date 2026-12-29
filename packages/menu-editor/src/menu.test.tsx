import type { UILocale } from "@menuly/i18n";
import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { UI_LOCALES } from "@menuly/i18n";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { MenuScreen } from "./MenuScreen";
import {
  base,
  cat,
  id,
  item,
  menu,
  OWNER_CAPS,
  rid,
  session,
  setDraft,
  STAFF_CAPS,
} from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

function screenWith(
  routes: Record<string, Reply | ((seen: { body: unknown }) => Reply)>,
  caps: string[] = OWNER_CAPS,
  locale: UILocale = "en",
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": session(caps, locale),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <MenuScreen rid={rid} api="restaurant" itemPath={(iid) => `/menu/items/${iid}`} />
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}

describe("menu screen", () => {
  it("menu screen lists categories and items in order", async () => {
    screenWith({ [`GET ${base}/menu`]: { body: menu() } });
    const headings = await screen.findAllByRole("heading", { level: 3 });
    expect(headings.map((h) => h.textContent)).toEqual(["Breakfast", "Beverages"]);
    const breakfast = screen.getByRole("region", { name: "Breakfast" });
    const names = within(breakfast)
      .getAllByRole("link")
      .map((a) => a.textContent);
    expect(names).toEqual(["Masala Dosa", "Chef's Special", "Add item"]);
    expect(within(breakfast).getByText("₹60 Half · ₹100 Full")).toBeDefined();
    expect(within(breakfast).getByText("Price on request")).toBeDefined();
    expect(screen.getAllByText("Draft, not yet approved")).toHaveLength(3);
    expect(within(breakfast).getByRole("link", { name: "Masala Dosa" }).getAttribute("href")).toBe(
      `/menu/items/${item.dosa}`,
    );
  });

  it("shows an empty and an error state", async () => {
    screenWith({ [`GET ${base}/menu`]: { body: menu({ categories: [] }) } });
    expect(await screen.findByText("There are no categories yet.")).toBeDefined();
    cleanup();
    screenWith({ [`GET ${base}/menu`]: problem(500, "internal") });
    expect(await screen.findByText("The menu could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });

  it("adds a category", async () => {
    let reads = 0;
    const seen = screenWith({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        const m = menu();
        if (reads > 1) {
          (m.categories as unknown[]).push({
            id: id(13),
            name: "Desserts",
            sort_order: 2,
            visibility: "visible",
            version: 1,
            items: [],
          });
        }
        return { body: m };
      },
      [`POST ${base}/categories`]: {
        status: 201,
        body: { id: id(13), name: "Desserts", sort_order: 2, visibility: "visible", version: 1 },
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Add category" }));
    fireEvent.change(screen.getByLabelText("Category name"), { target: { value: " Desserts " } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(await screen.findByRole("heading", { name: "Desserts" })).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({ name: "Desserts" });
  });

  it("renames a category with its version and shows the name error", async () => {
    let attempt = 0;
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`PATCH ${base}/categories/${cat.breakfast}`]: () => {
        attempt += 1;
        return attempt === 1
          ? problem(422, "validation", { name: "invalid" })
          : { body: { version: 2 } };
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Rename Breakfast" }));
    const input = screen.getByLabelText("Category name");
    fireEvent.change(input, { target: { value: "Tiffin" } });
    fireEvent.click(screen.getByRole("button", { name: "Save name" }));
    expect(await screen.findByText("Enter a name of 1 to 80 characters.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Save name" }));
    await waitFor(() => expect(attempt).toBe(2));
    expect(seen.filter((s) => s.method === "PATCH")[1]?.body).toEqual({
      name: "Tiffin",
      version: 1,
    });
  });

  it("reorders with buttons that keyboard users reach", async () => {
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/categories/order`]: { status: 204 },
    });
    const up = (await screen.findByRole("button", {
      name: "Move Breakfast up",
    })) as HTMLButtonElement;
    const down = screen.getByRole("button", { name: "Move Breakfast down" }) as HTMLButtonElement;
    expect(up.disabled).toBe(true); // first
    expect(
      (screen.getByRole("button", { name: "Move Beverages down" }) as HTMLButtonElement).disabled,
    ).toBe(true); // last
    expect(down.tabIndex).toBe(0);
    fireEvent.click(down);
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      ids: [cat.beverages, cat.breakfast],
    });
  });

  it("hides and shows a category", async () => {
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/categories/${cat.beverages}/visibility`]: { body: { version: 2 } },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Hide Beverages" }));
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      visibility: "hidden",
      version: 1,
    });
  });

  it("archives a category and explains a refusal", async () => {
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`POST ${base}/categories/${cat.breakfast}/archive`]: problem(409, "category_not_empty"),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Archive Breakfast" }));
    expect(
      await screen.findByText("This category still has items. Archive or move them first."),
    ).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({ version: 1 });
  });

  it("controls follow capabilities", async () => {
    screenWith({ [`GET ${base}/menu`]: { body: menu() } }, STAFF_CAPS);
    expect(await screen.findByRole("region", { name: "Breakfast" })).toBeDefined();
    for (const name of [
      "Add category",
      "Rename Breakfast",
      "Move Breakfast down",
      "Hide Breakfast",
      "Archive Breakfast",
      "Add item",
    ]) {
      expect(screen.queryByRole("button", { name }), name).toBeNull();
      expect(screen.queryByRole("link", { name }), name).toBeNull();
    }
  });

  it("filters the dishes by category", async () => {
    screenWith({ [`GET ${base}/menu`]: { body: menu() } });
    const chips = await screen.findByRole("group", { name: "Categories" });
    const all = within(chips).getByRole("button", { name: "All" });
    expect(all.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(within(chips).getByRole("button", { name: "Beverages" }));
    expect(screen.queryByRole("region", { name: "Breakfast" })).toBeNull();
    expect(screen.getByRole("region", { name: "Beverages" })).toBeDefined();
    expect(all.getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(all);
    expect(screen.getByRole("region", { name: "Breakfast" })).toBeDefined();
  });

  it("shows each dish as a card with its picture, category, diet and description", async () => {
    const m = setDraft(menu(), item.dosa, { content: { description_en: "Crisp and golden" } });
    const dosa = m.categories[0]?.items[0] as { photo?: unknown };
    dosa.photo = { id: id(700), state: "approved", comment: null };
    screenWith({ [`GET ${base}/menu`]: { body: m } });
    const breakfast = await screen.findByRole("region", { name: "Breakfast" });
    const [first, second] = within(breakfast).getAllByRole("listitem") as HTMLElement[];
    const card = within(first as HTMLElement);
    expect(card.getByRole("img", { name: /Masala Dosa/ }).getAttribute("src")).toContain(id(700));
    expect(card.getByText("Breakfast")).toBeDefined();
    expect(card.getByText("Vegetarian")).toBeDefined();
    expect(card.getByText("Crisp and golden")).toBeDefined();
    // A dish without a photo shows a drawing that says nothing.
    expect(within(second as HTMLElement).queryByRole("img")).toBeNull();
  });

  it("switches a dish between available and unavailable, keeping a name being typed", async () => {
    let off = false;
    const seen = screenWith({
      [`GET ${base}/menu`]: () => {
        const m = menu();
        const dosa = m.categories[0]?.items[0] as { availability: string };
        if (off) dosa.availability = "unavailable";
        return { body: m };
      },
      [`PATCH ${base}/items/${item.dosa}/availability`]: () => {
        off = true;
        return { body: { version: 2 } };
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Rename Beverages" }));
    fireEvent.change(screen.getByLabelText("Category name"), { target: { value: "Drinks" } });
    const toggle = screen.getByRole("switch", { name: "Available: Masala Dosa" });
    expect((toggle as HTMLInputElement).checked).toBe(true);
    fireEvent.click(toggle);
    await waitFor(() => expect((toggle as HTMLInputElement).checked).toBe(false));
    expect(screen.getByText("Unavailable")).toBeDefined();
    // The switch keeps the word that its name starts with (WCAG 2.5.3).
    expect(toggle.closest("label")?.textContent).toBe("Available");
    expect(seen.find((s) => s.method === "PATCH")?.body).toEqual({
      availability: "unavailable",
      version: 1,
    });
    expect((screen.getByLabelText("Category name") as HTMLInputElement).value).toBe("Drinks");
  });

  it("sends the raised version at a second tap, before the menu is read again", async () => {
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`PATCH ${base}/items/${item.dosa}/availability`]: { body: { version: 2 } },
    });
    const toggle = await screen.findByRole("switch", { name: "Available: Masala Dosa" });
    const patches = () => seen.filter((s) => s.method === "PATCH");
    fireEvent.click(toggle);
    await waitFor(() => expect((toggle as HTMLInputElement).disabled).toBe(false));
    fireEvent.click(toggle);
    await waitFor(() => expect(patches()).toHaveLength(2));
    expect(patches()[1]?.body).toEqual({ availability: "unavailable", version: 2 });
  });

  it("moves a dish down within its category", async () => {
    const seen = screenWith({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/categories/${cat.breakfast}/items/order`]: { status: 204 },
    });
    const up = await screen.findByRole("button", { name: "Move Masala Dosa up" });
    expect((up as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Move Masala Dosa down" }));
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      ids: [item.special, item.dosa],
    });
  });

  it("offers no switch and no move to whoever may not use them", async () => {
    screenWith({ [`GET ${base}/menu`]: { body: menu() } }, ["dashboard.view"]);
    await screen.findByRole("region", { name: "Breakfast" });
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("button", { name: "Move Masala Dosa down" })).toBeNull();
  });

  it.each(UI_LOCALES)("a control's visible text is in its name (%s)", async (locale) => {
    screenWith({ [`GET ${base}/menu`]: { body: menu() } }, OWNER_CAPS, locale);
    await screen.findByRole("region", { name: "Breakfast" });
    const buttons = screen.getAllByRole("button").filter((b) => b.hasAttribute("aria-label"));
    expect(buttons.length).toBeGreaterThan(8);
    for (const button of buttons) {
      // WCAG 2.5.3 label in name: speech control says what the button shows.
      expect(button.getAttribute("aria-label")?.toLowerCase(), button.textContent ?? "").toContain(
        (button.textContent ?? "").trim().toLowerCase(),
      );
    }
  });
});
