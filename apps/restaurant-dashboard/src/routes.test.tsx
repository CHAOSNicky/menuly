import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, restB, sessionOf } from "@menuly/dashboard-shell/testing";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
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

const restC = "00000000-0000-0000-0000-0000000000c3";
const OWNER_CAPS = ["dashboard.view", "members.manage", "profile.contacts.edit"];
const STAFF_CAPS = ["dashboard.view"];

function restaurantBody(rid: string, name: string, over: Record<string, unknown> = {}) {
  const slug = name.toLowerCase().replace(/ /g, "-");
  return {
    id: rid,
    display_name: name,
    slug,
    status: "active",
    dashboard_access: "full",
    public_url: `https://${slug}.menuly.localhost`,
    ...over,
  };
}

const profile = {
  phone: "+919876543210",
  whatsapp: null,
  email: null,
  address_line1: null,
  address_line2: null,
  locality: null,
  city: "Bengaluru",
  pincode: null,
  maps_url: null,
  version: 3,
};

const standing = (over: Record<string, unknown> = {}) => ({
  body: {
    state: "live",
    published_at: "2026-12-29T04:30:00Z",
    behind: false,
    approval_waiting: false,
    left_out: [],
    left_out_photos: 0,
    left_out_branding: false,
    ...over,
  },
});

function mount(
  session: Reply | (() => Reply),
  extra: Record<string, Reply | (() => Reply)>,
  path: string,
) {
  const { client, seen } = scripted({ "GET /api/auth/session": session, ...extra });
  renderAt(<DashboardApp app="restaurant" routes={routes} client={client} />, path);
  return seen;
}

describe("restaurant start page", () => {
  it("single membership opens its restaurant", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      "/",
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Cafe A" })).toBeDefined();
  });

  it("several memberships show the picker", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [
          membership(restA, "Cafe A", OWNER_CAPS),
          membership(restB, "Cafe B", STAFF_CAPS),
        ],
      }),
      {},
      "/",
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Choose a restaurant" }),
    ).toBeDefined();
    expect(screen.getByRole("link", { name: "Cafe A" }).getAttribute("href")).toBe(`/r/${restA}`);
    expect(screen.getByRole("link", { name: "Cafe B" }).getAttribute("href")).toBe(`/r/${restB}`);
  });

  it("no membership shows the empty state", async () => {
    mount(sessionOf({ kind: "restaurant", memberships: [] }), {}, "/");
    expect(
      await screen.findByRole("heading", { level: 1, name: "No restaurant yet" }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: "Cafe A" })).toBeNull();
  });

  it("shell returns to the picker on 404", async () => {
    // The first session lists two restaurants; Cafe A is closed to the user by the
    // time its page loads, and the session read again no longer lists it.
    let reads = 0;
    mount(
      () => {
        reads += 1;
        return sessionOf({
          kind: "restaurant",
          memberships:
            reads === 1
              ? [membership(restA, "Cafe A", OWNER_CAPS), membership(restB, "Cafe B", STAFF_CAPS)]
              : [membership(restB, "Cafe B", STAFF_CAPS), membership(restC, "Cafe C", OWNER_CAPS)],
        });
      },
      { [`GET /api/restaurants/${restA}`]: problem(404, "not_found") },
      `/r/${restA}`,
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Choose a restaurant" }),
    ).toBeDefined();
    expect(screen.getByRole("status").textContent).toContain("no longer have access");
    expect(screen.queryByRole("link", { name: "Cafe A" })).toBeNull();
    expect(screen.getByRole("link", { name: "Cafe C" })).toBeDefined();
  });

  it("a single remaining membership is not opened again after a 404", async () => {
    let reads = 0;
    mount(
      () => {
        reads += 1;
        return sessionOf({
          kind: "restaurant",
          memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
        });
      },
      { [`GET /api/restaurants/${restA}`]: problem(404, "not_found") },
      `/r/${restA}`,
    );
    // The stale session still lists Cafe A; the page shows the notice and a link, no loop.
    expect(await screen.findByText(/no longer have access/)).toBeDefined();
    await waitFor(() => expect(reads).toBeGreaterThan(1));
    expect(screen.getByRole("link", { name: "Cafe A" })).toBeDefined();
  });
});

