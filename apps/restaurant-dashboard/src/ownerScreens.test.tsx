import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, sessionOf } from "@menuly/dashboard-shell/testing";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { routes } from "./routes";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

const R = `/api/restaurants/${restA}`;
const OWNER = [
  "dashboard.view",
  "content.approve",
  "content.dietary_attributes.set",
  "audit.restaurant.view",
  "role_switches.manage",
];
const MANAGER = ["dashboard.view", "content.approve", "audit.restaurant.view"];

const restaurant = {
  id: restA,
  display_name: "E2E Cafe",
  slug: "e2e-cafe",
  status: "onboarding",
  dashboard_access: "full",
  public_url: "https://e2e-cafe.menuly.localhost",
};

const switches = [
  { key: "staff.prices", role: "staff", is_on: true, available: true },
  { key: "staff.orders", role: "staff", is_on: false, available: false },
];

const waiting = {
  item_id: "00000000-0000-0000-0000-000000000021",
  name: "Masala Dosa",
  revision_id: "00000000-0000-0000-0000-000000000041",
  content_sha256: "a".repeat(64),
  dietary_class: "veg",
  jain_friendly: false,
  vegan: false,
  allergen_state: "contains",
  allergen_codes: ["milk"],
};

const notice = {
  id: "00000000-0000-0000-0000-000000000091",
  kind: "price",
  subject_type: "item",
  subject_id: waiting.item_id,
  name: "Masala Dosa",
  detail: { from: "6000", to: "7000" },
  made_at: "2026-12-23T05:00:00Z",
  asked_by: "Test Owner",
  asked_via: "phone",
  asked_at: "2026-12-23T04:30:00Z",
};

const menu = (onboarding: string): Reply => ({
  body: {
    settings: {
      tax_display: "inclusive",
      unavailable_default: "hide",
      search_indexable: true,
      version: 1,
    },
    categories: [],
    onboarding,
  },
});

function mount(
  caps: string[],
  path: string,
  extra: Record<string, Reply | ((s: { body: unknown }) => Reply)> = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({
      kind: "restaurant",
      memberships: [membership(restA, "E2E Cafe", caps)],
    }),
    [`GET ${R}`]: { body: restaurant },
    [`GET ${R}/review-requests`]: { body: { review_requests: [] } },
    [`GET ${R}/menu`]: menu("open"),
    [`GET ${R}/dietary-confirmations`]: { body: { waiting: [] } },
    [`GET ${R}/notices`]: { body: { notices: [], next_cursor: null } },
    [`GET ${R}/role-switches`]: { body: { switches } },
    ...extra,
  });
  renderAt(<DashboardApp app="restaurant" routes={routes} client={client} />, path);
  return seen;
}

const home = `/r/${restA}`;

describe("role switches", () => {
  const path = `${home}/role-switches`;

  it("each switch names what it allows and is changed with one press", async () => {
    const seen = mount(OWNER, path, {
      [`PUT ${R}/role-switches/staff.prices`]: { body: { ...switches[0], is_on: false } },
    });
    const prices = await screen.findByRole("switch", { name: "Staff may change prices" });
    fireEvent.click(prices);
    await waitFor(() => expect((prices as HTMLInputElement).checked).toBe(false));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({ is_on: false, from: true });
  });

  it("a failed change returns the switch to its old position", async () => {
    mount(OWNER, path, {
      [`PUT ${R}/role-switches/staff.prices`]: problem(500, "internal"),
    });
    const prices = await screen.findByRole("switch", { name: "Staff may change prices" });
    fireEvent.click(prices);
    expect(await screen.findByText(/The switch is back as it was/)).toBeDefined();
    expect((prices as HTMLInputElement).checked).toBe(true);
  });

  it("a read-only restaurant cannot change a switch", async () => {
    mount(OWNER, path, {
      [`GET ${R}`]: { body: { ...restaurant, dashboard_access: "read_only" } },
    });
    for (const s of await screen.findAllByRole("switch")) {
      expect((s as HTMLInputElement).disabled).toBe(true);
    }
  });

  it("orders, bills and sales say they take effect later", async () => {
    mount(OWNER, path);
    expect(
      await screen.findAllByText(/Takes effect when this part of Menuly is ready/),
    ).toHaveLength(1);
  });

  it("Managers see no link to the switches", async () => {
    mount(MANAGER, home);
    await screen.findByRole("heading", { name: "E2E Cafe" });
    expect(screen.queryByRole("link", { name: "Role switches" })).toBeNull();
  });
});

