import type { UILocale } from "@menuly/i18n";
import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { UI_LOCALES } from "@menuly/i18n";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { QuickScreen } from "./QuickScreen";
import {
  base,
  id,
  item,
  menu,
  menuWithoutDrafts,
  OWNER_CAPS,
  rid,
  session,
  STAFF_CAPS,
} from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

type Handler = Reply | ((seen: { body: unknown }) => Reply);

function quick(
  routes: Record<string, Handler>,
  caps: string[] = OWNER_CAPS,
  locale: UILocale = "en",
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": session(caps, locale),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <QuickScreen rid={rid} api="restaurant" />
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}

// The seeded menu with Masala Dosa marked unavailable (optionally with its own rule).
function dosaUnavailable(rule: "hide" | "show_as_unavailable" | null = null) {
  const m = menu();
  const dosa = m.categories[0]?.items[0] as Record<string, unknown>;
  dosa["availability"] = "unavailable";
  dosa["unavailable_display"] = rule;
  return m;
}

describe("quick screen", () => {
  it("quick screen toggles availability and saves at once", async () => {
    let reads = 0;
    const seen = quick({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        return { body: reads === 1 ? menu() : dosaUnavailable() };
      },
      [`PATCH ${base}/items/${item.dosa}/availability`]: { body: { version: 2 } },
    });
    const dosa = (await screen.findByRole("switch", {
      name: "Available: Masala Dosa",
    })) as HTMLInputElement;
    expect(dosa.checked).toBe(true);
    fireEvent.click(dosa);
    // Saved with no separate save button: the menu is read again and the switch is off.
    await waitFor(() =>
      expect(
        (screen.getByRole("switch", { name: "Available: Masala Dosa" }) as HTMLInputElement)
          .checked,
      ).toBe(false),
    );
    expect(seen.find((s) => s.method === "PATCH")?.body).toEqual({
      availability: "unavailable",
      version: 1,
    });
    expect(screen.queryByRole("button", { name: /save/i })).toBeNull();
    expect(reads).toBe(2);
  });

  it("on a live menu says that diners see the change within a minute", async () => {
    quick({
      [`GET ${base}/menu`]: { body: menu({ onboarding: "ended", live_state: "live" }) },
      [`PATCH ${base}/items/${item.dosa}/availability`]: { body: { version: 2 } },
    });
    fireEvent.click(await screen.findByRole("switch", { name: "Available: Masala Dosa" }));
    expect(await screen.findByText("Saved. Diners see it within a minute.")).toBeDefined();
  });

  it("on a paused restaurant says that diners see the change when the menu is back", async () => {
    quick({
      [`GET ${base}/menu`]: { body: menu({ onboarding: "ended", live_state: "paused" }) },
      [`PATCH ${base}/items/${item.dosa}/availability`]: { body: { version: 2 } },
      [`PUT ${base}/items/${item.coffee}/prices`]: {
        body: {
          version: 2,
          price_mode: "listed",
          prices: [{ id: id(300), label_code: null, label_custom: null, amount_paise: 2000 }],
          offers_off: [],
          offers_gone: [],
        },
      },
    });
    const paused = "Saved. Diners see it when the menu is back.";
    fireEvent.click(await screen.findByRole("switch", { name: "Available: Masala Dosa" }));
    expect(await screen.findByText(paused)).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Edit prices: Filter Coffee" }));
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "20" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() => expect(screen.getAllByText(paused)).toHaveLength(2));
  });

  it("says at once that an offer is hidden at the new price", async () => {
    const m = menu({ onboarding: "ended", live_state: "live" });
    quick({
      [`GET ${base}/menu`]: { body: m },
      [`PUT ${base}/items/${item.coffee}/prices`]: {
        body: {
          version: 2,
          price_mode: "listed",
          prices: [{ id: id(300), label_code: null, label_custom: null, amount_paise: 2000 }],
          offers_off: [item.coffee],
          offers_gone: [],
        },
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Edit prices: Filter Coffee" }));
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "20" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    expect(await screen.findByText("Saved. Diners see it within a minute.")).toBeDefined();
    expect(
      screen.getByText("The offer on Filter Coffee is hidden: it is not below the new price."),
    ).toBeDefined();
  });

  it("lists items by category with their prices", async () => {
    quick({ [`GET ${base}/menu`]: { body: menu() } });
    const breakfast = await screen.findByRole("region", { name: "Breakfast" });
    expect(within(breakfast).getByText("Masala Dosa")).toBeDefined();
    expect(within(breakfast).getByText("₹60 Half · ₹100 Full")).toBeDefined();
    expect(within(breakfast).getByText("Price on request")).toBeDefined();
    expect(screen.getByRole("region", { name: "Beverages" })).toBeDefined();
  });

  it("shows an empty and an error state", async () => {
    quick({ [`GET ${base}/menu`]: { body: menu({ categories: [] }) } });
    expect(await screen.findByText("There are no items yet.")).toBeDefined();
    cleanup();
    quick({ [`GET ${base}/menu`]: problem(500, "internal") });
    expect(await screen.findByText("The menu could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });

  it("shows the display rule only while unavailable", async () => {
    const seen = quick({
      [`GET ${base}/menu`]: { body: dosaUnavailable() },
      [`PUT ${base}/items/${item.dosa}/unavailable-display`]: { body: { version: 3 } },
    });
    const rule = (await screen.findByRole("combobox", {
      name: "When unavailable: Masala Dosa",
    })) as HTMLSelectElement;
    // Only the unavailable item has one; the restaurant default is named in the first option.
    expect(screen.getAllByRole("combobox", { name: /^When unavailable/ })).toHaveLength(1);
    expect(rule.value).toBe("default");
    expect(
      within(rule).getByRole("option", { name: "Restaurant default (Hide from the menu)" }),
    ).toBeDefined();
    fireEvent.change(rule, { target: { value: "show_as_unavailable" } });
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      unavailable_display: "show_as_unavailable",
      version: 1,
    });
  });

  it("sends null when the item goes back to the restaurant default", async () => {
    const seen = quick({
      [`GET ${base}/menu`]: { body: dosaUnavailable("hide") },
      [`PUT ${base}/items/${item.dosa}/unavailable-display`]: { body: { version: 3 } },
    });
    const rule = (await screen.findByRole("combobox", {
      name: "When unavailable: Masala Dosa",
    })) as HTMLSelectElement;
    expect(rule.value).toBe("hide");
    fireEvent.change(rule, { target: { value: "default" } });
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      unavailable_display: null,
      version: 1,
    });
  });

  it("quick screen edits prices inline with the price editor", async () => {
    const seen = quick({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/items/${item.coffee}/prices`]: {
        body: {
          version: 2,
          price_mode: "listed",
          prices: [{ id: "x", label_code: null, label_custom: null, amount_paise: 3500 }],
          offers_off: [],
          offers_gone: [],
        },
      },
    });
    expect(screen.queryByLabelText("Amount in rupees for price 1")).toBeNull();
    fireEvent.click(await screen.findByRole("button", { name: "Edit prices: Filter Coffee" }));
    const amount = await screen.findByLabelText("Amount in rupees for price 1");
    expect((amount as HTMLInputElement).value).toBe("30");
    fireEvent.change(amount, { target: { value: "35" } });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    expect(await screen.findByText("Prices saved.")).toBeDefined();
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      price_mode: "listed",
      prices: [
        {
          id: "00000000-0000-0000-0000-000000000300",
          label_code: null,
          label_custom: null,
          amount_paise: 3500,
        },
      ],
      version: 1,
    });
  });

  it("a typed price survives a change of another item", async () => {
    let reads = 0;
    quick({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        return { body: reads === 1 ? menu() : dosaUnavailable() };
      },
      [`PATCH ${base}/items/${item.dosa}/availability`]: { body: { version: 2 } },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Edit prices: Filter Coffee" }));
    const amount = await screen.findByLabelText("Amount in rupees for price 1");
    fireEvent.change(amount, { target: { value: "41" } });
    fireEvent.click(screen.getByRole("switch", { name: "Available: Masala Dosa" }));
    // The menu was read again: Masala Dosa's rule appears, and the typed price is still there.
    expect(
      await screen.findByRole("combobox", { name: "When unavailable: Masala Dosa" }),
    ).toBeDefined();
    expect(reads).toBe(2);
    expect((screen.getByLabelText("Amount in rupees for price 1") as HTMLInputElement).value).toBe(
      "41",
    );
  });

  it("a 409 reloads the row and says so", async () => {
    let reads = 0;
    quick({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        return { body: reads === 1 ? menu() : dosaUnavailable() };
      },
      [`PATCH ${base}/items/${item.dosa}/availability`]: problem(409, "version_conflict"),
    });
    fireEvent.click(await screen.findByRole("switch", { name: "Available: Masala Dosa" }));
    expect(
      await screen.findByText(
        "Someone else changed this item. The latest values are shown; try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
    // The row shows what the other editor saved: unavailable.
    await waitFor(() =>
      expect(
        (screen.getByRole("switch", { name: "Available: Masala Dosa" }) as HTMLInputElement)
          .checked,
      ).toBe(false),
    );
  });

  it("a price 409 reads the menu again", async () => {
    let reads = 0;
    quick({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        return { body: menu() };
      },
      [`PUT ${base}/items/${item.coffee}/prices`]: problem(409, "version_conflict"),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Edit prices: Filter Coffee" }));
    fireEvent.click(await screen.findByRole("button", { name: "Save prices" }));
    expect(
      await screen.findByText(
        "Someone else changed these prices. The latest prices are shown; try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("explains a refusal", async () => {
    quick({
      [`GET ${base}/menu`]: { body: menu() },
      [`PATCH ${base}/items/${item.dosa}/availability`]: problem(403, "forbidden"),
    });
    fireEvent.click(await screen.findByRole("switch", { name: "Available: Masala Dosa" }));
    expect(await screen.findByText("You do not have permission to change this.")).toBeDefined();
  });

  it("the owner hides and shows an item", async () => {
    const seen = quick({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/items/${item.coffee}/visibility`]: { body: { version: 2 } },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Hide Filter Coffee" }));
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      visibility: "hidden",
      version: 1,
    });
  });

  it("a second change right after a save carries the version the save returned", async () => {
    // The menu read still says version 1 (the reload has not landed yet).
    const seen = quick({
      [`GET ${base}/menu`]: { body: menu() },
      [`PATCH ${base}/items/${item.coffee}/availability`]: { body: { version: 2 } },
      [`PUT ${base}/items/${item.coffee}/visibility`]: { body: { version: 3 } },
    });
    fireEvent.click(await screen.findByRole("switch", { name: "Available: Filter Coffee" }));
    await waitFor(() => expect(seen.some((s) => s.method === "PATCH")).toBe(true));
    await screen.findByText("Saved.");
    fireEvent.click(screen.getByRole("button", { name: "Hide Filter Coffee" }));
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      visibility: "hidden",
      version: 2,
    });
  });

  it("Staff see no visibility control", async () => {
    // Staff read the menu without drafts: the live fields and each item's name.
    quick({ [`GET ${base}/menu`]: { body: menuWithoutDrafts() } }, STAFF_CAPS);
    expect(await screen.findByRole("switch", { name: "Available: Masala Dosa" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Edit prices: Masala Dosa" })).toBeDefined();
    expect(screen.queryByText("Untitled item")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Hide / })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Show / })).toBeNull();
    // No menu editor controls either: no links to the item form, no structure buttons.
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByRole("button", { name: "Add category" })).toBeNull();
    // The prices are still there to read and to change.
    expect(screen.getByText("₹60 Half · ₹100 Full")).toBeDefined();
  });

  it("an item without a name reads as untitled", async () => {
    const m = menuWithoutDrafts();
    (m.categories[1]?.items[0] as { name: string | null }).name = null;
    quick({ [`GET ${base}/menu`]: { body: m } }, STAFF_CAPS);
    expect(await screen.findByRole("switch", { name: "Available: Untitled item" })).toBeDefined();
  });

  it("a role without the capability gets no switch, rule or price button", async () => {
    quick({ [`GET ${base}/menu`]: { body: dosaUnavailable() } }, ["dashboard.view"]);
    await screen.findByRole("region", { name: "Breakfast" });
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: /Edit prices/ })).toBeNull();
    // The state is still readable as text.
    expect(screen.getAllByText("Unavailable").length).toBeGreaterThan(0);
  });

  it.each(UI_LOCALES)("a control's visible text is in its name (%s)", async (locale) => {
    quick({ [`GET ${base}/menu`]: { body: dosaUnavailable() } }, OWNER_CAPS, locale);
    await screen.findAllByRole("switch");
    const named = [
      ...screen.getAllByRole("button"),
      ...screen.getAllByRole("switch"),
      ...screen.getAllByRole("combobox"),
    ].filter((el) => el.hasAttribute("aria-label"));
    expect(named.length).toBeGreaterThan(8);
    for (const el of named) {
      // WCAG 2.5.3 label in name: the visible words are inside the accessible name.
      const visible =
        el.tagName === "BUTTON"
          ? (el.textContent ?? "")
          : (el.closest("label")?.querySelector("span")?.textContent ?? "");
      expect(visible.trim(), el.getAttribute("aria-label") ?? "").not.toBe("");
      expect(el.getAttribute("aria-label")?.toLowerCase()).toContain(visible.trim().toLowerCase());
    }
  });
});