describe("restaurant home", () => {
  it("restaurant home links to /totp/enrol for a user without a factor", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        totpEnrolled: false,
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const link = await screen.findByRole("link", { name: "Set up two-step verification" });
    expect(link.getAttribute("href")).toBe("/totp/enrol");
  });

  it("home shows the public address and the status", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        totpEnrolled: true,
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { status: "onboarding" }),
        },
      },
      `/r/${restA}`,
    );
    const address = await screen.findByRole("link", { name: "https://cafe-a.menuly.localhost" });
    expect(address.getAttribute("href")).toBe("https://cafe-a.menuly.localhost");
    expect(screen.getByText("Being set up")).toBeDefined();
    expect(screen.queryByRole("link", { name: "Set up two-step verification" })).toBeNull();
  });

  it("home says so when the dashboard is read-only", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }),
        },
        [`GET /api/restaurants/${restA}/publications/current`]: standing({ state: "paused" }),
      },
      `/r/${restA}`,
    );
    expect(await screen.findByText(en["restaurant.read_only"])).toBeDefined();
  });

  it("home shows an error with a retry when the restaurant cannot be read", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: problem(500, "internal") },
      `/r/${restA}`,
    );
    expect(await screen.findByRole("alert")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });
});

describe("navigation by role", () => {
  it("Staff sees no Members link", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", STAFF_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    await screen.findByRole("heading", { level: 1, name: "Cafe A" });
    expect(nav.querySelector("a[href$='/members']")).toBeNull();
    expect(nav.querySelector("a[href$='/contacts']")).not.toBeNull();
  });

  it("the Owner sees the Members link", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(nav.querySelector(`a[href='/r/${restA}/members']`)).not.toBeNull();
  });
});

describe("contacts", () => {
  it("Staff sees contacts read-only", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", STAFF_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByText("+91 98765 43210")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    expect(screen.queryByLabelText("Phone")).toBeNull();
  });

  it("the Owner edits contacts", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByRole("button", { name: "Save" })).toBeDefined();
    expect(((await screen.findByLabelText("Phone")) as HTMLInputElement).value).toBe("9876543210");
  });

  it("a read-only restaurant shows contacts without a form even to the Owner", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }),
        },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByText("+91 98765 43210")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});