describe("home and notices", () => {
  it("tells that the menu went back to an earlier version", async () => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: {
          notices: [{ ...notice, kind: "restored", subject_type: "menu", name: null, detail: {} }],
          next_cursor: null,
        },
      },
    });
    expect(await screen.findByText("Went back to an earlier version")).toBeDefined();
    expect(screen.getByText("The menu")).toBeDefined();
  });

  it("home shows a waiting approval and the number of unconfirmed details", async () => {
    const seen = mount(OWNER, home, {
      [`GET ${R}/menu`]: menu("waiting"),
      [`GET ${R}/dietary-confirmations`]: { body: { waiting: [waiting] } },
    });
    const approval = await screen.findByRole("link", {
      name: "The menu is waiting for your approval",
    });
    expect(approval.getAttribute("href")).toBe(`${home}/menu/approve`);
    expect(await screen.findByRole("link", { name: "Diet details to confirm: 1" })).toBeDefined();
    // Reading the approval records that the restaurant looked at the menu; home must not.
    expect(seen.filter((s) => s.path.includes("onboarding-approvals"))).toEqual([]);
  });

  it("a read-only restaurant is not sent to a list with nothing to press", async () => {
    mount(OWNER, home, {
      [`GET ${R}`]: { body: { ...restaurant, dashboard_access: "read_only" } },
      [`GET ${R}/dietary-confirmations`]: { body: { waiting: [waiting] } },
    });
    expect(await screen.findByText("Diet details to confirm: 1")).toBeDefined();
    expect(screen.queryByRole("link", { name: "Diet details to confirm: 1" })).toBeNull();
  });

  it("changes by Menuly show what, who asked and when", async () => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: { body: { notices: [notice], next_cursor: null } },
    });
    expect(await screen.findByText("Masala Dosa")).toBeDefined();
    expect(screen.getByText("Price changed")).toBeDefined();
    expect(screen.getByText("From ₹60 to ₹70")).toBeDefined();
    expect(screen.getByText("Asked by Test Owner on 23 Dec 2026, 10:00")).toBeDefined();
  });

  it("a changed photo is named with its dish and request, without a picture", async () => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: { notices: [{ ...notice, kind: "photo", detail: {} }], next_cursor: null },
      },
    });
    expect(await screen.findByText("Photo changed")).toBeDefined();
    expect(screen.getByText("Masala Dosa")).toBeDefined();
    expect(screen.getByText("Asked by Test Owner on 23 Dec 2026, 10:00")).toBeDefined();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("a change of the branding is named as the restaurant's, not the menu's", async () => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: {
          notices: [
            {
              ...notice,
              kind: "branding",
              subject_type: "restaurant",
              name: null,
              detail: { fields: ["display_name", "main_colour"] },
            },
          ],
          next_cursor: null,
        },
      },
    });
    expect(await screen.findByText("Name, logo, design or colours changed")).toBeDefined();
    expect(screen.getByText("Your restaurant")).toBeDefined();
    expect(screen.queryByText("The menu")).toBeNull();
  });

  it.each([
    ["structure", "archived", "Removed from the menu"],
    ["structure", "item_order", "Dishes put in a new order"],
    ["translation", "kn", "Translation changed (Kannada)"],
  ])("a %s change of %s says what was done and how it was asked", async (kind, field, text) => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: { notices: [{ ...notice, kind, detail: { fields: [field] } }], next_cursor: null },
      },
    });
    expect(await screen.findByText(text)).toBeDefined();
    expect(screen.getByText("How: Phone")).toBeDefined();
  });

  it.each([
    ["price", ["12000,18000", "13000,19050"], "From ₹120, ₹180 to ₹130, ₹190.50"],
    ["availability", ["available", "unavailable"], "From Available to Unavailable"],
    [
      "availability",
      ["hide", "show_as_unavailable"],
      "From Hide from the menu to Show as unavailable",
    ],
    ["visibility", ["visible", "hidden"], "From Shown to Hidden"],
    ["settings", ["not_specified", "inclusive"], "From Tax not specified to Prices include tax"],
  ])("a %s change from %j reads in words", async (kind, [from, to], text) => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: { notices: [{ ...notice, kind, detail: { from, to } }], next_cursor: null },
      },
    });
    expect(await screen.findByText(text)).toBeDefined();
  });

  it.each([
    ["ordering", { from: "off", to: "on" }, "Ordering at tables", "From Off to On"],
    [
      "order_route",
      { from: "staff_first", to: "kitchen" },
      "Where orders go",
      "From Staff confirm first to Straight to the kitchen",
    ],
    ["tables", {}, "Tables and QR codes", undefined],
    ["kitchen_locale", { from: "en", to: "kn" }, "Kitchen language", "From English to Kannada"],
  ])("a change of %s by the team reads in words", async (field, change, what, text) => {
    mount(OWNER, `${home}/notices`, {
      [`GET ${R}/notices`]: {
        body: {
          notices: [{ ...notice, kind: "settings", detail: { fields: [field], ...change } }],
          next_cursor: null,
        },
      },
    });
    expect(await screen.findByText(what)).toBeDefined();
    if (text) expect(screen.getByText(text)).toBeDefined();
  });
});

describe("diet details", () => {
  it("diet details can be confirmed one by one or together", async () => {
    const seen = mount(OWNER, `${home}/dietary`, {
      [`GET ${R}/dietary-confirmations`]: { body: { waiting: [waiting] } },
      [`POST ${R}/dietary-confirmations`]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "These are right: Masala Dosa" }));
    expect(await screen.findByText("Confirmed.")).toBeDefined();
    fireEvent.click(await screen.findByRole("button", { name: "Confirm all" }));
    await waitFor(() => expect(seen.filter((s) => s.method === "POST")).toHaveLength(2));
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      versions: [{ revision_id: waiting.revision_id, content_sha256: waiting.content_sha256 }],
    });
  });
});
