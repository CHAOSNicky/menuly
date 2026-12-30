import { cleanup, configure, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { base, menu, OWNER_CAPS, rid, session } from "./fixtures";
import { DietaryConfirm } from "./DietaryConfirm";
import { MenuScreen } from "./MenuScreen";
import { MenuSettings } from "./MenuSettings";
import { QuickScreen } from "./QuickScreen";

configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

// A read-only restaurant offers no change on its menu screens (D-31).
describe("a read-only restaurant", () => {
  it.each([
    ["menu", <MenuScreen rid={rid} api="restaurant" itemPath={(i) => `/items/${i}`} />],
    ["quick", <QuickScreen rid={rid} api="restaurant" />],
    ["settings", <MenuSettings rid={rid} api="restaurant" />],
  ])("%s: shows the menu and no control that changes it", async (_, ui) => {
    const { client } = scripted({
      "GET /api/auth/session": session(OWNER_CAPS),
      [`GET ${base}/menu`]: { body: menu({ onboarding: "ended", live_state: "paused" }) },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ReadOnlyContext.Provider value={true}>{ui}</ReadOnlyContext.Provider>
      </AuthGate>,
      "/",
    );
    await screen.findAllByText(/Masala Dosa|Prices are|Tax/);
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    for (const name of [/save/i, /edit prices/i, /hide/i, /add/i, /move/i, /delete/i, /rename/i]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    expect(screen.queryByRole("link", { name: /add/i })).toBeNull();
  });

  it("dietary details: shown, with nothing to tick or press", async () => {
    const { client } = scripted({
      "GET /api/auth/session": session(OWNER_CAPS),
      [`GET ${base}/dietary-confirmations`]: {
        body: {
          waiting: [
            {
              item_id: "1",
              name: "Masala Dosa",
              revision_id: "2",
              content_sha256: "a".repeat(64),
              dietary_class: "veg",
              jain_friendly: false,
              vegan: false,
              allergen_state: "contains",
              allergen_codes: ["milk"],
            },
          ],
        },
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ReadOnlyContext.Provider value={true}>
          <DietaryConfirm api="restaurant" rid={rid} />
        </ReadOnlyContext.Provider>
      </AuthGate>,
      "/",
    );
    expect(await screen.findByRole("heading", { name: "Masala Dosa" })).toBeDefined();
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
    expect(screen.queryAllByRole("button")).toHaveLength(0);
  });
});