describe("members route", () => {
  it("lists the members through the restaurant endpoints", async () => {
    const seen = mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/members`]: { body: { members: [] } },
      },
      `/r/${restA}/members`,
    );
    expect(await screen.findByText("There are no members yet.")).toBeDefined();
    expect(seen.some((s) => s.path === `/api/restaurants/${restA}/members`)).toBe(true);
  });
});

// The menu screens (T7). Staff hold only the fast-update capabilities; the Owner everything.
const MENU_OWNER_CAPS = [
  ...OWNER_CAPS,
  "content.draft.edit",
  "content.approve",
  "catalog.structure.manage",
  "catalog.item.create",
  "catalog.visibility.update",
  "catalog.price.update",
  "catalog.availability.update",
  "catalog.unavailable_rule.update",
  "catalog.tax_display.update",
];
const MENU_STAFF_CAPS = [
  "dashboard.view",
  "catalog.price.update",
  "catalog.availability.update",
  "catalog.unavailable_rule.update",
];
const dosa = "00000000-0000-0000-0000-000000000021";
const breakfast = "00000000-0000-0000-0000-000000000011";
const menuBody = {
  settings: {
    tax_display: "not_specified",
    unavailable_default: "hide",
    search_indexable: true,
    version: 1,
  },
  categories: [
    {
      id: breakfast,
      name: "Breakfast",
      sort_order: 0,
      visibility: "visible",
      version: 1,
      items: [
        {
          id: dosa,
          category_id: breakfast,
          price_mode: "listed",
          prices: [
            {
              id: "00000000-0000-0000-0000-000000000301",
              label_code: null,
              label_custom: null,
              amount_paise: 6000,
            },
          ],
          availability: "available",
          unavailable_display: null,
          visibility: "visible",
          version: 1,
          name: "Masala Dosa",
          draft: {
            revision_id: "00000000-0000-0000-0000-000000000900",
            revision_no: 1,
            version: 1,
            provenance: {},
            content: {
              name_en: "Masala Dosa",
              description_en: null,
              ingredients_en: [],
              portion_en: null,
              dietary_class: null,
              jain_friendly: false,
              vegan: false,
              allergen_state: "not_provided",
              allergen_codes: [],
            },
          },
        },
      ],
    },
  ],
};

function mountMenu(caps: string[], path: string) {
  return mount(
    sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", caps)] }),
    {
      [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
      [`GET /api/restaurants/${restA}/menu`]: { body: menuBody },
    },
    path,
  );
}

describe("menu routes", () => {
  it("restaurant routes open the menu, item, quick and settings screens", async () => {
    mountMenu(MENU_OWNER_CAPS, `/r/${restA}/menu`);
    const link = await screen.findByRole("link", { name: "Masala Dosa" });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/menu/items/${dosa}`);
    expect(screen.getByRole("link", { name: "Add item" }).getAttribute("href")).toBe(
      `/r/${restA}/menu/items/new?category=${breakfast}`,
    );
    cleanup();

    mountMenu(MENU_OWNER_CAPS, `/r/${restA}/menu/items/${dosa}`);
    expect(await screen.findByRole("heading", { name: "Edit item" })).toBeDefined();
    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("Masala Dosa");
    cleanup();

    mountMenu(MENU_OWNER_CAPS, `/r/${restA}/menu/items/new?category=${breakfast}`);
    expect(await screen.findByRole("heading", { name: "New item" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Create item" })).toBeDefined();
    cleanup();

    mountMenu(MENU_OWNER_CAPS, `/r/${restA}/quick`);
    expect(await screen.findByRole("switch", { name: "Available: Masala Dosa" })).toBeDefined();
    cleanup();

    mountMenu(MENU_OWNER_CAPS, `/r/${restA}/menu/settings`);
    expect(await screen.findByRole("radio", { name: "Prices include tax" })).toBeDefined();
  });

  it("the navigation lists the menu for the Owner and not for Staff", async () => {
    mountMenu(MENU_OWNER_CAPS, `/r/${restA}`);
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(within(nav).getByRole("link", { name: "Menu" })).toBeDefined();
    expect(within(nav).getByRole("link", { name: "Availability and prices" })).toBeDefined();
    cleanup();

    mountMenu(MENU_STAFF_CAPS, `/r/${restA}`);
    const staffNav = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(within(staffNav).getByRole("link", { name: "Availability and prices" })).toBeDefined();
    expect(within(staffNav).queryByRole("link", { name: "Menu" })).toBeNull();
  });

  it("the Photos page is for those who may approve photos", async () => {
    const caps = [
      ...MENU_OWNER_CAPS,
      "photos.supplied.upload",
      "photos.approve",
      "photos.rights.confirm",
    ];
    mountMenu(caps, `/r/${restA}/photos`);
    expect(await screen.findByRole("button", { name: "Add photos" })).toBeDefined();
    const nav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(within(nav).getByRole("link", { name: "Photos" }).getAttribute("href")).toBe(
      `/r/${restA}/photos`,
    );
    cleanup();

    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/photos`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    const staffNav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(within(staffNav).queryByRole("link", { name: "Photos" })).toBeNull();
  });

  it("Staff home leads to the quick screen", async () => {
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}`);
    const quick = await screen.findByRole("link", { name: "Update availability and prices" });
    expect(quick.getAttribute("href")).toBe(`/r/${restA}/quick`);
    expect(screen.queryByRole("link", { name: "Edit the menu" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Menu settings" })).toBeNull();
  });

  it("the Owner's home also leads to the menu and its settings", async () => {
    mountMenu(MENU_OWNER_CAPS, `/r/${restA}`);
    expect((await screen.findByRole("link", { name: "Edit the menu" })).getAttribute("href")).toBe(
      `/r/${restA}/menu`,
    );
    expect(screen.getByRole("link", { name: "Menu settings" }).getAttribute("href")).toBe(
      `/r/${restA}/menu/settings`,
    );
  });

  it("Staff cannot open the menu screen", async () => {
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/menu`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: "Masala Dosa" })).toBeNull();
    cleanup();
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/menu/items/new`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
  });

  // Staff see only availability and price screens (doc 03 §13, D-41).
  it("Staff open the quick screen and not the settings", async () => {
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/quick`);
    expect(await screen.findByRole("switch", { name: "Available: Masala Dosa" })).toBeDefined();
    cleanup();
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/menu/settings`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    expect(screen.queryByText("Tax not specified")).toBeNull();
  });
});

describe("creating an item", () => {
  it("returns to the menu after the item is created", async () => {
    let created = false;
    const { client, seen } = scripted({
      "GET /api/auth/session": sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", MENU_OWNER_CAPS)],
      }),
      [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
      [`GET /api/restaurants/${restA}/menu`]: () => ({ body: menuBody }),
      [`POST /api/restaurants/${restA}/items`]: () => {
        created = true;
        return { status: 201, body: menuBody.categories[0]?.items[0] };
      },
    });
    renderAt(
      <DashboardApp app="restaurant" routes={routes} client={client} />,
      `/r/${restA}/menu/items/new?category=${breakfast}`,
    );
    fireEvent.change(await screen.findByLabelText("Name"), { target: { value: "Idli" } });
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "40" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create item" }));
    // Back on the menu screen, where the new item is listed; no second Create button.
    expect(await screen.findByRole("link", { name: "Masala Dosa" })).toBeDefined();
    expect(created).toBe(true);
    expect(screen.queryByRole("button", { name: "Create item" })).toBeNull();
    expect(seen.filter((r) => r.method === "POST")).toHaveLength(1);
  });
});

// The review screens (T8). The Owner and Managers hold content.approve; Staff do not.
const APPROVER_CAPS = [...OWNER_CAPS, "content.approve"];
const reviewSummary = (n: number, state: string, pending: number) => ({
  id: `00000000-0000-0000-0000-00000000050${n}`,
  title: `Menu update ${n}`,
  state,
  assigned_to: null,
  sent_at: "2026-12-20T04:30:00Z",
  first_viewed_at: null,
  closed_at: null,
  created_at: "2026-12-19T04:30:00Z",
  version: 1,
  target_count: 3,
  pending_count: pending,
  approved_count: 3 - pending,
  changes_requested_count: 0,
});

describe("review routes", () => {
  it("reviews hidden without content.approve", async () => {
    mountMenu(MENU_STAFF_CAPS, `/r/${restA}/reviews`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    const nav = screen.queryByRole("navigation", { name: "Main navigation" });
    expect(nav?.querySelector("a[href$='/reviews']") ?? null).toBeNull();
  });

  it("the reviews route lists the requests for an approver", async () => {
    mount(
      sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", APPROVER_CAPS)] }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/review-requests`]: {
          body: { review_requests: [reviewSummary(1, "sent_to_owner", 2)] },
        },
      },
      `/r/${restA}/reviews`,
    );
    const link = await screen.findByRole("link", { name: "Menu update 1" });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/reviews/${reviewSummary(1, "", 0).id}`);
    const nav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(nav.querySelector(`a[href='/r/${restA}/reviews']`)).not.toBeNull();
  });

  it("home shows waiting reviews", async () => {
    mount(
      sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", APPROVER_CAPS)] }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/review-requests`]: {
          body: {
            review_requests: [
              reviewSummary(1, "sent_to_owner", 2),
              reviewSummary(2, "sent_to_owner", 1),
              reviewSummary(3, "completed", 0),
            ],
          },
        },
      },
      `/r/${restA}`,
    );
    const link = await screen.findByRole("link", { name: "Reviews (3 waiting)" });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/reviews`);
  });

  it("home makes no review request without content.approve", async () => {
    // An unscripted request would throw; the Staff home also shows no error state.
    const seen = mount(
      sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", STAFF_CAPS)] }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/publications/current`]: standing(),
      },
      `/r/${restA}`,
    );
    await screen.findByRole("heading", { level: 1, name: "Cafe A" });
    await screen.findByText(en["publishing.state.live"], { exact: false });
    expect(seen.some((s) => s.path.includes("review-requests"))).toBe(false);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("link", { name: /Reviews/ })).toBeNull();
  });

  it("home shows the Reviews link without a count when the read fails", async () => {
    mount(
      sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", APPROVER_CAPS)] }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/review-requests`]: problem(500, "internal"),
      },
      `/r/${restA}`,
    );
    expect(await screen.findByRole("link", { name: "Reviews" })).toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("languages route", () => {
  const languages = {
    body: {
      languages: ["kn", "hi", "ta"].map((locale) => ({
        locale,
        enabled: true,
        total: 0,
        approved: 0,
        outdated: 0,
        waiting: 0,
        missing: 0,
      })),
    },
  };
  const restaurant = {
    [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
  };

  it("an owner opens it from the start page", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", [...OWNER_CAPS, "translation.languages.select"])],
      }),
      { ...restaurant, [`GET /api/restaurants/${restA}/languages`]: languages },
      `/r/${restA}`,
    );
    const nav = await screen.findByRole("navigation", { name: "Menu" });
    fireEvent.click(within(nav).getByRole("link", { name: "Languages" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Languages" })).toBeDefined();
    expect(await screen.findByRole("heading", { level: 2, name: /Kannada/ })).toBeDefined();
  });

  it("staff have no link and get the no-access screen", async () => {
    mount(
      sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", STAFF_CAPS)] }),
      restaurant,
      `/r/${restA}/languages`,
    );
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: "Languages" })).toBeNull();
  });
});

