import type { UILocale } from "@menuly/i18n";
import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { MenuSettings } from "./MenuSettings";
import { base, menu, OWNER_CAPS, rid, session, STAFF_CAPS } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

type Handler = Reply | ((seen: { body: unknown }) => Reply);

function settings(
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
      <MenuSettings rid={rid} api="restaurant" />
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}

describe("menu settings", () => {
  it("settings change tax display and the unavailable default per capability", async () => {
    const seen = settings({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/menu-settings/tax-display`]: { body: { version: 2 } },
      [`PUT ${base}/menu-settings/unavailable-default`]: { body: { version: 3 } },
    });
    // The current values are checked; nothing is saved until the person says so.
    expect(
      (await screen.findByRole("radio", { name: "Tax not specified" })) as HTMLInputElement,
    ).toHaveProperty("checked", true);
    expect(screen.getByRole("radio", { name: "Hide from the menu" })).toHaveProperty(
      "checked",
      true,
    );
    expect(seen.some((s) => s.method === "PUT")).toBe(false);

    fireEvent.click(screen.getByRole("radio", { name: "Prices include tax" }));
    fireEvent.click(screen.getByRole("button", { name: "Save tax display" }));
    expect(await screen.findByText("Tax display saved.")).toBeDefined();

    // The second setting is guarded by the restaurant's version, which the first save raised.
    fireEvent.click(screen.getByRole("radio", { name: "Show as unavailable" }));
    fireEvent.click(screen.getByRole("button", { name: "Save default" }));
    expect(await screen.findByText("Default saved.")).toBeDefined();

    const puts = seen.filter((s) => s.method === "PUT");
    expect(puts.map((s) => s.body)).toEqual([
      { tax_display: "inclusive", version: 1 },
      { unavailable_default: "show_as_unavailable", version: 2 },
    ]);
  });

  it("turns showing the menu in search engines off with its own Save", async () => {
    const seen = settings({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/menu-settings/search-indexing`]: { body: { version: 2 } },
    });
    const tick = await screen.findByRole("checkbox", {
      name: "Show this menu in search engines such as Google",
    });
    expect(tick).toHaveProperty("checked", true);
    fireEvent.click(tick);
    fireEvent.click(screen.getByRole("button", { name: "Save search setting" }));
    expect(await screen.findByText("Search setting saved.")).toBeDefined();
    expect(seen.filter((s) => s.method === "PUT").map((s) => s.body)).toEqual([
      { search_indexable: false, version: 1 },
    ]);
  });

  it("shows the search setting as text to Staff", async () => {
    settings({ [`GET ${base}/menu`]: { body: menu() } }, STAFF_CAPS);
    expect(await screen.findByText("Shown in search engines")).toBeDefined();
    expect(screen.queryByRole("checkbox")).toBeNull();
  });

  it("Staff read both settings as text and change neither", async () => {
    settings({ [`GET ${base}/menu`]: { body: menu() } }, STAFF_CAPS);
    // The restaurant-wide default is held with the tax display (Owner and Manager); Staff
    // keep the rule of each item, which is on the quick screen.
    expect(await screen.findByText("Tax not specified")).toBeDefined();
    expect(screen.getByText("Hide from the menu")).toBeDefined();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Save/ })).toBeNull();
  });

  it("a person who holds only the item rule cannot change the restaurant default", async () => {
    settings({ [`GET ${base}/menu`]: { body: menu() } }, [
      "dashboard.view",
      "catalog.unavailable_rule.update",
    ]);
    expect(await screen.findByText("Hide from the menu")).toBeDefined();
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("a role with neither capability only reads the settings", async () => {
    settings({ [`GET ${base}/menu`]: { body: menu() } }, ["dashboard.view"]);
    expect(await screen.findByText("Tax not specified")).toBeDefined();
    expect(screen.getByText("Hide from the menu")).toBeDefined();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Save/ })).toBeNull();
  });

  it("a 409 reads the settings again and says so", async () => {
    let reads = 0;
    settings({
      [`GET ${base}/menu`]: () => {
        reads += 1;
        const m = menu();
        if (reads > 1)
          m.settings = {
            tax_display: "exclusive",
            unavailable_default: "hide",
            search_indexable: true,
            version: 4,
          };
        return { body: m };
      },
      [`PUT ${base}/menu-settings/tax-display`]: problem(409, "version_conflict"),
    });
    fireEvent.click(await screen.findByRole("radio", { name: "Prices include tax" }));
    fireEvent.click(screen.getByRole("button", { name: "Save tax display" }));
    expect(
      await screen.findByText(
        "Someone else changed the settings. The latest values are shown; try again.",
      ),
    ).toBeDefined();
    // What the other editor saved replaces what was chosen.
    await waitFor(() =>
      expect(screen.getByRole("radio", { name: "Prices exclude tax" })).toHaveProperty(
        "checked",
        true,
      ),
    );
    expect(reads).toBe(2);
  });

  it("explains a refusal", async () => {
    settings({
      [`GET ${base}/menu`]: { body: menu() },
      [`PUT ${base}/menu-settings/tax-display`]: problem(403, "forbidden"),
    });
    fireEvent.click(await screen.findByRole("radio", { name: "Prices exclude tax" }));
    fireEvent.click(screen.getByRole("button", { name: "Save tax display" }));
    expect(await screen.findByText("You do not have permission to change this.")).toBeDefined();
  });

  it("shows an error state", async () => {
    settings({ [`GET ${base}/menu`]: problem(500, "internal") });
    expect(await screen.findByText("The menu could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });

  it("is written in Kannada when the person's language is Kannada", async () => {
    settings({ [`GET ${base}/menu`]: { body: menu() } }, OWNER_CAPS, "kn");
    await screen.findAllByRole("radio");
    expect(screen.queryByText("Tax display")).toBeNull();
    for (const button of screen.getAllByRole("button")) {
      expect(button.textContent ?? "").toMatch(/[ಀ-೿]/);
    }
  });
});