describe("branding and menu preview", () => {
  const caps = (list: string[]) =>
    sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", list)] });
  const restaurant = {
    [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
  };

  it("an Owner or Manager finds both pages in the navigation", async () => {
    mount(caps([...OWNER_CAPS, "branding.approve"]), restaurant, `/r/${restA}`);
    expect((await screen.findByRole("link", { name: "Branding" })).getAttribute("href")).toBe(
      `/r/${restA}/branding`,
    );
    expect(screen.getByRole("link", { name: "Menu preview" }).getAttribute("href")).toBe(
      `/r/${restA}/preview`,
    );
  });

  it("Staff find the preview and not the Branding page", async () => {
    mount(caps(STAFF_CAPS), restaurant, `/r/${restA}`);
    expect(await screen.findByRole("link", { name: "Menu preview" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "Branding" })).toBeNull();
  });

  it("Staff cannot open the Branding page by its address", async () => {
    mount(caps(STAFF_CAPS), restaurant, `/r/${restA}/branding`);
    expect(
      await screen.findByRole("heading", { level: 1, name: en["shell.forbidden.title"] }),
    ).toBeDefined();
  });
});

describe("kitchen screen", () => {
  const caps = (list: string[]) =>
    sessionOf({ kind: "restaurant", memberships: [membership(restA, "Cafe A", list)] });
  const restaurant = {
    [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
  };

  it("Staff find it in the navigation", async () => {
    mount(caps([...STAFF_CAPS, "orders.handle"]), restaurant, `/r/${restA}`);
    expect(
      (await screen.findByRole("link", { name: en["kitchen.title"] })).getAttribute("href"),
    ).toBe(`/r/${restA}/kitchen`);
  });

  it("without orders.handle it is absent and refused", async () => {
    mount(caps(STAFF_CAPS), restaurant, `/r/${restA}/kitchen`);
    expect(
      await screen.findByRole("heading", { level: 1, name: en["shell.forbidden.title"] }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: en["kitchen.title"] })).toBeNull();
  });
});

describe("a read-only restaurant", () => {
  const session = sessionOf({
    kind: "restaurant",
    memberships: [
      membership(restA, "Cafe A", [...OWNER_CAPS, "orders.handle", "catalog.tax_display.update"]),
    ],
  });
  const readOnly = {
    body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }),
  };

  it("takes no new order and says that open ones can be finished", async () => {
    const seen = mount(
      session,
      { [`GET /api/restaurants/${restA}`]: readOnly },
      `/r/${restA}/orders/new`,
    );
    expect(await screen.findByText(en["restaurant.read_only_orders"])).toBeDefined();
    expect(screen.getByRole("link", { name: en["ordering.take.back"] })).toBeDefined();
    expect(seen.some((s) => s.path.endsWith("/orders/menu"))).toBe(false);
  });
});

describe("publishing through the routes", () => {
  const session = sessionOf({
    kind: "restaurant",
    memberships: [membership(restA, "Cafe A", [...OWNER_CAPS, "content.approve"])],
  });
  const R = `/api/restaurants/${restA}`;
  const restaurant = { [`GET ${R}`]: { body: restaurantBody(restA, "Cafe A") } };
  const approval = {
    body: {
      id: "00000000-0000-0000-0000-000000000001",
      menu_sha256: "f".repeat(64),
      tax_display: "inclusive",
      unavailable_default: "hide",
      categories: [],
      labels: [],
      branding: null,
    },
  };

  it("the approval page says the menu is going live and then links to it", async () => {
    let reads = 0;
    mount(
      session,
      {
        ...restaurant,
        [`GET ${R}/onboarding-approvals/current`]: approval,
        [`POST ${R}/onboarding-approvals/${approval.body.id}/approve`]: { status: 204 },
        [`GET ${R}/publications/current`]: () =>
          standing(++reads > 1 ? {} : { state: "going_live" }),
      },
      `/r/${restA}/menu/approve`,
    );
    fireEvent.click(await screen.findByRole("button", { name: en["menu_approval.approve"] }));
    expect(await screen.findByText(en["publishing.state.going_live"])).toBeDefined();
    const link = await screen.findByRole(
      "link",
      { name: en["publishing.state.open"] },
      { timeout: 8000 },
    );
    expect(link.getAttribute("href")).toBe("https://cafe-a.menuly.localhost");
  }, 15_000);

  it("the publish page is at /publish", async () => {
    mount(
      session,
      {
        ...restaurant,
        [`GET ${R}/publications/current`]: standing({
          state: "not_published",
          approval_waiting: true,
        }),
      },
      `/r/${restA}/publish`,
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: en["publishing.publish.title"] }),
    ).toBeDefined();
    expect(await screen.findByText(en["publishing.publish.approval_waiting"])).toBeDefined();
  });
});

describe("a read-only restaurant's other pages", () => {
  const R = `/api/restaurants/${restA}`;
  const session = sessionOf({
    kind: "restaurant",
    memberships: [
      membership(restA, "Cafe A", [
        ...OWNER_CAPS,
        "translation.languages.select",
        "members.counter_access.manage",
      ]),
    ],
  });
  const restaurant = {
    [`GET ${R}`]: { body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }) },
  };
  const member = (id: string, role: string) => ({
    id,
    user_id: id,
    email: `${role}@example.test`,
    full_name: role,
    role,
    is_owner: role === "owner",
    status: "active",
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    can_approve: role !== "staff",
  });

  it("members: nothing to press or change", async () => {
    mount(
      session,
      {
        ...restaurant,
        [`GET ${R}/members`]: {
          body: { members: [member("1", "owner"), member("2", "manager"), member("3", "staff")] },
        },
        [`GET ${R}/counter-access`]: { body: { members: [{ id: "3", is_on: true }] } },
      },
      `/r/${restA}/members`,
    );
    const table = await screen.findByRole("table");
    const counter = await within(table).findByRole("checkbox");
    expect((counter as HTMLInputElement).disabled).toBe(true);
    expect(within(table).queryByRole("combobox")).toBeNull();
    expect(within(table).queryByRole("button")).toBeNull();
    expect(within(table).getByRole("cell", { name: en["members.role.manager"] })).toBeDefined();
    expect(screen.queryByRole("button", { name: en["members.invite.send"] })).toBeNull();
  });

  it("languages: none can be ticked", async () => {
    mount(
      session,
      {
        ...restaurant,
        [`GET ${R}/languages`]: {
          body: {
            languages: ["kn", "hi", "ta"].map((locale) => ({
              locale,
              enabled: true,
              total: 0,
              approved: 0,
              outdated: 0,
              waiting: 0,
              missing: 0,
            })),
          },
        },
      },
      `/r/${restA}/languages`,
    );
    await screen.findByRole("heading", { level: 2, name: /Kannada/ });
    expect(screen.queryByRole("checkbox")).toBeNull();
  });
});
